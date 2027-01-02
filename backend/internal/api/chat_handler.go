package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	authzinfra "github.com/bms-del112/wuzz-chat/internal/authz/infra"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	"github.com/bms-del112/wuzz-chat/internal/messaging"
	messaginginfra "github.com/bms-del112/wuzz-chat/internal/messaging/infra"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
	"github.com/google/uuid"
)

type ChatHandler struct {
	followHandler *FollowHandler
	userStore     store.UserStore
	messageStore  store.MessageStore
	service       *messaging.MessageService
	authSvc       *authz.AuthService
	hub           *ws.Hub
	connSvc       *connection.ConnectionService
	stickerGate   ws.StickerGate
}

func (h *ChatHandler) SetFollowHandler(f *FollowHandler) { h.followHandler = f }

// SetStickerGate menyuntikkan validator stiker (termasuk PRO gate) untuk jalur REST ForwardMessage.
func (h *ChatHandler) SetStickerGate(g ws.StickerGate) { h.stickerGate = g }

func NewChatHandler(us store.UserStore, ms store.MessageStore) *ChatHandler {
	repo := messaginginfra.NewSQLMessagingRepository(ms, us)
	service := messaging.NewMessageService(repo, repo, repo, nil)
	var authSvc *authz.AuthService
	if us != nil {
		authRepo := authzinfra.NewSQLAuthRepository(us, nil, nil, nil, nil)
		authSvc = authz.NewAuthService(authRepo, nil)
	}
	return &ChatHandler{
		userStore:    us,
		messageStore: ms,
		service:      service,
		authSvc:      authSvc,
	}
}

// NewChatHandlerWithService membuat ChatHandler dengan injeksi MessageService dan AuthService.
func NewChatHandlerWithService(service *messaging.MessageService, us store.UserStore, ms store.MessageStore, authSvc ...*authz.AuthService) *ChatHandler {
	if service == nil && (us != nil || ms != nil) {
		repo := messaginginfra.NewSQLMessagingRepository(ms, us)
		service = messaging.NewMessageService(repo, repo, repo, nil)
	}
	var aSvc *authz.AuthService
	if len(authSvc) > 0 && authSvc[0] != nil {
		aSvc = authSvc[0]
	} else if us != nil {
		authRepo := authzinfra.NewSQLAuthRepository(us, nil, nil, nil, nil)
		aSvc = authz.NewAuthService(authRepo, nil)
	}
	return &ChatHandler{
		service:      service,
		userStore:    us,
		messageStore: ms,
		authSvc:      aSvc,
	}
}

// SetAuthService menyuntikkan AuthService ke ChatHandler.
func (h *ChatHandler) SetAuthService(authSvc *authz.AuthService) {
	h.authSvc = authSvc
}

// SetMessageService menyuntikkan MessageService ke ChatHandler.
func (h *ChatHandler) SetMessageService(service *messaging.MessageService) {
	h.service = service
	if h.hub != nil && service != nil {
		service.SetBroadcaster(h.hub)
	}
}

func (h *ChatHandler) SetHub(hub *ws.Hub) {
	h.hub = hub
	if h.service != nil {
		h.service.SetBroadcaster(hub)
	}
}

// SetConnectionService menyuntikkan ConnectionService untuk validasi pertemanan pada akun privat.
func (h *ChatHandler) SetConnectionService(connSvc *connection.ConnectionService) {
	h.connSvc = connSvc
}

