package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// handleDashboard melayani GET /api/lives/dashboard (Dashboard Manajemen Streaming untuk Creator/Host).
func (h *LiveHandler) handleDashboard(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims) {
	if r.Method != http.MethodGet {
		writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
	data, err := h.svc.GetDashboard(r.Context(), claims.UserID, claims.TenantID, store.LiveDashboardFilter{
		Status:     strings.TrimSpace(q.Get("status")),
		GroupID:    strings.TrimSpace(q.Get("group_id")),
		HostUserID: strings.TrimSpace(q.Get("host_user_id")),
		Limit:      limit,
	})
	if err != nil {
		mapLiveError(w, err)
		return
	}
	writeLiveJSON(w, http.StatusOK, data)
}

// HandleAdmin melayani seluruh endpoint Web Admin /api/admin/live/... (khusus wuzz_admin pada tenant default):
//   - GET|PUT /api/admin/live/settings
//   - GET|POST /api/admin/live/gifts
//   - PUT|DELETE /api/admin/live/gifts/{giftId}
//   - GET /api/admin/live/sessions
//   - POST /api/admin/live/sessions/{liveId}/force-end
func (h *LiveHandler) HandleAdmin(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeLiveErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	if claims.TenantID != "" && claims.TenantID != store.LiveTenantDefault {
		writeLiveErr(w, http.StatusNotFound, "not_available", store.ErrLiveTenant.Error())
		return
	}
	if !store.IsAdmin(claims.SystemRole) {
		writeLiveErr(w, http.StatusForbidden, "admin_required", "hanya administrator WuzzChat yang diizinkan")
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, "/api/admin/live/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeLiveErr(w, http.StatusNotFound, "not_found", "rute admin live tidak ditemukan")
		return
	}

	switch parts[0] {
	case "settings":
		h.handleAdminSettings(w, r, claims)
	case "gifts":
		h.handleAdminGifts(w, r, parts[1:])
	case "sessions":
		h.handleAdminSessions(w, r, claims, parts[1:])
	default:
		writeLiveErr(w, http.StatusNotFound, "not_found", "rute admin live tidak ditemukan")
	}
}

func (h *LiveHandler) handleAdminSettings(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims) {
	switch r.Method {
	case http.MethodGet:
		res, err := h.svc.AdminGetSettings(r.Context())
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, res)
	case http.MethodPut:
		r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
		var next store.LiveSettings
		if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
			writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON pengaturan tidak valid")
			return
		}
		saved, err := h.svc.AdminUpdateSettings(r.Context(), claims.UserID, next)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, map[string]any{"settings": saved})
	default:
		writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
	}
}

func (h *LiveHandler) handleAdminGifts(w http.ResponseWriter, r *http.Request, sub []string) {
	if len(sub) == 0 {
		switch r.Method {
		case http.MethodGet:
			gifts, err := h.svc.AdminListGifts(r.Context())
			if err != nil {
				mapLiveError(w, err)
				return
			}
			writeLiveJSON(w, http.StatusOK, map[string]any{"gifts": gifts})
		case http.MethodPost:
			r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
			var req store.LiveGift
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON gift tidak valid")
				return
			}
			saved, err := h.svc.AdminUpsertGift(r.Context(), req)
			if err != nil {
				mapLiveError(w, err)
				return
			}
			writeLiveJSON(w, http.StatusCreated, map[string]any{"gift": saved})
		default:
			writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		}
		return
	}

	if len(sub) == 1 {
		giftID := sub[0]
		switch r.Method {
		case http.MethodPut:
			r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
			var req store.LiveGift
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON gift tidak valid")
				return
			}
			req.ID = giftID
			saved, err := h.svc.AdminUpsertGift(r.Context(), req)
			if err != nil {
				mapLiveError(w, err)
				return
			}
			writeLiveJSON(w, http.StatusOK, map[string]any{"gift": saved})
		case http.MethodDelete:
			disabled, err := h.svc.AdminDisableGift(r.Context(), giftID)
			if err != nil {
				mapLiveError(w, err)
				return
			}
			writeLiveJSON(w, http.StatusOK, map[string]any{"gift": disabled})
		default:
			writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		}
		return
	}

	writeLiveErr(w, http.StatusNotFound, "not_found", "rute admin gift tidak ditemukan")
}

func (h *LiveHandler) handleAdminSessions(w http.ResponseWriter, r *http.Request, claims *auth.UserClaims, sub []string) {
	if len(sub) == 0 {
		if r.Method != http.MethodGet {
			writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		q := r.URL.Query()
		limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
		data, err := h.svc.AdminListSessions(r.Context(), strings.TrimSpace(q.Get("status")), limit)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, data)
		return
	}

	if len(sub) == 2 && sub[1] == "force-end" {
		if r.Method != http.MethodPost {
			writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		liveID := sub[0]
		sess, err := h.svc.EndLive(r.Context(), liveID, claims.UserID, true)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, map[string]any{"session": sess})
		return
	}

	writeLiveErr(w, http.StatusNotFound, "not_found", "rute admin sesi live tidak ditemukan")
}
