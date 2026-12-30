package api

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	authzinfra "github.com/bms-del112/wuzz-chat/internal/authz/infra"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	"github.com/bms-del112/wuzz-chat/internal/maintenance"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type AuthHandler struct {
	followHandler *FollowHandler
	accountEraser store.AccountEraser
	userStore     store.UserStore
	tokenStore    store.TokenStore
	sessionStore  store.SessionStore
	deviceStore   store.DeviceStore
	hub           WebSocketHub
	authSvc       *authz.AuthService

	// mediaReleaser (opsional): melepas foto profil lama yang diganti agar berkasnya dibersihkan PurgeWorker.
	mediaReleaser MediaReleaser

	// verificationStore (opsional): menegakkan Profile Lock Opsi A bila akun terverifikasi mengubah display_name.
	verificationStore *store.VerificationStore

	// googleLinkDeadline: batas waktu pengumuman penautan Google (zero = tidak ada pengumuman).
	googleLinkDeadline time.Time

	// requirePasswordForGoogleLink: flag Opsi 4B (wajib password pada POST /api/auth/me/google).
	requirePasswordForGoogleLink bool

	// linkFreeze: kebijakan pembekuan akun yang belum menautkan Google (nil = tidak ada pembekuan).
	linkFreeze *authz.LinkFreezePolicy
	// suspension: kebijakan penangguhan oleh moderator (nil = tidak ada). Dipakai GET /api/auth/me agar klien langsung
	// menampilkan layar "akun ditangguhkan" tanpa menunggu galat 403 dari rute lain.
	suspension *authz.SuspensionPolicy
}

func (h *AuthHandler) SetFollowHandler(f *FollowHandler) { h.followHandler = f }

func (h *AuthHandler) syncAuthRepo() {
	if h.userStore == nil {
		return
	}
	repo := authzinfra.NewSQLAuthRepository(h.userStore, h.sessionStore, h.deviceStore, h.tokenStore, nil)
	if h.authSvc == nil {
		h.authSvc = authz.NewAuthService(repo, h.hub)
	} else {
		h.authSvc.SetRepository(repo)
	}
}

func NewAuthHandler(us store.UserStore) *AuthHandler {
	h := &AuthHandler{userStore: us}
	h.syncAuthRepo()
	return h
}

// NewAuthHandlerWithService membuat AuthHandler dengan injeksi AuthService (Fase 2 Track B).
func NewAuthHandlerWithService(authSvc *authz.AuthService, us store.UserStore) *AuthHandler {
	h := &AuthHandler{
		authSvc:   authSvc,
		userStore: us,
	}
	if h.authSvc == nil {
		h.syncAuthRepo()
	}
	return h
}

// MediaReleaser melepas berkas media yang tidak lagi dirujuk (best-effort).
type MediaReleaser interface {
	Release(ctx context.Context, urls ...string)
}

// SetMediaReleaser memasang pelepas media untuk foto profil yang diganti. nil = berkas lama dibiarkan.
func (h *AuthHandler) SetMediaReleaser(r MediaReleaser) { h.mediaReleaser = r }

// SetVerificationStore memasang hook Profile Lock verifikasi akun pada UpdateProfile.
func (h *AuthHandler) SetVerificationStore(vs *store.VerificationStore) { h.verificationStore = vs }

func (h *AuthHandler) SetAuthService(authSvc *authz.AuthService) {
	h.authSvc = authSvc
	if h.hub != nil && h.authSvc != nil {
		h.authSvc.SetSessionKicker(h.hub)
	}
}

func (h *AuthHandler) SetTokenStore(ts store.TokenStore) {
	h.tokenStore = ts
	h.syncAuthRepo()
}

func (h *AuthHandler) SetSessionStore(ss store.SessionStore) {
	h.sessionStore = ss
	h.syncAuthRepo()
}

func (h *AuthHandler) SetDeviceStore(ds store.DeviceStore) {
	h.deviceStore = ds
	h.syncAuthRepo()
}

// SetGoogleLinkDeadline mengatur batas waktu pengumuman penautan Google. Zero mematikan pengumuman.
func (h *AuthHandler) SetGoogleLinkDeadline(deadline time.Time) {
	h.googleLinkDeadline = deadline
}

// SetRequirePasswordForGoogleLink mengaktifkan/mematikan mode ketat Opsi 4B pada POST /api/auth/me/google.
func (h *AuthHandler) SetRequirePasswordForGoogleLink(required bool) {
	h.requirePasswordForGoogleLink = required
}

