package types

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// parseTokenIDs parses token IDs from various formats (JSON string, array, etc.)
func parseTokenIDs(value interface{}) []string {
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case []string:
		return v
	case []interface{}:
		result := make([]string, 0, len(v))
		for _, item := range v {
			// Format token ID preserving precision for large numbers
			result = append(result, formatTokenIDString(item))
		}
		return result
	case string:
		// Try to parse as JSON first (API returns JSON string arrays as strings)
		var parsed interface{}
		if err := json.Unmarshal([]byte(v), &parsed); err == nil {
			return parseTokenIDs(parsed)
		}
		// If not JSON, return as single element
		return []string{v}
	default:
		return []string{formatTokenIDString(v)}
	}
}

// formatTokenIDString formats a token ID value to string
// Token IDs should always be treated as strings, never as numbers
func formatTokenIDString(value interface{}) string {
	if value == nil {
		return ""
	}

	switch v := value.(type) {
	case string:
		// Already a string, return as-is
		return v
	case float64:
		// JSON numbers are parsed as float64, convert to string without scientific notation
		// Use %.0f to preserve full precision for large integers
		return fmt.Sprintf("%.0f", v)
	case int:
		return fmt.Sprintf("%d", v)
	case int64:
		return fmt.Sprintf("%d", v)
	default:
		// For any other type, convert to string
		// This ensures Token ID is always a string
		return fmt.Sprintf("%v", v)
	}
}

// parseOutcomes parses outcomes from various formats (JSON string, array, etc.)
// API returns JSON string arrays as strings like "[\"YES\", \"NO\"]"
// Returns []string, converting from any format
func parseOutcomes(value interface{}) []string {
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case []string:
		return v
	case []interface{}:
		result := make([]string, 0, len(v))
		for _, item := range v {
			result = append(result, fmt.Sprintf("%v", item))
		}
		return result
	case string:
		// Try to parse as JSON first (API returns JSON string arrays as strings)
		var parsed interface{}
		if err := json.Unmarshal([]byte(v), &parsed); err == nil {
			return parseOutcomes(parsed)
		}
		// If not JSON, try comma-separated
		parts := strings.Split(v, ",")
		result := make([]string, 0, len(parts))
		for _, part := range parts {
			cleaned := strings.TrimSpace(strings.Trim(part, "[]\"'"))
			if cleaned != "" {
				result = append(result, cleaned)
			}
		}
		return result
	default:
		return []string{fmt.Sprintf("%v", v)}
	}
}

// parseOutcomePrices parses outcome prices from various formats (JSON string, array, etc.)
// API returns JSON string arrays as strings like "[0.95, 0.05]"
// Returns []float64, converting from any format
func parseOutcomePrices(value interface{}) []float64 {
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case []float64:
		return v
	case []interface{}:
		result := make([]float64, 0, len(v))
		for _, item := range v {
			switch val := item.(type) {
			case float64:
				result = append(result, val)
			case float32:
				result = append(result, float64(val))
			case int:
				result = append(result, float64(val))
			case string:
				if f, err := strconv.ParseFloat(val, 64); err == nil {
					result = append(result, f)
				}
			}
		}
		return result
	case string:
		// Try to parse as JSON first (API returns JSON string arrays as strings)
		var parsed interface{}
		if err := json.Unmarshal([]byte(v), &parsed); err == nil {
			return parseOutcomePrices(parsed)
		}
		// If not JSON, try comma-separated
		parts := strings.Split(v, ",")
		result := make([]float64, 0, len(parts))
		for _, part := range parts {
			cleaned := strings.TrimSpace(strings.Trim(part, "[]\"'"))
			if f, err := strconv.ParseFloat(cleaned, 64); err == nil {
				result = append(result, f)
			}
		}
		return result
	default:
		return nil
	}
}

