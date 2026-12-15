package types

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ApiCreds 表示API凭证
type ApiCreds struct {
	Key        string `json:"apiKey"`
	Secret     string `json:"secret"`
	Passphrase string `json:"passphrase"`
}

// ClearApiCreds 清理敏感信息（API凭证）
// 安全建议：在不再需要 ApiCreds 时调用此函数清理内存中的敏感信息
// 注意：清理后 ApiCreds 将无法再使用，请确保在清理前不再需要API凭证
func ClearApiCreds(creds *ApiCreds) {
	if creds == nil {
		return
	}
	creds.Key = ""
	creds.Secret = ""
	creds.Passphrase = ""
	// 注意：Go的垃圾回收器会处理字符串的内存清理
	// 但显式清零可以更快地释放内存引用
}

// RequestBody 表示用于HMAC签名的请求体
// 它是一个JSON字符串（json.RawMessage），保留原始结构体的字段顺序
//
// IMPORTANT: To preserve field order for HMAC signature matching with Python:
//   - Body should be a JSON string (json.RawMessage) from json.Marshal of a struct
//   - Do NOT use map[string]interface{} as Go's json.Marshal will sort map keys alphabetically
//   - Structs maintain field order when marshaled, matching Python's dict insertion order
type RequestBody json.RawMessage

// RequestArgs 表示用于签名的请求参数
type RequestArgs struct {
	Method      string       `json:"method"` // GET, POST, DELETE
	RequestPath string       `json:"request_path"`
	Body        *RequestBody `json:"body,omitempty"` // nil means no body
}

// TokenValue 表示带值的代币
type TokenValue struct {
	TokenID string  `json:"token_id"`
	Value   float64 `json:"value"`
}

// Midpoint 表示中间市场价格
type Midpoint TokenValue

// Spread 表示价差值
type Spread TokenValue

// BookParams 表示订单簿查询的参数
type BookParams struct {
	TokenID string `json:"token_id"`
	Side    string `json:"side"` // BUY or SELL
}

// Price 表示代币和方向的价格
type Price struct {
	BookParams
	Price float64 `json:"price"`
}

// UnmarshalJSON 实现Price的自定义JSON反序列化，处理price可能是字符串或数字的情况
func (p *Price) UnmarshalJSON(data []byte) error {
	// 使用临时结构体来解析JSON
	var temp struct {
		TokenID string      `json:"token_id"`
		Side    string      `json:"side"`
		Price   interface{} `json:"price"` // 可能是数字或字符串
	}

	if err := json.Unmarshal(data, &temp); err != nil {
		return err
	}

	// 复制字段
	p.TokenID = temp.TokenID
	p.Side = temp.Side

	// 处理price（可能是数字或字符串）
	switch v := temp.Price.(type) {
	case float64:
		p.Price = v
	case int:
		p.Price = float64(v)
	case int64:
		p.Price = float64(v)
	case string:
		// 尝试解析为浮点数
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			p.Price = parsed
		} else {
			return fmt.Errorf("failed to parse price as float: %w", err)
		}
	default:
		return fmt.Errorf("unexpected price type: %T", v)
	}

	return nil
}

// BidAsk 表示买卖价格
type BidAsk struct {
	BUY  *float64 `json:"BUY,omitempty"`
	SELL *float64 `json:"SELL,omitempty"`
}

// TokenBidAsk 表示特定代币的买卖价格
type TokenBidAsk struct {
	BidAsk
	TokenID string `json:"token_id"`
}

// Token 表示市场代币
type Token struct {
	TokenID string  `json:"token_id"`
	Outcome string  `json:"outcome"`
	Price   float64 `json:"price"`
	Winner  *bool   `json:"winner,omitempty"`
}

// PriceHistory 表示代币的价格历史
type PriceHistory struct {
	TokenID string            `json:"token_id"`
	History []TimeseriesPoint `json:"history"`
}

// MarketPricePoint 是 clob.GetPricesHistory 返回的价格点（沿用旧 CLOB 接口的 t/p 格式）。
type MarketPricePoint struct {
	T int64   `json:"t"` // Unix 时间戳（秒）
	P float64 `json:"p"` // 价格
}

// PricesHistoryResponse 是 clob.GetPricesHistory 的返回值。
type PricesHistoryResponse struct {
	History []MarketPricePoint `json:"history"`
}

// PaginatedResponse 表示分页API响应
type PaginatedResponse[T any] struct {
	Data       []T    `json:"data"`
	NextCursor string `json:"next_cursor"`
	Limit      int    `json:"limit"`
	Count      int    `json:"count"`
}

// OrderType 表示订单类型
type OrderType string

