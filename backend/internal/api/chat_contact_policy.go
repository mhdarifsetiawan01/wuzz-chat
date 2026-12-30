package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func writeContactMessageError(w http.ResponseWriter, err error) {
	code, status := "CONTACT_POLICY_UNAVAILABLE", http.StatusServiceUnavailable
	if errors.Is(err, store.ErrContactRestricted) {
		code, status = "CONTACT_RESTRICTED", 403
	}
	if errors.Is(err, store.ErrContactRoom) {
		code, status = "NOT_FOUND", 404
	}
	if errors.Is(err, store.ErrMessageScope) {
		code, status = "MESSAGE_SCOPE_CONFLICT", 409
	}
	writeConnectionJSON(w, status, map[string]string{"error": "Kontak tidak tersedia", "code": code})
}

// ConversationAction handles only the new suffix; exact clear/pin routes remain intact.
func (h *ChatHandler) ConversationAction(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeConnectionError(w, 401, "Unauthorized")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/conversations/")
	parts := strings.Split(path, "/")
	if len(parts) == 3 && parts[0] != "" && parts[1] == "mentions" {
		switch parts[2] {
		case "unread":
			h.GetUnreadMentions(w, r, parts[0])
			return
		case "read":
			h.MarkMentionsRead(w, r, parts[0])
			return
		}
	}
	if len(parts) != 2 || parts[0] == "" || parts[1] != "reply-permission" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", "DELETE")
		w.WriteHeader(405)
		return
	}
	ctx := tenantshared.WithTenant(r.Context(), claims.TenantID)
	if err := h.service.RevokeReplyPermission(ctx, parts[0], claims.UserID); err != nil {
		writeContactMessageError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
