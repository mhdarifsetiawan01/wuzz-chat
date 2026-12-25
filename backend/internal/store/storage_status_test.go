package store_test

import (
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestStorageHistoryKeepsDailySamplesAndQueueOnWriteFailure(t *testing.T) {
	ms := openMessageStore(t, "storage-status.db")
	queue := store.NewSQLMediaPurgeQueue(ms.DB(), ms.DriverName())
	ctx, now := t.Context(), time.Now().UTC()
	sample := store.BucketUsageSample{CollectedAt: now, UsedBytes: 100, ObjectCount: 2}
	if err := queue.SaveBucketSample(ctx, "bucket-a", now, sample); err != nil {
		t.Fatal(err)
	}
	if err := queue.SaveBucketSample(ctx, "bucket-a", now, store.BucketUsageSample{CollectedAt: now, UsedBytes: 999}); err != nil {
		t.Fatal(err)
	}
	if err := queue.SaveBucketSample(ctx, "bucket-b", now.AddDate(0, 0, -31), sample); err != nil {
		t.Fatal(err)
	}
	history, err := queue.BucketHistory(ctx, "bucket-a")
	if err != nil || len(history) != 1 || history[0].UsedBytes != 100 || history[0].ObjectCount != 2 {
		t.Fatalf("riwayat salah: %+v, err=%v", history, err)
	}
	if err := queue.TrimStorageHistory(ctx, now); err != nil {
		t.Fatal(err)
	}
	history, err = queue.BucketHistory(ctx, "bucket-b")
	if err != nil || len(history) != 0 {
		t.Fatalf("sampel lama masih ada: %+v, err=%v", history, err)
	}

	if ms.DriverName() == "postgres" {
		var locked int
		if err := ms.DB().QueryRow(`SELECT COUNT(*) FROM pg_class WHERE relrowsecurity
			AND relname IN ('media_purge_failures', 'media_bucket_usage_daily')`).Scan(&locked); err != nil || locked != 2 {
			t.Fatalf("RLS belum dipasang pada kedua tabel: %d, err=%v", locked, err)
		}
	}
	target := "/uploads/rollback.jpg"
	if err := queue.Schedule(ctx, target); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.DB().Exec(`ALTER TABLE media_purge_failures RENAME TO simulate_missing_history`); err != nil {
		t.Fatal(err)
	}
	if gaveUp, err := queue.Fail(ctx, target, 1, "timeout"); err == nil || gaveUp {
		t.Fatalf("pencatatan yang gagal dinyatakan sukses: gaveUp=%v, err=%v", gaveUp, err)
	}
	var count int
	if err := ms.DB().QueryRow(`SELECT COUNT(*) FROM media_purge_queue`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("antrean hilang setelah pencatatan gagal: count=%d, err=%v", count, err)
	}
}
