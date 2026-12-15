# 不兼容变更迁移说明

本文按日期记录源码级 breaking changes（最新在后）。仓库尚未在本文中声明新的发布版本；正式发布时应在 release notes 中再次列出这些变化。

## 2026-09-01 — 目录重排与公共包移除

### 已移除的公共包

#### `config`

`config` 从未接入领域客户端，并包含已经失效的 V1/V2 开关和未实现的统一 cache 配置，因此整体移除。

- CLOB、Gamma、Data 分别使用各自构造函数。
- Polygon chain、签名类型和 RPC URL 直接传给 `web3.NewClient`/`relayer.NewGaslessClient`。
- SDK 不再提供看似全局、实际不生效的配置对象。

#### `middleware`

`middleware` 没有接入 SDK transport，并与真实网络层形成重复的超时和重试策略，因此整体移除。

- 调用方通过 `Context` 设置 deadline 和取消。
- SDK 的幂等重试、`Retry-After`、错误脱敏与结果未知边界由 `internal/transport` 统一实现。
- `internal/transport` 不是公共 API，外部项目不能导入。

#### `http`

低层泛型 HTTP 包整体移除。业务代码应调用 `clob`、`gamma`、`data`、`rfq` 或 `web3` 的领域方法，不再绕过 SDK 协议边界直接发送请求。

如果现有业务使用了 `http.GetRaw` 等函数，应先确认所需端点属于哪个领域包；缺失端点应在对应领域 client 中补充带 `Context` 的类型化方法。

#### `test`

测试 helper 已迁入 `internal/testutil`，仅供本仓库测试使用。外部项目应维护自己的 fixture 和环境配置，不应依赖 SDK 仓库的集成测试数据。

### 已移除的错误 API

以下只服务旧 middleware 的 API 已移除：

- `errors.ErrorType`
- `errors.SDKError`
- `NewNetworkError`、`NewAPIError`、`NewValidationError`、`NewAuthError`
- `NewRateLimitError`、`NewTimeoutError`、`WrapError`
- `IsRetryableError`、`GetErrorType`

当前错误处理方式：

```go
var apiErr *sdkerrors.APIError
var ambiguous *sdkerrors.AmbiguousOutcomeError

switch {
case errors.As(err, &ambiguous):
	// 写请求结果未知，先对账再决定是否重试。
case errors.As(err, &apiErr):
	// 使用 Status、RequestID、RetryAfter 和 Retryable。
case errors.Is(err, context.DeadlineExceeded):
	// 调用方 deadline 到期。
}
```

### 命令与示例路径

- 维护命令：`cmd/<command>`
- 协议诊断：`cmd/diagnostics/<command>`
- 只读示例：`examples/readonly/<example>`
- 交易示例：`examples/trading/<example>`
- 链上示例：`examples/onchain/<example>`

完整索引见 [`cmd/README.md`](../cmd/README.md) 和 [`examples/README.md`](../examples/README.md)。

## 2026-09-02 — 拆分 `web3`：新增 `web3/relayer` 子包

### 改了什么

原来 6700 行的 `web3` 包同时承担两件互不相干的事：只读链上查询，以及
gasless（Polymarket relayer）交易的构造/签名/提交。现在按职责物理拆开：

| 原位置 | 新位置 | 说明 |
| ------ | ------ | ---- |
| `web3` | `web3` | 只读链上查询：RPC 池与故障转移、余额/授权查询、Poly Proxy / Gnosis Safe / Deposit Wallet(CWIA) 地址派生 |
| `web3` | `web3/relayer` | Gasless 中继路径：`GaslessClient` 及其全部方法、PROXY/SAFE/CWIA relay body、V2 授权、split/merge/redeem、auto-claim、pUSD 提现、Deposit Wallet onboarding |

**标识符名称一律不变，只有包路径（前缀）变了。**

搬到 `web3/relayer`（`github.com/polymas/go-polymarket-sdk/web3/relayer`，包名
`relayer`）的导出符号：

