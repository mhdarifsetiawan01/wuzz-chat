package ws

import (
	"context"
	"errors"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"time"
)

func (h *Hub) dmContactPolicyEnabled() bool {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if checker, ok := ms.(interface{ DMContactPolicyEnabled() bool }); ok {
		return checker.DMContactPolicyEnabled()
	}
	return false
}

func (h *Hub) canSendContactTyping(tenant, room, actor string) bool {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if policy, ok := ms.(interface {
		CanSendContactTyping(context.Context, string, string, string) bool
	}); ok {
		return policy.CanSendContactTyping(context.Background(), tenant, room, actor)
	}
	return true
}

func (c *Client) sendContactSaveError(request string, err error) {
	code, content := "CONTACT_POLICY_UNAVAILABLE", "Gagal menyimpan pesan, silakan coba lagi"
	if errors.Is(err, store.ErrContactRestricted) {
		code, content = "CONTACT_RESTRICTED", "Kontak tidak tersedia"
	}
	if errors.Is(err, store.ErrContactRoom) {
		code, content = "NOT_FOUND", "Percakapan tidak tersedia"
	}
	if errors.Is(err, store.ErrMessageScope) {
		code, content = "MESSAGE_SCOPE_CONFLICT", "ID pesan tidak tersedia"
	}
	c.SafeSend(Message{Type: TypeSystem, From: "server", Code: code, Content: "ERROR: " + content, Timestamp: time.Now().UTC()})
	if request != "" {
		c.SafeSend(Message{Type: TypeAck, RequestID: request, Room: c.RoomID, Status: "error", Code: code, Content: content, Timestamp: time.Now().UTC()})
	}
}
