package storage

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// MediaRefChecker memeriksa apakah berkas media masih dirujuk oleh entitas aktif lain
// (pesan forward aktif, avatar user/grup, atau postingan Feed) sebelum dihapus fisik dari storage.
type MediaRefChecker interface {
	IsReferencedElsewhere(ctx context.Context, mediaURL, excludeMsgID string) (bool, error)
}

// PurgeWorker menjalankan pembersihan berkala untuk file media yang sudah melampaui batas retensi (TTL).
type PurgeWorker struct {
	storage       MediaStorage
	msgStore      store.MessageStore
	retentionDays int
	interval      time.Duration
	stopCh        chan struct{}
	queue         store.MediaPurgeQueue
	sweeper       OrphanSweeper
	refChecker    MediaRefChecker
}

const (
	// queueBatchSize/queueMaxBatches membatasi kerja antrean per siklus agar database dan storage tidak terbebani.
	queueBatchSize  = 100
	queueMaxBatches = 10
	// queueMaxAttempts: batas percobaan sebelum merekam kegagalan permanen.
	queueMaxAttempts = 10
)

// OrphanSweeper menyapu unggahan yang tidak pernah dipakai (mengantrekan penghapusannya). Opsional.
type OrphanSweeper interface {
	Sweep(ctx context.Context)
}

// SetSweeper memasang penyapu unggahan yatim; dijalankan tiap siklus sebelum antrean dikosongkan.
func (w *PurgeWorker) SetSweeper(s OrphanSweeper) { w.sweeper = s }

// SetQueue menyambungkan antrean penghapusan berkas yatim (mis. dari hapus akun). Panggil sebelum Start.
func (w *PurgeWorker) SetQueue(q store.MediaPurgeQueue) {
	w.queue = q
}

// SetRefChecker memasang pemeriksa referensi sebelum berkas fisik dihapus pada PurgeOnce.
func (w *PurgeWorker) SetRefChecker(c MediaRefChecker) {
	w.refChecker = c
}

// NewPurgeWorker membuat instance baru PurgeWorker.
func NewPurgeWorker(storage MediaStorage, msgStore store.MessageStore, retentionDays int, interval time.Duration) *PurgeWorker {
	if interval <= 0 {
		interval = 1 * time.Hour // Default periksa setiap 1 jam
	}
	return &PurgeWorker{
		storage:       storage,
		msgStore:      msgStore,
		retentionDays: retentionDays,
		interval:      interval,
		stopCh:        make(chan struct{}),
	}
}

// Start menjalankan loop worker di latar belakang.
func (w *PurgeWorker) Start() {
	if w.retentionDays <= 0 && w.queue == nil {
		log.Printf("ℹ️ [PurgeWorker] Retensi media diset permanen (retentionDays=%d), worker auto-purge nonaktif.", w.retentionDays)
		return
	}

	log.Printf("🧹 [PurgeWorker] Worker pembersih media TTL aktif (Batas: %d hari, Interval periksa: %v)", w.retentionDays, w.interval)

	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		// Jalankan sekali saat startup setelah delay singkat
		time.Sleep(10 * time.Second)
		w.runCycle(context.Background())

		for {
			select {
			case <-ticker.C:
				w.runCycle(context.Background())
			case <-w.stopCh:
				log.Println("🛑 [PurgeWorker] Worker dihentikan.")
				return
			}
		}
	}()
}

// Stop menghentikan worker.
func (w *PurgeWorker) Stop() {
	close(w.stopCh)
}

// runCycle menjalankan satu siklus: berkas kedaluwarsa lalu antrean berkas yatim.
func (w *PurgeWorker) runCycle(ctx context.Context) {
	w.PurgeOnce(ctx)
	if w.sweeper != nil {
		w.sweeper.Sweep(ctx)
	}
	w.DrainQueue(ctx)
}

// DrainQueue menghapus berkas fisik dari antrean (dibatasi per siklus) dan mengembalikan jumlah yang terhapus.
// Berkas yang gagal dijadwalkan ulang dengan jeda bertambah, lalu dibuang dari antrean setelah queueMaxAttempts.
// Mencatat SATU baris ringkasan per siklus, hanya bila ada pekerjaan (antrean kosong = senyap), bukan satu baris per berkas.
func (w *PurgeWorker) DrainQueue(ctx context.Context) (done int) {
	if w.queue == nil || w.storage == nil {
		return 0
	}
	var failed, gaveUpCount int
	defer func() {
		if done > 0 || failed > 0 {
			log.Printf("🧹 [PurgeWorker] Antrean berkas yatim: %d terhapus, %d gagal (dijadwalkan ulang), %d menyerah", done, failed-gaveUpCount, gaveUpCount)
		}
	}()
	for i := 0; i < queueMaxBatches; i++ {
		urls, err := w.queue.ClaimDue(ctx, queueBatchSize)
		if err != nil {
			log.Printf("⚠️ [PurgeWorker] Gagal membaca antrean hapus media: %v", err)
			return done
		}
		if len(urls) == 0 {
			return done
		}
		for _, u := range urls {
			if err := w.deleteWithThumbnail(ctx, u); err != nil {
				failed++
				if ctx.Err() != nil {
					return done
				}
				category := deleteFailureCategory(err)
				gaveUp, ferr := w.queue.Fail(ctx, u, queueMaxAttempts, category)
				if ferr != nil {
					log.Print("⚠️ [PurgeWorker] Gagal memperbarui antrean hapus media")
				}
				if gaveUp {
					gaveUpCount++
					log.Printf("❌ [PurgeWorker] Penghapusan gagal permanen setelah %d percobaan (%s)", queueMaxAttempts, category)
				}
				continue
			}
			if err := w.queue.Complete(ctx, u); err != nil {
				log.Print("⚠️ [PurgeWorker] Berkas terhapus tapi gagal dibuang dari antrean")
				continue
			}
			done++
		}
		if len(urls) < queueBatchSize {
			return done
		}
	}
	return done
}

