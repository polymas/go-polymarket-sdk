package data

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/polymas/go-polymarket-sdk/types"
)

func TestGetTradesV2QueryContract(t *testing.T) {
	queries := make(chan url.Values, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/trades" {
			t.Errorf("path = %q, want /v2/trades", r.URL.Path)
		}
		queries <- r.URL.Query()
		_, _ = w.Write([]byte(`{"data":[{"proxy_wallet":"0x1111111111111111111111111111111111111111","side":"BUY","token_id":"7","condition_id":"0x0000000000000000000000000000000000000000000000000000000000000001","size":2,"price":0.5,"timestamp":1700000000,"outcome_index":0,"transaction_hash":"0xab"}],"pagination":{"limit":10,"offset":0,"has_more":true,"next_cursor":"c1"}}`))
	}))
	defer server.Close()
	client := &polymarketDataClient{baseURL: server.URL}

	page, err := client.GetTrades(10, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 1 || page.Data[0].TokenID != "7" || page.Data[0].ConditionID == "" ||
		page.Data[0].TransactionHash != "0xab" || page.Pagination.NextCursor != "c1" || !page.Pagination.HasMore {
		t.Fatalf("decoded page = %+v", page)
	}
	defaultQuery := <-queries
	if defaultQuery.Get("taker_only") != "true" || defaultQuery.Get("limit") != "10" {
		t.Fatalf("default query = %v", defaultQuery)
	}
	for _, key := range []string{"start", "end", "offset", "cursor"} {
		if defaultQuery.Has(key) {
			t.Fatalf("default query unexpectedly contains %s: %v", key, defaultQuery)
		}
	}

	start := time.Unix(1_700_000_000, 0)
	end := time.Unix(1_700_003_600, 0)
	amount := 1.5
	if _, err := client.GetTrades(20_000, "c1",
		WithTradesTakerOnly(false),
		WithTradesDateRange(&start, &end),
		WithTradesFilter("CASH", &amount),
		WithTradesConditionID([]string{"0xa", "0xb"}),
		WithTradesEventID([]int{1, 2}),
	); err != nil {
		t.Fatal(err)
	}
	windowQuery := <-queries
	for key, want := range map[string]string{
		"limit": "1000", "cursor": "c1", "taker_only": "false",
		"start": "1700000000", "end": "1700003600",
		"filter_type": "CASH", "filter_amount": "1.5",
		"condition": "0xa,0xb", "event_id": "1,2",
	} {
		if got := windowQuery.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if windowQuery.Has("offset") {
		t.Errorf("query must not contain offset: %v", windowQuery)
	}
}

func TestGetActivityV2QueryContract(t *testing.T) {
	user := types.EthAddress("0x1111111111111111111111111111111111111111")
	var got url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/activity" {
			t.Errorf("path = %q, want /v2/activity", r.URL.Path)
		}
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"data":[{"proxy_wallet":"0x1111111111111111111111111111111111111111","timestamp":1,"condition_id":"0x0000000000000000000000000000000000000000000000000000000000000001","type":"REDEEM","size":3,"usdc_size":3,"transaction_hash":"0xab","price":0,"token_id":"9","side":"","outcome_index":1,"event_slug":"e"}],"pagination":{"limit":5,"offset":5,"has_more":false,"next_cursor":null}}`))
	}))
	defer server.Close()
	client := &polymarketDataClient{baseURL: server.URL}

	page, err := client.GetActivity(user, 5, "cur",
		WithActivityType([]types.ActivityType{types.ActivityTypeDeposit, types.ActivityTypeTip}),
		WithActivityExcludeDepositsWithdrawals(false),
		WithActivitySort("TIMESTAMP", "ASC"),
		WithActivityConditionID("0xc"),
	)
	if err != nil {
		t.Fatal(err)
	}
	a := page.Data[0]
	if a.Type != types.ActivityTypeRedeem || a.USDCSize != 3 || a.TokenID != "9" || a.OutcomeIndex != 1 ||
		a.EventSlug != "e" || page.Pagination.NextCursor != "" || page.Pagination.HasMore {
		t.Fatalf("decoded page = %+v", page)
	}
	for key, want := range map[string]string{
		"user": string(user), "limit": "5", "cursor": "cur",
		"type": "DEPOSIT,TIP", "exclude_deposits_withdrawals": "false",
		"sort_by": "TIMESTAMP", "sort_direction": "ASC", "condition": "0xc",
	} {
		if got.Get(key) != want {
			t.Errorf("%s = %q, want %q", key, got.Get(key), want)
		}
	}
}

// TestGetPositionsWalksCursor 确认 GetPositions 跟随 next_cursor 翻完所有页，
// 且每一页都重复发送 user 和过滤参数（v2 位置游标绑定查询，缺 user 会 400）。
func TestGetPositionsWalksCursor(t *testing.T) {
	user := types.EthAddress("0x1111111111111111111111111111111111111111")
	var calls []url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/positions" {
			t.Errorf("path = %q, want /v2/positions", r.URL.Path)
		}
		q := r.URL.Query()
		calls = append(calls, q)
		row := func(token string) string {
			return `{"proxy_wallet":"0x1111111111111111111111111111111111111111","token_id":"` + token + `","condition_id":"0x0000000000000000000000000000000000000000000000000000000000000001","current_size":2.5,"current_price":0.4,"total_cost_usdc":1.2,"entry_cost_usdc":1,"entry_fees_usdc":0.2,"unrealized_pnl":0,"status":"OPEN","mergeable":true,"end_date":"1970-01-01"}`
		}
		switch q.Get("cursor") {
		case "":
			_, _ = w.Write([]byte(`{"data":[` + row("1") + `],"pagination":{"limit":1000,"offset":0,"has_more":true,"next_cursor":"p2"}}`))
		case "p2":
			_, _ = w.Write([]byte(`{"data":[` + row("2") + `],"pagination":{"limit":1000,"offset":1,"has_more":false,"next_cursor":null}}`))
		default:
			t.Errorf("unexpected cursor %q", q.Get("cursor"))
		}
	}))
	defer server.Close()
	client := &polymarketDataClient{baseURL: server.URL}

	positions, err := client.GetPositions(user,
		WithPositionsIncludeArchived(true),
		WithPositionsRedeemable(true),
		WithPositionsEventID(42),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 2 || positions[0].TokenID != "1" || positions[1].TokenID != "2" {
		t.Fatalf("positions = %+v", positions)
	}
	p := positions[0]
	if p.Size != 2.5 || p.CurrentPrice != 0.4 || p.GrossInitialValue != 1.2 || p.InitialValue != 1 ||
		p.EntryFeesUSDC != 0.2 || p.Status != types.PositionStatusOpen || !p.Mergeable || p.EndDate.Year() != 2099 {
		t.Fatalf("decoded position = %+v", p)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(calls))
	}
	for i, q := range calls {
		for key, want := range map[string]string{
			"user": string(user), "include_archived": "true", "status": "REDEEMABLE", "event_id": "42", "limit": "1000",
		} {
			if q.Get(key) != want {
				t.Errorf("call %d %s = %q, want %q", i, key, q.Get(key), want)
			}
		}
	}
}

func TestGetPositionsRejectsRepeatedCursor(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[],"pagination":{"limit":1000,"offset":0,"has_more":true,"next_cursor":"same"}}`))
	}))
	defer server.Close()
	client := &polymarketDataClient{baseURL: server.URL}
	if _, err := client.GetPositions("0x1111111111111111111111111111111111111111"); err == nil {
		t.Fatal("expected error for repeated cursor")
	}
}

