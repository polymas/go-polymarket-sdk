# 未平仓量（Open Interest）计算规则

> **2026-11-05 更新：** Data API v1 已于 2026-11-02 停用。`/oi` 改为 `/v2/oi`，`/holders` 改为 `/v2/holders`，参数 `market` 改为 `condition`，单次上限从 100 降为 20。下文「调用注意事项」已按 v2 更新；OI 的计算规则（第 1–3 节）是 2026-09-07 在 v1 上实测的，v2 未重新验证。
>
> 结论基于 2026-09-07 对 data-api 的实测。OI 是随行情变动的快照值，文中所有具体数字都会随时间漂移，复现时以当时快照为准；规则本身不随时间变化。

## 一句话结论

`GET /oi` 返回的 `value` 是**用户持仓的当前市值**（份额 × 当前价格，按美元计），既不是累计成交额，也不是该 condition 锁定的抵押品总额。

## 计算公式

```
OI = Σ  (持仓份额 × 该 outcome 当前价格)
   真实用户
```

两个要点决定了这个数字的量级：

1. **按价格加权**，不是数份额。低价 outcome 的份额几乎不贡献 OI。
2. **只算真实用户**，neg-risk 机制的记账账户被排除在外。

## 普通市场：OI ≡ 锁定的抵押品

CTF 的铸币规则决定了二元市场两侧份额恒等：1 USDC 拆成 1 份 Yes + 1 份 No。设两侧份额都是 `S`，Yes 价格为 `p`，则

```
OI = S × p + S × (1 − p) = S
```

价格项被消掉了。所以**非 neg-risk 市场的 OI 恰好等于完整份额对数，也就是锁在这个 condition 里的 USDC**。

四个持仓人数少（未被 `limit` 截断）的非 neg-risk 市场实测，误差全为 0：

| 市场 | 两侧份额 | 价格 | Σ 份额×价 | OI | 误差 |
|---|---|---|---|---|---|
| `nfl-no-det-2026-09-13-total-50pt5` | 200.0000 / 200.0000 | 0.485 / 0.515 | 200.00000 | 200.00000 | 0.00000 |
| `terry-mclaurin-9pt5-receiving-touchdowns-2026-27` | 200.0000 / 200.0000 | 0.195 / 0.805 | 200.00000 | 200.00000 | 0.00000 |
| `jahmyr-gibbs-0pt5-receiving-touchdowns-2026-27` | 140.0000 / 140.0000 | 0.9025 / 0.0975 | 140.00000 | 140.00000 | 0.00000 |
| `chris-godwin-699pt5-receiving-yards-2026-27` | 100.0000 / 100.0000 | 0.465 / 0.535 | 100.00000 | 100.00000 | 0.00000 |

## neg-risk 市场：恒等式失效

neg-risk（多选一互斥）事件里，No 侧的绝大部分份额由一个记账账户持有：

```
0xa5ef39c3d3e10d0b270233af41cac69796b12966
```

实测特征（2026-09-07）：

- `/value` 报告持仓总值约 **$185 亿**
- `/traded` 返回 **0** —— 从未发生过交易
- 在同一 neg-risk 事件的**每个**子市场持有完全相同的份额（2024 大选各候选人市场均为 196,965,120.2286 份 No）
- Polygon 上 `eth_getCode` 返回 `0x`，即该地址没有合约代码

它同时被 Polymarket 网页的「顶级持仓者」列表和 `/oi` 的计算排除。综合表现是 neg-risk 铸币的记账账户而非真实交易者；其确切性质未进一步确认，但**计算 OI 时必须把它排除**这一点是实测确定的。

因此 neg-risk 市场上 `OI ≠ S`，而是只反映散户实际持有的那部分市值，可能比总份额小几个数量级。

## 计算验证：马斯克发推数市场

选这个市场是因为它把两个效应同时放到了极致：Yes 价格低到 0.0005，且 No 侧几乎全在记账账户手里。

**快照：2026-09-07T14:39:23Z**

| 字段 | 值 |
|---|---|
| slug | `elon-musk-of-tweets-september-1-september-8-2026-420-439` |
| conditionId | `0x0922831c0a5f1630f7d8244317d77a1854e8351e6f927be56c662d672d0f7f99` |
| negRisk | `true` |
| outcomes / prices | Yes = **0.0005** ／ No = **0.9995** |
| gamma volume | 22,672.97 |
| gamma liquidity | 40,704.51 |
| **`/oi` 返回** | **102.42936** |