// SetSuspension menyuntikkan kebijakan penangguhan akun ke service auth (nil = tidak ada penangguhan).
func (h *AuthHandler) SetSuspension(p *authz.SuspensionPolicy) {
	h.suspension = p
	h.authSvc.SetSuspension(p)
}

// SetLinkFreeze menyuntikkan kebijakan pembekuan. Handler memakainya untuk memberi tahu klien (google_link_frozen) dan
// untuk membuang cache status setelah Google ditautkan atau diputus.
func (h *AuthHandler) SetLinkFreeze(p *authz.LinkFreezePolicy) {
	h.linkFreeze = p
}

// googleLinkFrozen memberi tahu apakah akun ini sedang dibekukan (hanya benar bila pembekuan aktif).
func (h *AuthHandler) googleLinkFrozen(r *http.Request, user *store.User) bool {
	return user != nil && h.linkFreeze.IsFrozen(r.Context(), user.ID, user.TenantID)
}

// googleLinkRequiredBy mengembalikan batas waktu (RFC3339 UTC) bila akun ini perlu diingatkan menautkan Google, atau
// string kosong. Syarat: tenggat dikonfigurasi, Google aktif di server (jangan menjanjikan fitur yang tidak jalan),
// akun belum tertaut, dan akun berada di tenant default (tenant B2B tidak bisa memakai login Google).
func (h *AuthHandler) googleLinkRequiredBy(user *store.User, googleLinked bool) string {
	if h.googleLinkDeadline.IsZero() || user == nil || googleLinked {
		return ""
	}
	if h.authSvc == nil || !h.authSvc.GoogleEnabled() {
		return ""
	}
	if user.TenantID != "" && user.TenantID != tenantshared.DefaultTenantID {
		return ""
	}
	return h.googleLinkDeadline.UTC().Format(time.RFC3339)
}

// SetAccountEraser menyuntikkan penghapus akun (diperlukan untuk DELETE /api/auth/me).
func (h *AuthHandler) SetAccountEraser(e store.AccountEraser) {
	h.accountEraser = e
}

func (h *AuthHandler) SetHub(hub WebSocketHub) {
	h.hub = hub
	if h.authSvc != nil {
		h.authSvc.SetSessionKicker(hub)
	}
}

type RegisterRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
	DeviceID    string `json:"device_id"`
	Platform    string `json:"platform,omitempty"`
}

type LoginRequest struct {
	Username        string `json:"username"`
	Password        string `json:"password"`
	DeviceID        string `json:"device_id"`
	Platform        string `json:"platform,omitempty"`
	ConfirmOverride bool   `json:"confirm_override,omitempty"`
	KickDeviceID    string `json:"kick_device_id,omitempty"`
}

type AuthResponse struct {
	Token string      `json:"token"`
	User  *store.User `json:"user"`
	// Metode login akun, supaya klien tahu cara membuktikan kepemilikan untuk aksi sensitif tanpa panggilan tambahan:
	// akun Google-only (has_password=false) harus memakai re-auth Google, bukan password.
	HasPassword  bool `json:"has_password"`
	GoogleLinked bool `json:"google_linked"`
	// GoogleEmail: email akun Google yang tertaut (hanya untuk pemilik akun; kosong bila tak diketahui).
	GoogleEmail string `json:"google_email,omitempty"`
	// GoogleLinkRequiredBy diisi hanya bila akun diminta menautkan Google sebelum batas waktu tersebut (RFC3339 UTC).
	GoogleLinkRequiredBy string `json:"google_link_required_by,omitempty"`
	// GoogleLinkFrozen true bila akun dibekukan: klien harus menampilkan layar "tautkan Google untuk melanjutkan".
	GoogleLinkFrozen bool `json:"google_link_frozen,omitempty"`
}

// newAuthResponse merakit respons sesi lengkap dengan status metode login akun.
func (h *AuthHandler) newAuthResponse(r *http.Request, token string, user *store.User) AuthResponse {
	resp := AuthResponse{Token: token, User: user}
	if user != nil {
		resp.HasPassword = user.PasswordHash != ""
		if h.authSvc != nil {
			resp.GoogleLinked, resp.GoogleEmail, _ = h.authSvc.GoogleLinkInfo(r.Context(), user.ID)
		}
		resp.GoogleLinkRequiredBy = h.googleLinkRequiredBy(user, resp.GoogleLinked)
		resp.GoogleLinkFrozen = h.googleLinkFrozen(r, user)
	}
	return resp
}

