package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/voice"
)

type VoiceHandler struct {
	svc *voice.Service
}

func NewVoiceHandler(svc *voice.Service) *VoiceHandler {
	return &VoiceHandler{svc: svc}
}

func writeVoiceJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeVoiceErr(w http.ResponseWriter, status int, code, msg string) {
	writeVoiceJSON(w, status, map[string]string{
		"error":   msg,
		"code":    code,
		"message": msg,
	})
}

func mapVoiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrVoiceTenant):
		writeVoiceErr(w, http.StatusNotFound, "not_available", err.Error())
	case errors.Is(err, store.ErrVoiceDisabled):
		writeVoiceErr(w, http.StatusForbidden, "voice_disabled", err.Error())
	case errors.Is(err, live.ErrProviderNotConfigured):
		writeVoiceErr(w, http.StatusServiceUnavailable, "voice_provider_not_configured", err.Error())
	case errors.Is(err, store.ErrGroupNotFound), errors.Is(err, store.ErrVoiceNotFound):
		writeVoiceErr(w, http.StatusNotFound, "voice_not_found", err.Error())
	case errors.Is(err, store.ErrVoiceForbidden):
		writeVoiceErr(w, http.StatusForbidden, "voice_forbidden", err.Error())
	case errors.Is(err, store.ErrVoiceKicked):
		writeVoiceErr(w, http.StatusForbidden, "voice_kicked", err.Error())
	case errors.Is(err, store.ErrVoiceTicketRequired):
		writeVoiceErr(w, http.StatusPaymentRequired, "ticket_required", err.Error())
	case errors.Is(err, store.ErrVoiceGroupBusy):
		writeVoiceErr(w, http.StatusConflict, "voice_group_busy", err.Error())
	case errors.Is(err, store.ErrVoiceUserBusy):
		writeVoiceErr(w, http.StatusConflict, "voice_user_busy", err.Error())
	case errors.Is(err, store.ErrGroupPendingDeletion):
		writeVoiceErr(w, http.StatusConflict, "group_pending_deletion", err.Error())
	case errors.Is(err, store.ErrVoiceLiveConflict):
		writeVoiceErr(w, http.StatusConflict, "voice_live_conflict", err.Error())
	case errors.Is(err, store.ErrVoiceFull):
		writeVoiceErr(w, http.StatusConflict, "voice_room_full", err.Error())
	case errors.Is(err, store.ErrVoiceAlreadyEnded):
		writeVoiceErr(w, http.StatusConflict, "voice_already_ended", err.Error())
	case errors.Is(err, store.ErrVoiceExtendCapReached):
		writeVoiceErr(w, http.StatusConflict, "voice_extend_cap_reached", err.Error())
	case errors.Is(err, store.ErrVoiceGlobalLimit):
		writeVoiceErr(w, http.StatusServiceUnavailable, "voice_global_limit", err.Error())
	case errors.Is(err, store.ErrIdempotencyKeyMissing):
		writeVoiceErr(w, http.StatusBadRequest, "idempotency_key_required", err.Error())
	case errors.Is(err, store.ErrInsufficientStars):
		writeVoiceErr(w, http.StatusPaymentRequired, "insufficient_stars", err.Error())
	case errors.Is(err, store.ErrStarsDebt):
		writeVoiceErr(w, http.StatusPaymentRequired, "stars_debt", err.Error())
	case errors.Is(err, store.ErrCreatorBlocked):
		writeVoiceErr(w, http.StatusForbidden, "creator_blocked", err.Error())
	case errors.Is(err, store.ErrCreatorNotEligible):
		writeVoiceErr(w, http.StatusForbidden, "creator_not_eligible", err.Error())
	case errors.Is(err, store.ErrVoiceRateLimited):
		writeVoiceErr(w, http.StatusTooManyRequests, "voice_rate_limited", err.Error())
	case errors.Is(err, store.ErrVoiceDailyQuotaExceeded):
		writeVoiceErr(w, http.StatusForbidden, "voice_daily_quota_exceeded", err.Error())
	case errors.Is(err, store.ErrVoiceSpeakerCapReached):
		writeVoiceErr(w, http.StatusConflict, "voice_speaker_cap_reached", err.Error())
	case errors.Is(err, store.ErrPaidPriceOutOfRange), errors.Is(err, store.ErrVoiceSettingsInvalid):
		writeVoiceErr(w, http.StatusBadRequest, "voice_invalid_request", err.Error())
	default:
		writeVoiceErr(w, http.StatusInternalServerError, "voice_internal_error", "gagal memproses permintaan obrolan suara")
	}
}

func decodeVoiceJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		writeVoiceErr(w, http.StatusBadRequest, "invalid_json", "body JSON tidak valid")
		return false
	}
	return true
}

// HandleConfig melayani GET /api/voice/config.
func (h *VoiceHandler) HandleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeVoiceErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	cfg, err := h.svc.GetPublicConfig(r.Context(), claims.TenantID, claims.UserID, strings.TrimSpace(r.URL.Query().Get("group_id")))
	if err != nil {
		mapVoiceError(w, err)
		return
	}
	writeVoiceJSON(w, http.StatusOK, cfg)
}

