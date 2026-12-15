package errors

import (
	"fmt"
	"testing"
	"time"
)

func TestTradingRestrictionOf(t *testing.T) {
	postOnly := &APIError{Status: 503, ErrorCode: "post_only_mode",
		Message:     "post-only mode: only post-only orders and cancels are allowed",
		RawResponse: `{"error":"post-only mode: only post-only orders and cancels are allowed","code":"post_only_mode","retry_after_seconds":79}`}
	info, ok := TradingRestrictionOf(fmt.Errorf("wrapped: %w", postOnly))
	if !ok || info.Restriction != TradingRestrictionPostOnly || info.RetryAfter != 79*time.Second {
		t.Fatalf("post-only = %+v ok=%v", info, ok)
	}
	info, ok = TradingRestrictionOf(&APIError{Status: 425, RetryAfter: 3 * time.Second})
	if !ok || info.Restriction != TradingRestrictionRestarting || info.RetryAfter != 3*time.Second {
		t.Fatalf("restarting = %+v ok=%v", info, ok)
	}
	info, ok = TradingRestrictionOf(&APIError{Status: 503, Message: "trading is disabled"})
	if !ok || info.Restriction != TradingRestrictionDisabled {
		t.Fatalf("disabled = %+v ok=%v", info, ok)
	}
	if _, ok := TradingRestrictionOf(&APIError{Status: 503, Message: "upstream connect error"}); ok {
		t.Fatal("a generic 503 must stay ambiguous")
	}
	if _, ok := TradingRestrictionOf(fmt.Errorf("plain")); ok {
		t.Fatal("non-API errors are not restrictions")
	}
}

func TestClassifyOrderReject(t *testing.T) {
	cases := map[string]OrderRejectReason{
		"": OrderRejectNone,
		"not enough balance / allowance: the balance is not enough -> balance: 1, required amount: 2": OrderRejectInsufficientBalance,
		"not enough balance / allowance":                        OrderRejectInsufficientBalance,
		"account is frozen":                                     OrderRejectAccountFrozen,
		"Account is paused":                                     OrderRejectAccountPaused,
		"account is not registered":                             OrderRejectAccountUnregistered,
		"open order limit reached":                              OrderRejectOpenOrderLimit,
		"order exceeded the matching work limit":                OrderRejectMatchingWorkLimit,
		"order expired while held for the market's taker delay": OrderRejectHeldExpired,
		"order failed risk checks when released":                OrderRejectHeldRiskCheck,
		"market was cleared while the order was held":           OrderRejectHeldMarketCleared,
		"could not process order":                               OrderRejectCouldNotProcess,
		"invalid tick size":                                     OrderRejectOther,
	}
	for message, want := range cases {
		if got := ClassifyOrderReject(message); got != want {
			t.Fatalf("ClassifyOrderReject(%q) = %q, want %q", message, got, want)
		}
	}
	if !OrderRejectAccountPaused.IsAccountBlocked() || OrderRejectInsufficientBalance.IsAccountBlocked() {
		t.Fatal("IsAccountBlocked classification is wrong")
	}
}
