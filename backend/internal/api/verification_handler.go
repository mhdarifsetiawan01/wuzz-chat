package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/notify"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// VerificationHubRefresher menyinkronkan status lencana verifikasi ke koneksi WebSocket aktif.
type VerificationHubRefresher interface {
	UpdateClientProfile(userID, displayName, avatarURL string, isVerified bool)
}

// VerificationPusher mengirim push notification FCM saat status verifikasi berubah.
type VerificationPusher interface {
	NotifyUsers(userIDs []string, title, body, tag, url string)
}

// VerificationHandler menangani endpoint pengguna dan admin untuk sistem verifikasi akun (is_verified).
type VerificationHandler struct {
	verifStore  *store.VerificationStore
	starStore   *store.StarStore
	userStore   store.UserStore
	hub         VerificationHubRefresher
	pushService VerificationPusher
	notifier    *notify.Dispatcher
	suspension  *authz.SuspensionPolicy
}

// NewVerificationHandler membuat instance handler verifikasi akun.
func NewVerificationHandler(verifStore *store.VerificationStore, starStore *store.StarStore, userStore store.UserStore) *VerificationHandler {
	return &VerificationHandler{
		verifStore: verifStore,
		starStore:  starStore,
		userStore:  userStore,
	}
}

// SetHub memasang hub WebSocket untuk sinkronisasi real-time lencana profil.
func (h *VerificationHandler) SetHub(hub VerificationHubRefresher) { h.hub = hub }

// SetPushService memasang layanan push FCM untuk notifikasi perubahan status verifikasi.
func (h *VerificationHandler) SetPushService(ps VerificationPusher) { h.pushService = ps }

// SetNotifier memasang dispatcher peringatan keamanan (opsional, mis. Telegram).
func (h *VerificationHandler) SetNotifier(n *notify.Dispatcher) { h.notifier = n }

func writeVerifJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func decodeVerifJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

func requireDefaultVerifTenant(c *auth.UserClaims) error {
	if c == nil {
		return store.ErrVerificationTenant
	}
	t := strings.TrimSpace(c.TenantID)
	if t != "" && t != "default" {
		return store.ErrVerificationTenant
	}
	return nil
}

