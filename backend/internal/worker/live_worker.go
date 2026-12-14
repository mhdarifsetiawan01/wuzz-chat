package worker

import (
	"context"
	"sync"
	"time"
)

// LiveTicker dipenuhi oleh live.Service.ProcessLifecycleTick.
type LiveTicker interface {
	ProcessLifecycleTick(ctx context.Context)
}

// LiveLifecycleWorker menjalankan pemeriksaan berkala untuk sesi Live Streaming:
// auto-pause saat Host terputus melampaui grace period, batas durasi aktif, dan retensi sesi paused.
type LiveLifecycleWorker struct {
	ticker   LiveTicker
	interval time.Duration

	stopCh  chan struct{}
	wg      sync.WaitGroup
	mu      sync.Mutex
	running bool
}

func NewLiveLifecycleWorker(ticker LiveTicker, interval time.Duration) *LiveLifecycleWorker {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	return &LiveLifecycleWorker{
		ticker:   ticker,
		interval: interval,
		stopCh:   make(chan struct{}),
	}
}

func (w *LiveLifecycleWorker) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	w.ticker.ProcessLifecycleTick(ctx)
}

func (w *LiveLifecycleWorker) Start() {
	if w == nil || w.ticker == nil {
		return
	}
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.wg.Add(1)
	w.mu.Unlock()

	go func() {
		defer w.wg.Done()
		w.tick()
		t := time.NewTicker(w.interval)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				w.tick()
			case <-w.stopCh:
				return
			}
		}
	}()
}

func (w *LiveLifecycleWorker) Stop() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	close(w.stopCh)
	w.mu.Unlock()
	w.wg.Wait()
}
