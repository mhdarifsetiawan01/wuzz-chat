package worker

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// GroupPurgeStore menyediakan operasi pemindaian & purge permanen grup pasca masa pemulihan 7 hari.
type GroupPurgeStore interface {
	ListGroupsDueForPurge(ctx context.Context, now time.Time, limit int) ([]string, error)
	PurgeDeletedGroup(ctx context.Context, groupID string, now time.Time) (*store.PurgedGroupResult, error)
}

// GroupMediaReleaser melepas berkas media R2 yang tidak lagi dirujuk setelah baris DB terhapus.
type GroupMediaReleaser interface {
	Release(ctx context.Context, urls ...string)
}

// GroupPurgeWorker memproses grup induk berstatus 'pending_deletion' yang telah melewati purge_after,
// menghapus data non-keuangan secara atomik, dan melepas media R2 lewat MediaReleaser.
type GroupPurgeWorker struct {
	store    GroupPurgeStore
	releaser GroupMediaReleaser
	interval time.Duration
	now      func() time.Time
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func NewGroupPurgeWorker(s GroupPurgeStore, releaser GroupMediaReleaser, interval time.Duration) *GroupPurgeWorker {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	return &GroupPurgeWorker{
		store:    s,
		releaser: releaser,
		interval: interval,
		now:      func() time.Time { return time.Now().UTC() },
		stopCh:   make(chan struct{}),
	}
}

func (w *GroupPurgeWorker) Start() {
	log.Printf("🧹 [GroupPurgeWorker] Worker pembersihan grup soft-delete aktif (interval: %v)", w.interval)
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.PurgeOnce(context.Background())

		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				w.PurgeOnce(context.Background())
			case <-w.stopCh:
				log.Println("🛑 [GroupPurgeWorker] Worker dihentikan.")
				return
			}
		}
	}()
}

func (w *GroupPurgeWorker) Stop() {
	close(w.stopCh)
	w.wg.Wait()
}

// PurgeOnce mengeksekusi satu batch pembersihan grup yang sudah jatuh tempo.
func (w *GroupPurgeWorker) PurgeOnce(ctx context.Context) int {
	if w.store == nil {
		return 0
	}
	now := w.now()
	ids, err := w.store.ListGroupsDueForPurge(ctx, now, 20)
	if err != nil {
		log.Printf("⚠️ [GroupPurgeWorker] gagal memuat grup jatuh tempo purge: %v", err)
		return 0
	}
	purged := 0
	for _, id := range ids {
		res, err := w.store.PurgeDeletedGroup(ctx, id, now)
		if err != nil {
			log.Printf("⚠️ [GroupPurgeWorker] gagal purge grup %s: %v", id, err)
			continue
		}
		if res == nil {
			continue
		}
		purged++
		if w.releaser != nil && len(res.MediaURLs) > 0 {
			w.releaser.Release(ctx, res.MediaURLs...)
		}
		log.Printf("🧹 [GroupPurgeWorker] Grup %s dibersihkan permanen (sub-forum: %d, media dilepas: %d)",
			res.GroupID, res.SubGroupsCount, len(res.MediaURLs))
	}
	return purged
}