const (
	OrderTypeGTC OrderType = "GTC" // Good Till Cancel
	OrderTypeFOK OrderType = "FOK" // Fill Or Kill
	OrderTypeGTD OrderType = "GTD" // Good Till Date
	OrderTypeFAK OrderType = "FAK" // Fill And Kill
)

// OrderSide 表示订单方向
type OrderSide string

const (
	OrderSideBUY  OrderSide = "BUY"
	OrderSideSELL OrderSide = "SELL"
)

// OrderArgs 表示创建订单的参数。
//
// V2 必填字段：
//
//   - TickSize : 该 token 当前的最小价格步长。SDK 不在下单热路径查询；
//     调用方可使用自己的默认值、Gamma/WS 数据或显式调用市场数据接口获取。
//
// 可选 V2 字段（零值即当前默认行为）：
//
//   - Expiration : GTD 订单过期 unix 秒；0 表示 GTC（不过期）
//   - PostOnly   : 只做 maker；下单瞬间会被 match 则拒单（不上单）
//   - DeferExec  : 静默入态机但不立即撮合；做市商批量预提交场景使用
//
// 当前订单路径统一使用这些 V2 字段。
type OrderArgs struct {
	TokenID string    `json:"token_id"`
	Price   float64   `json:"price"`
	Size    float64   `json:"size"`
	Side    OrderSide `json:"side"`
	// TickSize 是 SDK 构造/校验签名所需的本地输入；官方 /orders body 没有该字段。
	TickSize   TickSize `json:"tick_size"`
	Expiration int64    `json:"expiration,omitempty"` // unix 秒；0 = GTC
	PostOnly   bool     `json:"post_only,omitempty"`
	DeferExec  bool     `json:"defer_exec,omitempty"`

	// NegRisk 可选携带该 token 的 NegRisk 状态，用于 V2 type-3（POLY_1271）
	// 签名选 exchange 域。上游若已从 gamma /markets 或 clob 市场数据拿到该状态
	// （二者都带 negRisk 字段），直接传进来即可让批量下单零网络开销地签对域；
	// 留 nil（未知）则由 SDK 现查 GET /neg-risk 兜底。
	NegRisk *bool `json:"neg_risk,omitempty"`

	// ExchangeVersion 选择签名用的 Exchange 合约。零值（ExchangeVersionAuto）按
	// TokenID 自动识别：V3 市场（position_id）走 Exchange V3，其余走 V2。
	// 只在自动识别不适用时才需要显式设置。
	ExchangeVersion ExchangeVersion `json:"exchange_version,omitempty"`
}

// MarketOrderArgs 表示市价单的业务输入。市价单在 CLOB 上仍是一笔
// 可立即成交的限价单；OrderType 只能是 FOK/FAK，零值默认 FOK。
//
// BUY 只使用 Amount（pUSD 金额），可选 MaxPrice 作为最高成交价；
// SELL 只使用 Shares（outcome token 份额），可选 MinPrice 作为最低成交价。
// MaxPrice/MinPrice 为 0 时，SDK 请求当前订单簿自动估价；显式提供保护价时
// 不再额外请求订单簿，适合业务层已持有实时价格的低延迟路径。
type MarketOrderArgs struct {
	TokenID   string    `json:"token_id"`
	Side      OrderSide `json:"side"`
	Amount    float64   `json:"amount,omitempty"`
	Shares    float64   `json:"shares,omitempty"`
	MaxPrice  float64   `json:"max_price,omitempty"`
	MinPrice  float64   `json:"min_price,omitempty"`
	TickSize  TickSize  `json:"tick_size"`
	OrderType OrderType `json:"order_type,omitempty"`
	DeferExec bool      `json:"defer_exec,omitempty"`
	NegRisk   *bool     `json:"neg_risk,omitempty"`
	// ExchangeVersion 同 OrderArgs.ExchangeVersion。
	ExchangeVersion ExchangeVersion `json:"exchange_version,omitempty"`
}

// FloatString 处理可能来自API的字符串格式的浮点值
type FloatString float64

// UnmarshalJSON 实现FloatString的自定义JSON反序列化
func (fs *FloatString) UnmarshalJSON(data []byte) error {
	// Try parsing as float first
	var f float64
	if err := json.Unmarshal(data, &f); err == nil {
		*fs = FloatString(f)
		return nil
	}

	// Try parsing as string
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	// Handle empty string or "0"
	if s == "" || s == "0" {
		*fs = FloatString(0)
		return nil
	}

	// Parse string as float
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		*fs = FloatString(f)
		return nil
	}

	return fmt.Errorf("cannot parse %q as float", s)
}

