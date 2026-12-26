package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type spyVerifHub struct {
	mu      sync.Mutex
	updates []struct {
		userID     string
		isVerified bool
	}
}

func (s *spyVerifHub) UpdateClientProfile(userID, _, _ string, isVerified bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updates = append(s.updates, struct {
		userID     string
		isVerified bool
	}{userID: userID, isVerified: isVerified})
}

func (s *spyVerifHub) KickClientByUserID(_, _, _ string)   {}
func (s *spyVerifHub) KickClientByDeviceID(_, _, _ string) {}

type spyVerifPush struct {
	mu     sync.Mutex
	titles []string
	users  []string
}

func (s *spyVerifPush) NotifyUsers(userIDs []string, title, _, _, _ string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.titles = append(s.titles, title)
	s.users = append(s.users, userIDs...)
}

func (s *spyVerifPush) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.titles)
}

type verifAPIFixture struct {
	ms          *store.SQLMessageStore
	userStore   *store.SQLUserStore
	verifStore  *store.VerificationStore
	starStore   *store.StarStore
	modStore    *store.SQLModerationStore
	handler     *VerificationHandler
	authHandler *AuthHandler
	media       *MediaHandler
	hub         *spyVerifHub
	push        *spyVerifPush
	now         time.Time
}

func newVerifAPIFixture(t *testing.T, name string) *verifAPIFixture {
	t.Helper()
	ms, err := store.NewSQLMessageStore("sqlite", "file:"+name+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	t.Cleanup(func() { _ = ms.Close() })

	userStore := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	verifStore := store.NewVerificationStore(ms.DB(), ms.DriverName())
	inviteStore := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	starStore := store.NewStarStore(ms.DB(), ms.DriverName(), inviteStore)
	modStore, err := store.NewSQLModerationStore(ms.DB(), ms.DriverName())
	if err != nil {
		t.Fatalf("NewSQLModerationStore: %v", err)
	}
	if _, err := store.NewSQLReportStore(ms.DB(), ms.DriverName()); err != nil {
		t.Fatalf("NewSQLReportStore: %v", err)
	}
	suspension := authz.NewSuspensionPolicy(modStore)

	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	verifStore.SetClock(func() time.Time { return now })
	starStore.SetClock(func() time.Time { return now })

	hub := &spyVerifHub{}
	push := &spyVerifPush{}

	vh := NewVerificationHandler(verifStore, starStore, userStore)
	vh.SetHub(hub)
	vh.SetPushService(push)
	vh.SetSuspension(suspension)

	ah := NewAuthHandler(userStore)
	ah.SetVerificationStore(verifStore)
	ah.SetHub(hub)

	mh := NewMediaHandler(nil, ms)
	mh.SetVerificationStore(verifStore)

	fx := &verifAPIFixture{
		ms:          ms,
		userStore:   userStore,
		verifStore:  verifStore,
		starStore:   starStore,
		modStore:    modStore,
		handler:     vh,
		authHandler: ah,
		media:       mh,
		hub:         hub,
		push:        push,
		now:         now,
	}
	return fx
}

func (fx *verifAPIFixture) setNow(t time.Time) {
	fx.now = t
	fx.verifStore.SetClock(func() time.Time { return fx.now })
	fx.starStore.SetClock(func() time.Time { return fx.now })
}

func (fx *verifAPIFixture) seedUser(t *testing.T, username, displayName, role string, ageDays int, googleLinked bool) *store.User {
	t.Helper()
	u, err := fx.userStore.Register(username, displayName, "Secret123!")
	if err != nil {
		t.Fatalf("Register %s: %v", username, err)
	}
	createdAt := fx.now.Add(-time.Duration(ageDays) * 24 * time.Hour)
	_, err = fx.ms.DB().Exec(
		`UPDATE users SET system_role = ?, avatar_url = 'https://cdn.wuzz.test/av.jpg', created_at = ? WHERE id = ?`,
		role, createdAt.UTC().Format(time.RFC3339), u.ID,
	)
	if err != nil {
		t.Fatalf("update user %s: %v", username, err)
	}
	if googleLinked {
		_, err = fx.ms.DB().Exec(
			`INSERT INTO user_credentials (id, user_id, type, identifier, secret_data, created_at, updated_at) VALUES (?, ?, 'oauth', ?, 'sub', ?, ?)`,
			"cred-"+u.ID, u.ID, "google:"+u.ID, createdAt.UTC().Format(time.RFC3339), createdAt.UTC().Format(time.RFC3339),
		)
		if err != nil {
			t.Fatalf("insert google cred %s: %v", username, err)
		}
	}
	got, _ := fx.userStore.GetUserByID(u.ID)
	return got
}

func (fx *verifAPIFixture) grantStars(t *testing.T, userID string, amount int, key string) {
	t.Helper()
	if _, err := fx.starStore.TestGrant(context.Background(), "default", "admin", userID, amount, "seed", key); err != nil {
		t.Fatalf("TestGrant: %v", err)
	}
}

func (fx *verifAPIFixture) call(fn http.HandlerFunc, method, path string, body any, u *store.User, headers map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if u != nil {
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.UserClaims{
			UserID:     u.ID,
			Username:   u.Username,
			TenantID:   "default",
			SystemRole: u.SystemRole,
		})
		req = req.WithContext(ctx)
	}
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

func TestVerificationAPI_ConfigFlagsAndUserApplyApproveFlow(t *testing.T) {
	fx := newVerifAPIFixture(t, "verif_api_flow")
	admin := fx.seedUser(t, "verif_admin_1", "Admin", "wuzz_admin", 30, true)
	reviewer := fx.seedUser(t, "verif_rev_1", "Reviewer", "user", 30, true)
	buyer := fx.seedUser(t, "verif_buyer_1", "Buyer One", "user", 30, true)
	fx.grantStars(t, buyer.ID, 300, "grant-buyer-1")

	// 1. Default GET /api/config exposes verification flags (paid_registration_enabled=false)
	recCfg := fx.call(fx.media.Config, http.MethodGet, "/api/config", nil, nil, nil)
	if recCfg.Code != http.StatusOK {
		t.Fatalf("GET /api/config = %d", recCfg.Code)
	}
	var cfgResp AppConfigResponse
	_ = json.NewDecoder(recCfg.Body).Decode(&cfgResp)
	if cfgResp.Verification == nil || cfgResp.Verification.PaidRegistrationEnabled {
		t.Fatalf("expected verification config with paid_registration_enabled=false, got %+v", cfgResp.Verification)
	}

	// 2. Admin turns on paid_registration_enabled via PUT /api/admin/verifications/settings
	st := store.DefaultVerificationSettings()
	st.PaidRegistrationEnabled = true
	recSet := fx.call(fx.handler.RouteAdmin, http.MethodPut, "/api/admin/verifications/settings", st, admin, nil)
	if recSet.Code != http.StatusOK {
		t.Fatalf("PUT settings = %d: %s", recSet.Code, recSet.Body.String())
	}

	// 3. Admin delegates reviewer (regular user!)
	recAddRev := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/reviewers", map[string]string{
		"user": reviewer.Username,
		"note": "Tim Komunitas",
	}, admin, nil)
	if recAddRev.Code != http.StatusOK {
		t.Fatalf("POST reviewers = %d: %s", recAddRev.Code, recAddRev.Body.String())
	}

	// 4. Buyer checks /api/me/verification -> eligible=true
	recMe := fx.call(fx.handler.RouteMe, http.MethodGet, "/api/me/verification", nil, buyer, nil)
	if recMe.Code != http.StatusOK {
		t.Fatalf("GET /api/me/verification = %d: %s", recMe.Code, recMe.Body.String())
	}

	// 5. Buyer applies -> escrow hold 150 Star
	recApply := fx.call(fx.handler.RouteMe, http.MethodPost, "/api/me/verification/apply", map[string]any{
		"category":        "individual",
		"reference_links": []string{"https://instagram.com/buyer1"},
		"note":            "Akun resmi",
	}, buyer, map[string]string{"Idempotency-Key": "apply-1"})
	if recApply.Code != http.StatusOK {
		t.Fatalf("POST apply = %d: %s", recApply.Code, recApply.Body.String())
	}
	var applyResp struct {
		Application *store.VerificationApplication `json:"application"`
		Balance     int                            `json:"balance"`
	}
	_ = json.NewDecoder(recApply.Body).Decode(&applyResp)
	if applyResp.Application == nil || applyResp.Balance != 150 {
		t.Fatalf("unexpected apply response: %+v", applyResp)
	}

	// 6. Delegated reviewer sees application in queue and approves it
	recQueue := fx.call(fx.handler.RouteAdmin, http.MethodGet, "/api/admin/verifications/applications?status=pending_review", nil, reviewer, nil)
	if recQueue.Code != http.StatusOK {
		t.Fatalf("GET applications = %d: %s", recQueue.Code, recQueue.Body.String())
	}

	recApp := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/applications/"+applyResp.Application.ID+"/approve", map[string]string{
		"note": "Valid",
	}, reviewer, nil)
	if recApp.Code != http.StatusOK {
		t.Fatalf("POST approve = %d: %s", recApp.Code, recApp.Body.String())
	}

	updatedBuyer, _ := fx.userStore.GetUserByID(buyer.ID)
	if !updatedBuyer.IsVerified {
		t.Fatalf("expected buyer.IsVerified=true after approve")
	}
	// Wait briefly for async push goroutine
	time.Sleep(30 * time.Millisecond)
	if fx.push.count() == 0 {
		t.Fatalf("expected FCM push notification on approve")
	}
}

