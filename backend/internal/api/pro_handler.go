package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type ProHandler struct {
	proStore           *store.ProStore
	starStore          *store.StarStore
	entitlementStore   store.EntitlementStore
	playBillingEnabled bool
	onProActivated     func(ctx context.Context, userID string) []*store.VoiceRoom
}

func NewProHandler(
	proStore *store.ProStore,
	starStore *store.StarStore,
	entitlementStore store.EntitlementStore,
	playBillingEnabled bool,
	onProActivated func(ctx context.Context, userID string) []*store.VoiceRoom,
) *ProHandler {
	return &ProHandler{
		proStore:           proStore,
		starStore:          starStore,
		entitlementStore:   entitlementStore,
		playBillingEnabled: playBillingEnabled,
		onProActivated:     onProActivated,
	}
}

func writeProJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeProErr(w http.ResponseWriter, status int, code, msg string) {
	writeProJSON(w, status, map[string]string{
		"error":   msg,
		"code":    code,
		"message": msg,
	})
}

func mapProError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrProPurchaseDisabled):
		writeProErr(w, http.StatusServiceUnavailable, "pro_purchase_disabled", err.Error())
	case errors.Is(err, store.ErrProSettingsInvalid):
		writeProErr(w, http.StatusBadRequest, "pro_settings_invalid", err.Error())
	case errors.Is(err, store.ErrIdempotencyKeyMissing):
		writeProErr(w, http.StatusBadRequest, "idempotency_key_required", err.Error())
	case errors.Is(err, store.ErrInsufficientStars):
		writeProErr(w, http.StatusPaymentRequired, "insufficient_stars", err.Error())
	case errors.Is(err, store.ErrStarsDebt):
		writeProErr(w, http.StatusPaymentRequired, "stars_debt", err.Error())
	case errors.Is(err, store.ErrStarsTenant):
		writeProErr(w, http.StatusNotFound, "not_available", err.Error())
	default:
		writeProErr(w, http.StatusInternalServerError, "pro_internal_error", "gagal memproses permintaan paket PRO")
	}
}

// HandleOffer melayani GET /api/me/pro/offer.
func (h *ProHandler) HandleOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeProErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeProErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	if claims.TenantID != "" && claims.TenantID != store.VoiceTenantDefault {
		writeProErr(w, http.StatusNotFound, "not_available", "fitur tidak tersedia untuk tenant ini")
		return
	}
	cfg, err := h.proStore.GetSettings(r.Context())
	if err != nil {
		mapProError(w, err)
		return
	}

	currentPlan := entitlement.PlanFree
	var validUntil *time.Time
	now := time.Now().UTC()
	if h.entitlementStore != nil {
		if ent, eErr := h.entitlementStore.GetEntitlement(r.Context(), store.VoiceTenantDefault, claims.UserID); eErr == nil && ent != nil {
			currentPlan = ent.EffectivePlan(now)
			if currentPlan == entitlement.PlanPro && ent.ValidUntil != nil {
				t := ent.ValidUntil.UTC()
				validUntil = &t
			}
		}
	}

	starBalance := 0
	if h.starStore != nil {
		if wlt, wErr := h.starStore.Wallet(r.Context(), store.VoiceTenantDefault, claims.UserID); wErr == nil && wlt != nil {
			starBalance = wlt.Balance
		}
	}

	writeProJSON(w, http.StatusOK, map[string]any{
		"enabled":              cfg.PurchaseEnabled,
		"price_stars":          cfg.PriceStars,
		"duration_days":        cfg.DurationDays,
		"play_product_id":      cfg.PlayProductID,
		"play_product_stars":   cfg.PlayProductStars,
		"play_billing_enabled": h.playBillingEnabled,
		"current_plan":         currentPlan,
		"valid_until":          validUntil,
		"star_balance":         starBalance,
	})
}

// HandlePurchase melayani POST /api/me/pro/purchase.
func (h *ProHandler) HandlePurchase(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeProErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeProErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	if claims.TenantID != "" && claims.TenantID != store.VoiceTenantDefault {
		writeProErr(w, http.StatusNotFound, "not_available", "fitur tidak tersedia untuk tenant ini")
		return
	}

	var req struct {
		IdempotencyKey string `json:"idempotency_key"`
		PaymentMethod  string `json:"payment_method"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeProErr(w, http.StatusBadRequest, "invalid_json", "body JSON tidak valid")
		return
	}

	res, err := h.proStore.PurchaseProWithStars(r.Context(), claims.TenantID, claims.UserID, req.IdempotencyKey, req.PaymentMethod)
	if err != nil {
		mapProError(w, err)
		return
	}

	var upgradedRooms []*store.VoiceRoom
	if !res.AlreadyProcessed && h.onProActivated != nil {
		upgradedRooms = h.onProActivated(r.Context(), claims.UserID)
	}
	if upgradedRooms == nil {
		upgradedRooms = []*store.VoiceRoom{}
	}

	writeProJSON(w, http.StatusOK, map[string]any{
		"purchase":             res.Purchase,
		"new_balance":          res.NewBalance,
		"valid_until":          res.ValidUntil,
		"already_processed":    res.AlreadyProcessed,
		"upgraded_voice_rooms": upgradedRooms,
	})
}

// HandleAdminSettings melayani GET/PUT /api/admin/pro/settings.
func (h *ProHandler) HandleAdminSettings(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeProErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	if claims.TenantID != "" && claims.TenantID != store.VoiceTenantDefault {
		writeProErr(w, http.StatusNotFound, "not_available", "fitur tidak tersedia untuk tenant ini")
		return
	}
	if !store.IsAdmin(claims.SystemRole) {
		writeProErr(w, http.StatusForbidden, "admin_required", "hanya administrator WuzzChat yang diizinkan")
		return
	}

	switch r.Method {
	case http.MethodGet:
		cfg, err := h.proStore.GetSettings(r.Context())
		if err != nil {
			mapProError(w, err)
			return
		}
		writeProJSON(w, http.StatusOK, cfg)
	case http.MethodPut, http.MethodPatch:
		var cfg store.ProSettings
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeProErr(w, http.StatusBadRequest, "invalid_json", "body JSON tidak valid")
			return
		}
		if err := h.proStore.UpdateSettings(r.Context(), cfg, claims.UserID); err != nil {
			mapProError(w, err)
			return
		}
		updated, err := h.proStore.GetSettings(r.Context())
		if err != nil {
			mapProError(w, err)
			return
		}
		writeProJSON(w, http.StatusOK, updated)
	default:
		writeProErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
	}
}

// HandleAdminPurchases melayani GET /api/admin/pro/purchases?limit=50.
func (h *ProHandler) HandleAdminPurchases(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeProErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "metode tidak diizinkan")
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeProErr(w, http.StatusUnauthorized, "unauthorized", "autentikasi diperlukan")
		return
	}
	if claims.TenantID != "" && claims.TenantID != store.VoiceTenantDefault {
		writeProErr(w, http.StatusNotFound, "not_available", "fitur tidak tersedia untuk tenant ini")
		return
	}
	if !store.IsAdmin(claims.SystemRole) {
		writeProErr(w, http.StatusForbidden, "admin_required", "hanya administrator WuzzChat yang diizinkan")
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	list, err := h.proStore.ListPurchases(r.Context(), limit)
	if err != nil {
		mapProError(w, err)
		return
	}
	if list == nil {
		list = []store.ProPurchase{}
	}
	writeProJSON(w, http.StatusOK, map[string]any{"purchases": list})
}
