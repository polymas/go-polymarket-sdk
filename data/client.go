package data

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/polymas/go-polymarket-sdk/internal"
	http "github.com/polymas/go-polymarket-sdk/internal/transport"
	"github.com/polymas/go-polymarket-sdk/types"
)

// Client 定义数据客户端的接口，供外部包使用
type Client interface {
	GetHealth() (*types.DataHealth, error)
	GetHealthContext(ctx context.Context) (*types.DataHealth, error)
	GetAccountingSnapshot(user types.EthAddress) ([]byte, error)
	GetAccountingSnapshotContext(ctx context.Context, user types.EthAddress) ([]byte, error)
	GetApprovals(user types.EthAddress) (*types.ApprovalsResponse, error)
	GetApprovalsContext(ctx context.Context, user types.EthAddress) (*types.ApprovalsResponse, error)
	GetPositions(user types.EthAddress, options ...GetPositionsOption) ([]types.Position, error)
	GetPositionsContext(ctx context.Context, user types.EthAddress, options ...GetPositionsOption) ([]types.Position, error)
	GetPositionsPage(user types.EthAddress, limit int, cursor string, options ...GetPositionsOption) (*types.PositionsPage, error)
	GetPositionsPageContext(ctx context.Context, user types.EthAddress, limit int, cursor string, options ...GetPositionsOption) (*types.PositionsPage, error)
	GetTrades(limit int, cursor string, options ...GetTradesOption) (*types.TradesPage, error)
	GetTradesContext(ctx context.Context, limit int, cursor string, options ...GetTradesOption) (*types.TradesPage, error)
	GetActivity(user types.EthAddress, limit int, cursor string, options ...GetActivityOption) (*types.ActivityPage, error)
	GetActivityContext(ctx context.Context, user types.EthAddress, limit int, cursor string, options ...GetActivityOption) (*types.ActivityPage, error)
	GetValue(user types.EthAddress, conditionIDs interface{}) ([]types.ValueResponse, error)
	GetValueContext(ctx context.Context, user types.EthAddress, conditionIDs interface{}) ([]types.ValueResponse, error)
	GetTotalValue(user types.EthAddress, conditionIDs interface{}) (float64, error)
	GetTotalValueContext(ctx context.Context, user types.EthAddress, conditionIDs interface{}) (float64, error)
	GetComboActivity(user types.EthAddress, options ComboActivityOptions) (*types.ComboActivityResponse, error)
	GetComboActivityContext(ctx context.Context, user types.EthAddress, options ComboActivityOptions) (*types.ComboActivityResponse, error)
	GetComboPositions(user types.EthAddress, options ComboPositionsOptions) (*types.ComboPositionsResponse, error)
	GetComboPositionsContext(ctx context.Context, user types.EthAddress, options ComboPositionsOptions) (*types.ComboPositionsResponse, error)
	GetHolders(tokenIDs []string, limit, minBalance int) ([]types.MarketHolders, error)
	GetHoldersContext(ctx context.Context, tokenIDs []string, limit, minBalance int) ([]types.MarketHolders, error)
	GetTradedMarkets(user types.EthAddress) (*types.TradedMarkets, error)
	GetTradedMarketsContext(ctx context.Context, user types.EthAddress) (*types.TradedMarkets, error)
	GetUserStats(user types.EthAddress) (*types.UserStats, error)
	GetUserStatsContext(ctx context.Context, user types.EthAddress) (*types.UserStats, error)
	GetRevisions(questionID types.Keccak256, limit int) ([]types.RevisionPayload, error)
	GetRevisionsContext(ctx context.Context, questionID types.Keccak256, limit int) ([]types.RevisionPayload, error)
	GetOpenInterest(conditionIDs []string) ([]types.OpenInterest, error)
	GetOpenInterestContext(ctx context.Context, conditionIDs []string) ([]types.OpenInterest, error)
	// GetPricesHistory 返回 token 的历史价格（GET /v2/prices-history），自动翻页。
	// 它替代 2026-12-11 下线的 CLOB /prices-history。
	GetPricesHistory(tokenID string, query types.PricesHistoryQuery) ([]types.PricePoint, error)
	GetPricesHistoryContext(ctx context.Context, tokenID string, query types.PricesHistoryQuery) ([]types.PricePoint, error)
	GetLiveVolume(eventID int) ([]types.LiveVolume, error)
	GetLiveVolumeContext(ctx context.Context, eventID int) ([]types.LiveVolume, error)
	GetClosedPositions(user types.EthAddress, options ClosedPositionsOptions) ([]types.ClosedPosition, error)
	GetClosedPositionsContext(ctx context.Context, user types.EthAddress, options ClosedPositionsOptions) ([]types.ClosedPosition, error)
	GetOtherPositions(eventID int, user types.EthAddress) ([]types.OtherPositionSize, error)
	GetOtherPositionsContext(ctx context.Context, eventID int, user types.EthAddress) ([]types.OtherPositionSize, error)
	GetMarketPositions(market types.Keccak256, options MarketPositionsOptions) ([]types.MarketPositions, error)
	GetMarketPositionsContext(ctx context.Context, market types.Keccak256, options MarketPositionsOptions) ([]types.MarketPositions, error)
	GetBuilderLeaderboard(options BuilderLeaderboardOptions) ([]types.BuilderLeaderboardEntry, error)
	GetBuilderLeaderboardContext(ctx context.Context, options BuilderLeaderboardOptions) ([]types.BuilderLeaderboardEntry, error)
	GetBuilderVolume(period LeaderboardTimePeriod) ([]types.BuilderVolumeEntry, error)
	GetBuilderVolumeContext(ctx context.Context, period LeaderboardTimePeriod) ([]types.BuilderVolumeEntry, error)
	GetTraderLeaderboard(options TraderLeaderboardOptions) ([]types.TraderLeaderboardEntry, error)
	GetTraderLeaderboardContext(ctx context.Context, options TraderLeaderboardOptions) ([]types.TraderLeaderboardEntry, error)
}

