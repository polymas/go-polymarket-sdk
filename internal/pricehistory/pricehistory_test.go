package pricehistory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchFollowsCursorAndSendsWindow(t *testing.T) {
	var queries []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := map[string]string{}
		for k := range r.URL.Query() {
			q[k] = r.URL.Query().Get(k)
		}
		queries = append(queries, q)
		if r.URL.Path != "/v2/prices-history" {
			http.NotFound(w, r)
			return
		}
		if q["cursor"] == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data":       []map[string]any{{"timestamp": 100, "price": 0.5, "resolution_seconds": 300}},
				"pagination": map[string]any{"has_more": true, "next_cursor": "c2"},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data":       []map[string]any{{"timestamp": 400, "price": 0.6, "resolution_seconds": 0}},
			"pagination": map[string]any{"has_more": false, "next_cursor": nil},
		})
	}))
	defer server.Close()

	points, err := Fetch(context.Background(), server.URL, Query{TokenID: "123", Start: 50, End: 500, BucketSeconds: 300})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(points) != 2 || points[0].Timestamp != 100 || points[1].Price != 0.6 {
		t.Fatalf("points = %+v", points)
	}
	if len(queries) != 2 || queries[1]["cursor"] != "c2" {
		t.Fatalf("queries = %+v", queries)
	}
	first := queries[0]
	if first["token_id"] != "123" || first["start"] != "50" || first["end"] != "500" || first["bucket_seconds"] != "300" {
		t.Fatalf("first query = %+v", first)
	}
}

func TestFetchRequiresTokenID(t *testing.T) {
	if _, err := Fetch(context.Background(), "http://unused", Query{Interval: "1d"}); err == nil {
		t.Fatal("expected an error for empty token id")
	}
}