- `GaslessClient`、`NewGaslessClient`
- `RedeemPositionInfo`、`RelayerTransactionInfo`
- `SignatureParams`、`ProxyRelayBody`、`SafeSignatureParams`、`SafeRelayBody`
- `CWIADeployBody`、`CWIADepositWalletParams`、`CWIARelayCallPayload`、`CWIARelayBody`
- `DepositWalletOnboardingStage`、`DepositWalletOnboardingResult`、
  `OnboardingStageFundingRequired` / `OnboardingStageApprovalsPending` / `OnboardingStageReady`
- `LocalSigner`、`NewLocalSigner`、`CreateLocalSigner`

留在 `web3` 的导出符号（**无需改动**）：`Client`、`NewClient`、`WalletAccount`、
`WalletType` 及其常量、`CWIACallInput`、`ErrDepositWalletNotDeployed`、
`BuildCWIABatchCalldata`，以及所有 `Client` 接口方法。

### 为什么

`GaslessClient` 直接嵌入了实现类型（`type GaslessClient struct { *baseClient; ... }`），
而 Go 不允许跨包嵌入非导出类型。要把 `GaslessClient` 挪出 `web3`，就必须先把
`baseClient` 导出。

因此本次同时引入：

- `web3.baseClient` → **`web3.BaseClient`**（导出）。它仍然只能通过
  `web3.NewClient` 构造（返回 `web3.Client` 接口），字段依然私有；导出类型名
  纯粹是为了让 `relayer.GaslessClient` 能嵌入 `*web3.BaseClient`。
- `*BaseClient` 上若干重试型 RPC 方法随之导出，供 relayer 复用同一个 RPC 池：
  `CallContractWithRetry`、`EstimateGasWithRetry`、`BalanceAtWithRetry`、
  `TransactionReceiptWithRetry`、`TransactionByHashWithRetry`、`CodeAtWithRetry`、
  `GetNextClientIndex`、`DepositWalletFactoryBeacon`。
- 新增 `web3.GetSafeProxyFactoryABI()`（原 `getSafeProxyFactoryABI`），
  relayer 侧的 Safe 代理地址计算需要它。

relayer 代码不再触碰 `BaseClient` 的私有字段，全部改走已有的导出访问器
（`GetSigner()` / `GetBaseAddress()` / `GetChainID()` / `GetSignatureType()` /
`GetPolyProxyAddress()`）。

### 迁移方法

只需加一个 import 并给受影响的符号换前缀：

```go
import (
    "github.com/polymas/go-polymarket-sdk/web3"
    "github.com/polymas/go-polymarket-sdk/web3/relayer"  // 新增
)

// 之前
client, err := web3.NewGaslessClient(pk, types.SafeSignatureType, types.Polygon, creds)
positions := []web3.RedeemPositionInfo{...}

// 之后
client, err := relayer.NewGaslessClient(pk, types.SafeSignatureType, types.Polygon, creds)
positions := []relayer.RedeemPositionInfo{...}
```

`NewGaslessClient` 的签名没有变化：它内部仍然自己调 `web3.NewClient` 建底层
客户端，调用方**不需要**先建 `web3.Client` 再传进来。只用只读能力的文件
（`web3.Client` / `web3.NewClient` / `web3.WalletAccount` 等）完全不受影响，
`clob.NewClient(web3Client)` 也照旧。

`GaslessClient` 依然嵌入 `*web3.BaseClient`，所以 `web3.Client` 接口上的全部
查询方法仍可直接在 `GaslessClient` 上调用，无需额外改写。

### 已知偏差

`LocalSigner` 原计划迁到 `signing` 包，但会形成 import 环
（`signing` → `internal` → `signing`：`LocalSigner` 需要 `internal.V2RelayerKey`
与 `internal.CreateRelayerHeaders`，而 `internal` 已经依赖 `signing`）。
由于 `LocalSigner` 只被 gasless 路径使用，最终落在 `web3/relayer`。
它此前未被 SDK 外部引用，因此实际不影响任何调用方。

## 2026-09-06 — 批量下单子批并发、OrderClient 新增方法

### 超过 15 单的子批并发提交

`CreateAndPostOrders*` 把超过 15 单的请求切成多个 HTTP 子批，此前顺序提交且
"首个失败子批终止后续提交"。现在所有子批并发发出：

- 一个子批失败不再阻止其它子批，其它子批返回真实结果；错误按子批编号
  `errors.Join` 汇总。
