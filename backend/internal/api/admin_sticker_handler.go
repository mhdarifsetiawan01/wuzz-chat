package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/google/uuid"
	"golang.org/x/image/webp"
)

type immutablePublicUploader interface {
	PutImmutablePublicObject(ctx context.Context, objectKey string, data []byte, contentType string) (string, error)
}

const (
	maxStickerUploadBytes = 512 * 1024
	maxStickerDimension   = 512
)

var stickerSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// AdminStickerHandler menangani manajemen stiker pack official di /api/admin/stickers/packs.
type AdminStickerHandler struct {
	stickers         store.StickerStore
	storage          storage.MediaStorage
	releaser         *store.MediaReleaser
	onCatalogChanged func()
}

// NewAdminStickerHandler membuat instance AdminStickerHandler.
func NewAdminStickerHandler(stickers store.StickerStore, mediaStorage storage.MediaStorage, releaser *store.MediaReleaser) *AdminStickerHandler {
	return &AdminStickerHandler{
		stickers: stickers,
		storage:  mediaStorage,
		releaser: releaser,
	}
}

// SetOnCatalogChanged mendaftarkan callback invalidasi cache katalog setiap ada mutasi pack/stiker.
func (h *AdminStickerHandler) SetOnCatalogChanged(fn func()) {
	h.onCatalogChanged = fn
}

func (h *AdminStickerHandler) notifyCatalogChanged() {
	if h.onCatalogChanged != nil {
		h.onCatalogChanged()
	}
}

func isValidStickerAssetURL(raw string) bool {
	u := strings.TrimSpace(raw)
	if u == "" {
		return true
	}
	if len(u) > 2048 || strings.HasPrefix(u, "//") {
		return false
	}
	for _, r := range u {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	lower := strings.ToLower(u)
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(u, "/uploads/")
}

// parseWebPStaticDimensions mendukung VP8, VP8L, serta VP8X statis (ber-alpha dari Canva/Figma/Photoshop)
// sekaligus menolak WebP animasi (flag bit 0x02 pada chunk VP8X) dengan pesan yang jelas.
func parseWebPStaticDimensions(data []byte) (width, height int, animated bool, err error) {
	if len(data) < 16 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, false, errors.New("header RIFF/WEBP tidak valid")
	}
	chunk := string(data[12:16])
	if chunk == "VP8X" {
		if len(data) < 30 {
			return 0, 0, false, errors.New("header VP8X terpotong")
		}
		flags := data[20]
		if flags&0x02 != 0 {
			return 0, 0, true, nil
		}
		w := 1 + (int(data[24]) | int(data[25])<<8 | int(data[26])<<16)
		h := 1 + (int(data[27]) | int(data[28])<<8 | int(data[29])<<16)
		return w, h, false, nil
	}
	cfg, decErr := webp.DecodeConfig(bytes.NewReader(data))
	if decErr != nil {
		return 0, 0, false, decErr
	}
	return cfg.Width, cfg.Height, false, nil
}

func (h *AdminStickerHandler) authorize(w http.ResponseWriter, r *http.Request) (*auth.UserClaims, bool) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok || claims == nil {
		writeStickerError(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return nil, false
	}
	if claims.TenantID != "" && claims.TenantID != "default" {
		writeStickerError(w, http.StatusNotFound, "Fitur stiker official hanya tersedia pada tenant utama")
		return nil, false
	}
	if !store.IsAdmin(claims.SystemRole) {
		writeStickerError(w, http.StatusForbidden, "Hanya administrator WuzzChat yang diizinkan")
		return nil, false
	}
	return claims, true
}

func normalizeStickerSlug(raw, fallbackName string) (string, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		var b strings.Builder
		prevDash := false
		for _, r := range strings.ToLower(strings.TrimSpace(fallbackName)) {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
				prevDash = false
			} else if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
		s = strings.Trim(b.String(), "-")
	}
	if len(s) < 2 || len(s) > 64 || !stickerSlugPattern.MatchString(s) {
		return "", false
	}
	return s, true
}

type upsertStickerPackRequest struct {
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description string  `json:"description"`
	CoverURL    *string `json:"cover_url,omitempty"`
	AccessTier  string  `json:"access_tier"`
	SortOrder   int     `json:"sort_order"`
	IsActive    bool    `json:"is_active"`
}