// PurgeOnce mengeksekusi siklus pembersihan berkas media kedaluwarsa secara bertahap (maks queueMaxBatches).
func (w *PurgeWorker) PurgeOnce(ctx context.Context) int {
	if w.retentionDays <= 0 || w.msgStore == nil || w.storage == nil {
		return 0
	}

	purgedCount := 0
	for batch := 0; batch < queueMaxBatches; batch++ {
		expiredMsgs, err := w.msgStore.GetExpiredMediaMessages(w.retentionDays)
		if err != nil {
			log.Printf("⚠️ [PurgeWorker] Gagal mengambil daftar media kedaluwarsa: %v", err)
			break
		}
		if len(expiredMsgs) == 0 {
			break
		}

		progressed := 0
		for _, msg := range expiredMsgs {
			if msg.MediaURL == "" {
				continue
			}

			// Cek apakah media masih dirujuk oleh pesan forward aktif, avatar user/grup, atau postingan Feed.
			skipPhysicalDelete := false
			if w.refChecker != nil {
				referenced, refErr := w.refChecker.IsReferencedElsewhere(ctx, msg.MediaURL, msg.ID)
				if refErr != nil {
					// Fail-closed: jika gagal cek referensi, jangan hapus file dan jangan tandai expired dulu.
					log.Printf("⚠️ [PurgeWorker] Gagal memeriksa referensi media (%s), lewati siklus ini: %v", msg.ID, refErr)
					continue
				}
				skipPhysicalDelete = referenced
			}

			if !skipPhysicalDelete {
				// Hapus berkas fisik dari storage
				if err := w.deleteWithThumbnail(ctx, msg.MediaURL); err != nil {
					log.Printf("⚠️ [PurgeWorker] Gagal menghapus berkas fisik (%s)", deleteFailureCategory(err))
					if w.queue == nil {
						// Tanpa antrean retry, jangan tandai expired agar siklus berikutnya mencoba ulang.
						continue
					}
					// Jangan biarkan berkas yatim: serahkan ke antrean (dicoba ulang 1, 2, 4... jam, maks queueMaxAttempts).
					if qerr := w.queue.Enqueue(ctx, msg.MediaURL); qerr != nil {
						// Antrean pun gagal: biarkan status pesan apa adanya agar siklus berikutnya mencoba lagi.
						log.Print("⚠️ [PurgeWorker] Gagal memasukkan berkas ke antrean ulang")
						continue
					}
					log.Print("🔁 [PurgeWorker] Berkas dijadwalkan ulang lewat antrean")
				} else {
					log.Print("🗑️ [PurgeWorker] Berkas media kedaluwarsa berhasil dihapus dari storage")
				}
			}

			// Update status di database menjadi 'expired'
			if err := w.msgStore.MarkMediaExpired(msg.ID); err != nil {
				log.Printf("⚠️ [PurgeWorker] Gagal memperbarui status pesan (%s) ke expired: %v", msg.ID, err)
			} else {
				purgedCount++
				progressed++
			}
		}

		if progressed == 0 || len(expiredMsgs) < queueBatchSize {
			break
		}
	}

	if purgedCount > 0 {
		log.Printf("✨ [PurgeWorker] Siklus purge selesai: %d berkas media kedaluwarsa diproses.", purgedCount)
	}
	return purgedCount
}

// deleteWithThumbnail menghapus berkas media; untuk video, thumbnail turunannya ikut dihapus. Driver menganggap
// "berkas tidak ada" sebagai sukses, jadi galat dari thumbnail adalah kegagalan nyata dan ikut dilaporkan agar dicoba ulang
// (menghapus ulang video yang sudah hilang aman/idempoten).
func (w *PurgeWorker) deleteWithThumbnail(ctx context.Context, mediaURL string) error {
	if err := w.storage.Delete(ctx, mediaURL); err != nil {
		return err
	}
	if thumb, ok := VideoThumbnailURL(mediaURL); ok {
		if err := w.storage.Delete(ctx, thumb); err != nil {
			return err
		}
	}
	return nil
}

func deleteFailureCategory(err error) string {
	var networkError net.Error
	var providerError *r2DeleteError
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &networkError) && networkError.Timeout():
		return "timeout"
	case errors.Is(err, os.ErrPermission):
		return "permission"
	case errors.As(err, &providerError):
		switch {
		case providerError.status == 401 || providerError.status == 403:
			return "permission"
		case providerError.status == 429 || providerError.status >= 500:
			return "provider_unavailable"
		}
	}
	return "delete_failed"
}
