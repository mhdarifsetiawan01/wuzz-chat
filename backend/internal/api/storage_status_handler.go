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

type storageStatusReader interface {
	Status(context.Context, time.Time) (*store.PurgeStatus, error)
	BucketHistory(context.Context, string) ([]store.BucketUsageSample, error)
}

type StorageStatusHandler struct {
	dir         string
	roles       authz.RoleLookup
	store       storageStatusReader
	bucketScope string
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
		Purge            *store.PurgeStatus   `json:"purge"`
	}
	if snapshot := readVPSSnapshot(h.dir, now); snapshot != nil {
		data.Docker = &dockerStorageStatus{
			CollectedAt: snapshot.CollectedAt, Stale: now.Sub(snapshot.CollectedAt) > vpsStaleAfter,
			Disk: snapshot.Disk, Usage: snapshot.Docker,
		}
	}
	data.BucketConfigured = h.bucketScope != ""
	if data.BucketConfigured {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		history, err := h.store.BucketHistory(ctx, h.bucketScope)
		cancel()
		if err == nil {
			data.Bucket = &bucketStorageStatus{History: history, Stale: len(history) > 0 && now.Sub(history[0].CollectedAt) > 26*time.Hour}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if purge, err := h.store.Status(ctx, now); err == nil {
		data.Purge = purge
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}
