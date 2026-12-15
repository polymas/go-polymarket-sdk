package clob

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/polymas/go-polymarket-sdk/internal"
	polhttp "github.com/polymas/go-polymarket-sdk/internal/transport"
	"github.com/polymas/go-polymarket-sdk/types"
)

const (
	orderSettlementTimeout      = 30 * time.Second
	orderSettlementPollInterval = 250 * time.Millisecond
	tradeQueryConcurrency       = 4
)

// orderFailedGrace 是成交进入 FAILED 之后，SDK 继续等待 CONFIRMED 的时间。
// NEX 引擎下 FAILED 不是最终状态，结算重试成功后会再出现 CONFIRMED。官方没有
// 公布重试要多久，10 秒是保守的估计值（var 便于测试和调用方调整）。
var orderFailedGrace = 10 * time.Second

// GetOrder 按官方订单哈希查询单个订单。该端点与只返回活跃订单列表的
// GET /data/orders 语义不同，可用于下单结果不明确时对账。
func (c *orderClientImpl) GetOrder(orderID types.Keccak256) (*types.OpenOrder, error) {
	return c.GetOrderContext(context.Background(), orderID)
}

func (c *orderClientImpl) GetOrderContext(ctx context.Context, orderID types.Keccak256) (*types.OpenOrder, error) {
	if err := orderID.Validate(); err != nil {
		return nil, fmt.Errorf("invalid order ID: %w", err)
	}

	path := internal.GetOrder + orderID.String()
	headers, err := c.level2GETHeaders(path)
	if err != nil {
		return nil, err
	}
	order, err := polhttp.GetContext[types.OpenOrder](ctx, c.baseClient.baseURL, path, nil, polhttp.WithHeaders(headers), polhttp.WithService("clob"))
	if err != nil {
		return nil, fmt.Errorf("failed to get order %s: %w", orderID, err)
	}
	if order == nil || order.OrderID == "" {
		return nil, fmt.Errorf("order %s was not present in the CLOB response", orderID)
	}
	if order.OrderID != orderID {
		return nil, fmt.Errorf("CLOB returned order %s while querying %s", order.OrderID, orderID)
	}
	return order, nil
}

// GetTrades 获取当前认证用户的成交记录，并按照官方 next_cursor 自动分页。
func (c *orderClientImpl) GetTrades(params *types.ClobTradeParams) ([]types.ClobTrade, error) {
	return c.GetTradesContext(context.Background(), params)
}

func (c *orderClientImpl) GetTradesContext(ctx context.Context, params *types.ClobTradeParams) ([]types.ClobTrade, error) {
	query := tradeQueryParams(params)
	allTrades := make([]types.ClobTrade, 0)
	nextCursor := "MA=="

	for nextCursor != internal.EndCursor {
		query["next_cursor"] = nextCursor
		page, err := c.getTradesPageContext(ctx, query)
		if err != nil {
			return nil, err
		}
		allTrades = append(allTrades, page.Data...)
		if page.NextCursor == "" || page.NextCursor == nextCursor {
			break
		}
		nextCursor = page.NextCursor
	}
	return allTrades, nil
}

func tradeQueryParams(params *types.ClobTradeParams) map[string]string {
	query := make(map[string]string)
	if params == nil {
		return query
	}
	if params.ID != "" {
		query["id"] = params.ID
	}
	if params.MakerAddress != "" {
		query["maker_address"] = params.MakerAddress.String()
	}
	if params.Market != (types.ConditionID{}) {
		query["market"] = params.Market.String()
	}
	if params.TokenID != (types.TokenID{}) {
		query["asset_id"] = params.TokenID.String()
	}
	if params.Before > 0 {
		query["before"] = strconv.FormatInt(params.Before, 10)
	}
	if params.After > 0 {
		query["after"] = strconv.FormatInt(params.After, 10)
	}
	return query
}