// Event 表示Polymarket事件（与 List events API 的 Event schema 对齐）
// 参考: https://docs.polymarket.com/api-reference/events/list-events
type Event struct {
	// 基础字段
	EventID       string        `json:"id"`
	Slug          string        `json:"slug"`
	Ticker        string        `json:"ticker,omitempty"`
	Subtitle      string        `json:"subtitle,omitempty"`
	Title         string        `json:"title"`
	Description   string        `json:"description"`
	Image         string        `json:"image"`
	Icon          string        `json:"icon,omitempty"`
	FeaturedImage string        `json:"featuredImage,omitempty"`
	Active        bool          `json:"active"`
	Closed        bool          `json:"closed"`
	Archived      bool          `json:"archived"`
	StartDate     *time.Time    `json:"startDate,omitempty"`
	EndDate       *time.Time    `json:"endDate,omitempty"`
	CreationDate  *time.Time    `json:"creationDate,omitempty"`
	ClosedTime    *time.Time    `json:"closedTime,omitempty"`
	Liquidity     FloatString   `json:"liquidity"`
	Volume        FloatString   `json:"volume"`
	Markets       []GammaMarket `json:"markets,omitempty"`
	Tags          []Tag         `json:"tags,omitempty"`

	// 事件元数据
	Category     string     `json:"category,omitempty"`
	Subcategory  string     `json:"subcategory,omitempty"`
	SortBy       string     `json:"sortBy,omitempty"`
	PublishedAt  *time.Time `json:"publishedAt,omitempty"`
	PublishedAt_ string     `json:"published_at,omitempty"` // API 有时返回 snake_case

	// 创建和更新信息
	CreatedAt *time.Time `json:"createdAt,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	CreatedBy string     `json:"createdBy,omitempty"`
	UpdatedBy string     `json:"updatedBy,omitempty"`

	// 事件状态标志
	New                   bool `json:"new,omitempty"`
	Featured              bool `json:"featured,omitempty"`
	Restricted            bool `json:"restricted,omitempty"`
	CYOM                  bool `json:"cyom,omitempty"`
	ShowAllOutcomes       bool `json:"showAllOutcomes,omitempty"`
	ShowMarketImages      bool `json:"showMarketImages,omitempty"`
	EnableNegRisk         bool `json:"enableNegRisk,omitempty"`
	NegRiskAugmented      bool `json:"negRiskAugmented,omitempty"`
	RequiresTranslation   bool `json:"requiresTranslation,omitempty"`
	PendingDeployment     bool `json:"pendingDeployment,omitempty"`
	Deploying             bool `json:"deploying,omitempty"`
	IsTemplate            bool `json:"isTemplate,omitempty"`
	AutomaticallyResolved bool `json:"automaticallyResolved,omitempty"`
	AutomaticallyActive   bool `json:"automaticallyActive,omitempty"`

	// 数值字段
	OpenInterest    *float64 `json:"openInterest,omitempty"`
	Competitive     *float64 `json:"competitive,omitempty"`
	LiquidityAmm    *float64 `json:"liquidityAmm,omitempty"`
	LiquidityClob   *float64 `json:"liquidityClob,omitempty"`
	CommentCount    *int     `json:"commentCount,omitempty"`
	CommentsEnabled *bool    `json:"commentsEnabled,omitempty"`

	// 交易量统计（24小时、1周、1月、1年）
	Volume24hr *float64 `json:"volume24hr,omitempty"`
	Volume1wk  *float64 `json:"volume1wk,omitempty"`
	Volume1mo  *float64 `json:"volume1mo,omitempty"`
	Volume1yr  *float64 `json:"volume1yr,omitempty"`

	// 扩展字段（List events API）
	DisqusThread                 string             `json:"disqusThread,omitempty"`
	ParentEvent                  string             `json:"parentEvent,omitempty"`
	EnableOrderBook              *bool              `json:"enableOrderBook,omitempty"`
	NegRisk                      *bool              `json:"negRisk,omitempty"`
	NegRiskMarketID              string             `json:"negRiskMarketID,omitempty"`
	NegRiskFeeBips               *int               `json:"negRiskFeeBips,omitempty"`
	ImageOptimized               *ImageOptimization `json:"imageOptimized,omitempty"`
	IconOptimized                *ImageOptimization `json:"iconOptimized,omitempty"`
	FeaturedImageOptimized       *ImageOptimization `json:"featuredImageOptimized,omitempty"`
	SubEvents                    []string           `json:"subEvents,omitempty"`
	Series                       []Series           `json:"series,omitempty"`
	Categories                   []Category         `json:"categories,omitempty"`
	Collections                  []Collection       `json:"collections,omitempty"`
	EventDate                    string             `json:"eventDate,omitempty"`
	StartTime                    *time.Time         `json:"startTime,omitempty"`
	EventWeek                    *int               `json:"eventWeek,omitempty"`
	SeriesSlug                   string             `json:"seriesSlug,omitempty"`
	Score                        string             `json:"score,omitempty"`
	Elapsed                      string             `json:"elapsed,omitempty"`
	Period                       string             `json:"period,omitempty"`
	Live                         *bool              `json:"live,omitempty"`
	Ended                        *bool              `json:"ended,omitempty"`
	FinishedTimestamp            *time.Time         `json:"finishedTimestamp,omitempty"`
	GmpChartMode                 string             `json:"gmpChartMode,omitempty"`
	TweetCount                   *int               `json:"tweetCount,omitempty"`
	FeaturedOrder                *int               `json:"featuredOrder,omitempty"`
	EstimateValue                *bool              `json:"estimateValue,omitempty"`
	CantEstimate                 *bool              `json:"cantEstimate,omitempty"`
	EstimatedValue               string             `json:"estimatedValue,omitempty"`
	SpreadsMainLine              *float64           `json:"spreadsMainLine,omitempty"`
	TotalsMainLine               *float64           `json:"totalsMainLine,omitempty"`
	CarouselMap                  string             `json:"carouselMap,omitempty"`
	DeployingTimestamp           *time.Time         `json:"deployingTimestamp,omitempty"`
	ScheduledDeploymentTimestamp *time.Time         `json:"scheduledDeploymentTimestamp,omitempty"`
	GameStatus                   string             `json:"gameStatus,omitempty"`
	TemplateVariables            string             `json:"templateVariables,omitempty"`
	EventCreators                []EventCreator     `json:"eventCreators,omitempty"`
	Chats                        []json.RawMessage  `json:"chats,omitempty"`
	Templates                    []json.RawMessage  `json:"templates,omitempty"`
}

// ImageOptimization 表示图片优化信息（List markets API 中的 imageOptimized/iconOptimized）
// 参考: https://docs.polymarket.com/api-reference/markets/list-markets
type ImageOptimization struct {
	ID                        string   `json:"id,omitempty"`
	ImageURLSource            string   `json:"imageUrlSource,omitempty"`
	ImageURLOptimized         string   `json:"imageUrlOptimized,omitempty"`
	ImageSizeKbSource         *float64 `json:"imageSizeKbSource,omitempty"`
	ImageSizeKbOptimized      *float64 `json:"imageSizeKbOptimized,omitempty"`
	ImageOptimizedComplete    *bool    `json:"imageOptimizedComplete,omitempty"`
	ImageOptimizedLastUpdated string   `json:"imageOptimizedLastUpdated,omitempty"`
	RelID                     *int     `json:"relID,omitempty"`
	Field                     string   `json:"field,omitempty"`
	Relname                   string   `json:"relname,omitempty"`
}

// GammaMarket 表示Gamma市场（与 List markets API 的 Market schema 对齐）
// 参考: https://docs.polymarket.com/api-reference/markets/list-markets
type GammaMarket struct {
	// 基础字段
	MarketID      string      `json:"id"`
	Slug          string      `json:"slug"`
	Question      string      `json:"question"`
	Description   string      `json:"description"`
	Image         string      `json:"image"`
	Icon          string      `json:"icon,omitempty"`
	Active        bool        `json:"active"`
	Closed        bool        `json:"closed"`
	Archived      bool        `json:"archived"`
	StartDate     *time.Time  `json:"startDate,omitempty"`
	EndDate       *time.Time  `json:"endDate,omitempty"`
	ClosedTime    *time.Time  `json:"closedTime,omitempty"`
	Liquidity     FloatString `json:"liquidity"`
	Volume        FloatString `json:"volume"`
	ConditionID   Keccak256   `json:"conditionId"`
	TokenIDs      []string    `json:"clobTokenIds"`
	EventID       string      `json:"eventId,omitempty"`
	Tags          []Tag       `json:"tags,omitempty"`
	Outcomes      []string    `json:"outcomes,omitempty"`      // Parsed from JSON string array if needed
	OutcomePrices []float64   `json:"outcomePrices,omitempty"` // Parsed from JSON string array if needed

	// 市场元数据
	ResolutionSource  string `json:"resolutionSource,omitempty"`
	Category          string `json:"category,omitempty"`
	MarketType        string `json:"marketType,omitempty"`
	FormatType        string `json:"formatType,omitempty"`
	AmmType           string `json:"ammType,omitempty"`
	Fee               string `json:"fee,omitempty"`
	LowerBound        string `json:"lowerBound,omitempty"`
	UpperBound        string `json:"upperBound,omitempty"`
	LowerBoundDate    string `json:"lowerBoundDate,omitempty"`
	UpperBoundDate    string `json:"upperBoundDate,omitempty"`
	TwitterCardImage  string `json:"twitterCardImage,omitempty"`
	XAxisValue        string `json:"xAxisValue,omitempty"`
	YAxisValue        string `json:"yAxisValue,omitempty"`
	DenominationToken string `json:"denominationToken,omitempty"`
	SponsorName       string `json:"sponsorName,omitempty"`
	SponsorImage      string `json:"sponsorImage,omitempty"`
	ShortOutcomes     string `json:"shortOutcomes,omitempty"`
	DisqusThread      string `json:"disqusThread,omitempty"`

	// 创建和更新信息
	CreatedAt                    *time.Time `json:"createdAt,omitempty"`
	UpdatedAt                    *time.Time `json:"updatedAt,omitempty"`
	CreatedBy                    *int       `json:"createdBy,omitempty"`
	UpdatedBy                    *int       `json:"updatedBy,omitempty"`
	SubmittedBy                  string     `json:"submitted_by,omitempty"`
	ResolvedBy                   string     `json:"resolvedBy,omitempty"`
	DeployingTimestamp           *time.Time `json:"deployingTimestamp,omitempty"`
	ScheduledDeploymentTimestamp *time.Time `json:"scheduledDeploymentTimestamp,omitempty"`
	AcceptingOrdersTimestamp     *time.Time `json:"acceptingOrdersTimestamp,omitempty"`
	ReadyTimestamp               *time.Time `json:"readyTimestamp,omitempty"`
	FundedTimestamp              *time.Time `json:"fundedTimestamp,omitempty"`
	CurationOrder                *int       `json:"curationOrder,omitempty"`
	CommentsEnabled              *bool      `json:"commentsEnabled,omitempty"`
	NotificationsEnabled         *bool      `json:"notificationsEnabled,omitempty"`
	MakerBaseFee                 *int       `json:"makerBaseFee,omitempty"`
	TakerBaseFee                 *int       `json:"takerBaseFee,omitempty"`
	Score                        *int       `json:"score,omitempty"`
	PastSlugs                    string     `json:"pastSlugs,omitempty"`
	EventStartTime               *time.Time `json:"eventStartTime,omitempty"`

	// 市场状态标志
	New                          bool `json:"new,omitempty"`
	Featured                     bool `json:"featured,omitempty"`
	Restricted                   bool `json:"restricted,omitempty"`
	WideFormat                   bool `json:"wideFormat,omitempty"`
	SentDiscord                  bool `json:"sentDiscord,omitempty"`
	Approved                     bool `json:"approved,omitempty"`
	Ready                        bool `json:"ready,omitempty"`
	Funded                       bool `json:"funded,omitempty"`
	CYOM                         bool `json:"cyom,omitempty"`
	FpmmLive                     bool `json:"fpmmLive,omitempty"`
	ClearBookOnStart             bool `json:"clearBookOnStart,omitempty"`
	ManualActivation             bool `json:"manualActivation,omitempty"`
	NegRisk                      bool `json:"negRisk,omitempty"`
	NegRiskOther                 bool `json:"negRiskOther,omitempty"`
	RequiresTranslation          bool `json:"requiresTranslation,omitempty"`
	PendingDeployment            bool `json:"pendingDeployment,omitempty"`
	Deploying                    bool `json:"deploying,omitempty"`
	RfqEnabled                   bool `json:"rfqEnabled,omitempty"`
	HoldingRewardsEnabled        bool `json:"holdingRewardsEnabled,omitempty"`
	FeesEnabled                  bool `json:"feesEnabled,omitempty"`
	PagerDutyNotificationEnabled bool `json:"pagerDutyNotificationEnabled,omitempty"`
	EnableOrderBook              bool `json:"enableOrderBook,omitempty"`
	AcceptingOrders              bool `json:"acceptingOrders,omitempty"`
	AutomaticallyResolved        bool `json:"automaticallyResolved,omitempty"`
	AutomaticallyActive          bool `json:"automaticallyActive,omitempty"`
	ShowGmpSeries                bool `json:"showGmpSeries,omitempty"`
	ShowGmpOutcome               bool `json:"showGmpOutcome,omitempty"`

	// 市场组信息
	MarketGroup        *int   `json:"marketGroup,omitempty"`
	GroupItemTitle     string `json:"groupItemTitle,omitempty"`
	GroupItemThreshold string `json:"groupItemThreshold,omitempty"`
	QuestionID         string `json:"questionID,omitempty"`

	// 协议版本和结算（Polymarket Protocol V2，SDK 里叫 Exchange V3）
	//
	// Version 是 "v1"（CTF）或 "v2"（Protocol V2）。2026-12-01 之后新建的加密、
	// 金融、大宗、天气、体育市场都是 "v2"。用 IsProtocolV2 判断。
	Version string `json:"version,omitempty"`
	// PositionIDs 是 Protocol V2 市场的结果 ID，顺序和 Outcomes 一致。v1 市场
	// 没有这个字段。实测 v2 市场的 clobTokenIds 和它相同，所以 TokenIDs 对两种
	// 市场都可用；AssetIDs 按官方规则（按 version 选字段）返回。
	PositionIDs []string `json:"positionIds,omitempty"`
	// ResolutionStatus 是 Protocol V2 市场的结算状态：inactive、active、
	// resolved。v2 市场不填 UmaResolutionStatus / UmaResolutionStatuses；UMA
	// 提案和争议的进度要读 Data API /v2/resolutions 或链上。
	ResolutionStatus string `json:"resolutionStatus,omitempty"`
	// ResolutionMechanism 例如 "oracle"；FeeType 例如 "crypto_fees_v2"。
	ResolutionMechanism string `json:"resolutionMechanism,omitempty"`
	FeeType             string `json:"feeType,omitempty"`
	// FeeSchedule 是真实的手续费参数。makerBaseFee / takerBaseFee 只是"是否
	// 收费"的旧标志（1000 或 0），不是费率。
	FeeSchedule *GammaFeeSchedule `json:"feeSchedule,omitempty"`

	// UMA 相关（只有 v1 市场填写）
	UmaEndDate            string   `json:"umaEndDate,omitempty"`
	UmaResolutionStatus   string   `json:"umaResolutionStatus,omitempty"`
	UmaResolutionStatuses []string `json:"umaResolutionStatuses,omitempty"`
	UmaBond               string   `json:"umaBond,omitempty"`
	UmaReward             string   `json:"umaReward,omitempty"`

	// 数值字段
	VolumeNum    *float64 `json:"volumeNum,omitempty"`
	LiquidityNum *float64 `json:"liquidityNum,omitempty"`
	LiquidityAmm *float64 `json:"liquidityAmm,omitempty"`
	Competitive  *float64 `json:"competitive,omitempty"`
	Spread       *float64 `json:"spread,omitempty"`

	// 日期 ISO 格式字符串
	EndDateIso    string `json:"endDateIso,omitempty"`
	StartDateIso  string `json:"startDateIso,omitempty"`
	UmaEndDateIso string `json:"umaEndDateIso,omitempty"`

	// 日期相关标志
	HasReviewedDates *bool `json:"hasReviewedDates,omitempty"`
	ReadyForCron     *bool `json:"readyForCron,omitempty"`

	// 交易量统计（24小时、1周、1月、1年）
	Volume24hr *float64 `json:"volume24hr,omitempty"`
	Volume1wk  *float64 `json:"volume1wk,omitempty"`
	Volume1mo  *float64 `json:"volume1mo,omitempty"`
	Volume1yr  *float64 `json:"volume1yr,omitempty"`

	// AMM 交易量统计
	Volume24hrAmm *float64 `json:"volume24hrAmm,omitempty"`
	Volume1wkAmm  *float64 `json:"volume1wkAmm,omitempty"`
	Volume1moAmm  *float64 `json:"volume1moAmm,omitempty"`
	Volume1yrAmm  *float64 `json:"volume1yrAmm,omitempty"`
	VolumeAmm     *float64 `json:"volumeAmm,omitempty"`

	// CLOB 交易量统计
	Volume24hrClob *float64 `json:"volume24hrClob,omitempty"`
	Volume1wkClob  *float64 `json:"volume1wkClob,omitempty"`
	Volume1moClob  *float64 `json:"volume1moClob,omitempty"`
	Volume1yrClob  *float64 `json:"volume1yrClob,omitempty"`
	VolumeClob     *float64 `json:"volumeClob,omitempty"`

	// 价格变化
	OneHourPriceChange  *float64 `json:"oneHourPriceChange,omitempty"`
	OneDayPriceChange   *float64 `json:"oneDayPriceChange,omitempty"`
	OneWeekPriceChange  *float64 `json:"oneWeekPriceChange,omitempty"`
	OneMonthPriceChange *float64 `json:"oneMonthPriceChange,omitempty"`
	OneYearPriceChange  *float64 `json:"oneYearPriceChange,omitempty"`

	// 订单簿信息
	LastTradePrice *float64 `json:"lastTradePrice,omitempty"`
	BestBid        *float64 `json:"bestBid,omitempty"`
	BestAsk        *float64 `json:"bestAsk,omitempty"`

	// 奖励相关
	RewardsMinSize   *float64 `json:"rewardsMinSize,omitempty"`
	RewardsMaxSpread *float64 `json:"rewardsMaxSpread,omitempty"`

	// 订单簿配置
	OrderPriceMinTickSize *float64 `json:"orderPriceMinTickSize,omitempty"`
	OrderMinSize          *float64 `json:"orderMinSize,omitempty"`

	// 其他字段
	MarketMakerAddress       string  `json:"marketMakerAddress,omitempty"`
	MailchimpTag             string  `json:"mailchimpTag,omitempty"`
	TwitterCardLocation      string  `json:"twitterCardLocation,omitempty"`
	TwitterCardLastRefreshed string  `json:"twitterCardLastRefreshed,omitempty"`
	TwitterCardLastValidated string  `json:"twitterCardLastValidated,omitempty"`
	Creator                  string  `json:"creator,omitempty"`
	NegRiskRequestID         string  `json:"negRiskRequestID,omitempty"`
	CustomLiveness           *int    `json:"customLiveness,omitempty"`
	SeriesColor              string  `json:"seriesColor,omitempty"`
	ChartColor               string  `json:"chartColor,omitempty"`
	Events                   []Event `json:"events,omitempty"`

	// 体育/游戏相关（List markets API）
	GameStartTime    string   `json:"gameStartTime,omitempty"`
	SecondsDelay     *int     `json:"secondsDelay,omitempty"`
	TeamAID          string   `json:"teamAID,omitempty"`
	TeamBID          string   `json:"teamBID,omitempty"`
	GameId           string   `json:"gameId,omitempty"`
	SportsMarketType string   `json:"sportsMarketType,omitempty"`
	Line             *float64 `json:"line,omitempty"`
	GroupItemRange   string   `json:"groupItemRange,omitempty"`

	// 图片优化（嵌套对象）
	ImageOptimized *ImageOptimization `json:"imageOptimized,omitempty"`
	IconOptimized  *ImageOptimization `json:"iconOptimized,omitempty"`
}

// GammaFeeSchedule 是市场的手续费参数。手续费在撮合时按这个参数计算。
type GammaFeeSchedule struct {
	Rate       float64 `json:"rate"`       // 费率系数，例如 0.01
	Exponent   float64 `json:"exponent"`   // 价格权重的指数
	TakerOnly  bool    `json:"takerOnly"`  // true 表示只有 taker 付费
	RebateRate float64 `json:"rebateRate"` // 返佣比例
}

// IsProtocolV2 表示市场在 Polymarket Protocol V2 上（SDK 里叫 Exchange V3）。
func (m *GammaMarket) IsProtocolV2() bool {
	return strings.EqualFold(m.Version, "v2")
}

// AssetIDs 返回下单、查订单簿、订阅行情要用的结果 ID，顺序和 Outcomes 一致。
// Protocol V2 市场用 positionIds，其他市场用 clobTokenIds。
func (m *GammaMarket) AssetIDs() []string {
	if m.IsProtocolV2() && len(m.PositionIDs) > 0 {
		return m.PositionIDs
	}
	return m.TokenIDs
}

// IsResolved 表示市场已经结算。Protocol V2 市场看 ResolutionStatus，其他市场
// 看 UmaResolutionStatus。
func (m *GammaMarket) IsResolved() bool {
	if m.IsProtocolV2() {
		return strings.EqualFold(m.ResolutionStatus, "resolved")
	}
	return strings.EqualFold(m.UmaResolutionStatus, "resolved")
}

// UnmarshalJSON 实现GammaMarket的自定义JSON反序列化
// 处理 outcomes、outcomePrices、clobTokenIds 和 umaResolutionStatuses 的字符串解析（API返回JSON字符串数组）
// 时间字段使用标准库自动解析 RFC3339 格式
func (m *GammaMarket) UnmarshalJSON(data []byte) error {
	// 先解析到 map 以便预处理字符串数组字段
	var rawData map[string]interface{}
	if err := json.Unmarshal(data, &rawData); err != nil {
		return err
	}

	// 预处理 outcomes（如果是 JSON 字符串）
	if val, ok := rawData["outcomes"]; ok && val != nil {
		if str, ok := val.(string); ok {
			parsed := parseOutcomes(str)
			if parsed != nil {
				rawData["outcomes"] = parsed
			}
		}
	}

	// 预处理 outcomePrices（如果是 JSON 字符串）
	if val, ok := rawData["outcomePrices"]; ok && val != nil {
		if str, ok := val.(string); ok {
			parsed := parseOutcomePrices(str)
			if parsed != nil {
				rawData["outcomePrices"] = parsed
			}
		}
	}

	// 预处理 clobTokenIds（如果是 JSON 字符串）
	if val, ok := rawData["clobTokenIds"]; ok && val != nil {
		if str, ok := val.(string); ok {
			parsed := parseTokenIDs(str)
			if parsed != nil {
				rawData["clobTokenIds"] = parsed
			}
		} else {
			// 如果不是字符串，也尝试解析（可能是数组或其他格式）
			parsed := parseTokenIDs(val)
			if parsed != nil {
				rawData["clobTokenIds"] = parsed
			}
		}
	}

	// 预处理 umaResolutionStatuses（如果是 JSON 字符串）
	if val, ok := rawData["umaResolutionStatuses"]; ok && val != nil {
		if str, ok := val.(string); ok {
			parsed := parseOutcomes(str) // 使用 parseOutcomes 解析字符串数组
			if parsed != nil {
				rawData["umaResolutionStatuses"] = parsed
			}
		} else {
			// 如果不是字符串，也尝试解析（可能是数组或其他格式）
			parsed := parseOutcomes(val)
			if parsed != nil {
				rawData["umaResolutionStatuses"] = parsed
			}
		}
	}

	// 处理 closedTime 字段（API可能返回非标准格式，如 "2025-12-02 23:49:11+00"）
	if val, ok := rawData["closedTime"]; ok && val != nil {
		if str, ok := val.(string); ok && str != "" {
			// 尝试解析多种时间格式
			timeFormats := []string{
				time.RFC3339,
				"2006-01-02 15:04:05-07",
				"2006-01-02 15:04:05+00",
				"2006-01-02T15:04:05Z",
				"2006-01-02T15:04:05-07:00",
			}
			var parsedTime *time.Time
			for _, format := range timeFormats {
				if t, err := time.Parse(format, str); err == nil {
					parsedTime = &t
					break
				}
			}
			if parsedTime != nil {
				rawData["closedTime"] = parsedTime.Format(time.RFC3339)
			} else {
				// 如果无法解析，移除该字段以避免错误
				delete(rawData, "closedTime")
			}
		}
	}

	// 重新序列化并反序列化到结构体
	processedData, err := json.Marshal(rawData)
	if err != nil {
		return err
	}

	// 使用临时结构体进行标准反序列化（时间字段会自动解析 RFC3339 格式）
	type Alias GammaMarket
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(m),
	}

	return json.Unmarshal(processedData, aux)
}

// GetOutcomePrices 获取结果价格映射
func GetOutcomePrices(m *GammaMarket) map[string]float64 {
	if m == nil {
		return make(map[string]float64)
	}
	outcomePrices := make(map[string]float64)
	for i, tokenId := range m.TokenIDs {
		outcomePrices[tokenId] = m.OutcomePrices[i]
	}
	return outcomePrices
}

// GetOutcomeNames 获取结果名称映射
func GetOutcomeNames(m *GammaMarket) map[string]string {
	if m == nil {
		return make(map[string]string)
	}
	outcomeNames := make(map[string]string)
	for i, tokenId := range m.TokenIDs {
		outcomeNames[tokenId] = m.Outcomes[i]
	}
	return outcomeNames
}

// Category 表示分类（Event/Market 等嵌套）
type Category struct {
	ID             string `json:"id"`
	Label          string `json:"label,omitempty"`
	ParentCategory string `json:"parentCategory,omitempty"`
	Slug           string `json:"slug,omitempty"`
	PublishedAt    string `json:"publishedAt,omitempty"`
	CreatedBy      string `json:"createdBy,omitempty"`
	UpdatedBy      string `json:"updatedBy,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
}

