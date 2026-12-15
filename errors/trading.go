package errors

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// TradingRestriction 是撮合引擎对整个下单请求的限制状态。
// 来源：https://docs.polymarket.com/trading/matching-engine.md
type TradingRestriction string

const (
	// TradingRestrictionRestarting：引擎正在重启（HTTP 425）。按 RetryAfter
	// 等待后重新构造并重新签名订单再提交。
	TradingRestrictionRestarting TradingRestriction = "restarting"
	// TradingRestrictionPostOnly：引擎恢复后的 post-only 阶段（约 2 分钟，
	// HTTP 503，code=post_only_mode）。只接受 post-only 订单和撤单。
	TradingRestrictionPostOnly TradingRestriction = "post_only"
	// TradingRestrictionDisabled：交易关闭（HTTP 503，"trading is disabled"）。
	// 这个响应不能说明撤单是否可用。
	TradingRestrictionDisabled TradingRestriction = "trading_disabled"
)

// TradingRestrictionInfo 描述一次被引擎限制拒绝的请求。
type TradingRestrictionInfo struct {
	Restriction TradingRestriction
	// RetryAfter 来自 Retry-After 头或响应体的 retry_after_seconds；0 表示
	// 服务端没有给出，调用方从 1–2 秒开始退避。
	RetryAfter time.Duration
}

// TradingRestrictionOf 判断 err 是否表示撮合引擎拒绝了整个请求。返回 true 时，
// 这个请求里的订单都没有被接收，不需要按 order hash 对账。
func TradingRestrictionOf(err error) (TradingRestrictionInfo, bool) {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr == nil {
		return TradingRestrictionInfo{}, false
	}
	info := TradingRestrictionInfo{RetryAfter: apiErr.RetryAfter}
	text := strings.ToLower(apiErr.Message + " " + apiErr.RawResponse)
	switch {
	case apiErr.Status == http.StatusTooEarly:
		info.Restriction = TradingRestrictionRestarting
	case apiErr.Status == http.StatusServiceUnavailable &&
		(strings.EqualFold(apiErr.ErrorCode, "post_only_mode") || strings.Contains(text, "post-only mode")):
		info.Restriction = TradingRestrictionPostOnly
	case apiErr.Status == http.StatusServiceUnavailable && strings.Contains(text, "trading is disabled"):
		info.Restriction = TradingRestrictionDisabled
	default:
		return TradingRestrictionInfo{}, false
	}
	if info.RetryAfter <= 0 {
		var body struct {
			RetryAfterSeconds float64 `json:"retry_after_seconds"`
		}
		if json.Unmarshal([]byte(apiErr.RawResponse), &body) == nil && body.RetryAfterSeconds > 0 {
			info.RetryAfter = time.Duration(body.RetryAfterSeconds * float64(time.Second))
		}
	}
	return info, true
}

// OrderRejectReason 是逐单拒绝原因的稳定分类。CLOB 只返回文本；官方建议按
// "HTTP 状态 + 稳定前缀"匹配，这里把匹配规则集中在一处。
type OrderRejectReason string

const (
	OrderRejectNone                OrderRejectReason = ""
	OrderRejectOther               OrderRejectReason = "other"
	OrderRejectInsufficientBalance OrderRejectReason = "insufficient_balance_or_allowance"
	OrderRejectAccountFrozen       OrderRejectReason = "account_frozen"
	OrderRejectAccountPaused       OrderRejectReason = "account_paused"
	OrderRejectAccountUnregistered OrderRejectReason = "account_not_registered"
	OrderRejectOpenOrderLimit      OrderRejectReason = "open_order_limit"
	OrderRejectMatchingWorkLimit   OrderRejectReason = "matching_work_limit"
	// 下面三个只在有 taker 延迟的市场出现：订单被持有，释放时被拒绝。
	OrderRejectHeldExpired       OrderRejectReason = "held_order_expired"
	OrderRejectHeldRiskCheck     OrderRejectReason = "held_order_failed_risk_checks"
	OrderRejectHeldMarketCleared OrderRejectReason = "held_order_market_cleared"
	// OrderRejectCouldNotProcess：引擎没有处理这笔订单。结果不确定，重试前先
	// 查询订单状态。
	OrderRejectCouldNotProcess OrderRejectReason = "could_not_process"
	OrderRejectPostOnlyMode    OrderRejectReason = "post_only_mode"
	OrderRejectTradingDisabled OrderRejectReason = "trading_disabled"
)

var orderRejectPatterns = []struct {
	fragment string
	reason   OrderRejectReason
}{
	{"not enough balance", OrderRejectInsufficientBalance},
	{"account is frozen", OrderRejectAccountFrozen},
	{"account is paused", OrderRejectAccountPaused},
	{"account is not registered", OrderRejectAccountUnregistered},
	{"open order limit reached", OrderRejectOpenOrderLimit},
	{"exceeded the matching work limit", OrderRejectMatchingWorkLimit},
	{"expired while held", OrderRejectHeldExpired},
	{"failed risk checks when released", OrderRejectHeldRiskCheck},
	{"market was cleared while the order was held", OrderRejectHeldMarketCleared},
	{"could not process order", OrderRejectCouldNotProcess},
	{"post-only mode", OrderRejectPostOnlyMode},
	{"trading is disabled", OrderRejectTradingDisabled},
}

// ClassifyOrderReject 把 OrderPostResponse.ErrorMsg（或下单返回的 error 文本）
// 归类。空文本返回 OrderRejectNone，不认识的文本返回 OrderRejectOther。
func ClassifyOrderReject(message string) OrderRejectReason {
	text := strings.ToLower(strings.TrimSpace(message))
	if text == "" {
		return OrderRejectNone
	}
	for _, pattern := range orderRejectPatterns {
		if strings.Contains(text, pattern.fragment) {
			return pattern.reason
		}
	}
	return OrderRejectOther
}

// IsAccountBlocked 表示拒绝原因是账户被冻结、暂停或没有注册。出现这种原因时
// 继续下单没有意义，应该报警并停止这个钱包的交易。
func (r OrderRejectReason) IsAccountBlocked() bool {
	return r == OrderRejectAccountFrozen || r == OrderRejectAccountPaused || r == OrderRejectAccountUnregistered
}
