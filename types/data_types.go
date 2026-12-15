package types

import (
	"encoding/json"
	"strings"
	"time"
)

// 默认结束日期常量（用于空字符串或解析失败的情况）
const (
	defaultEndDateYear  = 2099
	defaultEndDateMonth = 12
	defaultEndDateDay   = 31
)

// getDefaultEndDate 返回默认的结束日期
func getDefaultEndDate() time.Time {
	return time.Date(defaultEndDateYear, defaultEndDateMonth, defaultEndDateDay, 0, 0, 0, 0, time.UTC)
}

// EndDate 是用于处理API中各种日期格式的自定义类型
// 可以是空字符串、仅日期字符串（2025-12-24）或完整的RFC3339日期时间
type EndDate struct {
	time.Time
}

// UnmarshalJSON 实现EndDate的自定义JSON反序列化
func (e *EndDate) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	// 空字符串和 v2 的 1970-01-01（Gamma 无结束日期）都视为未知，设为远期日期
	if s == "" || s == "1970-01-01" {
		e.Time = getDefaultEndDate()
		return nil
	}

	// Try parsing as RFC3339 first (full datetime)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		e.Time = t
		return nil
	}

	// Try parsing as date-only format (2006-01-02)
	if t, err := time.Parse("2006-01-02", s); err == nil {
		e.Time = t
		return nil
	}

	// Try parsing as date with time but no timezone (2006-01-02T15:04:05)
	if strings.Contains(s, "T") && !strings.Contains(s, "Z") && !strings.Contains(s, "+") && !strings.Contains(s, "-") {
		if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
			e.Time = t
			return nil
		}
	}

	// If all parsing fails, set to far future date
	e.Time = getDefaultEndDate()
	return nil
}

// MarshalJSON 实现EndDate的自定义JSON序列化
func (e EndDate) MarshalJSON() ([]byte, error) {
	if e.Time.IsZero() || e.Time.Year() == 2099 {
		return json.Marshal("")
	}
	return json.Marshal(e.Time.Format(time.RFC3339))
}

// PositionStatus 是 Data API v2 /v2/positions 的仓位状态。
// 请求时作为 status 过滤；响应中 Position.Status 是该行的实际状态，可能比请求值更窄
// （例如 OPEN 请求也会返回 REDEEMABLE 行）。
type PositionStatus string

const (
	PositionStatusOpen           PositionStatus = "OPEN"
	PositionStatusRedeemable     PositionStatus = "REDEEMABLE"
	PositionStatusRedeemableLost PositionStatus = "REDEEMABLE_LOST"
	PositionStatusMergeable      PositionStatus = "MERGEABLE"
	PositionStatusClosed         PositionStatus = "CLOSED"
)

// Position 表示 Data API v2 /v2/positions 返回的一行仓位。
// Go 字段名沿用 v1 SDK，JSON tag 对应 v2 的 snake_case 字段；语义有变化的字段在注释中说明。
type Position struct {
	ProxyWallet          EthAddress     `json:"proxy_wallet"`
	TokenID              string         `json:"token_id"`
	ComplementaryTokenID string         `json:"opposite_token_id"`
	ConditionID          Keccak256      `json:"condition_id"`
	Outcome              string         `json:"outcome"`
	ComplementaryOutcome string         `json:"opposite_outcome"`
	OutcomeIndex         int            `json:"outcome_index"` // 999 表示无法标注
	Size                 float64        `json:"current_size"`  // 当前持仓份额（CLOSED 行约为 0）
	AvgPrice             float64        `json:"avg_price"`
	CurrentPrice         float64        `json:"current_price"`
	Redeemable           bool           `json:"redeemable"`
	Mergeable            bool           `json:"mergeable"`
	InitialValue         float64        `json:"entry_cost_usdc"` // 不含手续费的入场成本
	GrossInitialValue    float64        `json:"total_cost_usdc"` // 含手续费成本 = entry_cost_usdc + entry_fees_usdc
	EntryFeesUSDC        float64        `json:"entry_fees_usdc"`
	CurrentValue         float64        `json:"current_value"`
	CashPnL              float64        `json:"unrealized_pnl"` // current_value - entry_cost_usdc
	PercentPnL           float64        `json:"percent_pnl"`
	TotalBought          float64        `json:"total_size"` // 生命周期累计买入份额，不是当前余额
	RealizedPnL          float64        `json:"realized_pnl"`
	PercentRealizedPnL   float64        `json:"percent_realized_pnl"`
	TotalPnL             float64        `json:"total_pnl"` // realized_pnl + unrealized_pnl
	Status               PositionStatus `json:"status"`
	Archived             bool           `json:"archived"`
	FirstEntryAt         int64          `json:"first_entry_at"` // Unix 秒；0 表示无入场记录
	LastEventAt          int64          `json:"last_event_at"`  // Unix 秒；0 表示无原生状态
	Title                string         `json:"title"`
	Slug                 string         `json:"slug"`
	Icon                 string         `json:"icon"`
	EventSlug            string         `json:"event_slug"`
	EventID              string         `json:"event_id"`
	EndDate              EndDate        `json:"end_date"` // v2 无日期时返回 1970-01-01，解析为 2099-12-31
	NegativeRisk         bool           `json:"negative_risk"`
	Name                 string         `json:"name"`
	ProfileImage         string         `json:"profile_image"`
	Verified             bool           `json:"verified"`
}

