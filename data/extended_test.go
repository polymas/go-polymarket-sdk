package data

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/polymas/go-polymarket-sdk/types"
)

const (
	testUser = types.EthAddress("0x1111111111111111111111111111111111111111")
	testCond = "0x0000000000000000000000000000000000000000000000000000000000000001"
)

func positionRow(token string, status string) string {
	return `{"proxy_wallet":"0x2222222222222222222222222222222222222222","token_id":"` + token + `","condition_id":"` + testCond +
		`","current_size":3,"avg_price":0.4,"current_price":0.5,"current_value":1.5,"unrealized_pnl":0.3,"total_size":3,"realized_pnl":0.1,"total_pnl":0.4,` +
		`"percent_realized_pnl":5,"status":"` + status + `","outcome":"Yes","outcome_index":0,"opposite_outcome":"No","opposite_token_id":"9",` +
		`"title":"T","slug":"s","event_id":"7","event_slug":"e","end_date":"2026-12-01","last_event_at":1700000000,"name":"n"}`
}

// TestDataV2Endpoints 用模拟服务器检查每个迁移后方法的路径、参数和解析结果。
func TestDataV2Endpoints(t *testing.T) {
	queries := map[string]url.Values{}
	mux := http.NewServeMux()
	handle := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			queries[path] = r.URL.Query()
			_, _ = w.Write([]byte(body))
		})
	}
	handle("/v2/status", `{"data":{"computed_at":"2026-11-05T03:15:30Z","age_seconds":12,"serving":{"lag_seconds":2,"worst":"pnl","mechanisms":[{"name":"pnl","age_seconds":0,"blocks_behind":2}]},"ingestion":{"cursors":201,"network":"polygon","chain_id":137,"max_synced_block":5,"min_synced_block":4,"most_lagged":{"source":"x","block":4,"behind_max":1},"lagging":[]}}}`)
	handle("/v2/approvals", `{"data":{"address":"0x1111111111111111111111111111111111111111","chain_id":137,"checked_at":"now","contracts":[{"id":"x","feature":"trading","token":"0x1","spender":"0x2","standard":"ERC20","amount":"max","approved":true}]}}`)
	handle("/v2/activity/combos", `{"data":[{"id":"0xab-1","type":"SPLIT","proxy_wallet":"0x1111111111111111111111111111111111111111","combo_condition_id":"0x03aa","combo_position_id":"5","amount_usdc":2.5,"payout_usdc":null,"block_number":9,"timestamp":10,"transaction_hash":"0xab","legs":[{"leg_index":0,"leg_position_id":"1","leg_condition_id":"0x02","leg_outcome_index":0,"leg_outcome_label":"Yes","leg_status":"OPEN","leg_resolved_at":null,"leg_current_price":0.305,"market":{"market_id":"6","slug":"s","title":"t","outcomes":["Yes","No"],"line":null,"tags":[],"event":{"event_id":"1"}}}]}],"pagination":{"limit":1,"offset":0,"has_more":true,"next_cursor":"n1"}}`)
	handle("/v2/positions/combos", `{"data":[{"combo_condition_id":"0x03aa","combo_position_id":"5","outcome_index":0,"outcome_label":"Yes","proxy_wallet":"0x1111111111111111111111111111111111111111","current_size":73982.2,"entry_avg_price_usdc":0.06,"entry_cost_usdc":4776.5,"gross_entry_cost_usdc":5000,"entry_fees_usdc":223.4,"realized_payout_usdc":0,"status":"OPEN","redeemable":false,"first_entry_at":"2026-11-04T22:42:34Z","resolved_at":null,"legs_total":4,"legs_resolved":0,"legs_pending":4,"legs":[],"updated_at":"x","updated_at_micros":1}],"pagination":{"limit":1,"offset":0,"has_more":false,"next_cursor":null}}`)
	handle("/v2/holders", `{"data":[{"token_id":"1","holders":[{"proxy_wallet":"0x1111111111111111111111111111111111111111","token_id":"1","amount":2.5,"outcome_index":0,"display_username_public":true}]}],"pagination":{"limit":20,"offset":0,"has_more":true,"next_cursor":"h"}}`)
	handle("/v2/user-stats", `{"data":{"proxy_wallet":"0x1111111111111111111111111111111111111111","trades":1471,"biggest_win":1.5,"views":3,"join_date":17,"all_time_pnl":{"realized_pnl":1}}}`)
	handle("/v2/oi", `{"data":[{"condition_id":"`+testCond+`","value":1.5}]}`)
	handle("/v2/live-volume", `{"data":{"taker_volume_total":3,"conditions":[{"condition_id":"`+testCond+`","taker_volume":3}]}}`)
	handle("/v2/value", `{"data":{"proxy_wallet":"0x1111111111111111111111111111111111111111","value":406935.0001}}`)
	handle("/v2/builders/leaderboard", `{"data":[{"rank":1,"builder_name":"b","builder_code":"0xc","profile_image":"i","verified":true,"volume":3,"active_users":2}],"pagination":{"limit":1,"offset":0,"has_more":false,"next_cursor":null}}`)
	handle("/v2/builders/volume", `{"data":[{"date":"2026-11-05","rank":1,"builder_name":"b","builder_code":"0xc","profile_image":"i","verified":true,"volume":3,"active_users":2}]}`)
	mux.HandleFunc("/v2/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		queries["/v2/leaderboard"] = q
		if q.Get("user") != "" {
			_, _ = w.Write([]byte(`{"data":{"user_id":"0x1111111111111111111111111111111111111111","pnl":-2,"volume":9,"rank_pnl":291623,"rank_volume":5,"user_name":"u","profile_image":"","x_username":"","verified":false}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"rank":1,"user_id":"0x9f2fe025f84839ca81dd8e0338892605702d2ca8","pnl":12,"volume":4,"user_name":"s","profile_image":"","x_username":"","verified":false}],"pagination":{"limit":1,"offset":0,"has_more":true,"next_cursor":"l"}}`))
	})
	mux.HandleFunc("/v2/positions", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		queries["/v2/positions?"+q.Get("status")] = q
		status := q.Get("status")
		if status == "" {
			status = "OPEN"
		}
		_, _ = w.Write([]byte(`{"data":[` + positionRow("1", status) + `,` + positionRow("2", status) + `],"pagination":{"limit":2,"offset":0,"has_more":false,"next_cursor":null}}`))
	})

	server := httptest.NewServer(mux)
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}
	ctx := context.Background()

	health, err := c.GetHealthContext(ctx)
	if err != nil || health.AgeSeconds != 12 || health.Ingestion.ChainID != 137 || len(health.Serving.Mechanisms) != 1 || health.Ingestion.MostLagged == nil {
		t.Fatalf("health=%+v err=%v", health, err)
	}

	if _, err := c.GetAccountingSnapshotContext(ctx, testUser); !errors.Is(err, ErrEndpointRetired) {
		t.Fatalf("snapshot err=%v, want ErrEndpointRetired", err)
	}
	if _, err := c.GetRevisionsContext(ctx, types.Keccak256(testCond), 10); !errors.Is(err, ErrEndpointRetired) {
		t.Fatalf("revisions err=%v, want ErrEndpointRetired", err)
	}

	approvals, err := c.GetApprovalsContext(ctx, testUser)
	if err != nil || approvals.ChainID != 137 || approvals.CheckedAt != "now" || len(approvals.Contracts) != 1 || approvals.Contracts[0].Amount != "max" {
		t.Fatalf("approvals=%+v err=%v", approvals, err)
	}

	acts, err := c.GetComboActivityContext(ctx, testUser, ComboActivityOptions{ConditionIDs: []string{"0x03aa", "0x03bb"}, Limit: 5000, Cursor: "c0"})
	if err != nil || len(acts.Data) != 1 || acts.Pagination.NextCursor != "n1" || *acts.Data[0].AmountUSDC != 2.5 ||
		acts.Data[0].TxHash != "0xab" || acts.Data[0].Legs[0].CurrentPrice != 0.305 || acts.Data[0].ProxyWallet != testUser {
		t.Fatalf("combo activity=%+v err=%v", acts, err)
	}
	expectQuery(t, queries["/v2/activity/combos"], map[string]string{"user": string(testUser), "condition": "0x03aa,0x03bb", "limit": "1000", "cursor": "c0"})

	after := int64(100)
	combos, err := c.GetComboPositionsContext(ctx, testUser, ComboPositionsOptions{Status: "OPEN", SortBy: "UPDATED", SortDirection: "ASC", UpdatedAfter: &after})
	if err != nil || len(combos.Data) != 1 || combos.Data[0].SharesBalance != 73982.2 || combos.Data[0].GrossEntryCostUSDC != 5000 || combos.Pagination.NextCursor != "" {
		t.Fatalf("combo positions=%+v err=%v", combos, err)
	}
	expectQuery(t, queries["/v2/positions/combos"], map[string]string{"user": string(testUser), "status": "OPEN", "sort_by": "UPDATED", "sort_direction": "ASC", "updated_after": "100"})

	holders, err := c.GetHoldersContext(ctx, []string{"c1", "c2"}, 0, 1)
	if err != nil || len(holders) != 1 || holders[0].TokenID != "1" || holders[0].Holders[0].Amount != 2.5 || !holders[0].Holders[0].DisplayUsernamePublic {
		t.Fatalf("holders=%+v err=%v", holders, err)
	}
	expectQuery(t, queries["/v2/holders"], map[string]string{"condition": "c1,c2", "limit": "20", "min_balance": "1"})

	traded, err := c.GetTradedMarketsContext(ctx, testUser)
	if err != nil || traded.Traded != 1471 || traded.User != testUser {
		t.Fatalf("traded=%+v err=%v", traded, err)
	}

	oi, err := c.GetOpenInterestContext(ctx, []string{testCond})
	if err != nil || len(oi) != 1 || oi[0].Value != 1.5 || string(oi[0].ConditionID) != testCond {
		t.Fatalf("oi=%+v err=%v", oi, err)
	}

	live, err := c.GetLiveVolumeContext(ctx, 42)
	if err != nil || len(live) != 1 || live[0].Total != 3 || len(live[0].Markets) != 1 || live[0].Markets[0].Value != 3 {
		t.Fatalf("live=%+v err=%v", live, err)
	}
	expectQuery(t, queries["/v2/live-volume"], map[string]string{"event_id": "42"})

	values, err := c.GetValueContext(ctx, testUser, nil)
	if err != nil || len(values) != 1 || values[0].Value != 406935.0001 || values[0].User != testUser {
		t.Fatalf("value=%+v err=%v", values, err)
	}
	if queries["/v2/value"].Has("condition") {
		t.Fatalf("value without conditions sent condition: %v", queries["/v2/value"])
	}

	closed, err := c.GetClosedPositionsContext(ctx, testUser, ClosedPositionsOptions{SortBy: "REALIZEDPNL", ConditionIDs: []string{"a", "b"}, EventIDs: []int{1, 2}, Title: "x", Limit: 1})
	if err != nil || len(closed) != 1 || closed[0].Timestamp != 1700000000 || closed[0].TotalBought != 3 || closed[0].RealizedPnL != 0.1 || closed[0].ComplementaryTokenID != "9" {
		t.Fatalf("closed=%+v err=%v", closed, err)
	}
	expectQuery(t, queries["/v2/positions?CLOSED"], map[string]string{"user": string(testUser), "status": "CLOSED", "sort_by": "REALIZED_PNL", "condition": "a,b", "event_id": "1,2", "title": "x", "limit": "1"})

	other, err := c.GetOtherPositionsContext(ctx, 7, testUser)
	if err != nil || len(other) != 1 || other[0].Size != 6 || other[0].EventID != 7 {
		t.Fatalf("other=%+v err=%v", other, err)
	}
	expectQuery(t, queries["/v2/positions?"], map[string]string{"user": string(testUser), "event_id": "7"})

	market, err := c.GetMarketPositionsContext(ctx, types.Keccak256(testCond), MarketPositionsOptions{})
	if err != nil || len(market) != 2 || len(market[0].Positions) != 2 || market[0].Positions[0].Status != types.PositionStatusOpen ||
		market[0].Positions[1].Status != types.PositionStatusClosed || market[0].Positions[0].Size != 3 || market[0].Positions[0].CashPnL != 0.3 {
		t.Fatalf("market positions=%+v err=%v", market, err)
	}
	for _, status := range []string{"OPEN", "CLOSED"} {
		q := queries["/v2/positions?"+status]
		expectQuery(t, q, map[string]string{"condition": testCond, "status": status, "sort_by": "TOTAL_PNL", "sort_direction": "DESC", "limit": "50"})
		if q.Has("user") {
			t.Fatalf("market-anchored positions sent user: %v", q)
		}
	}

	builders, err := c.GetBuilderLeaderboardContext(ctx, BuilderLeaderboardOptions{TimePeriod: LeaderboardWeek, Limit: 1})
	if err != nil || len(builders) != 1 || builders[0].Rank != 1 || builders[0].Builder != "b" || builders[0].BuilderLogo != "i" {
		t.Fatalf("builders=%+v err=%v", builders, err)
	}
	expectQuery(t, queries["/v2/builders/leaderboard"], map[string]string{"time_period": "WEEK", "limit": "1"})

	volume, err := c.GetBuilderVolumeContext(ctx, LeaderboardMonth)
	if err != nil || len(volume) != 1 || volume[0].Date != "2026-11-05" || volume[0].Rank != 1 {
		t.Fatalf("builder volume=%+v err=%v", volume, err)
	}
	expectQuery(t, queries["/v2/builders/volume"], map[string]string{"interval": "MONTH"})

	traders, err := c.GetTraderLeaderboardContext(ctx, TraderLeaderboardOptions{OrderBy: "VOL", Limit: 1})
	if err != nil || len(traders) != 1 || traders[0].Rank != 1 || traders[0].PnL != 12 || traders[0].ProxyWallet == "" {
		t.Fatalf("traders=%+v err=%v", traders, err)
	}
	expectQuery(t, queries["/v2/leaderboard"], map[string]string{"sort_by": "VOLUME", "category": "OVERALL", "time_period": "DAY", "limit": "1"})

	user := testUser
	me, err := c.GetTraderLeaderboardContext(ctx, TraderLeaderboardOptions{User: &user})
	if err != nil || len(me) != 1 || me[0].Rank != 291623 || me[0].RankVolume != 5 {
		t.Fatalf("trader self=%+v err=%v", me, err)
	}
}

