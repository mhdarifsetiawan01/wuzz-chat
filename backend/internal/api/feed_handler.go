package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	feedinfra "github.com/bms-del112/wuzz-chat/internal/feed/infra"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	"github.com/bms-del112/wuzz-chat/internal/storage"
)

// FeedHandler menangani request HTTP untuk linimasa sosial komunitas.
type FeedHandler struct {
	feedService      *feed.FeedService
	media            *storage.R2Storage
	tickets          uploadTicketOwnerLookup
	mediaLimit       *ratelimit.IPRateLimiter
	accessLimit      *ratelimit.IPRateLimiter
	profileLimit     *ratelimit.IPRateLimiter
	timelineLimit    *ratelimit.IPRateLimiter
	imageTraffic     feedImageTraffic
	thumbnailTraffic feedImageTraffic
	thumbnails       *feedThumbnailCache
}

// NewFeedHandler membuat instance baru FeedHandler menggunakan SQL database dan driver.
func NewFeedHandler(db *sql.DB, driverName string) *FeedHandler {
	repo := feedinfra.NewSQLFeedRepository(db, driverName)
	return NewFeedHandlerWithService(feed.NewFeedService(repo))
}

// NewFeedHandlerWithService membuat instance FeedHandler dengan FeedService yang telah diinjeksi.
func NewFeedHandlerWithService(service *feed.FeedService) *FeedHandler {
	return &FeedHandler{
		feedService:   service,
		accessLimit:   ratelimit.NewIPRateLimiter(30, time.Minute),
		profileLimit:  ratelimit.NewIPRateLimiter(60, time.Minute),
		timelineLimit: ratelimit.NewIPRateLimiter(90, time.Minute),
	}
}

func writeFeedJSON(w http.ResponseWriter, code int, data interface{}) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func writeFeedError(w http.ResponseWriter, code int, message string) {
	writeFeedJSON(w, code, map[string]string{"error": message})
}

// HandleFeedRoot menangani endpoint /api/feed (GET: timeline linimasa, POST: buat postingan baru).
func (h *FeedHandler) HandleFeedRoot(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Feed-Privacy") != "1" {
		r = r.WithContext(feed.WithLegacyClient(r.Context()))
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeFeedError(w, http.StatusUnauthorized, "Sesi tidak valid atau telah berakhir")
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.listTimeline(w, r, claims)
	case http.MethodPost:
		h.createPost(w, r, claims)
	default:
		writeFeedError(w, http.StatusMethodNotAllowed, "Method tidak diizinkan")
	}
}

