package ws

import (
	"context"
	"time"
)

// Authorization is the linearization point for a new offer. No call state,
// recipient event, broker publication or push work exists before it succeeds.
// Later setting changes do not tear down an already admitted/answered session.
func (h *Hub) authorizeCallOffer(room string, msg Message, sender string) bool {
	if h.privacyChecker == nil {
		return true // Legacy in-memory harness; SQL application wiring installs a checker.
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	allowed, code := h.privacyChecker.IsCallAllowed(ctx, msg.TenantID, msg.From, room)
	if allowed {
		return true
	}
	switch code {
	case "NOT_FOUND", "CONTACT_POLICY_UNAVAILABLE", "CONTACT_RESTRICTED":
	default:
		code = "CONTACT_RESTRICTED"
	}
	// Only the initiating socket receives rejection. In particular, do not send
	// this through BroadcastRoom (which would cancel/push to the recipient).
	h.mu.RLock()
	defer h.mu.RUnlock()
	if c, ok := h.findClientLocked(sender); ok && c.ID == msg.From && c.getTenantID() == msg.TenantID {
		c.rejectCallOffer(msg.ID, room, code)
	}
	return false
}

func (c *Client) rejectCallOffer(id, room, code string) {
	c.SafeSend(Message{ID: id, Type: TypeCallReject, Room: room,
		From: "server", TenantID: c.getTenantID(), Code: code,
		Content: "Kontak tidak tersedia", Timestamp: time.Now().UTC()})
}