- 前一子批发现的 `market_closed` token 不再预先回填到后续子批，每个子批各自报告。
- CLOB 接收各子批的先后顺序不保证与输入顺序一致。跨子批有严格先后依赖的业务
  应拆成多次调用。

结果切片仍与输入等长同序，逐单状态语义（`market_closed` / `not_submitted` /
`unknown` / 逐单拒绝）不变。

### `OrderClient` 新增 `RecordTradeUpdate(types.ClobTrade)`

自行实现或 mock 了 `clob.OrderClient` 的代码需要补这一个方法。不调用它时 SDK
行为与之前一致（纯 HTTP 轮询结算）。配套新增 `websocket.UserTradeEvent.ToClobTrade()`。

## 2026-11-04 — Data API positions / trades / activity 迁移到 v2

Data API v1 已下线，所有 v1 路径返回 `HTTP 410 Data API v1 has been retired`。
`data` 包中这 3 个端点改为调用 v2：

| SDK 方法 | 旧路径 | 新路径 |
| --- | --- | --- |
| `GetPositions` / `GetPositionsPage` | `/positions` | `/v2/positions` |
| `GetTrades` | `/trades` | `/v2/trades` |
| `GetActivity` | `/activity` | `/v2/activity` |

### 分页：offset 改为 cursor

v2 只支持 cursor 分页。发送 `offset` 会得到 400，`limit` 上限从 500/10000 改为 1000。

```go
// 旧
trades, err := c.GetTrades(100, 200)
acts, err := c.GetActivity(user, 100, 0)

// 新：cursor 为空表示第一页
page, err := c.GetTrades(100, "")
next, err := c.GetTrades(100, page.Pagination.NextCursor) // 选项必须和第一页相同
for page.Pagination.NextCursor != "" { ... }
```

- 翻页时要重复传入相同的 user 和过滤选项。cursor 只保存位置。
- `Pagination.NextCursor == ""` 表示最后一页。`HasMore` 是精确值，短页不表示结束。
- `GetPositions` 签名不变，它在内部翻完所有页并返回全部仓位。
  只要一页时，用新方法 `GetPositionsPage(user, limit, cursor, opts...)`。

### 返回类型

- `GetTrades` 返回 `*types.TradesPage`（之前是 `[]types.Trade`）。
- `GetActivity` 返回 `*types.ActivityPage`（之前是 `[]types.Activity`）。
- 新增 `types.DataPage[T]`，结构为 `{ Data []T; Pagination DataPagination }`。
  `PositionsPage`、`TradesPage`、`ActivityPage` 是它的别名。

### 字段

v2 响应改用 snake_case。`types.Position`、`types.Trade`、`types.Activity` 的 Go 字段名不变，
只改了 JSON tag。下面的 `Position` 字段在 v2 中的语义不同：

| Go 字段 | v2 字段 | 说明 |
| --- | --- | --- |
| `Size` | `current_size` | 当前持仓份额 |
| `InitialValue` | `entry_cost_usdc` | 入场成本，不含手续费 |
| `GrossInitialValue` | `total_cost_usdc` | 入场成本，含手续费 |
| `CashPnL` | `unrealized_pnl` | `current_value - entry_cost_usdc` |
| `TotalBought` | `total_size` | 累计买入份额，不是当前余额 |
| `Mergeable` | `mergeable` | 现在由 API 返回真实值 |

- `Position` 新增字段：`TotalPnL`、`Status`、`Archived`、`FirstEntryAt`、`LastEventAt`、`Name`、`ProfileImage`、`Verified`。
- 删除了 `Position.Price` 和 `Position.Resolving`。API 从来不返回这两个字段。
- 删除了 `Position.UnmarshalJSON`。它只用来兼容 v1 的 `conditionId` 和 `condition_id`。
- v2 的 `end_date` 在无日期时返回 `1970-01-01`。`EndDate` 把它解析为 2099-12-31，与空字符串相同。
- `ActivityType` 新增：`MIGRATION`、`DIRECTIONAL_SPLIT`、`DIRECTIONAL_MERGE`、
  `THRESHOLD_COMPOSE`、`THRESHOLD_DECOMPOSE`、`TIP`。`TIP` 只在 `type` 中显式指定时返回。

### Positions 选项

