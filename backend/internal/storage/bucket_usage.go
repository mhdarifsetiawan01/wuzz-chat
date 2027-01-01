package storage

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

const bucketPageLimit = 500

// BucketUsageScope isolates history when the configured endpoint or bucket changes.
func (s *R2Storage) BucketUsageScope() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s.host+"/"+s.bucket)))
}

// CollectBucketUsage totals visible objects without persisting object names or downloading their contents.
func (s *R2Storage) CollectBucketUsage(ctx context.Context) (store.BucketUsageSample, error) {
	var sample store.BucketUsageSample
	var token string
	seen := make(map[string]bool)
	for range bucketPageLimit {
		page, err := s.ListObjects(ctx, "", token, 1000)
		if err != nil {
			return store.BucketUsageSample{}, err
		}
		for _, object := range page.Objects {
			if object.Size > math.MaxInt64-sample.UsedBytes {
				return store.BucketUsageSample{}, fmt.Errorf("ukuran bucket melampaui batas")
			}
			sample.UsedBytes += object.Size
		}
		sample.ObjectCount += int64(len(page.Objects))
		if page.NextToken == "" {
			sample.CollectedAt = time.Now().UTC()
			return sample, nil
		}
		if seen[page.NextToken] {
			return store.BucketUsageSample{}, fmt.Errorf("paginasi bucket berulang")
		}
		token = page.NextToken
		seen[token] = true
	}
	return store.BucketUsageSample{}, fmt.Errorf("paginasi bucket melampaui batas")
}

// RunStorageHistory records one complete scan per UTC day, retrying later on failure.
func RunStorageHistory(ctx context.Context, queue *store.SQLMediaPurgeQueue, buckets ...*R2Storage) {
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			runStorageHistory(ctx, queue, buckets...)
			timer.Reset(time.Hour)
		}
	}
}

func runStorageHistory(ctx context.Context, queue *store.SQLMediaPurgeQueue, buckets ...*R2Storage) {
	now := time.Now().UTC()
	cleanupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	err := queue.TrimStorageHistory(cleanupCtx, now)
	cancel()
	if err != nil && ctx.Err() == nil {
		log.Print("[StorageHistory] Gagal merawat riwayat penyimpanan")
	}
	for _, bucket := range buckets {
		if bucket != nil && ctx.Err() == nil {
			scanDailyBucket(ctx, queue, bucket, now)
		}
	}
}

func scanDailyBucket(ctx context.Context, queue *store.SQLMediaPurgeQueue, bucket *R2Storage, now time.Time) {
	scanCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	scope := bucket.BucketUsageScope()
	exists, err := queue.HasBucketSample(scanCtx, scope, now)
	if err != nil || exists {
		return
	}
	sample, err := bucket.CollectBucketUsage(scanCtx)
	if err == nil {
		err = queue.SaveBucketSample(scanCtx, scope, now, sample)
	}
	if err != nil && ctx.Err() == nil {
		log.Print("[StorageHistory] Pengukuran bucket belum berhasil")
	}
}
