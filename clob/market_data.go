package clob

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/polymas/go-polymarket-sdk/internal"
	"github.com/polymas/go-polymarket-sdk/internal/pricehistory"
	http "github.com/polymas/go-polymarket-sdk/internal/transport"
	"github.com/polymas/go-polymarket-sdk/types"
)

// tokenIDPattern: ERC1155 tokenId 是 uint256 的十进制字符串，1~78 位数字
// （uint256 max = 2^256-1 共 78 位）。SDK 在调用批量端点前用此模式预过滤，
// 把明显非法的输入（hex / 字母 / 过长 / 全 0）直接挡掉，避免无意义的网关
// 往返。
var tokenIDPattern = regexp.MustCompile(`^[0-9]{1,78}$`)

// isValidTokenIDFormat 判断字符串是否是合法格式的 ERC1155 tokenId。
// 注意：仅做格式校验，不保证该 token 在链上存在或市场仍然有效——这两类
// "格式合法但不存在/已结算" 的情况由网关返回缺失项，业务层视 len(result)
// 短于输入长度即可识别。
func isValidTokenIDFormat(id string) bool {
	if !tokenIDPattern.MatchString(id) {
		return false
	}
	// 拒绝全 0（"0"、"00" 等），它们格式合法但语义无效
	if strings.Trim(id, "0") == "" {
		return false
	}
	return true
}

// sanitizeTokenIDs 对批量端点的输入做三重清洗：
//  1. trim 前后空白（实测 V2 网关不做 trim，"  V1  " 会被当作未知 token）
//  2. 丢弃空串和格式非法（非数字 / 超过 78 位 / 全 0）的项
//  3. 按原顺序去重（V2 网关也会自动 dedupe，但提前去重能减少请求体大小）
//
// 实测（2026-05-07，V2 数据面 = clob.polymarket.com）：批量端点对绝大多数
// 坏 token 是容错的——空串、null、不存在的 77 位数、字母串都会被静默丢弃，
// 整批仍 200。唯二会触发 400 Invalid payload 的是：① token_id 不是 JSON
// 字符串（数字/数组/bool）；② 顶层不是数组。SDK 编码层用 map[string]string
// 已规避 ①，本函数主要为节省往返 + 让业务层透明处理坏数据。
func sanitizeTokenIDs(tokenIDs []string) []string {
	seen := make(map[string]struct{}, len(tokenIDs))
	cleaned := make([]string, 0, len(tokenIDs))
	for _, id := range tokenIDs {
		id = strings.TrimSpace(id)
		if !isValidTokenIDFormat(id) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
	}
	return cleaned
}

// sanitizeBookParams 与 sanitizeTokenIDs 同语义，但对 BookParams 按
// (TokenID, Side) 去重，保留 BUY/SELL 同 token 的独立请求。
func sanitizeBookParams(requests []types.BookParams) []types.BookParams {
	type key struct{ tokenID, side string }
	seen := make(map[key]struct{}, len(requests))
	cleaned := make([]types.BookParams, 0, len(requests))
	for _, req := range requests {
		req.TokenID = strings.TrimSpace(req.TokenID)
		if !isValidTokenIDFormat(req.TokenID) {
			continue
		}
		k := key{req.TokenID, req.Side}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		cleaned = append(cleaned, req)
	}
	return cleaned
}

// payloadSnippet 截取请求体首 200 字符，用于在批量端点失败时把发出去的
// JSON 摘要带进 error message，避免线上只能看到 "HTTP 400: Invalid payload"。
func payloadSnippet(body []byte) string {
	const max = 200
	if len(body) <= max {
		return string(body)
	}
	return string(body[:max]) + "...(truncated)"
}

// PricesHistoryOptions 是 GetPricesHistory 的可选参数。至少要给 Interval 或
// StartTs 中的一个。
type PricesHistoryOptions struct {
	StartTs  *int64 // 仅返回此 Unix 时间戳之后的数据
	EndTs    *int64 // 仅返回此 Unix 时间戳之前的数据
	Interval string // 聚合间隔: max, all, 1m, 1w, 1d, 6h, 1h
	Fidelity *int   // 粒度（分钟）。换算成 bucket_seconds 发给 Data API
}

// PricesHistoryOption 函数选项类型
type PricesHistoryOption func(*PricesHistoryOptions)

// WithPricesHistoryStartTs 设置起始时间戳
func WithPricesHistoryStartTs(ts int64) PricesHistoryOption {
	return func(o *PricesHistoryOptions) {
		o.StartTs = &ts
	}
}

// WithPricesHistoryEndTs 设置结束时间戳
func WithPricesHistoryEndTs(ts int64) PricesHistoryOption {
	return func(o *PricesHistoryOptions) {
		o.EndTs = &ts
	}
}

// WithPricesHistoryInterval 设置时间间隔（max, all, 1m, 1w, 1d, 6h, 1h）
func WithPricesHistoryInterval(interval string) PricesHistoryOption {
	return func(o *PricesHistoryOptions) {
		o.Interval = interval
	}
}

// WithPricesHistoryFidelity 设置精度（分钟）
func WithPricesHistoryFidelity(minutes int) PricesHistoryOption {
	return func(o *PricesHistoryOptions) {
		o.Fidelity = &minutes
	}
}