// polymarketDataClient 处理数据API操作
// 不允许直接导出，只能通过 NewPolymarketDataClient 创建
type polymarketDataClient struct {
	baseURL string // API 基础 URL
}

// NewClient 创建新的数据客户端
// 返回 Client 接口，不允许直接访问实现类型
func NewClient() Client {
	return &polymarketDataClient{
		baseURL: internal.DataAPIDomain,
	}
}

// Data API v2 列表端点的分页约定：
//   - 只用 cursor 分页，发送 offset 会被拒绝（400）；
//   - 翻页时必须重复发送相同的 user 和过滤参数，cursor 只携带位置；
//   - limit 上限 1000，超出会被拒绝；带 cursor 时以 cursor 内的页大小为准。
const (
	dataV2PositionsPath = "/v2/positions"
	dataV2TradesPath    = "/v2/trades"
	dataV2ActivityPath  = "/v2/activity"
	dataV2MaxLimit      = 1000
)

// GetPositionsOptions 包含 GetPositions / GetPositionsPage 的所有可选参数
type GetPositionsOptions struct {
	ConditionID     interface{} // string, []string, or nil；最多 20 个
	EventID         interface{} // int, []int, string, []string, or nil；最多 20 个，仅 user 锚定时有效
	Status          types.PositionStatus
	FilterType      *string  // CASH 或 TOKENS，服务端默认 TOKENS
	FilterAmount    *float64 // TOKENS 时 v2 有 0.1 份的最低值，设更小的值无效
	IncludeArchived *bool
	Title           *string
	SortBy          string
	SortDirection   string
	Start           *time.Time // 按 last_event_at 过滤
	End             *time.Time

	// v2 没有"排除可赎回/可合并"的参数，WithPositionsRedeemable(false) 和
	// WithPositionsMergeable(false) 在客户端过滤，保持 v1 的语义。
	excludeRedeemable bool
	excludeMergeable  bool
}

// GetPositionsOption 函数选项类型
type GetPositionsOption func(*GetPositionsOptions)

