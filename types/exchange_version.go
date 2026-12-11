package types

import (
	"math/big"
	"strings"
)

// ExchangeVersion 表示订单签名使用的 CTF Exchange 合约版本。
type ExchangeVersion uint8

const (
	// ExchangeVersionAuto 按 TokenID 自动识别（默认）。
	ExchangeVersionAuto ExchangeVersion = 0
	// ExchangeVersionV2 是 V2 Exchange / V2 NegRisk Exchange（EIP-712 域 version "2"）。
	ExchangeVersionV2 ExchangeVersion = 2
	// ExchangeVersionV3 是 Exchange V3（EIP-712 域 version "3"），用于 position_id 市场。
	// 普通盘与 NegRisk 盘共用一个 V3 合约。
	ExchangeVersionV3 ExchangeVersion = 3
)

// IsExchangeV3TokenID 判断 tokenID（十进制字符串）是否为 Exchange V3 市场的
// position_id。
//
// 2026-12-03 上线的 V3 市场（gamma/clob 的 version="v2"）不再用 keccak 派生 token id。
// position_id 是一个结构化的 32 字节值：
//
//	byte 0      : 类型标记，非零（目前 0x01 = 二元盘，0x02 = NegRisk 多选盘）
//	byte 1..16  : 市场标识
//	byte 19..29 : 全零
//	byte 31     : outcome 下标（00 / 01）
//
// 旧市场的 token id 是 keccak 输出，11 个字节连续为零的概率约 2^-88。
// 用 2026-12-03 的 600 个线上 token 验证：186 个 V3 全部识别，414 个旧 token 无误判。
func IsExchangeV3TokenID(tokenID string) bool {
	tokenID = strings.TrimSpace(tokenID)
	if len(tokenID) < 70 { // V3 position_id 第 0 字节非零，十进制至少 75 位
		return false
	}
	n, ok := new(big.Int).SetString(tokenID, 10)
	if !ok || n.Sign() <= 0 || n.BitLen() > 256 {
		return false
	}
	var b [32]byte
	n.FillBytes(b[:])
	if b[0] == 0 {
		return false
	}
	for _, x := range b[19:30] {
		if x != 0 {
			return false
		}
	}
	return true
}

// IsExchangeV3ConditionID 判断 conditionID（0x 开头的 32 字节十六进制）是否为
// Exchange V3 市场的结构化 condition id。
//
// V3 的 condition id 就是 position_id 把最后一个字节（outcome 下标）清零：
// 第 0 字节是模块标记（非零），第 19..29 字节全零，第 31 字节是 0。
// 旧市场的 condition id 是 keccak 输出，不会满足这个结构。
func IsExchangeV3ConditionID(conditionID string) bool {
	h := strings.TrimPrefix(strings.TrimSpace(conditionID), "0x")
	if len(h) != 64 {
		return false
	}
	n, ok := new(big.Int).SetString(h, 16)
	if !ok {
		return false
	}
	var b [32]byte
	n.FillBytes(b[:])
	if b[0] == 0 || b[31] != 0 {
		return false
	}
	for _, x := range b[19:30] {
		if x != 0 {
			return false
		}
	}
	return true
}

// ResolveExchangeVersion 返回 tokenID 实际使用的 Exchange 版本。
// v 非 Auto 时原样返回；Auto 时按 IsExchangeV3TokenID 识别。
func ResolveExchangeVersion(tokenID string, v ExchangeVersion) ExchangeVersion {
	if v != ExchangeVersionAuto {
		return v
	}
	if IsExchangeV3TokenID(tokenID) {
		return ExchangeVersionV3
	}
	return ExchangeVersionV2
}