// getTickSize 显式查询代币的 tick 大小，供认证和只读客户端共用。
// 本方法不隐藏缓存；是否缓存、何时刷新由业务层决定。
func getTickSize(baseURL string, tokenID string) (types.TickSize, error) {
	return getTickSizeContext(context.Background(), baseURL, tokenID)
}

func getTickSizeContext(ctx context.Context, baseURL string, tokenID string) (types.TickSize, error) {
	return getTickSizeWithFetcher(tokenID, func(tokenID string) (map[string]interface{}, error) {
		params := map[string]string{"token_id": tokenID}
		resp, err := http.GetContext[map[string]interface{}](ctx, baseURL, internal.GetTickSize, params, http.WithService("clob"))
		if err != nil {
			return nil, err
		}
		return *resp, nil
	})
}

// getTickSizeWithFetcher 保持查询与解析逻辑可测试；每次调用都执行 fetch。
func getTickSizeWithFetcher(tokenID string, fetch func(string) (map[string]interface{}, error)) (types.TickSize, error) {
	rawResponse, err := fetch(tokenID)
	if err != nil {
		return "", fmt.Errorf("failed to get tick size: %w", err)
	}

	// API may return minimum_tick_size as number or string, so we need to handle both.
	// Extract minimum_tick_size and convert to string
	var tickSizeStr string
	if val, ok := rawResponse["minimum_tick_size"]; ok {
		switch v := val.(type) {
		case string:
			tickSizeStr = v
		case float64:
			// Convert number to string, preserving precision
			tickSizeStr = strconv.FormatFloat(v, 'f', -1, 64)
		case int:
			tickSizeStr = strconv.Itoa(v)
		case int64:
			tickSizeStr = strconv.FormatInt(v, 10)
		default:
			// Try to convert to string
			tickSizeStr = fmt.Sprintf("%v", v)
		}
	} else {
		return "", fmt.Errorf("minimum_tick_size not found in response")
	}

	return types.TickSize(tickSizeStr), nil
}

// GetTickSize 显式获取代币的 tick 大小。下单路径不会隐式调用本方法。
func (c *marketDataClientImpl) GetTickSize(tokenID string) (types.TickSize, error) {
	return c.GetTickSizeContext(context.Background(), tokenID)
}

func (c *marketDataClientImpl) GetTickSizeContext(ctx context.Context, tokenID string) (types.TickSize, error) {
	return getTickSizeContext(ctx, c.baseClient.baseURL, tokenID)
}

// GetTickSize 显式获取代币的 tick 大小。
func (c *readonlyMarketDataClientImpl) GetTickSize(tokenID string) (types.TickSize, error) {
	return c.GetTickSizeContext(context.Background(), tokenID)
}

func (c *readonlyMarketDataClientImpl) GetTickSizeContext(ctx context.Context, tokenID string) (types.TickSize, error) {
	return getTickSizeContext(ctx, c.readonlyBaseClient.baseURL, tokenID)
}

// GetNegRisk 获取代币的负风险状态。首次查询通过 singleflight 合并同 token
// 的并发请求，后续从进程生命周期缓存读取。
func (c *marketDataClientImpl) GetNegRisk(tokenID string) (bool, error) {
	return c.GetNegRiskContext(context.Background(), tokenID)
}

func (c *marketDataClientImpl) GetNegRiskContext(ctx context.Context, tokenID string) (bool, error) {
	return c.baseClient.negRiskForTokenContext(ctx, tokenID)
}

func (c *readonlyMarketDataClientImpl) GetNegRisk(tokenID string) (bool, error) {
	return c.GetNegRiskContext(context.Background(), tokenID)
}

func (c *readonlyMarketDataClientImpl) GetNegRiskContext(ctx context.Context, tokenID string) (bool, error) {
	canonical, err := canonicalNegRiskTokenID(tokenID)
	if err != nil {
		return false, err
	}
	return getNegRiskCachedContext(ctx, c.readonlyBaseClient.baseURL, c.readonlyBaseClient.negRisk, canonical)
}

func getNegRiskCached(baseURL string, cache *negRiskCache, tokenID string) (bool, error) {
	return getNegRiskCachedContext(context.Background(), baseURL, cache, tokenID)
}

func getNegRiskCachedContext(ctx context.Context, baseURL string, cache *negRiskCache, tokenID string) (bool, error) {
	return cache.getOrFetch(tokenID, func() (bool, error) {
		resp, err := http.GetContext[struct {
			NegRisk bool `json:"neg_risk"`
		}](ctx, baseURL, internal.GetNegRisk, map[string]string{"token_id": tokenID}, http.WithService("clob"))
		if err != nil {
			return false, fmt.Errorf("get neg risk for token %s: %w", tokenID, err)
		}
		return resp.NegRisk, nil
	})
}

// PrimeNegRisk allows a business layer that already loaded market metadata to
// seed the cache before order submission, preserving a zero-network hot path.
func (c *marketDataClientImpl) PrimeNegRisk(tokenID string, value bool) error {
	return primeNegRisk(c.baseClient.negRisk, tokenID, value)
}

func (c *readonlyMarketDataClientImpl) PrimeNegRisk(tokenID string, value bool) error {
	return primeNegRisk(c.readonlyBaseClient.negRisk, tokenID, value)
}

func primeNegRisk(cache *negRiskCache, tokenID string, value bool) error {
	canonical, err := canonicalNegRiskTokenID(tokenID)
	if err != nil {
		return err
	}
	cache.set(canonical, value, negRiskSourceManual)
	return nil
}

