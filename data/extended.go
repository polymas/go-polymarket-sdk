package data

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/polymas/go-polymarket-sdk/internal/pricehistory"
	http "github.com/polymas/go-polymarket-sdk/internal/transport"
	"github.com/polymas/go-polymarket-sdk/types"
)

// ErrEndpointRetired 表示该方法对应的 v1 端点已随 Data API v1 停用（2026-11-02），且 v2 没有替代端点。
// 返回这个错误的方法不发送网络请求。
var ErrEndpointRetired = errors.New("data api: endpoint retired with v1 and has no v2 replacement")

type LeaderboardTimePeriod string

const (
	LeaderboardDay   LeaderboardTimePeriod = "DAY"
	LeaderboardWeek  LeaderboardTimePeriod = "WEEK"
	LeaderboardMonth LeaderboardTimePeriod = "MONTH"
	LeaderboardAll   LeaderboardTimePeriod = "ALL"
)

// ComboPositionsOptions 是 /v2/positions/combos 的参数。
type ComboPositionsOptions struct {
	// Status 取值：OPEN、REDEEMABLE、PARTIAL、RESOLVED_WIN、RESOLVED_LOSS、RESOLVED_PARTIAL。
	// 为空时返回仍持有的仓位。v2 只接受一个值。
	Status string
	// SortBy 取值：FIRST_ENTRY（默认）、ENTRY_COST、CURRENT_VALUE（ENTRY_COST 的别名）、UPDATED。
	SortBy        string
	SortDirection string   // ASC 或 DESC（默认）
	ConditionIDs  []string // combo condition id，最多 20 个
	Limit         int      // 第一页大小，上限 1000；<= 0 时使用服务端默认值
	UpdatedAfter  *int64   // Unix 秒，闭区间
	UpdatedBefore *int64
	Cursor        string // 上一页的 Pagination.NextCursor
}

// ComboActivityOptions 是 /v2/activity/combos 的参数。翻页时必须传入相同的 ConditionIDs。
type ComboActivityOptions struct {
	ConditionIDs []string // combo condition id，最多 20 个
	Limit        int      // 第一页大小，上限 1000；<= 0 时使用服务端默认值
	Cursor       string   // 上一页的 Pagination.NextCursor
}

// ClosedPositionsOptions 是 GetClosedPositions 的参数，对应 /v2/positions?status=CLOSED。
type ClosedPositionsOptions struct {
	ConditionIDs []string // 最多 20 个
	Title        string
	EventIDs     []int // 最多 20 个
	// Limit 是返回的总行数，SDK 自动翻页取满。<= 0 时为 10（与 v1 默认值相同）。
	Limit int
	// SortBy 取值：REALIZED_PNL（默认）、TOTAL_PNL、TIMESTAMP 等。v1 的 REALIZEDPNL 会自动转为 REALIZED_PNL。
	SortBy        string
	SortDirection string
}

// MarketPositionsOptions 是 GetMarketPositions 的参数，对应 /v2/positions?condition=。
type MarketPositionsOptions struct {
	User *types.EthAddress // 设置后只返回该钱包在此市场的仓位
	// Status 取值：OPEN、CLOSED、ALL（默认）。ALL 时 SDK 分别查询 OPEN 和 CLOSED 后合并。
	Status        string
	SortBy        string // 默认 TOTAL_PNL
	SortDirection string // 默认 DESC
	// Limit 是每种状态返回的总行数，SDK 自动翻页取满。<= 0 时为 50。
	Limit int
}

// BuilderLeaderboardOptions 是 /v2/builders/leaderboard 的参数。
type BuilderLeaderboardOptions struct {
	TimePeriod LeaderboardTimePeriod
	// Limit 是返回的总行数，SDK 自动翻页取满。<= 0 时为 25。
	Limit int
}

