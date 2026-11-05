package data

import (
	"strings"
	"testing"

	test "github.com/polymas/go-polymarket-sdk/internal/testutil"
	"github.com/polymas/go-polymarket-sdk/types"
)

func TestGetPositions(t *testing.T) {
	client := NewClient()
	config := test.LoadTestConfig()

	// 使用测试用户地址
	userAddr := test.GetTestUserAddress(config)

	// 基本功能测试：GetPositions 翻完所有 cursor 页
	t.Run("Basic", func(t *testing.T) {
		positions, err := client.GetPositions(userAddr)
		if err != nil {
			// 如果是服务器错误（502/504），可能是临时性问题，记录但不失败
			if strings.Contains(err.Error(), "502") || strings.Contains(err.Error(), "504") ||
				strings.Contains(err.Error(), "Bad Gateway") || strings.Contains(err.Error(), "Gateway Timeout") {
				t.Skipf("Skipping test: API server error (502/504), may be temporary: %v", err)
			}
			t.Fatalf("GetPositions failed: %v", err)
		}
		if positions == nil {
			t.Fatal("GetPositions returned nil")
		}
		for _, p := range positions {
			if p.TokenID == "" || p.ConditionID == "" || p.Status == "" {
				t.Fatalf("GetPositions returned incomplete v2 position: %+v", p)
			}
		}
		t.Logf("GetPositions returned %d positions", len(positions))
	})

	// 单页 + cursor 翻页
	t.Run("PageCursor", func(t *testing.T) {
		first, err := client.GetPositionsPage(userAddr, 1, "", WithPositionsStatus(types.PositionStatusOpen))
		if err != nil {
			t.Fatalf("GetPositionsPage failed: %v", err)
		}
		if len(first.Data) > 1 {
			t.Fatalf("Expected at most 1 position, got %d", len(first.Data))
		}
		if first.Pagination.NextCursor == "" {
			t.Skip("user has at most one open position")
		}
		second, err := client.GetPositionsPage(userAddr, 1, first.Pagination.NextCursor, WithPositionsStatus(types.PositionStatusOpen))
		if err != nil {
			t.Fatalf("GetPositionsPage page 2 failed: %v", err)
		}
		if len(second.Data) == 1 && second.Data[0].TokenID == first.Data[0].TokenID {
			t.Fatalf("page 2 repeated page 1 row %s", first.Data[0].TokenID)
		}
	})

	// 带条件ID过滤测试
	if config.TestConditionID != "" {
		t.Run("WithConditionID", func(t *testing.T) {
			positions, err := client.GetPositions(userAddr,
				WithPositionsConditionID(string(config.TestConditionID)),
			)
			if err != nil {
				t.Fatalf("GetPositions with conditionID failed: %v", err)
			}
			t.Logf("GetPositions with conditionID returned %d positions", len(positions))
		})
	}

	// 边界条件测试 - 空地址且无市场锚定
	t.Run("EmptyAddress", func(t *testing.T) {
		_, err := client.GetPositions(types.EthAddress(""))
		if err == nil {
			t.Error("Expected error for empty address")
		}
	})
}

func TestGetTrades(t *testing.T) {
	client := NewClient()

	// 基本功能测试
	t.Run("Basic", func(t *testing.T) {
		page, err := client.GetTrades(10, "")
		if err != nil {
			t.Fatalf("GetTrades failed: %v", err)
		}
		if len(page.Data) > 10 {
			t.Fatalf("Expected at most 10 trades, got %d", len(page.Data))
		}
		if len(page.Data) > 0 {
			trade := page.Data[0]
			if trade.ProxyWallet == "" || trade.ConditionID == "" || trade.TokenID == "" ||
				trade.Timestamp == 0 || trade.TransactionHash == "" {
				t.Fatalf("GetTrades returned incomplete v2 trade: %+v", trade)
			}
		}
		t.Logf("GetTrades returned %d trades, has_more=%v", len(page.Data), page.Pagination.HasMore)
	})

	// cursor 翻页
	t.Run("Cursor", func(t *testing.T) {
		first, err := client.GetTrades(5, "", WithTradesTakerOnly(true))
		if err != nil {
			t.Fatalf("GetTrades failed: %v", err)
		}
		if first.Pagination.NextCursor == "" {
			t.Fatal("global trade feed returned no next_cursor")
		}
		second, err := client.GetTrades(5, first.Pagination.NextCursor, WithTradesTakerOnly(true))
		if err != nil {
			t.Fatalf("GetTrades page 2 failed: %v", err)
		}
		if len(second.Data) == 0 {
			t.Fatal("GetTrades page 2 returned no rows")
		}
	})

	// limit 超过 1000 时 SDK 截断，不应收到 400
	t.Run("LimitClamp", func(t *testing.T) {
		page, err := client.GetTrades(5000, "")
		if err != nil {
			t.Fatalf("GetTrades with limit >1000 failed: %v", err)
		}
		if len(page.Data) > dataV2MaxLimit {
			t.Fatalf("got %d trades, want <= %d", len(page.Data), dataV2MaxLimit)
		}
	})

	t.Run("Filters", func(t *testing.T) {
		config := test.LoadTestConfig()
		v := 100.0
		page, err := client.GetTrades(10, "",
			WithTradesTakerOnly(true),
			WithTradesFilter("CASH", &v),
		)
		if err != nil {
			t.Fatalf("GetTrades with CASH filter failed: %v", err)
		}
		t.Logf("GetTrades with CASH filter returned %d trades", len(page.Data))
		if config.TestConditionID != "" {
			page, err = client.GetTrades(10, "", WithTradesConditionID(string(config.TestConditionID)))
			if err != nil {
				t.Fatalf("GetTrades with conditionID failed: %v", err)
			}
			t.Logf("GetTrades with conditionID returned %d trades", len(page.Data))
		}
	})
}