// InvalidateNegRisk removes one cached classification. The next GetNegRisk or
// order without an explicit NegRisk value fetches it again.
func (c *marketDataClientImpl) InvalidateNegRisk(tokenID string) error {
	return invalidateNegRisk(c.baseClient.negRisk, tokenID)
}

func (c *readonlyMarketDataClientImpl) InvalidateNegRisk(tokenID string) error {
	return invalidateNegRisk(c.readonlyBaseClient.negRisk, tokenID)
}

func invalidateNegRisk(cache *negRiskCache, tokenID string) error {
	canonical, err := canonicalNegRiskTokenID(tokenID)
	if err != nil {
		return err
	}
	cache.invalidate(canonical)
	return nil
}

// GetOrderBook 获取代币的订单簿
func (c *marketDataClientImpl) GetOrderBook(tokenID string) (*types.OrderBookSummary, error) {
	return c.GetOrderBookContext(context.Background(), tokenID)
}

func (c *marketDataClientImpl) GetOrderBookContext(ctx context.Context, tokenID string) (*types.OrderBookSummary, error) {
	params := map[string]string{"token_id": tokenID}
	return http.GetContext[types.OrderBookSummary](ctx, c.baseClient.baseURL, internal.GetOrderBook, params, http.WithService("clob"))
}

// GetOrderBook 获取代币的订单簿（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetOrderBook(tokenID string) (*types.OrderBookSummary, error) {
	return c.GetOrderBookContext(context.Background(), tokenID)
}

func (c *readonlyMarketDataClientImpl) GetOrderBookContext(ctx context.Context, tokenID string) (*types.OrderBookSummary, error) {
	params := map[string]string{"token_id": tokenID}
	return http.GetContext[types.OrderBookSummary](ctx, c.readonlyBaseClient.baseURL, internal.GetOrderBook, params, http.WithService("clob"))
}

// GetMultipleOrderBooks 批量获取多个订单簿摘要
// 根据文档: https://docs.polymarket.com/api-reference/orderbook/get-multiple-order-books-summaries-by-request
// requests: 请求数组，每个元素包含 token_id（必需）和可选的 side（BUY/SELL）
// 最大数组长度: 500
// 返回: 订单簿摘要数组
func (c *marketDataClientImpl) GetMultipleOrderBooks(requests []types.BookParams) ([]types.OrderBookSummary, error) {
	return c.GetMultipleOrderBooksContext(context.Background(), requests)
}

func (c *marketDataClientImpl) GetMultipleOrderBooksContext(ctx context.Context, requests []types.BookParams) ([]types.OrderBookSummary, error) {
	cleaned := sanitizeBookParams(requests)
	// 与 GetMidpoints/GetSpreads/GetLastTradesPrices 行为对齐：sanitize 后为空
	// 直接返回空切片，不发请求也不报错，让业务层透明处理坏 tokenId。
	if len(cleaned) == 0 {
		return []types.OrderBookSummary{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("请求数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体（只包含必需的字段）
	requestBody := make([]map[string]string, len(cleaned))
	for i, req := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": req.TokenID,
		}
		// 如果提供了 side，添加到请求中
		if req.Side != "" {
			requestBody[i]["side"] = req.Side
		}
	}

	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取订单簿失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.baseClient.baseURL, internal.GetOrderBooks, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取订单簿失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	var result []types.OrderBookSummary
	if err := json.Unmarshal(rawBytes, &result); err != nil {
		return nil, fmt.Errorf("批量获取订单簿失败: failed to decode response: %w", err)
	}
	return result, nil
}

// GetMultipleOrderBooks 批量获取多个订单簿摘要（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetMultipleOrderBooks(requests []types.BookParams) ([]types.OrderBookSummary, error) {
	return c.GetMultipleOrderBooksContext(context.Background(), requests)
}