func getClientIP(r *http.Request) string {
	return ratelimit.GetClientIP(r)
}

// parseDeviceName membaca User-Agent string dan mengembalikan nama ramah untuk perangkat.
// Contoh output: "Chrome on Windows", "Safari on iPhone", "Firefox on Android"
func parseDeviceName(userAgent string) string {
	ua := strings.ToLower(userAgent)

	// Deteksi Aplikasi Mobile Native
	if strings.Contains(ua, "wuzzchat") || strings.Contains(ua, "okhttp") || strings.Contains(ua, "react-native") || strings.Contains(ua, "expo") {
		if strings.Contains(ua, "ios") || strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad") {
			return "Aplikasi WuzzChat di iOS"
		}
		return "Aplikasi WuzzChat di Android"
	}

	// Deteksi OS
	os := "Unknown OS"
	switch {
	case strings.Contains(ua, "windows"):
		os = "Windows"
	case strings.Contains(ua, "iphone"):
		os = "iPhone"
	case strings.Contains(ua, "ipad"):
		os = "iPad"
	case strings.Contains(ua, "android"):
		os = "Android"
	case strings.Contains(ua, "mac os"):
		os = "Mac"
	case strings.Contains(ua, "linux"):
		os = "Linux"
	}

	// Deteksi browser
	browser := "Browser"
	switch {
	case strings.Contains(ua, "edg/"):
		browser = "Edge"
	case strings.Contains(ua, "chrome") && !strings.Contains(ua, "chromium"):
		browser = "Chrome"
	case strings.Contains(ua, "firefox"):
		browser = "Firefox"
	case strings.Contains(ua, "safari") && !strings.Contains(ua, "chrome"):
		browser = "Safari"
	case strings.Contains(ua, "opera") || strings.Contains(ua, "opr/"):
		browser = "Opera"
	}

	return browser + " on " + os
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	// Pendaftaran publik hanya untuk tenant default; user tenant B2B masuk lewat provisioning (/api/v1/auth/provision-token).
	if !tenantshared.MustFromContext(r.Context()).IsDefault() {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "pendaftaran publik tidak tersedia untuk tenant ini"})
		return
	}

	// Batasi ukuran request body maksimal 64 KB (Anti-DoS)
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid atau ukuran melebihi batas (maks 64KB)"}`, http.StatusBadRequest)
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	req.DisplayName = strings.TrimSpace(req.DisplayName)

	if req.DeviceID == "" {
		req.DeviceID = strings.TrimSpace(r.Header.Get("X-Device-ID"))
	}
	platform := strings.TrimSpace(req.Platform)
	if platform == "" {
		platform = strings.TrimSpace(r.Header.Get("X-Device-Platform"))
	}
	clientIP := getClientIP(r)
	log.Printf("[Auth] 📝 Register attempt: username=%q display_name=%q ip=%s platform=%q", req.Username, req.DisplayName, clientIP, platform)

	res, err := h.authSvc.Register(authz.RegisterInput{
		Ctx:         r.Context(),
		Username:    req.Username,
		DisplayName: req.DisplayName,
		Password:    req.Password,
		DeviceID:    req.DeviceID,
		Platform:    platform,
		UserAgent:   r.UserAgent(),
		IP:          clientIP,
	})
	if err != nil {
		log.Printf("[Auth] ❌ Register failed: username=%q err=%v ip=%s", req.Username, err, clientIP)
		if errors.Is(err, store.ErrUserExists) {
			http.Error(w, `{"error":"Username sudah digunakan, silakan pilih username lain"}`, http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": safePublicErrorNoLog(err, "Permintaan tidak dapat diproses. Silakan coba lagi.")})
		return
	}
	user, _ := h.userStore.GetUserByID(res.UserID)
	log.Printf("[Auth] ✅ Register success: username=%q user_id=%s ip=%s", req.Username, res.UserID, clientIP)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(h.newAuthResponse(r, res.Token, user))
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	if req.DeviceID == "" {
		req.DeviceID = strings.TrimSpace(r.Header.Get("X-Device-ID"))
	}
	platform := strings.TrimSpace(req.Platform)
	if platform == "" {
		platform = strings.TrimSpace(r.Header.Get("X-Device-Platform"))
	}

	clientIP := getClientIP(r)
	log.Printf("[Auth] 🔑 Login attempt: username=%q device_id=%q platform=%q override=%v kick=%q ip=%s", req.Username, req.DeviceID, platform, req.ConfirmOverride, req.KickDeviceID, clientIP)

	res, conflict, err := h.authSvc.Login(authz.LoginInput{
		Ctx:             r.Context(),
		Username:        req.Username,
		Password:        req.Password,
		DeviceID:        req.DeviceID,
		Platform:        platform,
		ConfirmOverride: req.ConfirmOverride,
		KickDeviceID:    req.KickDeviceID,
		UserAgent:       r.UserAgent(),
		IP:              clientIP,
	})
	if errors.Is(err, maintenance.ErrUnavailable) {
		maintenance.Respond(w, maintenance.ModeFeature)
		return
	}
	if conflict != nil {
		log.Printf("[Auth] ⚠️ Login conflict: username=%q reached max devices (2) from ip=%s", req.Username, clientIP)
		var activeDevices []store.Device
		if h.deviceStore != nil {
			user, _ := h.userStore.GetUserByUsernameWithContext(r.Context(), strings.TrimSpace(req.Username))
			if user != nil {
				activeDevices, _ = h.deviceStore.GetUserDevices(user.ID)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"error":          "DEVICE_LIMIT_REACHED",
			"code":           "DEVICE_LIMIT_REACHED",
			"message":        "Akun Anda saat ini sudah aktif di 2 perangkat lain.",
			"max_devices":    2,
			"active_devices": activeDevices,
		})
		return
	}
	if errors.Is(err, authz.ErrAccountSuspended) {
		log.Printf("[Auth] 🚫 Login ditolak (akun ditangguhkan): username=%q ip=%s", req.Username, clientIP)
		WriteAccountSuspended(w)
		return
	}
	if err != nil {
		log.Printf("[Auth] ❌ Login failed: username=%q err=%v ip=%s", req.Username, err, clientIP)
		http.Error(w, `{"error":"Username atau password salah"}`, http.StatusUnauthorized)
		return
	}
	user, _ := h.userStore.GetUserByID(res.UserID)
	log.Printf("[Auth] ✅ Login success: username=%q user_id=%s device_id=%q ip=%s", req.Username, res.UserID, req.DeviceID, clientIP)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h.newAuthResponse(r, res.Token, user))
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	// Status tautan Google hanya butuh UserID, jadi dibaca bersamaan dengan profil (bukan berurutan):
	// setiap kueri ke DB membayar satu putaran jaringan penuh.
	googleLinked := false
	googleEmail := ""
	googleDone := make(chan struct{})
	go func() {
		defer close(googleDone)
		if h.authSvc != nil {
			googleLinked, googleEmail, _ = h.authSvc.GoogleLinkInfo(r.Context(), claims.UserID)
		}
	}()

	user, err := h.userStore.GetUserByID(claims.UserID)
	<-googleDone
	if err != nil || user == nil {
		http.Error(w, `{"error":"User tidak ditemukan"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	response := meResponse{
		User:                 user,
		GoogleLinked:         googleLinked,
		GoogleEmail:          googleEmail,
		HasPassword:          user.PasswordHash != "",
		GoogleLinkRequiredBy: h.googleLinkRequiredBy(user, googleLinked),
		GoogleLinkFrozen:     h.googleLinkFrozen(r, user),
		AccountSuspended:     h.suspension.IsSuspended(r.Context(), claims.UserID),
	}
	if h.followHandler.profileCounts(w, r, claims.UserID, user.ID, response) {
		return
	}
	_ = json.NewEncoder(w).Encode(response)
}

// meResponse adalah profil sendiri ditambah status metode login (untuk menentukan UI: tautkan Google, ganti password, re-auth).
type meResponse struct {
	*store.User
	GoogleLinked bool `json:"google_linked"`
	// GoogleEmail: lihat AuthResponse.
	GoogleEmail string `json:"google_email,omitempty"`
	HasPassword bool   `json:"has_password"`
	// GoogleLinkRequiredBy dan GoogleLinkFrozen: lihat AuthResponse.
	GoogleLinkRequiredBy string `json:"google_link_required_by,omitempty"`
	GoogleLinkFrozen     bool   `json:"google_link_frozen,omitempty"`
	// AccountSuspended true bila akun ditangguhkan moderator: klien menampilkan layar "akun ditangguhkan" (hanya keluar,
	// hubungi support, atau hapus akun yang masih diizinkan server).
	AccountSuspended bool `json:"account_suspended,omitempty"`
}

type UpdateProfileRequest struct {
	DisplayName      string          `json:"display_name"`
	StatusMessage    string          `json:"status_message"`
	AvatarURL        string          `json:"avatar_url"`
	Bio              string          `json:"bio"`
	Role             string          `json:"role"`
	Metadata         json.RawMessage `json:"metadata"`
	IsPrivateAccount *bool           `json:"is_private_account,omitempty"`
}

func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req UpdateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	req.DisplayName = strings.TrimSpace(req.DisplayName)
	req.StatusMessage = strings.TrimSpace(req.StatusMessage)
	req.AvatarURL = strings.TrimSpace(req.AvatarURL)
	req.Bio = strings.TrimSpace(req.Bio)
	req.Role = strings.TrimSpace(req.Role)

	// Foto profil lama & status verifikasi dicatat sebelum diganti (zero query tambahan bila tidak mengubah avatar/nama).
	var prevUser *store.User
	if (h.mediaReleaser != nil && req.AvatarURL != "") || (h.verificationStore != nil && req.DisplayName != "") {
		if prev, perr := h.userStore.GetUserByID(claims.UserID); perr == nil && prev != nil {
			prevUser = prev
		}
	}

	updatedUser, err := h.userStore.UpdateProfileExtended(claims.UserID, req.DisplayName, req.StatusMessage, req.AvatarURL, req.Bio, req.Role, req.Metadata)
	if err != nil {
		http.Error(w, `{"error":"Gagal memperbarui profil"}`, http.StatusInternalServerError)
		return
	}
	if prevUser != nil && prevUser.AvatarURL != "" && prevUser.AvatarURL != updatedUser.AvatarURL && h.mediaReleaser != nil {
		h.mediaReleaser.Release(r.Context(), prevUser.AvatarURL)
	}

	// Profile Lock (Opsi A): hanya dipanggil bila akun terverifikasi mengubah display_name (0 overhead pada >99% request).
	if h.verificationStore != nil && prevUser != nil && prevUser.IsVerified && prevUser.DisplayName != updatedUser.DisplayName {
		if paused, _, perr := h.verificationStore.OnProfileIdentityChanged(
			r.Context(), updatedUser.ID, prevUser.DisplayName, updatedUser.DisplayName, prevUser.Username, updatedUser.Username,
		); perr != nil {
			log.Printf("⚠️ [Verification] gagal memicu Profile Lock untuk user %s: %v", updatedUser.ID, perr)
		} else if paused {
			updatedUser.IsVerified = false
		}
	}

	if req.IsPrivateAccount != nil {
		if h.followHandler != nil && h.followHandler.Ready {
			if _, err := h.followHandler.Service.Privacy(r.Context(), claims.UserID, &connection.PrivacyPatch{IsPrivate: req.IsPrivateAccount}); err != nil {
				followError(w, err)
				return
			}
			updatedUser.IsPrivateAccount = *req.IsPrivateAccount
		} else {
			userWithPrivacy, err := h.userStore.SetPrivateAccount(claims.UserID, *req.IsPrivateAccount)
			if err == nil && userWithPrivacy != nil {
				updatedUser = userWithPrivacy
			}
		}
	}

	if refresher, ok := h.hub.(interface {
		UpdateClientProfile(userID, displayName, avatarURL string, isVerified bool)
	}); ok && updatedUser != nil {
		refresher.UpdateClientProfile(updatedUser.ID, updatedUser.DisplayName, updatedUser.AvatarURL, updatedUser.IsVerified)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(updatedUser)
}

type UpdatePublicKeyRequest struct {
	PublicKey string `json:"public_key"`
	DeviceID  string `json:"device_id"`
}

// validateP256PublicKey memverifikasi bahwa public_key adalah JWK EC P-256 valid yang berada tepat di kurva NIST P-256
// dan tidak membawa komponen kunci privat ("d"). Mencegah injeksi kunci rusak/off-curve ke klien lawan bicara.
func validateP256PublicKey(raw string) error {
	var jwk struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
		D   string `json:"d"`
	}
	if err := json.Unmarshal([]byte(raw), &jwk); err != nil {
		return errors.New("format public_key harus berupa JSON JWK yang valid")
	}
	if jwk.D != "" {
		return errors.New("public_key tidak boleh memuat parameter kunci privat (d)")
	}
	if jwk.Kty != "EC" || jwk.Crv != "P-256" || jwk.X == "" || jwk.Y == "" {
		return errors.New("public_key harus berupa kunci EC kurva P-256")
	}
	xb, err := base64.RawURLEncoding.DecodeString(jwk.X)
	if err != nil || len(xb) != 32 {
		return errors.New("koordinat x kunci publik P-256 tidak valid")
	}
	yb, err := base64.RawURLEncoding.DecodeString(jwk.Y)
	if err != nil || len(yb) != 32 {
		return errors.New("koordinat y kunci publik P-256 tidak valid")
	}
	uncompressed := make([]byte, 65)
	uncompressed[0] = 0x04
	copy(uncompressed[1:33], xb)
	copy(uncompressed[33:65], yb)
	if _, err := ecdh.P256().NewPublicKey(uncompressed); err != nil {
		return errors.New("titik kunci publik tidak berada di kurva NIST P-256")
	}
	return nil
}

// UpdatePublicKey memperbarui kunci publik kriptografi E2EE milik user saat ini.
func (h *AuthHandler) UpdatePublicKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req UpdatePublicKeyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	req.PublicKey = strings.TrimSpace(req.PublicKey)
	if req.PublicKey == "" {
		http.Error(w, `{"error":"public_key tidak boleh kosong"}`, http.StatusBadRequest)
		return
	}
	if len(req.PublicKey) > 4096 {
		http.Error(w, `{"error":"public_key melebihi batas ukuran maksimum"}`, http.StatusBadRequest)
		return
	}
	if err := validateP256PublicKey(req.PublicKey); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": safePublicErrorNoLog(err, "Permintaan tidak dapat diproses. Silakan coba lagi.")})
		return
	}
	if strings.TrimSpace(req.DeviceID) == "" && strings.TrimSpace(claims.DeviceID) != "" {
		req.DeviceID = strings.TrimSpace(claims.DeviceID)
	}

	keyVersion, err := h.userStore.UpdatePublicKeyWithDevice(claims.UserID, req.PublicKey, req.DeviceID)
	if err != nil {
		if errors.Is(err, store.ErrKeyConflict) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error":       "KEY_ALREADY_REGISTERED",
				"message":     "Akun ini sudah aktif di perangkat lain. Kunci keamanan tidak dapat ditimpa otomatis.",
				"key_version": keyVersion,
			})
			return
		}
		http.Error(w, `{"error":"Gagal memperbarui kunci publik"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":      "ok",
		"message":     "Kunci publik berhasil disimpan",
		"public_key":  req.PublicKey,
		"key_version": keyVersion,
	})
}

type ResetPublicKeyRequest struct {
	PublicKey string `json:"public_key"`
	DeviceID  string `json:"device_id"`
	Password  string `json:"password"`
	// GoogleIDToken adalah alternatif password untuk akun yang tertaut ke Google (ID token baru, maks 5 menit).
	GoogleIDToken string `json:"google_id_token,omitempty"`
}

// ResetPublicKey mereset paksa kunci publik E2EE ke perangkat baru dan menaikkan key_version setelah verifikasi password.
func (h *AuthHandler) ResetPublicKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req ResetPublicKeyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	req.PublicKey = strings.TrimSpace(req.PublicKey)
	if req.PublicKey == "" {
		http.Error(w, `{"error":"public_key tidak boleh kosong"}`, http.StatusBadRequest)
		return
	}
	if len(req.PublicKey) > 4096 {
		http.Error(w, `{"error":"public_key melebihi batas ukuran maksimum"}`, http.StatusBadRequest)
		return
	}
	if err := validateP256PublicKey(req.PublicKey); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": safePublicErrorNoLog(err, "Permintaan tidak dapat diproses. Silakan coba lagi.")})
		return
	}
	if strings.TrimSpace(req.DeviceID) == "" && strings.TrimSpace(claims.DeviceID) != "" {
		req.DeviceID = strings.TrimSpace(claims.DeviceID)
	}

	if req.Password == "" && strings.TrimSpace(req.GoogleIDToken) == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Password wajib diisi untuk verifikasi identitas reset kunci",
		})
		return
	}

	if !h.verifyOwnership(w, r, claims.UserID, req.Password, req.GoogleIDToken, "Password salah. Verifikasi identitas reset kunci gagal.") {
		return
	}

	newKeyVer, err := h.userStore.ForceResetPublicKey(claims.UserID, req.PublicKey, req.DeviceID)
	if err != nil {
		http.Error(w, `{"error":"Gagal mereset kunci publik"}`, http.StatusInternalServerError)
		return
	}

	// Single Device Enforcement & Keamanan E2EE:
	// Segera tendang sesi WebSocket perangkat lama karena kunci enkripsi telah di-reset
	if h.hub != nil {
		h.hub.KickClientByUserID(claims.UserID, req.DeviceID, "SESSION_REPLACED: Kunci keamanan telah di-reset dari perangkat lain.")
	}

	// Revoke seluruh sesi login perangkat lain milik pengguna ini (Phase 1: Active Session Management)
	if h.sessionStore != nil && claims.ID != "" {
		if err := h.sessionStore.RevokeAllOtherSessions(claims.UserID, claims.ID); err != nil {
			log.Printf("⚠️ Gagal mencabut sesi perangkat lain saat reset kunci (user: %s): %v", claims.UserID, err)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":      "ok",
		"message":     "Kunci publik berhasil di-reset ke perangkat baru",
		"public_key":  req.PublicKey,
		"key_version": newKeyVer,
	})
}