func (c *orderClientImpl) getTradesPage(query map[string]string) (*types.PaginatedResponse[types.ClobTrade], error) {
	return c.getTradesPageContext(context.Background(), query)
}

func (c *orderClientImpl) getTradesPageContext(ctx context.Context, query map[string]string) (*types.PaginatedResponse[types.ClobTrade], error) {
	headers, err := c.level2GETHeaders(internal.Trades)
	if err != nil {
		return nil, err
	}
	page, err := polhttp.GetContext[types.PaginatedResponse[types.ClobTrade]](
		ctx,
		c.baseClient.baseURL,
		internal.Trades,
		query,
		polhttp.WithHeaders(headers), polhttp.WithService("clob"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get trades: %w", err)
	}
	return page, nil
}

func (c *orderClientImpl) level2GETHeaders(path string) (map[string]string, error) {
	if c.deriveCreds == nil || c.deriveCreds.Key == "" || c.deriveCreds.Secret == "" || c.deriveCreds.Passphrase == "" {
		return nil, fmt.Errorf("complete API credentials are required")
	}
	headers, err := internal.CreateLevel2Headers(c.web3Client.GetSigner(), c.deriveCreds, &types.RequestArgs{
		Method:      "GET",
		RequestPath: path,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create authentication headers: %w", err)
	}
	return headers, nil
}

// WaitForOrderFillSettlement 查询响应中的 tradeIDs，直到每笔成交都取得交易哈希
// 或明确失败。ctx 决定调用方允许等待的最长时间。
func (c *orderClientImpl) WaitForOrderFillSettlement(
	ctx context.Context,
	response types.OrderPostResponse,
) (*types.OrderFillSettlement, error) {
	start := time.Now()
	if len(response.TransactionsHashes) > 0 {
		state := response.SettlementState
		if state == "" {
			state = types.OrderSettlementMatched
		}
		return &types.OrderFillSettlement{
			State:              state,
			Trades:             append([]types.ClobTrade(nil), response.ResolvedTrades...),
			TransactionsHashes: append([]types.Keccak256(nil), response.TransactionsHashes...),
			Timing:             response.Timing,
		}, nil
	}
	if len(response.TradeIDs) == 0 {
		return &types.OrderFillSettlement{
			State:              response.SettlementState,
			Trades:             append([]types.ClobTrade(nil), response.ResolvedTrades...),
			TransactionsHashes: append([]types.Keccak256(nil), response.TransactionsHashes...),
		}, nil
	}

	trades, timing, err := c.waitForTradeIDs(ctx, response.TradeIDs, orderSettlementPollInterval)
	report := settlementForTradeIDs(response.TradeIDs, trades, timing)
	report.Timing.SettlementWaitDuration = time.Since(start)
	if errors.Is(err, context.DeadlineExceeded) {
		if report.State != types.OrderSettlementFailed {
			report.State = types.OrderSettlementTimeout
		}
		report.Timing.SettlementTimedOut = true
	}
	return report, err
}

// AwaitOrderResult 补全一笔 Instant 下单结果。ctx 控制业务允许等待的时间；
// 未设置 deadline 时，SDK 使用 30 秒上限。
func (c *orderClientImpl) AwaitOrderResult(
	ctx context.Context,
	response types.OrderPostResponse,
) (*types.OrderPostResponse, error) {
	responses, err := c.AwaitOrderResults(ctx, []types.OrderPostResponse{response})
	if len(responses) == 0 {
		return nil, err
	}
	return &responses[0], err
}

// AwaitOrderResults 补全 Instant 批量结果：unknown 按本地确定性 order hash
// 对账。接单结果明确后是否继续等链上结果，由 WithSettlementWait 决定；默认
// 不等（NEX 引擎下撮合不等待上链，交易哈希到 CONFIRMED 才有）。整个批次共享
// 同一个 ctx 和最长 30 秒的 SDK 上限，不会按订单串行累计超时。
func (c *orderClientImpl) AwaitOrderResults(
	ctx context.Context,
	responses []types.OrderPostResponse,
) ([]types.OrderPostResponse, error) {
	return c.awaitOrderResults(ctx, responses, c.baseClient.settlementWait)
}

// AwaitOrderSettlements 先做 AwaitOrderResults 的对账，再等到每笔成交有链上
// 结果：CONFIRMED、有交易哈希，或者 FAILED 持续超过 orderFailedGrace。
// 响应里没有 tradeIDs 的已撮合订单，SDK 会按订单查询成交来补全。
func (c *orderClientImpl) AwaitOrderSettlements(
	ctx context.Context,
	responses []types.OrderPostResponse,
) ([]types.OrderPostResponse, error) {
	return c.awaitOrderResults(ctx, responses, types.SettlementWaitConfirmed)
}

func (c *orderClientImpl) awaitOrderResults(
	ctx context.Context,
	responses []types.OrderPostResponse,
	level types.SettlementWait,
) ([]types.OrderPostResponse, error) {
	result := append([]types.OrderPostResponse(nil), responses...)
	if len(result) == 0 {
		return result, nil
	}

	waitCtx, cancel := boundedOrderWaitContext(ctx)
	defer cancel()
	waitStart := time.Now()
	originalTotals := make([]time.Duration, len(result))
	for i := range result {
		originalTotals[i] = result[i].Timing.TotalDuration
	}
	defer func() {
		waitDuration := time.Since(waitStart)
		for i := range result {
			result[i].Timing.TotalDuration = originalTotals[i] + waitDuration
		}
	}()

	expectedOrderIDs := make([]types.Keccak256, 0, len(result))
	for i := range result {
		if result[i].IsUnknown() && result[i].ExpectedOrderID != "" {
			expectedOrderIDs = append(expectedOrderIDs, result[i].ExpectedOrderID)
		}
	}

	var awaitErr error
	if len(expectedOrderIDs) > 0 {
		orders, timing, err := c.reconcileExpectedOrders(waitCtx, expectedOrderIDs, orderSettlementPollInterval)
		awaitErr = errors.Join(awaitErr, err)
		for i := range result {
			if !result[i].IsUnknown() || result[i].ExpectedOrderID == "" {
				continue
			}
			result[i].Timing.ReconciliationWaitDuration = timing.ReconciliationWaitDuration
			result[i].Timing.ReconciliationPollCount = timing.ReconciliationPollCount
			result[i].Timing.ReconciliationQueryErrors = timing.ReconciliationQueryErrors
			result[i].Timing.ReconciliationTimedOut = timing.ReconciliationTimedOut
			order, found := orders[result[i].ExpectedOrderID]
			if !found {
				continue
			}
			result[i].Success = true
			result[i].OrderID = order.OrderID
			result[i].RawStatus = order.RawStatus
			if result[i].RawStatus == "" {
				result[i].RawStatus = order.Status
			}
			result[i].Status = normalizeOrderStatus(order.Status)
			result[i].ErrorMsg = ""
			result[i].TradeIDs = append([]string(nil), order.AssociateTrades...)
			result[i].Timing.Reconciled = true
			result[i].Timing.ReconciliationTimedOut = false
		}
	}

	if level != types.SettlementWaitConfirmed {
		markMatchedSettlement(result)
		return result, awaitErr
	}
	if waitCtx.Err() == nil {
		c.fillMissingTradeIDs(waitCtx, result)
		awaitErr = errors.Join(awaitErr, c.resolveOrderTransactionsContext(waitCtx, result))
	}
	return result, awaitErr
}

// settleResponses 是下单路径内部使用的结算步骤，按客户端的默认级别执行。
func (c *orderClientImpl) settleResponses(ctx context.Context, responses []types.OrderPostResponse) error {
	if c.baseClient.settlementWait != types.SettlementWaitConfirmed {
		markMatchedSettlement(responses)
		return nil
	}
	return c.resolveOrderTransactionsContext(ctx, responses)
}

// markMatchedSettlement 给已撮合并且有成交的响应标上 matched 阶段，表示 SDK
// 没有等待链上结果。已经有阶段的响应不改。
func markMatchedSettlement(responses []types.OrderPostResponse) {
	for i := range responses {
		if responses[i].SettlementState != "" {
			continue
		}
		if responses[i].NormalizedStatus() != types.OrderStatusMatched {
			continue
		}
		if len(responses[i].TradeIDs) > 0 || len(responses[i].TransactionsHashes) > 0 {
			responses[i].SettlementState = types.OrderSettlementMatched
		}
	}
}

// fillMissingTradeIDs 给"已撮合但没有 tradeIDs"的响应补上成交 ID。这种响应
// 来自 order hash 对账：订单查询接口的 associate_trades 已被官方弃用，可能
// 为空。补全失败不报错，响应保持原样。
func (c *orderClientImpl) fillMissingTradeIDs(ctx context.Context, responses []types.OrderPostResponse) {
	for i := range responses {
		response := &responses[i]
		if response.OrderID == "" || len(response.TradeIDs) > 0 || len(response.TransactionsHashes) > 0 {
			continue
		}
		if !response.Accepted() || response.NormalizedStatus() != types.OrderStatusMatched {
			continue
		}
		order, err := c.GetOrderContext(ctx, response.OrderID)
		if err != nil || order == nil {
			continue
		}
		ids, err := c.tradeIDsForOrder(ctx, *order)
		if err != nil {
			internal.LogWarn("按订单 %s 查询成交失败: %v", response.OrderID, err)
			continue
		}
		response.TradeIDs = ids
	}
}

// tradeIDsForOrder 找出一笔订单参与的成交。优先用订单自带的
// associate_trades；为空并且订单有成交量时，按 market + asset 查询成交，再用
// taker_order_id 和 maker_orders[].order_id 匹配。
func (c *orderClientImpl) tradeIDsForOrder(ctx context.Context, order types.OpenOrder) ([]string, error) {
	if len(order.AssociateTrades) > 0 {
		return append([]string(nil), order.AssociateTrades...), nil
	}
	if order.SizeMatched.Float64() <= 0 {
		return nil, nil
	}
	params := &types.ClobTradeParams{}
	if market, err := types.ParseConditionID(string(order.ConditionID)); err == nil {
		params.Market = market
	} else {
		return nil, fmt.Errorf("order %s has no usable market: %w", order.OrderID, err)
	}
	if token, err := types.ParseTokenID(order.TokenID); err == nil {
		params.TokenID = token
	}
	if order.CreatedAt.Time != nil && !order.CreatedAt.Time.IsZero() {
		// 留 60 秒余量，避免服务端时间和订单创建时间的偏差漏掉成交。
		params.After = order.CreatedAt.Time.Unix() - 60
	}
	trades, err := c.GetTradesContext(ctx, params)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(trades))
	for _, trade := range trades {
		if tradeInvolvesOrder(trade, order.OrderID) {
			ids = append(ids, trade.ID)
		}
	}
	return uniqueStrings(ids), nil
}

func tradeInvolvesOrder(trade types.ClobTrade, orderID types.Keccak256) bool {
	if trade.ID == "" {
		return false
	}
	if strings.EqualFold(string(trade.TakerOrderID), string(orderID)) {
		return true
	}
	for _, maker := range trade.MakerOrders {
		if strings.EqualFold(string(maker.OrderID), string(orderID)) {
			return true
		}
	}
	return false
}

func boundedOrderWaitContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= orderSettlementTimeout {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, orderSettlementTimeout)
}