// TraderLeaderboardOptions 是 /v2/leaderboard 的参数。
type TraderLeaderboardOptions struct {
	Category   string // OVERALL（默认）、Gamma 分类（例如 SPORTS）、COMBOS、ESPORTS
	TimePeriod LeaderboardTimePeriod
	OrderBy    string // PNL（默认）或 VOLUME。v1 的 VOL 会自动转为 VOLUME
	// Limit 是返回的总行数，SDK 自动翻页取满。<= 0 时为 25。
	Limit int
	// User 设置后只查询该钱包的名次，最多返回 1 行。
	User *types.EthAddress
}

// GetHealth 返回 /v2/status 的数据新鲜度。
func (c *polymarketDataClient) GetHealth() (*types.DataHealth, error) {
	return c.GetHealthContext(context.Background())
}
func (c *polymarketDataClient) GetHealthContext(ctx context.Context) (*types.DataHealth, error) {
	return getData[types.DataHealth](ctx, c.baseURL, "/v2/status", nil)
}

// GetAccountingSnapshot 总是返回 ErrEndpointRetired。
//
// Deprecated: /v1/accounting/snapshot 已停用，v2 没有替代端点（官方说明应删除这个调用）。
func (c *polymarketDataClient) GetAccountingSnapshot(user types.EthAddress) ([]byte, error) {
	return c.GetAccountingSnapshotContext(context.Background(), user)
}
func (c *polymarketDataClient) GetAccountingSnapshotContext(ctx context.Context, user types.EthAddress) ([]byte, error) {
	return nil, fmt.Errorf("GetAccountingSnapshot: %w", ErrEndpointRetired)
}

func (c *polymarketDataClient) GetApprovals(user types.EthAddress) (*types.ApprovalsResponse, error) {
	return c.GetApprovalsContext(context.Background(), user)
}
func (c *polymarketDataClient) GetApprovalsContext(ctx context.Context, user types.EthAddress) (*types.ApprovalsResponse, error) {
	return getData[types.ApprovalsResponse](ctx, c.baseURL, "/v2/approvals", map[string]string{"user": string(user)})
}

// GetComboActivity 获取一页 combo 活动。下一页把 Pagination.NextCursor 放入 options.Cursor。
func (c *polymarketDataClient) GetComboActivity(user types.EthAddress, options ComboActivityOptions) (*types.ComboActivityResponse, error) {
	return c.GetComboActivityContext(context.Background(), user, options)
}
func (c *polymarketDataClient) GetComboActivityContext(ctx context.Context, user types.EthAddress, o ComboActivityOptions) (*types.ComboActivityResponse, error) {
	params := pageParams(o.Limit, o.Cursor)
	params["user"] = string(user)
	setCSV(params, "condition", nonEmptyIDs(o.ConditionIDs))
	return http.GetContext[types.ComboActivityResponse](ctx, c.baseURL, "/v2/activity/combos", params, http.WithService("data"))
}

// GetComboPositions 获取一页 combo 仓位。下一页把 Pagination.NextCursor 放入 options.Cursor，并传入相同的其他参数。
func (c *polymarketDataClient) GetComboPositions(user types.EthAddress, options ComboPositionsOptions) (*types.ComboPositionsResponse, error) {
	return c.GetComboPositionsContext(context.Background(), user, options)
}
func (c *polymarketDataClient) GetComboPositionsContext(ctx context.Context, user types.EthAddress, o ComboPositionsOptions) (*types.ComboPositionsResponse, error) {
	params := pageParams(o.Limit, o.Cursor)
	params["user"] = string(user)
	setCSV(params, "condition", nonEmptyIDs(o.ConditionIDs))
	if o.Status != "" {
		params["status"] = o.Status
	}
	setSort(params, o.SortBy, o.SortDirection)
	if o.UpdatedAfter != nil {
		params["updated_after"] = strconv.FormatInt(*o.UpdatedAfter, 10)
	}
	if o.UpdatedBefore != nil {
		params["updated_before"] = strconv.FormatInt(*o.UpdatedBefore, 10)
	}
	return http.GetContext[types.ComboPositionsResponse](ctx, c.baseURL, "/v2/positions/combos", params, http.WithService("data"))
}