- 新增 `WithPositionsStatus(types.PositionStatus)`。可选值为 `OPEN`（默认，包含 REDEEMABLE）、
  `REDEEMABLE`、`REDEEMABLE_LOST`、`MERGEABLE`、`CLOSED`。
  可以用 `GetPositions(user, WithPositionsStatus(types.PositionStatusClosed))` 代替 `/closed-positions`。
- 新增 `WithPositionsFilter(filterType, *amount)` 和 `WithPositionsDateRange(start, end)`。
- 以下选项已标记为 Deprecated，但仍可使用：
  - `WithPositionsSizeThreshold(x)` 等于 `WithPositionsFilter("TOKENS", &x)`。
  - `WithPositionsRedeemable(true)` 等于 `WithPositionsStatus(REDEEMABLE)`。
  - `WithPositionsMergeable(true)` 等于 `WithPositionsStatus(MERGEABLE)`。
  - 传入 `false` 时与 v1 相同，只返回不可赎回（或不可合并）的仓位。v2 没有对应参数，SDK 在客户端过滤，所以 `GetPositionsPage` 的一页可能少于 `limit` 行。
- v2 的 `TOKENS` 过滤有 0.1 份的最低值，SDK 无法降低这个值。小于 0.1 份的仓位不会返回。
  v1 中 SDK 默认使用 `sizeThreshold=0`。需要精确余额时请读链上数据（`chainws.Tracker` 已经这样做）。
- SDK 不再默认使用 `sortBy=TOKENS`。服务端按 status 选择默认排序（OPEN 使用 `CURRENT_VALUE`）。
- user 为空并且传入 1 个 `WithPositionsConditionID` 时，返回该市场的持有人仓位（市场锚定）。

### Activity 选项

- `sort_by` 只支持 `TIMESTAMP`。cursor 绑定排序方向，翻页时排序方向必须相同。
- 不传 `start` 时，查询范围从 3 年前开始。要查完整历史，传入 `start=time.Unix(1, 0)`。
- `condition` 和 `event_id` 不能同时使用。

## 2026-11-05 — Data API 其余端点迁移到 v2

`data` 包的所有方法现在都调用 `/v2`。v1 端点全部返回 410，所以 v1 版本的 SDK 中这些方法已经不能使用。
每个端点的完整对照和行为差异见知识库《Data API v1→v2 变动清单》。

### 没有 v2 替代端点的方法

| 方法 | 处理 |
| --- | --- |
| `GetAccountingSnapshot` | 不发送请求，返回 `data.ErrEndpointRetired`。已标记 Deprecated |
| `GetRevisions` | 不发送请求，返回 `data.ErrEndpointRetired`。已标记 Deprecated。`/v2/resolutions` 返回结算状态，不是修订历史 |
| `GetOtherPositions` | 改为用 `/v2/positions?user=&event_id=` 的 `current_size` 求和计算 |
| `GetTradedMarkets` | 改为读取 `/v2/user-stats` 的 `trades`。新增 `GetUserStats` |
| `GetHealth` | 改为 `/v2/status`，`DataHealth` 不再有 `Data` 字段 |

### 选项结构体的不兼容变化

| 结构体 | 删除 | 新增或改变 |
| --- | --- | --- |
| `ComboActivityOptions` | `MarketIDs`、`Offset` | `ConditionIDs` |
| `ComboPositionsOptions` | `Statuses`、`Sort`、`MarketIDs`、`Offset` | `Status`（单个值）、`SortBy`、`SortDirection`、`ConditionIDs` |
| `ClosedPositionsOptions` | `Offset` | `Limit` 改为总行数，SDK 自动翻页 |
| `MarketPositionsOptions` | `Offset` | `Limit` 改为每种状态的总行数 |
| `BuilderLeaderboardOptions` | `Offset` | `Limit` 改为总行数，SDK 自动翻页 |
| `TraderLeaderboardOptions` | `Offset`、`UserName` | `Limit` 改为总行数。`OrderBy` 为 `VOL` 时自动改为 `VOLUME` |

### 类型的不兼容变化