func TestVerificationAPI_DelegatedReviewerRBACAndSelfReview(t *testing.T) {
	fx := newVerifAPIFixture(t, "verif_api_rbac")
	admin := fx.seedUser(t, "rbac_admin", "Admin", "wuzz_admin", 30, true)
	reviewer := fx.seedUser(t, "rbac_rev", "Reviewer", "user", 30, true)
	fx.grantStars(t, reviewer.ID, 300, "grant-rev")

	st := store.DefaultVerificationSettings()
	st.PaidRegistrationEnabled = true
	_ = fx.verifStore.UpdateSettings(context.Background(), admin.ID, st)
	_ = fx.verifStore.GrantReviewer(context.Background(), admin.ID, reviewer.ID, "delegasi")

	// Delegated reviewer CAN check access
	recAcc := fx.call(fx.handler.RouteAdmin, http.MethodGet, "/api/admin/verifications/access", nil, reviewer, nil)
	if recAcc.Code != http.StatusOK {
		t.Fatalf("GET access = %d", recAcc.Code)
	}

	// Delegated reviewer FORBIDDEN (403) on admin-only endpoints
	forbiddenCalls := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPut, "/api/admin/verifications/settings", st},
		{http.MethodGet, "/api/admin/verifications/lookup?username=rbac_admin", nil},
		{http.MethodPost, "/api/admin/verifications/manual", map[string]any{"username": "rbac_admin", "category": "individual", "reason": "test", "admin_password": "x"}},
		{http.MethodPost, "/api/admin/verifications/" + admin.ID + "/revoke", map[string]string{"reason": "test"}},
		{http.MethodPost, "/api/admin/verifications/reviewers", map[string]string{"user": admin.Username}},
		{http.MethodGet, "/api/admin/verifications/audit", nil},
	}
	for _, tc := range forbiddenCalls {
		rec := fx.call(fx.handler.RouteAdmin, tc.method, tc.path, tc.body, reviewer, nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s by reviewer = %d, want 403", tc.method, tc.path, rec.Code)
		}
	}

	// Self-review forbidden (403 self_review_forbidden)
	recApply := fx.call(fx.handler.RouteMe, http.MethodPost, "/api/me/verification/apply", map[string]any{
		"category": "individual",
	}, reviewer, map[string]string{"Idempotency-Key": "rev-self-apply"})
	if recApply.Code != http.StatusOK {
		t.Fatalf("reviewer apply = %d: %s", recApply.Code, recApply.Body.String())
	}
	var applyResp struct {
		Application *store.VerificationApplication `json:"application"`
	}
	_ = json.NewDecoder(recApply.Body).Decode(&applyResp)

	recSelf := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/applications/"+applyResp.Application.ID+"/approve", nil, reviewer, nil)
	if recSelf.Code != http.StatusForbidden {
		t.Fatalf("self-review approve = %d, want 403", recSelf.Code)
	}
}

