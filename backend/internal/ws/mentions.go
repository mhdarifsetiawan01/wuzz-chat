package ws

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

const maxMentionsPerMessage = 25

// sanitizeAndCheckMentions memvalidasi daftar mention dari klien secara fail-closed:
// - Membatasi maks 50 entri per pesan untuk mencegah amplifikasi kueri DB / DoS.
// - Mengizinkan token "all" hanya pada grup reguler (grp_*) dengan cooldown per (roomID, senderID).
// - Membuang senderID (pengirim tidak men-tag diri sendiri) dan menduplikasi entri.
// - Memverifikasi keanggotaan room untuk setiap UUID bila h.roomAuth terpasang.
// Mengembalikan (sanitized, cooldownExceeded).
func (h *Hub) sanitizeAndCheckMentions(roomID, senderID string, rawMentions []string) ([]string, bool) {
	if len(rawMentions) == 0 {
		return nil, false
	}
	if len(rawMentions) > maxMentionsPerMessage {
		rawMentions = rawMentions[:maxMentionsPerMessage]
	}
	roomID = strings.TrimSpace(roomID)
	senderID = strings.TrimSpace(senderID)
	isGroup := strings.HasPrefix(roomID, "grp_")

	wantAll := false
	seen := make(map[string]struct{}, len(rawMentions))
	valid := make([]string, 0, len(rawMentions))

	for _, raw := range rawMentions {
		mUID := strings.TrimSpace(raw)
		if mUID == "" {
			continue
		}
		if strings.EqualFold(mUID, store.MentionAllToken) {
			if isGroup {
				wantAll = true
			}
			continue
		}
		if mUID == senderID {
			continue
		}
		if _, dup := seen[mUID]; dup {
			continue
		}
		if h.roomAuth != nil {
			isAuth, err := h.roomAuth.IsUserInConversation(roomID, mUID)
			if err != nil || !isAuth {
				continue
			}
		}
		seen[mUID] = struct{}{}
		valid = append(valid, mUID)
	}

	if wantAll {
		if !h.tryConsumeMentionAllCooldown(roomID, senderID) {
			return nil, true
		}
		valid = append([]string{store.MentionAllToken}, valid...)
	}

	return valid, false
}

// tryConsumeMentionAllCooldown memeriksa dan mencatat cooldown @all secara atomik per (roomID, senderID).
func (h *Hub) tryConsumeMentionAllCooldown(roomID, senderID string) bool {
	h.mentionAllMu.Lock()
	defer h.mentionAllMu.Unlock()

	if h.mentionAllCooldown == nil {
		h.mentionAllCooldown = make(map[string]time.Time)
	}
	ttl := h.mentionAllCooldownTTL
	if ttl <= 0 {
		ttl = defaultMentionAllTTL
	}

	now := time.Now()
	if len(h.mentionAllCooldown) > mentionAllCooldownMax {
		for k, ts := range h.mentionAllCooldown {
			if now.Sub(ts) >= ttl {
				delete(h.mentionAllCooldown, k)
			}
		}
		// Batas keras bila semua masih aktif agar memori tetap terikat
		if len(h.mentionAllCooldown) > mentionAllCooldownMax {
			clear(h.mentionAllCooldown)
		}
	}

	key := roomID + "|" + senderID
	if last, exists := h.mentionAllCooldown[key]; exists && now.Sub(last) < ttl {
		return false
	}
	h.mentionAllCooldown[key] = now
	return true
}

// recordMessageMentions mencatat entri message_mentions secara persisten bila messageStore mendukung store.MentionStore.
func (h *Hub) recordMessageMentions(roomID, msgID, senderID string, mentions []string, createdAt time.Time) {
	if len(mentions) == 0 || roomID == "" || msgID == "" {
		return
	}
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return
	}
	mentionStore, ok := ms.(store.MentionStore)
	if !ok {
		return
	}

	includeAll := false
	directIDs := make([]string, 0, len(mentions))
	for _, m := range mentions {
		clean := strings.TrimSpace(m)
		if clean == "" || clean == senderID {
			continue
		}
		if strings.EqualFold(clean, store.MentionAllToken) {
			if strings.HasPrefix(roomID, "grp_") {
				includeAll = true
			}
			continue
		}
		directIDs = append(directIDs, clean)
	}
	if !includeAll && len(directIDs) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := mentionStore.RecordMessageMentions(ctx, store.MentionRecordInput{
		RoomID:        roomID,
		MessageID:     msgID,
		SenderID:      senderID,
		DirectUserIDs: directIDs,
		IncludeAll:    includeAll,
		CreatedAt:     createdAt,
	}); err != nil {
		log.Printf("[Hub %s] gagal mencatat message_mentions untuk %s/%s: %v", h.nodeID[:8], roomID, msgID, err)
	}
}