// WithPositionsConditionID 设置 condition 过滤。不传 user 时作为市场锚定，只接受 1 个 conditionID。
func WithPositionsConditionID(conditionID interface{}) GetPositionsOption {
	return func(opts *GetPositionsOptions) { opts.ConditionID = conditionID }
}

// WithPositionsEventID 设置 event_id 过滤
func WithPositionsEventID(eventID interface{}) GetPositionsOption {
	return func(opts *GetPositionsOptions) { opts.EventID = eventID }
}

// WithPositionsStatus 设置仓位状态，服务端默认 OPEN（OPEN 包含 REDEEMABLE）。
func WithPositionsStatus(status types.PositionStatus) GetPositionsOption {
	return func(opts *GetPositionsOptions) { opts.Status = status }
}

// WithPositionsFilter 设置 filter_type（CASH/TOKENS）和 filter_amount。filterAmount 为 nil 时使用服务端默认值。
func WithPositionsFilter(filterType string, filterAmount *float64) GetPositionsOption {
	return func(opts *GetPositionsOptions) {
		opts.FilterType = &filterType
		opts.FilterAmount = filterAmount
	}
}

// WithPositionsSizeThreshold 等价于 WithPositionsFilter("TOKENS", &sizeThreshold)。
//
// Deprecated: v2 删除了 sizeThreshold，改用 WithPositionsFilter。v2 的 TOKENS 最低值是 0.1 份，
// 小于 0.1 的值不会返回更多仓位。
func WithPositionsSizeThreshold(sizeThreshold float64) GetPositionsOption {
	return WithPositionsFilter("TOKENS", &sizeThreshold)
}

// WithPositionsRedeemable(true) 等价于 WithPositionsStatus(REDEEMABLE)。
// WithPositionsRedeemable(false) 与 v1 相同，只返回不可赎回的仓位：v2 没有对应参数，SDK 在客户端
// 去掉 Redeemable 为 true 的行（GetPositionsPage 的一页可能因此少于 limit 行）。
//
// Deprecated: v2 删除了 redeemable 参数，改用 WithPositionsStatus。
func WithPositionsRedeemable(redeemable bool) GetPositionsOption {
	return func(opts *GetPositionsOptions) {
		if redeemable {
			opts.Status = types.PositionStatusRedeemable
			opts.excludeRedeemable = false
		} else {
			opts.excludeRedeemable = true
		}
	}
}

// WithPositionsMergeable(true) 等价于 WithPositionsStatus(MERGEABLE)。
// WithPositionsMergeable(false) 与 v1 相同，只返回不可合并的仓位，在客户端过滤。
//
// Deprecated: v2 删除了 mergeable 参数，改用 WithPositionsStatus。
func WithPositionsMergeable(mergeable bool) GetPositionsOption {
	return func(opts *GetPositionsOptions) {
		if mergeable {
			opts.Status = types.PositionStatusMergeable
			opts.excludeMergeable = false
		} else {
			opts.excludeMergeable = true
		}
	}
}

// WithPositionsIncludeArchived 是否包含已归档市场的仓位，不能和 CLOSED 状态同时使用。
func WithPositionsIncludeArchived(include bool) GetPositionsOption {
	return func(opts *GetPositionsOptions) { opts.IncludeArchived = &include }
}

// WithPositionsTitle 设置市场标题子串过滤（不区分大小写）
func WithPositionsTitle(title string) GetPositionsOption {
	return func(opts *GetPositionsOptions) { opts.Title = &title }
}

// WithPositionsSort 设置排序。sortBy 取值：CURRENT_VALUE、PRICE、TOKENS、UNREALIZED_PNL、
// REALIZED_PNL、TOTAL_PNL、TIMESTAMP；不设置时由服务端按 status 选默认值。
func WithPositionsSort(sortBy string, sortDirection string) GetPositionsOption {
	return func(opts *GetPositionsOptions) {
		opts.SortBy = sortBy
		opts.SortDirection = sortDirection
	}
}

