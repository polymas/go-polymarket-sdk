package clob

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/polymas/go-polymarket-sdk/internal"
	"github.com/polymas/go-polymarket-sdk/signing"
	"github.com/polymas/go-polymarket-sdk/types"
	"github.com/polymas/go-polymarket-sdk/web3"
)

const (
	// 2026-12-03 线上 V3 二元盘与 V3 NegRisk 多选盘的 position_id
	v3BinaryTokenID  = "490352998012850723165914062901729828127796917189123497695224652063179800576"
	v3NegRiskTokenID = "1269842768690412046454872124618394387007840735453490096377221392509819683840"
	legacyTokenID    = "71321045679252212594626385532706912750332728571942532289631379312455583992563"
)

func TestResolveExchangeRoute(t *testing.T) {
	cases := []struct {
		name    string
		version types.ExchangeVersion
		negRisk bool
		want    string
	}{
		{"v2 regular", types.ExchangeVersionV2, false, internal.PolygonExchangeV2},
		{"v2 negrisk", types.ExchangeVersionV2, true, internal.PolygonNegRiskExchangeV2},
		{"v3 regular", types.ExchangeVersionV3, false, internal.PolygonExchangeV3},
		{"v3 ignores negrisk", types.ExchangeVersionV3, true, internal.PolygonExchangeV3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveExchangeRoute(tc.version, tc.negRisk)
			if got.address != common.HexToAddress(tc.want) {
				t.Fatalf("address = %s, want %s", got.address.Hex(), tc.want)
			}
		})
	}
}

func TestNegRiskFetchListSkipsV3(t *testing.T) {
	c := &baseClient{negRisk: newNegRiskCache()}
	got := c.negRiskFetchList([]types.OrderArgs{
		{TokenID: v3BinaryTokenID},
		{TokenID: v3NegRiskTokenID},
		{TokenID: legacyTokenID},
	})
	if len(got) != 1 || got[0] != legacyTokenID {
		t.Fatalf("negRiskFetchList = %v, want only the legacy token", got)
	}
}

type capturedOrders struct {
	mu        sync.Mutex
	orders    []orderedOrderV2
	negRiskQs int
}

func newV3TestClient(t *testing.T, cap *capturedOrders) (*orderClientImpl, common.Address) {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	w3, err := web3.NewClient(hex.EncodeToString(crypto.FromECDSA(key)), types.EOASignatureType, types.Polygon, "http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w3.Close)

	srv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "neg-risk") {
			cap.mu.Lock()
			cap.negRiskQs++
			cap.mu.Unlock()
			_, _ = io.WriteString(w, `{"neg_risk":true}`)
			return
		}
		var reqs []orderRequestV2
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &reqs); err != nil {
			nethttp.Error(w, err.Error(), 400)
			return
		}
		parts := make([]string, len(reqs))
		cap.mu.Lock()
		for i, req := range reqs {
			cap.orders = append(cap.orders, req.Order)
			parts[i] = fmt.Sprintf(`{"success":true,"errorMsg":"","orderID":"0x%064x","status":"live","takingAmount":"","makingAmount":""}`, i+1)
		}
		cap.mu.Unlock()
		_, _ = io.WriteString(w, "["+strings.Join(parts, ",")+"]")
	}))
	t.Cleanup(srv.Close)

	addr := w3.GetBaseAddress()
	base := &baseClient{
		address:       addr,
		proxyAddress:  addr,
		baseURL:       srv.URL,
		signatureType: types.EOASignatureType,
		negRisk:       newNegRiskCache(),
		web3Client:    w3,
		deriveCreds: &types.ApiCreds{
			Key:        "00000000-0000-0000-0000-000000000000",
			Secret:     "c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0c2VjcmV0c2U=",
			Passphrase: "passphrase",
		},
	}
	return &orderClientImpl{baseClient: base}, common.HexToAddress(string(addr))
}

