package worker

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type stubEscrowExpirer struct {
	calls atomic.Int32
}

func (s *stubEscrowExpirer) ExpireEscrowsBatch(ctx context.Context, limit int) ([]store.ExpiredEscrowNotice, error) {
	if s.calls.Add(1) == 1 {
		return []store.ExpiredEscrowNotice{{EscrowID: "esc_1", GroupID: "grp_1", GroupTitle: "Grup VIP", BuyerID: "u_1", Stars: 50}}, nil
	}
	return nil, nil
}

func TestEscrowExpiryWorker_StartTickAndStop(t *testing.T) {
	exp := &stubEscrowExpirer{}
	var notified atomic.Int32
	w := NewEscrowExpiryWorker(exp, 20*time.Millisecond, func(n store.ExpiredEscrowNotice) {
		if n.EscrowID == "esc_1" && n.Stars == 50 {
			notified.Add(1)
		}
	})
	w.Start()
	w.Start() // idempoten
	time.Sleep(50 * time.Millisecond)
	w.Stop()
	w.Stop() // idempoten

	if exp.calls.Load() < 1 {
		t.Fatalf("worker harus berjalan minimal 1x, got %d", exp.calls.Load())
	}
	if notified.Load() != 1 {
		t.Fatalf("callback onExpired harus dipanggil tepat 1x, got %d", notified.Load())
	}
}