// WithPositionsDateRange 按 last_event_at（Unix 秒，闭区间）过滤。
// 设置任一边界后，没有 last_event_at 的仓位会被排除。
func WithPositionsDateRange(start, end *time.Time) GetPositionsOption {
	return func(opts *GetPositionsOptions) {
		opts.Start = start
		opts.End = end
	}
}

// GetPositions 按 cursor 翻完所有页，返回用户的全部仓位。
// user 为空时必须用 WithPositionsConditionID 指定 1 个市场（市场锚定）。
func (c *polymarketDataClient) GetPositions(user types.EthAddress, options ...GetPositionsOption) ([]types.Position, error) {
	return c.GetPositionsContext(context.Background(), user, options...)
}

func (c *polymarketDataClient) GetPositionsContext(ctx context.Context, user types.EthAddress, options ...GetPositionsOption) ([]types.Position, error) {
	opts := applyPositionsOptions(options)
	positions, err := collectPages(ctx, 0, func(cursor string, limit int) (*types.PositionsPage, error) {
		return http.GetContext[types.PositionsPage](ctx, c.baseURL, dataV2PositionsPath, positionsParams(user, limit, cursor, opts), http.WithService("data"))
	})
	if err != nil {
		return nil, err
	}
	return filterPositions(positions, opts), nil
}

// GetPositionsPage 获取一页仓位。cursor 为空表示第一页；下一页用返回的 Pagination.NextCursor，
// 并传入相同的 user 和选项。limit <= 0 时使用服务端默认值，上限 1000。
func (c *polymarketDataClient) GetPositionsPage(user types.EthAddress, limit int, cursor string, options ...GetPositionsOption) (*types.PositionsPage, error) {
	return c.GetPositionsPageContext(context.Background(), user, limit, cursor, options...)
}

func (c *polymarketDataClient) GetPositionsPageContext(ctx context.Context, user types.EthAddress, limit int, cursor string, options ...GetPositionsOption) (*types.PositionsPage, error) {
	opts := applyPositionsOptions(options)
	page, err := http.GetContext[types.PositionsPage](ctx, c.baseURL, dataV2PositionsPath, positionsParams(user, limit, cursor, opts), http.WithService("data"))
	if err != nil {
		return nil, err
	}
	page.Data = filterPositions(page.Data, opts)
	return page, nil
}

// filterPositions 实现 v2 没有服务端参数的 v1 过滤：排除可赎回或可合并的仓位。
func filterPositions(positions []types.Position, opts *GetPositionsOptions) []types.Position {
	if !opts.excludeRedeemable && !opts.excludeMergeable {
		return positions
	}
	kept := positions[:0]
	for _, p := range positions {
		if (opts.excludeRedeemable && p.Redeemable) || (opts.excludeMergeable && p.Mergeable) {
			continue
		}
		kept = append(kept, p)
	}
	return kept
}

func applyPositionsOptions(options []GetPositionsOption) *GetPositionsOptions {
	opts := &GetPositionsOptions{}
	for _, option := range options {
		option(opts)
	}
	return opts
}

// positionsParams 生成 /v2/positions 的参数。每一页都要发送同样的 user 和过滤参数。
func positionsParams(user types.EthAddress, limit int, cursor string, opts *GetPositionsOptions) map[string]string {
	params := pageParams(limit, cursor)
	if user != "" {
		params["user"] = string(user)
	}
	setCSV(params, "condition", opts.ConditionID)
	setCSV(params, "event_id", opts.EventID)
	if opts.Status != "" {
		params["status"] = string(opts.Status)
	}
	if opts.FilterType != nil {
		params["filter_type"] = *opts.FilterType
	}
	if opts.FilterAmount != nil {
		params["filter_amount"] = strconv.FormatFloat(*opts.FilterAmount, 'f', -1, 64)
	}
	if opts.IncludeArchived != nil {
		params["include_archived"] = strconv.FormatBool(*opts.IncludeArchived)
	}
	if opts.Title != nil {
		params["title"] = *opts.Title
	}
	setSort(params, opts.SortBy, opts.SortDirection)
	setTimeRange(params, opts.Start, opts.End)
	return params
}

