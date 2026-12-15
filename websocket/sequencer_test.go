package websocket

import (
	"encoding/json"
	"testing"

	"github.com/polymas/go-polymarket-sdk/types"
)

func seqToken(t *testing.T) types.TokenID {
	t.Helper()
	token, err := types.ParseTokenID("123456789")
	if err != nil {
		t.Fatalf("ParseTokenID: %v", err)
	}
	return token
}

func TestMarketSequencerFollowsOfficialRules(t *testing.T) {
	token := seqToken(t)
	s := NewMarketSequencer()
	change := func(epoch string, seq int64) MarketPriceChange {
		return MarketPriceChange{TokenID: token, Epoch: epoch, Seq: seq}
	}

	if got := s.OnPriceChange(change("e1", 1)); got != SequenceDrop {
		t.Fatalf("change before any book = %v, want drop", got)
	}
	// 缓存快照没有 epoch；之后第一个编号变化直接采用。
	if got := s.OnBook(&MarketBookEvent{TokenID: token}); got != SequenceApply {
		t.Fatalf("unsequenced book = %v, want apply", got)
	}
	if got := s.OnPriceChange(change("e1", 7)); got != SequenceApply {
		t.Fatalf("first sequenced change = %v, want apply", got)
	}
	if got := s.OnPriceChange(change("e1", 7)); got != SequenceDrop {
		t.Fatalf("duplicate = %v, want drop", got)
	}
	if got := s.OnPriceChange(change("e1", 8)); got != SequenceApply {
		t.Fatalf("next = %v, want apply", got)
	}
	if got := s.OnBook(&MarketBookEvent{TokenID: token, Epoch: "e1", Seq: 5}); got != SequenceDrop {
		t.Fatalf("stale book = %v, want drop", got)
	}
	if got := s.OnPriceChange(change("e1", 10)); got != SequenceResync {
		t.Fatalf("gap = %v, want resync", got)
	}
	if got := s.OnPriceChange(change("e1", 11)); got != SequenceDrop {
		t.Fatalf("change while resyncing = %v, want drop", got)
	}
	if got := s.OnBook(&MarketBookEvent{TokenID: token, Epoch: "e1", Seq: 12}); got != SequenceApply {
		t.Fatalf("book after resync = %v, want apply", got)
	}
	if got := s.OnPriceChange(change("e2", 1)); got != SequenceResync {
		t.Fatalf("new epoch = %v, want resync", got)
	}
	s.Reset()
	if got := s.OnPriceChange(change("e2", 2)); got != SequenceDrop {
		t.Fatalf("change after reset = %v, want drop", got)
	}
}

func TestMarketEventsDecodeEpochAndSeq(t *testing.T) {
	var book MarketBookEvent
	if err := json.Unmarshal([]byte(`{"event_type":"book","asset_id":"123456789","hash":"","epoch":"u-1","seq":42,"bids":[],"asks":[]}`), &book); err != nil {
		t.Fatalf("decode book: %v", err)
	}
	if book.Epoch != "u-1" || book.Seq != 42 || book.Hash != "" {
		t.Fatalf("book = %+v", book)
	}
	var change MarketPriceChangeEvent
	if err := json.Unmarshal([]byte(`{"event_type":"price_change","price_changes":[{"asset_id":"123456789","price":"0.5","size":"2.005","side":"BUY","epoch":"u-1","seq":43}]}`), &change); err != nil {
		t.Fatalf("decode price_change: %v", err)
	}
	if len(change.PriceChanges) != 1 || change.PriceChanges[0].Seq != 43 || change.PriceChanges[0].Size != "2.005" {
		t.Fatalf("change = %+v", change)
	}
}
