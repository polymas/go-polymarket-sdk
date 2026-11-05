package types

import (
	"encoding/json"
	"reflect"
	"testing"
)

// v2 golden 来自 data-api.polymarket.com/v2 的 snake_case 响应。
func TestTradeOfficialJSONGolden(t *testing.T) {
	golden := []byte(`{
		"proxy_wallet":"0x38cc5cf506aff32b8e26c5d19c7b288561805c4f",
		"side":"SELL",
		"token_id":"4628019593646202999311148585905739123922459739376721340103915124537975508627",
		"condition_id":"0x9ae51adf340f442c2201fc186115cb6aff5a21019212d0717f81e5ee1635a631",
		"size":10,
		"price":0.999,
		"timestamp":1780392950,
		"title":"Chisinau: Hugo Grenier vs Luca Nardi",
		"slug":"atp-grenier-nardi-2026-05-25",
		"icon":"https://example.com/icon.jpg",
		"event_slug":"atp-grenier-nardi-2026-05-25",
		"outcome":"Luca Nardi",
		"outcome_index":1,
		"name":"ace.",
		"pseudonym":"Acidic-Loft",
		"bio":"bio",
		"profile_image":"https://example.com/profile.jpg",
		"profile_image_optimized":"https://example.com/profile-optimized.jpg",
		"transaction_hash":"0x77f44539b4ca38fac4cc022c3c5f835b004b7fa578a73fe9a6aa38aba32bd02c"
	}`)

	var trade Trade
	if err := json.Unmarshal(golden, &trade); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if trade.ProxyWallet == "" || trade.ConditionID == "" || trade.TokenID == "" ||
		trade.TransactionHash == "" || trade.Timestamp != 1780392950 || trade.Size != 10 || trade.Price != 0.999 {
		t.Fatalf("critical Trade fields were not decoded: %+v", trade)
	}
	if trade.Side != OrderSideSELL || trade.OutcomeIndex != 1 || trade.EventSlug == "" || trade.Pseudonym == "" {
		t.Fatalf("Trade metadata was not decoded: %+v", trade)
	}
	assertJSONEquivalent(t, golden, trade)
}

func TestActivityOfficialJSONGolden(t *testing.T) {
	golden := []byte(`{
		"proxy_wallet":"0x38cc5cf506aff32b8e26c5d19c7b288561805c4f",
		"timestamp":1780392950,
		"condition_id":"0x9ae51adf340f442c2201fc186115cb6aff5a21019212d0717f81e5ee1635a631",
		"type":"TRADE",
		"size":10,
		"usdc_size":9.98971,
		"transaction_hash":"0x77f44539b4ca38fac4cc022c3c5f835b004b7fa578a73fe9a6aa38aba32bd02c",
		"price":0.999,
		"token_id":"4628019593646202999311148585905739123922459739376721340103915124537975508627",
		"side":"SELL",
		"outcome_index":1,
		"title":"Chisinau: Hugo Grenier vs Luca Nardi",
		"slug":"atp-grenier-nardi-2026-05-25",
		"icon":"https://example.com/icon.jpg",
		"event_slug":"atp-grenier-nardi-2026-05-25",
		"outcome":"Luca Nardi",
		"name":"ace.",
		"pseudonym":"Acidic-Loft",
		"bio":"bio",
		"profile_image":"https://example.com/profile.jpg",
		"profile_image_optimized":"https://example.com/profile-optimized.jpg",
		"is_combo":true
	}`)

	var activity Activity
	if err := json.Unmarshal(golden, &activity); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if activity.ProxyWallet == "" || activity.ConditionID == "" || activity.TokenID == "" ||
		activity.TransactionHash == "" || activity.Timestamp != 1780392950 || activity.USDCSize != 9.98971 {
		t.Fatalf("critical Activity fields were not decoded: %+v", activity)
	}
	if activity.Type != ActivityTypeTrade || activity.Side != OrderSideSELL || !activity.IsCombo || activity.EventSlug == "" {
		t.Fatalf("Activity metadata was not decoded: %+v", activity)
	}
	assertJSONEquivalent(t, golden, activity)
}

