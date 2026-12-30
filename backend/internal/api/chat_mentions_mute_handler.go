package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// MuteConversation membisukan notifikasi push percakapan (Grup/DM) untuk user aktif.
// Gaya WhatsApp: pesan reguler & @all ditahan; @mention personal tetap masuk ke notification bar HP.
func (h *ChatHandler) MuteConversation(w http.ResponseWriter, r *http.Request) {
	h.setConversationNotifyMuted(w, r, true)
}

// UnmuteConversation menyalakan kembali notifikasi push percakapan untuk user aktif.
func (h *ChatHandler) UnmuteConversation(w http.ResponseWriter, r *http.Request) {
	h.setConversationNotifyMuted(w, r, false)
}

func (h *ChatHandler) setConversationNotifyMuted(w http.ResponseWriter, r *http.Request, muted bool) {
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
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeChatError(w, http.StatusBadRequest, "Format permintaan tidak valid")
			return
		}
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
		writeChatError(w, http.StatusBadRequest, "conversation_id wajib disertakan")
		return
	}

	muteStore, ok := h.userStore.(store.NotifyMuteStore)
	if !ok || muteStore == nil {
		writeChatError(w, http.StatusServiceUnavailable, "Layanan pengaturan notifikasi belum tersedia")
		return
	}

	if err := muteStore.SetConversationNotifyMuted(r.Context(), convID, claims.UserID, muted); err != nil {
		if errors.Is(err, store.ErrNotConversationMember) {
			writeChatError(w, http.StatusForbidden, "Anda bukan anggota percakapan ini")
			return
		}
		log.Printf("⚠️ [ChatAPI] SetConversationNotifyMuted gagal: %v", err)
		writeChatError(w, http.StatusInternalServerError, "Gagal memperbarui pengaturan notifikasi percakapan")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":         true,
		"conversation_id": convID,
		"is_notify_muted": muted,
	})
}

// GetUnreadMentions mengembalikan daftar ID pesan yang me-mention user dan belum dibaca di roomID (urut ASC).
func (h *ChatHandler) GetUnreadMentions(w http.ResponseWriter, r *http.Request, roomID string) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	mentionStore, ok := h.messageStore.(store.MentionStore)
	if !ok || mentionStore == nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"room_id":              roomID,
			"unread_mention_count": 0,
			"message_ids":          []string{},
		})
		return
	}

	ids, err := mentionStore.GetUnreadMentionMessageIDs(r.Context(), roomID, claims.UserID, 100)
	if err != nil {
		if errors.Is(err, store.ErrNotConversationMember) {
			writeChatError(w, http.StatusForbidden, "Anda bukan anggota percakapan ini")
			return
		}
		log.Printf("⚠️ [ChatAPI] GetUnreadMentions gagal: %v", err)
		writeChatError(w, http.StatusInternalServerError, "Gagal memuat daftar mention")
		return
	}
	if ids == nil {
		ids = []string{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"room_id":              roomID,
		"unread_mention_count": len(ids),
		"message_ids":          ids,
	})
}

// MarkMentionsRead menandai satu atau lebih pesan mention di roomID sebagai terbaca dan mengembalikan sisa count.
func (h *ChatHandler) MarkMentionsRead(w http.ResponseWriter, r *http.Request, roomID string) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		MessageIDs []string `json:"message_ids"`
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeChatError(w, http.StatusBadRequest, "Format permintaan tidak valid")
			return
		}
	}

	mentionStore, ok := h.messageStore.(store.MentionStore)
	if !ok || mentionStore == nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success":              true,
			"room_id":              roomID,
			"unread_mention_count": 0,
		})
		return
	}

	remaining, err := mentionStore.MarkMentionsRead(r.Context(), roomID, claims.UserID, req.MessageIDs)
	if err != nil {
		if errors.Is(err, store.ErrNotConversationMember) {
			writeChatError(w, http.StatusForbidden, "Anda bukan anggota percakapan ini")
			return
		}
		log.Printf("⚠️ [ChatAPI] MarkMentionsRead gagal: %v", err)
		writeChatError(w, http.StatusInternalServerError, "Gagal memperbarui status baca mention")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":              true,
		"room_id":              roomID,
		"unread_mention_count": remaining,
	})
}
