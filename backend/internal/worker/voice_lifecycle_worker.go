package worker

import (
	"context"
	"sync"
	"time"
)

// VoiceTicker dipenuhi oleh voice.Service.TickLifecycle.
type VoiceTicker interface {
	TickLifecycle(ctx context.Context)
}

// VoiceLifecycleWorker menjalankan pemeriksaan berkala untuk ruang obrolan suara:
// batas durasi aktif (scheduled_end_at) dan grace period ruangan kosong (empty_since).
type VoiceLifecycleWorker struct {
	ticker   VoiceTicker
	interval time.Duration

	stopCh  chan struct{}
	wg      sync.WaitGroup
	mu      sync.Mutex
	running bool
}

func NewVoiceLifecycleWorker(ticker VoiceTicker, interval time.Duration) *VoiceLifecycleWorker {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	return &VoiceLifecycleWorker{
		ticker:   ticker,
		interval: interval,
		stopCh:   make(chan struct{}),
	}
}

func (w *VoiceLifecycleWorker) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	w.ticker.TickLifecycle(ctx)
}

func (w *VoiceLifecycleWorker) Start() {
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

func (w *VoiceLifecycleWorker) Stop() {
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
