package data

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/polymas/go-polymarket-sdk/gamma"
	"github.com/polymas/go-polymarket-sdk/types"
)

// TestDataExtendedReadOnlyLive 对生产 Data API v2 调用 data 包的每个只读方法。
func TestDataExtendedReadOnlyLive(t *testing.T) {
	if os.Getenv("POLYMARKET_LIVE_TEST") != "1" {
		t.Skip("set POLYMARKET_LIVE_TEST=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	c := NewClient()

	// 从排行榜和持仓中动态取样，避免写死的地址随时间失效。
	traders, err := c.GetTraderLeaderboardContext(ctx, TraderLeaderboardOptions{TimePeriod: LeaderboardMonth, Limit: 3})
	if err != nil || len(traders) != 3 || traders[0].ProxyWallet == "" || traders[0].Rank != 1 {
		t.Fatalf("traders=%+v err=%v", traders, err)
	}
	user := traders[0].ProxyWallet
	open, err := c.GetPositionsContext(ctx, user, WithPositionsIncludeArchived(true))
	if err != nil || len(open) == 0 || open[0].ConditionID == "" {
		t.Fatalf("positions=%d err=%v", len(open), err)
	}
	conditionID := string(open[0].ConditionID)
	eventID, _ := strconv.Atoi(open[0].EventID)

	health, err := c.GetHealthContext(ctx)
	if err != nil || health.ComputedAt == "" || health.Ingestion.ChainID != 137 {
		t.Fatalf("health=%+v err=%v", health, err)
	}
	if _, err := c.GetAccountingSnapshotContext(ctx, user); !errors.Is(err, ErrEndpointRetired) {
		t.Fatalf("snapshot err=%v", err)
	}
	if approvals, err := c.GetApprovalsContext(ctx, user); err != nil || approvals.ChainID != 137 || len(approvals.Contracts) == 0 {
		t.Fatalf("approvals=%+v err=%v", approvals, err)
	}
	if values, err := c.GetValueContext(ctx, user, nil); err != nil || len(values) != 1 || values[0].Value <= 0 {
		t.Fatalf("value=%+v err=%v", values, err)
	}
	if traded, err := c.GetTradedMarketsContext(ctx, user); err != nil || traded.Traded <= 0 {
		t.Fatalf("traded=%+v err=%v", traded, err)
	}
	if oi, err := c.GetOpenInterestContext(ctx, []string{conditionID}); err != nil || len(oi) != 1 || oi[0].Value <= 0 {
		t.Fatalf("oi=%+v err=%v", oi, err)
	}
	if holders, err := c.GetHoldersContext(ctx, []string{conditionID}, 2, 1); err != nil || len(holders) == 0 || len(holders[0].Holders) == 0 || holders[0].Holders[0].ProxyWallet == "" {
		t.Fatalf("holders=%+v err=%v", holders, err)
	}
	if positions, err := c.GetMarketPositionsContext(ctx, types.Keccak256(conditionID), MarketPositionsOptions{Limit: 3}); err != nil || len(positions) == 0 || len(positions[0].Positions) == 0 {
		t.Fatalf("market positions=%+v err=%v", positions, err)
	}
	if closed, err := c.GetClosedPositionsContext(ctx, user, ClosedPositionsOptions{Limit: 3}); err != nil || len(closed) == 0 || closed[0].TokenID == "" {
		t.Fatalf("closed=%+v err=%v", closed, err)
	}
	if volume, err := c.GetLiveVolumeContext(ctx, eventID); err != nil || len(volume) != 1 || len(volume[0].Markets) == 0 {
		t.Fatalf("live volume=%+v err=%v", volume, err)
	}
	if other, err := c.GetOtherPositionsContext(ctx, eventID, user); err != nil || len(other) != 1 || other[0].Size <= 0 {
		t.Fatalf("other=%+v err=%v", other, err)
	}
	if builders, err := c.GetBuilderLeaderboardContext(ctx, BuilderLeaderboardOptions{Limit: 3}); err != nil || len(builders) != 3 || builders[0].BuilderCode == "" {
		t.Fatalf("builders=%+v err=%v", builders, err)
	}
	if volume, err := c.GetBuilderVolumeContext(ctx, LeaderboardDay); err != nil || len(volume) == 0 || volume[0].Date == "" {
		t.Fatalf("builder volume=%+v err=%v", volume, err)
	}
	if me, err := c.GetTraderLeaderboardContext(ctx, TraderLeaderboardOptions{TimePeriod: LeaderboardMonth, User: &user}); err != nil || len(me) != 1 || me[0].Rank != 1 {
		t.Fatalf("trader self=%+v err=%v", me, err)
	}

	// combo 端点：从 COMBOS 排行榜取一个有 combo 仓位的钱包，并检查 cursor 翻页。
	comboTraders, err := c.GetTraderLeaderboardContext(ctx, TraderLeaderboardOptions{Category: "COMBOS", TimePeriod: LeaderboardMonth, Limit: 1})
	if err != nil || len(comboTraders) != 1 {
		t.Fatalf("combo traders=%+v err=%v", comboTraders, err)
	}
	comboUser := comboTraders[0].ProxyWallet
	acts, err := c.GetComboActivityContext(ctx, comboUser, ComboActivityOptions{Limit: 1})
	if err != nil || len(acts.Data) != 1 || acts.Data[0].TxHash == "" || len(acts.Data[0].Legs) == 0 {
		t.Fatalf("combo activity=%+v err=%v", acts, err)
	}
	if acts.Pagination.NextCursor != "" {
		next, err := c.GetComboActivityContext(ctx, comboUser, ComboActivityOptions{Cursor: acts.Pagination.NextCursor})
		if err != nil || (len(next.Data) > 0 && next.Data[0].ID == acts.Data[0].ID) {
			t.Fatalf("combo activity page 2=%+v err=%v", next, err)
		}
	}
	if combos, err := c.GetComboPositionsContext(ctx, comboUser, ComboPositionsOptions{Limit: 1}); err != nil || len(combos.Data) == 0 || combos.Data[0].GrossEntryCostUSDC <= 0 {
		t.Fatalf("combo positions=%+v err=%v", combos, err)
	}
}

// TestDataMultiIDLive checks against the real data-api that asking for N
// conditions returns N rows. Under the old repeated-parameter encoding this
// answered 200 with a single row.
func TestDataMultiIDLive(t *testing.T) {
	if os.Getenv("POLYMARKET_LIVE_TEST") != "1" {
		t.Skip("set POLYMARKET_LIVE_TEST=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	markets, err := gamma.NewClient().GetMarketsContext(ctx, 25, gamma.WithOrder("volumeNum", false), gamma.WithClosed(false))
	if err != nil {
		t.Fatal(err)
	}
	conditionIDs := make([]string, 0, len(markets))
	for _, market := range markets {
		if market.ConditionID != "" {
			conditionIDs = append(conditionIDs, string(market.ConditionID))
		}
	}
	if len(conditionIDs) < 5 {
		t.Fatalf("only %d condition ids from gamma", len(conditionIDs))
	}

	c := NewClient()
	openInterest, err := c.GetOpenInterestContext(ctx, conditionIDs)
	if err != nil {
		t.Fatal(err)
	}
	if len(openInterest) != len(conditionIDs) {
		t.Errorf("oi rows=%d, want %d", len(openInterest), len(conditionIDs))
	}
	for _, row := range openInterest {
		if row.ConditionID == "GLOBAL" {
			t.Fatalf("oi returned the platform-wide GLOBAL row: %+v", row)
		}
	}

	holders, err := c.GetHoldersContext(ctx, conditionIDs[:3], 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Each binary condition contributes one entry per outcome token.
	if len(holders) < 4 {
		t.Errorf("holders groups=%d for 3 conditions, want more than one condition's worth", len(holders))
	}
}