### 持仓明细

`GET /holders?market=<cond>&limit=100`：

| 侧 | 持仓人数 | 总份额 | 其中记账账户 | 真实用户 |
|---|---|---|---|---|
| Yes | 76 | 90,827.759837 | 0 | 90,827.759837 |
| No | 6 | 90,827.765837 | **90,770.721837** | **57.044000** |

两侧总份额相差 0.000006，是 CTF 六位小数的舍入残差，符合「每份 Yes 必配一份 No」。

Yes 榜前六名（与网页「顶级持仓者」一致）：

| 地址 | 份额 | 名称 |
|---|---|---|
| `0x590ed3d1a14ba08cad23f5c513bad6301772e43d` | 13,190.23 | smalltimezzz |
| `0x8e725159e12e8db008f78ca96a1e0d4df146ea48` | 8,899.00 | rw-mehtape |
| `0xc5e82bcc29122a2ec9d912b6784235878c368354` | 8,320.61 | ihrekunst |
| `0x2ef2887692386bebad6ef3df9fd3d0e223047f72` | 5,000.00 | fghsrthrhrshrsth |
| `0x8eab0c46127830072631db88e9dbaeb0b953a56d` | 5,000.00 | LinaBell🦊 |
| `0xe5bd42e02dc8c05b31514c1596eaf82d3e52339a` | 4,491.97 | Kaiji123 |

No 榜去掉记账账户后只剩 31.54 / 8.00 / 8.00 / 5.50 / 4.00，合计 57.04 —— 这正是网页 No 侧只显示五个小额持仓的原因。

### 逐步计算

```
Yes 侧：90,827.759837 × 0.0005  =  45.413880
No  侧：    57.044000 × 0.9995  =  57.015478
                                  ──────────
                          合计  = 102.429358
```

`/oi` 返回 `102.42936`，**误差 0.00000**。

### 对照：错误算法会得到什么

| 算法 | 结果 | 偏差 |
|---|---|---|
| **Σ 真实用户份额 × 价格**（正确） | **102.43** | — |
| Σ 全部份额 × 价格（未排除记账账户） | 90,827.77 | 放大 887 倍 |
| Σ 全部份额（数份额不乘价格） | 181,655.53 | 放大 1,774 倍 |
| 直接取 gamma volume | 22,672.97 | 放大 221 倍 |

榜首 smalltimezzz 的 13,190 份，实际价值 13,190 × 0.0005 = **$6.60**；整个 Yes 榜 9 万份合计只值 $45。份额数字大不代表金额大。

## OI 与 volume 不可互换

`OpenInterest.Value` 是快照，`GammaMarket.Volume` 是累计换手，两者没有固定比例：

| 市场 | volume | OI | 倍数 |
|---|---|---|---|
| Oprah 获 2028 民主党提名？ | $54,387,266 | $5,663.62 | 9,603× |
| LeBron 赢 2028 大选？ | $54,772,684 | $714,343.10 | 77× |
| 马斯克发推 420–439 条？ | $22,672.97 | $102.43 | 221× |
| LoL: IG vs LGD Game 1 | $351.57 | $346.32 | 1.01× |

最后一行是刚开盘的赛事盘，成交即持仓，两者才接近 1:1。价格崩掉或长期反复换手的市场，比值可以到四位数。

## 调用注意事项

以下都是实测确认的服务端行为，SDK 已在 `data.GetOpenInterestContext` 中处理，直接打 HTTP 时要自行留意。

