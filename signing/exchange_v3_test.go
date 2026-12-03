package signing

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/polymas/go-polymarket-sdk/types"
)

const exchangeV3ForTest = "0xe3333700cA9d93003F00f0F71f8515005F6c00Aa"

// 链上值：Exchange V3 domainSeparator()（2026-12-03 Polygon 主网 eth_call）。
// 本地算出的域与合约不一致时，服务端一定报 "signature does not match order hash"。
func TestV3DomainSeparatorMatchesChain(t *testing.T) {
	got, err := buildExchangeDomainSeparator(big.NewInt(137), common.HexToAddress(exchangeV3ForTest), V3ExchangeProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	const want = "0x466c63910185bbd55e8679264200c4e0abdcbb0c6264eb3d41d13326022e095b"
	if got.Hex() != want {
		t.Fatalf("V3 domain separator = %s, want %s", got.Hex(), want)
	}
}

func TestBuildSignedV3OrderUsesV3Domain(t *testing.T) {
	priv, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSigner(common.Bytes2Hex(crypto.FromECDSA(priv)), types.Polygon)
	if err != nil {
		t.Fatal(err)
	}
	addr := crypto.PubkeyToAddress(priv.PublicKey)
	exchange := common.HexToAddress(exchangeV3ForTest)
	chainID := big.NewInt(137)

	signed, err := BuildSignedV3OrderWithSigner(signer, &V2OrderData{
		Maker:         addr.Hex(),
		TokenID:       "490352998012850723165914062901729828127796917189123497695224652063179800576",
		MakerAmount:   "1000000",
		TakerAmount:   "2000000",
		Side:          V2SideBUY,
		SignatureType: types.EOASignatureType,
		TimestampMS:   1_700_000_000_000,
		Salt:          big.NewInt(42),
	}, chainID, exchange)
	if err != nil {
		t.Fatal(err)
	}

	v3Digest, err := V3OrderDigest(&signed.V2Order, chainID, exchange)
	if err != nil {
		t.Fatal(err)
	}
	v2Digest, err := V2OrderDigest(&signed.V2Order, chainID, exchange)
	if err != nil {
		t.Fatal(err)
	}
	if v3Digest == v2Digest {
		t.Fatal("V3 digest must differ from V2 digest on the same contract")
	}

	sig := append([]byte(nil), signed.Signature...)
	sig[64] -= 27
	pub, err := crypto.SigToPub(v3Digest.Bytes(), sig)
	if err != nil {
		t.Fatal(err)
	}
	if got := crypto.PubkeyToAddress(*pub); got != addr {
		t.Fatalf("signature recovers to %s under V3 digest, want %s", got.Hex(), addr.Hex())
	}
}