// RouteFeedRequest mengarahkan sub-path /api/feed/{id}... ke handler aksi yang sesuai.
func (h *FeedHandler) RouteFeedRequest(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Feed-Privacy") != "1" {
		r = r.WithContext(feed.WithLegacyClient(r.Context()))
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeFeedError(w, http.StatusUnauthorized, "Sesi tidak valid atau telah berakhir")
		return
	}

	rawPath := strings.TrimPrefix(r.URL.Path, "/api/feed/")
	rawPath = strings.Trim(rawPath, "/")
	if rawPath == "" {
		h.HandleFeedRoot(w, r)
		return
	}

	if rawPath == "access" && r.Method == http.MethodPost {
		if !h.accessLimit.Allow(claims.TenantID + ":" + claims.UserID) {
			writeFeedError(w, 429, "Coba lagi nanti")
			return
		}
		var input struct {
			IDs []string `json:"ids"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&input) != nil || len(input.IDs) == 0 || len(input.IDs) > 400 {
			writeFeedError(w, 400, "Daftar tidak valid")
			return
		}
		for _, id := range input.IDs {
			if id == "" || len(id) > 64 {
				writeFeedError(w, 400, "ID tidak valid")
				return
			}
		}
		ids, err := h.feedService.VisibleIDs(r.Context(), claims.TenantID, claims.UserID, input.IDs)
		if err != nil {
			writeFeedError(w, 503, "Akses belum dapat diperiksa")
			return
		}
		writeFeedJSON(w, 200, map[string]any{"ids": ids})
		return
	}
	parts := strings.Split(rawPath, "/")
	if len(parts) == 2 && parts[0] == "authors" {
		h.listAuthorPosts(w, r, claims, parts[1])
		return
	}
	postID := parts[0]

	// 1. /api/feed/{id}
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			h.getPost(w, r, claims, postID)
		case http.MethodDelete:
			h.deletePost(w, r, claims, postID)
		default:
			writeFeedError(w, http.StatusMethodNotAllowed, "Method tidak diizinkan")
		}
		return
	}

	// 2. /api/feed/{id}/{action}
	if len(parts) == 3 && (parts[1] == "media" || parts[1] == "thumbnail") && r.Method == http.MethodGet {
		h.serveImage(w, r, claims, postID, parts[2], parts[1] == "thumbnail")
		return
	}
	if len(parts) != 2 {
		writeFeedError(w, 404, "Endpoint tidak ditemukan")
		return
	}
	action := parts[1]
	switch action {
	case "like":
		if r.Method == http.MethodPost {
			h.toggleLike(w, r, claims, postID)
		} else {
			writeFeedError(w, http.StatusMethodNotAllowed, "Method tidak diizinkan")
		}
	case "comments":
		switch r.Method {
		case http.MethodGet:
			h.listComments(w, r, claims, postID)
		case http.MethodPost:
			h.createComment(w, r, claims, postID)
		default:
			writeFeedError(w, http.StatusMethodNotAllowed, "Method tidak diizinkan")
		}
	default:
		writeFeedError(w, http.StatusNotFound, "Endpoint tidak ditemukan")
	}
}

func (h *FeedHandler) listAuthorPosts(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, authorID string) {
	if r.Method != http.MethodGet {
		writeFeedError(w, http.StatusMethodNotAllowed, "Method tidak diizinkan")
		return
	}
	if !h.profileLimit.Allow(claims.TenantID + ":" + claims.UserID) {
		writeFeedError(w, http.StatusTooManyRequests, "Coba lagi nanti")
		return
	}
	cursor := r.URL.Query().Get("before")
	if len(authorID) > 64 || strings.ContainsRune(authorID, 0) || !feed.ValidAuthorPostsCursor(cursor) {
		writeFeedError(w, http.StatusBadRequest, "Parameter profil tidak valid")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	preview := r.URL.Query().Get("view") == "preview"
	resp, err := h.feedService.ListAuthorPosts(r.Context(), claims.TenantID, claims.UserID, authorID, cursor, limit, preview)
	if err != nil {
		writeFeedError(w, http.StatusServiceUnavailable, "Postingan belum dapat dimuat")
		return
	}
	if preview {
		items := make([]feed.ProfilePostPreview, 0, len(resp.Posts))
		for _, post := range resp.Posts {
			items = append(items, h.profilePostPreview(r, post))
		}
		writeFeedJSON(w, http.StatusOK, feed.AuthorPostPreviewsResponse{
			Posts: items, NextCursor: resp.NextCursor, HasMore: resp.HasMore, Total: resp.Total,
		})
		return
	}
	for _, post := range resp.Posts {
		h.projectMedia(r, post)
	}
	writeFeedJSON(w, http.StatusOK, resp)
}

// listTimeline mengambil linimasa postingan ber-cursor.
func (h *FeedHandler) listTimeline(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims) {
	if h.timelineLimit != nil && !h.timelineLimit.Allow(claims.TenantID+":"+claims.UserID) {
		writeFeedError(w, http.StatusTooManyRequests, "Coba lagi nanti")
		return
	}
	tab := r.URL.Query().Get("tab")
	sort := r.URL.Query().Get("sort")
	seed := r.URL.Query().Get("seed")
	if len(seed) > 128 {
		writeFeedError(w, 400, "Seed tidak valid")
		return
	}
	before := r.URL.Query().Get("before")
	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	offset := 0
	if offsetStr != "" {
		off, err := strconv.Atoi(offsetStr)
		if err != nil || off < 0 || off > feed.MaxTimelineOffset {
			writeFeedError(w, http.StatusBadRequest, "Parameter offset tidak valid")
			return
		}
		offset = off
	}

	resp, err := h.feedService.ListTimeline(r.Context(), claims.TenantID, claims.UserID, tab, sort, seed, before, offset, limit)
	if err != nil {
		if errors.Is(err, feed.ErrInvalidTimelineParam) {
			writeFeedError(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("[Feed] gagal mengambil linimasa: %v", err)
		writeFeedError(w, http.StatusInternalServerError, "Gagal mengambil linimasa")
		return
	}

	for _, post := range resp.Posts {
		h.projectMedia(r, post)
	}
	writeFeedJSON(w, http.StatusOK, resp)
}

// createPost membuat postingan baru.
func (h *FeedHandler) createPost(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims) {
	var input feed.CreatePostInput
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeFeedError(w, http.StatusBadRequest, "Payload request tidak valid")
		return
	}

	systemRole := claims.SystemRole
	if systemRole == "" {
		systemRole = "user"
	}

	if len(input.MediaURLs) > 0 && !(systemRole == feed.SystemRoleWuzzAdmin && input.PostType == feed.PostTypeAnnouncement) {
		if feed.LegacyClient(r.Context()) {
			writeFeedError(w, 400, "Perbarui aplikasi untuk mengunggah foto Feed")
			return
		}
		if !h.ownsImages(r, claims, input.MediaURLs) {
			writeFeedError(w, 400, "Lampiran Feed tidak valid")
			return
		}
	}
	post, err := h.feedService.CreatePost(r.Context(), claims.TenantID, claims.UserID, systemRole, input)
	if err != nil {
		switch {
		case errors.Is(err, feed.ErrContentEmpty), errors.Is(err, feed.ErrContentTooLong), errors.Is(err, feed.ErrTooManyMedia), errors.Is(err, feed.ErrInvalidMediaURL):
			writeFeedError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, feed.ErrMediaVerificationUnavailable):
			writeFeedError(w, http.StatusServiceUnavailable, err.Error())
		default:
			log.Printf("[Feed] gagal membuat postingan: %v", err)
			writeFeedError(w, http.StatusInternalServerError, "Gagal membuat postingan")
		}
		return
	}

	h.projectMedia(r, post)
	writeFeedJSON(w, http.StatusCreated, post)
}

// getPost mengambil postingan tunggal beserta author.
func (h *FeedHandler) getPost(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	post, err := h.feedService.GetPostByID(r.Context(), claims.TenantID, postID, claims.UserID)
	if err != nil {
		if errors.Is(err, feed.ErrPostNotFound) {
			writeFeedError(w, http.StatusNotFound, "Postingan tidak ditemukan")
			return
		}
		log.Printf("[Feed] gagal mengambil postingan: %v", err)
		writeFeedError(w, http.StatusInternalServerError, "Gagal mengambil postingan")
		return
	}
	h.projectMedia(r, post)
	writeFeedJSON(w, http.StatusOK, post)
}

// deletePost menghapus postingan (otorisasi author atau moderator).
func (h *FeedHandler) deletePost(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	systemRole := claims.SystemRole
	if systemRole == "" {
		systemRole = "user"
	}

	err := h.feedService.DeletePost(r.Context(), claims.TenantID, postID, claims.UserID, systemRole)
	if err != nil {
		switch {
		case errors.Is(err, feed.ErrPostNotFound):
			writeFeedError(w, http.StatusNotFound, "Postingan tidak ditemukan")
		case errors.Is(err, feed.ErrUnauthorizedAction):
			writeFeedError(w, http.StatusForbidden, "Anda tidak memiliki hak akses untuk menghapus postingan ini")
		default:
			log.Printf("[Feed] gagal menghapus postingan: %v", err)
			writeFeedError(w, http.StatusInternalServerError, "Gagal menghapus postingan")
		}
		return
	}

	writeFeedJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "Postingan berhasil dihapus",
	})
}

// toggleLike melakukan switch suka / batal suka secara atomic.
func (h *FeedHandler) toggleLike(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	res, err := h.feedService.ToggleLike(r.Context(), claims.TenantID, postID, claims.UserID)
	if err != nil {
		if errors.Is(err, feed.ErrPostNotFound) {
			writeFeedError(w, http.StatusNotFound, "Postingan tidak ditemukan")
			return
		}
		log.Printf("[Feed] gagal mengubah status like: %v", err)
		writeFeedError(w, http.StatusInternalServerError, "Gagal mengubah status like")
		return
	}

	writeFeedJSON(w, http.StatusOK, res)
}

// createComment menambahkan komentar baru pada postingan.
func (h *FeedHandler) createComment(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var input feed.CreateCommentInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeFeedError(w, http.StatusBadRequest, "Payload request tidak valid")
		return
	}

	comment, err := h.feedService.CreateComment(r.Context(), claims.TenantID, postID, claims.UserID, input)
	if err != nil {
		switch {
		case errors.Is(err, feed.ErrPostNotFound):
			writeFeedError(w, http.StatusNotFound, "Postingan tidak ditemukan")
		case errors.Is(err, feed.ErrCommentsDisabled):
			writeFeedError(w, http.StatusForbidden, "Komentar dinonaktifkan untuk pengumuman ini")
		case errors.Is(err, feed.ErrCommentEmpty), errors.Is(err, feed.ErrCommentTooLong):
			writeFeedError(w, http.StatusBadRequest, err.Error())
		default:
			log.Printf("[Feed] gagal menambahkan komentar: %v", err)
			writeFeedError(w, http.StatusInternalServerError, "Gagal menambahkan komentar")
		}
		return
	}

	writeFeedJSON(w, http.StatusCreated, comment)
}

// listComments mengambil daftar komentar pada postingan ber-cursor.
func (h *FeedHandler) listComments(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, postID string) {
	before := r.URL.Query().Get("before")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	resp, err := h.feedService.ListComments(r.Context(), claims.TenantID, postID, claims.UserID, before, limit)
	if err != nil {
		if errors.Is(err, feed.ErrPostNotFound) {
			writeFeedError(w, http.StatusNotFound, "Postingan tidak ditemukan")
			return
		}
		log.Printf("[Feed] gagal mengambil komentar: %v", err)
		writeFeedError(w, http.StatusInternalServerError, "Gagal mengambil komentar")
		return
	}

	writeFeedJSON(w, http.StatusOK, resp)
}