- `ComboActivityResponse` 和 `ComboPositionsResponse` 改为 `DataPage[T]` 的别名。行数据从 `.Activity` 和 `.Combos` 改为 `.Data`。
- `ComboPosition` 中的金额字段从 `string` 改为 `float64`。
  - 删除了 `ModuleID`、`TotalCostUSDC` 和 `UserAddress`，用 `ProxyWallet` 代替 `UserAddress`。
  - 新增 `OutcomeIndex`、`OutcomeLabel`、`Redeemable` 和 `UpdatedAtMicros`。
- `ComboActivity` 删除了 `EventKind`、`Side`、`ModuleKind`、`ModuleID`、`TxDateTime`、`LogIndex` 和 `UserAddress`。新增 `ProxyWallet`。
- `ComboLeg.CurrentPrice` 从 `string` 改为 `float64`。
- `BuilderLeaderboardEntry.Rank`、`BuilderVolumeEntry.Rank` 和 `TraderLeaderboardEntry.Rank` 从 `string` 改为 `int`。
- `TraderLeaderboardEntry` 新增 `RankPnL` 和 `RankVolume`。只在按 `User` 查询时有值。
- 新增 `types.DataEnvelope[T]` 和 `types.UserStats`。

### 批量上限

v2 的 `condition` 参数一次最多接受 20 个值，v1 是 100 个。
`GetOpenInterest`、`GetHolders` 和 `GetValue` 改为每 20 个一批发送请求。因此请求数是 v1 的 5 倍。

## 2026-12-03 — Exchange V3（position_id 市场）下单签名

本节不是 breaking change。调用方不改代码即可在 V3 市场正常下单。

Polymarket 在 2026-12-03 上线 Exchange V3。gamma / clob 中 `version="v2"` 的市场（condition_id 以 `0x01` 或 `0x02` 开头，token id 与 condition_id 共用前缀）由新合约撮合。旧版 SDK 用 V2 域签名，服务端返回 `invalid POLY_1271 signature: signature does not match order hash`。

V3 订单结构和 POST body 与 V2 相同。区别只有：

- EIP-712 域 `version` 是 `"3"`，`verifyingContract` 是 `0xe3333700cA9d93003F00f0F71f8515005F6c00Aa`。
- 普通盘与 NegRisk 盘共用这一个合约。V3 不看 NegRisk，SDK 不再为 V3 token 调用 `GET /neg-risk`。

SDK 的变化：

- `types.OrderArgs` / `types.MarketOrderArgs` 增加 `ExchangeVersion`。零值按 token id 自动识别（`types.IsExchangeV3TokenID`），只在识别不适用时才需要设置。
- `signing.BuildSignedV3OrderWithSigner`、`signing.V3OrderDigest`。
- `internal.PolygonExchangeV3`、`internal.PolygonPositionTokensV3`（V3 头寸 ERC-1155）。`chainws` 默认监控这两个合约。

资金授权：V3 买单需要 `pUSD.approve(ExchangeV3)`，卖单需要 `PositionTokensV3.setApprovalForAll(ExchangeV3, true)`。`relayer.IsV2Ready` / `EnsureV2Ready` / `SetV2Allowances` 从 v1.46.1 起包含这两项。

V3 赢家仓位的赎回，从 v1.47.0 起有两条路径：

- 直接赎回：`relayer.RedeemPositions` 按 condition id 识别 V3 仓位（`types.IsExchangeV3ConditionID`），对 V3 仓位调用 V3 Router 的 `redeem`，缺 `PositionTokensV3.setApprovalForAll(RouterV3, true)` 时在同一批里先补授权。V3 仓位和旧市场仓位可以放在同一批。调用方不用改代码。V3 仓位链上余额都是 0 且没有旧市场仓位时返回 `relayer.ErrNothingToRedeem`。
- auto-claim：Polymarket 的 auto-claim 服务要求 `PositionTokensV3.setApprovalForAll(PolymarketAutoClaimer, true)`。`IsV2Ready` / `EnsureV2Ready` / `SetV2Allowances` 包含这一项（`SetV2Allowances` 变成七笔）；`SetAutoClaim` / `EnableAutoClaim` / `DisableAutoClaim` 同时处理 ConditionalTokens 和 PositionTokensV3；`IsAutoClaimEnabled` 要两个合约都已授权才返回 true，分开看用 `GetAutoClaimStatus`。注意：调用 `DisableAutoClaim` 后再调用 `EnsureV2Ready`，V3 的授权会被重新补上。

