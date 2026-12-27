package api

import (
	"net/http"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/voice"
)

type AdminVoiceHandler struct {
	voiceStore *store.VoiceStore
	svc        *voice.Service
}

func NewAdminVoiceHandler(vs *store.VoiceStore, svc *voice.Service) *AdminVoiceHandler {
	return &AdminVoiceHandler{voiceStore: vs, svc: svc}
}

// HandleAdmin melayani seluruh endpoint Web Admin /api/admin/voice/... (khusus wuzz_admin pada tenant default):
//   - GET|PATCH /api/admin/voice/settings
//   - GET /api/admin/voice/rooms
//   - POST /api/admin/voice/rooms/{id}/end
func (h *AdminVoiceHandler) HandleAdmin(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeVoiceErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	if claims.TenantID != "" && claims.TenantID != store.VoiceTenantDefault {
		writeVoiceErr(w, http.StatusNotFound, "not_available", store.ErrVoiceTenant.Error())
		return
	}
	if !store.IsAdmin(claims.SystemRole) {
		writeVoiceErr(w, http.StatusForbidden, "admin_required", "hanya administrator WuzzChat yang diizinkan")
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, "/api/admin/voice/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeVoiceErr(w, http.StatusNotFound, "not_found", "rute admin obrolan suara tidak ditemukan")
		return
	}

	switch parts[0] {
	case "settings":
		switch r.Method {
		case http.MethodGet:
			cfg, err := h.voiceStore.GetSettings(r.Context())
			if err != nil {
				mapVoiceError(w, err)
				return
			}
			writeVoiceJSON(w, http.StatusOK, cfg)
		case http.MethodPatch, http.MethodPut:
			cfg, err := h.voiceStore.GetSettings(r.Context())
			if err != nil {
				mapVoiceError(w, err)
				return
			}
			if !decodeVoiceJSON(w, r, &cfg) {
				return
			}
			if err := h.voiceStore.UpdateSettings(r.Context(), cfg); err != nil {
				mapVoiceError(w, err)
				return
			}
			updated, _ := h.voiceStore.GetSettings(r.Context())
			writeVoiceJSON(w, http.StatusOK, updated)
		default:
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		}
	case "rooms":
		if len(parts) == 1 && r.Method == http.MethodGet {
			rooms, err := h.svc.ListActiveAdminRooms(r.Context(), 100)
			if err != nil {
				mapVoiceError(w, err)
				return
			}
			if rooms == nil {
				rooms = []store.VoiceRoom{}
			}
			writeVoiceJSON(w, http.StatusOK, map[string]any{"rooms": rooms})
			return
		}
		if len(parts) == 3 && parts[2] == "end" && r.Method == http.MethodPost {
			ended, err := h.svc.EndRoom(r.Context(), claims.TenantID, parts[1], claims.UserID, store.VoiceEndAdminForce, true)
			if err != nil {
				mapVoiceError(w, err)
				return
			}
			writeVoiceJSON(w, http.StatusOK, map[string]any{"room": ended})
			return
		}
		writeVoiceErr(w, http.StatusNotFound, "not_found", "rute admin ruang suara tidak ditemukan")
	default:
		writeVoiceErr(w, http.StatusNotFound, "not_found", "rute admin obrolan suara tidak ditemukan")
	}
}