func (c *readonlyMarketDataClientImpl) GetMultipleOrderBooksContext(ctx context.Context, requests []types.BookParams) ([]types.OrderBookSummary, error) {
	cleaned := sanitizeBookParams(requests)
	if len(cleaned) == 0 {
		return []types.OrderBookSummary{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("请求数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体（只包含必需的字段）
	requestBody := make([]map[string]string, len(cleaned))
	for i, req := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": req.TokenID,
		}
		// 如果提供了 side，添加到请求中
		if req.Side != "" {
			requestBody[i]["side"] = req.Side
		}
	}

	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取订单簿失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.readonlyBaseClient.baseURL, internal.GetOrderBooks, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取订单簿失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	var result []types.OrderBookSummary
	if err := json.Unmarshal(rawBytes, &result); err != nil {
		return nil, fmt.Errorf("批量获取订单簿失败: failed to decode response: %w", err)
	}
	return result, nil
}

// GetMidpoint 获取单个代币的中间价
func (c *marketDataClientImpl) GetMidpoint(tokenID string) (*types.Midpoint, error) {
	return c.GetMidpointContext(context.Background(), tokenID)
}

func (c *marketDataClientImpl) GetMidpointContext(ctx context.Context, tokenID string) (*types.Midpoint, error) {
	params := map[string]string{"token_id": tokenID}
	return http.GetContext[types.Midpoint](ctx, c.baseClient.baseURL, internal.MidPoint, params, http.WithService("clob"))
}

// GetMidpoints 批量获取多个代币的中间价
func (c *marketDataClientImpl) GetMidpoints(tokenIDs []string) ([]types.Midpoint, error) {
	return c.GetMidpointsContext(context.Background(), tokenIDs)
}

func (c *marketDataClientImpl) GetMidpointsContext(ctx context.Context, tokenIDs []string) ([]types.Midpoint, error) {
	cleaned := sanitizeTokenIDs(tokenIDs)
	if len(cleaned) == 0 {
		return []types.Midpoint{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("tokenIDs数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体
	requestBody := make([]map[string]string, len(cleaned))
	for i, tokenID := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": tokenID,
		}
	}

	// API返回的是对象 map[token_id]price_string，而不是数组
	// 需要先获取原始响应，然后转换为数组
	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取中间价失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.baseClient.baseURL, internal.MidPoints, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取中间价失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	// 解析为map[string]string (token_id -> price_string)
	var responseMap map[string]string
	if err := json.Unmarshal(rawBytes, &responseMap); err != nil {
		return nil, fmt.Errorf("批量获取中间价失败: failed to decode response: %w", err)
	}

	// 转换为数组格式
	result := make([]types.Midpoint, 0, len(cleaned))
	for _, tokenID := range cleaned {
		if priceStr, ok := responseMap[tokenID]; ok {
			price, err := strconv.ParseFloat(priceStr, 64)
			if err != nil {
				return nil, fmt.Errorf("批量获取中间价失败: failed to parse price for token %s: %w", tokenID, err)
			}
			result = append(result, types.Midpoint{
				TokenID: tokenID,
				Value:   price,
			})
		}
	}

	return result, nil
}

// GetPrice 获取指定方向的价格
func (c *marketDataClientImpl) GetPrice(tokenID string, side types.OrderSide) (*types.Price, error) {
	return c.GetPriceContext(context.Background(), tokenID, side)
}

func (c *marketDataClientImpl) GetPriceContext(ctx context.Context, tokenID string, side types.OrderSide) (*types.Price, error) {
	params := map[string]string{
		"token_id": tokenID,
		"side":     string(side),
	}
	return http.GetContext[types.Price](ctx, c.baseClient.baseURL, internal.Price, params, http.WithService("clob"))
}

// GetPrices 批量获取多个代币的价格
func (c *marketDataClientImpl) GetPrices(requests []types.BookParams) ([]types.Price, error) {
	return c.GetPricesContext(context.Background(), requests)
}

func (c *marketDataClientImpl) GetPricesContext(ctx context.Context, requests []types.BookParams) ([]types.Price, error) {
	cleaned := sanitizeBookParams(requests)
	if len(cleaned) == 0 {
		return []types.Price{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("请求数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体
	requestBody := make([]map[string]string, len(cleaned))
	for i, req := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": req.TokenID,
		}
		if req.Side != "" {
			requestBody[i]["side"] = req.Side
		}
	}

	// API返回的是嵌套对象 map[token_id]map[side]price_string，例如: {"token_id": {"BUY": "0.52"}}
	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取价格失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.baseClient.baseURL, internal.GetPrices, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取价格失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	// 先尝试解析为数组（向后兼容）
	var priceArray []types.Price
	if err := json.Unmarshal(rawBytes, &priceArray); err == nil {
		return priceArray, nil
	}

	// 如果解析为数组失败，尝试解析为嵌套对象 map[token_id]map[side]price_string
	var responseMap map[string]map[string]string
	if err := json.Unmarshal(rawBytes, &responseMap); err != nil {
		return nil, fmt.Errorf("批量获取价格失败: failed to decode response: %w", err)
	}

	// 转换为数组格式
	result := make([]types.Price, 0, len(cleaned))
	for _, req := range cleaned {
		if tokenMap, ok := responseMap[req.TokenID]; ok {
			// 如果指定了side，使用指定的side；否则尝试BUY或SELL
			var priceStr string
			var found bool
			if req.Side != "" {
				if p, ok := tokenMap[req.Side]; ok {
					priceStr = p
					found = true
				}
			} else {
				// 没有指定side，尝试BUY或SELL
				if p, ok := tokenMap["BUY"]; ok {
					priceStr = p
					found = true
					req.Side = "BUY"
				} else if p, ok := tokenMap["SELL"]; ok {
					priceStr = p
					found = true
					req.Side = "SELL"
				}
			}

			if found {
				price, err := strconv.ParseFloat(priceStr, 64)
				if err != nil {
					return nil, fmt.Errorf("批量获取价格失败: failed to parse price for token %s: %w", req.TokenID, err)
				}
				result = append(result, types.Price{
					BookParams: req,
					Price:      price,
				})
			}
		}
	}

	return result, nil
}

// GetSpread 获取单个代币的价差
func (c *marketDataClientImpl) GetSpread(tokenID string) (*types.Spread, error) {
	return c.GetSpreadContext(context.Background(), tokenID)
}

func (c *marketDataClientImpl) GetSpreadContext(ctx context.Context, tokenID string) (*types.Spread, error) {
	params := map[string]string{"token_id": tokenID}
	return http.GetContext[types.Spread](ctx, c.baseClient.baseURL, internal.GetSpread, params, http.WithService("clob"))
}

// GetSpreads 批量获取多个代币的价差
func (c *marketDataClientImpl) GetSpreads(tokenIDs []string) ([]types.Spread, error) {
	return c.GetSpreadsContext(context.Background(), tokenIDs)
}

func (c *marketDataClientImpl) GetSpreadsContext(ctx context.Context, tokenIDs []string) ([]types.Spread, error) {
	cleaned := sanitizeTokenIDs(tokenIDs)
	if len(cleaned) == 0 {
		return []types.Spread{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("tokenIDs数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体
	requestBody := make([]map[string]string, len(cleaned))
	for i, tokenID := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": tokenID,
		}
	}

	// API返回的是对象 map[token_id]spread_string，而不是数组
	// 需要先获取原始响应，然后转换为数组
	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取价差失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.baseClient.baseURL, internal.GetSpreads, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取价差失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	// 解析为map[string]string (token_id -> spread_string)
	var responseMap map[string]string
	if err := json.Unmarshal(rawBytes, &responseMap); err != nil {
		return nil, fmt.Errorf("批量获取价差失败: failed to decode response: %w", err)
	}

	// 转换为数组格式
	result := make([]types.Spread, 0, len(cleaned))
	for _, tokenID := range cleaned {
		if spreadStr, ok := responseMap[tokenID]; ok {
			spread, err := strconv.ParseFloat(spreadStr, 64)
			if err != nil {
				return nil, fmt.Errorf("批量获取价差失败: failed to parse spread for token %s: %w", tokenID, err)
			}
			result = append(result, types.Spread{
				TokenID: tokenID,
				Value:   spread,
			})
		}
	}

	return result, nil
}

// GetLastTradePrice 获取单个代币的最后成交价。官方对从未成交的 token 返回
// {"price":"0.5","side":""}；SDK 将该占位值和兼容性的 null 统一为 nil。
func (c *marketDataClientImpl) GetLastTradePrice(tokenID string) (*types.LastTradePrice, error) {
	return c.GetLastTradePriceContext(context.Background(), tokenID)
}

func (c *marketDataClientImpl) GetLastTradePriceContext(ctx context.Context, tokenID string) (*types.LastTradePrice, error) {
	return getLastTradePriceContext(ctx, c.baseClient.baseURL, tokenID)
}

// GetLastTradesPrices 批量获取最后成交价。未成交 token 不出现在返回 map 中。
func (c *marketDataClientImpl) GetLastTradesPrices(tokenIDs []string) (map[types.TokenID]types.LastTradePrice, error) {
	return c.GetLastTradesPricesContext(context.Background(), tokenIDs)
}

func (c *marketDataClientImpl) GetLastTradesPricesContext(ctx context.Context, tokenIDs []string) (map[types.TokenID]types.LastTradePrice, error) {
	return getLastTradesPricesContext(ctx, c.baseClient.baseURL, tokenIDs)
}

func getLastTradePrice(baseURL, tokenID string) (*types.LastTradePrice, error) {
	return getLastTradePriceContext(context.Background(), baseURL, tokenID)
}

func getLastTradePriceContext(ctx context.Context, baseURL, tokenID string) (*types.LastTradePrice, error) {
	parsedTokenID, err := types.ParseTokenID(strings.TrimSpace(tokenID))
	if err != nil || parsedTokenID == (types.TokenID{}) {
		if err == nil {
			err = types.ErrInvalidTokenID
		}
		return nil, fmt.Errorf("get last trade price: %w", err)
	}

	rawBytes, err := http.GetRawContext(ctx, baseURL, "GET", internal.GetLastTradePrice, map[string]string{"token_id": parsedTokenID.String()}, http.WithService("clob"))
	if err != nil {
		return nil, fmt.Errorf("get last trade price: %w", err)
	}
	if len(bytes.TrimSpace(rawBytes)) == 0 || bytes.Equal(bytes.TrimSpace(rawBytes), []byte("null")) {
		return nil, nil
	}

	var result types.LastTradePrice
	if err := json.Unmarshal(rawBytes, &result); err != nil {
		return nil, fmt.Errorf("get last trade price: failed to decode response: %w", err)
	}
	if result.Side == "" {
		return nil, nil
	}
	if result.Side != types.OrderSideBUY && result.Side != types.OrderSideSELL {
		return nil, fmt.Errorf("get last trade price: unexpected side %q", result.Side)
	}
	result.TokenID = parsedTokenID
	return &result, nil
}

func getLastTradesPrices(baseURL string, tokenIDs []string) (map[types.TokenID]types.LastTradePrice, error) {
	return getLastTradesPricesContext(context.Background(), baseURL, tokenIDs)
}

func getLastTradesPricesContext(ctx context.Context, baseURL string, tokenIDs []string) (map[types.TokenID]types.LastTradePrice, error) {
	cleaned := sanitizeTokenIDs(tokenIDs)
	if len(cleaned) == 0 {
		return map[types.TokenID]types.LastTradePrice{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("tokenIDs数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体
	requestBody := make([]map[string]string, len(cleaned))
	for i, tokenID := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": tokenID,
		}
	}

	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取最后成交价失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, baseURL, internal.GetLastTradesPrices, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取最后成交价失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	var response []types.LastTradePrice
	if err := json.Unmarshal(rawBytes, &response); err != nil {
		return nil, fmt.Errorf("批量获取最后成交价失败: failed to decode response: %w", err)
	}
	result := make(map[types.TokenID]types.LastTradePrice, len(response))
	for _, trade := range response {
		if trade.TokenID == (types.TokenID{}) {
			return nil, fmt.Errorf("批量获取最后成交价失败: response missing token_id")
		}
		if trade.Side == "" {
			continue
		}
		if trade.Side != types.OrderSideBUY && trade.Side != types.OrderSideSELL {
			return nil, fmt.Errorf("批量获取最后成交价失败: token %s has unexpected side %q", trade.TokenID, trade.Side)
		}
		result[trade.TokenID] = trade
	}
	return result, nil
}

// pricesHistoryBaseURL 是价格历史接口所在的服务（var 便于测试替换）。
var pricesHistoryBaseURL = internal.DataAPIDomain

// GetPricesHistory 获取 token 的历史价格时序。market 是 token id。
//
// CLOB 的 GET /prices-history 在 2026-12-11 下线（返回 410）。这个方法现在
// 调用 Data API 的 GET /v2/prices-history，并把结果转换成原来的格式，所以
// 调用方不用改代码。行为差异：
//   - Fidelity（分钟）换算成 bucket_seconds。服务端对每个时间窗口有最小粒度
//     限制（例如 1w 至少 300 秒），低于限制会返回 400。
//   - 最后一个点是当前价格，不对齐粒度。
//
// 新代码请直接用 data.Client.GetPricesHistory，它还支持 as_of 窗口。
func (c *marketDataClientImpl) GetPricesHistory(market string, opts ...PricesHistoryOption) (*types.PricesHistoryResponse, error) {
	return c.GetPricesHistoryContext(context.Background(), market, opts...)
}

func (c *marketDataClientImpl) GetPricesHistoryContext(ctx context.Context, market string, opts ...PricesHistoryOption) (*types.PricesHistoryResponse, error) {
	return getPricesHistoryV2(ctx, market, opts)
}

func getPricesHistoryV2(ctx context.Context, market string, opts []PricesHistoryOption) (*types.PricesHistoryResponse, error) {
	if market == "" {
		return nil, fmt.Errorf("market is required")
	}
	options := &PricesHistoryOptions{}
	for _, f := range opts {
		f(options)
	}
	query := pricehistory.Query{TokenID: market, Interval: options.Interval}
	if options.StartTs != nil {
		query.Start = *options.StartTs
	}
	if options.EndTs != nil {
		query.End = *options.EndTs
	}
	if options.Fidelity != nil {
		query.BucketSeconds = *options.Fidelity * 60
	}
	points, err := pricehistory.Fetch(ctx, pricesHistoryBaseURL, query)
	if err != nil {
		return nil, err
	}
	history := make([]types.MarketPricePoint, len(points))
	for i, point := range points {
		history[i] = types.MarketPricePoint{T: point.Timestamp, P: point.Price}
	}
	return &types.PricesHistoryResponse{History: history}, nil
}

// GetTime 获取服务器时间
func (c *marketDataClientImpl) GetTime() (time.Time, error) {
	return c.GetTimeContext(context.Background())
}

func (c *marketDataClientImpl) GetTimeContext(ctx context.Context) (time.Time, error) {
	// API返回的是纯数字（Unix时间戳），不是JSON对象
	rawBytes, err := http.GetRawContext(ctx, c.baseClient.baseURL, "GET", internal.Time, nil, http.WithService("clob"))
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to get server time: %w", err)
	}

	// 尝试解析为数字（Unix时间戳）
	var timestamp int64
	if err := json.Unmarshal(rawBytes, &timestamp); err == nil {
		return time.Unix(timestamp, 0), nil
	}

	// 如果解析为数字失败，尝试解析为JSON对象
	var timeResponse struct {
		Time interface{} `json:"time"`
	}
	if err := json.Unmarshal(rawBytes, &timeResponse); err == nil {
		if timeResponse.Time != nil {
			switch v := timeResponse.Time.(type) {
			case string:
				// 解析时间字符串（通常是 RFC3339 格式）
				serverTime, err := time.Parse(time.RFC3339, v)
				if err != nil {
					// 尝试其他常见格式
					if serverTime, err = time.Parse("2006-01-02T15:04:05Z07:00", v); err != nil {
						return time.Time{}, fmt.Errorf("failed to parse server time: %w", err)
					}
				}
				return serverTime, nil
			case float64:
				return time.Unix(int64(v), 0), nil
			case int64:
				return time.Unix(v, 0), nil
			case int:
				return time.Unix(int64(v), 0), nil
			}
		}
	}

	return time.Time{}, fmt.Errorf("failed to parse server time response")
}

// ========== 只读客户端实现 ==========

// GetMidpoint 获取单个代币的中间价（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetMidpoint(tokenID string) (*types.Midpoint, error) {
	return c.GetMidpointContext(context.Background(), tokenID)
}

func (c *readonlyMarketDataClientImpl) GetMidpointContext(ctx context.Context, tokenID string) (*types.Midpoint, error) {
	params := map[string]string{"token_id": tokenID}
	return http.GetContext[types.Midpoint](ctx, c.readonlyBaseClient.baseURL, internal.MidPoint, params, http.WithService("clob"))
}

// GetMidpoints 批量获取多个代币的中间价（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetMidpoints(tokenIDs []string) ([]types.Midpoint, error) {
	return c.GetMidpointsContext(context.Background(), tokenIDs)
}

func (c *readonlyMarketDataClientImpl) GetMidpointsContext(ctx context.Context, tokenIDs []string) ([]types.Midpoint, error) {
	cleaned := sanitizeTokenIDs(tokenIDs)
	if len(cleaned) == 0 {
		return []types.Midpoint{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("tokenIDs数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体
	requestBody := make([]map[string]string, len(cleaned))
	for i, tokenID := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": tokenID,
		}
	}

	// API返回的是对象 map[token_id]price_string，而不是数组
	// 需要先获取原始响应，然后转换为数组
	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取中间价失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.readonlyBaseClient.baseURL, internal.MidPoints, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取中间价失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	// 解析为map[string]string (token_id -> price_string)
	var responseMap map[string]string
	if err := json.Unmarshal(rawBytes, &responseMap); err != nil {
		return nil, fmt.Errorf("批量获取中间价失败: failed to decode response: %w", err)
	}

	// 转换为数组格式
	result := make([]types.Midpoint, 0, len(cleaned))
	for _, tokenID := range cleaned {
		if priceStr, ok := responseMap[tokenID]; ok {
			price, err := strconv.ParseFloat(priceStr, 64)
			if err != nil {
				return nil, fmt.Errorf("批量获取中间价失败: failed to parse price for token %s: %w", tokenID, err)
			}
			result = append(result, types.Midpoint{
				TokenID: tokenID,
				Value:   price,
			})
		}
	}

	return result, nil
}

// GetPrice 获取指定方向的价格（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetPrice(tokenID string, side types.OrderSide) (*types.Price, error) {
	return c.GetPriceContext(context.Background(), tokenID, side)
}

func (c *readonlyMarketDataClientImpl) GetPriceContext(ctx context.Context, tokenID string, side types.OrderSide) (*types.Price, error) {
	params := map[string]string{
		"token_id": tokenID,
		"side":     string(side),
	}
	return http.GetContext[types.Price](ctx, c.readonlyBaseClient.baseURL, internal.Price, params, http.WithService("clob"))
}

// GetPrices 批量获取多个代币的价格（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetPrices(requests []types.BookParams) ([]types.Price, error) {
	return c.GetPricesContext(context.Background(), requests)
}

func (c *readonlyMarketDataClientImpl) GetPricesContext(ctx context.Context, requests []types.BookParams) ([]types.Price, error) {
	if len(requests) == 0 {
		return []types.Price{}, nil
	}
	if len(requests) > 500 {
		return nil, fmt.Errorf("请求数组长度不能超过500，当前: %d", len(requests))
	}

	// 构建请求体
	requestBody := make([]map[string]string, len(requests))
	for i, req := range requests {
		requestBody[i] = map[string]string{
			"token_id": req.TokenID,
		}
		if req.Side != "" {
			requestBody[i]["side"] = req.Side
		}
	}

	// API返回的是嵌套对象 map[token_id]map[side]price_string，例如: {"token_id": {"BUY": "0.52"}}
	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取价格失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.readonlyBaseClient.baseURL, internal.GetPrices, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取价格失败: %w", err)
	}

	// 先尝试解析为数组（向后兼容）
	var priceArray []types.Price
	if err := json.Unmarshal(rawBytes, &priceArray); err == nil {
		return priceArray, nil
	}

	// 如果解析为数组失败，尝试解析为嵌套对象 map[token_id]map[side]price_string
	var responseMap map[string]map[string]string
	if err := json.Unmarshal(rawBytes, &responseMap); err != nil {
		return nil, fmt.Errorf("批量获取价格失败: failed to decode response: %w", err)
	}

	// 转换为数组格式
	result := make([]types.Price, 0, len(requests))
	for _, req := range requests {
		if tokenMap, ok := responseMap[req.TokenID]; ok {
			// 如果指定了side，使用指定的side；否则尝试BUY或SELL
			var priceStr string
			var found bool
			if req.Side != "" {
				if p, ok := tokenMap[req.Side]; ok {
					priceStr = p
					found = true
				}
			} else {
				// 没有指定side，尝试BUY或SELL
				if p, ok := tokenMap["BUY"]; ok {
					priceStr = p
					found = true
					req.Side = "BUY"
				} else if p, ok := tokenMap["SELL"]; ok {
					priceStr = p
					found = true
					req.Side = "SELL"
				}
			}

			if found {
				price, err := strconv.ParseFloat(priceStr, 64)
				if err != nil {
					return nil, fmt.Errorf("批量获取价格失败: failed to parse price for token %s: %w", req.TokenID, err)
				}
				result = append(result, types.Price{
					BookParams: req,
					Price:      price,
				})
			}
		}
	}

	return result, nil
}

