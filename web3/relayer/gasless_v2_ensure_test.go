package relayer

import (
	"testing"

	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/polymas/go-polymarket-sdk/internal"
)

func TestV2WritableTargetsExcludeLegacyNegRiskAdapter(t *testing.T) {
	legacy := common.HexToAddress(internal.PolygonNegRiskAdapter)
	for _, address := range append(pusdSpendersV2(), ctfOperatorsV2()...) {
		if address == legacy {
			t.Fatalf("retired NegRiskAdapter remains in a V2 writable target list: %s", address.Hex())
		}
	}
}

// 只缺 V3 两项授权时，missing 必须列出它们，buildEnsureBatch 必须且只补这两笔。
func TestEnsureBatchAddsMissingV3Approvals(t *testing.T) {
	exV3 := common.HexToAddress(internal.PolygonExchangeV3)
	state := &v2State{
		usdcBal:   big.NewInt(0),
		pusdAllow: map[common.Address]*big.Int{},
		ctfAppr:   map[common.Address]bool{},
		v3PosAppr: map[common.Address]bool{},
	}
	for _, sp := range pusdSpendersV2() {
		if sp != exV3 {
			state.pusdAllow[sp] = maxUint256
		}
	}
	for _, op := range ctfOperatorsV2() {
		state.ctfAppr[op] = true
	}

	missing := state.missing()
	if len(missing) != 2 ||
		!strings.Contains(missing[0], "pUSD→"+exV3.Hex()) ||
		!strings.Contains(missing[1], "PositionTokensV3.setApprovalForAll("+exV3.Hex()) {
		t.Fatalf("missing = %v", missing)
	}

	c := &GaslessClient{}
	txns, err := c.buildEnsureBatch(common.Address{}, state)
	if err != nil {
		t.Fatal(err)
	}
	if len(txns) != 2 {
		t.Fatalf("txns = %d, want 2", len(txns))
	}
	if target, _ := approvalTestCall(t, txns[0]); target != common.HexToAddress(internal.PolygonPUSD) {
		t.Fatalf("txn 0 target = %s, want pUSD", target.Hex())
	}
	target, data := approvalTestCall(t, txns[1])
	if target != common.HexToAddress(internal.PolygonPositionTokensV3) {
		t.Fatalf("txn 1 target = %s, want PositionTokensV3", target.Hex())
	}
	assertSetApprovalForAll(t, 1, data, exV3)

	state.pusdAllow[exV3] = maxUint256
	state.v3PosAppr[exV3] = true
	if m := state.missing(); len(m) != 0 {
		t.Fatalf("missing after approvals = %v", m)
	}
}