// DataPage 是 Data API v2 列表端点的 { data, pagination } 响应。
// 翻页：用 Pagination.NextCursor 作为下一次请求的 cursor，并重复发送相同的过滤参数；
// NextCursor 为空表示最后一页。HasMore 是精确值，短页或空页不代表结束。
type DataPage[T any] struct {
	Data       []T            `json:"data"`
	Pagination DataPagination `json:"pagination"`
}

type (
	PositionsPage = DataPage[Position]
	TradesPage    = DataPage[Trade]
	ActivityPage  = DataPage[Activity]
)

// Trade 表示 Data API v2 /v2/trades 返回的交易。
// Timestamp 是官方响应中的 Unix 秒，不接受字符串或浮点数静默转换。
type Trade struct {
	ProxyWallet           EthAddress `json:"proxy_wallet"`
	Side                  OrderSide  `json:"side"`
	TokenID               string     `json:"token_id"`
	ConditionID           Keccak256  `json:"condition_id"`
	Size                  float64    `json:"size"`
	Price                 float64    `json:"price"`
	Timestamp             int64      `json:"timestamp"`
	Title                 string     `json:"title"`
	Slug                  string     `json:"slug"`
	Icon                  string     `json:"icon"`
	EventSlug             string     `json:"event_slug"`
	Outcome               string     `json:"outcome"`
	OutcomeIndex          int        `json:"outcome_index"`
	Name                  string     `json:"name"`
	Pseudonym             string     `json:"pseudonym"`
	Bio                   string     `json:"bio"`
	ProfileImage          string     `json:"profile_image"`
	ProfileImageOptimized string     `json:"profile_image_optimized"`
	TransactionHash       string     `json:"transaction_hash"`
}

// ActivityType 是 Data API /v2/activity 返回的活动类型。
type ActivityType string

const (
	ActivityTypeTrade              ActivityType = "TRADE"
	ActivityTypeSplit              ActivityType = "SPLIT"
	ActivityTypeMerge              ActivityType = "MERGE"
	ActivityTypeRedeem             ActivityType = "REDEEM"
	ActivityTypeReward             ActivityType = "REWARD"
	ActivityTypeConversion         ActivityType = "CONVERSION"
	ActivityTypeMigration          ActivityType = "MIGRATION"
	ActivityTypeDeposit            ActivityType = "DEPOSIT"
	ActivityTypeWithdrawal         ActivityType = "WITHDRAWAL"
	ActivityTypeYield              ActivityType = "YIELD"
	ActivityTypeMakerRebate        ActivityType = "MAKER_REBATE"
	ActivityTypeTakerRebate        ActivityType = "TAKER_REBATE"
	ActivityTypeReferralReward     ActivityType = "REFERRAL_REWARD"
	ActivityTypeDirectionalSplit   ActivityType = "DIRECTIONAL_SPLIT"
	ActivityTypeDirectionalMerge   ActivityType = "DIRECTIONAL_MERGE"
	ActivityTypeThresholdCompose   ActivityType = "THRESHOLD_COMPOSE"
	ActivityTypeThresholdDecompose ActivityType = "THRESHOLD_DECOMPOSE"
	// ActivityTypeTip 是用户间 pUSD 转账；默认不返回，只有在 type 中显式指定时才返回。
	// Side 为 IN（收到）或 OUT（发出）。
	ActivityTypeTip ActivityType = "TIP"
)