func TestVerificationAPI_RejectCooldownCancelAndRenewalAndProfileLock(t *testing.T) {
	fx := newVerifAPIFixture(t, "verif_api_lifecycle")
	admin := fx.seedUser(t, "lc_admin", "Admin", "wuzz_admin", 30, true)
	user := fx.seedUser(t, "lc_user", "User Awal", "user", 30, true)
	legacy := fx.seedUser(t, "lc_legacy", "Legacy Verified", "user", 30, true)
	_, _ = fx.ms.DB().Exec(`UPDATE users SET is_verified = 1 WHERE id = ?`, legacy.ID)
	fx.grantStars(t, user.ID, 500, "grant-lc")

	st := store.DefaultVerificationSettings()
	st.PaidRegistrationEnabled = true
	_ = fx.verifStore.UpdateSettings(context.Background(), admin.ID, st)

	// 1. User applies -> Reject -> full Star refund + 24h cooldown
	recApply := fx.call(fx.handler.RouteMe, http.MethodPost, "/api/me/verification/apply", map[string]any{
		"category": "community",
	}, user, map[string]string{"Idempotency-Key": "lc-apply-1"})
	if recApply.Code != http.StatusOK {
		t.Fatalf("apply 1 = %d", recApply.Code)
	}
	var app1 struct {
		Application *store.VerificationApplication `json:"application"`
	}
	_ = json.NewDecoder(recApply.Body).Decode(&app1)

	recRej := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/applications/"+app1.Application.ID+"/reject", map[string]string{
		"reason": "Tautan kurang jelas",
	}, admin, nil)
	if recRej.Code != http.StatusOK {
		t.Fatalf("reject = %d: %s", recRej.Code, recRej.Body.String())
	}
	wl, _ := fx.starStore.Wallet(context.Background(), "default", user.ID)
	if wl.Balance != 500 || wl.HeldStars != 0 {
		t.Fatalf("expected full refund 500, got %+v", wl)
	}

	// Cooldown blocks reapply -> 403
	recReapply := fx.call(fx.handler.RouteMe, http.MethodPost, "/api/me/verification/apply", map[string]any{
		"category": "community",
	}, user, map[string]string{"Idempotency-Key": "lc-apply-2"})
	if recReapply.Code != http.StatusForbidden {
		t.Fatalf("reapply during cooldown = %d, want 403", recReapply.Code)
	}

	// Advance clock past 24h cooldown -> apply & approve
	fx.setNow(fx.now.Add(25 * time.Hour))
	recApply2 := fx.call(fx.handler.RouteMe, http.MethodPost, "/api/me/verification/apply", map[string]any{
		"category": "community",
	}, user, map[string]string{"Idempotency-Key": "lc-apply-3"})
	if recApply2.Code != http.StatusOK {
		t.Fatalf("apply after cooldown = %d: %s", recApply2.Code, recApply2.Body.String())
	}
	var app2 struct {
		Application *store.VerificationApplication `json:"application"`
	}
	_ = json.NewDecoder(recApply2.Body).Decode(&app2)
	recApprove := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/applications/"+app2.Application.ID+"/approve", nil, admin, nil)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("approve 2 = %d", recApprove.Code)
	}

	// 2. Instant renewal at H-3 preserves remaining 3 days
	fx.setNow(fx.now.Add(27 * 24 * time.Hour))
	recRenew := fx.call(fx.handler.RouteMe, http.MethodPost, "/api/me/verification/renew", nil, user, map[string]string{"Idempotency-Key": "lc-renew-1"})
	if recRenew.Code != http.StatusOK {
		t.Fatalf("renew = %d: %s", recRenew.Code, recRenew.Body.String())
	}
	var renewResp struct {
		Verification *store.AccountVerification `json:"verification"`
	}
	_ = json.NewDecoder(recRenew.Body).Decode(&renewResp)
	expectedUntil := fx.now.Add(33 * 24 * time.Hour)
	if renewResp.Verification.VerifiedUntil == nil || renewResp.Verification.VerifiedUntil.Sub(expectedUntil).Abs() > time.Minute {
		t.Fatalf("expected verified_until ~%v, got %v", expectedUntil, renewResp.Verification.VerifiedUntil)
	}

	// 3. Profile Lock via UpdateProfile display_name change -> is_verified=false + profile_rereview
	recProf := fx.call(fx.authHandler.UpdateProfile, http.MethodPut, "/api/users/profile", map[string]string{
		"display_name": "User Ganti Nama",
	}, user, nil)
	if recProf.Code != http.StatusOK {
		t.Fatalf("UpdateProfile = %d: %s", recProf.Code, recProf.Body.String())
	}
	uAfter, _ := fx.userStore.GetUserByID(user.ID)
	if uAfter.IsVerified {
		t.Fatalf("expected IsVerified=false after display_name change")
	}

	// Approve re-review -> restores IsVerified=true with same VerifiedUntil
	recRRList := fx.call(fx.handler.RouteAdmin, http.MethodGet, "/api/admin/verifications/applications?status=pending_review&kind=profile_rereview", nil, admin, nil)
	if recRRList.Code != http.StatusOK {
		t.Fatalf("list rereview = %d", recRRList.Code)
	}
	var rrList struct {
		Applications []store.VerificationApplication `json:"applications"`
	}
	_ = json.NewDecoder(recRRList.Body).Decode(&rrList)
	if len(rrList.Applications) != 1 {
		t.Fatalf("expected 1 profile_rereview application, got %d", len(rrList.Applications))
	}
	recRRApprove := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/applications/"+rrList.Applications[0].ID+"/approve", nil, admin, nil)
	if recRRApprove.Code != http.StatusOK {
		t.Fatalf("approve rereview = %d", recRRApprove.Code)
	}
	uRestored, _ := fx.userStore.GetUserByID(user.ID)
	if !uRestored.IsVerified {
		t.Fatalf("expected IsVerified=true after rereview approve")
	}

	// 4. Legacy user appears in /api/admin/verifications/active
	recActive := fx.call(fx.handler.RouteAdmin, http.MethodGet, "/api/admin/verifications/active", nil, admin, nil)
	if recActive.Code != http.StatusOK {
		t.Fatalf("GET active = %d", recActive.Code)
	}
	var activeResp struct {
		Items []store.ActiveVerificationItem `json:"items"`
	}
	_ = json.NewDecoder(recActive.Body).Decode(&activeResp)
	foundLegacy := false
	for _, it := range activeResp.Items {
		if it.UserID == legacy.ID && it.IsLegacy && it.IsPermanent {
			foundLegacy = true
		}
	}
	if !foundLegacy {
		t.Fatalf("legacy verified user missing from /active: %+v", activeResp.Items)
	}
}