// Collection 表示合集（Event 嵌套）
type Collection struct {
	ID          string `json:"id"`
	Ticker      string `json:"ticker,omitempty"`
	Slug        string `json:"slug,omitempty"`
	Title       string `json:"title,omitempty"`
	Subtitle    string `json:"subtitle,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Layout      string `json:"layout,omitempty"`
	Active      bool   `json:"active,omitempty"`
	Closed      bool   `json:"closed,omitempty"`
	Archived    bool   `json:"archived,omitempty"`
}

// Tag 表示标签
type Tag struct {
	TagID               string     `json:"id"`
	Label               string     `json:"label"`
	Slug                string     `json:"slug"`
	ForceShow           bool       `json:"forceShow"`
	ForceHide           bool       `json:"forceHide"`
	IsCarousel          bool       `json:"isCarousel,omitempty"`
	PublishedAt         *time.Time `json:"publishedAt,omitempty"`
	CreatedBy           *int       `json:"createdBy,omitempty"`
	UpdatedBy           *int       `json:"updatedBy,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
	RequiresTranslation bool       `json:"requiresTranslation,omitempty"`
}

// UnmarshalJSON 实现Tag的自定义JSON反序列化
// 处理publishedAt字段的非标准时间格式
func (t *Tag) UnmarshalJSON(data []byte) error {
	// 先解析到 map 以便预处理时间字段
	var rawData map[string]interface{}
	if err := json.Unmarshal(data, &rawData); err != nil {
		return err
	}

	// 处理 publishedAt 字段（API可能返回非标准格式，如 "2023-10-25 18:55:50.674+00"）
	if val, ok := rawData["publishedAt"]; ok && val != nil {
		if str, ok := val.(string); ok && str != "" {
			// 尝试解析多种时间格式
			timeFormats := []string{
				time.RFC3339,
				"2006-01-02 15:04:05-07",
				"2006-01-02 15:04:05+00",
				"2006-01-02 15:04:05.000-07",
				"2006-01-02 15:04:05.000+00",
				"2006-01-02T15:04:05Z",
				"2006-01-02T15:04:05-07:00",
			}
			var parsedTime *time.Time
			for _, format := range timeFormats {
				if parsed, err := time.Parse(format, str); err == nil {
					parsedTime = &parsed
					break
				}
			}
			if parsedTime != nil {
				rawData["publishedAt"] = parsedTime.Format(time.RFC3339)
			} else {
				// 如果无法解析，移除该字段以避免错误
				delete(rawData, "publishedAt")
			}
		}
	}

	// 重新序列化并反序列化到结构体
	processedData, err := json.Marshal(rawData)
	if err != nil {
		return err
	}

	// 使用临时结构体进行标准反序列化（时间字段会自动解析 RFC3339 格式）
	type Alias Tag
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(t),
	}

	return json.Unmarshal(processedData, aux)
}