type LogoutRequest struct {
	DeviceID string `json:"device_id"`
}

// Logout menangani proses logout pengguna, mencabut JWT aktif, dan melepaskan sesi active_device_id di database.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	deviceID := strings.TrimSpace(r.Header.Get("X-Device-ID"))
	if deviceID == "" {
		deviceID = strings.TrimSpace(r.URL.Query().Get("device_id"))
	}
	if deviceID == "" && r.Body != nil {
		var req LogoutRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		deviceID = strings.TrimSpace(req.DeviceID)
	}

	var exp time.Time
	if claims.ExpiresAt != nil {
		exp = claims.ExpiresAt.Time
	}
	_ = h.authSvc.Logout(authz.LogoutInput{
		JTI:      claims.ID,
		UserID:   claims.UserID,
		DeviceID: deviceID,
		TokenExp: exp,
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"message": "Berhasil logout dan melepaskan sesi perangkat aktif",
	})
}

// RefreshResponse adalah respons POST /api/auth/refresh.
type RefreshResponse struct {
	Refreshed bool      `json:"refreshed"`
	Token     string    `json:"token,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Refresh menerbitkan token baru (sliding renewal) bila token saat ini hampir kedaluwarsa.
// Dilindungi RequireJWT: token yang sudah dicabut atau kedaluwarsa ditolak 401 sebelum sampai sini.
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	res, err := h.authSvc.RefreshToken(authz.RefreshInput{
		Claims:    claims,
		UserAgent: r.UserAgent(),
		IP:        getClientIP(r),
	})
	if err != nil {
		if errors.Is(err, authz.ErrSessionExpired) {
			http.Error(w, `{"error":"Sesi berakhir, silakan login ulang"}`, http.StatusUnauthorized)
			return
		}
		if errors.Is(err, authz.ErrAccountSuspended) {
			WriteAccountSuspended(w)
			return
		}
		log.Printf("[Auth] ❌ Refresh gagal (user: %s): %v", claims.UserID, err)
		http.Error(w, `{"error":"Gagal memperbarui token"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(RefreshResponse{
		Refreshed: res.Refreshed,
		Token:     res.Token,
		ExpiresAt: res.ExpiresAt,
	})
}

type VerifyPasswordRequest struct {
	Password string `json:"password"`
}

// VerifyPassword memvalidasi password user untuk keperluan re-autentikasi / pre-check.
func (h *AuthHandler) VerifyPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req VerifyPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	if req.Password == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Password wajib diisi",
		})
		return
	}

	valid, err := h.userStore.VerifyPassword(claims.UserID, req.Password)
	if err != nil || !valid {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":   "error",
			"verified": false,
			"error":    "Password salah",
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "ok",
		"verified": true,
		"message":  "Password terverifikasi",
	})
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// ChangePassword memverifikasi password lama, memperbarui ke password baru, dan mencabut semua token aktif user.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	if req.OldPassword == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Password lama wajib diisi",
		})
		return
	}

	if err := h.authSvc.ChangePassword(authz.ChangePasswordInput{
		UserID:      claims.UserID,
		OldPassword: req.OldPassword,
		NewPassword: req.NewPassword,
		CurrentJTI:  claims.ID,
	}); err != nil {
		w.Header().Set("Content-Type", "application/json")
		if errors.Is(err, authz.ErrInvalidCredentials) {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "Password lama salah",
			})
			return
		}
		if errors.Is(err, authz.ErrSamePassword) {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "Password baru tidak boleh sama dengan password lama",
			})
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": safePublicError(err, "Gagal mengubah password. Silakan coba lagi."),
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"message": "Password berhasil diubah. Semua sesi aktif telah dicabut. Silakan login kembali.",
	})
}