v1.46.2 及以前自检通过的钱包没有 V3 的 auto-claim 授权，V3 赢家仓位会一直是 REDEEMABLE 而不回款。实盘观察（2026-12-11）：补授权后 12 小时，auto-claim 没有处理授权之前就已结算的仓位；这些存量仓位要用 `RedeemPositions` 直接赎回。

头寸余额：V3 市场的头寸在 `PositionTokensV3` 里，旧 ConditionalTokens 对 V3 token 的 `balanceOf` 恒为 0。从 v1.46.2 起：

- `web3.GetTokenBalance` 按 token id 自动选择合约，V3 token 查 `PositionTokensV3`，其余查 ConditionalTokens。两个合约的 token id 和精度（6 位）相同，调用方不用改代码。
- `chainws.Tracker` 同时计入 `PositionTokensV3` 的 `TransferSingle` / `TransferBatch`。v1.46.1 及以前，V3 头寸的转入转出不会记进持仓。

gasless 赎回（`RedeemPositions`）从 v1.47.0 起支持 V3 仓位（见上面的"直接赎回"）。v1.46.x 及以前只支持旧 ConditionalTokens，V3 仓位放进赎回批次会整批 revert。

## 2026-12-15 — NEX 撮合引擎和官方接口下线

背景：Polymarket 在 2026-12-14 上线 NEX 撮合引擎，并在 12-11 到 12-14 下线了一批旧接口。官方说明见 <https://docs.polymarket.com/changelog> 和 <https://docs.polymarket.com/nex/trading-reference.md>。

### 结算等待的默认行为变了（不兼容）

NEX 把撮合和链上结算分开：

- `POST /orders` 的响应不再带 `transactionsHashes`。
- 成交状态只有 `MATCHED → CONFIRMED` 或 `FAILED`，没有 `MINED`。交易哈希到 `CONFIRMED` 才有。
- `FAILED` 不是最终状态，之后可以再出现 `CONFIRMED`。

旧版 SDK 的等待条件是"有交易哈希或 `FAILED`"。在 NEX 下，这会让每一笔吃单等到链上确认或等满 30 秒，并且把后来成功的成交报告为失败。

新行为：

| 方法 | v1.47.0 及以前 | 现在 |
|---|---|---|
| `AwaitOrderResults` / `AwaitOrderResult` | 对账，然后等交易哈希 | 只对账。已撮合的响应 `SettlementState = matched`，立刻返回 |
| `...AndWait`、非 Instant 的 `CreateAndPostOrders` / `PostOrder` / `CreateAndPostMarketOrder` | 等交易哈希 | 接单结果明确后立刻返回 |
| `AwaitOrderSettlements`（新增） | — | 对账，然后等到每笔成交有链上结果 |
| `WaitForOrderFillSettlement` | 等交易哈希或 `FAILED` | 等 `CONFIRMED`、交易哈希，或者 `FAILED` 持续超过 10 秒 |
| `OrderPostResponse.NeedsFollowUp()` | unknown，或者已撮合但没有哈希 | 只有 unknown |
| `OrderPostResponse.NeedsSettlement()` | 已撮合但没有哈希 | 含义不变（另外排除 `confirmed`） |

迁移：

- 下单后只用 `Status`、`MakingAmount`、`TakingAmount`、`TradeIDs` 的调用方不用改，延迟会变低。
- 把 `NeedsFollowUp()` 当作"结果不明确"的调用方不用改；现在它不再因为"还没有上链"返回 true。
- 必须拿到交易哈希的调用方有两个选择：在后台对同一批响应调用 `AwaitOrderSettlements`；或者创建客户端时传 `clob.WithSettlementWait(types.SettlementWaitConfirmed)` 恢复旧行为。不要在下单热路径上等链上结果。
- 下单响应里的 `TransactionsHashes` 在 NEX 市场上是空的。按哈希去重的代码要改成按 `(trade_id, order_id)` 去重。
- `types.ClobTradeStatusMined`、`ClobTradeStatusRetrying`、`OrderSettlementMined` 只在旧引擎出现。

其他相关变化：