// resolveOrderTransactionsContext 等待 matched 响应的链上结果：如果服务端只
// 给出 tradeIDs，则在一个批次级截止时间内等待 CONFIRMED、交易哈希或持续的
// FAILED。下单已经成功后，查询失败或超时都不会改写为提交失败。
func (c *orderClientImpl) resolveOrderTransactionsContext(
	ctx context.Context,
	responses []types.OrderPostResponse,
) error {
	tradeIDs := make([]string, 0)
	for i := range responses {
		if len(responses[i].TransactionsHashes) == 0 {
			tradeIDs = append(tradeIDs, responses[i].TradeIDs...)
		}
	}
	tradeIDs = uniqueStrings(tradeIDs)
	if len(tradeIDs) == 0 {
		return nil
	}

	start := time.Now()
	trades, timing, err := c.waitForTradeIDs(ctx, tradeIDs, orderSettlementPollInterval)
	timing.SettlementWaitDuration = time.Since(start)
	if errors.Is(err, context.DeadlineExceeded) {
		timing.SettlementTimedOut = true
	}

	for i := range responses {
		if len(responses[i].TransactionsHashes) > 0 || len(responses[i].TradeIDs) == 0 {
			continue
		}
		report := settlementForTradeIDs(responses[i].TradeIDs, trades, timing)
		orderTimedOut := timing.SettlementTimedOut && !allTradeIDsResolved(responses[i].TradeIDs, trades)
		if orderTimedOut && report.State != types.OrderSettlementFailed {
			report.State = types.OrderSettlementTimeout
		}
		responses[i].TransactionsHashes = report.TransactionsHashes
		responses[i].ResolvedTrades = report.Trades
		responses[i].SettlementState = report.State
		responses[i].Timing.SettlementWaitDuration = timing.SettlementWaitDuration
		responses[i].Timing.PollCount = timing.PollCount
		responses[i].Timing.QueryErrors = timing.QueryErrors
		responses[i].Timing.SettlementTimedOut = orderTimedOut
	}

	if timing.SettlementTimedOut {
		internal.LogWarn(
			"异步成交查询超时: trades=%d wait=%v polls=%d query_errors=%d",
			len(tradeIDs), timing.SettlementWaitDuration, timing.PollCount, timing.QueryErrors,
		)
	}
	return err
}

