package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

const StorageStatusPath = "/api/admin/storage-status"

type dockerDiskCategory struct {
	UsedBytes        uint64 `json:"used_bytes"`
	ReclaimableBytes uint64 `json:"reclaimable_bytes"`
}

type dockerDiskUsage struct {
	Images     *dockerDiskCategory `json:"images,omitempty"`
	Containers *dockerDiskCategory `json:"containers,omitempty"`
	Volumes    *dockerDiskCategory `json:"volumes,omitempty"`
	BuildCache *dockerDiskCategory `json:"build_cache,omitempty"`
}

type dockerStorageStatus struct {
	CollectedAt time.Time        `json:"collected_at"`
	Stale       bool             `json:"stale"`
	Disk        vpsUsage         `json:"disk"`
	Usage       *dockerDiskUsage `json:"usage"`
}

type bucketStorageStatus struct {
	History []store.BucketUsageSample `json:"history"`
	Stale   bool                      `json:"stale"`
}

type feedStorageStatus struct {
	Bucket     *bucketStorageStatus `json:"bucket"`
	Traffic    feedImageSample      `json:"traffic"`
	Thumbnails feedImageSample      `json:"thumbnails"`
}

type storageStatusReader interface {
	Status(context.Context, time.Time) (*store.PurgeStatus, error)
	BucketHistory(context.Context, string) ([]store.BucketUsageSample, error)
}

type StorageStatusHandler struct {
	dir         string
	roles       authz.RoleLookup
	store       storageStatusReader
	bucketScope string
	feedScope   string
	feed        *FeedHandler
}

func (h *StorageStatusHandler) SetFeedStorage(scope string, feed *FeedHandler) {
	h.feedScope, h.feed = scope, feed
}

func (h *StorageStatusHandler) bucketStatus(ctx context.Context, scope string, now time.Time) *bucketStorageStatus {
	if scope == "" {
		return nil
	}
	history, err := h.store.BucketHistory(ctx, scope)
	if err != nil {
		return nil
	}
	return &bucketStorageStatus{History: history, Stale: len(history) > 0 && now.Sub(history[0].CollectedAt) > 26*time.Hour}
}

func NewStorageStatusHandler(dir string, roles authz.RoleLookup, reader storageStatusReader, bucketScope string) *StorageStatusHandler {
	return &StorageStatusHandler{dir: dir, roles: roles, store: reader, bucketScope: bucketScope}
}

func (h *StorageStatusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !requireAdminDiagnostics(w, r, h.roles) {
		return
	}
	now := time.Now().UTC()
	var data struct {
		Docker           *dockerStorageStatus `json:"docker"`
		BucketConfigured bool                 `json:"bucket_configured"`
		Bucket           *bucketStorageStatus `json:"bucket"`
		Feed             *feedStorageStatus   `json:"feed,omitempty"`
		Purge            *store.PurgeStatus   `json:"purge"`
	}
	if snapshot := readVPSSnapshot(h.dir, now); snapshot != nil {
		data.Docker = &dockerStorageStatus{
			CollectedAt: snapshot.CollectedAt, Stale: now.Sub(snapshot.CollectedAt) > vpsStaleAfter,
			Disk: snapshot.Disk, Usage: snapshot.Docker,
		}
	}
	data.BucketConfigured = h.bucketScope != ""
	historyCtx, cancelHistory := context.WithTimeout(r.Context(), 3*time.Second)
	data.Bucket = h.bucketStatus(historyCtx, h.bucketScope, now)
	if h.feed != nil {
		data.Feed = &feedStorageStatus{
			Bucket:     h.bucketStatus(historyCtx, h.feedScope, now),
			Traffic:    h.feed.imageTraffic.snapshot(),
			Thumbnails: h.feed.thumbnailTraffic.snapshot(),
		}
	}
	cancelHistory()
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if purge, err := h.store.Status(ctx, now); err == nil {
		data.Purge = purge
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}
