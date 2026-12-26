package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/notify"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// SetSuspension memasang policy penangguhan agar peninjau/admin yang ditangguhkan otomatis ditolak.
func (h *VerificationHandler) SetSuspension(s *authz.SuspensionPolicy) { h.suspension = s }

type verifAccess struct {
	Allowed           bool `json:"allowed"`
	IsAdmin           bool `json:"is_admin"`
	CanReview         bool `json:"can_review"`
	CanManageSettings bool `json:"can_manage_settings"`
	CanManualGrant    bool `json:"can_manual_grant"`
}

func (h *VerificationHandler) resolveAccess(ctx context.Context, userID string) (verifAccess, *store.User, int, error) {
	if h.userStore == nil || h.verifStore == nil {
		return verifAccess{}, nil, http.StatusServiceUnavailable, fmt.Errorf("layanan otorisasi verifikasi belum siap")
	}
	u, err := h.userStore.GetUserByID(userID)
	if err != nil {
		return verifAccess{}, nil, http.StatusServiceUnavailable, err
	}
	if u == nil {
		return verifAccess{}, nil, http.StatusForbidden, nil
	}
	if h.suspension != nil && h.suspension.IsSuspended(ctx, userID) {
		return verifAccess{}, u, http.StatusOK, nil
	}
	isReviewer, err := h.verifStore.IsReviewer(ctx, userID)
	if err != nil {
		return verifAccess{}, nil, http.StatusServiceUnavailable, err
	}
	isAdmin := store.IsAdmin(u.SystemRole)
	canReview := isAdmin || isReviewer
	return verifAccess{
		Allowed:           canReview,
		IsAdmin:           isAdmin,
		CanReview:         canReview,
		CanManageSettings: isAdmin,
		CanManualGrant:    isAdmin,
	}, u, http.StatusOK, nil
}

func parseLimitParam(r *http.Request, def int) int {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	if n > 100 {
		return 100
	}
	return n
}

// RouteAdmin merutekan seluruh endpoint /api/admin/verifications/*.
func (h *VerificationHandler) RouteAdmin(w http.ResponseWriter, r *http.Request) {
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

	acc, actor, status, err := h.resolveAccess(r.Context(), c.UserID)
	if err != nil {
		writeVerifJSON(w, status, map[string]string{"error": "Gagal memverifikasi hak akses", "code": "authz_unavailable"})
		return
	}

	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "/api/admin/verifications/access" {
		if r.Method != http.MethodGet {
			writeVerifJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed", "code": "method_not_allowed"})
			return
		}
		writeVerifJSON(w, http.StatusOK, acc)
		return
	}

	if !acc.CanReview {
		writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Akses panel verifikasi ditolak", "code": "forbidden"})
		return
	}

	rest := strings.TrimPrefix(path, "/api/admin/verifications/")
	parts := strings.Split(rest, "/")

	switch {
	case len(parts) == 1 && parts[0] == "applications" && r.Method == http.MethodGet:
		h.HandleAdminApplications(w, r)
	case len(parts) == 3 && parts[0] == "applications" && parts[2] == "approve" && r.Method == http.MethodPost:
		h.HandleAdminApprove(w, r, c, parts[1])
	case len(parts) == 3 && parts[0] == "applications" && parts[2] == "reject" && r.Method == http.MethodPost:
		h.HandleAdminReject(w, r, c, parts[1])
	case len(parts) == 1 && parts[0] == "active" && r.Method == http.MethodGet:
		h.HandleAdminActive(w, r)
	case len(parts) == 1 && parts[0] == "lookup" && r.Method == http.MethodGet:
		if !acc.IsAdmin {
			writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Hanya wuzz_admin yang dapat mengakses endpoint ini", "code": "admin_only"})
			return
		}
		h.HandleAdminLookup(w, r)
	case len(parts) == 1 && parts[0] == "manual" && r.Method == http.MethodPost:
		if !acc.IsAdmin {
			writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Hanya wuzz_admin yang dapat memberikan verifikasi manual", "code": "admin_only"})
			return
		}
		h.HandleAdminManualGrant(w, r, c, actor)
	case len(parts) == 2 && parts[1] == "revoke" && r.Method == http.MethodPost:
		if !acc.IsAdmin {
			writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Hanya wuzz_admin yang dapat mencabut verifikasi", "code": "admin_only"})
			return
		}
		h.HandleAdminRevoke(w, r, c, parts[0])
	case len(parts) == 1 && parts[0] == "audit" && r.Method == http.MethodGet:
		if !acc.IsAdmin {
			writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Hanya wuzz_admin yang dapat melihat audit log", "code": "admin_only"})
			return
		}
		h.HandleAdminAudit(w, r)
	case len(parts) == 1 && parts[0] == "settings" && (r.Method == http.MethodGet || r.Method == http.MethodPut):
		if !acc.IsAdmin {
			writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Hanya wuzz_admin yang dapat mengelola pengaturan verifikasi", "code": "admin_only"})
			return
		}
		h.HandleAdminSettings(w, r, c)
	case len(parts) == 1 && parts[0] == "reviewers" && (r.Method == http.MethodGet || r.Method == http.MethodPost):
		if !acc.IsAdmin {
			writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Hanya wuzz_admin yang dapat mengelola delegasi peninjau", "code": "admin_only"})
			return
		}
		h.HandleAdminReviewers(w, r, c)
	case len(parts) == 2 && parts[0] == "reviewers" && r.Method == http.MethodDelete:
		if !acc.IsAdmin {
			writeVerifJSON(w, http.StatusForbidden, map[string]string{"error": "Hanya wuzz_admin yang dapat mencabut delegasi peninjau", "code": "admin_only"})
			return
		}
		h.HandleAdminRemoveReviewer(w, r, c, parts[1])
	default:
		writeVerifJSON(w, http.StatusNotFound, map[string]string{"error": "Endpoint tidak ditemukan", "code": "not_found"})
	}
}