// HandlePacksRoot melayani GET dan POST /api/admin/stickers/packs.
func (h *AdminStickerHandler) HandlePacksRoot(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authorize(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		packs, err := h.stickers.ListAllPacksAdmin(r.Context())
		if err != nil {
			writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memuat daftar sticker pack"))
			return
		}
		writeStickerJSON(w, http.StatusOK, map[string]any{"packs": packs})

	case http.MethodPost:
		var req upsertStickerPackRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			writeStickerError(w, http.StatusBadRequest, "Format JSON tidak valid")
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			writeStickerError(w, http.StatusBadRequest, "Nama pack wajib diisi (maks 120 karakter)")
			return
		}
		slug, validSlug := normalizeStickerSlug(req.Slug, name)
		if !validSlug {
			writeStickerError(w, http.StatusBadRequest, "Slug harus 2-64 karakter huruf kecil, angka, atau tanda hubung")
			return
		}
		tier := strings.TrimSpace(strings.ToLower(req.AccessTier))
		if tier == "" {
			tier = store.TierFree
		}
		pack, err := h.stickers.CreatePack(r.Context(), store.CreateStickerPackInput{
			Slug:        slug,
			Name:        name,
			Description: strings.TrimSpace(req.Description),
			AccessTier:  tier,
			SortOrder:   req.SortOrder,
			IsActive:    req.IsActive,
			CreatedBy:   claims.UserID,
		})
		if err != nil {
			switch {
			case errors.Is(err, store.ErrStickerSlugConflict):
				writeStickerError(w, http.StatusConflict, "Slug pack sudah digunakan")
			case errors.Is(err, store.ErrStickerInvalidTier):
				writeStickerError(w, http.StatusBadRequest, "Tier akses harus 'free' atau 'pro'")
			default:
				writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal membuat sticker pack"))
			}
			return
		}
		h.notifyCatalogChanged()
		writeStickerJSON(w, http.StatusCreated, map[string]any{"pack": pack})

	default:
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
	}
}

// HandlePacksSubroute melayani /api/admin/stickers/packs/{packId}[/items[/reorder|/{stickerId}]].
func (h *AdminStickerHandler) HandlePacksSubroute(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authorize(w, r)
	if !ok {
		return
	}

	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/stickers/packs/"), "/")
	if rest == "" {
		writeStickerError(w, http.StatusNotFound, "Pack tidak ditemukan")
		return
	}
	parts := strings.Split(rest, "/")
	packID := parts[0]

	if len(parts) == 1 {
		h.handleSinglePack(w, r, claims, packID)
		return
	}
	if len(parts) == 2 && parts[1] == "items" {
		if r.Method == http.MethodPost {
			h.handleUploadStickerItem(w, r, packID)
			return
		}
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
		return
	}
	if len(parts) == 3 && parts[1] == "items" && parts[2] == "reorder" {
		if r.Method == http.MethodPatch {
			h.handleReorderItems(w, r, packID)
			return
		}
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
		return
	}
	if len(parts) == 3 && parts[1] == "items" {
		if r.Method == http.MethodDelete {
			h.handleDeleteStickerItem(w, r, packID, parts[2])
			return
		}
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
		return
	}
	writeStickerError(w, http.StatusNotFound, "Endpoint tidak ditemukan")
}

