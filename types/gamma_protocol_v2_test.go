package types

import (
	"encoding/json"
	"testing"
)

// 字段取自 2026-12-15 生产环境的一个 Protocol V2 市场。
func TestGammaMarketDecodesProtocolV2Fields(t *testing.T) {
	raw := `{"id":"7833443","version":"v2",
		"positionIds":["730975828775103896638734345820327187014120958665577111634895810390803873792","730975828775103896638734345820327187014120958665577111634895810390803873793"],
		"clobTokenIds":"[\"730975828775103896638734345820327187014120958665577111634895810390803873792\", \"730975828775103896638734345820327187014120958665577111634895810390803873793\"]",
		"outcomes":"[\"Up\", \"Down\"]","resolutionStatus":"active","umaResolutionStatuses":"[]",
		"resolutionMechanism":"oracle","feeType":"crypto_fees_v2","feesEnabled":true,
		"feeSchedule":{"exponent":1,"rate":0.01,"takerOnly":true,"rebateRate":0.2},"takerBaseFee":1000}`
	var market GammaMarket
	if err := json.Unmarshal([]byte(raw), &market); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !market.IsProtocolV2() || market.ResolutionStatus != "active" || market.IsResolved() {
		t.Fatalf("version/resolution = %q/%q", market.Version, market.ResolutionStatus)
	}
	ids := market.AssetIDs()
	if len(ids) != 2 || ids[0] != market.TokenIDs[0] || len(market.PositionIDs) != 2 {
		t.Fatalf("asset ids = %v, token ids = %v", ids, market.TokenIDs)
	}
	if !IsExchangeV3TokenID(ids[0]) {
		t.Fatalf("position id %s was not recognised as an Exchange V3 token", ids[0])
	}
	if market.FeeSchedule == nil || market.FeeSchedule.Rate != 0.01 || !market.FeeSchedule.TakerOnly {
		t.Fatalf("fee schedule = %+v", market.FeeSchedule)
	}
}

func TestGammaMarketV1KeepsUMAFields(t *testing.T) {
	var market GammaMarket
	if err := json.Unmarshal([]byte(`{"id":"1","version":"v1","clobTokenIds":"[\"11\",\"22\"]","umaResolutionStatus":"resolved"}`), &market); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if market.IsProtocolV2() || !market.IsResolved() || len(market.AssetIDs()) != 2 {
		t.Fatalf("market = %+v", market)
	}
}
