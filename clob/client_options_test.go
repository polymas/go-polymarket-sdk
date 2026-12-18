package clob

import "testing"

func TestWithV2CompatibilityOptionIsNoOp(t *testing.T) {
	base := &baseClient{baseURL: "sentinel"}
	WithV2()(base)
	if base.baseURL != "sentinel" {
		t.Fatal("WithV2 compatibility option unexpectedly changed client configuration")
	}
}

func TestWithHostOverridesBaseURL(t *testing.T) {
	base := &baseClient{baseURL: "https://clob.polymarket.com"}
	WithHost(" https://nex-gateway.example/ ")(base)
	if base.baseURL != "https://nex-gateway.example" {
		t.Fatalf("baseURL = %q", base.baseURL)
	}
	WithHost("")(base)
	if base.baseURL != "https://nex-gateway.example" {
		t.Fatalf("empty host changed baseURL to %q", base.baseURL)
	}
}
