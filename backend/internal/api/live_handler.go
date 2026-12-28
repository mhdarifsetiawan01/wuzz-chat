package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// LiveHandler adalah transport HTTP untuk Exclusive Group Live Streaming V1.
//
//	GET  /api/live/config                 konfigurasi publik & katalog Gift aktif
//	POST /api/groups/{groupId}/lives      mulai sesi Live baru (Creator / Admin berizin)
//	GET  /api/groups/{groupId}/lives/active sesi Live aktif/jeda di grup
//	POST /api/lives/{liveId}/join         terbitkan token penonton LiveKit
//	POST /api/lives/{liveId}/pause        jeda sesi (ended_at=NULL, tutup media room)
//	POST /api/lives/{liveId}/resume       lanjutkan sesi terjeda (tiket lama tetap berlaku)
//	POST /api/lives/{liveId}/end          akhiri sesi permanen
//	POST /api/webhooks/livekit            webhook LiveKit terverifikasi JWT SHA-256
type LiveHandler struct {
	svc            *live.Service
	voiceVerifier  live.LiveMediaProvider
	voiceDedicated bool
	voiceWebhookFn func(ctx context.Context, ev *live.MediaWebhookEvent) error
}

func NewLiveHandler(svc *live.Service) *LiveHandler {
	return &LiveHandler{svc: svc}
}

func (h *LiveHandler) SetVoiceWebhookHandler(verifier live.LiveMediaProvider, dedicated bool, fn func(ctx context.Context, ev *live.MediaWebhookEvent) error) {
	h.voiceVerifier = verifier
	h.voiceDedicated = dedicated
	h.voiceWebhookFn = fn
}

func writeLiveJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeLiveErr(w http.ResponseWriter, status int, code, msg string) {
	writeLiveJSON(w, status, map[string]string{
		"error":   msg,
		"code":    code,
		"message": msg,
	})
}

func mapLiveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrLiveTenant):
		writeLiveErr(w, http.StatusNotFound, "not_available", err.Error())
	case errors.Is(err, store.ErrLiveDisabled):
		writeLiveErr(w, http.StatusForbidden, "live_disabled", err.Error())
	case errors.Is(err, live.ErrProviderNotConfigured):
		writeLiveErr(w, http.StatusServiceUnavailable, "live_provider_not_configured", err.Error())
	case errors.Is(err, store.ErrGroupNotFound), errors.Is(err, store.ErrLiveNotFound):
		writeLiveErr(w, http.StatusNotFound, "live_not_found", err.Error())
	case errors.Is(err, store.ErrLiveForbidden):
		writeLiveErr(w, http.StatusForbidden, "live_forbidden", err.Error())
	case errors.Is(err, store.ErrLiveBanned):
		writeLiveErr(w, http.StatusForbidden, "live_banned", err.Error())
	case errors.Is(err, store.ErrLiveTicketRequired):
		writeLiveErr(w, http.StatusPaymentRequired, "ticket_required", err.Error())
	case errors.Is(err, store.ErrLivePausedSlotLimit):
		writeLiveErr(w, http.StatusConflict, "paused_slot_limit_reached", err.Error())
	case errors.Is(err, store.ErrLiveGroupBusy):
		writeLiveErr(w, http.StatusConflict, "live_group_busy", err.Error())
	case errors.Is(err, store.ErrLiveViewerLimit):
		writeLiveErr(w, http.StatusConflict, "live_viewer_limit", err.Error())
	case errors.Is(err, store.ErrLiveGlobalLimit):
		writeLiveErr(w, http.StatusServiceUnavailable, "live_global_limit", err.Error())
	case errors.Is(err, store.ErrLiveAlreadyEnded):
		writeLiveErr(w, http.StatusConflict, "live_already_ended", err.Error())
	case errors.Is(err, store.ErrLiveNotActive):
		writeLiveErr(w, http.StatusConflict, "live_not_active", err.Error())
	case errors.Is(err, store.ErrLiveNotPaused):
		writeLiveErr(w, http.StatusConflict, "live_not_paused", err.Error())
	case errors.Is(err, store.ErrIdempotencyKeyMissing):
		writeLiveErr(w, http.StatusBadRequest, "idempotency_key_required", err.Error())
	case errors.Is(err, store.ErrInsufficientStars):
		writeLiveErr(w, http.StatusPaymentRequired, "insufficient_stars", err.Error())
	case errors.Is(err, store.ErrStarsDebt):
		writeLiveErr(w, http.StatusPaymentRequired, "stars_debt", err.Error())
	case errors.Is(err, store.ErrCreatorBlocked):
		writeLiveErr(w, http.StatusForbidden, "creator_blocked", err.Error())
	case errors.Is(err, store.ErrCreatorNotEligible):
		writeLiveErr(w, http.StatusForbidden, "creator_not_eligible", err.Error())
	case errors.Is(err, store.ErrLiveGiftNotFound):
		writeLiveErr(w, http.StatusNotFound, "live_gift_not_found", err.Error())
	case errors.Is(err, store.ErrLiveGiftInvalid):
		writeLiveErr(w, http.StatusBadRequest, "live_gift_invalid", err.Error())
	case errors.Is(err, store.ErrLiveSelfGift):
		writeLiveErr(w, http.StatusForbidden, "self_gift_forbidden", err.Error())
	case errors.Is(err, store.ErrLiveStageFull):
		writeLiveErr(w, http.StatusConflict, "live_stage_full", err.Error())
	case errors.Is(err, store.ErrLiveStageDisabled):
		writeLiveErr(w, http.StatusForbidden, "live_stage_disabled", err.Error())
	case errors.Is(err, store.ErrLiveChatMuted):
		writeLiveErr(w, http.StatusForbidden, "live_chat_muted", err.Error())
	case errors.Is(err, live.ErrLiveRateLimited):
		writeLiveErr(w, http.StatusTooManyRequests, "live_rate_limited", err.Error())
	case errors.Is(err, store.ErrPaidPriceOutOfRange), errors.Is(err, store.ErrLiveSettingsInvalid):
		writeLiveErr(w, http.StatusBadRequest, "live_invalid_request", err.Error())
	case errors.Is(err, live.ErrWebhookUnauthorized):
		writeLiveErr(w, http.StatusUnauthorized, "webhook_unauthorized", err.Error())
	default:
		writeLiveErr(w, http.StatusInternalServerError, "live_internal_error", "gagal memproses permintaan live streaming")
	}
}

// HandleConfig melayani GET /api/live/config.
func (h *LiveHandler) HandleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeLiveErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	cfg, err := h.svc.GetPublicConfig(r.Context(), claims.TenantID)
	if err != nil {
		mapLiveError(w, err)
		return
	}
	writeLiveJSON(w, http.StatusOK, cfg)
}