// RecordTradeUpdate 实现 OrderClient.RecordTradeUpdate。
func (c *orderClientImpl) RecordTradeUpdate(trade types.ClobTrade) {
	c.baseClient.trades().record(trade)
}

func (c *orderClientImpl) waitForTradeIDs(
	ctx context.Context,
	tradeIDs []string,
	pollInterval time.Duration,
) (map[string]types.ClobTrade, types.OrderResponseTiming, error) {
	ids := uniqueStrings(tradeIDs)
	latest := make(map[string]types.ClobTrade, len(ids))
	resolved := make(map[string]struct{}, len(ids))
	failedSince := make(map[string]time.Time)
	timing := types.OrderResponseTiming{}
	if len(ids) == 0 {
		return latest, timing, nil
	}
	// observe 记录一笔成交的最新状态。FAILED 不是最终状态：第一次看到时只
	// 记下时间，持续超过 orderFailedGrace 还没有 CONFIRMED 才算结束。
	observe := func(id string, trade types.ClobTrade) {
		if prev, ok := latest[id]; ok && trade.Status.Rank() < prev.Status.Rank() {
			return
		}
		latest[id] = trade
		if tradeExecutionResolved(trade) {
			resolved[id] = struct{}{}
			delete(failedSince, id)
			return
		}
		if normalizeTradeStatus(trade.Status) != types.ClobTradeStatusFailed {
			delete(failedSince, id)
			return
		}
		since, seen := failedSince[id]
		if !seen {
			failedSince[id] = time.Now()
			return
		}
		if time.Since(since) >= orderFailedGrace {
			resolved[id] = struct{}{}
		}
	}

	feed := c.baseClient.trades()
	// feed 激活后 HTTP 只做兜底：首次轮询也推迟到兜底间隔之后，给推送让路。
	feedActive := feed.active()
	httpInterval := pollInterval
	if feedActive && httpInterval < tradeFeedFallbackPollInterval {
		httpInterval = tradeFeedFallbackPollInterval
	}
	nextHTTPPoll := time.Now()
	if feedActive {
		nextHTTPPoll = nextHTTPPoll.Add(httpInterval)
	}

	for {
		if err := ctx.Err(); err != nil {
			return latest, timing, err
		}

		// 先消费推送缓存，命中的 trade 不再发 HTTP。
		wake := feed.wait()
		for _, id := range ids {
			if _, ok := resolved[id]; ok {
				continue
			}
			if trade, ok := feed.lookup(id); ok {
				observe(id, trade)
			} else if trade, ok := latest[id]; ok {
				// 没有新事件时也要重新判断，FAILED 的等待时间才会到期。
				observe(id, trade)
			}
		}
		if len(resolved) == len(ids) {
			return latest, timing, nil
		}

		if !feedActive || !time.Now().Before(nextHTTPPoll) {
			timing.PollCount++
			nextHTTPPoll = time.Now().Add(httpInterval)
			c.pollTradesOnce(ctx, ids, resolved, observe, &timing)
			if len(resolved) == len(ids) {
				return latest, timing, nil
			}
		}

		// 等待：推送唤醒、兜底轮询到点、或 ctx 结束。
		sleep := httpInterval
		if len(failedSince) > 0 && sleep > orderFailedGrace/4 {
			sleep = orderFailedGrace / 4
		}
		if feedActive {
			if until := time.Until(nextHTTPPoll); until < sleep {
				sleep = until
			}
			if sleep < 0 {
				sleep = 0
			}
		}
		timer := time.NewTimer(sleep)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return latest, timing, ctx.Err()
		case <-wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// pollTradesOnce 对尚未 resolved 的 trade ID 并发发起一轮 GET /data/trades。
func (c *orderClientImpl) pollTradesOnce(
	ctx context.Context,
	ids []string,
	resolved map[string]struct{},
	observe func(id string, trade types.ClobTrade),
	timing *types.OrderResponseTiming,
) {
	{
		pending := make([]string, 0, len(ids)-len(resolved))
		for _, id := range ids {
			if _, ok := resolved[id]; !ok {
				pending = append(pending, id)
			}
		}

		var mu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, tradeQueryConcurrency)
		for _, id := range pending {
			id := id
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					return
				}

				trade, found, err := c.getTradeByIDContext(ctx, id)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					timing.QueryErrors++
					return
				}
				if !found {
					return
				}
				observe(id, trade)
			}()
		}
		wg.Wait()
	}
}

