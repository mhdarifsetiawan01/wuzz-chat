package ws

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// Event WebSocket khusus Exclusive Group Live Streaming V1.
const (
	TypeLiveStarted      MessageType = "live_started"
	TypeLivePaused       MessageType = "live_paused"
	TypeLiveResumed      MessageType = "live_resumed"
	TypeLiveEnded        MessageType = "live_ended"
	TypeLiveViewerCount  MessageType = "live_viewer_count"
	TypeLiveChatMessage  MessageType = "live_chat_message"
	TypeLiveGiftSent     MessageType = "live_gift_sent"
	TypeLiveStageUpdated MessageType = "live_stage_updated"
	TypeLiveKicked       MessageType = "live_kicked"
)

// LiveChatValidator memvalidasi pesan live_chat_message ephemeral dari klien sebelum disiarkan ke grup/ruang Live.
type LiveChatValidator func(ctx context.Context, liveID, userID, tenantID, content string) (groupID, senderName, sanitized string, err error)

// BroadcastLiveSessionEvent menyiarkan perubahan status sesi Live ke seluruh anggota grup yang sedang aktif di Hub.
func BroadcastLiveSessionEvent(hub *Hub, evType MessageType, sess *store.LiveSession, reason string) {
	if hub == nil || sess == nil {
		return
	}
	BroadcastLivePayloadEvent(hub, sess.GroupID, sess.TenantID, evType, map[string]any{
		"live_id":                 sess.ID,
		"group_id":                sess.GroupID,
		"host_user_id":            sess.HostUserID,
		"creator_id":              sess.CreatorID,
		"title":                   sess.Title,
		"status":                  sess.Status,
		"is_paid":                 sess.IsPaid,
		"ticket_price_stars":      sess.TicketPriceStars,
		"current_viewers":         sess.CurrentViewers,
		"peak_viewers":            sess.PeakViewers,
		"active_duration_seconds": sess.ActiveDurationSeconds,
		"total_ticket_stars":      sess.TotalTicketStars,
		"total_gift_stars":        sess.TotalGiftStars,
		"reason":                  reason,
	})
}

// BroadcastLivePayloadEvent menyiarkan event Live ber-payload JSON (Gift, Stage, Kick, Live Chat) secara ephemeral.
func BroadcastLivePayloadEvent(hub *Hub, groupID, tenantID string, evType MessageType, data map[string]any) {
	if hub == nil || strings.TrimSpace(groupID) == "" || data == nil {
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	if strings.TrimSpace(tenantID) == "" {
		tenantID = store.LiveTenantDefault
	}
	msg := Message{
		ID:        "lvmsg_" + uuid.NewString(),
		Type:      evType,
		Room:      groupID,
		TenantID:  tenantID,
		Content:   string(payload),
		Timestamp: time.Now().UTC(),
	}
	// Saring penerima untuk event live chat/gift/stage agar viewer tanpa tiket atau ter-kick tidak menerimanya (MED-09).
	if evType == TypeLiveChatMessage || evType == TypeLiveGiftSent || evType == TypeLiveStageUpdated {
		if filter := hub.getLiveEventAccessFilter(); filter != nil {
			liveID, _ := data["live_id"].(string)
			if liveID != "" {
				cache := make(map[string]bool)
				hub.BroadcastRoomFiltered(groupID, msg, "", func(userID string) bool {
					if allowed, ok := cache[userID]; ok {
						return allowed
					}
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					allowed := filter(ctx, liveID, userID)
					cancel()
					cache[userID] = allowed
					return allowed
				})
				return
			}
		}
	}
	hub.BroadcastRoom(groupID, msg, "")
}

func safeLiveChatErrorMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, store.ErrLiveNotFound),
		errors.Is(err, store.ErrLiveAlreadyEnded),
		errors.Is(err, store.ErrLiveNotActive),
		errors.Is(err, store.ErrLiveForbidden),
		errors.Is(err, store.ErrLiveBanned),
		errors.Is(err, store.ErrLiveChatMuted),
		errors.Is(err, store.ErrLiveTicketRequired),
		errors.Is(err, store.ErrLiveTenant),
		errors.Is(err, store.ErrLiveSettingsInvalid),
		errors.Is(err, store.ErrLiveRateLimited):
		return err.Error(), true
	default:
		return "Gagal memproses komentar live, coba lagi sebentar.", false
	}
}

// onLiveChatMessage menangani event TypeLiveChatMessage dari klien secara ephemeral (tanpa simpan ke tabel messages).
func (c *Client) onLiveChatMessage(msg Message) {
	validator := c.hub.getLiveChatValidator()
	if validator == nil {
		c.sendError("Live chat belum tersedia")
		return
	}
	liveID := strings.TrimPrefix(strings.TrimSpace(msg.Room), "live_room:")
	if liveID == "" || len(liveID) > 64 {
		c.sendError("ID sesi live tidak valid")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	groupID, senderName, sanitized, err := validator(ctx, liveID, c.ID, c.getTenantID(), msg.Content)
	if err != nil {
		safeMsg, isDomain := safeLiveChatErrorMessage(err)
		if !isDomain {
			log.Printf("[LiveChat] gagal validasi komentar user=%s live=%s: %v", safePrefix(c.ID, 8), safePrefix(liveID, 16), err)
		}
		c.sendError(safeMsg)
		return
	}
	if senderName == "" {
		senderName = c.Nickname
	}
	BroadcastLivePayloadEvent(c.hub, groupID, c.getTenantID(), TypeLiveChatMessage, map[string]any{
		"live_id":     liveID,
		"group_id":    groupID,
		"sender_id":   c.ID,
		"sender_name": senderName,
		"content":     sanitized,
	})
}

// BuildLiveRecapContent menyusun teks kartu rekap singkat untuk disimpan ke linimasa grup saat Live berakhir.
func BuildLiveRecapContent(sess *store.LiveSession) string {
	if sess == nil {
		return ""
	}
	mins := sess.ActiveDurationSeconds / 60
	secs := sess.ActiveDurationSeconds % 60
	totalStars := sess.TotalTicketStars + sess.TotalGiftStars
	if totalStars > 0 {
		return fmt.Sprintf("🎥 Live selesai: %s · Durasi %02d:%02d · Puncak %d penonton · %d ⭐", sess.Title, mins, secs, sess.PeakViewers, totalStars)
	}
	return fmt.Sprintf("🎥 Live selesai: %s · Durasi %02d:%02d · Puncak %d penonton", sess.Title, mins, secs, sess.PeakViewers)
}
