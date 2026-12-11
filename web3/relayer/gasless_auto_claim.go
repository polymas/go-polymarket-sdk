package relayer

import (
	"context"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/polymas/go-polymarket-sdk/internal"
	"github.com/polymas/go-polymarket-sdk/types"
)

// Polymarket 的 auto-claim 就是给 `PolymarketAutoClaimer` 合约在 ConditionalTokens 上授予
// ERC1155 operator 权限。授权后 Polymarket 后端在市场结算后自动帮用户 redeem 赢家仓位，
// collateral 以 pUSD 形式直接回到用户 Safe；关闭就是把 approved 翻回 false。
//
// 这个功能在官方文档（含 llms-full.txt）里没有任何文字，是纯链上行为，
// 从 tx 0x22d6dcec5feb6bce8fdec26b86e1ee1b54aa333819aabc19d70f3006680cfd55 反推出来的。
//
// 一次 setApprovalForAll 同时覆盖 Regular 和 NegRisk 市场，因为两类 position token
// 都归同一个 ConditionalTokens 合约持有。
//
// 2026-12-10 补充：Exchange V3 市场的头寸不在 ConditionalTokens 里，而在
// PositionTokensV3 里。auto-claimer 还是同一个合约，但要在 PositionTokensV3 上再授权
// 一次，V3 仓位才会被自动 claim。链上核对：能自动 claim V3 的钱包都有这项授权，
// 不能的钱包都只有 ConditionalTokens 上的授权。所以这里把两个合约一起处理。

const isApprovedForAllABISource = `[{"name":"isApprovedForAll","type":"function","stateMutability":"view","inputs":[{"name":"account","type":"address"},{"name":"operator","type":"address"}],"outputs":[{"type":"bool"}]}]`

var isApprovedForAllAB abi.ABI

func init() {
	parsed, err := abi.JSON(strings.NewReader(isApprovedForAllABISource))
	if err != nil {
		panic(fmt.Sprintf("parse isApprovedForAllABI: %v", err))
	}
	isApprovedForAllAB = parsed
}

// AutoClaimStatus 是钱包在两个头寸合约上对 PolymarketAutoClaimer 的授权状态。
type AutoClaimStatus struct {
	Legacy bool // ConditionalTokens：旧市场（V2 Exchange / V2 NegRisk Exchange）
	V3     bool // PositionTokensV3：Exchange V3 市场
}

// Enabled 只有两个合约都已授权才算开启。
func (s AutoClaimStatus) Enabled() bool { return s.Legacy && s.V3 }

func autoClaimLegacyToken() common.Address {
	return common.HexToAddress(internal.PolygonConditionalTokens)
}

func autoClaimV3Token() common.Address {
	return common.HexToAddress(internal.PolygonPositionTokensV3)
}

// buildAutoClaimTxns 对每个头寸合约生成一笔 setApprovalForAll(PolymarketAutoClaimer, enabled)。
func buildAutoClaimTxns(tokens []common.Address, enabled bool) ([]map[string]any, error) {
	claimer := common.HexToAddress(internal.PolymarketAutoClaimer)
	data, err := packSetApprovalForAllWithFlag(claimer, enabled)
	if err != nil {
		return nil, fmt.Errorf("pack setApprovalForAll auto-claimer: %w", err)
	}
	txns := make([]map[string]any, 0, len(tokens))
	for _, token := range tokens {
		txns = append(txns, callTxn(token, data))
	}
	return txns, nil
}

// SetAutoClaim 打开（enabled=true）或关闭（enabled=false）Polymarket 的自动 redeem 服务。
// 一个 gasless batch 里发两笔 setApprovalForAll(PolymarketAutoClaimer, enabled)：
// ConditionalTokens（旧市场）和 PositionTokensV3（Exchange V3 市场）。
//
// 开启：Polymarket 后端在市场结算后自动把赢家仓位换成 pUSD 送回钱包，用户不用手动 redeem。
// 关闭：立即撤销 operator 权限，回到手动 redeem。之前已发送的自动 redeem tx 不受影响。
func (c *GaslessClient) SetAutoClaim(enabled bool) (*types.TransactionReceipt, error) {
	return c.SetAutoClaimContext(context.Background(), enabled)
}

func (c *GaslessClient) SetAutoClaimContext(ctx context.Context, enabled bool) (*types.TransactionReceipt, error) {
	return c.setAutoClaimOn(ctx, []common.Address{autoClaimLegacyToken(), autoClaimV3Token()}, enabled)
}