// GetHolders 返回每个 condition 各 outcome token 的最大持有人（每个 token 一组，只取第一页）。
// limit 是每个 token 的行数：<= 0 时为 20（与 v1 默认值相同），上限 1000。
// minBalance 是最小净持仓份额。conditionIDs 为空时不发送请求。
func (c *polymarketDataClient) GetHolders(conditionIDs []string, limit, minBalance int) ([]types.MarketHolders, error) {
	return c.GetHoldersContext(context.Background(), conditionIDs, limit, minBalance)
}

func (c *polymarketDataClient) GetHoldersContext(ctx context.Context, conditionIDs []string, limit, minBalance int) ([]types.MarketHolders, error) {
	ids := nonEmptyIDs(conditionIDs)
	if len(ids) == 0 {
		return []types.MarketHolders{}, nil
	}
	holders := make([]types.MarketHolders, 0, len(ids)*2)
	for _, batch := range chunkIDs(ids, maxIDsPerRequest) {
		params := map[string]string{
			"condition":   strings.Join(batch, ","),
			"limit":       strconv.Itoa(defaultInt(limit, 20, dataV2MaxLimit)),
			"min_balance": strconv.Itoa(clamp(minBalance, 0, 999999)),
		}
		page, err := http.GetContext[types.DataPage[types.MarketHolders]](ctx, c.baseURL, "/v2/holders", params, http.WithService("data"))
		if err != nil {
			return nil, err
		}
		holders = append(holders, page.Data...)
	}
	return holders, nil
}

// GetTradedMarkets 返回用户交易过的不同市场数量，来自 /v2/user-stats 的 trades 字段。
// 未知用户返回 Traded=0。
func (c *polymarketDataClient) GetTradedMarkets(user types.EthAddress) (*types.TradedMarkets, error) {
	return c.GetTradedMarketsContext(context.Background(), user)
}
func (c *polymarketDataClient) GetTradedMarketsContext(ctx context.Context, user types.EthAddress) (*types.TradedMarkets, error) {
	stats, err := c.GetUserStatsContext(ctx, user)
	if err != nil {
		return nil, err
	}
	out := &types.TradedMarkets{User: user}
	if stats != nil {
		out.User = stats.ProxyWallet
		out.Traded = stats.Trades
	}
	return out, nil
}

// GetUserStats 返回 /v2/user-stats。未知用户可能返回 nil。
func (c *polymarketDataClient) GetUserStats(user types.EthAddress) (*types.UserStats, error) {
	return c.GetUserStatsContext(context.Background(), user)
}
func (c *polymarketDataClient) GetUserStatsContext(ctx context.Context, user types.EthAddress) (*types.UserStats, error) {
	stats, err := getData[*types.UserStats](ctx, c.baseURL, "/v2/user-stats", map[string]string{"user": string(user)})
	if err != nil {
		return nil, err
	}
	return *stats, nil
}

// GetRevisions 总是返回 ErrEndpointRetired。
//
// Deprecated: /revisions 已停用，v2 没有替代端点。/v2/resolutions 返回结算状态，不是修订历史。
func (c *polymarketDataClient) GetRevisions(questionID types.Keccak256, limit int) ([]types.RevisionPayload, error) {
	return c.GetRevisionsContext(context.Background(), questionID, limit)
}
func (c *polymarketDataClient) GetRevisionsContext(ctx context.Context, questionID types.Keccak256, limit int) ([]types.RevisionPayload, error) {
	return nil, fmt.Errorf("GetRevisions: %w", ErrEndpointRetired)
}

func (c *polymarketDataClient) GetOpenInterest(conditionIDs []string) ([]types.OpenInterest, error) {
	return c.GetOpenInterestContext(context.Background(), conditionIDs)
}