// GetTradesOptions 包含 GetTrades 的所有可选参数
type GetTradesOptions struct {
	TakerOnly    bool
	FilterType   *string
	FilterAmount *float64
	ConditionID  interface{}
	EventID      interface{}
	User         *string
	Side         *types.OrderSide
	Start        *time.Time // 仅在设置 user 时生效
	End          *time.Time
}

// GetTradesOption 函数选项类型
type GetTradesOption func(*GetTradesOptions)

// WithTradesTakerOnly 设置 taker_only，默认 true；false 时也返回 maker 一侧的行。
func WithTradesTakerOnly(takerOnly bool) GetTradesOption {
	return func(opts *GetTradesOptions) { opts.TakerOnly = takerOnly }
}

// WithTradesFilter 设置 filter_type（CASH/TOKENS）和 filter_amount
func WithTradesFilter(filterType string, filterAmount *float64) GetTradesOption {
	return func(opts *GetTradesOptions) {
		opts.FilterType = &filterType
		opts.FilterAmount = filterAmount
	}
}

// WithTradesConditionID 设置 condition 过滤（最多 20 个）
func WithTradesConditionID(conditionID interface{}) GetTradesOption {
	return func(opts *GetTradesOptions) { opts.ConditionID = conditionID }
}

// WithTradesEventID 设置 event_id 过滤（最多 20 个）
func WithTradesEventID(eventID interface{}) GetTradesOption {
	return func(opts *GetTradesOptions) { opts.EventID = eventID }
}

// WithTradesUser 设置 user 过滤
func WithTradesUser(user string) GetTradesOption {
	return func(opts *GetTradesOptions) { opts.User = &user }
}

// WithTradesSide 设置 side 过滤
func WithTradesSide(side types.OrderSide) GetTradesOption {
	return func(opts *GetTradesOptions) { opts.Side = &side }
}

// WithTradesDateRange 按 Unix 秒时间窗口筛选成交记录，仅在设置 user 时生效。
// nil 表示不发送对应参数：start 默认是三年前，end 默认是当前时间加一天。
func WithTradesDateRange(start, end *time.Time) GetTradesOption {
	return func(opts *GetTradesOptions) {
		opts.Start = start
		opts.End = end
	}
}

// GetTrades 获取一页交易记录。cursor 为空表示第一页；下一页用返回的 Pagination.NextCursor，
// 并传入相同的选项。limit <= 0 时使用服务端默认值，上限 1000。
func (c *polymarketDataClient) GetTrades(limit int, cursor string, options ...GetTradesOption) (*types.TradesPage, error) {
	return c.GetTradesContext(context.Background(), limit, cursor, options...)
}

func (c *polymarketDataClient) GetTradesContext(ctx context.Context, limit int, cursor string, options ...GetTradesOption) (*types.TradesPage, error) {
	opts := &GetTradesOptions{TakerOnly: true}
	for _, option := range options {
		option(opts)
	}

	params := pageParams(limit, cursor)
	params["taker_only"] = strconv.FormatBool(opts.TakerOnly)
	if opts.FilterType != nil {
		params["filter_type"] = *opts.FilterType
	}
	if opts.FilterAmount != nil {
		params["filter_amount"] = strconv.FormatFloat(*opts.FilterAmount, 'f', -1, 64)
	}
	setCSV(params, "condition", opts.ConditionID)
	setCSV(params, "event_id", opts.EventID)
	if opts.User != nil {
		params["user"] = *opts.User
	}
	if opts.Side != nil {
		params["side"] = string(*opts.Side)
	}
	setTimeRange(params, opts.Start, opts.End)

	return http.GetContext[types.TradesPage](ctx, c.baseURL, dataV2TradesPath, params, http.WithService("data"))
}