// HandleAdminApplications melayani GET /api/admin/verifications/applications.
func (h *VerificationHandler) HandleAdminApplications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.verifStore.ListApplications(
		r.Context(),
		strings.TrimSpace(q.Get("status")),
		strings.TrimSpace(q.Get("kind")),
		strings.TrimSpace(q.Get("q")),
		parseLimitParam(r, 25),
	)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"applications": items})
}

// HandleAdminApprove melayani POST /api/admin/verifications/applications/{id}/approve.
func (h *VerificationHandler) HandleAdminApprove(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, appID string) {
	var req struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 {
		if err := decodeVerifJSON(w, r, &req); err != nil {
			writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid", "code": "invalid_payload"})
			return
		}
	}
	v, err := h.verifStore.ApproveApplication(r.Context(), h.starStore, c.UserID, appID, req.Note)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	h.syncHubProfile(v.UserID, v.IsVerified)
	untilText := "permanen"
	if v.VerifiedUntil != nil {
		untilText = v.VerifiedUntil.UTC().Format("02 Jan 2006")
	}
	h.sendPushAsync(
		v.UserID,
		"Akun Terverifikasi!",
		fmt.Sprintf("Selamat, centang biru kamu sudah aktif hingga %s.", untilText),
		"verification-approved-"+v.UserID,
		"/settings/verification",
	)
	writeVerifJSON(w, http.StatusOK, map[string]any{"verification": v})
}

// HandleAdminReject melayani POST /api/admin/verifications/applications/{id}/reject.
func (h *VerificationHandler) HandleAdminReject(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, appID string) {
	var req struct {
		Reason string `json:"reason"`
	}
	if err := decodeVerifJSON(w, r, &req); err != nil {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid", "code": "invalid_payload"})
		return
	}
	res, err := h.verifStore.RejectApplication(r.Context(), h.starStore, c.UserID, appID, req.Reason)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	if res.TargetUserID != "" {
		h.syncHubProfile(res.TargetUserID, false)
		title := "Pengajuan Verifikasi Ditolak"
		body := fmt.Sprintf("Alasan: %s.", strings.TrimSpace(req.Reason))
		if res.RefundedStars > 0 {
			body = fmt.Sprintf("Alasan: %s. %d Star telah dikembalikan ke saldo Anda.", strings.TrimSpace(req.Reason), res.RefundedStars)
		} else if res.AppKind == store.VerifAppProfileReReview {
			title = "Tinjau Ulang Profil Ditolak"
		}
		h.sendPushAsync(res.TargetUserID, title, body, "verification-rejected-"+res.TargetUserID, "/settings/verification")
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"rejected": true, "refunded_stars": res.RefundedStars})
}