// HandleGroupLives melayani:
//   - POST /api/groups/{groupId}/lives
//   - GET  /api/groups/{groupId}/lives/active
func (h *LiveHandler) HandleGroupLives(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeLiveErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/groups/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 || parts[1] != "lives" {
		writeLiveErr(w, http.StatusNotFound, "not_found", "rute live grup tidak ditemukan")
		return
	}
	groupID := parts[0]

	if len(parts) == 2 && r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
		var req struct {
			Title            string `json:"title"`
			IsPaid           bool   `json:"is_paid"`
			TicketPriceStars int    `json:"ticket_price_stars"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON tidak valid")
			return
		}
		res, err := h.svc.StartLive(r.Context(), live.StartLiveInput{
			TenantID:         claims.TenantID,
			GroupID:          groupID,
			ActorID:          claims.UserID,
			Title:            req.Title,
			IsPaid:           req.IsPaid,
			TicketPriceStars: req.TicketPriceStars,
		})
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusCreated, res)
		return
	}

	if len(parts) == 3 && parts[2] == "active" && r.Method == http.MethodGet {
		info, err := h.svc.GetGroupActiveLive(r.Context(), groupID, claims.UserID, claims.TenantID)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, map[string]any{"active": info})
		return
	}

	writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
}

// HandleLiveAction melayani rute di bawah /api/lives/:
//   - GET  /api/lives/dashboard
//   - POST /api/lives/slots/purchase
//   - POST /api/lives/{liveId}/{join|pause|resume|end|ticket|gifts}
//   - GET  /api/lives/{liveId}/stage
//   - POST /api/lives/{liveId}/stage/request
//   - POST /api/lives/{liveId}/stage/{userId}
//   - POST /api/lives/{liveId}/moderate/{userId}
func (h *LiveHandler) HandleLiveAction(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeLiveErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/lives/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeLiveErr(w, http.StatusNotFound, "not_found", "rute aksi live tidak ditemukan")
		return
	}

	// GET /api/lives/dashboard (Task 2.3)
	if len(parts) == 1 && parts[0] == "dashboard" {
		h.handleDashboard(w, r, claims)
		return
	}

	// POST /api/lives/slots/purchase
	if len(parts) == 2 && parts[0] == "slots" && parts[1] == "purchase" {
		if r.Method != http.MethodPost {
			writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if idemKey == "" {
			writeLiveErr(w, http.StatusBadRequest, "idempotency_key_required", "Header Idempotency-Key wajib diisi")
			return
		}
		var req struct {
			Quantity int `json:"quantity"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
				writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON tidak valid")
				return
			}
		}
		if req.Quantity == 0 {
			req.Quantity = 1
		}
		res, err := h.svc.PurchasePausedSlot(r.Context(), claims.UserID, claims.TenantID, req.Quantity, idemKey)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, res)
		return
	}

	// Rute 3-segmen: /api/lives/{liveId}/stage/{request|userId} dan /api/lives/{liveId}/moderate/{userId}
	if len(parts) == 3 {
		liveID, resource, target := parts[0], parts[1], parts[2]
		if r.Method != http.MethodPost {
			writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
			return
		}
		switch resource {
		case "stage":
			if target == "request" {
				p, err := h.svc.RequestStage(r.Context(), liveID, claims.UserID, claims.TenantID)
				if err != nil {
					mapLiveError(w, err)
					return
				}
				writeLiveJSON(w, http.StatusOK, map[string]any{"participant": p})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
			var req struct {
				Action string `json:"action"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON tidak valid")
				return
			}
			p, err := h.svc.ManageStage(r.Context(), liveID, claims.UserID, target, req.Action)
			if err != nil {
				mapLiveError(w, err)
				return
			}
			writeLiveJSON(w, http.StatusOK, map[string]any{"participant": p})
			return
		case "moderate":
			r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
			var req struct {
				Action string `json:"action"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON tidak valid")
				return
			}
			if err := h.svc.ModerateViewer(r.Context(), liveID, claims.UserID, target, req.Action); err != nil {
				mapLiveError(w, err)
				return
			}
			writeLiveJSON(w, http.StatusOK, map[string]any{"ok": true, "action": req.Action, "user_id": target})
			return
		default:
			writeLiveErr(w, http.StatusNotFound, "not_found", "rute aksi live tidak ditemukan")
			return
		}
	}

	if len(parts) != 2 {
		writeLiveErr(w, http.StatusNotFound, "not_found", "rute aksi live tidak ditemukan")
		return
	}
	liveID, action := parts[0], parts[1]

	// GET /api/lives/{liveId}/stage
	if action == "stage" && r.Method == http.MethodGet {
		list, err := h.svc.ListStageParticipants(r.Context(), liveID, claims.UserID, claims.TenantID)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, map[string]any{"participants": list})
		return
	}

	if r.Method != http.MethodPost {
		writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}

	switch action {
	case "join":
		res, err := h.svc.JoinLive(r.Context(), liveID, claims.UserID, claims.TenantID)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, res)
	case "pause":
		sess, err := h.svc.PauseLive(r.Context(), liveID, claims.UserID)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, map[string]any{"session": sess})
	case "resume":
		res, err := h.svc.ResumeLive(r.Context(), liveID, claims.UserID)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, res)
	case "end":
		sess, err := h.svc.EndLive(r.Context(), liveID, claims.UserID, false)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, map[string]any{"session": sess})
	case "ticket":
		idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if idemKey == "" {
			writeLiveErr(w, http.StatusBadRequest, "idempotency_key_required", "Header Idempotency-Key wajib diisi")
			return
		}
		res, err := h.svc.BuyTicket(r.Context(), liveID, claims.UserID, claims.TenantID, idemKey)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, res)
	case "gifts":
		idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if idemKey == "" {
			writeLiveErr(w, http.StatusBadRequest, "idempotency_key_required", "Header Idempotency-Key wajib diisi")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4*1024)
		var req struct {
			GiftCode string `json:"gift_code"`
			Quantity int    `json:"quantity"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeLiveErr(w, http.StatusBadRequest, "invalid_json", "format JSON tidak valid")
			return
		}
		if req.Quantity == 0 {
			req.Quantity = 1
		}
		res, err := h.svc.SendGift(r.Context(), liveID, claims.UserID, claims.TenantID, req.GiftCode, req.Quantity, idemKey)
		if err != nil {
			mapLiveError(w, err)
			return
		}
		writeLiveJSON(w, http.StatusOK, res)
	default:
		writeLiveErr(w, http.StatusNotFound, "not_found", "aksi live tidak dikenal")
	}
}

// HandleLiveKitWebhook melayani POST /api/webhooks/livekit (terverifikasi kriptografi JWT SHA-256).
func (h *LiveHandler) HandleLiveKitWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeLiveErr(w, http.StatusBadRequest, "invalid_body", "gagal membaca body webhook")
		return
	}
	if !h.voiceDedicated && h.voiceWebhookFn != nil && h.voiceVerifier != nil {
		ev, verr := h.voiceVerifier.VerifyWebhook(r.Header.Get("Authorization"), body)
		if verr != nil {
			mapLiveError(w, verr)
			return
		}
		if ev != nil && strings.HasPrefix(ev.RoomName, "voice_") {
			if herr := h.voiceWebhookFn(r.Context(), ev); herr != nil {
				mapLiveError(w, herr)
				return
			}
			writeLiveJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
	}
	if err := h.svc.HandleWebhook(r.Context(), r.Header.Get("Authorization"), body); err != nil {
		mapLiveError(w, err)
		return
	}
	writeLiveJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// HandleVoiceWebhook melayani POST /api/webhooks/livekit-voice khusus untuk server LiveKit Voice self-hosted.
func (h *LiveHandler) HandleVoiceWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeLiveErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	if h.voiceWebhookFn == nil || h.voiceVerifier == nil {
		writeLiveErr(w, http.StatusServiceUnavailable, "voice_webhook_unavailable", "handler webhook voice belum terpasang")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeLiveErr(w, http.StatusBadRequest, "invalid_body", "gagal membaca body webhook")
		return
	}
	ev, verr := h.voiceVerifier.VerifyWebhook(r.Header.Get("Authorization"), body)
	if verr != nil {
		mapLiveError(w, verr)
		return
	}
	if ev == nil || !strings.HasPrefix(ev.RoomName, "voice_") {
		writeLiveErr(w, http.StatusBadRequest, "invalid_voice_room", "event webhook bukan untuk room voice")
		return
	}
	if herr := h.voiceWebhookFn(r.Context(), ev); herr != nil {
		mapLiveError(w, herr)
		return
	}
	writeLiveJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