// GetOpenInterestContext returns each condition's open interest. Measured
// 2026-09-07, Value is the marked-to-market USD value of user-held positions —
// the sum of shares * current outcome price over real holders — NOT cumulative
// traded volume and NOT the collateral locked in the condition.
//
// Two consequences worth knowing before comparing the number to anything else:
//
//   - It is not comparable to GammaMarket.Volume. Volume is cumulative turnover
//     while Value is a snapshot, so a market can carry $54M of volume against
//     $5.6k of open interest once its price collapses.
//   - On neg-risk markets it excludes the protocol vault that holds the minted
//     NO side, so it is far smaller than the outstanding share count suggests.
//
// /v2/oi accepts at most 20 comma-separated conditions per request (21 is a
// 400), so ids are batched. Batches run concurrently (at most
// maxConcurrentBatches in flight) so the total latency stays close to one
// request; rows keep the batch order. The first failing batch cancels the rest
// and its error is returned. An empty (or all-blank) conditionIDs makes no
// request and returns no rows, because /v2/oi without `condition` answers with
// a synthetic {"condition_id":"GLOBAL"} platform-wide total.
//
// The result may be shorter than conditionIDs: /v2/oi omits a condition
// entirely when it carries no open interest (re-measured 2026-11-05), so a
// missing row means zero, not an error. Match rows back by ConditionID.
func (c *polymarketDataClient) GetOpenInterestContext(ctx context.Context, conditionIDs []string) ([]types.OpenInterest, error) {
	ids := nonEmptyIDs(conditionIDs)
	if len(ids) == 0 {
		return []types.OpenInterest{}, nil
	}
	batches := chunkIDs(ids, maxIDsPerRequest)
	results := make([][]types.OpenInterest, len(batches))
	err := forEachConcurrent(ctx, len(batches), maxConcurrentBatches, func(ctx context.Context, i int) error {
		rows, err := getData[[]types.OpenInterest](ctx, c.baseURL, "/v2/oi", map[string]string{"condition": strings.Join(batches[i], ",")})
		if err != nil {
			return err
		}
		results[i] = *rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	openInterest := make([]types.OpenInterest, 0, len(ids))
	for _, rows := range results {
		openInterest = append(openInterest, rows...)
	}
	return openInterest, nil
}

// GetLiveVolume 返回事件内各市场的累计 taker 成交量（份额，不是 USD），结果固定为 1 个元素。
func (c *polymarketDataClient) GetLiveVolume(eventID int) ([]types.LiveVolume, error) {
	return c.GetLiveVolumeContext(context.Background(), eventID)
}
func (c *polymarketDataClient) GetLiveVolumeContext(ctx context.Context, eventID int) ([]types.LiveVolume, error) {
	volume, err := getData[types.LiveVolume](ctx, c.baseURL, "/v2/live-volume", map[string]string{"event_id": strconv.Itoa(eventID)})
	if err != nil {
		return nil, err
	}
	return []types.LiveVolume{*volume}, nil
}

// GetPricesHistory 返回 token 的历史价格（GET /v2/prices-history），自动翻页。
func (c *polymarketDataClient) GetPricesHistory(tokenID string, query types.PricesHistoryQuery) ([]types.PricePoint, error) {
	return c.GetPricesHistoryContext(context.Background(), tokenID, query)
}
func (c *polymarketDataClient) GetPricesHistoryContext(ctx context.Context, tokenID string, query types.PricesHistoryQuery) ([]types.PricePoint, error) {
	points, err := pricehistory.Fetch(ctx, c.baseURL, pricehistory.Query{
		TokenID: tokenID, Interval: query.Interval, Start: query.Start, End: query.End,
		AsOf: query.AsOf, BucketSeconds: query.BucketSeconds,
	})
	if err != nil {
		return nil, err
	}
	result := make([]types.PricePoint, len(points))
	for i, point := range points {
		result[i] = types.PricePoint(point)
	}
	return result, nil
}

// GetClosedPositions 返回用户已平仓的仓位（/v2/positions?status=CLOSED），自动翻页直到取满 Limit 行。
func (c *polymarketDataClient) GetClosedPositions(user types.EthAddress, options ClosedPositionsOptions) ([]types.ClosedPosition, error) {
	return c.GetClosedPositionsContext(context.Background(), user, options)
}
func (c *polymarketDataClient) GetClosedPositionsContext(ctx context.Context, user types.EthAddress, o ClosedPositionsOptions) ([]types.ClosedPosition, error) {
	sortBy := o.SortBy
	if strings.EqualFold(sortBy, "REALIZEDPNL") {
		sortBy = "REALIZED_PNL"
	}
	opts := &GetPositionsOptions{
		Status:        types.PositionStatusClosed,
		SortBy:        sortBy,
		SortDirection: o.SortDirection,
	}
	if ids := nonEmptyIDs(o.ConditionIDs); len(ids) > 0 {
		opts.ConditionID = ids
	}
	if len(o.EventIDs) > 0 {
		opts.EventID = o.EventIDs
	}
	if o.Title != "" {
		opts.Title = &o.Title
	}
	max := o.Limit
	if max <= 0 {
		max = 10
	}
	return collectPages(ctx, max, func(cursor string, limit int) (*types.DataPage[types.ClosedPosition], error) {
		return http.GetContext[types.DataPage[types.ClosedPosition]](ctx, c.baseURL, dataV2PositionsPath, positionsParams(user, limit, cursor, opts), http.WithService("data"))
	})
}

// GetOtherPositions 返回用户在一个事件中所有市场的当前持仓份额之和，结果固定为 1 个元素。
// v1 /other 已停用，这里用 /v2/positions?user=&event_id= 求和计算。
// v2 不返回小于 0.1 份的仓位，所以结果不包含这部分零碎持仓。
func (c *polymarketDataClient) GetOtherPositions(eventID int, user types.EthAddress) ([]types.OtherPositionSize, error) {
	return c.GetOtherPositionsContext(context.Background(), eventID, user)
}
func (c *polymarketDataClient) GetOtherPositionsContext(ctx context.Context, eventID int, user types.EthAddress) ([]types.OtherPositionSize, error) {
	positions, err := c.GetPositionsContext(ctx, user, WithPositionsEventID(eventID))
	if err != nil {
		return nil, err
	}
	var size float64
	for _, p := range positions {
		size += p.Size
	}
	return []types.OtherPositionSize{{EventID: eventID, User: user, Size: size}}, nil
}

// GetMarketPositions 返回一个市场的仓位，按 outcome token 分组（/v2/positions?condition=，不传 user）。
func (c *polymarketDataClient) GetMarketPositions(market types.Keccak256, options MarketPositionsOptions) ([]types.MarketPositions, error) {
	return c.GetMarketPositionsContext(context.Background(), market, options)
}
func (c *polymarketDataClient) GetMarketPositionsContext(ctx context.Context, market types.Keccak256, o MarketPositionsOptions) ([]types.MarketPositions, error) {
	sortBy := o.SortBy
	if sortBy == "" {
		sortBy = "TOTAL_PNL"
	}
	direction := o.SortDirection
	if direction == "" {
		direction = "DESC"
	}
	max := o.Limit
	if max <= 0 {
		max = 50
	}
	var user types.EthAddress
	if o.User != nil {
		user = *o.User
	}
	var statuses []types.PositionStatus
	switch strings.ToUpper(o.Status) {
	case "", "ALL":
		statuses = []types.PositionStatus{types.PositionStatusOpen, types.PositionStatusClosed}
	default:
		statuses = []types.PositionStatus{types.PositionStatus(strings.ToUpper(o.Status))}
	}

	var rows []types.MarketPosition
	for _, status := range statuses {
		opts := &GetPositionsOptions{ConditionID: market.String(), Status: status, SortBy: sortBy, SortDirection: direction}
		got, err := collectPages(ctx, max, func(cursor string, limit int) (*types.DataPage[types.MarketPosition], error) {
			return http.GetContext[types.DataPage[types.MarketPosition]](ctx, c.baseURL, dataV2PositionsPath, positionsParams(user, limit, cursor, opts), http.WithService("data"))
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, got...)
	}

	// v1 按 token 分组返回，这里保持相同的结构，组的顺序按 token 首次出现的顺序。
	groups := []types.MarketPositions{}
	index := map[string]int{}
	for _, row := range rows {
		i, ok := index[row.TokenID]
		if !ok {
			i = len(groups)
			index[row.TokenID] = i
			groups = append(groups, types.MarketPositions{TokenID: row.TokenID})
		}
		groups[i].Positions = append(groups[i].Positions, row)
	}
	return groups, nil
}

func (c *polymarketDataClient) GetBuilderLeaderboard(options BuilderLeaderboardOptions) ([]types.BuilderLeaderboardEntry, error) {
	return c.GetBuilderLeaderboardContext(context.Background(), options)
}
func (c *polymarketDataClient) GetBuilderLeaderboardContext(ctx context.Context, o BuilderLeaderboardOptions) ([]types.BuilderLeaderboardEntry, error) {
	period := o.TimePeriod
	if period == "" {
		period = LeaderboardDay
	}
	max := o.Limit
	if max <= 0 {
		max = 25
	}
	return collectPages(ctx, max, func(cursor string, limit int) (*types.DataPage[types.BuilderLeaderboardEntry], error) {
		params := pageParams(limit, cursor)
		params["time_period"] = string(period)
		return http.GetContext[types.DataPage[types.BuilderLeaderboardEntry]](ctx, c.baseURL, "/v2/builders/leaderboard", params, http.WithService("data"))
	})
}

// GetBuilderVolume 返回最近 30 个时间桶的 builder 成交量。period 是时间桶宽度（DAY/WEEK/MONTH/ALL）。
func (c *polymarketDataClient) GetBuilderVolume(period LeaderboardTimePeriod) ([]types.BuilderVolumeEntry, error) {
	return c.GetBuilderVolumeContext(context.Background(), period)
}
func (c *polymarketDataClient) GetBuilderVolumeContext(ctx context.Context, period LeaderboardTimePeriod) ([]types.BuilderVolumeEntry, error) {
	if period == "" {
		period = LeaderboardDay
	}
	rows, err := getData[[]types.BuilderVolumeEntry](ctx, c.baseURL, "/v2/builders/volume", map[string]string{"interval": string(period)})
	if err != nil {
		return nil, err
	}
	return *rows, nil
}

func (c *polymarketDataClient) GetTraderLeaderboard(options TraderLeaderboardOptions) ([]types.TraderLeaderboardEntry, error) {
	return c.GetTraderLeaderboardContext(context.Background(), options)
}
func (c *polymarketDataClient) GetTraderLeaderboardContext(ctx context.Context, o TraderLeaderboardOptions) ([]types.TraderLeaderboardEntry, error) {
	category := o.Category
	if category == "" {
		category = "OVERALL"
	}
	period := o.TimePeriod
	if period == "" {
		period = LeaderboardDay
	}
	orderBy := strings.ToUpper(o.OrderBy)
	switch orderBy {
	case "":
		orderBy = "PNL"
	case "VOL":
		orderBy = "VOLUME"
	}
	base := map[string]string{"category": category, "time_period": string(period), "sort_by": orderBy}

	if o.User != nil {
		// 传 user 时 v2 返回单个对象（或 null），不是分页列表。
		params := map[string]string{"user": string(*o.User)}
		for k, v := range base {
			params[k] = v
		}
		entry, err := getData[*types.TraderLeaderboardEntry](ctx, c.baseURL, "/v2/leaderboard", params)
		if err != nil {
			return nil, err
		}
		if *entry == nil {
			return []types.TraderLeaderboardEntry{}, nil
		}
		e := **entry
		if orderBy == "VOLUME" {
			e.Rank = e.RankVolume
		} else {
			e.Rank = e.RankPnL
		}
		return []types.TraderLeaderboardEntry{e}, nil
	}

	max := o.Limit
	if max <= 0 {
		max = 25
	}
	return collectPages(ctx, max, func(cursor string, limit int) (*types.DataPage[types.TraderLeaderboardEntry], error) {
		params := pageParams(limit, cursor)
		for k, v := range base {
			params[k] = v
		}
		return http.GetContext[types.DataPage[types.TraderLeaderboardEntry]](ctx, c.baseURL, "/v2/leaderboard", params, http.WithService("data"))
	})
}

// getData 请求非分页的 v2 端点，并返回 { "data": ... } 中的内容。
func getData[T any](ctx context.Context, baseURL, path string, params map[string]string) (*T, error) {
	envelope, err := http.GetContext[types.DataEnvelope[T]](ctx, baseURL, path, params, http.WithService("data"))
	if err != nil {
		return nil, err
	}
	return &envelope.Data, nil
}

// collectPages 按 cursor 翻页，直到没有下一页或已收集 max 行（max <= 0 表示不限）。
// 带 cursor 时服务端忽略 limit，所以最后一页可能多取，这里截断到 max。
func collectPages[T any](ctx context.Context, max int, fetch func(cursor string, limit int) (*types.DataPage[T], error)) ([]T, error) {
	out := []T{}
	cursor := ""
	seen := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		limit := dataV2MaxLimit
		if max > 0 && max-len(out) < limit {
			limit = max - len(out)
		}
		page, err := fetch(cursor, limit)
		if err != nil {
			return nil, err
		}
		out = append(out, page.Data...)
		if max > 0 && len(out) >= max {
			return out[:max], nil
		}
		next := page.Pagination.NextCursor
		if next == "" {
			return out, nil
		}
		if _, dup := seen[next]; dup {
			return nil, fmt.Errorf("data api returned a repeated cursor")
		}
		seen[next] = struct{}{}
		cursor = next
	}
}

func defaultInt(value, fallback, maximum int) int {
	if value <= 0 {
		return fallback
	}
	if value > maximum {
		return maximum
	}
	return value
}
func clamp(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

// maxIDsPerRequest 是 v2 的 condition / event_id 参数一次最多接受的不同值数量。
// 实测 2026-11-05：/v2/oi 传 21 个返回 400 "'condition' accepts at most 20 distinct values"。
// v1 的上限是 100。
const maxIDsPerRequest = 20

// nonEmptyIDs drops blank and whitespace-only entries. data-api treats an empty
// `condition` value as "no filter": /v2/oi answers with a single synthetic
// {"condition_id":"GLOBAL"} row carrying platform-wide open interest, which a
// caller reading result[0].Value would silently mistake for a per-market number.
func nonEmptyIDs(ids []string) []string {
	cleaned := make([]string, 0, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return cleaned
}

// maxConcurrentBatches 限制按 20 个一批拆分后同时发出的请求数。
// v2 /oi 的限流是 200 req/10s，8 个并发足够让 160 个 condition 在一次请求的耗时内完成。
const maxConcurrentBatches = 8

// forEachConcurrent 并发执行 fn(0..n-1)，同时最多 limit 个。
// 第一个返回错误的调用会取消传给其余调用的 ctx，函数返回这个错误。
func forEachConcurrent(ctx context.Context, n, limit int, fn func(ctx context.Context, i int) error) error {
	if n == 1 {
		return fn(ctx, 0)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
	)
	sem := make(chan struct{}, limit)
	for i := 0; i < n; i++ {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			if firstErr != nil {
				return firstErr
			}
			return ctx.Err()
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(ctx, i); err != nil {
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
			}
		}(i)
	}
	wg.Wait()
	return firstErr
}

// chunkIDs splits ids into batches of at most size entries.
func chunkIDs(ids []string, size int) [][]string {
	batches := make([][]string, 0, (len(ids)+size-1)/size)
	for start := 0; start < len(ids); start += size {
		end := start + size
		if end > len(ids) {
			end = len(ids)
		}
		batches = append(batches, ids[start:end])
	}
	return batches
}
