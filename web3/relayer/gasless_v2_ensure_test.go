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

// 只缺 Exchange V3 两项授权时，missing 必须列出它们，buildEnsureBatch 必须且只补这两笔。
func TestEnsureBatchAddsMissingV3Approvals(t *testing.T) {
	exV3 := common.HexToAddress(internal.PolygonExchangeV3)
	claimer := common.HexToAddress(internal.PolymarketAutoClaimer)
	state := &v2State{
		usdcBal:   big.NewInt(0),
		pusdAllow: map[common.Address]*big.Int{},
		ctfAppr:   map[common.Address]bool{},
		v3PosAppr: map[common.Address]bool{claimer: true},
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

// 其余授权都在、只缺 V3 头寸合约对 PolymarketAutoClaimer 的授权时（v1.46.2 及以前
// 自检通过的存量钱包就是这个状态），missing 必须列出它，buildEnsureBatch 必须且只补这一笔。
// 缺这一项时 V3 赢家仓位不会被 auto-claim 赎回。
func TestEnsureBatchAddsMissingV3AutoClaimerApproval(t *testing.T) {
	exV3 := common.HexToAddress(internal.PolygonExchangeV3)
	claimer := common.HexToAddress(internal.PolymarketAutoClaimer)
	state := &v2State{
		usdcBal:   big.NewInt(0),
		pusdAllow: map[common.Address]*big.Int{},
		ctfAppr:   map[common.Address]bool{},
		v3PosAppr: map[common.Address]bool{exV3: true},
	}
	for _, sp := range pusdSpendersV2() {
		state.pusdAllow[sp] = maxUint256
	}
	for _, op := range ctfOperatorsV2() {
		state.ctfAppr[op] = true
	}

	missing := state.missing()
	if len(missing) != 1 || !strings.Contains(missing[0], "PositionTokensV3.setApprovalForAll("+claimer.Hex()) {
		t.Fatalf("missing = %v", missing)
	}

	c := &GaslessClient{}
	txns, err := c.buildEnsureBatch(common.Address{}, state)
	if err != nil {
		t.Fatal(err)
	}
	if len(txns) != 1 {
		t.Fatalf("txns = %d, want 1", len(txns))
	}
	target, data := approvalTestCall(t, txns[0])
	if target != common.HexToAddress(internal.PolygonPositionTokensV3) {
		t.Fatalf("txn 0 target = %s, want PositionTokensV3", target.Hex())
	}
	assertSetApprovalForAll(t, 0, data, claimer)

	state.v3PosAppr[claimer] = true
	if m := state.missing(); len(m) != 0 {
		t.Fatalf("missing after approval = %v", m)
	}
}

// 官方从 2026-12-29 起只接受最大额度的 pUSD 授权：额度有限的钱包也要补授权。
func TestPUSDAllowanceMustBeUnlimited(t *testing.T) {
	finite := new(big.Int).Mul(big.NewInt(1_000_000), big.NewInt(1_000_000)) // 100 万 pUSD
	slightlyUsed := new(big.Int).Sub(maxUint256, finite)                     // 最大额度被扣减过
	cases := []struct {
		name  string
		value *big.Int
		want  bool
	}{
		{"nil", nil, false},
		{"zero", big.NewInt(0), false},
		{"finite", finite, false},
		{"max", maxUint256, true},
		{"max minus spent", slightlyUsed, true},
	}
	for _, c := range cases {
		if got := pusdAllowanceUnlimited(c.value); got != c.want {
			t.Fatalf("%s: pusdAllowanceUnlimited = %v, want %v", c.name, got, c.want)
		}
	}

	state := &v2State{pusdAllow: map[common.Address]*big.Int{}, ctfAppr: map[common.Address]bool{}, v3PosAppr: map[common.Address]bool{}}
	for _, sp := range pusdSpendersV2() {
		state.pusdAllow[sp] = finite
	}
	found := 0
	for _, line := range state.missing() {
		if strings.Contains(line, "不是最大额度") {
			found++
		}
	}
	if found != len(pusdSpendersV2()) {
		t.Fatalf("missing() reported %d finite allowances, want %d: %v", found, len(pusdSpendersV2()), state.missing())
	}
}
