package api

import (
	"net/http"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

// Ready is startup-only and stays false until P7 cutover.
type CallHandler struct {
	Service *connection.CallService
	Ready   bool
	Limiter *ratelimit.IPRateLimiter
}

func (h *CallHandler) Prepare(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeConnectionError(w, 401, "Unauthorized")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if h == nil || !h.Ready || h.Service == nil {
		followError(w, connection.ErrContactUnavailable)
		return
	}
	ctx := tenantshared.WithTenant(r.Context(), claims.TenantID)
	if h.Limiter != nil && !h.Limiter.Allow(tenantshared.MustFromContext(ctx).TenantID()+":"+claims.UserID) {
		followError(w, connection.ErrRateLimitExceeded)
		return
	}
	var body struct {
		Target string `json:"target_user_id"`
	}
	if err := decodeFollowBody(w, r, &body); err != nil {
		followError(w, err)
		return
	}
	room, err := h.Service.Prepare(ctx, claims.UserID, body.Target)
	if err != nil {
		followError(w, err)
		return
	}
	writeConnectionJSON(w, http.StatusOK, map[string]string{"room_id": room})
}
