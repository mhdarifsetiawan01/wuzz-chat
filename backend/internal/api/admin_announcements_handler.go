package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	"github.com/bms-del112/wuzz-chat/internal/push"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// AdminAnnouncementCreator adalah ringkasan internal pembuat pengumuman (hanya untuk Web Admin).
type AdminAnnouncementCreator struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}

// AdminAnnouncementItem membungkus post (tampilan publik "WuzzChat Official") beserta audit internal pembuat/pengedit.
type AdminAnnouncementItem struct {
	Post             *feed.FeedPost           `json:"post"`
	CreatedBy        AdminAnnouncementCreator `json:"created_by"`
	EditedByUsername string                   `json:"edited_by_username,omitempty"`
}

// AdminAnnouncementsListResponse adalah respons daftar pengumuman untuk Web Admin.
type AdminAnnouncementsListResponse struct {
	Items      []AdminAnnouncementItem `json:"items"`
	NextCursor string                  `json:"next_cursor,omitempty"`
	HasMore    bool                    `json:"has_more"`
}

// AdminAnnouncementsHandler menangani CRUD pengumuman resmi WuzzChat di /api/admin/announcements.
type AdminAnnouncementsHandler struct {
	feedService *feed.FeedService
	pushService *push.Service
	pushLimiter *ratelimit.IPRateLimiter
}

// NewAdminAnnouncementsHandler membuat handler admin pengumuman resmi dengan batas broadcast push 5x/jam.
func NewAdminAnnouncementsHandler(feedSvc *feed.FeedService, pushSvc *push.Service) *AdminAnnouncementsHandler {
	return &AdminAnnouncementsHandler{
		feedService: feedSvc,
		pushService: pushSvc,
		pushLimiter: ratelimit.NewIPRateLimiter(5, time.Hour),
	}
}

func (h *AdminAnnouncementsHandler) authorize(w http.ResponseWriter, r *http.Request) (*auth.UserClaims, bool) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok || claims == nil {
		writeFeedError(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return nil, false
	}
	if claims.TenantID != "" && claims.TenantID != "default" {
		writeFeedError(w, http.StatusNotFound, "Fitur pengumuman resmi hanya tersedia pada tenant utama")
		return nil, false
	}
	if !store.IsAdmin(claims.SystemRole) {
		writeFeedError(w, http.StatusForbidden, "Hanya administrator WuzzChat yang diizinkan")
		return nil, false
	}
	return claims, true
}

func toAdminAnnouncementItem(p *feed.FeedPost) AdminAnnouncementItem {
	creator := AdminAnnouncementCreator{
		ID:          p.UserID,
		Username:    p.Author.Username,
		DisplayName: p.Author.DisplayName,
	}
	meta := feed.ParseOfficialMetadata(p.Metadata)
	editedBy := meta.EditedByUsername
	if editedBy == "" {
		editedBy = creator.Username
	}
	pubCopy := *p
	feed.MaskOfficialAuthor(&pubCopy)
	// Untuk respons Web Admin saja, pertahankan push_sent_at agar UI admin tahu tombol push terkunci.
	if meta.PushSentAt != "" {
		adminMeta := feed.ParseOfficialMetadata(pubCopy.Metadata)
		adminMeta.PushSentAt = meta.PushSentAt
		if b, err := json.Marshal(adminMeta); err == nil {
			pubCopy.Metadata = b
		}
	}
	return AdminAnnouncementItem{
		Post:             &pubCopy,
		CreatedBy:        creator,
		EditedByUsername: editedBy,
	}
}

// HandleRoot melayani GET /api/admin/announcements dan POST /api/admin/announcements.
func (h *AdminAnnouncementsHandler) HandleRoot(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authorize(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		h.list(w, r, claims)
	case http.MethodPost:
		h.create(w, r, claims)
	default:
		writeFeedError(w, http.StatusMethodNotAllowed, "Metode HTTP tidak diizinkan")
	}
}

// HandleSubroute melayani PATCH/PUT/DELETE /api/admin/announcements/{id} dan POST /api/admin/announcements/{id}/pin.
func (h *AdminAnnouncementsHandler) HandleSubroute(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authorize(w, r)
	if !ok {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/admin/announcements/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeFeedError(w, http.StatusNotFound, "Rute pengumuman tidak ditemukan")
		return
	}
	postID := parts[0]
	if len(parts) == 2 && parts[1] == "pin" {
		if r.Method != http.MethodPost {
			writeFeedError(w, http.StatusMethodNotAllowed, "Metode HTTP harus POST")
			return
		}
		h.togglePin(w, r, claims, postID)
		return
	}
	if len(parts) != 1 {
		writeFeedError(w, http.StatusNotFound, "Rute pengumuman tidak ditemukan")
		return
	}

	switch r.Method {
	case http.MethodPatch, http.MethodPut:
		h.update(w, r, claims, postID)
	case http.MethodDelete:
		h.delete(w, r, claims, postID)
	default:
		writeFeedError(w, http.StatusMethodNotAllowed, "Metode HTTP tidak diizinkan")
	}
}

func (h *AdminAnnouncementsHandler) list(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims) {
	before := r.URL.Query().Get("before")
	limit := 20
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 {
			limit = l
		}
	}
	resp, err := h.feedService.ListOfficialAdmin(r.Context(), claims.TenantID, before, limit)
	if err != nil {
		log.Printf("[AdminAnnouncements] gagal mengambil daftar: %v", err)
		writeFeedError(w, http.StatusInternalServerError, "Gagal mengambil daftar pengumuman")
		return
	}
	items := make([]AdminAnnouncementItem, 0, len(resp.Posts))
	for _, p := range resp.Posts {
		items = append(items, toAdminAnnouncementItem(p))
	}
	writeFeedJSON(w, http.StatusOK, AdminAnnouncementsListResponse{
		Items:      items,
		NextCursor: resp.NextCursor,
		HasMore:    resp.HasMore,
	})
}

