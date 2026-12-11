package types

import "testing"

func TestIsExchangeV3TokenID(t *testing.T) {
	cases := []struct {
		name    string
		tokenID string
		want    bool
	}{
		// 2026-12-03 线上 V3 二元盘（condition 0x011587ab…），两条腿 00 / 01
		{"v3 binary yes", "490352998012850723165914062901729828127796917189123497695224652063179800576", true},
		{"v3 binary no", "490352998012850723165914062901729828127796917189123497695224652063179800577", true},
		// V3 NegRisk 多选盘（condition 0x02ceb49e…0400）
		{"v3 negrisk", "1269842768690412046454872124618394387007840735453490096377221392509819683840", true},
		// 旧市场 keccak token id
		{"legacy 1", "21742633143463906290569050155826241533067272736897614950488156847949938836455", false},
		{"legacy 2", "71321045679252212594626385532706912750332728571942532289631379312455583992563", false},
		{"small test id", "1234", false},
		{"empty", "", false},
		{"not a number", "0x01abc", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsExchangeV3TokenID(tc.tokenID); got != tc.want {
				t.Fatalf("IsExchangeV3TokenID(%q) = %v, want %v", tc.tokenID, got, tc.want)
			}
		})
	}
}

func TestResolveExchangeVersion(t *testing.T) {
	const v3 = "490352998012850723165914062901729828127796917189123497695224652063179800576"
	const legacy = "21742633143463906290569050155826241533067272736897614950488156847949938836455"
	if got := ResolveExchangeVersion(v3, ExchangeVersionAuto); got != ExchangeVersionV3 {
		t.Fatalf("auto v3 = %d", got)
	}
	if got := ResolveExchangeVersion(legacy, ExchangeVersionAuto); got != ExchangeVersionV2 {
		t.Fatalf("auto legacy = %d", got)
	}
	if got := ResolveExchangeVersion(legacy, ExchangeVersionV3); got != ExchangeVersionV3 {
		t.Fatalf("explicit override = %d", got)
	}
}

func TestIsExchangeV3ConditionID(t *testing.T) {
	cases := map[string]bool{
		"0x0100b865610efc73e65ed32f3a1b13ba4a000000000000000000000000000000": true,  // 二元盘
		"0x0213ce540220db330d72c59298ba947c85000b00000000000000000000000800": true,  // NegRisk，conditionIndex=8
		"0x0100b865610efc73e65ed32f3a1b13ba4a000000000000000000000000000001": false, // 这是 position id
		"0xfe5cb66537c624405ea4fe26b6f5440353e74ceb5bb76c4a4814434e035f89f1": false, // 旧市场
		"0x0000000000000000000000000000000000000000000000000000000000000000": false,
		"0x01": false,
		"":     false,
	}
	for id, want := range cases {
		if got := IsExchangeV3ConditionID(id); got != want {
			t.Errorf("IsExchangeV3ConditionID(%q) = %v, want %v", id, got, want)
		}
	}
}
