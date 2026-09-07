package data

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/polymas/go-polymarket-sdk/types"
)

func TestDataExtendedEndpoints(t *testing.T) {
	user := types.EthAddress("0x1111111111111111111111111111111111111111")
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"data":"OK"}`)) })
	mux.HandleFunc("/v1/accounting/snapshot", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("user") != string(user) {
			t.Errorf("user=%s", r.URL.Query().Get("user"))
		}
		_, _ = w.Write([]byte("PK\x03\x04zip"))
	})
	mux.HandleFunc("/v1/approvals", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"address":"0x1111111111111111111111111111111111111111","chainId":137,"checkedAt":"now","contracts":[{"id":"x","approved":true}]}`))
	})
	mux.HandleFunc("/v1/activity/combos", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("limit") != "500" || q.Get("offset") != "10000" || len(q["market_id"]) != 2 {
			t.Errorf("combo activity query=%v", q)
		}
		_, _ = w.Write([]byte(`{"activity":[],"pagination":{"limit":500,"offset":10000,"has_more":false,"next_cursor":""}}`))
	})
	mux.HandleFunc("/v1/positions/combos", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("sort") != "current_value_desc" || len(q["status"]) != 2 {
			t.Errorf("combo positions query=%v", q)
		}
		_, _ = w.Write([]byte(`{"combos":[],"pagination":{"limit":20,"offset":0,"has_more":false,"next_cursor":""}}`))
	})
	mux.HandleFunc("/holders", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query()["market"]; len(got) != 1 || got[0] != "c1,c2" {
			t.Errorf("market=%v", got)
		}
		_, _ = w.Write([]byte(`[{"token":"1","holders":[{"proxyWallet":"0x1111111111111111111111111111111111111111","asset":"1","amount":2.5}]}]`))
	})
	mux.HandleFunc("/v1/builders/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("timePeriod") != "DAY" || q.Get("limit") != "50" || q.Get("offset") != "1000" {
			t.Errorf("builder query=%v", q)
		}
		_, _ = w.Write([]byte(`[{"rank":"1","builder":"b","volume":3}]`))
	})
	mux.HandleFunc("/positions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("includeArchived") != "true" {
			t.Errorf("positions query=%v", r.URL.Query())
		}
		_, _ = w.Write([]byte(`[{"proxyWallet":"0x1111111111111111111111111111111111111111","asset":"1","conditionId":"0x0000000000000000000000000000000000000000000000000000000000000001","grossInitialValue":12.5,"entryFeesUsdc":0.2,"endDate":""}]`))
	})

	server := httptest.NewServer(mux)
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}
	if health, err := c.GetHealthContext(context.Background()); err != nil || health.Data != "OK" {
		t.Fatalf("health=%+v err=%v", health, err)
	}
	if snapshot, err := c.GetAccountingSnapshotContext(context.Background(), user); err != nil || string(snapshot) != "PK\x03\x04zip" {
		t.Fatalf("snapshot=%q err=%v", snapshot, err)
	}
	if approvals, err := c.GetApprovalsContext(context.Background(), user); err != nil || len(approvals.Contracts) != 1 {
		t.Fatalf("approvals=%+v err=%v", approvals, err)
	}
	if _, err := c.GetComboActivityContext(context.Background(), user, ComboActivityOptions{MarketIDs: []string{"m1", "m2"}, Limit: 999, Offset: 99999}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetComboPositionsContext(context.Background(), user, ComboPositionsOptions{Statuses: []string{"OPEN", "PARTIAL"}}); err != nil {
		t.Fatal(err)
	}
	holders, err := c.GetHoldersContext(context.Background(), []string{"c1", "c2"}, 20, 1)
	if err != nil || len(holders) != 1 || len(holders[0].Holders) != 1 {
		t.Fatalf("holders=%+v err=%v", holders, err)
	}
	builders, err := c.GetBuilderLeaderboardContext(context.Background(), BuilderLeaderboardOptions{Limit: 100, Offset: 2000})
	if err != nil || len(builders) != 1 {
		t.Fatalf("builders=%+v err=%v", builders, err)
	}
	positions, err := c.GetPositionsContext(context.Background(), user, WithPositionsIncludeArchived(true))
	if err != nil || len(positions) != 1 || positions[0].GrossInitialValue != 12.5 || positions[0].EntryFeesUSDC != 0.2 {
		t.Fatalf("positions=%+v err=%v", positions, err)
	}
}

var _ Client = (*polymarketDataClient)(nil)