- `RecordTradeUpdate` 按状态顺序接收事件：晚到的 `MATCHED` 不会覆盖 `FAILED` 或 `CONFIRMED`，`FAILED` 之后的 `CONFIRMED` 会被接受。
- `OpenOrder.AssociateTrades` 标记为 Deprecated（官方 12-14 起弃用）。`AwaitOrderSettlements` 在这个字段为空时，按 market + asset 查询成交，再用 `taker_order_id` / `maker_orders[].order_id` 匹配。
- 引擎重启（HTTP 425）、post-only 阶段（HTTP 503 `post_only_mode`）、交易关闭（HTTP 503 `trading is disabled`）现在算明确拒绝：订单状态是 `not_submitted`，不再走最长 30 秒的 order hash 对账。用 `errors.TradingRestrictionOf(err)` 判断是哪一种和要等多久。

### `GetOrders` 只传 tokenID 会在本地报错（不兼容）

官方自 12-14 起要求 `GET /data/orders` 按 `asset_id` 过滤时必须同时给 `market`，否则返回 400。`GetOrders(nil, nil, &tokenID)` 现在直接返回 `clob.ErrOrdersTokenFilterNeedsMarket`，不发请求。

迁移：同时传 conditionID；或者 `GetOrders(nil, nil, nil)` 取全部未结订单再在本地按 `TokenID` 过滤。

### `clob.GetPricesHistory` 改走 Data API

CLOB 的 `GET /prices-history` 在 12-11 下线（返回 410）。`clob.GetPricesHistory` 现在调用 Data API 的 `GET /v2/prices-history` 并转换成原来的 `t` / `p` 格式，方法签名不变。

差异：

- `WithPricesHistoryFidelity(分钟)` 换算成 `bucket_seconds`。服务端对每个时间窗口有最小粒度限制（实测 `1w` 至少 300 秒），低于限制返回 400。
- 最后一个点是当前价格，不对齐粒度。
- 必须给 `Interval` 或 `StartTs` 中的一个。

新代码用 `data.Client.GetPricesHistory(tokenID, types.PricesHistoryQuery{...})`，它另外支持 `AsOf` 窗口并返回每个点的实际粒度。

### pUSD 授权必须是最大额度

官方从 2026-12-29 起只接受最大额度的 pUSD 授权；额度有限的钱包下单会被拒绝，即使额度够这一单。

`IsV2Ready` / `EnsureV2Ready` 以前只在额度等于 0 时补授权。现在额度小于 2^255 就算缺失，会补成 2^256-1。行为变化：以前被判为"已就绪"的有限额度钱包，现在 `IsV2Ready` 返回 false，`EnsureV2Ready` 会多发授权交易。12-29 之前要对所有实盘钱包跑一次 `EnsureV2Ready`。

### 新增（兼容）

- 行情事件 `MarketBookEvent` 和 `MarketPriceChange` 增加 `Epoch`、`Seq`。`Hash` 标记为 Deprecated（官方 12-29 起置为空字符串）。`websocket.MarketSequencer` 按官方规则判断消息是否连续，返回 apply / drop / resync。
- `types.GammaMarket` 增加 `Version`、`PositionIDs`、`ResolutionStatus`、`ResolutionMechanism`、`FeeType`、`FeeSchedule`，以及 `IsProtocolV2()`、`AssetIDs()`、`IsResolved()`。Protocol V2 市场（SDK 里叫 Exchange V3）不填 `UmaResolutionStatus`。
- `clob.GetAssetBalanceAllowance` / `RefreshAssetBalanceAllowance` 支持 `CONDITIONAL` 和 `CONDITIONAL-V2`；`types.ConditionalAssetType(tokenID)` 按 token 选类型。`BalanceAllowance` 增加 `Allowances`。
- `errors.ClassifyOrderReject(msg)` 把逐单拒绝文本归类，覆盖 NEX 新增的原因（账户冻结、暂停、未注册、未结订单上限、撮合工作量上限、延迟持有期间被拒）。
- `clob.OrderClient` 和 `clob.AccountClient`、`data.Client` 接口各增加了方法。自己实现这些接口的代码（例如测试替身）要补上新方法。

### 没有做的

- V3 市场的 split / merge（Router）。没有业务调用，并且需要实盘资金验证。
- PolyBolt（替代 RTDS 参考价格）、心跳接口、Data API 的 `/v2/positions/snapshot`、`/v2/tokens`、`/v2/resolutions`。
