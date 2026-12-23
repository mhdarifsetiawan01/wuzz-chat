package authz_test

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/authz/infra"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/golang-jwt/jwt/v5"
)

type spyKicker struct {
	mu    sync.Mutex
	calls []kickCall
}

type kickCall struct {
	method         string
	userID         string
	deviceID       string
	exceptDeviceID string
	reason         string
}

func (k *spyKicker) KickClientByUserID(userID, exceptDeviceID, reason string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls = append(k.calls, kickCall{method: "user", userID: userID, exceptDeviceID: exceptDeviceID, reason: reason})
}

func (k *spyKicker) KickClientByDeviceID(userID, deviceID, closeMessage string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls = append(k.calls, kickCall{method: "device", userID: userID, deviceID: deviceID, reason: closeMessage})
}

func setupTestAuthServiceWithKicker(t *testing.T) (*authz.AuthService, *spyKicker, *store.SQLTokenStore) {
	t.Helper()
	sqlStore := newTestStore(t, "test_authz_wave2.db")

	userStore := store.NewSQLUserStore(sqlStore.DB(), sqlStore.DriverName())
	sessionStore := store.NewSQLSessionStore(sqlStore.DB(), sqlStore.DriverName())
	deviceStore := store.NewSQLDeviceStore(sqlStore.DB(), sqlStore.DriverName())
	tokenStore := store.NewSQLTokenStore(sqlStore.DB(), sqlStore.DriverName())
	transferStore := store.NewSQLTransferStore(sqlStore.DB(), sqlStore.DriverName())

	kicker := &spyKicker{}
	repo := infra.NewSQLAuthRepository(userStore, sessionStore, deviceStore, tokenStore, transferStore)
	svc := authz.NewAuthService(repo, kicker)
	return svc, kicker, tokenStore
}