func expectQuery(t *testing.T, q url.Values, want map[string]string) {
	t.Helper()
	for key, value := range want {
		if got := q.Get(key); got != value {
			t.Errorf("%s = %q, want %q (query %v)", key, got, value, q)
		}
	}
	for _, banned := range []string{"offset", "market", "market_id"} {
		if q.Has(banned) {
			t.Errorf("query contains v1 parameter %q, v2 rejects it: %v", banned, q)
		}
	}
}

var _ Client = (*polymarketDataClient)(nil)

// TestDataEmptyIDsSkipRequest guards the fail-open trap: /v2/oi reads an empty
// `condition` as "no filter" and answers {"condition_id":"GLOBAL"} with the
// platform-wide total, which a caller reading result[0].Value would take for a
// per-market number. Empty input must never reach the wire.
func TestDataEmptyIDsSkipRequest(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"data":[{"condition_id":"GLOBAL","value":350136261.40211517}]}`))
	}))
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}
	ctx := context.Background()

	for _, ids := range [][]string{nil, {}, {""}, {"", "   ", "\t"}} {
		openInterest, err := c.GetOpenInterestContext(ctx, ids)
		if err != nil || len(openInterest) != 0 {
			t.Errorf("oi(%q)=%v err=%v, want empty", ids, openInterest, err)
		}
		holders, err := c.GetHoldersContext(ctx, ids, 20, 1)
		if err != nil || len(holders) != 0 {
			t.Errorf("holders(%q)=%v err=%v, want empty", ids, holders, err)
		}
	}
	if requests != 0 {
		t.Errorf("requests=%d, want 0", requests)
	}
}

// TestDataCSVBatching checks that id lists longer than the v2 limit of 20 are
// split across requests, joined with commas, and the responses concatenated.
func TestDataCSVBatching(t *testing.T) {
	var (
		mu      sync.Mutex
		batches []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.Query()["condition"]) != 1 {
			t.Errorf("condition must be one comma-joined value: %v", r.URL.Query())
		}
		cond := r.URL.Query().Get("condition")
		mu.Lock()
		batches = append(batches, cond)
		mu.Unlock()
		rows := make([]string, 0)
		for _, id := range strings.Split(cond, ",") {
			rows = append(rows, `{"condition_id":"`+id+`","value":1}`)
		}
		_, _ = w.Write([]byte(`{"data":[` + strings.Join(rows, ",") + "]}"))
	}))
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}

	ids := make([]string, maxIDsPerRequest*2+3)
	for i := range ids {
		ids[i] = "0x" + strconv.Itoa(i)
	}
	ids = append(ids, "", "  ") // 空白项被丢弃
	openInterest, err := c.GetOpenInterestContext(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 3 {
		t.Fatalf("batches=%d, want 3", len(batches))
	}
	// 批次并发发出，到达服务器的顺序不固定，所以按大小统计。
	sizes := make([]int, 0, len(batches))
	for _, batch := range batches {
		sizes = append(sizes, len(strings.Split(batch, ",")))
	}
	sort.Ints(sizes)
	if want := []int{3, maxIDsPerRequest, maxIDsPerRequest}; !reflect.DeepEqual(sizes, want) {
		t.Errorf("batch sizes=%v, want %v", sizes, want)
	}
	if len(openInterest) != maxIDsPerRequest*2+3 {
		t.Fatalf("open interest rows=%d, want %d", len(openInterest), maxIDsPerRequest*2+3)
	}
	// 结果顺序必须与输入顺序相同，与批次完成顺序无关。
	for i, row := range openInterest {
		if string(row.ConditionID) != ids[i] {
			t.Fatalf("row %d condition=%s, want %s", i, row.ConditionID, ids[i])
		}
	}

	// GetValue 也按 20 个一批，GetTotalValue 合计所有批次。
	valueBatches := 0
	valueServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		valueBatches++
		_, _ = w.Write([]byte(`{"data":{"proxy_wallet":"0x1111111111111111111111111111111111111111","value":1.25}}`))
	}))
	defer valueServer.Close()
	vc := &polymarketDataClient{baseURL: valueServer.URL}
	total, err := vc.GetTotalValueContext(context.Background(), testUser, ids)
	if err != nil || valueBatches != 3 || total != 3.75 {
		t.Fatalf("total=%v batches=%d err=%v", total, valueBatches, err)
	}
}

// TestOpenInterestBatchesRunConcurrently 确认各批同时发出：每个请求都要等到
// 3 个批次全部到达才返回，顺序请求会卡住直到超时。
func TestOpenInterestBatchesRunConcurrently(t *testing.T) {
	var arrived sync.WaitGroup
	arrived.Add(3)
	release := make(chan struct{})
	go func() { arrived.Wait(); close(release) }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived.Done()
		select {
		case <-release:
		case <-time.After(2 * time.Second):
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}
	ids := make([]string, maxIDsPerRequest*2+1)
	for i := range ids {
		ids[i] = "0x" + strconv.Itoa(i)
	}
	if _, err := c.GetOpenInterestContext(context.Background(), ids); err != nil {
		t.Fatalf("batches were not concurrent: %v", err)
	}
}

// TestOpenInterestBatchErrorFailsWhole 确认任一批失败时整个调用返回错误。
func TestOpenInterestBatchErrorFailsWhole(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Query().Get("condition"), "0x40") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"bad"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}
	ids := make([]string, maxIDsPerRequest*2+1)
	for i := range ids {
		ids[i] = "0x" + strconv.Itoa(i)
	}
	if rows, err := c.GetOpenInterestContext(context.Background(), ids); err == nil {
		t.Fatalf("want error, got %d rows", len(rows))
	}
}

// TestCollectPagesStopsAtMax 确认翻页在取满 max 行时停止，并截断多取的行。
func TestCollectPagesStopsAtMax(t *testing.T) {
	calls := 0
	rows, err := collectPages(context.Background(), 3, func(cursor string, limit int) (*types.DataPage[int], error) {
		calls++
		if calls == 1 && (cursor != "" || limit != 3) {
			t.Fatalf("first call cursor=%q limit=%d", cursor, limit)
		}
		return &types.DataPage[int]{Data: []int{calls, calls}, Pagination: types.DataPagination{NextCursor: "next" + strconv.Itoa(calls)}}, nil
	})
	if err != nil || calls != 2 || len(rows) != 3 {
		t.Fatalf("rows=%v calls=%d err=%v", rows, calls, err)
	}
}