// TagRelation 表示标签关系
type TagRelation struct {
	TagID        int `json:"tag_id"`
	RelatedTagID int `json:"related_tag_id"`
	Count        int `json:"count"`
}

// RelatedTag is the relationship record returned by Gamma's related-tags
// endpoints. It intentionally differs from the legacy aggregate TagRelation.
type RelatedTag struct {
	ID           string `json:"id"`
	TagID        int    `json:"tagID"`
	RelatedTagID int    `json:"relatedTagID"`
	Rank         int    `json:"rank"`
}

// SearchResult 表示搜索结果
type SearchResult struct {
	Events     []Event       `json:"events"`
	Markets    []GammaMarket `json:"markets"`
	Tags       []Tag         `json:"tags"`
	Profiles   []interface{} `json:"profiles"` // Profile type not defined in Python version
	Pagination Pagination    `json:"pagination"`
}

// Series 表示系列
type Series struct {
	SeriesID          int               `json:"id"`
	Ticker            string            `json:"ticker,omitempty"`
	Slug              string            `json:"slug"`
	Title             string            `json:"title"`
	Subtitle          string            `json:"subtitle,omitempty"`
	SeriesType        string            `json:"seriesType,omitempty"`
	Recurrence        string            `json:"recurrence"`
	Description       string            `json:"description"`
	Image             string            `json:"image,omitempty"`
	Icon              string            `json:"icon,omitempty"`
	Layout            string            `json:"layout,omitempty"`
	Active            bool              `json:"active,omitempty"`
	Closed            bool              `json:"closed"`
	Archived          bool              `json:"archived,omitempty"`
	New               bool              `json:"new,omitempty"`
	Featured          bool              `json:"featured,omitempty"`
	Restricted        bool              `json:"restricted,omitempty"`
	IsTemplate        bool              `json:"isTemplate,omitempty"`
	TemplateVariables bool              `json:"templateVariables,omitempty"`
	PublishedAt       string            `json:"publishedAt,omitempty"`
	CreatedBy         string            `json:"createdBy,omitempty"`
	UpdatedBy         string            `json:"updatedBy,omitempty"`
	CreatedAt         time.Time         `json:"createdAt"`
	UpdatedAt         time.Time         `json:"updatedAt"`
	CommentsEnabled   bool              `json:"commentsEnabled,omitempty"`
	Competitive       string            `json:"competitive,omitempty"`
	Volume24hr        *float64          `json:"volume24hr,omitempty"`
	Volume            *float64          `json:"volume,omitempty"`
	Liquidity         *float64          `json:"liquidity,omitempty"`
	StartDate         string            `json:"startDate,omitempty"`
	PythTokenID       string            `json:"pythTokenID,omitempty"`
	CGAssetName       string            `json:"cgAssetName,omitempty"`
	Score             *int              `json:"score,omitempty"`
	Events            []Event           `json:"events,omitempty"`
	Collections       []Collection      `json:"collections,omitempty"`
	Categories        []Category        `json:"categories,omitempty"`
	Tags              []Tag             `json:"tags,omitempty"`
	CommentCount      *int              `json:"commentCount,omitempty"`
	Chats             []json.RawMessage `json:"chats,omitempty"`
}