// Activity 表示 Data API /v2/activity 返回的用户活动。
// TokenID 在非 token 活动中可能为空，因此保留为字符串。
type Activity struct {
	ProxyWallet           EthAddress   `json:"proxy_wallet"`
	Timestamp             int64        `json:"timestamp"`
	ConditionID           Keccak256    `json:"condition_id"`
	Type                  ActivityType `json:"type"`
	Size                  float64      `json:"size"`
	USDCSize              float64      `json:"usdc_size"`
	TransactionHash       string       `json:"transaction_hash"`
	Price                 float64      `json:"price"`
	TokenID               string       `json:"token_id"`
	Side                  OrderSide    `json:"side,omitempty"`
	OutcomeIndex          int          `json:"outcome_index"`
	Title                 string       `json:"title"`
	Slug                  string       `json:"slug"`
	Icon                  string       `json:"icon"`
	EventSlug             string       `json:"event_slug"`
	Outcome               string       `json:"outcome"`
	Name                  string       `json:"name"`
	Pseudonym             string       `json:"pseudonym"`
	Bio                   string       `json:"bio"`
	ProfileImage          string       `json:"profile_image"`
	ProfileImageOptimized string       `json:"profile_image_optimized"`
	IsCombo               bool         `json:"is_combo,omitempty"`
}

// HolderResponse 表示持有者信息
type HolderResponse struct {
	TokenID string     `json:"token_id"`
	Address EthAddress `json:"address"`
	Balance float64    `json:"balance"`
}

// DataEnvelope 是 Data API v2 非分页端点的 { "data": ... } 响应外壳。
type DataEnvelope[T any] struct {
	Data T `json:"data"`
}

// DataHealth 是 /v2/status 返回的数据新鲜度。v1 的 GET / 只返回 {"data":"OK"}。
type DataHealth struct {
	ComputedAt string                 `json:"computed_at"`
	AgeSeconds int64                  `json:"age_seconds"`
	Serving    DataServingFreshness   `json:"serving"`
	Ingestion  DataIngestionFreshness `json:"ingestion"`
}

type DataServingFreshness struct {
	LagSeconds *int64                 `json:"lag_seconds"`
	Worst      *string                `json:"worst"`
	Mechanisms []DataServingMechanism `json:"mechanisms"`
}

type DataServingMechanism struct {
	Name         string `json:"name"`
	AgeSeconds   int64  `json:"age_seconds"`
	BlocksBehind *int64 `json:"blocks_behind,omitempty"`
}

type DataIngestionFreshness struct {
	Cursors        int             `json:"cursors"`
	Network        *string         `json:"network"`
	ChainID        int64           `json:"chain_id"`
	MaxSyncedBlock *int64          `json:"max_synced_block"`
	MinSyncedBlock *int64          `json:"min_synced_block"`
	MostLagged     *DataCursorLag  `json:"most_lagged"`
	Lagging        []DataCursorLag `json:"lagging"`
}

type DataCursorLag struct {
	Source    string `json:"source"`
	Block     int64  `json:"block"`
	BehindMax int64  `json:"behind_max"`
}

// Holder 是 /v2/holders 的一个持有人。
// Amount 默认是净持仓份额（完全对冲的钱包为 0）。
type Holder struct {
	ProxyWallet           EthAddress `json:"proxy_wallet"`
	Bio                   string     `json:"bio"`
	TokenID               string     `json:"token_id"`
	Pseudonym             string     `json:"pseudonym"`
	Amount                float64    `json:"amount"`
	DisplayUsernamePublic bool       `json:"display_username_public"`
	OutcomeIndex          int        `json:"outcome_index"`
	Name                  string     `json:"name"`
	ProfileImage          string     `json:"profile_image"`
	ProfileImageOptimized string     `json:"profile_image_optimized"`
	Verified              bool       `json:"verified"`
}

type MarketHolders struct {
	TokenID string   `json:"token_id"`
	Holders []Holder `json:"holders"`
}