func TestWave2_ChangePasswordRevokesAllTokensAndKicksWS(t *testing.T) {
	svc, kicker, tokenStore := setupTestAuthServiceWithKicker(t)

	reg, err := svc.Register(authz.RegisterInput{
		Username:    "pw_user",
		DisplayName: "PW User",
		Password:    "password123",
		DeviceID:    "dev-pw-1",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	claims, err := auth.ValidateToken(reg.Token)
	if err != nil {
		t.Fatalf("ValidateToken: %v", err)
	}

	if err := svc.ChangePassword(authz.ChangePasswordInput{
		UserID:      reg.UserID,
		OldPassword: "password123",
		NewPassword: "newPassword456",
		CurrentJTI:  claims.ID,
		TokenExp:    claims.ExpiresAt.Time,
	}); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	// Token lama masuk daftar revokasi per-JTI dan revokasi seluruh user aktif.
	if revoked, err := tokenStore.IsTokenRevoked(claims.ID); err != nil || !revoked {
		t.Fatalf("JTI lama harus ter-revoke setelah ChangePassword: revoked=%v err=%v", revoked, err)
	}
	if revoked, err := tokenStore.IsUserRevokedBefore(reg.UserID, time.Now().Add(-time.Second)); err != nil || !revoked {
		t.Fatalf("RevokeAllUserTokens harus tercatat untuk user setelah ChangePassword: revoked=%v err=%v", revoked, err)
	}
	sessions, err := svc.GetActiveSessions(reg.UserID, "")
	if err != nil {
		t.Fatalf("GetActiveSessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("semua sesi harus dicabut setelah ChangePassword, got %d", len(sessions))
	}

	kicker.mu.Lock()
	defer kicker.mu.Unlock()
	if len(kicker.calls) == 0 {
		t.Fatalf("WS aktif harus ditendang saat ChangePassword")
	}
	last := kicker.calls[len(kicker.calls)-1]
	if last.userID != reg.UserID || last.exceptDeviceID != "" {
		t.Fatalf("kick salah: %+v", last)
	}
}

func TestWave2_ConfirmOverrideRevokesEvictedDeviceSessions(t *testing.T) {
	svc, kicker, _ := setupTestAuthServiceWithKicker(t)

	reg, err := svc.Register(authz.RegisterInput{
		Username:    "evict_user",
		DisplayName: "Evict User",
		Password:    "password123",
		DeviceID:    "dev-old",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	oldClaims, err := auth.ValidateToken(reg.Token)
	if err != nil {
		t.Fatalf("ValidateToken: %v", err)
	}

	// Login dari perangkat kedua (memenuhi kuota maxActiveDevices=2).
	if _, conflict2nd, err := svc.Login(authz.LoginInput{
		Username: "evict_user",
		Password: "password123",
		DeviceID: "dev-second",
	}); err != nil || conflict2nd != nil {
		t.Fatalf("login second device should succeed within quota: err=%v conflict=%v", err, conflict2nd)
	}

	// Login dari perangkat ketiga -> conflict.
	_, conflict, err := svc.Login(authz.LoginInput{
		Username: "evict_user",
		Password: "password123",
		DeviceID: "dev-new",
	})
	if err != nil || conflict == nil {
		t.Fatalf("expected conflict for third device, err=%v conflict=%v", err, conflict)
	}

	newRes, conflict2, err := svc.Login(authz.LoginInput{
		Username:        "evict_user",
		Password:        "password123",
		DeviceID:        "dev-new",
		ConfirmOverride: true,
		KickDeviceID:    "dev-old",
	})
	if err != nil || conflict2 != nil || newRes == nil {
		t.Fatalf("ConfirmOverride login failed: err=%v conflict=%v res=%v", err, conflict2, newRes)
	}
	newClaims, err := auth.ValidateToken(newRes.Token)
	if err != nil {
		t.Fatalf("ValidateToken new: %v", err)
	}

	// Sesi dev-old tidak boleh masih aktif, hanya dev-new.
	sessions, err := svc.GetActiveSessions(reg.UserID, newClaims.ID)
	if err != nil {
		t.Fatalf("GetActiveSessions: %v", err)
	}
	for _, s := range sessions {
		if s.ID == oldClaims.ID || s.DeviceID == "dev-old" {
			t.Fatalf("sesi perangkat lama harus dicabut saat ConfirmOverride: %+v", sessions)
		}
	}

	kicker.mu.Lock()
	defer kicker.mu.Unlock()
	if len(kicker.calls) == 0 || kicker.calls[len(kicker.calls)-1].method != "device" || kicker.calls[len(kicker.calls)-1].deviceID != "dev-old" {
		t.Fatalf("ConfirmOverride harus menendang WS perangkat lama (dev-old): %+v", kicker.calls)
	}
}

func TestWave2_EmptyDeviceIDGeneratesBoundDevID(t *testing.T) {
	svc, _, _ := setupTestAuthServiceWithKicker(t)

	reg, err := svc.Register(authz.RegisterInput{
		Username:    "autodev_user",
		DisplayName: "AutoDev",
		Password:    "password123",
		DeviceID:    "",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	claims, err := auth.ValidateToken(reg.Token)
	if err != nil {
		t.Fatalf("ValidateToken: %v", err)
	}
	if !strings.HasPrefix(claims.DeviceID, "dev_") {
		t.Fatalf("claims.DeviceID harus diawali 'dev_' saat device_id kosong, got %q", claims.DeviceID)
	}
}

func TestWave2_RefreshTokenAtomicSingleUse(t *testing.T) {
	svc, _, _ := setupTestAuthServiceWithKicker(t)
	claims := loginClaims(t, svc, "atomic_refresh", "dev-atomic-1")
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(2 * time.Hour))

	// 1. Paralel: tepat 1 permintaan refresh yang boleh sukses, sisanya gagal ErrSessionExpired.
	const workers = 6
	var okCount atomic.Int32
	var expiredCount atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			clone := *claims
			res, err := svc.RefreshToken(authz.RefreshInput{Claims: &clone})
			if err == nil && res != nil && res.Refreshed && res.Token != "" {
				okCount.Add(1)
				return
			}
			if errors.Is(err, authz.ErrSessionExpired) {
				expiredCount.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if okCount.Load() != 1 {
		t.Fatalf("RefreshToken paralel harus sukses tepat 1x, got ok=%d expired=%d", okCount.Load(), expiredCount.Load())
	}

	// 2. Pemakaian ulang token lama secara berurutan -> wajib ditolak ErrSessionExpired.
	if _, err := svc.RefreshToken(authz.RefreshInput{Claims: claims}); !errors.Is(err, authz.ErrSessionExpired) {
		t.Fatalf("repeat refresh token lama harus ErrSessionExpired, got %v", err)
	}
}