func (h *AdminStickerHandler) handleSinglePack(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, packID string) {
	switch r.Method {
	case http.MethodGet:
		pack, err := h.stickers.GetPackByID(r.Context(), packID)
		if err != nil {
			if errors.Is(err, store.ErrStickerPackNotFound) {
				writeStickerError(w, http.StatusNotFound, "Pack tidak ditemukan")
				return
			}
			writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memuat detail pack"))
			return
		}
		writeStickerJSON(w, http.StatusOK, map[string]any{"pack": pack})

	case http.MethodPut:
		var req upsertStickerPackRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			writeStickerError(w, http.StatusBadRequest, "Format JSON tidak valid")
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			writeStickerError(w, http.StatusBadRequest, "Nama pack wajib diisi (maks 120 karakter)")
			return
		}
		slug, validSlug := normalizeStickerSlug(req.Slug, name)
		if !validSlug {
			writeStickerError(w, http.StatusBadRequest, "Slug harus 2-64 karakter huruf kecil, angka, atau tanda hubung")
			return
		}
		if req.CoverURL != nil && !isValidStickerAssetURL(*req.CoverURL) {
			writeStickerError(w, http.StatusBadRequest, "URL sampul pack tidak valid")
			return
		}
		tier := strings.TrimSpace(strings.ToLower(req.AccessTier))
		if tier == "" {
			tier = store.TierFree
		}
		pack, err := h.stickers.UpdatePack(r.Context(), packID, store.UpdateStickerPackInput{
			Name:        name,
			Slug:        slug,
			Description: strings.TrimSpace(req.Description),
			CoverURL:    req.CoverURL,
			AccessTier:  tier,
			SortOrder:   req.SortOrder,
			IsActive:    req.IsActive,
			UpdatedBy:   claims.UserID,
		})
		if err != nil {
			switch {
			case errors.Is(err, store.ErrStickerPackNotFound):
				writeStickerError(w, http.StatusNotFound, "Pack tidak ditemukan")
			case errors.Is(err, store.ErrStickerSlugConflict):
				writeStickerError(w, http.StatusConflict, "Slug pack sudah digunakan")
			case errors.Is(err, store.ErrStickerInvalidTier):
				writeStickerError(w, http.StatusBadRequest, "Tier akses harus 'free' atau 'pro'")
			default:
				writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memperbarui sticker pack"))
			}
			return
		}
		h.notifyCatalogChanged()
		writeStickerJSON(w, http.StatusOK, map[string]any{"pack": pack})

	case http.MethodDelete:
		urls, err := h.stickers.DeletePack(r.Context(), packID)
		if err != nil {
			if errors.Is(err, store.ErrStickerPackNotFound) {
				writeStickerError(w, http.StatusNotFound, "Pack tidak ditemukan")
				return
			}
			writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menghapus sticker pack"))
			return
		}
		if h.releaser != nil && len(urls) > 0 {
			h.releaser.Release(r.Context(), urls...)
		}
		h.notifyCatalogChanged()
		writeStickerJSON(w, http.StatusOK, map[string]any{"ok": true})

	default:
		writeStickerError(w, http.StatusMethodNotAllowed, "Metode tidak diizinkan")
	}
}