func writeVerifError(w http.ResponseWriter, err error) {
	type e = map[string]string
	switch {
	case errors.Is(err, store.ErrVerificationTenant):
		writeVerifJSON(w, http.StatusNotFound, e{"error": "Fitur verifikasi tidak tersedia untuk tenant ini", "code": "not_available"})
	case errors.Is(err, store.ErrVerificationInvalidCategory):
		writeVerifJSON(w, http.StatusBadRequest, e{"error": "Kategori verifikasi tidak valid", "code": "invalid_category"})
	case errors.Is(err, store.ErrVerificationInvalidLink):
		writeVerifJSON(w, http.StatusBadRequest, e{"error": "Tautan referensi tidak valid (maks 2 tautan http/https publik)", "code": "invalid_reference_link"})
	case errors.Is(err, store.ErrVerificationNoteTooLong):
		writeVerifJSON(w, http.StatusBadRequest, e{"error": "Catatan maksimal 250 karakter", "code": "note_too_long"})
	case errors.Is(err, store.ErrIdempotencyKeyMissing):
		writeVerifJSON(w, http.StatusBadRequest, e{"error": "Header Idempotency-Key wajib diisi (1-100 karakter)", "code": "missing_idempotency_key"})
	case errors.Is(err, store.ErrVerificationReasonRequired):
		writeVerifJSON(w, http.StatusBadRequest, e{"error": "Alasan wajib diisi (3-300 karakter)", "code": "reason_required"})
	case errors.Is(err, store.ErrVerificationInvalidSettings):
		writeVerifJSON(w, http.StatusBadRequest, e{"error": err.Error(), "code": "invalid_settings"})
	case errors.Is(err, store.ErrInsufficientStars):
		writeVerifJSON(w, http.StatusPaymentRequired, e{"error": "Saldo Star tidak mencukupi", "code": "insufficient_stars"})
	case errors.Is(err, store.ErrStarsDebt):
		writeVerifJSON(w, http.StatusPaymentRequired, e{"error": "Akun memiliki tunggakan Star yang harus dilunasi terlebih dahulu", "code": "stars_debt"})
	case errors.Is(err, store.ErrVerificationClosed):
		writeVerifJSON(w, http.StatusForbidden, e{"error": "Pendaftaran verifikasi berbayar sedang ditutup", "code": "registration_closed"})
	case errors.Is(err, store.ErrVerificationNotEligible):
		writeVerifJSON(w, http.StatusForbidden, e{"error": "Akun belum memenuhi seluruh syarat verifikasi", "code": "not_eligible"})
	case errors.Is(err, store.ErrVerificationCooldownActive):
		writeVerifJSON(w, http.StatusForbidden, e{"error": "Pengajuan sebelumnya baru ditolak. Silakan tunggu hingga masa tunggu selesai.", "code": "cooldown_active"})
	case errors.Is(err, store.ErrVerificationAccountSuspended):
		writeVerifJSON(w, http.StatusForbidden, e{"error": "Akun sedang ditangguhkan", "code": "account_suspended"})
	case errors.Is(err, store.ErrSelfReviewForbidden):
		writeVerifJSON(w, http.StatusForbidden, e{"error": "Peninjau tidak diperbolehkan memproses pengajuan miliknya sendiri", "code": "self_review_forbidden"})
	case errors.Is(err, store.ErrVerificationAppNotFound):
		writeVerifJSON(w, http.StatusNotFound, e{"error": "Pengajuan verifikasi tidak ditemukan", "code": "application_not_found"})
	case errors.Is(err, store.ErrVerificationTargetNotFound):
		writeVerifJSON(w, http.StatusNotFound, e{"error": "Akun target tidak ditemukan", "code": "target_not_found"})
	case errors.Is(err, store.ErrVerificationAlreadyVerified):
		writeVerifJSON(w, http.StatusConflict, e{"error": "Akun sudah memiliki lencana terverifikasi aktif", "code": "already_verified"})
	case errors.Is(err, store.ErrVerificationAppAlreadyPending):
		writeVerifJSON(w, http.StatusConflict, e{"error": "Masih ada pengajuan verifikasi yang sedang ditinjau", "code": "application_already_pending"})
	case errors.Is(err, store.ErrVerificationAppAlreadyResolved):
		writeVerifJSON(w, http.StatusConflict, e{"error": "Pengajuan verifikasi ini sudah diproses", "code": "application_already_resolved"})
	case errors.Is(err, store.ErrVerificationRenewalNotAllowed):
		writeVerifJSON(w, http.StatusConflict, e{"error": "Perpanjangan instan tidak tersedia untuk status akun saat ini", "code": "renewal_not_allowed"})
	case errors.Is(err, store.ErrVerificationTargetSuspendedOrDeleted):
		writeVerifJSON(w, http.StatusConflict, e{"error": "Akun target sedang ditangguhkan atau sudah dihapus", "code": "target_suspended_or_deleted"})
	case errors.Is(err, store.ErrVerificationNotActive):
		writeVerifJSON(w, http.StatusConflict, e{"error": "Akun tidak memiliki lencana verifikasi aktif", "code": "verification_not_active"})
	default:
		log.Printf("⚠️ [VerificationAPI] error internal: %v", err)
		writeVerifJSON(w, http.StatusInternalServerError, e{"error": "Terjadi kesalahan internal pada layanan verifikasi", "code": "internal_error"})
	}
}

func (h *VerificationHandler) syncHubProfile(userID string, isVerified bool) {
	if h.hub == nil || h.userStore == nil || strings.TrimSpace(userID) == "" {
		return
	}
	u, err := h.userStore.GetUserByID(userID)
	if err != nil || u == nil {
		return
	}
	h.hub.UpdateClientProfile(u.ID, u.DisplayName, u.AvatarURL, isVerified)
}

func (h *VerificationHandler) sendPushAsync(userID, title, body, tag, url string) {
	if h.pushService == nil || strings.TrimSpace(userID) == "" {
		return
	}
	go func() {
		h.pushService.NotifyUsers([]string{userID}, title, body, tag, url)
	}()
}