func TestSumValueResponsesUsesEveryEntry(t *testing.T) {
	values := []types.ValueResponse{{Value: 1.25}, {Value: 2.75}, {Value: -0.5}}
	if got := sumValueResponses(values); got != 3.5 {
		t.Fatalf("sumValueResponses() = %v, want 3.5", got)
	}
	if got := sumValueResponses(nil); got != 0 {
		t.Fatalf("sumValueResponses(nil) = %v, want 0", got)
	}
}

func TestActivityTypedFilters(t *testing.T) {
	opts := &GetActivityOptions{}
	WithActivityType([]types.ActivityType{
		types.ActivityTypeDeposit,
		types.ActivityTypeWithdrawal,
	})(opts)
	WithActivityExcludeDepositsWithdrawals(false)(opts)

	wantTypes := []types.ActivityType{types.ActivityTypeDeposit, types.ActivityTypeWithdrawal}
	if !reflect.DeepEqual(opts.ActivityType, wantTypes) {
		t.Fatalf("ActivityType = %#v, want %#v", opts.ActivityType, wantTypes)
	}
	if opts.ExcludeDepositsWithdrawals == nil || *opts.ExcludeDepositsWithdrawals {
		t.Fatalf("ExcludeDepositsWithdrawals = %v, want false", opts.ExcludeDepositsWithdrawals)
	}
}

// TestPositionsRedeemableFalseKeepsV1Semantics 确认 WithPositionsRedeemable(false) 与 v1 相同：
// 只返回不可赎回的仓位（v2 没有该参数，SDK 在客户端过滤，且不发送 status）。
func TestPositionsRedeemableFalseKeepsV1Semantics(t *testing.T) {
	var got url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{"data":[{"token_id":"1","current_size":1,"redeemable":true,"mergeable":false},{"token_id":"2","current_size":1,"redeemable":false,"mergeable":true}],"pagination":{"limit":1000,"offset":0,"has_more":false,"next_cursor":null}}`))
	}))
	defer server.Close()
	client := &polymarketDataClient{baseURL: server.URL}

	positions, err := client.GetPositions("0x1111111111111111111111111111111111111111", WithPositionsRedeemable(false))
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].TokenID != "2" {
		t.Fatalf("positions = %+v, want only the non-redeemable row", positions)
	}
	if got.Has("status") || got.Has("redeemable") {
		t.Fatalf("query = %v, want no status/redeemable", got)
	}

	positions, err = client.GetPositions("0x1111111111111111111111111111111111111111", WithPositionsMergeable(false))
	if err != nil || len(positions) != 1 || positions[0].TokenID != "1" {
		t.Fatalf("mergeable(false) positions = %+v err=%v", positions, err)
	}
	page, err := client.GetPositionsPage("0x1111111111111111111111111111111111111111", 10, "", WithPositionsRedeemable(false))
	if err != nil || len(page.Data) != 1 || page.Data[0].TokenID != "2" {
		t.Fatalf("page = %+v err=%v", page, err)
	}
}