func (h *AdminStickerHandler) handleUploadStickerItem(w http.ResponseWriter, r *http.Request, packID string) {
	if h.storage == nil {
		writeStickerError(w, http.StatusServiceUnavailable, "Storage media belum dikonfigurasi")
		return
	}
	pack, err := h.stickers.GetPackByID(r.Context(), packID)
	if err != nil {
		if errors.Is(err, store.ErrStickerPackNotFound) {
			writeStickerError(w, http.StatusNotFound, "Pack tidak ditemukan")
			return
		}
		writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memeriksa pack"))
		return
	}
	if pack.StickerCount >= store.MaxStickersPerPack {
		writeStickerError(w, http.StatusBadRequest, fmt.Sprintf("Maksimal %d stiker per pack", store.MaxStickersPerPack))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		writeStickerError(w, http.StatusBadRequest, "Gagal membaca form upload stiker")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeStickerError(w, http.StatusBadRequest, "File stiker wajib diunggah")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".webp" && ext != ".png" {
		writeStickerError(w, http.StatusBadRequest, "Format stiker harus .webp atau .png")
		return
	}

	data, err := io.ReadAll(io.LimitReader(file, maxStickerUploadBytes+1))
	if err != nil {
		writeStickerError(w, http.StatusBadRequest, "Gagal membaca berkas stiker")
		return
	}
	if len(data) == 0 {
		writeStickerError(w, http.StatusBadRequest, "Berkas stiker kosong")
		return
	}
	if len(data) > maxStickerUploadBytes {
		writeStickerError(w, http.StatusRequestEntityTooLarge, "Ukuran stiker maksimal 512 KB")
		return
	}

	detectedType := http.DetectContentType(data)
	var width, height int
	var expectedMIME string
	switch ext {
	case ".webp":
		if detectedType != "image/webp" {
			writeStickerError(w, http.StatusBadRequest, "Isi berkas bukan WebP yang valid")
			return
		}
		wpx, hpx, isAnim, decErr := parseWebPStaticDimensions(data)
		if decErr != nil {
			writeStickerError(w, http.StatusBadRequest, "Berkas WebP rusak atau tidak didukung")
			return
		}
		if isAnim {
			writeStickerError(w, http.StatusBadRequest, "Stiker animasi belum didukung di v1, gunakan WebP statis")
			return
		}
		width, height = wpx, hpx
		expectedMIME = "image/webp"
	case ".png":
		if detectedType != "image/png" {
			writeStickerError(w, http.StatusBadRequest, "Isi berkas bukan PNG yang valid")
			return
		}
		cfg, decErr := png.DecodeConfig(bytes.NewReader(data))
		if decErr != nil {
			writeStickerError(w, http.StatusBadRequest, "Berkas PNG rusak atau tidak didukung")
			return
		}
		width, height = cfg.Width, cfg.Height
		expectedMIME = "image/png"
	}

	if width <= 0 || height <= 0 || width > maxStickerDimension || height > maxStickerDimension {
		writeStickerError(w, http.StatusBadRequest, "Dimensi stiker harus antara 1x1 hingga 512x512 piksel")
		return
	}

	emojiTag := strings.TrimSpace(r.FormValue("emoji_tag"))
	if utf8.RuneCountInString(emojiTag) > 16 {
		writeStickerError(w, http.StatusBadRequest, "Tag emoji maksimal 16 karakter")
		return
	}

	stickerID := "stk_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	storageKey := fmt.Sprintf("stickers/%s/%s%s", packID, stickerID, ext)
	var publicURL string
	if uploader, ok := h.storage.(immutablePublicUploader); ok {
		publicURL, err = uploader.PutImmutablePublicObject(r.Context(), storageKey, data, expectedMIME)
	} else {
		publicURL, err = h.storage.Upload(r.Context(), bytes.NewReader(data), storageKey, expectedMIME)
	}
	if err != nil {
		writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal mengunggah stiker ke penyimpanan"))
		return
	}

	item, err := h.stickers.AddStickerItem(r.Context(), store.AddStickerItemInput{
		ID:       stickerID,
		PackID:   packID,
		ImageURL: publicURL,
		MimeType: expectedMIME,
		EmojiTag: emojiTag,
		Width:    width,
		Height:   height,
		FileSize: int64(len(data)),
	})
	if err != nil {
		_ = h.storage.Delete(r.Context(), publicURL)
		if errors.Is(err, store.ErrStickerPackFull) {
			writeStickerError(w, http.StatusBadRequest, fmt.Sprintf("Maksimal %d stiker per pack", store.MaxStickersPerPack))
			return
		}
		writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menyimpan item stiker"))
		return
	}

	h.notifyCatalogChanged()
	writeStickerJSON(w, http.StatusCreated, map[string]any{"sticker": item})
}

func (h *AdminStickerHandler) handleReorderItems(w http.ResponseWriter, r *http.Request, packID string) {
	var req struct {
		Items []store.ReorderStickerEntry `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 128<<10)).Decode(&req); err != nil {
		writeStickerError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	for _, it := range req.Items {
		if it.EmojiTag != nil && utf8.RuneCountInString(strings.TrimSpace(*it.EmojiTag)) > 16 {
			writeStickerError(w, http.StatusBadRequest, "Tag emoji maksimal 16 karakter")
			return
		}
	}
	if err := h.stickers.ReorderAndTagStickers(r.Context(), packID, req.Items); err != nil {
		if errors.Is(err, store.ErrStickerPackNotFound) {
			writeStickerError(w, http.StatusNotFound, "Pack tidak ditemukan")
			return
		}
		writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memperbarui urutan stiker"))
		return
	}
	h.notifyCatalogChanged()
	writeStickerJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *AdminStickerHandler) handleDeleteStickerItem(w http.ResponseWriter, r *http.Request, packID, stickerID string) {
	deletedURL, err := h.stickers.DeleteStickerItem(r.Context(), packID, stickerID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrStickerPackNotFound), errors.Is(err, store.ErrStickerNotFound):
			writeStickerError(w, http.StatusNotFound, "Stiker tidak ditemukan")
		default:
			writeStickerError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menghapus stiker"))
		}
		return
	}
	if h.releaser != nil && deletedURL != "" {
		h.releaser.Release(r.Context(), deletedURL)
	}
	h.notifyCatalogChanged()
	writeStickerJSON(w, http.StatusOK, map[string]any{"ok": true})
}
