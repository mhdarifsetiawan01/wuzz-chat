package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// VerificationLifecycleStore menyediakan operasi periodik kedaluwarsa & pengingat H-3 verifikasi akun.
type VerificationLifecycleStore interface {
	ExpireOverdueVerificationsBatch(ctx context.Context, limit int) ([]string, error)
	ExpireOverdueApplicationsBatch(ctx context.Context, starStore *store.StarStore, limit int) ([]store.ExpiredVerifAppNotice, error)
	FindH3ReminderCandidates(ctx context.Context, limit int) ([]store.VerifReminderTarget, error)
	MarkH3ReminderSent(ctx context.Context, userID string) error
}

// VerificationWorkerHooks menyediakan callback non-blocking untuk sinkronisasi Hub WS dan push FCM.
type VerificationWorkerHooks struct {
	OnVerificationExpired func(ctx context.Context, userID string)
	OnApplicationExpired  func(ctx context.Context, notice store.ExpiredVerifAppNotice)
	OnH3Reminder          func(ctx context.Context, target store.VerifReminderTarget) error
}

// VerificationWorker menjalankan tugas berkala verifikasi akun (bawaan tiap 15 menit, maks 50 baris/siklus):
//  1. Menonaktifkan lencana berbatas waktu yang melewati verified_until (+ sinkron hub).
//  2. Mengembalikan escrow Star dari pengajuan yang melewati review_expiry_days.
//  3. Mengirim pengingat H-3 tepat satu kali per periode (reminder_h3_sent_at).
type VerificationWorker struct {
	verifStore VerificationLifecycleStore
	starStore  *store.StarStore
	interval   time.Duration
	batchSize  int
	hooks      VerificationWorkerHooks

	stopCh  chan struct{}
	wg      sync.WaitGroup
	mu      sync.Mutex
	running bool
}

// NewVerificationWorker membuat worker verifikasi akun dengan interval bawaan 15 menit dan batch maks 50.
func NewVerificationWorker(verifStore VerificationLifecycleStore, starStore *store.StarStore, interval time.Duration, hooks VerificationWorkerHooks) *VerificationWorker {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	return &VerificationWorker{
		verifStore: verifStore,
		starStore:  starStore,
		interval:   interval,
		batchSize:  50,
		hooks:      hooks,
		stopCh:     make(chan struct{}),
	}
}

// VerificationRunSummary merangkum jumlah item yang diproses pada 1 siklus RunOnce.
type VerificationRunSummary struct {
	ExpiredVerifications int
	ExpiredApplications  int
	RemindersSent        int
}

// RunOnce mengeksekusi satu siklus penuh (dipanggil periodik oleh worker maupun langsung di unit test).
func (w *VerificationWorker) RunOnce(ctx context.Context) VerificationRunSummary {
	var summary VerificationRunSummary
	if w == nil || w.verifStore == nil {
		return summary
	}

	// 1. Kedaluwarsa lencana aktif berbatas waktu.
	expiredUsers, err := w.verifStore.ExpireOverdueVerificationsBatch(ctx, w.batchSize)
	if err != nil {
		log.Printf("⚠️ [VerificationWorker] gagal memproses lencana kedaluwarsa: %v", err)
	} else if len(expiredUsers) > 0 {
		summary.ExpiredVerifications = len(expiredUsers)
		log.Printf("🔵 [VerificationWorker] %d lencana verifikasi kedaluwarsa dinonaktifkan", len(expiredUsers))
		if w.hooks.OnVerificationExpired != nil {
			for _, uid := range expiredUsers {
				w.hooks.OnVerificationExpired(ctx, uid)
			}
		}
	}

	// 2. Kedaluwarsa pengajuan pending + pelepasan escrow Star.
	expiredApps, err := w.verifStore.ExpireOverdueApplicationsBatch(ctx, w.starStore, w.batchSize)
	if err != nil {
		log.Printf("⚠️ [VerificationWorker] gagal memproses pengajuan kedaluwarsa: %v", err)
	} else if len(expiredApps) > 0 {
		summary.ExpiredApplications = len(expiredApps)
		log.Printf("⭐ [VerificationWorker] %d pengajuan verifikasi kedaluwarsa; escrow dikembalikan", len(expiredApps))
		if w.hooks.OnApplicationExpired != nil {
			for _, n := range expiredApps {
				w.hooks.OnApplicationExpired(ctx, n)
			}
		}
	}

	// 3. Pengingat H-3 (<= 72 jam sebelum verified_until, tepat sekali per periode).
	candidates, err := w.verifStore.FindH3ReminderCandidates(ctx, w.batchSize)
	if err != nil {
		log.Printf("⚠️ [VerificationWorker] gagal mencari kandidat pengingat H-3: %v", err)
	} else {
		for _, target := range candidates {
			if w.hooks.OnH3Reminder != nil {
				if err := w.hooks.OnH3Reminder(ctx, target); err != nil {
					log.Printf("⚠️ [VerificationWorker] gagal mengirim pengingat H-3 untuk %s: %v", target.UserID, err)
					continue
				}
			}
			if err := w.verifStore.MarkH3ReminderSent(ctx, target.UserID); err != nil {
				log.Printf("⚠️ [VerificationWorker] gagal menandai reminder_h3_sent_at untuk %s: %v", target.UserID, err)
				continue
			}
			summary.RemindersSent++
		}
		if summary.RemindersSent > 0 {
			log.Printf("🔔 [VerificationWorker] %d pengingat H-3 verifikasi terkirim", summary.RemindersSent)
		}
	}

	return summary
}

func (w *VerificationWorker) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	w.RunOnce(ctx)
}

// Start memulai worker di background (aman dipanggil pada nil atau berulang kali).
func (w *VerificationWorker) Start() {
	if w == nil || w.verifStore == nil {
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
func (w *VerificationWorker) Stop() {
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