// GetSpread 获取单个代币的价差（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetSpread(tokenID string) (*types.Spread, error) {
	return c.GetSpreadContext(context.Background(), tokenID)
}

func (c *readonlyMarketDataClientImpl) GetSpreadContext(ctx context.Context, tokenID string) (*types.Spread, error) {
	params := map[string]string{"token_id": tokenID}
	return http.GetContext[types.Spread](ctx, c.readonlyBaseClient.baseURL, internal.GetSpread, params, http.WithService("clob"))
}

// GetSpreads 批量获取多个代币的价差（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetSpreads(tokenIDs []string) ([]types.Spread, error) {
	return c.GetSpreadsContext(context.Background(), tokenIDs)
}

func (c *readonlyMarketDataClientImpl) GetSpreadsContext(ctx context.Context, tokenIDs []string) ([]types.Spread, error) {
	cleaned := sanitizeTokenIDs(tokenIDs)
	if len(cleaned) == 0 {
		return []types.Spread{}, nil
	}
	if len(cleaned) > 500 {
		return nil, fmt.Errorf("tokenIDs数组长度不能超过500，当前: %d", len(cleaned))
	}

	// 构建请求体
	requestBody := make([]map[string]string, len(cleaned))
	for i, tokenID := range cleaned {
		requestBody[i] = map[string]string{
			"token_id": tokenID,
		}
	}

	// API返回的是对象 map[token_id]spread_string，而不是数组
	// 需要先获取原始响应，然后转换为数组
	bodyBytes, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("批量获取价差失败: failed to marshal request body: %w", err)
	}

	rawBytes, err := http.PostRawContext(ctx, c.readonlyBaseClient.baseURL, internal.GetSpreads, bodyBytes, http.WithService("clob"), http.WithIdempotent())
	if err != nil {
		return nil, fmt.Errorf("批量获取价差失败 (n=%d, payload=%s): %w", len(cleaned), payloadSnippet(bodyBytes), err)
	}

	// 解析为map[string]string (token_id -> spread_string)
	var responseMap map[string]string
	if err := json.Unmarshal(rawBytes, &responseMap); err != nil {
		return nil, fmt.Errorf("批量获取价差失败: failed to decode response: %w", err)
	}

	// 转换为数组格式
	result := make([]types.Spread, 0, len(cleaned))
	for _, tokenID := range cleaned {
		if spreadStr, ok := responseMap[tokenID]; ok {
			spread, err := strconv.ParseFloat(spreadStr, 64)
			if err != nil {
				return nil, fmt.Errorf("批量获取价差失败: failed to parse spread for token %s: %w", tokenID, err)
			}
			result = append(result, types.Spread{
				TokenID: tokenID,
				Value:   spread,
			})
		}
	}

	return result, nil
}

