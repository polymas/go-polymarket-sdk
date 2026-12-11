// v3-claim-test：实盘验证 Exchange V3 仓位的两条赎回路径。
//
// 默认只读，不发交易。打印钱包地址、auto-claim 授权状态和 V3 已赢仓位。
//
//	PK=0x... WALLET=0x...                          go run ./cmd/diagnostics/v3-claim-test   # 只读
//	PK=0x... WALLET=0x... EXEC=autoclaim           go run ./cmd/diagnostics/v3-claim-test   # 补 auto-claim 授权
//	PK=0x... WALLET=0x... EXEC=redeem COND=0x...   go run ./cmd/diagnostics/v3-claim-test   # 手动赎回一笔
//
// 环境变量：
//   - PK：EOA 私钥（必填）
//   - WALLET：预期的钱包地址。和派生地址不一致就退出，防止对错钱包发交易
//   - SIGTYPE：签名类型（1=Proxy, 2=Safe, 3=CWIA），默认 2
//   - RPC：逗号分隔的 RPC 列表
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/polymas/go-polymarket-sdk/types"
	"github.com/polymas/go-polymarket-sdk/web3/relayer"
)

type position struct {
	TokenID     string  `json:"token_id"`
	ConditionID string  `json:"condition_id"`
	Size        float64 `json:"current_size"`
	Status      string  `json:"status"`
	Title       string  `json:"title"`
}

func main() {
	pk := strings.TrimSpace(os.Getenv("PK"))
	if pk == "" {
		log.Fatal("env PK is required")
	}
	sigType := 2
	if s := strings.TrimSpace(os.Getenv("SIGTYPE")); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			log.Fatalf("bad SIGTYPE: %v", err)
		}
		sigType = n
	}
	rpcs := []string{"https://rpc-mainnet.matic.quiknode.pro"}
	if s := strings.TrimSpace(os.Getenv("RPC")); s != "" {
		rpcs = strings.Split(s, ",")
	}

	c, err := relayer.NewGaslessClient(pk, types.SignatureType(sigType), types.Polygon, nil, rpcs...)
	if err != nil {
		log.Fatalf("NewGaslessClient: %v", err)
	}
	addr, err := c.GetPolyProxyAddress()
	if err != nil {
		log.Fatalf("GetPolyProxyAddress: %v", err)
	}
	wallet := string(addr)
	fmt.Printf("wallet (sigType %d): %s\n", sigType, wallet)
	if want := strings.TrimSpace(os.Getenv("WALLET")); want != "" && !strings.EqualFold(want, wallet) {
		log.Fatalf("派生的钱包地址和 WALLET=%s 不一致，退出", want)
	}

	status, err := c.GetAutoClaimStatus()
	if err != nil {
		log.Fatalf("GetAutoClaimStatus: %v", err)
	}
	fmt.Printf("auto-claim 授权: 旧市场=%v V3=%v\n", status.Legacy, status.V3)

	positions, err := fetchV3Redeemable(wallet)
	if err != nil {
		log.Fatalf("fetch positions: %v", err)
	}
	fmt.Printf("V3 已赢没有赎回的仓位: %d 笔\n", len(positions))
	for _, p := range positions {
		fmt.Printf("  %s size=%v %s\n", p.ConditionID, p.Size, p.Title)
	}

	switch strings.TrimSpace(os.Getenv("EXEC")) {
	case "":
		fmt.Println("只读模式。EXEC=autoclaim 或 EXEC=redeem COND=<conditionId> 才发交易。")
	case "autoclaim":
		start := time.Now()
		receipt, err := c.EnableAutoClaim()
		report("EnableAutoClaim", receipt, err, start)
	case "redeem":
		cond := strings.ToLower(strings.TrimSpace(os.Getenv("COND")))
		var picked *position
		for i := range positions {
			if strings.ToLower(positions[i].ConditionID) == cond {
				picked = &positions[i]
			}
		}
		if picked == nil {
			log.Fatalf("COND=%s 不在 V3 已赢仓位里", cond)
		}
		// position id 的最后一个字节是 outcome 下标（0 / 1）。
		tokenID, ok := new(big.Int).SetString(picked.TokenID, 10)
		if !ok {
			log.Fatalf("bad token_id %q", picked.TokenID)
		}
		outcomeIndex := int(new(big.Int).And(tokenID, big.NewInt(0xff)).Int64())
		info := relayer.RedeemPositionInfo{
			ConditionID:  types.Keccak256(picked.ConditionID),
			OutcomeIndex: outcomeIndex,
			Size:         picked.Size,
		}
		fmt.Printf("RedeemPositions(%+v)\n", info)
		start := time.Now()
		receipt, err := c.RedeemPositions([]relayer.RedeemPositionInfo{info})
		report("RedeemPositions", receipt, err, start)
	default:
		log.Fatal("EXEC 只能是 autoclaim 或 redeem")
	}
}

func report(name string, receipt *types.TransactionReceipt, err error, start time.Time) {
	elapsed := time.Since(start).Round(time.Millisecond)
	switch {
	case errors.Is(err, relayer.ErrNothingToRedeem):
		fmt.Printf("%s: 链上余额是 0，没有可赎回的（%v）\n", name, elapsed)
	case err != nil:
		fmt.Printf("%s 失败（%v）: %v\n", name, elapsed, err)
	case receipt == nil:
		fmt.Printf("%s: 状态已经满足，没有发交易（%v）\n", name, elapsed)
	default:
		fmt.Printf("%s 成功（%v）: tx=%s block=%d status=%d\n", name, elapsed, receipt.TxHash, receipt.BlockNumber, receipt.Status)
	}
}

func fetchV3Redeemable(wallet string) ([]position, error) {
	resp, err := http.Get("https://data-api.polymarket.com/v2/positions?limit=100&user=" + wallet)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("data-api status %d", resp.StatusCode)
	}
	var all []position
	if err := json.NewDecoder(resp.Body).Decode(&all); err != nil {
		return nil, err
	}
	var out []position
	for _, p := range all {
		if p.Status == "REDEEMABLE" && types.IsExchangeV3ConditionID(p.ConditionID) {
			out = append(out, p)
		}
	}
	return out, nil
}