// HandleAdminActive melayani GET /api/admin/verifications/active.
func (h *VerificationHandler) HandleAdminActive(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.verifStore.ListActiveVerifications(
		r.Context(),
		strings.TrimSpace(q.Get("source")),
		strings.TrimSpace(q.Get("q")),
		parseLimitParam(r, 25),
	)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"items": items})
}

// HandleAdminLookup melayani GET /api/admin/verifications/lookup?username=.
func (h *VerificationHandler) HandleAdminLookup(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.URL.Query().Get("username"))
	if username == "" {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Parameter username wajib diisi", "code": "username_required"})
		return
	}
	target, err := h.verifStore.LookupTargetByUsername(r.Context(), username)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"target": target})
}

// HandleAdminManualGrant melayani POST /api/admin/verifications/manual (step-up password wajib).
func (h *VerificationHandler) HandleAdminManualGrant(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, actor *store.User) {
	var req struct {
		Username      string `json:"username"`
		Category      string `json:"category"`
		DurationDays  int    `json:"duration_days"`
		Reason        string `json:"reason"`
		AdminPassword string `json:"admin_password"`
	}
	if err := decodeVerifJSON(w, r, &req); err != nil {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid", "code": "invalid_payload"})
		return
	}
	clientIP := ratelimit.GetClientIP(r)
	ua := strings.TrimSpace(r.UserAgent())
	if len(ua) > 200 {
		ua = ua[:200]
	}
	metaBytes, _ := json.Marshal(map[string]any{
		"ip":         clientIP,
		"user_agent": ua,
		"target":     strings.TrimPrefix(strings.TrimSpace(req.Username), "@"),
	})
	metaJSON := string(metaBytes)

	if actor == nil || strings.TrimSpace(actor.PasswordHash) == "" || req.AdminPassword == "" ||
		bcrypt.CompareHashAndPassword([]byte(actor.PasswordHash), []byte(req.AdminPassword)) != nil {
		_ = h.verifStore.LogSecurityEvent(r.Context(), "", c.UserID, store.VerifAuditManualGrantAuthFailed, "invalid_admin_password", metaJSON)
		if h.notifier != nil {
			h.notifier.Enqueue(notify.Event{
				Kind:         notify.KindReport,
				TargetType:   "verification_manual_grant",
				Reason:       fmt.Sprintf("Gagal autentikasi step-up manual verification grant oleh %s (IP: %s)", c.Username, clientIP),
				HighPriority: true,
				At:           time.Now().UTC(),
			})
		}
		writeVerifJSON(w, http.StatusUnauthorized, map[string]string{"error": "Kata sandi admin tidak valid", "code": "invalid_admin_password"})
		return
	}

	target, err := h.verifStore.LookupTargetByUsername(r.Context(), req.Username)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	v, err := h.verifStore.ManualGrant(r.Context(), h.starStore, c.UserID, target.UserID, strings.TrimSpace(req.Category), req.DurationDays, req.Reason, metaJSON)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	h.syncHubProfile(target.UserID, true)
	h.sendPushAsync(
		target.UserID,
		"Akun Terverifikasi!",
		"Selamat, akun Anda telah mendapatkan lencana centang biru resmi.",
		"verification-manual-"+target.UserID,
		"/settings/verification",
	)
	if h.notifier != nil {
		h.notifier.Enqueue(notify.Event{
			Kind:         notify.KindReport,
			TargetType:   "verification_manual_grant",
			Reason:       fmt.Sprintf("Manual verification grant ke @%s oleh admin %s (durasi: %d hari, alasan: %s)", target.Username, c.Username, req.DurationDays, strings.TrimSpace(req.Reason)),
			HighPriority: true,
			At:           time.Now().UTC(),
		})
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"verification": v})
}