// TradedMarkets 由 /v2/user-stats 的 trades 字段生成（v1 /traded 已停用）。
type TradedMarkets struct {
	User   EthAddress `json:"user"`
	Traded int64      `json:"traded"`
}

// UserStats 是 /v2/user-stats 的用户统计。AllTimePnL 原样保留为 JSON。
type UserStats struct {
	ProxyWallet EthAddress      `json:"proxy_wallet"`
	Trades      int64           `json:"trades"`
	BiggestWin  float64         `json:"biggest_win"`
	Views       int64           `json:"views"`
	JoinDate    *int64          `json:"join_date"`
	AllTimePnL  json.RawMessage `json:"all_time_pnl"`
}

type RevisionEntry struct {
	Revision  string `json:"revision"`
	Timestamp int64  `json:"timestamp"`
}

type RevisionPayload struct {
	QuestionID Keccak256       `json:"questionID"`
	Revisions  []RevisionEntry `json:"revisions"`
}

// OpenInterest 是 /v2/oi 的一行。没有持仓的 condition 不返回行。
type OpenInterest struct {
	ConditionID Keccak256 `json:"condition_id"`
	Value       float64   `json:"value"`
}

// MarketVolume 是 /v2/live-volume 中一个市场的 taker 成交量（份额，不是 USD）。
type MarketVolume struct {
	ConditionID Keccak256 `json:"condition_id"`
	Value       float64   `json:"taker_volume"`
}

// LiveVolume 是 /v2/live-volume 的结果。Total 是各市场 taker 成交量之和（份额）。
type LiveVolume struct {
	Total   float64        `json:"taker_volume_total"`
	Markets []MarketVolume `json:"conditions"`
}

// ClosedPosition 是 /v2/positions?status=CLOSED 的一行，Go 字段名沿用 v1 /closed-positions。
type ClosedPosition struct {
	ProxyWallet          EthAddress `json:"proxy_wallet"`
	TokenID              string     `json:"token_id"`
	ConditionID          Keccak256  `json:"condition_id"`
	AvgPrice             float64    `json:"avg_price"`
	TotalBought          float64    `json:"total_size"`
	RealizedPnL          float64    `json:"realized_pnl"`
	PercentRealizedPnL   float64    `json:"percent_realized_pnl"`
	CurrentPrice         float64    `json:"current_price"`
	Timestamp            int64      `json:"last_event_at"` // 最后一次经济事件，Unix 秒
	Title                string     `json:"title"`
	Slug                 string     `json:"slug"`
	Icon                 string     `json:"icon"`
	EventSlug            string     `json:"event_slug"`
	EventID              string     `json:"event_id"`
	Outcome              string     `json:"outcome"`
	OutcomeIndex         int        `json:"outcome_index"`
	ComplementaryOutcome string     `json:"opposite_outcome"`
	ComplementaryTokenID string     `json:"opposite_token_id"`
	EndDate              EndDate    `json:"end_date"`
	NegativeRisk         bool       `json:"negative_risk"`
}

// OtherPositionSize 是 GetOtherPositions 的结果。v1 /other 已停用，
// v2 版本由 /v2/positions?user=&event_id= 的 current_size 求和得到。
type OtherPositionSize struct {
	EventID int        `json:"id"`
	User    EthAddress `json:"user"`
	Size    float64    `json:"size"`
}

// MarketPosition 是 /v2/positions?condition= 的一行（市场锚定），Go 字段名沿用 v1 /v1/market-positions。
type MarketPosition struct {
	ProxyWallet  EthAddress     `json:"proxy_wallet"`
	Name         string         `json:"name"`
	ProfileImage string         `json:"profile_image"`
	Verified     bool           `json:"verified"`
	TokenID      string         `json:"token_id"`
	ConditionID  Keccak256      `json:"condition_id"`
	AvgPrice     float64        `json:"avg_price"`
	Size         float64        `json:"current_size"`
	CurrentPrice float64        `json:"current_price"`
	CurrentValue float64        `json:"current_value"`
	CashPnL      float64        `json:"unrealized_pnl"`
	TotalBought  float64        `json:"total_size"`
	RealizedPnL  float64        `json:"realized_pnl"`
	TotalPnL     float64        `json:"total_pnl"`
	Outcome      string         `json:"outcome"`
	OutcomeIndex int            `json:"outcome_index"`
	Status       PositionStatus `json:"status"`
}

