package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// EscrowExpirer memproses satu batch escrow yang telah melewati batas waktu tunggu persetujuan admin.
type EscrowExpirer interface {
	ExpireEscrowsBatch(ctx context.Context, limit int) ([]store.ExpiredEscrowNotice, error)
}

// EscrowExpiryWorker mengembalikan Star dari escrow kadaluwarsa secara berkala (bawaan 15 menit, batch 20).
type EscrowExpiryWorker struct {
	expirer   EscrowExpirer
	interval  time.Duration
	batchSize int
	onExpired func(n store.ExpiredEscrowNotice)

	stopCh  chan struct{}
	wg      sync.WaitGroup
	mu      sync.Mutex
	running bool
}

// NewEscrowExpiryWorker membuat worker auto-expire escrow; interval bawaan 15 menit.
func NewEscrowExpiryWorker(expirer EscrowExpirer, interval time.Duration, onExpired func(store.ExpiredEscrowNotice)) *EscrowExpiryWorker {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	return &EscrowExpiryWorker{
		expirer:   expirer,
		interval:  interval,
		batchSize: 20,
		onExpired: onExpired,
		stopCh:    make(chan struct{}),
	}
}

func (w *EscrowExpiryWorker) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	notices, err := w.expirer.ExpireEscrowsBatch(ctx, w.batchSize)
	if err != nil {
		log.Printf("⚠️ [EscrowExpiry] gagal memproses escrow kadaluwarsa: %v", err)
		return
	}
	if len(notices) > 0 {
		log.Printf("⭐ [EscrowExpiry] %d escrow kadaluwarsa dikembalikan otomatis ke pembeli", len(notices))
	}
	if w.onExpired != nil {
		for _, n := range notices {
			w.onExpired(n)
		}
	}
}

// Start memulai worker di background (aman dipanggil pada nil atau berulang kali).
func (w *EscrowExpiryWorker) Start() {
	if w == nil || w.expirer == nil {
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

// Stop menghentikan worker secara bersih.
func (w *EscrowExpiryWorker) Stop() {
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