// GetLastTradePrice 获取单个代币的最后成交价（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetLastTradePrice(tokenID string) (*types.LastTradePrice, error) {
	return c.GetLastTradePriceContext(context.Background(), tokenID)
}

func (c *readonlyMarketDataClientImpl) GetLastTradePriceContext(ctx context.Context, tokenID string) (*types.LastTradePrice, error) {
	return getLastTradePriceContext(ctx, c.readonlyBaseClient.baseURL, tokenID)
}

// GetLastTradesPrices 批量获取多个代币的最后成交价（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetLastTradesPrices(tokenIDs []string) (map[types.TokenID]types.LastTradePrice, error) {
	return c.GetLastTradesPricesContext(context.Background(), tokenIDs)
}

func (c *readonlyMarketDataClientImpl) GetLastTradesPricesContext(ctx context.Context, tokenIDs []string) (map[types.TokenID]types.LastTradePrice, error) {
	return getLastTradesPricesContext(ctx, c.readonlyBaseClient.baseURL, tokenIDs)
}

// GetPricesHistory 获取市场的历史价格时序（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetPricesHistory(market string, opts ...PricesHistoryOption) (*types.PricesHistoryResponse, error) {
	return c.GetPricesHistoryContext(context.Background(), market, opts...)
}

func (c *readonlyMarketDataClientImpl) GetPricesHistoryContext(ctx context.Context, market string, opts ...PricesHistoryOption) (*types.PricesHistoryResponse, error) {
	return getPricesHistoryV2(ctx, market, opts)
}

