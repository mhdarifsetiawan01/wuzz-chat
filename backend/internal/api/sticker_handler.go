package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

const stickerCatalogCacheTTL = 60 * time.Second

// StickerHandler menangani endpoint katalog & favorit stiker untuk pengguna mobile.
type StickerHandler struct {
	stickers     store.StickerStore
	entitlements store.EntitlementStore

	cacheMu        sync.RWMutex
	cachedPacks    []store.StickerPack
	cachedVersion  string
	cacheExpiresAt time.Time
}

// NewStickerHandler membuat instance StickerHandler.
func NewStickerHandler(stickers store.StickerStore, entitlements store.EntitlementStore) *StickerHandler {
	return &StickerHandler{
		stickers:     stickers,
		entitlements: entitlements,
	}
}

// InvalidateCatalogCache mengosongkan cache katalog in-memory segera setelah admin mengubah pack/stiker.
func (h *StickerHandler) InvalidateCatalogCache() {
	if h == nil {
		return
	}
	h.cacheMu.Lock()
	h.cachedPacks = nil
	h.cachedVersion = ""
	h.cacheExpiresAt = time.Time{}
	h.cacheMu.Unlock()
}

func (h *StickerHandler) getCachedCatalog(ctx context.Context) ([]store.StickerPack, string, error) {
	now := time.Now()
	h.cacheMu.RLock()
	if !h.cacheExpiresAt.IsZero() && now.Before(h.cacheExpiresAt) && h.cachedPacks != nil {
		packs := h.cachedPacks
		ver := h.cachedVersion
		h.cacheMu.RUnlock()
		return packs, ver, nil
	}
	h.cacheMu.RUnlock()

	packs, _, err := h.stickers.ListActiveCatalog(ctx)
	if err != nil {
		return nil, "", err
	}
	// Hash deterministik atas seluruh katalog aktif memastikan ETag selalu berubah
	// meskipun pack yang dihapus/dinonaktifkan bukan yang paling baru di-update.
	sum := sha256.New()
	for _, p := range packs {
		_, _ = fmt.Fprintf(sum, "P|%s|%s|%s|%d|%s|%d\n", p.ID, p.AccessTier, p.CoverURL, p.SortOrder, p.UpdatedAt.UTC().Format(time.RFC3339Nano), len(p.Stickers))
		for _, st := range p.Stickers {
			_, _ = fmt.Fprintf(sum, "S|%s|%s|%s|%d\n", st.ID, st.ImageURL, st.EmojiTag, st.SortOrder)
		}
	}
	ver := hex.EncodeToString(sum.Sum(nil))[:16]

	h.cacheMu.Lock()
	h.cachedPacks = packs
	h.cachedVersion = ver
	h.cacheExpiresAt = time.Now().Add(stickerCatalogCacheTTL)
	h.cacheMu.Unlock()
	return packs, ver, nil
}

func writeStickerJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeStickerError(w http.ResponseWriter, status int, msg string) {
	writeStickerJSON(w, status, map[string]string{"error": msg})
}

// HandleCatalog melayani GET /api/stickers/catalog.
func (h *StickerHandler) HandleCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok || claims == nil {
		writeStickerError(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	packs, version, err := h.getCachedCatalog(r.Context())
	if err != nil {
		writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memuat katalog stiker"))
		return
	}

	userPlan := entitlement.PlanFree
	if h.entitlements != nil {
		tenantID := claims.TenantID
		if tenantID == "" {
			tenantID = "default"
		}
		if ent, err := h.entitlements.GetEntitlement(r.Context(), tenantID, claims.UserID); err == nil && ent != nil {
			userPlan = ent.EffectivePlan(time.Now().UTC())
		}
	}

	etag := fmt.Sprintf(`W/"%s-%s"`, version, userPlan)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if strings.TrimSpace(r.Header.Get("If-None-Match")) == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	writeStickerJSON(w, http.StatusOK, map[string]any{
		"version":   version,
		"user_plan": userPlan,
		"packs":     packs,
	})
}

// HandleFavoritesRoot melayani GET /api/stickers/favorites.
func (h *StickerHandler) HandleFavoritesRoot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok || claims == nil {
		writeStickerError(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	items, err := h.stickers.ListFavoriteStickers(r.Context(), claims.UserID)
	if err != nil {
		writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memuat stiker favorit"))
		return
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}

	writeStickerJSON(w, http.StatusOK, map[string]any{
		"sticker_ids": ids,
		"stickers":    items,
	})
}

// HandleFavoritesItem melayani POST dan DELETE /api/stickers/favorites/{stickerId}.
func (h *StickerHandler) HandleFavoritesItem(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok || claims == nil {
		writeStickerError(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}

	stickerID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/stickers/favorites/"))
	stickerID = strings.Trim(stickerID, "/")
	if stickerID == "" || strings.Contains(stickerID, "/") {
		writeStickerError(w, http.StatusBadRequest, "ID stiker tidak valid")
		return
	}

	switch r.Method {
	case http.MethodPost:
		err := h.stickers.AddFavoriteSticker(r.Context(), claims.UserID, stickerID)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrStickerNotFound), errors.Is(err, store.ErrStickerPackNotFound):
				writeStickerError(w, http.StatusNotFound, "Stiker tidak ditemukan")
			case errors.Is(err, store.ErrStickerFavoriteLimit):
				writeStickerError(w, http.StatusBadRequest, "Maksimal 100 stiker favorit tercapai")
			default:
				writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menambahkan stiker favorit"))
			}
			return
		}
		writeStickerJSON(w, http.StatusOK, map[string]any{"ok": true, "sticker_id": stickerID})

	case http.MethodDelete:
		if err := h.stickers.RemoveFavoriteSticker(r.Context(), claims.UserID, stickerID); err != nil {
			writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menghapus stiker favorit"))
			return
		}
		writeStickerJSON(w, http.StatusOK, map[string]any{"ok": true, "sticker_id": stickerID})

	default:
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
	}
}