// recoverOrderSigner 用给定的 Exchange 域重算服务端的 order hash，返回签名恢复出的地址。
func recoverOrderSigner(t *testing.T, o orderedOrderV2, exchange string, v3 bool) common.Address {
	t.Helper()
	bi := func(s string) *big.Int {
		n, ok := new(big.Int).SetString(s, 10)
		if !ok {
			t.Fatalf("bad int %q", s)
		}
		return n
	}
	side := signing.V2SideBUY
	if o.Side == string(types.OrderSideSELL) {
		side = signing.V2SideSELL
	}
	order := &signing.V2Order{
		Salt:          big.NewInt(o.Salt),
		Maker:         common.HexToAddress(o.Maker),
		Signer:        common.HexToAddress(o.Signer),
		TokenID:       bi(o.TokenId),
		MakerAmount:   bi(o.MakerAmount),
		TakerAmount:   bi(o.TakerAmount),
		Side:          side,
		SignatureType: types.SignatureType(o.SignatureType),
		TimestampMS:   bi(o.Timestamp),
	}
	digestFn := signing.V2OrderDigest
	if v3 {
		digestFn = signing.V3OrderDigest
	}
	digest, err := digestFn(order, big.NewInt(137), common.HexToAddress(exchange))
	if err != nil {
		t.Fatal(err)
	}
	sig, err := hex.DecodeString(strings.TrimPrefix(o.Signature, "0x"))
	if err != nil || len(sig) != 65 {
		t.Fatalf("bad signature %q", o.Signature)
	}
	sig[64] -= 27
	pub, err := crypto.SigToPub(digest.Bytes(), sig)
	if err != nil {
		t.Fatal(err)
	}
	return crypto.PubkeyToAddress(*pub)
}

// V3 盘（含 NegRisk 多选盘）必须用 Exchange V3 域签名，且不查 GET /neg-risk；
// 旧盘保持原来的 V2 / V2 NegRisk 域。
func TestPostOrdersSignsV3MarketsWithExchangeV3(t *testing.T) {
	cap := &capturedOrders{}
	c, eoa := newV3TestClient(t, cap)
	negRisk := true
	args := []types.OrderArgs{
		{TokenID: v3BinaryTokenID, Price: 0.5, Size: 5, Side: types.OrderSideBUY, TickSize: types.TickSize0_01},
		{TokenID: v3NegRiskTokenID, Price: 0.5, Size: 5, Side: types.OrderSideBUY, TickSize: types.TickSize0_01},
		{TokenID: legacyTokenID, Price: 0.5, Size: 5, Side: types.OrderSideSELL, TickSize: types.TickSize0_01, NegRisk: &negRisk},
	}
	orderTypes := []types.OrderType{types.OrderTypeGTC, types.OrderTypeGTC, types.OrderTypeGTC}

	if _, err := c.postOrdersBatchV2OnceContext(context.Background(), args, orderTypes, false); err != nil {
		t.Fatal(err)
	}
	if cap.negRiskQs != 0 {
		t.Fatalf("GET /neg-risk called %d times, want 0", cap.negRiskQs)
	}
	if len(cap.orders) != 3 {
		t.Fatalf("posted %d orders, want 3", len(cap.orders))
	}

	want := []struct {
		exchange string
		v3       bool
	}{
		{internal.PolygonExchangeV3, true},
		{internal.PolygonExchangeV3, true},
		{internal.PolygonNegRiskExchangeV2, false},
	}
	for i, w := range want {
		if got := recoverOrderSigner(t, cap.orders[i], w.exchange, w.v3); got != eoa {
			t.Fatalf("order %d: signature recovers to %s under %s, want %s", i, got.Hex(), w.exchange, eoa.Hex())
		}
	}
	// 反向确认：V3 订单在旧 V2 域下验不过（即修复前的故障形态）。
	if got := recoverOrderSigner(t, cap.orders[0], internal.PolygonExchangeV2, false); got == eoa {
		t.Fatal("V3 order unexpectedly verifies under the V2 domain")
	}
}
