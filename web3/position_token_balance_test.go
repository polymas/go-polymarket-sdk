package web3

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/polymas/go-polymarket-sdk/internal"
	"github.com/polymas/go-polymarket-sdk/types"
)

// 线上 V3 token（Dota 2 OG vs DO KONCA, condition 0x0148cd60…）。
const exchangeV3TokenID = "580943284296250122653787624565850409146132945693017992350645939426790735872"

// 旧市场 keccak 派生的 token id。
const legacyTokenID = "71321045679252212594626385532706912750332728571942532289631379312455583992563"

func TestGetTokenBalanceRoutesV3TokensToPositionTokensV3(t *testing.T) {
	const (
		privateKey = "0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
		wallet     = types.EthAddress("0x1111111111111111111111111111111111111111")
	)

	var (
		mu      sync.Mutex
		targets []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage   `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if request.Method != "eth_call" || len(request.Params) == 0 {
			writeRPCError(w, request.ID, "unexpected RPC method")
			return
		}
		var call struct {
			To    string `json:"to"`
			Data  string `json:"data"`
			Input string `json:"input"`
		}
		if err := json.Unmarshal(request.Params[0], &call); err != nil {
			writeRPCError(w, request.ID, err.Error())
			return
		}
		calldata := call.Data
		if calldata == "" {
			calldata = call.Input
		}
		// balanceOf(address,uint256)
		if !strings.HasPrefix(strings.ToLower(calldata), "0x00fdd58e") {
			writeRPCError(w, request.ID, "unexpected calldata")
			return
		}

		mu.Lock()
		targets = append(targets, call.To)
		mu.Unlock()

		var raw int64
		switch {
		case strings.EqualFold(call.To, internal.PolygonPositionTokensV3):
			raw = 94_511_290_000
		case strings.EqualFold(call.To, internal.PolygonConditionalTokens):
			raw = 5_000_000
		default:
			writeRPCError(w, request.ID, "unexpected contract target")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":"0x%064x"}`, request.ID, raw)
	}))
	defer server.Close()

	client, err := NewClient(privateKey, types.EOASignatureType, types.Polygon, server.URL)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	v3, err := client.GetTokenBalance(exchangeV3TokenID, wallet)
	if err != nil {
		t.Fatalf("GetTokenBalance(V3): %v", err)
	}
	if v3 != 94511.29 {
		t.Fatalf("GetTokenBalance(V3) = %.6f, want 94511.29", v3)
	}

	legacy, err := client.GetTokenBalance(legacyTokenID, wallet)
	if err != nil {
		t.Fatalf("GetTokenBalance(legacy): %v", err)
	}
	if legacy != 5 {
		t.Fatalf("GetTokenBalance(legacy) = %.6f, want 5", legacy)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []string{internal.PolygonPositionTokensV3, internal.PolygonConditionalTokens}
	if len(targets) != len(want) {
		t.Fatalf("eth_call targets = %v, want %v", targets, want)
	}
	for i := range want {
		if !strings.EqualFold(targets[i], want[i]) {
			t.Errorf("eth_call target[%d] = %s, want %s", i, targets[i], want[i])
		}
	}
}

func TestPositionTokenContract(t *testing.T) {
	if got := positionTokenContract(exchangeV3TokenID).Hex(); !strings.EqualFold(got, internal.PolygonPositionTokensV3) {
		t.Errorf("V3 token -> %s, want PositionTokensV3", got)
	}
	if got := positionTokenContract(legacyTokenID).Hex(); !strings.EqualFold(got, internal.PolygonConditionalTokens) {
		t.Errorf("legacy token -> %s, want ConditionalTokens", got)
	}
	// 防止常量被误改：V3 token 必须能被 types 识别。
	if !types.IsExchangeV3TokenID(exchangeV3TokenID) || types.IsExchangeV3TokenID(legacyTokenID) {
		t.Fatal("test token ids no longer match IsExchangeV3TokenID")
	}
}