// UnmarshalJSON 实现Series的自定义JSON反序列化，处理id可能是字符串或数字的情况
func (s *Series) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	var idString string
	if err := json.Unmarshal(raw["id"], &idString); err != nil {
		var idNumber int
		if numberErr := json.Unmarshal(raw["id"], &idNumber); numberErr != nil {
			return fmt.Errorf("failed to parse series id: %w", err)
		}
		idString = strconv.Itoa(idNumber)
	}
	id, err := strconv.Atoi(idString)
	if err != nil {
		return fmt.Errorf("failed to parse series id as int: %w", err)
	}
	raw["id"] = json.RawMessage(strconv.Itoa(id))
	// Older responses used snake_case for these timestamps.
	if _, ok := raw["createdAt"]; !ok {
		raw["createdAt"] = raw["created_at"]
	}
	if _, ok := raw["updatedAt"]; !ok {
		raw["updatedAt"] = raw["updated_at"]
	}
	for _, key := range []string{"createdAt", "updatedAt"} {
		var value string
		if err := json.Unmarshal(raw[key], &value); err != nil || value == "" {
			continue
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05.000-07", "2006-01-02 15:04:05-07"} {
			if parsed, parseErr := time.Parse(layout, value); parseErr == nil {
				raw[key], _ = json.Marshal(parsed.Format(time.RFC3339Nano))
				break
			}
		}
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	type alias Series
	return json.Unmarshal(normalized, (*alias)(s))
}

