package ws

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

var (
	ErrStickerNotFound    = errors.New("stiker tidak tersedia")
	ErrStickerProRequired = errors.New("stiker khusus paket PRO")
)

// ResolvedSticker adalah metadata stiker kanonik hasil verifikasi server.
type ResolvedSticker struct {
	ID         string
	PackID     string
	ImageURL   string
	FileSize   int64
	AccessTier string
}

// StickerGate memvalidasi izin kirim stiker dan menimpa URL/metadata dari sumber kanonik.
type StickerGate interface {
	ResolveForSend(ctx context.Context, tenantID, userID, stickerID string) (*ResolvedSticker, error)
}

// StoreStickerGate menegakkan validasi stiker & entitlement PRO secara fail-closed.
type StoreStickerGate struct {
	stickers     store.StickerStore
	entitlements store.EntitlementStore
}

// NewStoreStickerGate membuat instance StoreStickerGate.
func NewStoreStickerGate(stickers store.StickerStore, entitlements store.EntitlementStore) *StoreStickerGate {
	return &StoreStickerGate{
		stickers:     stickers,
		entitlements: entitlements,
	}
}

func (g *StoreStickerGate) ResolveForSend(ctx context.Context, tenantID, userID, stickerID string) (*ResolvedSticker, error) {
	if g == nil || g.stickers == nil {
		return nil, ErrStickerNotFound
	}
	stickerID = strings.TrimSpace(stickerID)
	if stickerID == "" {
		return nil, ErrStickerNotFound
	}

	item, pack, err := g.stickers.GetStickerWithPack(ctx, stickerID)
	if err != nil || item == nil || pack == nil {
		return nil, ErrStickerNotFound
	}
	if !item.IsActive || !pack.IsActive {
		return nil, ErrStickerNotFound
	}

	if strings.EqualFold(pack.AccessTier, store.TierPro) {
		if g.entitlements == nil {
			return nil, ErrStickerProRequired
		}
		if tenantID == "" {
			tenantID = "default"
		}
		ent, err := g.entitlements.GetEntitlement(ctx, tenantID, userID)
		if err != nil || ent == nil || ent.EffectivePlan(time.Now().UTC()) != entitlement.PlanPro {
			return nil, ErrStickerProRequired
		}
	}

	return &ResolvedSticker{
		ID:         item.ID,
		PackID:     pack.ID,
		ImageURL:   item.ImageURL,
		FileSize:   item.FileSize,
		AccessTier: pack.AccessTier,
	}, nil
}