// HandleGroupVoiceRooms melayani /api/groups/{groupId}/voice-rooms dan /api/groups/{groupId}/voice-rooms/active.
func (h *VoiceHandler) HandleGroupVoiceRooms(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeVoiceErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/groups/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 || parts[1] != "voice-rooms" {
		writeVoiceErr(w, http.StatusNotFound, "not_found", "rute tidak ditemukan")
		return
	}
	groupID := parts[0]

	if len(parts) == 3 && parts[2] == "active" {
		if r.Method != http.MethodGet {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		info, err := h.svc.GetActiveByGroup(r.Context(), claims.TenantID, groupID, claims.UserID)
		if err != nil {
			mapVoiceError(w, err)
			return
		}
		if info == nil {
			writeVoiceJSON(w, http.StatusOK, map[string]any{"active": false, "room": nil})
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]any{
			"active":       true,
			"room":         info.Room,
			"has_ticket":   info.HasTicket,
			"can_manage":   info.CanManage,
			"participants": info.Participants,
		})
		return
	}

	if len(parts) == 2 && r.Method == http.MethodPost {
		var req struct {
			Title            string `json:"title"`
			Mode             string `json:"mode"`
			IsPaid           bool   `json:"is_paid"`
			TicketPriceStars int    `json:"ticket_price_stars"`
			SupportsStandby  bool   `json:"supports_standby"`
		}
		if !decodeVoiceJSON(w, r, &req) {
			return
		}
		res, err := h.svc.StartRoom(r.Context(), voice.StartVoiceInput{
			TenantID:         claims.TenantID,
			GroupID:          groupID,
			ActorID:          claims.UserID,
			Title:            req.Title,
			Mode:             req.Mode,
			IsPaid:           req.IsPaid,
			TicketPriceStars: req.TicketPriceStars,
			SupportsStandby:  req.SupportsStandby,
		})
		if err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusCreated, res)
		return
	}

	writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
}

// HandleVoiceRoomAction melayani /api/voice-rooms/{id}/...
func (h *VoiceHandler) HandleVoiceRoomAction(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeVoiceErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/voice-rooms/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 || parts[0] == "" {
		writeVoiceErr(w, http.StatusNotFound, "not_found", "rute ruang suara tidak ditemukan")
		return
	}
	roomID := parts[0]
	action := parts[1]

	if len(parts) == 4 && parts[1] == "participants" {
		targetUserID := parts[2]
		subAction := parts[3]
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		switch subAction {
		case "speak":
			var req struct {
				Allow bool `json:"allow"`
			}
			if !decodeVoiceJSON(w, r, &req) {
				return
			}
			if err := h.svc.SetParticipantSpeak(r.Context(), claims.TenantID, roomID, claims.UserID, targetUserID, req.Allow); err != nil {
				mapVoiceError(w, err)
				return
			}
			writeVoiceJSON(w, http.StatusOK, map[string]bool{"ok": true})
		case "mute":
			if err := h.svc.MuteParticipant(r.Context(), claims.TenantID, roomID, claims.UserID, targetUserID); err != nil {
				mapVoiceError(w, err)
				return
			}
			writeVoiceJSON(w, http.StatusOK, map[string]bool{"ok": true})
		case "kick":
			var req struct {
				AllowRejoin bool `json:"allow_rejoin"`
			}
			if !decodeVoiceJSON(w, r, &req) {
				return
			}
			if err := h.svc.KickParticipant(r.Context(), claims.TenantID, roomID, claims.UserID, targetUserID, req.AllowRejoin); err != nil {
				mapVoiceError(w, err)
				return
			}
			writeVoiceJSON(w, http.StatusOK, map[string]any{"ok": true, "allow_rejoin": req.AllowRejoin})
		default:
			writeVoiceErr(w, http.StatusNotFound, "not_found", "aksi peserta tidak dikenal")
		}
		return
	}

	if len(parts) != 2 {
		writeVoiceErr(w, http.StatusNotFound, "not_found", "rute ruang suara tidak ditemukan")
		return
	}

	switch action {
	case "participants":
		if r.Method != http.MethodGet {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		list, err := h.svc.ListParticipants(r.Context(), claims.TenantID, roomID, claims.UserID)
		if err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]any{"participants": list})
	case "join":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		var req struct {
			SupportsStandby bool `json:"supports_standby"`
		}
		if !decodeVoiceJSON(w, r, &req) {
			return
		}
		res, err := h.svc.JoinRoom(r.Context(), claims.TenantID, roomID, claims.UserID, req.SupportsStandby)
		if err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, res)
	case "leave":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		if err := h.svc.LeaveRoom(r.Context(), claims.TenantID, roomID, claims.UserID); err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case "activity":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		if err := h.svc.ReportActivity(r.Context(), claims.TenantID, roomID, claims.UserID); err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case "end":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		ended, err := h.svc.EndRoom(r.Context(), claims.TenantID, roomID, claims.UserID, store.VoiceEndHost, false)
		if err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]any{"room": ended})
	case "tickets":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		res, err := h.svc.BuyTicket(r.Context(), claims.TenantID, roomID, claims.UserID, idemKey)
		if err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, res)
	case "extend":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		res, err := h.svc.ExtendDuration(r.Context(), claims.TenantID, roomID, claims.UserID, idemKey)
		if err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, res)
	case "raise-hand":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		var req struct {
			Raised bool `json:"raised"`
		}
		if !decodeVoiceJSON(w, r, &req) {
			return
		}
		if err := h.svc.RaiseHand(r.Context(), claims.TenantID, roomID, claims.UserID, req.Raised); err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case "mute-all":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		if err := h.svc.MuteAll(r.Context(), claims.TenantID, roomID, claims.UserID); err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case "unmute-all":
		if r.Method != http.MethodPost {
			writeVoiceErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		if err := h.svc.UnmuteAll(r.Context(), claims.TenantID, roomID, claims.UserID); err != nil {
			mapVoiceError(w, err)
			return
		}
		writeVoiceJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeVoiceErr(w, http.StatusNotFound, "not_found", "aksi ruang suara tidak dikenal")
	}
}