// GetActivityOptions 包含 GetActivity 的所有可选参数
type GetActivityOptions struct {
	ConditionID                interface{} // 与 EventID 互斥
	EventID                    interface{}
	ActivityType               interface{} // string, []string, ActivityType, []ActivityType, or nil
	ExcludeDepositsWithdrawals *bool
	Start                      *time.Time
	End                        *time.Time
	Side                       *types.OrderSide
	SortBy                     string // v2 只支持 TIMESTAMP
	SortDirection              string // ASC 或 DESC（默认），翻页时必须保持一致
}

// GetActivityOption 函数选项类型
type GetActivityOption func(*GetActivityOptions)

// WithActivityConditionID 设置 condition 过滤（最多 20 个），与 event_id 互斥
func WithActivityConditionID(conditionID interface{}) GetActivityOption {
	return func(opts *GetActivityOptions) { opts.ConditionID = conditionID }
}

// WithActivityEventID 设置 event_id 过滤（最多 20 个），与 condition 互斥
func WithActivityEventID(eventID interface{}) GetActivityOption {
	return func(opts *GetActivityOptions) { opts.EventID = eventID }
}

// WithActivityType 设置 type 过滤。不设置时返回除 TIP 外的所有类型。
func WithActivityType(activityType interface{}) GetActivityOption {
	return func(opts *GetActivityOptions) { opts.ActivityType = activityType }
}

// WithActivityExcludeDepositsWithdrawals 控制是否排除充值和提现活动。
// 官方默认值为 true；查询 DEPOSIT/WITHDRAWAL 时应显式传 false。
func WithActivityExcludeDepositsWithdrawals(exclude bool) GetActivityOption {
	return func(opts *GetActivityOptions) { opts.ExcludeDepositsWithdrawals = &exclude }
}

// WithActivityDateRange 设置时间窗口（Unix 秒，闭区间）。
// start 不设置时默认是三年前；需要完整历史时传 time.Unix(1, 0)。
func WithActivityDateRange(start, end *time.Time) GetActivityOption {
	return func(opts *GetActivityOptions) {
		opts.Start = start
		opts.End = end
	}
}

// WithActivitySide 设置 side 过滤
func WithActivitySide(side types.OrderSide) GetActivityOption {
	return func(opts *GetActivityOptions) { opts.Side = &side }
}

// WithActivitySort 设置排序。v2 的 sortBy 只支持 TIMESTAMP；cursor 绑定排序方向，翻页时要保持一致。
func WithActivitySort(sortBy string, sortDirection string) GetActivityOption {
	return func(opts *GetActivityOptions) {
		opts.SortBy = sortBy
		opts.SortDirection = sortDirection
	}
}

// GetActivity 获取一页用户活动。cursor 为空表示第一页；下一页用返回的 Pagination.NextCursor，
// 并传入相同的 user 和选项。limit <= 0 时使用服务端默认值（100），上限 1000。
func (c *polymarketDataClient) GetActivity(user types.EthAddress, limit int, cursor string, options ...GetActivityOption) (*types.ActivityPage, error) {
	return c.GetActivityContext(context.Background(), user, limit, cursor, options...)
}

func (c *polymarketDataClient) GetActivityContext(ctx context.Context, user types.EthAddress, limit int, cursor string, options ...GetActivityOption) (*types.ActivityPage, error) {
	opts := &GetActivityOptions{}
	for _, option := range options {
		option(opts)
	}

	params := pageParams(limit, cursor)
	params["user"] = string(user)
	setCSV(params, "condition", opts.ConditionID)
	setCSV(params, "event_id", opts.EventID)

	if opts.ActivityType != nil {
		switch v := opts.ActivityType.(type) {
		case types.ActivityType:
			params["type"] = string(v)
		case []types.ActivityType:
			values := make([]string, len(v))
			for i, activityType := range v {
				values[i] = string(activityType)
			}
			params["type"] = strings.Join(values, ",")
		default:
			setCSV(params, "type", v)
		}
	}
	if opts.ExcludeDepositsWithdrawals != nil {
		params["exclude_deposits_withdrawals"] = strconv.FormatBool(*opts.ExcludeDepositsWithdrawals)
	}
	setTimeRange(params, opts.Start, opts.End)
	if opts.Side != nil {
		params["side"] = string(*opts.Side)
	}
	setSort(params, opts.SortBy, opts.SortDirection)

	return http.GetContext[types.ActivityPage](ctx, c.baseURL, dataV2ActivityPath, params, http.WithService("data"))
}