func (c *orderClientImpl) reconcileExpectedOrders(
	ctx context.Context,
	expectedOrderIDs []types.Keccak256,
	pollInterval time.Duration,
) (map[types.Keccak256]types.OpenOrder, types.OrderResponseTiming, error) {
	ids := uniqueOrderIDs(expectedOrderIDs)
	found := make(map[types.Keccak256]types.OpenOrder, len(ids))
	timing := types.OrderResponseTiming{}
	if len(ids) == 0 {
		return found, timing, nil
	}

	start := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			timing.ReconciliationWaitDuration = time.Since(start)
			timing.ReconciliationTimedOut = errors.Is(err, context.DeadlineExceeded)
			return found, timing, err
		}
		timing.ReconciliationPollCount++

		pending := make([]types.Keccak256, 0, len(ids)-len(found))
		for _, id := range ids {
			if _, ok := found[id]; !ok {
				pending = append(pending, id)
			}
		}

		var mu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, tradeQueryConcurrency)
		for _, id := range pending {
			id := id
			wg.Add(1)
			go func() {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					return
				}

				order, err := c.GetOrderContext(ctx, id)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					timing.ReconciliationQueryErrors++
					return
				}
				if order != nil && order.OrderID == id {
					found[id] = *order
				}
			}()
		}
		wg.Wait()
		if len(found) == len(ids) {
			timing.Reconciled = true
			timing.ReconciliationWaitDuration = time.Since(start)
			return found, timing, nil
		}

		timer := time.NewTimer(pollInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			timing.ReconciliationTimedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
			timing.ReconciliationWaitDuration = time.Since(start)
			return found, timing, ctx.Err()
		case <-timer.C:
		}
	}
}