// Team 表示体育团队
type Team struct {
	TeamID       int       `json:"id"`
	Name         string    `json:"name"`
	League       string    `json:"league"`
	Abbreviation string    `json:"abbreviation"`
	Logo         string    `json:"logo"`
	Record       string    `json:"record"`
	Alias        string    `json:"alias"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (t *Team) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for _, key := range []string{"createdAt", "updatedAt"} {
		var value string
		if err := json.Unmarshal(raw[key], &value); err != nil || value == "" {
			continue
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05.000-07", "2006-01-02 15:04:05-07"} {
			if parsed, parseErr := time.Parse(layout, value); parseErr == nil {
				raw[key], _ = json.Marshal(parsed.Format(time.RFC3339Nano))
				break
			}
		}
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	type alias Team
	return json.Unmarshal(normalized, (*alias)(t))
}

// Sport 表示体育元数据
type Sport struct {
	SportID int      `json:"id"`
	Name    string   `json:"name"`
	Leagues []string `json:"leagues"`
}

// SportsMetadata and SportsMarketTypesResponse match the current /sports
// endpoints. Several fields are encoded as strings by Gamma, including tags
// and series.
type SportsMetadata struct {
	Sport      string `json:"sport"`
	Image      string `json:"image"`
	Resolution string `json:"resolution"`
	Ordering   string `json:"ordering"`
	Tags       string `json:"tags"`
	Series     string `json:"series"`
}

type SportsMarketTypesResponse struct {
	MarketTypes []string `json:"marketTypes"`
}

type EventCreator struct {
	ID            string `json:"id"`
	CreatorName   string `json:"creatorName"`
	CreatorHandle string `json:"creatorHandle"`
	CreatorURL    string `json:"creatorUrl"`
	CreatorImage  string `json:"creatorImage"`
	CreatedAt     string `json:"createdAt,omitempty"`
	UpdatedAt     string `json:"updatedAt,omitempty"`
}

type EventTweetCount struct {
	TweetCount int `json:"tweetCount"`
}

type Count struct {
	Count int `json:"count"`
}

type MarketDescription struct {
	Description string `json:"description"`
}

type Pagination struct {
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
	Total      int    `json:"total,omitempty"`
	HasMore    bool   `json:"has_more,omitempty"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type EventsPagination struct {
	Data       []Event    `json:"data"`
	Pagination Pagination `json:"pagination"`
}

type MarketsPage struct {
	Markets    []GammaMarket `json:"markets"`
	NextCursor string        `json:"next_cursor"`
}

type EventsPage struct {
	Events     []Event `json:"events"`
	NextCursor string  `json:"next_cursor"`
}

type SeriesSummary struct {
	ID               string   `json:"id"`
	Title            *string  `json:"title"`
	Slug             *string  `json:"slug"`
	EventDates       []string `json:"eventDates"`
	EventWeeks       []int    `json:"eventWeeks"`
	EarliestOpenWeek *int     `json:"earliest_open_week"`
	EarliestOpenDate *string  `json:"earliest_open_date"`
}

type CommentParentEntityType string

const (
	CommentParentEvent  CommentParentEntityType = "Event"
	CommentParentSeries CommentParentEntityType = "Series"
	CommentParentMarket CommentParentEntityType = "market"
)

type CommentPosition struct {
	TokenID      *string `json:"tokenId"`
	PositionSize *string `json:"positionSize"`
}

type CommentProfile struct {
	Name                  *string            `json:"name"`
	Pseudonym             *string            `json:"pseudonym"`
	DisplayUsernamePublic *bool              `json:"displayUsernamePublic"`
	Bio                   *string            `json:"bio"`
	IsMod                 *bool              `json:"isMod"`
	IsCreator             *bool              `json:"isCreator"`
	ProxyWallet           *string            `json:"proxyWallet"`
	BaseAddress           *string            `json:"baseAddress"`
	ProfileImage          *string            `json:"profileImage"`
	ProfileImageOptimized *ImageOptimization `json:"profileImageOptimized"`
	Positions             []CommentPosition  `json:"positions"`
}

type Reaction struct {
	ID           string          `json:"id"`
	CommentID    *int            `json:"commentID"`
	ReactionType *string         `json:"reactionType"`
	Icon         *string         `json:"icon"`
	UserAddress  *string         `json:"userAddress"`
	CreatedAt    *time.Time      `json:"createdAt"`
	Profile      *CommentProfile `json:"profile"`
}

// Comment 与当前 Gamma camelCase 响应一致。
type Comment struct {
	ID               string          `json:"id"`
	Body             *string         `json:"body"`
	ParentEntityType *string         `json:"parentEntityType"`
	ParentEntityID   *int            `json:"parentEntityID"`
	ParentCommentID  *string         `json:"parentCommentID"`
	UserAddress      *string         `json:"userAddress"`
	ReplyAddress     *string         `json:"replyAddress"`
	CreatedAt        *time.Time      `json:"createdAt"`
	UpdatedAt        *time.Time      `json:"updatedAt"`
	Profile          *CommentProfile `json:"profile"`
	Reactions        []Reaction      `json:"reactions"`
	ReportCount      *int            `json:"reportCount"`
	ReactionCount    *int            `json:"reactionCount"`
}

type PublicProfileUser struct {
	ID      string `json:"id"`
	Creator bool   `json:"creator"`
	Mod     bool   `json:"mod"`
}

// Profile 表示 /public-profile 的公开资料响应。
type Profile struct {
	CreatedAt             *time.Time          `json:"createdAt"`
	ProxyWallet           *string             `json:"proxyWallet"`
	ProfileImage          *string             `json:"profileImage"`
	DisplayUsernamePublic *bool               `json:"displayUsernamePublic"`
	Bio                   *string             `json:"bio"`
	Pseudonym             *string             `json:"pseudonym"`
	Name                  *string             `json:"name"`
	Users                 []PublicProfileUser `json:"users"`
	XUsername             *string             `json:"xUsername"`
	VerifiedBadge         *bool               `json:"verifiedBadge"`
}

// GammaProfile is returned by /profiles/user_address/{address}. Profile above
// remains the public-profile response for backward compatibility.
type GammaProfile struct {
	ID                    string             `json:"id"`
	Name                  string             `json:"name"`
	User                  int                `json:"user"`
	Referral              string             `json:"referral"`
	CreatedBy             *int               `json:"createdBy,omitempty"`
	UpdatedBy             *int               `json:"updatedBy,omitempty"`
	CreatedAt             string             `json:"createdAt,omitempty"`
	UpdatedAt             string             `json:"updatedAt,omitempty"`
	UTMSource             string             `json:"utmSource,omitempty"`
	UTMMedium             string             `json:"utmMedium,omitempty"`
	UTMCampaign           string             `json:"utmCampaign,omitempty"`
	UTMContent            string             `json:"utmContent,omitempty"`
	UTMTerm               string             `json:"utmTerm,omitempty"`
	WalletActivated       bool               `json:"walletActivated"`
	Pseudonym             string             `json:"pseudonym"`
	DisplayUsernamePublic bool               `json:"displayUsernamePublic"`
	ProfileImage          string             `json:"profileImage"`
	Bio                   string             `json:"bio"`
	ProxyWallet           string             `json:"proxyWallet"`
	ProfileImageOptimized *ImageOptimization `json:"profileImageOptimized,omitempty"`
	IsCloseOnly           bool               `json:"isCloseOnly"`
	IsCertReq             bool               `json:"isCertReq"`
	CertReqDate           string             `json:"certReqDate,omitempty"`
}

// SimplifiedMarket 表示简化市场（只包含基本字段）
type SimplifiedMarket struct {
	MarketID    string    `json:"id"`
	Slug        string    `json:"slug"`
	Question    string    `json:"question"`
	Image       string    `json:"image"`
	Active      bool      `json:"active"`
	Closed      bool      `json:"closed"`
	ConditionID Keccak256 `json:"conditionId"`
	TokenIDs    []string  `json:"clobTokenIds"`
	Outcomes    []string  `json:"outcomes,omitempty"`
}

// HasDispute 检查市场是否有dispute状态
// HasDispute 检查市场是否有争议
func HasDispute(m *GammaMarket) bool {
	if m == nil {
		return false
	}

	// 检查 umaResolutionStatus 字段
	if m.UmaResolutionStatus != "" {
		if strings.Contains(strings.ToLower(m.UmaResolutionStatus), "dispute") {
			return true
		}
	}

	// 检查 umaResolutionStatuses 数组
	if len(m.UmaResolutionStatuses) > 0 {
		for _, status := range m.UmaResolutionStatuses {
			if strings.Contains(strings.ToLower(status), "dispute") {
				return true
			}
		}
	}

	return false
}
