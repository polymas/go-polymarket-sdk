package relayer

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/polymas/go-polymarket-sdk/internal"
	"github.com/polymas/go-polymarket-sdk/types"
)

// Exchange V3 市场的 redeem。
//
// V3 头寸在 PositionTokensV3（ERC-1155）里，不在 ConditionalTokens 里，所以旧的
// CtfCollateralAdapter 路径对它没有用。V3 的入口是 Router：
//
//	Router.redeem(bytes31 conditionId, uint256 outcomeIndex, uint256 amount)
//
// Router 用 PositionTokensV3.unsafeTransferFrom 把调用者的头寸转给结算模块，模块按
// 结算结果把 pUSD 付给调用者。所以：
//   - 钱包要先 PositionTokensV3.setApprovalForAll(Router, true)；
//   - amount 是要赎回的头寸数量（6 位精度），超过余额会 revert，这里直接读链上余额；
//   - position id = condition id | outcomeIndex（最后一个字节）；
//   - 二元盘和 NegRisk 盘都走这个函数，Router 按 id 的第 0 字节找模块。
//
// 来源：Router 实现合约 0x58b53ef7…0df9 在 Sourcify 的已验证源码，
// 以及链上赎回交易 0xd10ed52a7ed9bcc84dd59e6ae1f1cae43600cda8de731fb24dfcee30224f0582。

// ErrNothingToRedeem 表示要赎回的 V3 头寸链上余额都是 0（例如已被 auto-claim 领走）。
var ErrNothingToRedeem = errors.New("nothing to redeem: all Exchange V3 positions have zero on-chain balance")

const redeemV3ABISource = `[
{"name":"redeem","type":"function","stateMutability":"nonpayable","inputs":[{"name":"conditionId","type":"bytes31"},{"name":"outcomeIndex","type":"uint256"},{"name":"amount","type":"uint256"}],"outputs":[]},
{"name":"balanceOf","type":"function","stateMutability":"view","inputs":[{"name":"account","type":"address"},{"name":"id","type":"uint256"}],"outputs":[{"type":"uint256"}]}
]`

var redeemV3ABI abi.ABI

func init() {
	parsed, err := abi.JSON(strings.NewReader(redeemV3ABISource))
	if err != nil {
		panic(fmt.Sprintf("parse redeemV3ABI: %v", err))
	}
	redeemV3ABI = parsed
}

func isV3Position(pos RedeemPositionInfo) bool {
	return types.IsExchangeV3ConditionID(string(pos.ConditionID))
}

// v3PositionID 返回 V3 头寸的 ERC-1155 token id：condition id 的最后一个字节换成 outcome 下标。
func v3PositionID(conditionID types.Keccak256, outcomeIndex int) *big.Int {
	cond := common.HexToHash(string(conditionID))
	cond[31] = byte(outcomeIndex)
	return new(big.Int).SetBytes(cond[:])
}

// encodeRedeemV3 编码 Router.redeem(bytes31,uint256,uint256)。
func encodeRedeemV3(conditionID types.Keccak256, outcomeIndex int, amount *big.Int) ([]byte, error) {
	cond := common.HexToHash(string(conditionID))
	if cond[31] != 0 {
		return nil, fmt.Errorf("V3 conditionID 最后一个字节必须是 0: %s", conditionID)
	}
	var cond31 [31]byte
	copy(cond31[:], cond[:31])
	return redeemV3ABI.Pack("redeem", cond31, big.NewInt(int64(outcomeIndex)), amount)
}

// redeemV3Item 是一笔待赎回的 V3 头寸和它的链上余额。
type redeemV3Item struct {
	pos     RedeemPositionInfo
	balance *big.Int
}

// buildRedeemV3Calls 生成 V3 赎回的 proxy 交易：缺 Router 授权时前置一笔
// setApprovalForAll，然后每个余额大于 0 的头寸一笔 Router.redeem（赎回全部余额）。
// 余额是 0 的头寸会跳过；全部跳过时返回空。
func buildRedeemV3Calls(items []redeemV3Item, routerApproved bool) ([]map[string]any, error) {
	router := common.HexToAddress(internal.PolygonRouterV3)
	positions := common.HexToAddress(internal.PolygonPositionTokensV3)

	var redeems []map[string]any
	for _, it := range items {
		if it.balance == nil || it.balance.Sign() <= 0 {
			continue
		}
		data, err := encodeRedeemV3(it.pos.ConditionID, it.pos.OutcomeIndex, it.balance)
		if err != nil {
			return nil, fmt.Errorf("encode V3 redeem %s: %w", it.pos.ConditionID, err)
		}
		redeems = append(redeems, callTxn(router, data))
	}
	if len(redeems) == 0 {
		return nil, nil
	}
	if routerApproved {
		return redeems, nil
	}
	apprData, err := packSetApprovalForAllWithFlag(router, true)
	if err != nil {
		return nil, fmt.Errorf("pack setApprovalForAll V3 Router: %w", err)
	}
	return append([]map[string]any{callTxn(positions, apprData)}, redeems...), nil
}

// buildRedeemV3Txns 读链上余额和 Router 授权，生成 V3 赎回交易。positions 为空时返回空。
func (c *GaslessClient) buildRedeemV3Txns(ctx context.Context, positions []RedeemPositionInfo) ([]map[string]any, error) {
	if len(positions) == 0 {
		return nil, nil
	}
	walletStr, err := c.GetPolyProxyAddress()
	if err != nil {
		return nil, fmt.Errorf("GetPolyProxyAddress: %w", err)
	}
	wallet := common.HexToAddress(string(walletStr))
	token := common.HexToAddress(internal.PolygonPositionTokensV3)

	items := make([]redeemV3Item, 0, len(positions))
	for _, pos := range positions {
		calldata, err := redeemV3ABI.Pack("balanceOf", wallet, v3PositionID(pos.ConditionID, pos.OutcomeIndex))
		if err != nil {
			return nil, fmt.Errorf("pack balanceOf: %w", err)
		}
		out, err := c.CallContractWithRetry(ctx, ethereum.CallMsg{To: &token, Data: calldata}, nil)
		if err != nil {
			return nil, fmt.Errorf("eth_call PositionTokensV3.balanceOf %s: %w", pos.ConditionID, err)
		}
		var balance *big.Int
		if err := redeemV3ABI.UnpackIntoInterface(&balance, "balanceOf", out); err != nil {
			return nil, fmt.Errorf("unpack balanceOf: %w", err)
		}
		items = append(items, redeemV3Item{pos: pos, balance: balance})
	}

	approved, err := c.isApprovedForAll(ctx, token, wallet, common.HexToAddress(internal.PolygonRouterV3))
	if err != nil {
		return nil, fmt.Errorf("PositionTokensV3 → V3 Router: %w", err)
	}
	return buildRedeemV3Calls(items, approved)
}
