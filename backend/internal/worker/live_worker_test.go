package worker_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/worker"
)

type stubLiveTicker struct {
	calls atomic.Int32
}

func (s *stubLiveTicker) ProcessLifecycleTick(_ context.Context) {
	s.calls.Add(1)
}

func TestLiveLifecycleWorker_StartTickAndGracefulStop(t *testing.T) {
	stub := &stubLiveTicker{}
	w := worker.NewLiveLifecycleWorker(stub, 15*time.Millisecond)
	w.Start()
	w.Start() // idempoten

	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) && stub.calls.Load() < 2 {
		time.Sleep(10 * time.Millisecond)
	}
	w.Stop()
	w.Stop() // idempoten

	if stub.calls.Load() < 2 {
		t.Fatalf("worker harus mengeksekusi minimal 2 tick, got %d", stub.calls.Load())
	}
}