| 行为 | 说明 |
|---|---|
| **只认逗号分隔** | `?condition=a,b` 正确。v2 对旧参数 `market` 直接返回 400 |
| **空输入返回全局值** | 不传 `condition` 时 `/v2/oi` 返回 `{"condition_id":"GLOBAL","value":315497595}`，是全平台聚合值。调用方若读 `result[0].Value` 会把 fail-closed 判定翻成 fail-open |
| **零 OI 不返回该行** | 返回行数可能少于请求数，缺行意味着 OI 为零而非查询失败（2026-11-05 在 v2 上复测仍然如此）。必须按 `ConditionID` 回填，不能按下标取 |
| **单批上限 20** | v2 的服务端硬上限。21 个直接返回 `400 'condition' accepts at most 20 distinct values`，不会静默截断。`/v2/holders` 同样是 20。SDK 按 20 个一批拆分，各批并发请求（最多 8 个同时进行），结果按输入顺序拼接；任一批失败则整个调用返回错误。实测 60 个 condition：并发约 0.3–2.0 秒，顺序约 0.9–5.2 秒 |
| **批间限流** | v2 所有端点合计限流 800 次 / 10 秒。批数多时需自行限速 |

`/v2/holders` 的 `limit` 是每个 token 的行数（默认 100，上限 1000），大市场会被截断，此时不能用它反推总份额。后续页要用 cursor 翻页。

### 批量与延迟实测（2026-09-07，v1，仅供参考）

| 批大小 | URL | 响应体 | TTFB 中位 | TTFB 范围 | 正文传输 | 摊到每个 id |
|---|---|---|---|---|---|---|
| 25 | 1,716 B | 2,520 B | 403 ms | 311–483 ms | 0.6 ms | 16.1 ms |
| 50 | 3,391 B | 5,042 B | 417 ms | 350–518 ms | 0.6 ms | 8.3 ms |
| 100 | 6,741 B | 10,083 B | 401 ms | 337–528 ms | 1.1 ms | 4.0 ms |
| 101 | 6,807 B | — | — | `HTTP 400 too many values in market` | — | — |

延迟完全由往返和服务端处理决定，与批大小无关：批大小翻两番，TTFB 中位数只在 401–417ms 之间波动，正文传输始终不到 2ms。因此当时每批打满 100 是合理选择（v2 上限为 20），1000 个 id 用 10 个请求约 4 秒，用 25 个一批则要 40 个请求。

> 绝对延迟含本机代理与跨境跳数，只有相对值有意义。响应带 `cache-control: max-age=300`，缓存键是完整 URL（id 顺序变化即视为不同请求）。

单个 conditionId 固定 66 字节，100 个的 URL 长度是确定的 6,741 字节，不会因输入而波动。

## SDK 用法

```go
dc := data.NewClient()

oi, err := dc.GetOpenInterestContext(ctx, conditionIDs)
if err != nil {
    return err
}

// 按 ConditionID 回填，不要假设顺序或长度
byCond := make(map[string]float64, len(oi))
for _, row := range oi {
    byCond[strings.ToLower(string(row.ConditionID))] = row.Value
}
for _, id := range conditionIDs {
    value, ok := byCond[strings.ToLower(id)]
    if !ok {
        value = 0 // 缺行 = 零 OI，不是错误
    }
    _ = value
}
```

空切片或全空白输入不会发出请求，直接返回空结果，不会出现 `GLOBAL` 行。

## 复现

```bash
COND=0x0922831c0a5f1630f7d8244317d77a1854e8351e6f927be56c662d672d0f7f99

# OI
curl -s "https://data-api.polymarket.com/v2/oi?condition=$COND"

# 持仓明细（记账账户在 No 侧榜首）
curl -s "https://data-api.polymarket.com/v2/holders?condition=$COND&limit=100"

# 当前价格
curl -s "https://gamma-api.polymarket.com/markets?slug=elon-musk-of-tweets-september-1-september-8-2026-420-439" \
  | python3 -c "import json,sys;m=json.load(sys.stdin)[0];print(m['outcomes'],m['outcomePrices'],m['negRisk'])"

# 记账账户特征
curl -s "https://data-api.polymarket.com/v2/value?user=0xa5ef39c3d3e10d0b270233af41cac69796b12966"
curl -s "https://data-api.polymarket.com/v2/user-stats?user=0xa5ef39c3d3e10d0b270233af41cac69796b12966"
```

Go 侧的多值编码与空输入行为由 `data` 包单测覆盖（`TestDataV2Endpoints`、`TestDataEmptyIDsSkipRequest`、`TestDataCSVBatching`），真实接口的「请求 N 个返回 N 个」由 `TestDataMultiIDLive` 覆盖（需 `POLYMARKET_LIVE_TEST=1`）。