// GetTime 获取服务器时间（只读客户端实现）
func (c *readonlyMarketDataClientImpl) GetTime() (time.Time, error) {
	return c.GetTimeContext(context.Background())
}

func (c *readonlyMarketDataClientImpl) GetTimeContext(ctx context.Context) (time.Time, error) {
	// API返回的是纯数字（Unix时间戳），不是JSON对象
	rawBytes, err := http.GetRawContext(ctx, c.readonlyBaseClient.baseURL, "GET", internal.Time, nil, http.WithService("clob"))
	if err != nil {
		return time.Time{}, fmt.Errorf("failed to get server time: %w", err)
	}

	// 尝试解析为数字（Unix时间戳）
	var timestamp int64
	if err := json.Unmarshal(rawBytes, &timestamp); err == nil {
		return time.Unix(timestamp, 0), nil
	}

	// 如果解析为数字失败，尝试解析为JSON对象
	var timeResponse struct {
		Time interface{} `json:"time"`
	}
	if err := json.Unmarshal(rawBytes, &timeResponse); err == nil {
		if timeResponse.Time != nil {
			switch v := timeResponse.Time.(type) {
			case string:
				// 解析时间字符串（通常是 RFC3339 格式）
				serverTime, err := time.Parse(time.RFC3339, v)
				if err != nil {
					// 尝试其他常见格式
					if serverTime, err = time.Parse("2006-01-02T15:04:05Z07:00", v); err != nil {
						return time.Time{}, fmt.Errorf("failed to parse server time: %w", err)
					}
				}
				return serverTime, nil
			case float64:
				return time.Unix(int64(v), 0), nil
			case int64:
				return time.Unix(v, 0), nil
			case int:
				return time.Unix(int64(v), 0), nil
			}
		}
	}

	return time.Time{}, fmt.Errorf("failed to parse server time response")
}