// TestDataCSVQueryParams pins the comma-separated encoding data-api requires
// for /oi, /holders and /closed-positions. Repeated parameters answer 200 while
// silently dropping every id but the last, so a regression here loses data
// without any error surfacing.
func TestDataCSVQueryParams(t *testing.T) {
	user := types.EthAddress("0x1111111111111111111111111111111111111111")
	var oiMarkets, holderMarkets, closedMarkets, closedEvents []string
	mux := http.NewServeMux()
	mux.HandleFunc("/oi", func(w http.ResponseWriter, r *http.Request) {
		oiMarkets = append(oiMarkets, r.URL.Query()["market"]...)
		_, _ = w.Write([]byte(`[{"market":"0x0000000000000000000000000000000000000000000000000000000000000001","value":1.5}]`))
	})
	mux.HandleFunc("/holders", func(w http.ResponseWriter, r *http.Request) {
		holderMarkets = append(holderMarkets, r.URL.Query()["market"]...)
		_, _ = w.Write([]byte(`[{"token":"1","holders":[]}]`))
	})
	mux.HandleFunc("/closed-positions", func(w http.ResponseWriter, r *http.Request) {
		closedMarkets = append(closedMarkets, r.URL.Query()["market"]...)
		closedEvents = append(closedEvents, r.URL.Query()["eventId"]...)
		_, _ = w.Write([]byte(`[]`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}
	ctx := context.Background()

	if _, err := c.GetOpenInterestContext(ctx, []string{"a", "b", "c"}); err != nil {
		t.Fatal(err)
	}
	if len(oiMarkets) != 1 || oiMarkets[0] != "a,b,c" {
		t.Errorf("oi market=%v, want one comma-joined value", oiMarkets)
	}
	if _, err := c.GetHoldersContext(ctx, []string{"a", "b"}, 20, 1); err != nil {
		t.Fatal(err)
	}
	if len(holderMarkets) != 1 || holderMarkets[0] != "a,b" {
		t.Errorf("holders market=%v, want one comma-joined value", holderMarkets)
	}
	if _, err := c.GetClosedPositionsContext(ctx, user, ClosedPositionsOptions{ConditionIDs: []string{"a", "b"}, EventIDs: []int{1, 2}}); err != nil {
		t.Fatal(err)
	}
	if len(closedMarkets) != 1 || closedMarkets[0] != "a,b" {
		t.Errorf("closed market=%v, want one comma-joined value", closedMarkets)
	}
	if len(closedEvents) != 1 || closedEvents[0] != "1,2" {
		t.Errorf("closed eventId=%v, want one comma-joined value", closedEvents)
	}

	// Blank entries are dropped rather than widening the query.
	oiMarkets = nil
	if _, err := c.GetOpenInterestContext(ctx, []string{"a", "", "  ", "b"}); err != nil {
		t.Fatal(err)
	}
	if len(oiMarkets) != 1 || oiMarkets[0] != "a,b" {
		t.Errorf("oi market=%v, want blanks dropped", oiMarkets)
	}

	// Optional filters are omitted entirely when empty, not sent blank.
	closedMarkets, closedEvents = nil, nil
	if _, err := c.GetClosedPositionsContext(ctx, user, ClosedPositionsOptions{}); err != nil {
		t.Fatal(err)
	}
	if len(closedMarkets) != 0 || len(closedEvents) != 0 {
		t.Errorf("closed filters market=%v eventId=%v, want both absent", closedMarkets, closedEvents)
	}
}

// TestDataEmptyIDsSkipRequest guards the fail-open trap: /oi reads an empty
// `market` as "no filter" and answers {"market":"GLOBAL"} with the platform-wide
// total, which a caller reading result[0].Value would take for a per-market
// number. Empty input must never reach the wire.
func TestDataEmptyIDsSkipRequest(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`[{"market":"GLOBAL","value":350136261.40211517}]`))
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

// TestDataCSVBatching checks that id lists longer than one batch are split
// across requests and the responses concatenated.
func TestDataCSVBatching(t *testing.T) {
	var batches []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		market := r.URL.Query().Get("market")
		batches = append(batches, market)
		rows := make([]string, 0, len(strings.Split(market, ",")))
		for _, id := range strings.Split(market, ",") {
			rows = append(rows, `{"market":"`+id+`","value":1}`)
		}
		_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
	}))
	defer server.Close()
	c := &polymarketDataClient{baseURL: server.URL}

	ids := make([]string, maxIDsPerCSVRequest*2+3)
	for i := range ids {
		ids[i] = "0x" + strconv.Itoa(i)
	}
	openInterest, err := c.GetOpenInterestContext(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 3 {
		t.Fatalf("batches=%d, want 3", len(batches))
	}
	for i, batch := range batches {
		want := maxIDsPerCSVRequest
		if i == 2 {
			want = 3
		}
		if got := len(strings.Split(batch, ",")); got != want {
			t.Errorf("batch %d has %d ids, want %d", i, got, want)
		}
	}
	if len(openInterest) != len(ids) {
		t.Fatalf("open interest rows=%d, want %d", len(openInterest), len(ids))
	}
	for i, row := range openInterest {
		if string(row.ConditionID) != ids[i] {
			t.Errorf("row %d = %s, want %s", i, row.ConditionID, ids[i])
		}
	}
}