// RouteMe merutekan seluruh endpoint pengguna /api/me/verification*.
func (h *VerificationHandler) RouteMe(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.verifStore == nil {
		http.NotFound(w, r)
		return
	}
	c, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeVerifJSON(w, http.StatusUnauthorized, map[string]string{"error": "Unauthorized", "code": "unauthorized"})
		return
	}
	if err := requireDefaultVerifTenant(c); err != nil {
		writeVerifError(w, err)
		return
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == "/api/me/verification" && r.Method == http.MethodGet:
		h.HandleMe(w, r, c)
	case path == "/api/me/verification/apply" && r.Method == http.MethodPost:
		h.HandleApply(w, r, c)
	case path == "/api/me/verification/renew" && r.Method == http.MethodPost:
		h.HandleRenew(w, r, c)
	case strings.HasPrefix(path, "/api/me/verification/applications/") && r.Method == http.MethodDelete:
		appID := strings.TrimSpace(strings.TrimPrefix(path, "/api/me/verification/applications/"))
		if appID == "" || strings.Contains(appID, "/") {
			writeVerifError(w, store.ErrVerificationAppNotFound)
			return
		}
		h.HandleCancelApplication(w, r, c, appID)
	default:
		writeVerifJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed", "code": "method_not_allowed"})
	}
}

// HandleMe melayani GET /api/me/verification.
func (h *VerificationHandler) HandleMe(w http.ResponseWriter, r *http.Request, c *auth.UserClaims) {
	ctx := r.Context()
	st, err := h.verifStore.GetSettings(ctx)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	eff, err := h.verifStore.GetEffectiveVerification(ctx, c.UserID)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	el, err := h.verifStore.EvaluateEligibility(ctx, c.UserID)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	activeApp, lastApp, err := h.verifStore.GetLatestUserApplications(ctx, c.UserID)
	if err != nil {
		writeVerifError(w, err)
		return
	}

	walletResp := map[string]int{"balance": 0, "held_stars": 0, "debt": 0}
	if h.starStore != nil {
		if wl, werr := h.starStore.Wallet(ctx, "default", c.UserID); werr == nil && wl != nil {
			walletResp["balance"] = wl.Balance
			walletResp["held_stars"] = wl.HeldStars
			walletResp["debt"] = wl.Debt
		}
	}

	hasActiveOrPending := eff.Status == store.VerifStatusActive ||
		eff.Status == store.VerifStatusPendingReReview ||
		(activeApp != nil && activeApp.Status == store.VerifAppStatusPending)

	// Pengaman escrow/lencana aktif: user yang sudah verified atau punya Star tertahan di escrow
	// TETAP melihat baris Settings agar bisa memantau status / membatalkan escrow walau show_entry_in_settings=false.
	shouldShowSettings := hasActiveOrPending || (st.ShowEntryInSettings && (st.PaidRegistrationEnabled || st.ShowFreeComingSoon))
	shouldShowProfile := st.ShowEntryInProfile && (st.PaidRegistrationEnabled || hasActiveOrPending)

	now := time.Now().UTC()
	daysRemaining := 0
	isExpiringSoon := false
	if eff.VerifiedUntil != nil && !eff.IsPermanent {
		rem := eff.VerifiedUntil.Sub(now)
		if rem > 0 {
			daysRemaining = int(math.Ceil(rem.Hours() / 24.0))
			if rem <= 72*time.Hour {
				isExpiringSoon = true
			}
		}
	}

	canInstantRenew := false
	if eff.Status == store.VerifStatusActive && eff.Source == store.VerifSourcePaidStar && !eff.IsPermanent &&
		st.PaidRegistrationEnabled && st.RenewalInstantIfUnchanged && el.NotSuspended && el.NoStarDebt && h.starStore != nil {
		if h.userStore != nil {
			if u, uerr := h.userStore.GetUserByID(c.UserID); uerr == nil && u != nil {
				if u.DisplayName == eff.ApprovedDisplayName && u.Username == eff.ApprovedUsername {
					canInstantRenew = true
				}
			}
		}
	}

	cooldownUntil := eff.CooldownUntil
	if cooldownUntil == nil && el != nil {
		cooldownUntil = el.CooldownUntil
	}

	writeVerifJSON(w, http.StatusOK, map[string]any{
		"ui_flags": map[string]bool{
			"paid_registration_enabled": st.PaidRegistrationEnabled,
			"show_free_coming_soon":     st.ShowFreeComingSoon,
			"show_entry_in_settings":    st.ShowEntryInSettings,
			"show_entry_in_profile":     st.ShowEntryInProfile,
			"should_show_settings_row":  shouldShowSettings,
			"should_show_profile_row":   shouldShowProfile,
		},
		"plan": map[string]any{
			"price_stars":                 st.PaidPriceStars,
			"duration_days":               st.PaidDurationDays,
			"require_admin_review":        st.RequireAdminReview,
			"renewal_instant_if_unchanged": st.RenewalInstantIfUnchanged,
			"review_expiry_days":          st.ReviewExpiryDays,
			"play_product_id":             st.VerifiedPlayProductID,
			"play_product_stars":          st.VerifiedPlayProductStars,
		},
		"wallet": walletResp,
		"verification": map[string]any{
			"is_verified":       eff.IsVerified,
			"status":            eff.Status,
			"source":            eff.Source,
			"category":          eff.Category,
			"is_permanent":      eff.IsPermanent,
			"verified_at":       eff.VerifiedAt,
			"verified_until":    eff.VerifiedUntil,
			"days_remaining":    daysRemaining,
			"is_expiring_soon":  isExpiringSoon,
			"can_instant_renew": canInstantRenew,
			"revoke_reason":     eff.RevokeReason,
			"cooldown_until":    cooldownUntil,
		},
		"eligibility":        el,
		"active_application": activeApp,
		"last_application":   lastApp,
	})
}

