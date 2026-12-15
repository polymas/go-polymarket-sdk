package websocket

import (
	"sync"

	"github.com/polymas/go-polymarket-sdk/types"
)

// SequenceAction 是 MarketSequencer 对一条行情消息的判断。
type SequenceAction int

const (
	// SequenceApply：把这条消息应用到本地订单簿。
	SequenceApply SequenceAction = iota
	// SequenceDrop：丢弃。原因是重复、过期，或者这个 token 正在等待新快照。
	SequenceDrop
	// SequenceResync：发现丢消息或发布端重启。调用方要对这个 token 先
	// unsubscribe 再 subscribe（或者重连），并丢弃它的消息直到新的 book 到达。
	// 返回 SequenceResync 之后，这个 token 的后续 price_change 都返回
	// SequenceDrop，直到 OnBook 收到新快照。
	SequenceResync
)

type sequenceCursor struct {
	epoch     string
	seq       int64
	hasBook   bool
	resyncing bool
}

// MarketSequencer 按官方的 epoch/seq 规则（NEX 引擎，2026-12-14）判断行情
// 消息是否连续。它只做判断，不保存订单簿。
//
// 用法：每个 book 事件调用 OnBook，每个 price_changes[] 元素按顺序调用
// OnPriceChange，按返回值处理。连接断开重连后调用 Reset。
//
// 规则来源：https://docs.polymarket.com/nex/market-feed-sequencing.md
type MarketSequencer struct {
	mu      sync.Mutex
	cursors map[types.TokenID]*sequenceCursor
}

func NewMarketSequencer() *MarketSequencer {
	return &MarketSequencer{cursors: make(map[types.TokenID]*sequenceCursor)}
}

// OnBook 处理一个完整快照。同一个 epoch 里序号更小的快照是过期的，丢弃；
// 其他情况都替换本地订单簿。没有 epoch 的快照（订阅后的缓存快照）把游标
// 设为"未编号"。
func (s *MarketSequencer) OnBook(event *MarketBookEvent) SequenceAction {
	if event == nil {
		return SequenceDrop
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cursor := s.cursor(event.TokenID)
	if cursor.hasBook && !cursor.resyncing && event.Epoch != "" &&
		event.Epoch == cursor.epoch && event.Seq < cursor.seq {
		return SequenceDrop
	}
	cursor.epoch, cursor.seq = event.Epoch, event.Seq
	if event.Epoch == "" {
		cursor.seq = 0
	}
	cursor.hasBook, cursor.resyncing = true, false
	return SequenceApply
}

// OnPriceChange 处理一个档位变化。
func (s *MarketSequencer) OnPriceChange(change MarketPriceChange) SequenceAction {
	s.mu.Lock()
	defer s.mu.Unlock()
	cursor := s.cursor(change.TokenID)
	if !cursor.hasBook || cursor.resyncing {
		return SequenceDrop
	}
	if change.Epoch == "" {
		// 未编号的变化只能接在未编号的游标后面（切换到 NEX 之前的消息）。
		if cursor.epoch == "" {
			return SequenceApply
		}
		cursor.resyncing = true
		return SequenceResync
	}
	if cursor.epoch == "" {
		// 缓存快照之后的第一个编号变化：直接采用它的位置。
		cursor.epoch, cursor.seq = change.Epoch, change.Seq
		return SequenceApply
	}
	if change.Epoch != cursor.epoch {
		cursor.resyncing = true
		return SequenceResync
	}
	switch {
	case change.Seq <= cursor.seq:
		return SequenceDrop
	case change.Seq == cursor.seq+1:
		cursor.seq = change.Seq
		return SequenceApply
	default:
		cursor.resyncing = true
		return SequenceResync
	}
}

// Reset 清空全部游标。重连之后调用：所有 token 都要等新的 book。
func (s *MarketSequencer) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cursors = make(map[types.TokenID]*sequenceCursor)
}

// Forget 清除一个 token 的游标。取消订阅之后调用。
func (s *MarketSequencer) Forget(token types.TokenID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cursors, token)
}

func (s *MarketSequencer) cursor(token types.TokenID) *sequenceCursor {
	cursor, ok := s.cursors[token]
	if !ok {
		cursor = &sequenceCursor{}
		s.cursors[token] = cursor
	}
	return cursor
}