func TestGetActivity(t *testing.T) {
	client := NewClient()
	config := test.LoadTestConfig()

	// 使用测试用户地址
	userAddr := test.GetTestUserAddress(config)

	// 基本功能测试
	t.Run("Basic", func(t *testing.T) {
		page, err := client.GetActivity(userAddr, 10, "")
		if err != nil {
			t.Fatalf("GetActivity failed: %v", err)
		}
		t.Logf("GetActivity returned %d activities, has_more=%v", len(page.Data), page.Pagination.HasMore)
		if page.Pagination.NextCursor != "" {
			next, err := client.GetActivity(userAddr, 10, page.Pagination.NextCursor)
			if err != nil {
				t.Fatalf("GetActivity page 2 failed: %v", err)
			}
			t.Logf("GetActivity page 2 returned %d activities", len(next.Data))
		}
	})

	// 带选项测试
	t.Run("WithOptions", func(t *testing.T) {
		page, err := client.GetActivity(userAddr, 5, "",
			WithActivitySide(types.OrderSideBUY),
		)
		if err != nil {
			t.Fatalf("GetActivity with options failed: %v", err)
		}
		if len(page.Data) > 5 {
			t.Errorf("Expected at most 5 activities, got %d", len(page.Data))
		}
	})

	// 边界条件测试 - 空地址
	t.Run("EmptyAddress", func(t *testing.T) {
		_, err := client.GetActivity(types.EthAddress(""), 10, "")
		if err == nil {
			t.Error("Expected error for empty address")
		}
	})
}

func TestGetValue(t *testing.T) {
	client := NewClient()
	config := test.LoadTestConfig()

	// 使用测试用户地址
	userAddr := test.GetTestUserAddress(config)

	// 基本功能测试 - 不带条件ID
	t.Run("Basic", func(t *testing.T) {
		values, err := client.GetValue(userAddr, nil)
		if err != nil {
			t.Fatalf("GetValue failed: %v", err)
		}
		if values == nil {
			t.Fatal("GetValue returned nil")
		}
		t.Logf("GetValue returned: %+v", values)
	})

	// 带单个条件ID测试
	if config.TestConditionID != "" {
		t.Run("WithConditionID", func(t *testing.T) {
			values, err := client.GetValue(userAddr, string(config.TestConditionID))
			if err != nil {
				t.Fatalf("GetValue with conditionID failed: %v", err)
			}
			if values == nil {
				t.Fatal("GetValue returned nil")
			}
			t.Logf("GetValue with conditionID returned: %+v", values)
		})

		// 带多个条件ID测试
		t.Run("WithMultipleConditionIDs", func(t *testing.T) {
			conditionIDs := []string{string(config.TestConditionID)}
			values, err := client.GetValue(userAddr, conditionIDs)
			if err != nil {
				t.Fatalf("GetValue with multiple conditionIDs failed: %v", err)
			}
			if values == nil {
				t.Fatal("GetValue returned nil")
			}
			t.Logf("GetValue with multiple conditionIDs returned: %+v", values)
		})
	}

	// 边界条件测试 - 空地址
	t.Run("EmptyAddress", func(t *testing.T) {
		_, err := client.GetValue(types.EthAddress(""), nil)
		if err == nil {
			t.Error("Expected error for empty address")
		}
	})

	// 测试大量conditionID
	if config.TestConditionID != "" {
		t.Run("LargeConditionIDs", func(t *testing.T) {
			conditionIDs := make([]string, 50)
			for i := 0; i < 50; i++ {
				conditionIDs[i] = string(config.TestConditionID)
			}
			values, err := client.GetValue(userAddr, conditionIDs)
			if err != nil {
				t.Logf("GetValue with large conditionIDs returned error: %v", err)
			} else if values != nil {
				t.Logf("GetValue with large conditionIDs succeeded")
			}
		})
	}

	// 测试部分conditionID无效的情况
	t.Run("PartialInvalidConditionIDs", func(t *testing.T) {
		conditionIDs := []string{
			"invalid-condition-id-1",
			"invalid-condition-id-2",
		}
		values, err := client.GetValue(userAddr, conditionIDs)
		if err != nil {
			t.Logf("GetValue with partial invalid conditionIDs returned error: %v", err)
		} else if values != nil {
			t.Logf("GetValue with partial invalid conditionIDs succeeded")
		}
	})
}