// TestPositionV2JSONGolden 使用 2026-11-04 生产 /v2/positions 的真实一行。
func TestPositionV2JSONGolden(t *testing.T) {
	golden := []byte(`{"data":[{"proxy_wallet":"0x4e666a0c3c1a83d1d3b5db1be4e8f20d23f15475","token_id":"101884873019836917668545265936248636086114639057698906993940079624717592330987","condition_id":"0x18f3c31619d8b2e4147e8b8db26501a91df9b745bbcff6bc9955a610b0316c52","current_size":0.5,"avg_price":0.5,"entry_cost_usdc":0.25,"entry_fees_usdc":0.0,"total_cost_usdc":0.25,"current_price":1.0,"current_value":0.5,"total_size":0.5,"realized_pnl":0.0,"unrealized_pnl":0.25,"total_pnl":0.25,"percent_pnl":100.0,"percent_realized_pnl":100.0,"status":"REDEEMABLE","redeemable":true,"mergeable":true,"negative_risk":false,"archived":false,"title":"Bitcoin Up or Down - October 27, 2:30AM-2:45AM ET","slug":"btc-updown-15m-1793082600","icon":"https://example.com/btc.png","event_id":"1257672","event_slug":"btc-updown-15m-1793082600","outcome":"Down","outcome_index":1,"opposite_outcome":"Up","opposite_token_id":"80847341131177453351275534932486427085488378367540462039980961101360175453282","end_date":"2026-10-27","last_event_at":1793083580,"first_entry_at":1793078118,"name":"n","profile_image":"","verified":false}],"pagination":{"limit":2,"offset":0,"has_more":true,"next_cursor":"abc"}}`)
	var page PositionsPage
	if err := json.Unmarshal(golden, &page); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if len(page.Data) != 1 || page.Pagination.NextCursor != "abc" || !page.Pagination.HasMore || page.Pagination.Limit != 2 {
		t.Fatalf("page envelope = %+v", page.Pagination)
	}
	p := page.Data[0]
	if p.ProxyWallet == "" || p.TokenID == "" || p.ComplementaryTokenID == "" || p.ConditionID == "" ||
		p.Size != 0.5 || p.AvgPrice != 0.5 || p.CurrentPrice != 1 || p.CurrentValue != 0.5 ||
		p.InitialValue != 0.25 || p.GrossInitialValue != 0.25 || p.CashPnL != 0.25 || p.TotalPnL != 0.25 ||
		p.TotalBought != 0.5 || p.PercentPnL != 100 {
		t.Fatalf("Position numeric fields were not decoded: %+v", p)
	}
	if p.Status != PositionStatusRedeemable || !p.Redeemable || !p.Mergeable || p.OutcomeIndex != 1 ||
		p.ComplementaryOutcome != "Up" || p.EventID != "1257672" || p.EventSlug == "" ||
		p.LastEventAt != 1793083580 || p.FirstEntryAt != 1793078118 || p.EndDate.Format("2006-01-02") != "2026-10-27" {
		t.Fatalf("Position metadata was not decoded: %+v", p)
	}
}

func TestEndDateV2NoneSentinel(t *testing.T) {
	var d EndDate
	if err := json.Unmarshal([]byte(`"1970-01-01"`), &d); err != nil {
		t.Fatal(err)
	}
	if d.Year() != 2099 {
		t.Fatalf("1970-01-01 decoded as %v, want default far-future date", d.Time)
	}
}

func TestTradeAndActivityRejectInvalidTimestamp(t *testing.T) {
	tests := []struct {
		name string
		data string
		out  any
	}{
		{name: "trade string", data: `{"timestamp":"not-a-timestamp"}`, out: &Trade{}},
		{name: "trade fractional", data: `{"timestamp":1.5}`, out: &Trade{}},
		{name: "activity string", data: `{"timestamp":"1780392950"}`, out: &Activity{}},
		{name: "activity fractional", data: `{"timestamp":1.5}`, out: &Activity{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := json.Unmarshal([]byte(tc.data), tc.out); err == nil {
				t.Fatal("json.Unmarshal() error = nil")
			}
		})
	}
}

func TestActivityTypeValues(t *testing.T) {
	got := []ActivityType{
		ActivityTypeTrade,
		ActivityTypeSplit,
		ActivityTypeMerge,
		ActivityTypeRedeem,
		ActivityTypeReward,
		ActivityTypeConversion,
		ActivityTypeDeposit,
		ActivityTypeWithdrawal,
		ActivityTypeYield,
		ActivityTypeMakerRebate,
		ActivityTypeTakerRebate,
		ActivityTypeReferralReward,
		ActivityTypeMigration,
		ActivityTypeDirectionalSplit,
		ActivityTypeDirectionalMerge,
		ActivityTypeThresholdCompose,
		ActivityTypeThresholdDecompose,
		ActivityTypeTip,
	}
	want := []ActivityType{
		"TRADE", "SPLIT", "MERGE", "REDEEM", "REWARD", "CONVERSION",
		"DEPOSIT", "WITHDRAWAL", "YIELD", "MAKER_REBATE", "TAKER_REBATE", "REFERRAL_REWARD",
		"MIGRATION", "DIRECTIONAL_SPLIT", "DIRECTIONAL_MERGE", "THRESHOLD_COMPOSE", "THRESHOLD_DECOMPOSE", "TIP",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ActivityType values = %v, want %v", got, want)
	}
}

// TestValueResponseV2JSONGolden 使用 2026-11-05 生产 /v2/value 的真实响应。
func TestValueResponseV2JSONGolden(t *testing.T) {
	golden := []byte(`{"data":{"proxy_wallet":"0xf0318c32136c2db7fec88b84869aee6a1106c80c","value":406935.0001}}`)
	var env DataEnvelope[ValueResponse]
	if err := json.Unmarshal(golden, &env); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if env.Data.User == "" || env.Data.Value != 406935.0001 {
		t.Fatalf("ValueResponse = %+v", env.Data)
	}
	assertJSONEquivalent(t, golden, env)
}

func assertJSONEquivalent(t *testing.T, golden []byte, value any) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var want, got any
	if err := json.Unmarshal(golden, &want); err != nil {
		t.Fatalf("decode golden JSON: %v", err)
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatalf("decode re-encoded JSON: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("JSON round trip = %s, want %s", encoded, golden)
	}
}