func (c *GaslessClient) setAutoClaimOn(ctx context.Context, tokens []common.Address, enabled bool) (*types.TransactionReceipt, error) {
	txns, err := buildAutoClaimTxns(tokens, enabled)
	if err != nil {
		return nil, err
	}
	label := "Enable Polymarket auto-claim"
	tag := "auto-claim-on"
	if !enabled {
		label = "Disable Polymarket auto-claim"
		tag = "auto-claim-off"
	}
	return c.executeGaslessBatchContext(ctx, txns, label, tag)
}

// IsAutoClaimEnabled 只读查询 auto-claim 是否已开启：旧市场和 Exchange V3 市场的授权
// 都在才返回 true。走 eth_call，不发链上交易。要分开看用 GetAutoClaimStatus。
func (c *GaslessClient) IsAutoClaimEnabled() (bool, error) {
	return c.IsAutoClaimEnabledContext(context.Background())
}

func (c *GaslessClient) IsAutoClaimEnabledContext(ctx context.Context) (bool, error) {
	status, err := c.GetAutoClaimStatusContext(ctx)
	if err != nil {
		return false, err
	}
	return status.Enabled(), nil
}

// GetAutoClaimStatus 分别返回旧市场和 Exchange V3 市场的 auto-claim 授权状态。
func (c *GaslessClient) GetAutoClaimStatus() (AutoClaimStatus, error) {
	return c.GetAutoClaimStatusContext(context.Background())
}

func (c *GaslessClient) GetAutoClaimStatusContext(ctx context.Context) (AutoClaimStatus, error) {
	walletStr, err := c.GetPolyProxyAddress()
	if err != nil {
		return AutoClaimStatus{}, fmt.Errorf("GetPolyProxyAddress: %w", err)
	}
	owner := common.HexToAddress(string(walletStr))
	claimer := common.HexToAddress(internal.PolymarketAutoClaimer)

	var status AutoClaimStatus
	if status.Legacy, err = c.isApprovedForAll(ctx, autoClaimLegacyToken(), owner, claimer); err != nil {
		return AutoClaimStatus{}, fmt.Errorf("ConditionalTokens: %w", err)
	}
	if status.V3, err = c.isApprovedForAll(ctx, autoClaimV3Token(), owner, claimer); err != nil {
		return AutoClaimStatus{}, fmt.Errorf("PositionTokensV3: %w", err)
	}
	return status, nil
}

// packSetApprovalForAllWithFlag 复用 setApprovalForAllAB，把 approved 作为可变参数
// （gasless_approvals.go 里的 packSetApprovalForAll 硬编码 true，仅用于授权场景）。
func packSetApprovalForAllWithFlag(operator common.Address, approved bool) ([]byte, error) {
	return setApprovalForAllAB.Pack("setApprovalForAll", operator, approved)
}

// autoClaimTokensToChange 返回授权状态和目标状态不一致的头寸合约。
func autoClaimTokensToChange(status AutoClaimStatus, enabled bool) []common.Address {
	var tokens []common.Address
	if status.Legacy != enabled {
		tokens = append(tokens, autoClaimLegacyToken())
	}
	if status.V3 != enabled {
		tokens = append(tokens, autoClaimV3Token())
	}
	return tokens
}

// EnableAutoClaim 幂等地开启 auto-claim：先读链上状态，两个合约都已授权则直接返回
// (nil, nil)；否则只对缺授权的合约发 setApprovalForAll（一个 gasless batch）。
// 适合放进钱包初始化 / 用户首次进场的"确保 X 已就位"流程，重复调用零成本。
// 只有旧市场授权的老钱包调用一次，就会补上 Exchange V3 的授权。
func (c *GaslessClient) EnableAutoClaim() (*types.TransactionReceipt, error) {
	return c.EnableAutoClaimContext(context.Background())
}

func (c *GaslessClient) EnableAutoClaimContext(ctx context.Context) (*types.TransactionReceipt, error) {
	return c.ensureAutoClaim(ctx, true)
}

// DisableAutoClaim 幂等地关闭 auto-claim，与 EnableAutoClaim 对称。
// 两个合约都已关则直接返回 (nil, nil)。
func (c *GaslessClient) DisableAutoClaim() (*types.TransactionReceipt, error) {
	return c.DisableAutoClaimContext(context.Background())
}

func (c *GaslessClient) DisableAutoClaimContext(ctx context.Context) (*types.TransactionReceipt, error) {
	return c.ensureAutoClaim(ctx, false)
}

func (c *GaslessClient) ensureAutoClaim(ctx context.Context, enabled bool) (*types.TransactionReceipt, error) {
	status, err := c.GetAutoClaimStatusContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	tokens := autoClaimTokensToChange(status, enabled)
	if len(tokens) == 0 {
		return nil, nil
	}
	return c.setAutoClaimOn(ctx, tokens, enabled)
}