func (c *orderClientImpl) getTradeByID(id string) (types.ClobTrade, bool, error) {
	return c.getTradeByIDContext(context.Background(), id)
}

func (c *orderClientImpl) getTradeByIDContext(ctx context.Context, id string) (types.ClobTrade, bool, error) {
	page, err := c.getTradesPageContext(ctx, map[string]string{
		"id":          id,
		"next_cursor": "MA==",
	})
	if err != nil {
		return types.ClobTrade{}, false, err
	}
	for _, trade := range page.Data {
		if trade.ID == id {
			return trade, true, nil
		}
	}
	return types.ClobTrade{}, false, nil
}

// tradeExecutionResolved 判断一笔成交是否已经有最终的链上结果。
//
// NEX 引擎：只有 CONFIRMED 是最终状态，交易哈希也到 CONFIRMED 才有。
// 旧引擎：MINED 时就有交易哈希，所以"有哈希"也算结束。
// FAILED 不在这里：它之后可以再出现 CONFIRMED，由 waitForTradeIDs 按
// orderFailedGrace 处理。
func tradeExecutionResolved(trade types.ClobTrade) bool {
	return normalizeTradeStatus(trade.Status) == types.ClobTradeStatusConfirmed || trade.TransactionHash != ""
}

func allTradeIDsResolved(tradeIDs []string, trades map[string]types.ClobTrade) bool {
	ids := uniqueStrings(tradeIDs)
	if len(ids) == 0 {
		return true
	}
	for _, id := range ids {
		trade, ok := trades[id]
		if !ok {
			return false
		}
		if !tradeExecutionResolved(trade) && normalizeTradeStatus(trade.Status) != types.ClobTradeStatusFailed {
			return false
		}
	}
	return true
}