func TestVerificationAPI_ManualBypassAbuseTests(t *testing.T) {
	fx := newVerifAPIFixture(t, "verif_api_manual")
	admin := fx.seedUser(t, "man_admin", "Admin", "wuzz_admin", 30, true)
	mod := fx.seedUser(t, "man_mod", "Mod", "wuzz_moderator", 30, true)
	susp := fx.seedUser(t, "man_susp", "Suspended", "user", 30, true)
	target := fx.seedUser(t, "man_target", "Target", "user", 30, true)
	fx.grantStars(t, target.ID, 300, "grant-target")

	st := store.DefaultVerificationSettings()
	st.PaidRegistrationEnabled = true
	_ = fx.verifStore.UpdateSettings(context.Background(), admin.ID, st)

	// Target has pending application with 150 Star in escrow
	recApply := fx.call(fx.handler.RouteMe, http.MethodPost, "/api/me/verification/apply", map[string]any{
		"category": "public_figure",
	}, target, map[string]string{"Idempotency-Key": "man-target-apply"})
	if recApply.Code != http.StatusOK {
		t.Fatalf("target apply = %d", recApply.Code)
	}

	// Suspend target
	_, _ = fx.ms.DB().Exec(`UPDATE users SET suspended_at = ? WHERE id = ?`, fx.now.Format(time.RFC3339), susp.ID)

	// 1. Wrong admin password -> 401 + manual_grant_auth_failed in audit
	recBadPwd := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/manual", map[string]any{
		"username":       target.Username,
		"category":       "public_figure",
		"duration_days":  0,
		"reason":         "Mitra resmi",
		"admin_password": "WrongPassword!",
	}, admin, nil)
	if recBadPwd.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", recBadPwd.Code)
	}
	logs, _ := fx.verifStore.ListAuditLogs(context.Background(), store.VerifAuditManualGrantAuthFailed, "", 10)
	if len(logs) == 0 {
		t.Fatalf("expected manual_grant_auth_failed audit log")
	}

	// 2. Moderator forbidden (403)
	recMod := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/manual", map[string]any{
		"username":       target.Username,
		"category":       "public_figure",
		"duration_days":  0,
		"reason":         "Mitra resmi",
		"admin_password": "Secret123!",
	}, mod, nil)
	if recMod.Code != http.StatusForbidden {
		t.Fatalf("moderator manual grant = %d, want 403", recMod.Code)
	}

	// 3. Suspended target -> 409
	recSusp := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/manual", map[string]any{
		"username":       susp.Username,
		"category":       "public_figure",
		"duration_days":  0,
		"reason":         "Mitra resmi",
		"admin_password": "Secret123!",
	}, admin, nil)
	if recSusp.Code != http.StatusConflict {
		t.Fatalf("suspended target = %d, want 409", recSusp.Code)
	}

	// 4. Valid manual grant -> target verified, pending escrow refunded (balance back to 300), audit logged
	recOK := fx.call(fx.handler.RouteAdmin, http.MethodPost, "/api/admin/verifications/manual", map[string]any{
		"username":       "@" + target.Username,
		"category":       "public_figure",
		"duration_days":  0,
		"reason":         "Tokoh publik terverifikasi",
		"admin_password": "Secret123!",
	}, admin, nil)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid manual grant = %d: %s", recOK.Code, recOK.Body.String())
	}
	uTarget, _ := fx.userStore.GetUserByID(target.ID)
	if !uTarget.IsVerified {
		t.Fatalf("expected target.IsVerified=true")
	}
	wl, _ := fx.starStore.Wallet(context.Background(), "default", target.ID)
	if wl.Balance != 300 || wl.HeldStars != 0 {
		t.Fatalf("expected target escrow refunded to 300, got %+v", wl)
	}
}
