package relayer

import (
	"encoding/hex"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/polymas/go-polymarket-sdk/internal"
	"github.com/polymas/go-polymarket-sdk/types"
)

// 链上真实赎回交易 0xd10ed52a7ed9bcc84dd59e6ae1f1cae43600cda8de731fb24dfcee30224f0582 的入参。
const (
	redeemV3GoldenCondition = types.Keccak256("0x0108965fbf517cefd7c20024ee7365006c000000000000000000000000000000")
	redeemV3GoldenInput     = "d217a3cc" +
		"0108965fbf517cefd7c20024ee7365006c000000000000000000000000000000" +
		"0000000000000000000000000000000000000000000000000000000000000001" +
		"00000000000000000000000000000000000000000000000000000000047fe528"
)

func TestEncodeRedeemV3MatchesOnchainTransaction(t *testing.T) {
	got, err := encodeRedeemV3(redeemV3GoldenCondition, 1, big.NewInt(0x47fe528))
	if err != nil {
		t.Fatalf("encodeRedeemV3: %v", err)
	}
	if hex.EncodeToString(got) != redeemV3GoldenInput {
		t.Fatalf("calldata mismatch\n got %x\nwant %s", got, redeemV3GoldenInput)
	}
}

func TestEncodeRedeemV3RejectsDirtyOutcomeByte(t *testing.T) {
	dirty := types.Keccak256("0x0108965fbf517cefd7c20024ee7365006c000000000000000000000000000001")
	if _, err := encodeRedeemV3(dirty, 0, big.NewInt(1)); err == nil {
		t.Fatal("want error for conditionID with non-zero last byte")
	}
}

func TestV3PositionID(t *testing.T) {
	// Data API 返回的一对 V3 condition_id / token_id（ev08 钱包的 REDEEMABLE 仓位）。
	cond := types.Keccak256("0x0100b865610efc73e65ed32f3a1b13ba4a000000000000000000000000000000")
	want, _ := new(big.Int).SetString("453585503087146468028021597684487814494319258728786833833297732752302407680", 10)
	if got := v3PositionID(cond, 0); got.Cmp(want) != 0 {
		t.Fatalf("outcome 0: got %s want %s", got, want)
	}
	want1 := new(big.Int).Add(want, big.NewInt(1))
	if got := v3PositionID(cond, 1); got.Cmp(want1) != 0 {
		t.Fatalf("outcome 1: got %s want %s", got, want1)
	}
	if !types.IsExchangeV3TokenID(v3PositionID(cond, 1).String()) {
		t.Fatal("derived position id is not recognised as a V3 token id")
	}
}

func TestBuildRedeemV3Calls(t *testing.T) {
	router := common.HexToAddress(internal.PolygonRouterV3)
	positions := common.HexToAddress(internal.PolygonPositionTokensV3)
	held := redeemV3Item{pos: RedeemPositionInfo{ConditionID: redeemV3GoldenCondition, OutcomeIndex: 1, Size: 75.4}, balance: big.NewInt(0x47fe528)}
	empty := redeemV3Item{pos: RedeemPositionInfo{ConditionID: redeemV3GoldenCondition, OutcomeIndex: 0, Size: 1}, balance: big.NewInt(0)}

	t.Run("approval missing", func(t *testing.T) {
		txns, err := buildRedeemV3Calls([]redeemV3Item{empty, held}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(txns) != 2 {
			t.Fatalf("want approval + 1 redeem, got %d txns", len(txns))
		}
		to, data := approvalTestCall(t, txns[0])
		if to != positions {
			t.Fatalf("approval target = %s, want PositionTokensV3", to.Hex())
		}
		assertSetApprovalForAll(t, 0, data, router)
		to, data = approvalTestCall(t, txns[1])
		if to != router {
			t.Fatalf("redeem target = %s, want V3 Router", to.Hex())
		}
		if hex.EncodeToString(data) != redeemV3GoldenInput {
			t.Fatalf("redeem calldata = %x", data)
		}
	})

	t.Run("approval present", func(t *testing.T) {
		txns, err := buildRedeemV3Calls([]redeemV3Item{held}, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(txns) != 1 {
			t.Fatalf("want 1 redeem, got %d txns", len(txns))
		}
		if to, _ := approvalTestCall(t, txns[0]); to != router {
			t.Fatalf("redeem target = %s, want V3 Router", to.Hex())
		}
	})

	t.Run("all balances zero", func(t *testing.T) {
		txns, err := buildRedeemV3Calls([]redeemV3Item{empty}, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(txns) != 0 {
			t.Fatalf("want no txns, got %d", len(txns))
		}
	})
}

func TestIsV3Position(t *testing.T) {
	if !isV3Position(RedeemPositionInfo{ConditionID: redeemV3GoldenCondition}) {
		t.Fatal("V3 condition id not recognised")
	}
	legacy := types.Keccak256("0xfe5cb66537c624405ea4fe26b6f5440353e74ceb5bb76c4a4814434e035f89f1")
	if isV3Position(RedeemPositionInfo{ConditionID: legacy}) {
		t.Fatal("legacy condition id recognised as V3")
	}
}

func TestAutoClaimCoversLegacyAndV3Tokens(t *testing.T) {
	claimer := common.HexToAddress(internal.PolymarketAutoClaimer)
	ctf := common.HexToAddress(internal.PolygonConditionalTokens)
	v3 := common.HexToAddress(internal.PolygonPositionTokensV3)

	txns, err := buildAutoClaimTxns([]common.Address{autoClaimLegacyToken(), autoClaimV3Token()}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(txns) != 2 {
		t.Fatalf("want 2 txns, got %d", len(txns))
	}
	for i, want := range []common.Address{ctf, v3} {
		to, data := approvalTestCall(t, txns[i])
		if to != want {
			t.Fatalf("txn %d target = %s, want %s", i, to.Hex(), want.Hex())
		}
		assertSetApprovalForAll(t, i, data, claimer)
	}

	off, err := buildAutoClaimTxns([]common.Address{v3}, false)
	if err != nil {
		t.Fatal(err)
	}
	_, data := approvalTestCall(t, off[0])
	if !strings.HasSuffix(hex.EncodeToString(data), strings.Repeat("0", 64)) {
		t.Fatalf("disable calldata should end with approved=false: %x", data)
	}

	cases := []struct {
		status  AutoClaimStatus
		enabled bool
		want    []common.Address
	}{
		{AutoClaimStatus{Legacy: true, V3: false}, true, []common.Address{v3}}, // 老钱包：只补 V3
		{AutoClaimStatus{Legacy: true, V3: true}, true, nil},
		{AutoClaimStatus{}, true, []common.Address{ctf, v3}},
		{AutoClaimStatus{Legacy: true, V3: false}, false, []common.Address{ctf}},
		{AutoClaimStatus{}, false, nil},
	}
	for i, tc := range cases {
		got := autoClaimTokensToChange(tc.status, tc.enabled)
		if len(got) != len(tc.want) {
			t.Fatalf("case %d: got %v want %v", i, got, tc.want)
		}
		for j := range got {
			if got[j] != tc.want[j] {
				t.Fatalf("case %d: got %v want %v", i, got, tc.want)
			}
		}
	}
	if (AutoClaimStatus{Legacy: true}).Enabled() {
		t.Fatal("legacy-only approval must not count as enabled")
	}
}
