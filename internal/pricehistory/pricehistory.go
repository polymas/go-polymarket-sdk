// Package pricehistory 封装 Data API GET /v2/prices-history。
//
// CLOB 的 GET /prices-history 在 2026-12-11 下线（返回 410），这个接口是官方
// 指定的替代。data 包和 clob 包共用这里的实现。
package pricehistory

import (
	"context"
	"fmt"
	"strconv"

	http "github.com/polymas/go-polymarket-sdk/internal/transport"
)

const (
	path = "/v2/prices-history"
	// maxPages 防止服务端游标异常时无限翻页。每页默认 10000 个点。
	maxPages = 200
)

// Point 是一个价格点。ResolutionSeconds 是这个点实际使用的粒度；最新的一个点
// 是当前价格，粒度为 0。
type Point struct {
	Timestamp         int64   `json:"timestamp"`
	Price             float64 `json:"price"`
	ResolutionSeconds int     `json:"resolution_seconds"`
}

// Query 是查询参数。时间窗口有三种形式，至少给一种：Interval；Start（End 可
// 选）；AsOf。
type Query struct {
	TokenID       string
	Interval      string // max, all, 1m, 1w, 1d, 6h, 1h
	Start         int64  // Unix 秒
	End           int64  // Unix 秒
	AsOf          int64  // Unix 秒
	BucketSeconds int    // 粒度（秒）。服务端对每个窗口有最小值限制
}

type page struct {
	Data       []Point `json:"data"`
	Pagination struct {
		HasMore    bool    `json:"has_more"`
		NextCursor *string `json:"next_cursor"`
	} `json:"pagination"`
}

// Fetch 取回窗口内的全部价格点，按游标自动翻页。
func Fetch(ctx context.Context, baseURL string, q Query) ([]Point, error) {
	if q.TokenID == "" {
		return nil, fmt.Errorf("token id is required")
	}
	params := map[string]string{"token_id": q.TokenID}
	if q.Interval != "" {
		params["interval"] = q.Interval
	}
	if q.Start > 0 {
		params["start"] = strconv.FormatInt(q.Start, 10)
	}
	if q.End > 0 {
		params["end"] = strconv.FormatInt(q.End, 10)
	}
	if q.AsOf > 0 {
		params["as_of"] = strconv.FormatInt(q.AsOf, 10)
	}
	if q.BucketSeconds > 0 {
		params["bucket_seconds"] = strconv.Itoa(q.BucketSeconds)
	}

	points := make([]Point, 0)
	for i := 0; i < maxPages; i++ {
		result, err := http.GetContext[page](ctx, baseURL, path, params, http.WithService("data"))
		if err != nil {
			return nil, fmt.Errorf("failed to get prices history: %w", err)
		}
		points = append(points, result.Data...)
		next := ""
		if result.Pagination.NextCursor != nil {
			next = *result.Pagination.NextCursor
		}
		if !result.Pagination.HasMore || next == "" || next == params["cursor"] {
			return points, nil
		}
		params["cursor"] = next
	}
	return points, fmt.Errorf("prices history exceeded %d pages; narrow the time window", maxPages)
}