// SearchUsers mencari user lain untuk diajak chat.
// writeChatError menulis {"error": message} sebagai JSON yang di-escape dengan benar. Pesan galat dari service bisa
// mengandung tanda kutip atau garis miring terbalik, jadi jangan menyusun JSON dengan penggabungan string.
func writeChatError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func (h *ChatHandler) SearchUsers(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]authz.UserSummary{})
		return
	}

	if h.authSvc != nil {
		users, err := h.authSvc.SearchUsers(r.Context(), query, claims.UserID)
		if err != nil {
			http.Error(w, `{"error":"Gagal mencari user"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(users)
		return
	}

	users, err := h.userStore.SearchUsers(query, claims.UserID)
	if err != nil {
		http.Error(w, `{"error":"Gagal mencari user"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(users)
}

// GetConversations mengembalikan daftar obrolan aktif milik user saat ini.
func (h *ChatHandler) GetConversations(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	conversations, err := h.service.GetConversations(r.Context(), claims.UserID)
	if err != nil {
		http.Error(w, `{"error":"Gagal mengambil daftar percakapan"}`, http.StatusInternalServerError)
		return
	}
	if conversations == nil {
		conversations = []messaging.Conversation{}
	}
	// Isi status online real-time lawan bicara DM secara O(1) dari RAM Hub (0 query database).
	if h.hub != nil {
		tenantID := claims.TenantID
		if tenantID == "" {
			tenantID = "default"
		}
		for i := range conversations {
			if conversations[i].Type == "direct" && conversations[i].PeerID != "" {
				conversations[i].PeerOnline = h.hub.IsUserOnline(conversations[i].PeerID, tenantID)
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(conversations)
}

// StartDirectChat membuat atau membuka direct conversation dengan user lain.
func (h *ChatHandler) StartDirectChat(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		TargetUserID string `json:"target_user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TargetUserID == "" {
		http.Error(w, `{"error":"target_user_id wajib diisi"}`, http.StatusBadRequest)
		return
	}

	// Guard Akun Privat (Milestone M-Mobile-10)
	// Jika akun target bersifat privat, inisiasi direct chat HANYA boleh jika sudah saling berteman (status accepted).
	if h.followHandler != nil && h.followHandler.Ready && h.followHandler.Service != nil {
		rel, err := h.followHandler.Service.Status(tenantshared.WithTenant(r.Context(), claims.TenantID), claims.UserID, req.TargetUserID)
		if err != nil {
			followError(w, err)
			return
		}
		if !rel.CanSendDM {
			writeContactMessageError(w, store.ErrContactRestricted)
			return
		}
	} else if h.userStore != nil && h.connSvc != nil && claims.UserID != req.TargetUserID {
		targetUser, err := h.userStore.GetUserByID(req.TargetUserID)
		if err == nil && targetUser != nil && targetUser.IsPrivateAccount {
			isFriend, err := h.connSvc.IsFriend(r.Context(), claims.TenantID, claims.UserID, req.TargetUserID)
			if err != nil || !isFriend {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error": "Akun ini privat. Anda harus berteman terlebih dahulu untuk mengirim pesan.",
				})
				return
			}
		}
	}

	roomID, err := h.service.StartDirectChat(r.Context(), claims.UserID, req.TargetUserID)
	if err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			http.Error(w, `{"error":"Pengguna tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error":"Gagal membuat direct conversation"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"room_id": roomID,
	})
}

// ClearConversation membersihkan percakapan untuk user saat ini (Delete for Me).
func (h *ChatHandler) ClearConversation(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var conversationID string
	conversationID = strings.TrimSpace(r.URL.Query().Get("id"))
	if conversationID == "" {
		conversationID = strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	}
	if conversationID == "" && r.Body != nil {
		var req struct {
			ConversationID string `json:"conversation_id"`
			ID             string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.ConversationID != "" {
			conversationID = req.ConversationID
		} else if req.ID != "" {
			conversationID = req.ID
		}
	}

	if conversationID == "" {
		http.Error(w, `{"error":"parameter id atau conversation_id wajib diisi"}`, http.StatusBadRequest)
		return
	}

	if err := h.service.ClearConversation(tenantshared.WithTenant(r.Context(), claims.TenantID), conversationID, claims.UserID); err != nil {
		if active, ok := h.messageStore.(interface{ DMContactPolicyEnabled() bool }); ok && active.DMContactPolicyEnabled() {
			writeContactMessageError(w, err)
			return
		}
		if errors.Is(err, store.ErrContactRoom) || errors.Is(err, store.ErrContactUnavailable) {
			writeContactMessageError(w, err)
			return
		}
		if strings.Contains(err.Error(), "Akses ditolak") {
			writeChatError(w, http.StatusForbidden, err.Error())
			return
		}
		if strings.Contains(err.Error(), "tidak ditemukan") {
			http.Error(w, `{"error":"Percakapan tidak ditemukan","code":"CONVERSATION_NOT_FOUND"}`, http.StatusNotFound)
			return
		}
		writeChatError(w, http.StatusInternalServerError, "Gagal menghapus percakapan")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Percakapan berhasil dibersihkan untuk akun Anda",
		"id":      conversationID,
	})
}

// GetUserProfile mengambil profil publik user lain berdasarkan ID atau username.
func (h *ChatHandler) GetUserProfile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	userID := strings.TrimSpace(r.URL.Query().Get("id"))
	username := strings.TrimSpace(r.URL.Query().Get("username"))

	if userID == "" && username == "" {
		http.Error(w, `{"error":"parameter id atau username wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	if h.authSvc != nil {
		profile, err := h.authSvc.GetUserProfile(r.Context(), userID, username)
		if err != nil || profile == nil {
			http.Error(w, `{"error":"User tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if h.followHandler.profileCounts(w, r, claims.UserID, profile.ID, profile) {
			return
		}
		_ = json.NewEncoder(w).Encode(profile)
		return
	}

	var user *store.User
	var err error

	callerTenant := tenantshared.MustFromContext(r.Context()).TenantID()

	if userID != "" {
		user, err = h.userStore.GetUserByID(userID)
		if err == nil && user != nil && user.TenantID != callerTenant {
			user = nil
			err = store.ErrUserNotFound
		}
	} else if username != "" {
		cleanUsername := strings.TrimPrefix(username, "@")
		user, err = h.userStore.GetUserByUsernameWithContext(r.Context(), cleanUsername)
		if err != nil {
			user, err = h.userStore.GetUserByUsernameOrDisplayNameWithContext(r.Context(), cleanUsername)
		}
	}

	if err != nil || user == nil {
		http.Error(w, `{"error":"User tidak ditemukan"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if h.followHandler.profileCounts(w, r, claims.UserID, user.ID, user) {
		return
	}
	_ = json.NewEncoder(w).Encode(user)
}

// GetUserPublicKey mengembalikan public_key milik user.
// Tanpa JWT: hanya mengizinkan ?id=<uuid> eksak pada tenant "default" (untuk E2EE Service Worker).
// Lookup berdasarkan username/display_name atau tenant non-default wajib menyertakan JWT valid.
func (h *ChatHandler) GetUserPublicKey(w http.ResponseWriter, r *http.Request) {
	claims, hasAuth := auth.GetUserFromContext(r.Context())
	rawID := strings.TrimSpace(r.URL.Query().Get("id"))
	rawUsername := strings.TrimSpace(r.URL.Query().Get("username"))

	if !hasAuth {
		if rawID == "" || rawUsername != "" {
			http.Error(w, `{"error":"Autentikasi wajib untuk pencarian kunci publik berdasarkan username"}`, http.StatusUnauthorized)
			return
		}
		if _, err := uuid.Parse(rawID); err != nil {
			http.Error(w, `{"error":"Parameter id harus berupa UUID valid"}`, http.StatusBadRequest)
			return
		}
		if h.userStore == nil {
			http.Error(w, `{"error":"User tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		user, err := h.userStore.GetUserByID(rawID)
		if err != nil || user == nil || (user.TenantID != "" && user.TenantID != "default") {
			http.Error(w, `{"error":"User tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"user_id":    user.ID,
			"public_key": user.PublicKey,
		})
		return
	}

	id := rawID
	if id == "" {
		id = rawUsername
	}
	if id == "" {
		http.Error(w, `{"error":"id atau username wajib diisi"}`, http.StatusBadRequest)
		return
	}

	cleanID := strings.TrimPrefix(id, "@")
	if h.authSvc != nil {
		ctx := r.Context()
		if claims.TenantID != "" {
			ctx = tenantshared.WithTenant(ctx, claims.TenantID)
		}
		profile, err := h.authSvc.GetUserProfile(ctx, cleanID, cleanID)
		if err != nil || profile == nil {
			http.Error(w, `{"error":"User tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"user_id":    profile.ID,
			"public_key": profile.PublicKey,
		})
		return
	}

	user, err := h.userStore.GetUserByID(cleanID)
	if err != nil || user == nil {
		user, err = h.userStore.GetUserByUsername(cleanID)
		if err != nil || user == nil {
			user, err = h.userStore.GetUserByUsernameOrDisplayName(cleanID)
		}
	}

	if err != nil || user == nil || (claims.TenantID != "" && user.TenantID != "" && user.TenantID != claims.TenantID) {
		http.Error(w, `{"error":"User tidak ditemukan"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"user_id":    user.ID,
		"public_key": user.PublicKey,
	})
}

// DeleteMessage menghapus pesan spesifik (Delete for Me atau Delete for Everyone).
func (h *ChatHandler) DeleteMessage(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		MessageID         string `json:"message_id"`
		ID                string `json:"id"`
		Type              string `json:"type"`
		DeleteType        string `json:"delete_type"`
		DeleteForEveryone bool   `json:"delete_for_everyone"`
	}

	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	msgID := req.MessageID
	if msgID == "" {
		msgID = req.ID
	}
	if msgID == "" {
		msgID = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	if msgID == "" {
		msgID = strings.TrimSpace(r.URL.Query().Get("message_id"))
	}
	if !req.DeleteForEveryone {
		delType := strings.ToLower(strings.TrimSpace(req.Type))
		if delType == "" {
			delType = strings.ToLower(strings.TrimSpace(req.DeleteType))
		}
		if delType == "" {
			delType = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
		}
		if delType == "for_everyone" || delType == "delete_for_everyone" ||
			r.URL.Query().Get("for_everyone") == "true" || r.URL.Query().Get("delete_for_everyone") == "true" {
			req.DeleteForEveryone = true
		}
	}

	if msgID == "" {
		http.Error(w, `{"error":"message_id atau id wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	_, err := h.service.DeleteMessage(r.Context(), messaging.DeleteMessageInput{
		MessageID:         msgID,
		UserID:            claims.UserID,
		DeleteForEveryone: req.DeleteForEveryone,
	})
	if err != nil {
		errMsg := err.Error()
		if errors.Is(err, messaging.ErrNotFound) || strings.Contains(errMsg, "tidak ditemukan") {
			writeChatError(w, http.StatusNotFound, errMsg)
			return
		}
		if errors.Is(err, messaging.ErrForbidden) || strings.Contains(errMsg, "bukan anggota") {
			writeChatError(w, http.StatusForbidden, errMsg)
			return
		}
		if strings.Contains(errMsg, "lebih dari 1 menit") || strings.Contains(errMsg, "hanya pengirim") {
			writeChatError(w, http.StatusBadRequest, errMsg)
			return
		}
		writeChatError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menghapus pesan. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":             true,
		"message_id":          msgID,
		"delete_for_everyone": req.DeleteForEveryone,
		"message":             "Pesan berhasil dihapus",
	})
}

// EditMessage mengedit isi pesan dalam window 15 menit (hanya pengirim).
func (h *ChatHandler) EditMessage(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		MessageID  string `json:"message_id"`
		ID         string `json:"id"`
		NewContent string `json:"new_content"`
		Content    string `json:"content"`
	}

	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	msgID := req.MessageID
	if msgID == "" {
		msgID = req.ID
	}
	if msgID == "" {
		msgID = strings.TrimSpace(r.URL.Query().Get("id"))
	}
	if msgID == "" {
		msgID = strings.TrimSpace(r.URL.Query().Get("message_id"))
	}

	newContent := strings.TrimSpace(req.NewContent)
	if newContent == "" {
		newContent = strings.TrimSpace(req.Content)
	}

	if msgID == "" {
		http.Error(w, `{"error":"message_id atau id wajib disertakan"}`, http.StatusBadRequest)
		return
	}
	if newContent == "" {
		http.Error(w, `{"error":"new_content atau content tidak boleh kosong"}`, http.StatusBadRequest)
		return
	}

	updatedMsg, err := h.service.EditMessage(r.Context(), messaging.EditMessageInput{
		MessageID: msgID,
		UserID:    claims.UserID,
		Content:   newContent,
	})
	if err != nil {
		errMsg := err.Error()
		if errors.Is(err, messaging.ErrForbidden) || errors.Is(err, messaging.ErrTargetRoomExpired) {
			writeChatError(w, http.StatusForbidden, errMsg)
			return
		}
		if errors.Is(err, messaging.ErrNotFound) || strings.Contains(errMsg, "tidak ditemukan") {
			writeChatError(w, http.StatusNotFound, errMsg)
			return
		}
		if strings.Contains(errMsg, "15 menit") || strings.Contains(errMsg, "hanya pengirim") || strings.Contains(errMsg, "tidak dapat diedit") || strings.Contains(errMsg, "tidak boleh kosong") || strings.Contains(errMsg, "terlalu panjang") {
			writeChatError(w, http.StatusBadRequest, errMsg)
			return
		}
		writeChatError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal mengedit pesan. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":     true,
		"message_id":  msgID,
		"new_content": updatedMsg.Content,
		"is_edited":   true,
		"edited_at":   updatedMsg.EditedAt,
		"message":     "Pesan berhasil diedit",
	})
}

// ForwardMessage meneruskan pesan ke 1 sampai 5 percakapan sekaligus.
func (h *ChatHandler) ForwardMessage(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		MessageID        string   `json:"message_id"`
		ID               string   `json:"id"`
		TargetRoomIDs    []string `json:"target_room_ids"`
		PlaintextContent string   `json:"plaintext_content"` // plaintext override agar tidak copy ciphertext E2EE dari room asal
	}

	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	msgID := strings.TrimSpace(req.MessageID)
	if msgID == "" {
		msgID = strings.TrimSpace(req.ID)
	}

	if msgID == "" {
		http.Error(w, `{"error":"message_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}
	if len(req.TargetRoomIDs) == 0 {
		http.Error(w, `{"error":"target_room_ids minimal 1 percakapan"}`, http.StatusBadRequest)
		return
	}
	if len(req.TargetRoomIDs) > 5 {
		http.Error(w, `{"error":"maksimal meneruskan pesan ke 5 percakapan sekaligus"}`, http.StatusBadRequest)
		return
	}

	// Enforce server-side Sticker PRO Gate & canonical fallback when forwarding sticker messages via REST.
	if h.messageStore != nil {
		if srcMsg, srcErr := h.messageStore.GetMessageByID(msgID); srcErr == nil && srcMsg != nil && strings.EqualFold(strings.TrimSpace(srcMsg.MediaType), "sticker") {
			if h.stickerGate == nil {
				writeChatError(w, http.StatusNotFound, "Stiker tidak tersedia")
				return
			}
			if _, gateErr := h.stickerGate.ResolveForSend(r.Context(), claims.TenantID, claims.UserID, srcMsg.FileName); gateErr != nil {
				if errors.Is(gateErr, ws.ErrStickerProRequired) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					_ = json.NewEncoder(w).Encode(map[string]string{
						"code":  "STICKER_PRO_REQUIRED",
						"error": "Stiker ini khusus pelanggan Paket PRO",
					})
					return
				}
				writeChatError(w, http.StatusNotFound, "Stiker tidak tersedia")
				return
			}
			req.PlaintextContent = "[Stiker]"
		}
	}

	forwardedMsgs, err := h.service.ForwardMessage(tenantshared.WithTenant(r.Context(), claims.TenantID), messaging.ForwardMessageInput{
		SourceMessageID:  msgID,
		SenderID:         claims.UserID,
		SenderNickname:   claims.Username,
		TargetRoomIDs:    req.TargetRoomIDs,
		PlaintextContent: req.PlaintextContent,
	})
	if err != nil {
		if errors.Is(err, store.ErrContactRestricted) || errors.Is(err, store.ErrContactRoom) || errors.Is(err, store.ErrContactUnavailable) || errors.Is(err, store.ErrMessageScope) {
			writeContactMessageError(w, err)
			return
		}
		errMsg := err.Error()
		if errors.Is(err, messaging.ErrTargetRoomExpired) {
			writeChatError(w, http.StatusForbidden, errMsg)
			return
		}
		if errors.Is(err, messaging.ErrNotFound) || strings.Contains(errMsg, "tidak ditemukan") {
			writeChatError(w, http.StatusNotFound, errMsg)
			return
		}
		if errors.Is(err, messaging.ErrForbidden) || strings.Contains(errMsg, "bukan anggota") {
			writeChatError(w, http.StatusForbidden, errMsg)
			return
		}
		if strings.Contains(errMsg, "maksimal") || strings.Contains(errMsg, "minimal") || strings.Contains(errMsg, "wajib") || strings.Contains(errMsg, "tidak boleh kosong") || strings.Contains(errMsg, "tidak dapat meneruskan") {
			writeChatError(w, http.StatusBadRequest, errMsg)
			return
		}
		if active, ok := h.messageStore.(interface{ DMContactPolicyEnabled() bool }); ok && active.DMContactPolicyEnabled() {
			writeContactMessageError(w, err)
			return
		}
		writeChatError(w, http.StatusInternalServerError, "Gagal meneruskan pesan")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":  true,
		"messages": forwardedMsgs,
		"message":  "Pesan berhasil diteruskan",
	})
}

// PinConversation menandai percakapan sebagai pinned untuk user aktif.
func (h *ChatHandler) PinConversation(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		ConversationID string `json:"conversation_id"`
		ID             string `json:"id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	convID := strings.TrimSpace(req.ConversationID)
	if convID == "" {
		convID = strings.TrimSpace(req.ID)
	}
	if convID == "" {
		convID = strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	}
	if convID == "" {
		convID = strings.TrimSpace(r.URL.Query().Get("id"))
	}

	if convID == "" {
		http.Error(w, `{"error":"conversation_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	if err := h.service.PinConversation(r.Context(), convID, claims.UserID); err != nil {
		writeChatError(w, http.StatusBadRequest, safePublicError(err, "Permintaan tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":         true,
		"conversation_id": convID,
		"is_pinned":       true,
		"message":         "Percakapan berhasil disematkan",
	})
}

// UnpinConversation melepas status pinned percakapan untuk user aktif.
func (h *ChatHandler) UnpinConversation(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		ConversationID string `json:"conversation_id"`
		ID             string `json:"id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	convID := strings.TrimSpace(req.ConversationID)
	if convID == "" {
		convID = strings.TrimSpace(req.ID)
	}
	if convID == "" {
		convID = strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	}
	if convID == "" {
		convID = strings.TrimSpace(r.URL.Query().Get("id"))
	}

	if convID == "" {
		http.Error(w, `{"error":"conversation_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	if err := h.service.UnpinConversation(r.Context(), convID, claims.UserID); err != nil {
		writeChatError(w, http.StatusBadRequest, safePublicError(err, "Permintaan tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":         true,
		"conversation_id": convID,
		"is_pinned":       false,
		"message":         "Sematkan percakapan berhasil dilepas",
	})
}

// PinMessage menyematkan pesan dalam percakapan (maksimal 3 pesan per room).
func (h *ChatHandler) PinMessage(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		ConversationID string `json:"conversation_id"`
		RoomID         string `json:"room_id"`
		MessageID      string `json:"message_id"`
		ID             string `json:"id"`
		DurationHours  int    `json:"duration_hours"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	convID := strings.TrimSpace(req.ConversationID)
	if convID == "" {
		convID = strings.TrimSpace(req.RoomID)
	}
	msgID := strings.TrimSpace(req.MessageID)
	if msgID == "" {
		msgID = strings.TrimSpace(req.ID)
	}

	if convID == "" || msgID == "" {
		http.Error(w, `{"error":"conversation_id dan message_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	pin, err := h.service.PinMessage(r.Context(), messaging.PinMessageInput{
		ConversationID: convID,
		MessageID:      msgID,
		UserID:         claims.UserID,
		DurationHours:  req.DurationHours,
	})
	if err != nil {
		if strings.Contains(err.Error(), "bukan anggota") {
			writeChatError(w, http.StatusForbidden, err.Error())
			return
		}
		writeChatError(w, http.StatusBadRequest, safePublicError(err, "Permintaan tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"pinned":  pin,
		"message": "Pesan berhasil disematkan",
	})
}

// UnpinMessage melepas sematan pesan dalam percakapan.
func (h *ChatHandler) UnpinMessage(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		ConversationID string `json:"conversation_id"`
		RoomID         string `json:"room_id"`
		MessageID      string `json:"message_id"`
		ID             string `json:"id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	convID := strings.TrimSpace(req.ConversationID)
	if convID == "" {
		convID = strings.TrimSpace(req.RoomID)
	}
	if convID == "" {
		convID = strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	}
	if convID == "" {
		convID = strings.TrimSpace(r.URL.Query().Get("room_id"))
	}

	msgID := strings.TrimSpace(req.MessageID)
	if msgID == "" {
		msgID = strings.TrimSpace(req.ID)
	}
	if msgID == "" {
		msgID = strings.TrimSpace(r.URL.Query().Get("message_id"))
	}
	if msgID == "" {
		msgID = strings.TrimSpace(r.URL.Query().Get("id"))
	}

	if convID == "" || msgID == "" {
		http.Error(w, `{"error":"conversation_id dan message_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	err := h.service.UnpinMessage(r.Context(), messaging.UnpinMessageInput{
		ConversationID: convID,
		MessageID:      msgID,
		UserID:         claims.UserID,
	})
	if err != nil {
		if strings.Contains(err.Error(), "bukan anggota") {
			writeChatError(w, http.StatusForbidden, err.Error())
			return
		}
		writeChatError(w, http.StatusBadRequest, safePublicError(err, "Permintaan tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"message": "Sematan pesan berhasil dilepas",
	})
}

// GetPinnedMessages mengambil daftar pesan tersemat dalam room.
func (h *ChatHandler) GetPinnedMessages(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	convID := strings.TrimSpace(r.URL.Query().Get("room_id"))
	if convID == "" {
		convID = strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	}
	if convID == "" {
		http.Error(w, `{"error":"room_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	pins, err := h.service.GetPinnedMessages(r.Context(), convID, claims.UserID)
	if err != nil {
		if strings.Contains(err.Error(), "bukan anggota") {
			writeChatError(w, http.StatusForbidden, err.Error())
			return
		}
		writeChatError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memuat data percakapan. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"pinned":  pins,
	})
}

// SearchMessages mencari riwayat pesan teks dalam ruang obrolan (Sub-8.3.E).
func (h *ChatHandler) SearchMessages(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	roomID := strings.TrimSpace(r.URL.Query().Get("room_id"))
	if roomID == "" {
		roomID = strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		query = strings.TrimSpace(r.URL.Query().Get("query"))
	}

	if roomID == "" {
		http.Error(w, `{"error":"room_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}
	if query == "" {
		http.Error(w, `{"error":"query pencarian (q) wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	results, err := h.service.SearchMessages(r.Context(), roomID, claims.UserID, query, limit)
	if err != nil {
		if strings.Contains(err.Error(), "bukan anggota") {
			writeChatError(w, http.StatusForbidden, err.Error())
			return
		}
		writeChatError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memuat data percakapan. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":  true,
		"messages": results,
		"count":    len(results),
	})
}

// UpdateReceipt memproses laporan tanda terima pesan (delivered / read) dari background service worker atau REST client.
func (h *ChatHandler) UpdateReceipt(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req struct {
		MessageID string `json:"message_id"`
		RoomID    string `json:"room_id"`
		Status    string `json:"status"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	req.MessageID = strings.TrimSpace(req.MessageID)
	req.RoomID = strings.TrimSpace(req.RoomID)
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))

	if req.RoomID == "" || (req.Status != "delivered" && req.Status != "read") {
		http.Error(w, `{"error":"Field room_id dan status valid ('delivered'|'read') wajib diisi"}`, http.StatusBadRequest)
		return
	}

	err := h.service.UpdateReceipt(r.Context(), messaging.UpdateReceiptInput{
		MessageID: req.MessageID,
		RoomID:    req.RoomID,
		UserID:    claims.UserID,
		Status:    req.Status,
	})
	if err != nil {
		if strings.Contains(err.Error(), "Akses ditolak") {
			writeChatError(w, http.StatusForbidden, err.Error())
			return
		}
		writeChatError(w, http.StatusBadRequest, safePublicError(err, "Permintaan tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": true,
		"status":  req.Status,
	})
}

// GetMessages mengambil riwayat pesan dalam suatu ruang obrolan (REST endpoint GET /api/messages).
// Mendukung query param: room_id (wajib), limit (opsional, default 50), before (opsional cursor timestamp RFC3339/ISO8601).
func (h *ChatHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	roomID := strings.TrimSpace(r.URL.Query().Get("room_id"))
	if roomID == "" {
		roomID = strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	}
	if roomID == "" {
		http.Error(w, `{"error":"room_id wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	// Targeted forum context extends the existing history contract; normal history is unchanged.
	if messageID := strings.TrimSpace(r.URL.Query().Get("message_id")); messageID != "" {
		messages, err := h.service.GetMessageContext(r.Context(), roomID, claims.UserID, messageID)
		if errors.Is(err, store.ErrSourceUnavailable) {
			http.Error(w, `{"error":"Pesan sumber sudah tidak tersedia. Kutipan tersimpan sebagai bagian audit Memori."}`, http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, `{"error":"Gagal memuat konteks pesan."}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(messages)
		return
	}

	// Targeted room context untuk fitur jump-to-mention di grup reguler / DM (tidak menyentuh kontrak sub_* di atas).
	if aroundID := strings.TrimSpace(r.URL.Query().Get("around_message_id")); aroundID != "" {
		reader, ok := h.messageStore.(store.RoomMessageContextReader)
		if !ok || reader == nil {
			http.Error(w, `{"error":"Konteks pesan tidak tersedia."}`, http.StatusNotFound)
			return
		}
		ctx := tenantshared.WithTenant(r.Context(), claims.TenantID)
		messages, err := reader.GetRoomMessageContext(ctx, roomID, claims.UserID, aroundID)
		if errors.Is(err, store.ErrNotConversationMember) {
			http.Error(w, `{"error":"Anda bukan anggota percakapan ini."}`, http.StatusForbidden)
			return
		}
		if errors.Is(err, store.ErrMessageNotFound) {
			http.Error(w, `{"error":"Pesan tidak ditemukan."}`, http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, `{"error":"Gagal memuat konteks pesan."}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(messages)
		return
	}

	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	var messages []messaging.Message
	var err error

	beforeStr := strings.TrimSpace(r.URL.Query().Get("before"))
	if beforeStr != "" {
		var beforeTime time.Time
		beforeTime, err = time.Parse(time.RFC3339Nano, beforeStr)
		if err != nil {
			beforeTime, err = time.Parse(time.RFC3339, beforeStr)
		}
		if err != nil {
			http.Error(w, `{"error":"format cursor before tidak valid, gunakan RFC3339/ISO8601"}`, http.StatusBadRequest)
			return
		}

		if h.service != nil {
			messages, err = h.service.GetRoomHistoryBefore(r.Context(), roomID, claims.UserID, beforeTime, limit)
		} else {
			messages, err = h.messageStore.GetRoomHistoryBefore(roomID, claims.UserID, beforeTime, limit)
		}
	} else {
		if h.service != nil {
			messages, err = h.service.GetRoomHistory(r.Context(), roomID, claims.UserID, limit)
		} else {
			messages, err = h.messageStore.GetRoomHistoryForUser(roomID, claims.UserID, limit)
		}
	}

	if err != nil {
		if strings.Contains(err.Error(), "bukan anggota") {
			writeChatError(w, http.StatusForbidden, err.Error())
			return
		}
		writeChatError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal memuat data percakapan. Silakan coba lagi."))
		return
	}

	if messages == nil {
		messages = []messaging.Message{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(messages)
}