type MarketPositions struct {
	TokenID   string           `json:"token"`
	Positions []MarketPosition `json:"positions"`
}

// BuilderLeaderboardEntry 是 /v2/builders/leaderboard 的一行。Volume 单位是份额。
type BuilderLeaderboardEntry struct {
	Rank        int     `json:"rank"`
	Builder     string  `json:"builder_name"`
	BuilderCode string  `json:"builder_code"`
	Volume      float64 `json:"volume"`
	ActiveUsers int     `json:"active_users"`
	Verified    bool    `json:"verified"`
	BuilderLogo string  `json:"profile_image"`
}

// BuilderVolumeEntry 是 /v2/builders/volume 的一个时间桶中的一个 builder。Volume 单位是份额。
type BuilderVolumeEntry struct {
	Date        string  `json:"date"`
	Builder     string  `json:"builder_name"`
	BuilderCode string  `json:"builder_code"`
	BuilderLogo string  `json:"profile_image"`
	Verified    bool    `json:"verified"`
	Volume      float64 `json:"volume"`
	ActiveUsers int     `json:"active_users"`
	Rank        int     `json:"rank"`
}

// TraderLeaderboardEntry 是 /v2/leaderboard 的一行。Volume 是双边成交份额，不是 USD。
// 用 user 查询单个钱包时，RankPnL 和 RankVolume 有值，Rank 等于当前排序方式对应的名次。
type TraderLeaderboardEntry struct {
	Rank          int        `json:"rank"`
	ProxyWallet   EthAddress `json:"user_id"`
	UserName      string     `json:"user_name"`
	Volume        float64    `json:"volume"`
	PnL           float64    `json:"pnl"`
	ProfileImage  string     `json:"profile_image"`
	XUsername     string     `json:"x_username"`
	VerifiedBadge bool       `json:"verified"`
	RankPnL       int        `json:"rank_pnl,omitempty"`
	RankVolume    int        `json:"rank_volume,omitempty"`
}

type DataPagination struct {
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
	HasMore    bool   `json:"has_more"`
	NextCursor string `json:"next_cursor"`
}

type ComboConditionID string

type ComboEvent struct {
	EventID    string `json:"event_id"`
	EventSlug  string `json:"event_slug"`
	EventTitle string `json:"event_title"`
	EventImage string `json:"event_image"`
}

type ComboMarket struct {
	MarketID         string     `json:"market_id"`
	Slug             string     `json:"slug"`
	Title            string     `json:"title"`
	Question         string     `json:"question"`
	GroupItemTitle   string     `json:"group_item_title"`
	SportsMarketType string     `json:"sports_market_type"`
	Line             *float64   `json:"line"`
	Outcomes         []string   `json:"outcomes"`
	Outcome          string     `json:"outcome"`
	ImageURL         string     `json:"image_url"`
	IconURL          string     `json:"icon_url"`
	Category         string     `json:"category"`
	Subcategory      string     `json:"subcategory"`
	Tags             []string   `json:"tags"`
	EndDate          string     `json:"end_date"`
	Event            ComboEvent `json:"event"`
}

type ComboLeg struct {
	LegIndex     int         `json:"leg_index"`
	PositionID   string      `json:"leg_position_id"`
	ConditionID  string      `json:"leg_condition_id"`
	OutcomeIndex int         `json:"leg_outcome_index"`
	OutcomeLabel string      `json:"leg_outcome_label"`
	Status       string      `json:"leg_status"`
	ResolvedAt   *string     `json:"leg_resolved_at"`
	CurrentPrice float64     `json:"leg_current_price"`
	Market       ComboMarket `json:"market"`
}