// MarshalJSON 实现FloatString的自定义JSON序列化
func (fs FloatString) MarshalJSON() ([]byte, error) {
	return json.Marshal(float64(fs))
}

// Float64 返回float64值
func (fs FloatString) Float64() float64 {
	return float64(fs)
}

// DecimalString 保存 API 返回的十进制原文，避免订单簿价格和数量在 JSON
// 解码时经过 float64 而丢失精度。其 JSON 表示始终是字符串。
type DecimalString string

var decimalStringPattern = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$`)

// ParseDecimalString 校验并保留一个普通十进制字符串。它不接受 NaN、Inf、
// 科学计数法或分数形式。
func ParseDecimalString(value string) (DecimalString, error) {
	if !decimalStringPattern.MatchString(value) {
		return "", fmt.Errorf("invalid decimal string %q", value)
	}
	return DecimalString(value), nil
}

func (d DecimalString) String() string { return string(d) }

// Float64 为确实需要浮点运算的业务提供显式转换。原始 DecimalString 本身仍
// 保留完整精度；调用方应处理转换错误。
func (d DecimalString) Float64() (float64, error) {
	value, err := strconv.ParseFloat(string(d), 64)
	if err != nil {
		return 0, fmt.Errorf("convert decimal %q to float64: %w", d, err)
	}
	return value, nil
}

func (d DecimalString) MarshalJSON() ([]byte, error) {
	if _, err := ParseDecimalString(string(d)); err != nil {
		return nil, err
	}
	return json.Marshal(string(d))
}

func (d *DecimalString) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return fmt.Errorf("decimal value cannot be null")
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		var number json.Number
		if numberErr := json.Unmarshal(data, &number); numberErr != nil {
			return err
		}
		value = number.String()
	}
	parsed, err := ParseDecimalString(value)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// NullableTime 包装*time.Time以处理JSON中的"0"或空字符串
type NullableTime struct {
	*time.Time
}

// UnmarshalJSON 实现NullableTime的自定义JSON反序列化
func (nt *NullableTime) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		// If unmarshaling as string fails, try as number (timestamp)
		var ts int64
		if err2 := json.Unmarshal(data, &ts); err2 == nil {
			if ts == 0 {
				nt.Time = nil // nil for zero/invalid time
				return nil
			}
			t := time.Unix(ts, 0)
			nt.Time = &t
			return nil
		}
		return err
	}

	// Handle "0" or empty string - set to nil
	if s == "" || s == "0" {
		nt.Time = nil
		return nil
	}

	// Try parsing as RFC3339 first (full datetime)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		nt.Time = &t
		return nil
	}

	// Try parsing as Unix timestamp (string format)
	if strings.HasPrefix(s, "1") && len(s) == 10 {
		// Looks like a Unix timestamp string
		var ts int64
		if _, err := fmt.Sscanf(s, "%d", &ts); err == nil {
			t := time.Unix(ts, 0)
			nt.Time = &t
			return nil
		}
	}

	// Try parsing as date-only format (2006-01-02)
	if t, err := time.Parse("2006-01-02", s); err == nil {
		nt.Time = &t
		return nil
	}

	// Try parsing as date with time but no timezone (2006-01-02T15:04:05)
	if strings.Contains(s, "T") && !strings.Contains(s, "Z") && !strings.Contains(s, "+") && !strings.Contains(s, "-") {
		if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
			nt.Time = &t
			return nil
		}
	}

	// If all parsing fails, set to nil
	nt.Time = nil
	return nil
}

// MarshalJSON 实现NullableTime的自定义JSON序列化
func (nt NullableTime) MarshalJSON() ([]byte, error) {
	if nt.Time == nil {
		return json.Marshal("0")
	}
	return json.Marshal(nt.Time.Format(time.RFC3339))
}

// OrderStatus is the SDK's canonical, lowercase order status. The CLOB wire
// API currently uses lowercase values for submission responses and
// ORDER_STATUS_* values for order queries; NormalizeOrderStatus accepts both.
type OrderStatus string

const (
	OrderStatusLive                   OrderStatus = "live"
	OrderStatusMatched                OrderStatus = "matched"
	OrderStatusDelayed                OrderStatus = "delayed"
	OrderStatusInvalid                OrderStatus = "invalid"
	OrderStatusCanceled               OrderStatus = "canceled"
	OrderStatusCanceledMarketResolved OrderStatus = "canceled_market_resolved"
	OrderStatusOpen                   OrderStatus = "open"
	OrderStatusPartiallyFilled        OrderStatus = "partially_filled"
	OrderStatusAccepted               OrderStatus = "accepted"
	OrderStatusUnknown                OrderStatus = "unknown"
	OrderStatusNotSubmitted           OrderStatus = "not_submitted"
	OrderStatusMarketClosed           OrderStatus = "market_closed"
	OrderStatusServerRejected         OrderStatus = "server_rejected"
)

func NormalizeOrderStatus(raw string) OrderStatus {
	status := strings.ToUpper(strings.TrimSpace(raw))
	status = strings.TrimPrefix(status, "ORDER_STATUS_")
	if status == "CANCELLED" {
		status = "CANCELED"
	}
	return OrderStatus(strings.ToLower(status))
}

func (s OrderStatus) Known() bool {
	switch s {
	case OrderStatusLive, OrderStatusMatched, OrderStatusDelayed, OrderStatusInvalid,
		OrderStatusCanceled, OrderStatusCanceledMarketResolved, OrderStatusOpen,
		OrderStatusPartiallyFilled, OrderStatusAccepted, OrderStatusUnknown,
		OrderStatusNotSubmitted, OrderStatusMarketClosed, OrderStatusServerRejected:
		return true
	default:
		return false
	}
}

func (s OrderStatus) IsOpen() bool {
	switch s {
	case OrderStatusLive, OrderStatusOpen, OrderStatusPartiallyFilled, OrderStatusAccepted:
		return true
	default:
		return false
	}
}

func (s OrderStatus) IsTerminal() bool {
	switch s {
	case OrderStatusMatched, OrderStatusInvalid, OrderStatusCanceled,
		OrderStatusCanceledMarketResolved, OrderStatusNotSubmitted,
		OrderStatusMarketClosed, OrderStatusServerRejected:
		return true
	default:
		return false
	}
}

// OpenOrder 表示开放订单
type OpenOrder struct {
	OrderID      Keccak256    `json:"id"` // alias: id
	Status       string       `json:"status"`
	RawStatus    string       `json:"-"`
	Owner        string       `json:"owner"`
	MakerAddress string       `json:"maker_address"`
	ConditionID  Keccak256    `json:"market"`   // alias: market
	TokenID      string       `json:"asset_id"` // alias: asset_id
	Side         OrderSide    `json:"side"`
	OriginalSize FloatString  `json:"original_size"`
	SizeMatched  FloatString  `json:"size_matched"` // alias: size_matched (not filled_size)
	Price        FloatString  `json:"price"`
	Outcome      string       `json:"outcome"`
	Expiration   NullableTime `json:"expiration"`
	OrderType    string       `json:"order_type"` // GTC or GTD
	// Deprecated: 官方自 2026-12-14 起弃用 associate_trades，不保证有值。
	// 需要成交明细时用 GetTrades 按 market 查询，再按 taker_order_id /
	// maker_orders[].order_id 匹配。
	AssociateTrades []string     `json:"associate_trades"`
	CreatedAt       NullableTime `json:"created_at"`
}

func (o *OpenOrder) UnmarshalJSON(data []byte) error {
	type alias OpenOrder
	wire := struct {
		*alias
		Status string `json:"status"`
	}{alias: (*alias)(o)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	o.Status, o.RawStatus = wire.Status, wire.Status
	return nil
}

func (o OpenOrder) NormalizedStatus() OrderStatus {
	if o.RawStatus != "" {
		return NormalizeOrderStatus(o.RawStatus)
	}
	return NormalizeOrderStatus(o.Status)
}

func (o OpenOrder) IsOpen() bool { return o.NormalizedStatus().IsOpen() }

// OrderPostResponse 表示提交订单的响应
// API返回camelCase格式：errorMsg, orderID
type OrderPostResponse struct {
	Success            bool                 `json:"success"`
	OrderID            Keccak256            `json:"orderID"`
	Status             string               `json:"status"`
	RawStatus          string               `json:"-"`
	MakingAmount       string               `json:"makingAmount"`
	TakingAmount       string               `json:"takingAmount"`
	TransactionsHashes []Keccak256          `json:"transactionsHashes,omitempty"`
	TradeIDs           []string             `json:"tradeIDs,omitempty"`
	ErrorMsg           string               `json:"errorMsg"`
	ExpectedOrderID    Keccak256            `json:"-"`
	SettlementState    OrderSettlementState `json:"-"`
	ResolvedTrades     []ClobTrade          `json:"-"`
	Timing             OrderResponseTiming  `json:"-"`
}

func (r *OrderPostResponse) UnmarshalJSON(data []byte) error {
	type alias OrderPostResponse
	wire := struct {
		*alias
		Status string `json:"status"`
	}{alias: (*alias)(r)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	r.Status, r.RawStatus = wire.Status, wire.Status
	return nil
}

func (r OrderPostResponse) NormalizedStatus() OrderStatus {
	if r.RawStatus != "" {
		return NormalizeOrderStatus(r.RawStatus)
	}
	return NormalizeOrderStatus(r.Status)
}

// Accepted 表示 CLOB 已明确接收订单。它只判断接单结果，不代表订单已经成交。
func (r OrderPostResponse) Accepted() bool {
	if r.ErrorMsg != "" {
		return false
	}
	if r.Success {
		return true
	}
	switch r.NormalizedStatus() {
	case OrderStatusLive, OrderStatusMatched, OrderStatusDelayed:
		return true
	default:
		return false
	}
}

// IsUnknown 表示请求可能已经到达 CLOB，但当前无法确认接单结果。
func (r OrderPostResponse) IsUnknown() bool {
	return r.NormalizedStatus() == OrderStatusUnknown
}

// NeedsSettlement 表示订单已撮合，但 SDK 还没有观察到链上结果（交易哈希、
// CONFIRMED 或 FAILED）。撮合本身已经完成；需要链上结果时调用
// AwaitOrderSettlements 或 WaitForOrderFillSettlement。
func (r OrderPostResponse) NeedsSettlement() bool {
	return r.NormalizedStatus() == OrderStatusMatched &&
		len(r.TradeIDs) > 0 &&
		len(r.TransactionsHashes) == 0 &&
		r.SettlementState != OrderSettlementFailed &&
		r.SettlementState != OrderSettlementConfirmed
}

// NeedsFollowUp 表示 Instant 响应的接单结果还不明确，需要通过
// AwaitOrderResult(s) 按 order hash 对账。
//
// NEX 引擎（2026-12-14）把撮合和链上结算分开：下单响应不再带交易哈希。
// 所以"还没有上链"不再算作需要跟进；用 NeedsSettlement 单独判断。
func (r OrderPostResponse) NeedsFollowUp() bool {
	return r.IsUnknown()
}

// DefinitelyNotSubmitted 表示 SDK 能确定该订单没有被 CLOB 接收。
func (r OrderPostResponse) DefinitelyNotSubmitted() bool {
	switch r.NormalizedStatus() {
	case OrderStatusNotSubmitted, OrderStatusMarketClosed, OrderStatusServerRejected:
		return true
	default:
		return false
	}
}

// SendOrderResponse 是官方文档中的响应名称。保留 OrderPostResponse 作为主类型，
// 避免破坏现有调用方。
type SendOrderResponse = OrderPostResponse

// OrderResponseTiming 记录 SDK 从提交到补全异步成交信息的本地耗时。
// 这些字段不参与 CLOB JSON 编解码，便于调用方汇总 p50/p95/p99。
type OrderResponseTiming struct {
	PostDuration               time.Duration
	ReconciliationWaitDuration time.Duration
	SettlementWaitDuration     time.Duration
	TotalDuration              time.Duration
	ReconciliationPollCount    int
	PollCount                  int
	ReconciliationQueryErrors  int
	QueryErrors                int
	Reconciled                 bool
	ReconciliationTimedOut     bool
	SettlementTimedOut         bool
}

// ClobTradeParams 是认证 GET /data/trades 支持的官方过滤器。
type ClobTradeParams struct {
	ID           string
	MakerAddress EthAddress
	Market       ConditionID
	TokenID      TokenID
	Before       int64
	After        int64
}

// ClobTradeStatus 表示 CLOB 成交执行状态。
type ClobTradeStatus string

// UnmarshalJSON 同时兼容官方文档中的 TRADE_STATUS_CONFIRMED 形式和生产
// SDK 当前使用的 CONFIRMED 形式，并统一为短枚举值。
func (s *ClobTradeStatus) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	value = strings.TrimPrefix(strings.ToUpper(value), "TRADE_STATUS_")
	*s = ClobTradeStatus(value)
	return nil
}

// NEX 引擎的状态流是 MATCHED → CONFIRMED 或 FAILED。只有 CONFIRMED 是最终
// 状态：FAILED 之后可以再出现 CONFIRMED。MINED 和 RETRYING 只在旧引擎出现。
const (
	ClobTradeStatusMatched   ClobTradeStatus = "MATCHED"
	ClobTradeStatusMined     ClobTradeStatus = "MINED" // 旧引擎
	ClobTradeStatusConfirmed ClobTradeStatus = "CONFIRMED"
	ClobTradeStatusRetrying  ClobTradeStatus = "RETRYING" // 旧引擎
	ClobTradeStatusFailed    ClobTradeStatus = "FAILED"
)

// Rank 给成交状态排序，用来丢弃乱序到达的旧事件。数值大的状态不会被数值
// 小的状态覆盖。未知状态按 MATCHED 处理。
func (s ClobTradeStatus) Rank() int {
	switch ClobTradeStatus(strings.TrimPrefix(strings.ToUpper(string(s)), "TRADE_STATUS_")) {
	case ClobTradeStatusRetrying:
		return 1
	case ClobTradeStatusMined:
		return 2
	case ClobTradeStatusFailed:
		return 3
	case ClobTradeStatusConfirmed:
		return 4
	default:
		return 0
	}
}

// ClobMakerOrder 是一笔成交中参与撮合的 maker 订单。
type ClobMakerOrder struct {
	OrderID       Keccak256  `json:"order_id"`
	Owner         string     `json:"owner"`
	MakerAddress  EthAddress `json:"maker_address"`
	MatchedAmount string     `json:"matched_amount"`
	Price         string     `json:"price"`
	TokenID       TokenID    `json:"asset_id"`
	Outcome       string     `json:"outcome"`
	Side          OrderSide  `json:"side"`
}

// ClobTrade 表示认证 CLOB GET /data/trades 返回的一笔成交。金额与价格保留
// 官方十进制定点字符串，避免 float64 精度损失。
type ClobTrade struct {
	ID              string           `json:"id"`
	TakerOrderID    Keccak256        `json:"taker_order_id"`
	Market          ConditionID      `json:"market"`
	TokenID         TokenID          `json:"asset_id"`
	Side            OrderSide        `json:"side"`
	Size            string           `json:"size"`
	Price           string           `json:"price"`
	Status          ClobTradeStatus  `json:"status"`
	MatchTime       string           `json:"match_time"`
	LastUpdate      string           `json:"last_update"`
	Outcome         string           `json:"outcome"`
	BucketIndex     int              `json:"bucket_index"`
	Owner           string           `json:"owner"`
	MakerAddress    EthAddress       `json:"maker_address"`
	TransactionHash Keccak256        `json:"transaction_hash"`
	TraderSide      string           `json:"trader_side"`
	ErrorMsg        string           `json:"err_msg"`
	MakerOrders     []ClobMakerOrder `json:"maker_orders"`
}

// OrderSettlementState 是 SDK 观察到的订单成交结算阶段。
type OrderSettlementState string

const (
	OrderSettlementMatched OrderSettlementState = "matched"
	// OrderSettlementMined 只在旧引擎出现；NEX 没有 MINED 状态。
	OrderSettlementMined     OrderSettlementState = "mined"
	OrderSettlementConfirmed OrderSettlementState = "confirmed"
	OrderSettlementFailed    OrderSettlementState = "failed"
	OrderSettlementTimeout   OrderSettlementState = "timeout"
)

// SettlementWait 决定下单等待路径（AndWait、AwaitOrderResults、非 Instant 的
// CreateAndPostOrders）在撮合之后还等不等链上结果。
type SettlementWait int

const (
	// SettlementWaitMatched 是默认值：只等到撮合结果明确，不等链上交易。
	// NEX 引擎下撮合不等待上链，这个级别不增加任何延迟。
	SettlementWaitMatched SettlementWait = iota
	// SettlementWaitConfirmed 等到每笔成交有链上结果（CONFIRMED、交易哈希，
	// 或者持续 FAILED），最长 30 秒。这是 v1.47.0 及更早版本的行为。
	SettlementWaitConfirmed
)

// OrderFillSettlement 汇总一笔订单关联的全部成交及当前结算阶段。
type OrderFillSettlement struct {
	State              OrderSettlementState
	Trades             []ClobTrade
	TransactionsHashes []Keccak256
	Timing             OrderResponseTiming
}

// OrderCancelResponse 表示取消订单的响应
type OrderCancelResponse struct {
	Canceled    []Keccak256          `json:"canceled,omitempty"`
	NotCanceled map[Keccak256]string `json:"not_canceled,omitempty"`
}

// CancelMarketOrdersParams 按 condition、token 或两者的交集撤销开放订单。
// 零值字段不会发送；ConditionID 和 TokenID 不能同时为零值。
// SDK 领域模型使用 ConditionID/TokenID，官方 wire 字段分别是 market/asset_id。
type CancelMarketOrdersParams struct {
	ConditionID ConditionID
	TokenID     TokenID
}

// OrderBookSummary 是 GET /book 与 POST /books 共用的完整订单簿快照。
type OrderBookSummary struct {
	Market         string         `json:"market"`
	TokenID        string         `json:"asset_id"`
	Timestamp      string         `json:"timestamp"`
	Hash           string         `json:"hash"`
	Bids           []OrderLevel   `json:"bids"`
	Asks           []OrderLevel   `json:"asks"`
	MinOrderSize   DecimalString  `json:"min_order_size"`
	TickSize       TickSize       `json:"tick_size"`
	NegRisk        bool           `json:"neg_risk"`
	LastTradePrice *DecimalString `json:"last_trade_price"`
}

// UnmarshalJSON 兼容生产 CLOB 对“尚无成交价”的三种表达：null、空字符串和
// 缺项；三者统一为 nil。字符串 "0" 仍是一个有效十进制值，不会被吞掉。
func (o *OrderBookSummary) UnmarshalJSON(data []byte) error {
	type orderBookSummaryAlias OrderBookSummary
	wire := struct {
		LastTradePrice json.RawMessage `json:"last_trade_price"`
		*orderBookSummaryAlias
	}{orderBookSummaryAlias: (*orderBookSummaryAlias)(o)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	o.LastTradePrice = nil
	if len(wire.LastTradePrice) == 0 || string(wire.LastTradePrice) == "null" || string(wire.LastTradePrice) == `""` {
		return nil
	}
	var value DecimalString
	if err := json.Unmarshal(wire.LastTradePrice, &value); err != nil {
		return fmt.Errorf("invalid last_trade_price: %w", err)
	}
	o.LastTradePrice = &value
	return nil
}

// OrderLevel 表示订单簿中的一个精确价格层级。
type OrderLevel struct {
	Price DecimalString `json:"price"`
	Size  DecimalString `json:"size"`
}

// OrderBookSummaryResponse 保留为源码兼容别名。新代码统一使用
// OrderBookSummary；单查和批量返回同一模型。
type OrderBookSummaryResponse = OrderBookSummary

// ClobMarket 表示CLOB市场
type ClobMarket struct {
	TokenIDs                []Token    `json:"tokens"`
	ConditionID             Keccak256  `json:"condition_id"`
	QuestionID              Keccak256  `json:"question_id"`
	Question                string     `json:"question"`
	Description             string     `json:"description"`
	MarketSlug              string     `json:"market_slug"`
	EndDateISO              *time.Time `json:"end_date_iso,omitempty"`
	GameStartTime           *time.Time `json:"game_start_time,omitempty"`
	SecondsDelay            int        `json:"seconds_delay"`
	EnableOrderBook         bool       `json:"enable_order_book"`
	AcceptingOrders         bool       `json:"accepting_orders"`
	AcceptingOrderTimestamp *time.Time `json:"accepting_order_timestamp,omitempty"`
	MinimumOrderSize        float64    `json:"minimum_order_size"`
	MinimumTickSize         float64    `json:"minimum_tick_size"`
	Active                  bool       `json:"active"`
	Closed                  bool       `json:"closed"`
	Archived                bool       `json:"archived"`
	NegRisk                 bool       `json:"neg_risk"`
	NegRiskMarketID         Keccak256  `json:"neg_risk_market_id"`
}

// TickSize 表示tick大小值
type TickSize string

// Polymarket 当前支持的价格步长。
// Go 没有封闭枚举；业务代码应优先使用这些常量，避免散落字符串魔数。
const (
	TickSize0_1    TickSize = "0.1"
	TickSize0_01   TickSize = "0.01"
	TickSize0_005  TickSize = "0.005"
	TickSize0_0025 TickSize = "0.0025"
	TickSize0_001  TickSize = "0.001"
	TickSize0_0001 TickSize = "0.0001"
)

// TickSizeFromFloat 把业务层的浮点配置转换为 OrderArgs 使用的十进制 tick size。
// 合法性仍由下单前校验负责；本函数只避免各业务重复编写 FormatFloat。
func TickSizeFromFloat(value float64) TickSize {
	return TickSize(strconv.FormatFloat(value, 'f', -1, 64))
}

// RewardRate 表示奖励费率
type RewardRate struct {
	AssetAddress     EthAddress `json:"asset_address"`
	RewardsDailyRate float64    `json:"rewards_daily_rate"`
}

// RewardConfig 表示奖励配置
type RewardConfig struct {
	AssetAddress     EthAddress `json:"asset_address"`
	RewardsDailyRate float64    `json:"rate_per_day"`
	StartDate        time.Time  `json:"start_date"`
	EndDate          time.Time  `json:"end_date"`
	RewardID         *string    `json:"id,omitempty"`
	TotalRewards     float64    `json:"total_rewards"`
	TotalDays        *int       `json:"total_days,omitempty"`
}

// Rewards 表示奖励信息
type Rewards struct {
	Rates            []RewardRate `json:"rates,omitempty"`
	RewardsMinSize   int          `json:"min_size"`
	RewardsMaxSpread float64      `json:"max_spread"`
}

// EarnedReward 表示已获得的奖励
type EarnedReward struct {
	AssetAddress EthAddress `json:"asset_address"`
	Earnings     float64    `json:"earnings"`
	AssetRate    float64    `json:"asset_rate"`
}

// DailyEarnedReward 表示每日获得的奖励
type DailyEarnedReward struct {
	Date         time.Time  `json:"date"`
	AssetAddress EthAddress `json:"asset_address"`
	MakerAddress EthAddress `json:"maker_address"`
	Earnings     float64    `json:"earnings"`
	AssetRate    float64    `json:"asset_rate"`
}

// RewardMarket 表示带奖励的市场
type RewardMarket struct {
	MarketID              string         `json:"market_id"`
	ConditionID           Keccak256      `json:"condition_id"`
	Question              string         `json:"question"`
	MarketSlug            string         `json:"market_slug"`
	EventSlug             string         `json:"event_slug"`
	Image                 string         `json:"image"`
	MakerAddress          EthAddress     `json:"maker_address"`
	Tokens                []Token        `json:"tokens"`
	RewardsConfig         []RewardConfig `json:"rewards_config"`
	Earnings              []EarnedReward `json:"earnings"`
	RewardsMaxSpread      float64        `json:"rewards_max_spread"`
	RewardsMinSize        float64        `json:"rewards_min_size"`
	EarningPercentage     float64        `json:"earning_percentage"`
	Spread                float64        `json:"spread"`
	MarketCompetitiveness float64        `json:"market_competitiveness"`
}

// MarketRewards 表示市场奖励信息
type MarketRewards struct {
	ConditionID           Keccak256      `json:"condition_id"`
	Question              string         `json:"question"`
	MarketSlug            string         `json:"market_slug"`
	EventSlug             string         `json:"event_slug"`
	Image                 string         `json:"image"`
	Tokens                []Token        `json:"tokens"`
	RewardsConfig         []RewardConfig `json:"rewards_config"`
	RewardsMaxSpread      float64        `json:"rewards_max_spread"`
	RewardsMinSize        int            `json:"rewards_min_size"`
	MarketCompetitiveness float64        `json:"market_competitiveness"`
}

// PolygonTrade 表示Polygon上的交易
type PolygonTrade struct {
	TradeID      string     `json:"id"`
	ConditionID  Keccak256  `json:"market"`
	TokenID      string     `json:"asset_id"`
	Side         OrderSide  `json:"side"`
	Price        float64    `json:"price"`
	Size         float64    `json:"size"`
	Timestamp    time.Time  `json:"timestamp"`
	MakerAddress EthAddress `json:"maker_address"`
	TakerAddress EthAddress `json:"taker_address"`
}

// LastTradePrice 表示一个 token 已发生的最后一笔成交。
// Price 保留服务端十进制原文；未成交 token 不使用零值表示，而由单查返回 nil、
// 批量查询省略对应 map key。
type LastTradePrice struct {
	TokenID TokenID       `json:"token_id"`
	Price   DecimalString `json:"price"`
	Side    OrderSide     `json:"side"`
}

// BalanceAllowance 表示余额授权信息。V2 服务端把 balance/allowance 序列化为字符串
// （最小单位的 uint256，例如 "43468934"），所以这里用 string 承接再由调用方解析。
type BalanceAllowance struct {
	Allowance string `json:"allowance"`
	Balance   string `json:"balance"`
	// Allowances 按 spender 合约地址列出授权额度。Protocol V2（Exchange V3）
	// 的授权看 ExchangeV3 地址对应的那一项。
	Allowances map[string]string `json:"allowances,omitempty"`
}

// AssetType 是 CLOB /balance-allowance 的 asset_type 参数。
type AssetType string

const (
	// AssetTypeCollateral 查 pUSD。
	AssetTypeCollateral AssetType = "COLLATERAL"
	// AssetTypeConditional 查 CTF（V1 协议）市场的份额，要带 token id。
	AssetTypeConditional AssetType = "CONDITIONAL"
	// AssetTypeConditionalV2 查 Protocol V2（Exchange V3）市场的份额，要带
	// position id。
	AssetTypeConditionalV2 AssetType = "CONDITIONAL-V2"
)

// ConditionalAssetType 按 token id 选择 CONDITIONAL 或 CONDITIONAL-V2。
func ConditionalAssetType(tokenID string) AssetType {
	if IsExchangeV3TokenID(tokenID) {
		return AssetTypeConditionalV2
	}
	return AssetTypeConditional
}

// APIKey 表示 API 密钥信息
type APIKey struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	CreatedAt time.Time `json:"created_at"`
	Readonly  bool      `json:"readonly,omitempty"`
}

// Notification 表示通知信息
type Notification struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"created_at"`
}