// GetActiveSessions mengembalikan daftar sesi login aktif milik pengguna.
func (h *AuthHandler) GetActiveSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	sessionInfos, err := h.authSvc.GetActiveSessions(claims.UserID, claims.ID)
	if err != nil {
		http.Error(w, `{"error":"Gagal mengambil daftar sesi"}`, http.StatusInternalServerError)
		return
	}
	sessions := make([]store.Session, 0, len(sessionInfos))
	for _, s := range sessionInfos {
		sessions = append(sessions, store.Session{
			ID:        s.ID,
			DeviceID:  s.DeviceID,
			UserAgent: s.UserAgent,
			IPAddress: s.IP,
			CreatedAt: s.CreatedAt,
			IsCurrent: s.IsCurrent,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"sessions": sessions,
	})
}

// RevokeSession mencabut satu sesi tertentu dari jarak jauh (remote logout).
func (h *AuthHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	sessionID := strings.TrimPrefix(r.URL.Path, "/api/auth/sessions/")
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		http.Error(w, `{"error":"Session ID wajib disertakan"}`, http.StatusBadRequest)
		return
	}

	if err := h.authSvc.RevokeSession(sessionID, claims.UserID); err != nil {
		if errors.Is(err, store.ErrSessionNotFound) {
			http.Error(w, `{"error":"Sesi tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error":"Gagal mencabut sesi"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"message": "Sesi berhasil dicabut",
	})
}

// RevokeAllOtherSessions mencabut seluruh sesi aktif milik user selain sesi yang sedang digunakan saat ini.
func (h *AuthHandler) RevokeAllOtherSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method tidak diizinkan"}`, http.StatusMethodNotAllowed)
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	currentDeviceID := strings.TrimSpace(r.Header.Get("X-Device-ID"))
	if err := h.authSvc.RevokeAllOtherSessions(claims.UserID, claims.ID, currentDeviceID); err != nil {
		http.Error(w, `{"error":"Gagal mencabut sesi lain"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"message": "Seluruh sesi lain berhasil dicabut",
	})
}

// DeleteAccountRequest adalah payload DELETE /api/auth/me.
type DeleteAccountRequest struct {
	Password string `json:"password"`
	// GoogleIDToken adalah alternatif password untuk akun yang tertaut ke Google (ID token baru, maks 5 menit).
	GoogleIDToken string `json:"google_id_token,omitempty"`
}

// DeleteAccount menghapus akun pemanggil secara permanen setelah re-autentikasi password.
func (h *AuthHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte(`{"error":"Method tidak diizinkan"}`))
		return
	}

	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"Unauthorized"}`))
		return
	}
	if h.accountEraser == nil || h.userStore == nil {
		w.WriteHeader(http.StatusNotImplemented)
		_, _ = w.Write([]byte(`{"error":"Hapus akun tidak tersedia"}`))
		return
	}

	var req DeleteAccountRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil || (req.Password == "" && strings.TrimSpace(req.GoogleIDToken) == "") {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Password wajib diisi"}`))
		return
	}

	if !h.verifyOwnership(w, r, claims.UserID, req.Password, req.GoogleIDToken, "Password salah") {
		return
	}

	if err := h.accountEraser.EraseUser(r.Context(), claims.UserID); err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"Akun tidak ditemukan"}`))
			return
		}
		log.Printf("⚠️ [DeleteAccount] gagal menghapus %s: %v", claims.UserID, err)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"Gagal menghapus akun, coba lagi"}`))
		return
	}

	if h.tokenStore != nil {
		_ = h.tokenStore.RevokeAllUserTokens(claims.UserID)
	}
	if h.hub != nil {
		h.hub.KickClientByUserID(claims.UserID, "", "ACCOUNT_DELETED: Akun telah dihapus.")
	}

	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"message": "Akun dan data pribadi Anda telah dihapus.",
	})
}