// ComboPosition 是 /v2/positions/combos 的一行。v2 中金额字段是 JSON 数字（v1 是字符串）。
type ComboPosition struct {
	ConditionID        ComboConditionID `json:"combo_condition_id"`
	PositionID         string           `json:"combo_position_id"`
	OutcomeIndex       int              `json:"outcome_index"`
	OutcomeLabel       string           `json:"outcome_label"`
	ProxyWallet        EthAddress       `json:"proxy_wallet"`
	SharesBalance      float64          `json:"current_size"`
	EntryAvgPriceUSDC  float64          `json:"entry_avg_price_usdc"`
	EntryCostUSDC      float64          `json:"entry_cost_usdc"`
	GrossEntryCostUSDC float64          `json:"gross_entry_cost_usdc"`
	EntryFeesUSDC      float64          `json:"entry_fees_usdc"`
	RealizedPayoutUSDC float64          `json:"realized_payout_usdc"`
	Status             string           `json:"status"`
	Redeemable         bool             `json:"redeemable"`
	FirstEntryAt       string           `json:"first_entry_at"`
	ResolvedAt         *string          `json:"resolved_at"`
	UpdatedAt          string           `json:"updated_at"`
	UpdatedAtMicros    int64            `json:"updated_at_micros"`
	LegsTotal          int              `json:"legs_total"`
	LegsResolved       int              `json:"legs_resolved"`
	LegsPending        int              `json:"legs_pending"`
	Legs               []ComboLeg       `json:"legs"`
}

// ComboActivity 是 /v2/activity/combos 的一行。ID 的格式是 tx_hash-log_index。
type ComboActivity struct {
	ID          string           `json:"id"`
	Type        string           `json:"type"`
	ProxyWallet EthAddress       `json:"proxy_wallet"`
	ConditionID ComboConditionID `json:"combo_condition_id"`
	PositionID  string           `json:"combo_position_id"`
	AmountUSDC  *float64         `json:"amount_usdc"`
	PayoutUSDC  *float64         `json:"payout_usdc"`
	Timestamp   int64            `json:"timestamp"`
	TxHash      string           `json:"transaction_hash"`
	BlockNumber int64            `json:"block_number"`
	Legs        []ComboLeg       `json:"legs"`
}

type (
	ComboPositionsResponse = DataPage[ComboPosition]
	ComboActivityResponse  = DataPage[ComboActivity]
)

type ApprovalContract struct {
	ID       string     `json:"id"`
	Feature  string     `json:"feature"`
	Token    EthAddress `json:"token"`
	Spender  EthAddress `json:"spender"`
	Standard string     `json:"standard"`
	Amount   string     `json:"amount"`
	Approved bool       `json:"approved"`
}

type ApprovalsResponse struct {
	Address   EthAddress         `json:"address"`
	ChainID   int64              `json:"chain_id"`
	CheckedAt string             `json:"checked_at"`
	Contracts []ApprovalContract `json:"contracts"`
}

// ValueResponse 是 /v2/value 的结果。v2 的价值包含未结算 combo 仓位（按成本计）。
type ValueResponse struct {
	User  EthAddress `json:"proxy_wallet"`
	Value float64    `json:"value"`
}

// MarketValue 表示市场价值信息
type MarketValue struct {
	ConditionID Keccak256 `json:"condition_id"`
	Value       float64   `json:"value"`
}

// EventLiveVolume 表示事件的实时交易量
type EventLiveVolume struct {
	EventID int     `json:"event_id"`
	Volume  float64 `json:"volume"`
}

// UserMetric 表示用户指标
type UserMetric struct {
	Address EthAddress `json:"address"`
	Value   float64    `json:"value"`
	Rank    int        `json:"rank"`
}

// UserRank 表示用户排名
type UserRank struct {
	Address EthAddress `json:"address"`
	Rank    int        `json:"rank"`
	Value   float64    `json:"value"`
}

// PricePoint 是 Data API GET /v2/prices-history 的一个价格点。
// ResolutionSeconds 是这个点实际使用的粒度；最新的一个点是当前价格，粒度为 0。
type PricePoint struct {
	Timestamp         int64   `json:"timestamp"` // Unix 秒
	Price             float64 `json:"price"`
	ResolutionSeconds int     `json:"resolution_seconds"`
}

// PricesHistoryQuery 是 GetPricesHistory 的时间窗口和粒度。窗口有三种形式，
// 至少给一种：Interval；Start（End 可选）；AsOf。
type PricesHistoryQuery struct {
	Interval      string // max, all, 1m, 1w, 1d, 6h, 1h
	Start         int64  // Unix 秒
	End           int64  // Unix 秒
	AsOf          int64  // Unix 秒
	BucketSeconds int    // 粒度（秒），0 表示用服务端默认值
}