// pageParams 生成 v2 分页参数。limit 截断到 1000；不发送 offset。
func pageParams(limit int, cursor string) map[string]string {
	params := make(map[string]string)
	if limit > 0 {
		params["limit"] = strconv.Itoa(min(limit, dataV2MaxLimit))
	}
	if cursor != "" {
		params["cursor"] = cursor
	}
	return params
}

// setCSV 把 string、[]string、int、[]int 写成 v2 要求的逗号分隔参数；nil 或空值不写。
func setCSV(params map[string]string, key string, value interface{}) {
	var joined string
	switch v := value.(type) {
	case string:
		joined = v
	case []string:
		joined = strings.Join(v, ",")
	case int:
		joined = strconv.Itoa(v)
	case []int:
		items := make([]string, len(v))
		for i, id := range v {
			items[i] = strconv.Itoa(id)
		}
		joined = strings.Join(items, ",")
	}
	if joined != "" {
		params[key] = joined
	}
}

func setSort(params map[string]string, sortBy, sortDirection string) {
	if sortBy != "" {
		params["sort_by"] = sortBy
	}
	if sortDirection != "" {
		params["sort_direction"] = sortDirection
	}
}

func setTimeRange(params map[string]string, start, end *time.Time) {
	if start != nil {
		params["start"] = strconv.FormatInt(start.Unix(), 10)
	}
	if end != nil {
		params["end"] = strconv.FormatInt(end.Unix(), 10)
	}
}

// GetValue 获取 /v2/value 的组合价值。conditionIDs 为 nil 时返回整个组合（1 个元素）；
// 超过 20 个 conditionID 时分批请求，每批 1 个元素，用 GetTotalValue 求和。
func (c *polymarketDataClient) GetValue(
	user types.EthAddress,
	conditionIDs interface{}, // nil, string, or []string
) ([]types.ValueResponse, error) {
	return c.GetValueContext(context.Background(), user, conditionIDs)
}

func (c *polymarketDataClient) GetValueContext(ctx context.Context, user types.EthAddress, conditionIDs interface{}) ([]types.ValueResponse, error) {
	var batches [][]string
	switch v := conditionIDs.(type) {
	case string:
		if ids := nonEmptyIDs([]string{v}); len(ids) > 0 {
			batches = [][]string{ids}
		}
	case []string:
		if ids := nonEmptyIDs(v); len(ids) > 0 {
			batches = chunkIDs(ids, maxIDsPerRequest)
		}
	}
	if len(batches) == 0 {
		batches = [][]string{nil} // 不过滤：整个组合的价值
	}

	responses := make([]types.ValueResponse, 0, len(batches))
	for _, batch := range batches {
		params := map[string]string{"user": string(user)}
		if len(batch) > 0 {
			params["condition"] = strings.Join(batch, ",")
		}
		value, err := getData[types.ValueResponse](ctx, c.baseURL, "/v2/value", params)
		if err != nil {
			return nil, fmt.Errorf("failed to get value: %w", err)
		}
		responses = append(responses, *value)
	}
	return responses, nil
}

// GetTotalValue 返回 GetValue 所有条目的价值合计。
func (c *polymarketDataClient) GetTotalValue(
	user types.EthAddress,
	conditionIDs interface{},
) (float64, error) {
	return c.GetTotalValueContext(context.Background(), user, conditionIDs)
}

func (c *polymarketDataClient) GetTotalValueContext(ctx context.Context, user types.EthAddress, conditionIDs interface{}) (float64, error) {
	values, err := c.GetValueContext(ctx, user, conditionIDs)
	if err != nil {
		return 0, err
	}
	return sumValueResponses(values), nil
}

func sumValueResponses(values []types.ValueResponse) float64 {
	var total float64
	for _, value := range values {
		total += value.Value
	}
	return total
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