// HandleApply melayani POST /api/me/verification/apply.
func (h *VerificationHandler) HandleApply(w http.ResponseWriter, r *http.Request, c *auth.UserClaims) {
	if h.starStore == nil {
		writeVerifError(w, store.ErrVerificationClosed)
		return
	}
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idemKey == "" || len(idemKey) > 100 {
		writeVerifError(w, store.ErrIdempotencyKeyMissing)
		return
	}
	var req struct {
		Category       string   `json:"category"`
		ReferenceLinks []string `json:"reference_links"`
		Note           string   `json:"note"`
	}
	if err := decodeVerifJSON(w, r, &req); err != nil {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid", "code": "invalid_payload"})
		return
	}

	res, err := h.verifStore.SubmitPaidApplication(r.Context(), h.starStore, store.SubmitVerificationInput{
		UserID:         c.UserID,
		Category:       strings.TrimSpace(req.Category),
		ReferenceLinks: req.ReferenceLinks,
		Note:           req.Note,
		IdempotencyKey: idemKey,
	})
	if err != nil {
		writeVerifError(w, err)
		return
	}
	if res.Instant && res.Verification != nil && res.Verification.IsVerified {
		h.syncHubProfile(c.UserID, true)
	}
	writeVerifJSON(w, http.StatusOK, res)
}

// HandleCancelApplication melayani DELETE /api/me/verification/applications/{id}.
func (h *VerificationHandler) HandleCancelApplication(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, appID string) {
	if h.starStore == nil {
		writeVerifError(w, store.ErrVerificationAppNotFound)
		return
	}
	refunded, err := h.verifStore.CancelPendingApplication(r.Context(), h.starStore, c.UserID, appID)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{
		"cancelled":      true,
		"refunded_stars": refunded,
	})
}

// HandleRenew melayani POST /api/me/verification/renew.
func (h *VerificationHandler) HandleRenew(w http.ResponseWriter, r *http.Request, c *auth.UserClaims) {
	if h.starStore == nil {
		writeVerifError(w, store.ErrVerificationClosed)
		return
	}
	idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idemKey == "" || len(idemKey) > 100 {
		writeVerifError(w, store.ErrIdempotencyKeyMissing)
		return
	}
	v, err := h.verifStore.RenewPaidVerification(r.Context(), h.starStore, c.UserID, idemKey)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	h.syncHubProfile(c.UserID, v.IsVerified)
	writeVerifJSON(w, http.StatusOK, map[string]any{"verification": v})
}