// HandleAdminRevoke melayani POST /api/admin/verifications/{userId}/revoke.
func (h *VerificationHandler) HandleAdminRevoke(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, targetUserID string) {
	var req struct {
		Reason          string `json:"reason"`
		RefundLastSpend bool   `json:"refund_last_spend"`
	}
	if err := decodeVerifJSON(w, r, &req); err != nil {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid", "code": "invalid_payload"})
		return
	}
	spendLedgerID, err := h.verifStore.RevokeVerification(r.Context(), c.UserID, targetUserID, req.Reason)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	refundedStars := 0
	refundErrMsg := ""
	if req.RefundLastSpend {
		if spendLedgerID == "" || h.starStore == nil {
			refundErrMsg = "tidak ada transaksi Star verifikasi untuk direfund"
		} else if n, rerr := h.verifStore.RefundVerificationSpend(r.Context(), h.starStore, c.UserID, spendLedgerID, req.Reason); rerr != nil {
			refundErrMsg = rerr.Error()
		} else {
			refundedStars = n
		}
	}
	h.syncHubProfile(targetUserID, false)
	h.sendPushAsync(
		targetUserID,
		"Lencana Verifikasi Dicabut",
		fmt.Sprintf("Alasan: %s.", strings.TrimSpace(req.Reason)),
		"verification-revoked-"+targetUserID,
		"/settings/verification",
	)
	resp := map[string]any{"revoked": true, "refunded_stars": refundedStars}
	if refundErrMsg != "" {
		resp["refund_error"] = refundErrMsg
	}
	writeVerifJSON(w, http.StatusOK, resp)
}

// HandleAdminAudit melayani GET /api/admin/verifications/audit.
func (h *VerificationHandler) HandleAdminAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.verifStore.ListAuditLogs(
		r.Context(),
		strings.TrimSpace(q.Get("action")),
		strings.TrimSpace(q.Get("q")),
		parseLimitParam(r, 25),
	)
	if err != nil {
		writeVerifError(w, err)
		return
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"logs": items})
}

// HandleAdminSettings melayani GET & PUT /api/admin/verifications/settings.
func (h *VerificationHandler) HandleAdminSettings(w http.ResponseWriter, r *http.Request, c *auth.UserClaims) {
	if r.Method == http.MethodGet {
		st, err := h.verifStore.GetSettings(r.Context())
		if err != nil {
			writeVerifError(w, err)
			return
		}
		writeVerifJSON(w, http.StatusOK, map[string]any{"settings": st})
		return
	}
	var req store.VerificationSettings
	if err := decodeVerifJSON(w, r, &req); err != nil {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid", "code": "invalid_payload"})
		return
	}
	if err := h.verifStore.UpdateSettings(r.Context(), c.UserID, req); err != nil {
		writeVerifError(w, err)
		return
	}
	st, _ := h.verifStore.GetSettings(r.Context())
	writeVerifJSON(w, http.StatusOK, map[string]any{"settings": st})
}

// HandleAdminReviewers melayani GET & POST /api/admin/verifications/reviewers.
func (h *VerificationHandler) HandleAdminReviewers(w http.ResponseWriter, r *http.Request, c *auth.UserClaims) {
	if r.Method == http.MethodGet {
		items, err := h.verifStore.ListReviewers(r.Context())
		if err != nil {
			writeVerifError(w, err)
			return
		}
		writeVerifJSON(w, http.StatusOK, map[string]any{"reviewers": items})
		return
	}
	var req struct {
		User string `json:"user"`
		Note string `json:"note"`
	}
	if err := decodeVerifJSON(w, r, &req); err != nil {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid", "code": "invalid_payload"})
		return
	}
	userKey := strings.TrimSpace(req.User)
	if userKey == "" {
		writeVerifJSON(w, http.StatusBadRequest, map[string]string{"error": "User target wajib diisi", "code": "user_required"})
		return
	}
	var targetUserID string
	if u, err := h.userStore.GetUserByID(userKey); err == nil && u != nil {
		targetUserID = u.ID
	} else if t, err := h.verifStore.LookupTargetByUsername(r.Context(), userKey); err == nil && t != nil {
		targetUserID = t.UserID
	} else {
		writeVerifError(w, store.ErrVerificationTargetNotFound)
		return
	}
	if err := h.verifStore.GrantReviewer(r.Context(), c.UserID, targetUserID, req.Note); err != nil {
		writeVerifError(w, err)
		return
	}
	items, err := h.verifStore.ListReviewers(r.Context())
	if err != nil {
		writeVerifError(w, err)
		return
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"reviewers": items})
}

// HandleAdminRemoveReviewer melayani DELETE /api/admin/verifications/reviewers/{userId}.
func (h *VerificationHandler) HandleAdminRemoveReviewer(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, targetUserID string) {
	if err := h.verifStore.RevokeReviewer(r.Context(), c.UserID, targetUserID); err != nil {
		writeVerifError(w, err)
		return
	}
	writeVerifJSON(w, http.StatusOK, map[string]any{"revoked": true})
}