func normalizeTradeStatus(status types.ClobTradeStatus) types.ClobTradeStatus {
	value := strings.ToUpper(string(status))
	value = strings.TrimPrefix(value, "TRADE_STATUS_")
	return types.ClobTradeStatus(value)
}

func settlementForTradeIDs(
	tradeIDs []string,
	trades map[string]types.ClobTrade,
	timing types.OrderResponseTiming,
) *types.OrderFillSettlement {
	report := &types.OrderFillSettlement{State: types.OrderSettlementMatched, Timing: timing}
	seenHashes := make(map[types.Keccak256]struct{})
	allMined := len(tradeIDs) > 0
	allConfirmed := len(tradeIDs) > 0

	for _, id := range uniqueStrings(tradeIDs) {
		trade, ok := trades[id]
		if !ok {
			allMined = false
			allConfirmed = false
			continue
		}
		report.Trades = append(report.Trades, trade)
		status := normalizeTradeStatus(trade.Status)
		if status == types.ClobTradeStatusFailed {
			report.State = types.OrderSettlementFailed
		}
		if status != types.ClobTradeStatusMined && status != types.ClobTradeStatusConfirmed {
			allMined = false
		}
		if status != types.ClobTradeStatusConfirmed {
			allConfirmed = false
		}
		if trade.TransactionHash != "" {
			if _, exists := seenHashes[trade.TransactionHash]; !exists {
				seenHashes[trade.TransactionHash] = struct{}{}
				report.TransactionsHashes = append(report.TransactionsHashes, trade.TransactionHash)
			}
		}
	}

	if report.State != types.OrderSettlementFailed {
		switch {
		case allConfirmed:
			report.State = types.OrderSettlementConfirmed
		case allMined:
			report.State = types.OrderSettlementMined
		}
	}
	return report
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func uniqueOrderIDs(values []types.Keccak256) []types.Keccak256 {
	seen := make(map[types.Keccak256]struct{}, len(values))
	result := make([]types.Keccak256, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