func (h *AdminAnnouncementsHandler) create(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims) {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var input feed.UpsertOfficialInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeFeedError(w, http.StatusBadRequest, "Payload pengumuman tidak valid")
		return
	}
	if input.SendPush && h.pushLimiter != nil && !h.pushLimiter.Allow("official_push_"+claims.TenantID) {
		writeFeedError(w, http.StatusTooManyRequests, "Batas pengiriman push pengumuman resmi tercapai (maks 5x/jam)")
		return
	}

	post, err := h.feedService.CreateOfficialPost(r.Context(), claims.TenantID, claims.UserID, claims.Username, input)
	if err != nil {
		h.mapOfficialError(w, err)
		return
	}

	if input.SendPush {
		now := time.Now().UTC()
		if claimed, cErr := h.feedService.ClaimOfficialPushSend(r.Context(), claims.TenantID, post.ID, now); cErr == nil {
			post = claimed
			if h.pushService != nil {
				meta := feed.ParseOfficialMetadata(post.Metadata)
				h.pushService.BroadcastOfficialAnnouncement(claims.TenantID, post.ID, meta.Title, post.Content)
			}
		}
	}

	writeFeedJSON(w, http.StatusCreated, toAdminAnnouncementItem(post))
}

func (h *AdminAnnouncementsHandler) update(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var input feed.UpsertOfficialInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeFeedError(w, http.StatusBadRequest, "Payload pembaruan pengumuman tidak valid")
		return
	}

	if input.SendPush {
		// Lookup langsung O(1) berdasarkan ID (tidak bergantung halaman 50 terbaru).
		existing, gErr := h.feedService.GetOfficialAdminByID(r.Context(), claims.TenantID, postID)
		if gErr != nil {
			h.mapOfficialError(w, gErr)
			return
		}
		if feed.ParseOfficialMetadata(existing.Metadata).PushSentAt != "" {
			writeFeedJSON(w, http.StatusConflict, map[string]string{
				"error": "Push notifikasi sudah pernah dikirim untuk pengumuman ini",
				"code":  "push_already_sent",
			})
			return
		}
		if h.pushLimiter != nil && !h.pushLimiter.Allow("official_push_"+claims.TenantID) {
			writeFeedError(w, http.StatusTooManyRequests, "Batas pengiriman push pengumuman resmi tercapai (maks 5x/jam)")
			return
		}
	}

	post, err := h.feedService.UpdateOfficialPost(r.Context(), claims.TenantID, postID, claims.UserID, claims.Username, input)
	if err != nil {
		h.mapOfficialError(w, err)
		return
	}

	if input.SendPush {
		now := time.Now().UTC()
		claimed, cErr := h.feedService.ClaimOfficialPushSend(r.Context(), claims.TenantID, post.ID, now)
		if errors.Is(cErr, feed.ErrPushAlreadySent) {
			writeFeedJSON(w, http.StatusConflict, map[string]string{
				"error": "Push notifikasi sudah pernah dikirim untuk pengumuman ini",
				"code":  "push_already_sent",
			})
			return
		}
		if cErr == nil && claimed != nil {
			post = claimed
			if h.pushService != nil {
				meta := feed.ParseOfficialMetadata(post.Metadata)
				h.pushService.BroadcastOfficialAnnouncement(claims.TenantID, post.ID, meta.Title, post.Content)
			}
		}
	}

	writeFeedJSON(w, http.StatusOK, toAdminAnnouncementItem(post))
}

func (h *AdminAnnouncementsHandler) togglePin(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
	var body struct {
		IsPinned bool `json:"is_pinned"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeFeedError(w, http.StatusBadRequest, "Payload pin tidak valid")
		return
	}
	post, err := h.feedService.SetOfficialPin(r.Context(), claims.TenantID, postID, claims.UserID, claims.Username, body.IsPinned)
	if err != nil {
		h.mapOfficialError(w, err)
		return
	}
	writeFeedJSON(w, http.StatusOK, toAdminAnnouncementItem(post))
}

func (h *AdminAnnouncementsHandler) delete(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	err := h.feedService.DeleteOfficialPost(r.Context(), claims.TenantID, postID, claims.UserID, claims.SystemRole)
	if err != nil {
		h.mapOfficialError(w, err)
		return
	}
	writeFeedJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "Pengumuman resmi berhasil dihapus",
	})
}

func (h *AdminAnnouncementsHandler) mapOfficialError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, feed.ErrPostNotFound):
		writeFeedError(w, http.StatusNotFound, "Pengumuman tidak ditemukan")
	case errors.Is(err, feed.ErrUnauthorizedAction):
		writeFeedError(w, http.StatusForbidden, "Tidak memiliki hak akses")
	case errors.Is(err, feed.ErrContentEmpty),
		errors.Is(err, feed.ErrInvalidOfficialPayload),
		errors.Is(err, feed.ErrInvalidMediaURL),
		errors.Is(err, feed.ErrInvalidVideoURL),
		errors.Is(err, feed.ErrInvalidYouTubeURL):
		writeFeedError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, feed.ErrMediaVerificationUnavailable):
		writeFeedError(w, http.StatusServiceUnavailable, err.Error())
	default:
		log.Printf("[AdminAnnouncements] internal error: %v", err)
		writeFeedError(w, http.StatusInternalServerError, "Gagal memproses pengumuman resmi")
	}
}
