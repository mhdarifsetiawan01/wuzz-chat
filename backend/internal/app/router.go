package app

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	"github.com/bms-del112/wuzz-chat/internal/storage"
)

// setupRouter mendaftarkan seluruh rute HTTP & WebSocket mux yang dikelompokkan
// rapi berdasarkan domain fungsional.
func (a *Application) setupRouter() http.Handler {
	mux := http.NewServeMux()

	// Helper CORS Middleware untuk REST API
	withCORS := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			a.CorsValidator.Middleware(h).ServeHTTP(w, r)
		}
	}

	// =========================================================================
	// 1. HEALTH CHECK & PUBLIC CONFIGURATION
	// =========================================================================
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok","time":"%s"}`, time.Now().UTC().Format(time.RFC3339))
	})
	mux.HandleFunc("GET /internal/maintenance/ready", func(w http.ResponseWriter, _ *http.Request) {
		if !a.Maintenance.Ready() {
			http.Error(w, "maintenance state unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, `{"status":"ok"}`)
	})

	// Info versi aplikasi mobile (publik, tanpa auth; dikecualikan dari gatekeeper versi)
	if a.Config != nil {
		versionInfo := api.NewVersionInfoHandler(
			a.Config.MinMobileBuild, a.Config.LatestMobileBuild, a.Config.LatestMobileVersion,
			a.Config.MobileReleaseNotes, a.Config.PlayStoreURL, a.Config.AppStoreURL, a.Config.APKDownloadURL,
		)
		mux.HandleFunc(api.VersionInfoPath, withCORS(versionInfo.ServeHTTP))
	}

	if a.MediaHandler != nil {
		mux.HandleFunc("/api/config", withCORS(a.MediaHandler.Config))
	}

	// =========================================================================
	// 1B. OPENAPI SPECIFICATION & API DOCUMENTATION (Milestone 6)
	// =========================================================================
	if a.OpenAPIHandler != nil && a.Config != nil && a.Config.EnableAPIDocs {
		mux.HandleFunc("/api/openapi.yaml", withCORS(a.OpenAPIHandler.ServeOpenAPISpec))
		mux.HandleFunc("/api/docs", withCORS(a.OpenAPIHandler.ServeDocsUI))
	}

	// =========================================================================
	// 2. STATIC UPLOADS & MEDIA ATTACHMENTS
	// =========================================================================
	uploadDir := a.Config.UploadDir
	if uploadDir == "" {
		uploadDir = "./uploads"
	}
	_ = storage.EnsureDir(uploadDir)
	fileServer := http.FileServer(api.NewUploadsFileSystem(uploadDir))
	fileHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		fileServer.ServeHTTP(w, r)
	})
	mux.Handle("/uploads/", http.StripPrefix("/uploads/", api.UploadsSecurityHeaders(a.CorsValidator.Middleware(fileHandler))))

	if a.MediaHandler != nil {
		// Kuota per user (batas longgar agar burst kirim banyak gambar/voice note tetap aman)
		uploadLimiter := ratelimit.NewIPRateLimiter(40, time.Minute)
		mux.HandleFunc("/api/media/upload", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(api.UserRateLimit(uploadLimiter)(http.HandlerFunc(a.MediaHandler.Upload))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/media/signed-upload-url", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(api.UserRateLimit(uploadLimiter)(http.HandlerFunc(a.MediaHandler.CreateSignedUploadURL))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/media/ack", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.MediaHandler.AcknowledgeDownload)).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 3. LINK PREVIEW SCRAPER
	// =========================================================================
	if a.LinkPreviewHandler != nil {
		mux.HandleFunc("/api/link-preview", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.LinkPreviewHandler.ServeHTTP)).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 4. AUTHENTICATION & IDENTITY (Dual-Tier Rate Limited)
	// =========================================================================
	// Percobaan password oleh pengguna yang sudah login (hapus akun, verifikasi, ganti password): batasi agar token curian
	// tidak bisa dipakai menebak password. Kuota per user, longgar untuk pemakaian sah.
	passwordAttemptLimiter := ratelimit.NewIPRateLimiter(10, 15*time.Minute)
	passwordAttemptLimit := api.UserRateLimitMsg(passwordAttemptLimiter, "Terlalu banyak percobaan password, coba lagi dalam 15 menit.", 900)

	if a.AuthHandler != nil {
		mux.HandleFunc("/api/auth/register", withCORS(func(w http.ResponseWriter, r *http.Request) {
			ratelimit.DualRateLimitMiddleware(a.AuthLimiter)(http.HandlerFunc(a.AuthHandler.Register)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/login", withCORS(func(w http.ResponseWriter, r *http.Request) {
			ratelimit.DualRateLimitMiddleware(a.AuthLimiter)(http.HandlerFunc(a.AuthHandler.Login)).ServeHTTP(w, r)
		}))
		// Login Google: login/daftar/tautkan memakai pembatas IP yang sama dengan login password (anti tebak password
		// lewat jalur tautkan). Pengelolaan tautan memakai pembatas percobaan password per pengguna.
		mux.HandleFunc("/api/auth/google", withCORS(func(w http.ResponseWriter, r *http.Request) {
			ratelimit.DualRateLimitMiddleware(a.AuthLimiter)(http.HandlerFunc(a.AuthHandler.GoogleSignIn)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/google/register", withCORS(func(w http.ResponseWriter, r *http.Request) {
			ratelimit.DualRateLimitMiddleware(a.AuthLimiter)(http.HandlerFunc(a.AuthHandler.GoogleRegister)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/google/link", withCORS(func(w http.ResponseWriter, r *http.Request) {
			ratelimit.DualRateLimitMiddleware(a.AuthLimiter)(http.HandlerFunc(a.AuthHandler.GoogleLinkExisting)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/me/google", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(passwordAttemptLimit(http.HandlerFunc(a.AuthHandler.ManageGoogle))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/me", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodDelete {
				auth.RequireJWT()(passwordAttemptLimit(http.HandlerFunc(a.AuthHandler.DeleteAccount))).ServeHTTP(w, r)
				return
			}
			auth.RequireJWT()(http.HandlerFunc(a.AuthHandler.Me)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/refresh", withCORS(func(w http.ResponseWriter, r *http.Request) {
			// Per-user rate limit (bukan AuthLimiter IP) agar NAT bersama tetap aman sambil mencegah spam/race refresh.
			refreshLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Minute), "Terlalu banyak permintaan pembaruan sesi, coba lagi sebentar lagi.", 60)
			auth.RequireJWT()(refreshLimit(http.HandlerFunc(a.AuthHandler.Refresh))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/logout", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.AuthHandler.Logout)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/sessions/revoke-others", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.AuthHandler.RevokeAllOtherSessions)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/sessions", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.AuthHandler.GetActiveSessions)).ServeHTTP(w, r)
		}))
		sessionRevokeLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Minute), "Terlalu banyak permintaan pencabutan sesi, coba lagi sebentar lagi.", 60)
		mux.HandleFunc("/api/auth/sessions/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(sessionRevokeLimit(http.HandlerFunc(a.AuthHandler.RevokeSession))).ServeHTTP(w, r)
		}))
		if a.DeviceHandler != nil {
			mux.HandleFunc("/api/auth/devices", withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(http.HandlerFunc(a.DeviceHandler.ListDevices)).ServeHTTP(w, r)
			}))
			mux.HandleFunc("/api/auth/devices/", withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(http.HandlerFunc(a.DeviceHandler.RemoveDevice)).ServeHTTP(w, r)
			}))
		}
		if a.CredentialHandler != nil {
			mux.HandleFunc("/api/auth/credentials", withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(http.HandlerFunc(a.CredentialHandler.ListCredentials)).ServeHTTP(w, r)
			}))
		}
		mux.HandleFunc("/api/auth/profile", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.AuthHandler.UpdateProfile)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/verify-password", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(passwordAttemptLimit(http.HandlerFunc(a.AuthHandler.VerifyPassword))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/auth/change-password", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(passwordAttemptLimit(http.HandlerFunc(a.AuthHandler.ChangePassword))).ServeHTTP(w, r)
		}))
		publicKeyReadLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(120, time.Minute), "Terlalu banyak permintaan kunci publik, coba lagi sebentar.", 60)
		publicKeyReadHandler := optionalJWTMiddleware(publicKeyReadLimit(http.HandlerFunc(a.ChatHandler.GetUserPublicKey)))
		mux.HandleFunc("/api/auth/public-key", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				if a.ChatHandler != nil {
					publicKeyReadHandler.ServeHTTP(w, r)
					return
				}
			}
			auth.RequireJWT()(http.HandlerFunc(a.AuthHandler.UpdatePublicKey)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/user/public-key/reset", withCORS(func(w http.ResponseWriter, r *http.Request) {
			// Verifikasi password/Google di dalamnya: batasi percobaan agar token curian tak bisa dipakai menebak password.
			auth.RequireJWT()(passwordAttemptLimit(http.HandlerFunc(a.AuthHandler.ResetPublicKey))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/users/public-key", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				if a.ChatHandler != nil {
					publicKeyReadHandler.ServeHTTP(w, r)
					return
				}
			}
			auth.RequireJWT()(http.HandlerFunc(a.AuthHandler.UpdatePublicKey)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/users/public-key/reset", withCORS(func(w http.ResponseWriter, r *http.Request) {
			// Verifikasi password/Google di dalamnya: batasi percobaan agar token curian tak bisa dipakai menebak password.
			auth.RequireJWT()(passwordAttemptLimit(http.HandlerFunc(a.AuthHandler.ResetPublicKey))).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 4B. EXTERNAL B2B & JIT PROVISIONING GATEWAY (Milestone 3)
	// =========================================================================
	if a.ProvisioningHandler != nil {
		b2bProvisionLimit := ratelimit.RateLimitMiddleware(ratelimit.NewIPRateLimiter(60, time.Minute))
		b2bExchangeLimit := ratelimit.RateLimitMiddleware(ratelimit.NewIPRateLimiter(30, time.Minute))
		mux.HandleFunc("/api/v1/auth/provision-token", withCORS(func(w http.ResponseWriter, r *http.Request) {
			b2bProvisionLimit(api.B2BAuthGuard(a.TenantService)(http.HandlerFunc(a.ProvisioningHandler.ProvisionToken))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/v1/auth/exchange", withCORS(func(w http.ResponseWriter, r *http.Request) {
			b2bExchangeLimit(http.HandlerFunc(a.ProvisioningHandler.ExchangeToken)).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 5. E2EE DEVICE KEY TRANSFER (QR CODE)
	// =========================================================================
	if a.TransferHandler != nil {
		transferCreateLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(10, 15*time.Minute), "Terlalu banyak pembuatan sesi transfer kunci, coba lagi nanti.", 900)
		transferConsumeLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(15, 15*time.Minute), "Terlalu banyak percobaan klaim transfer kunci, coba lagi nanti.", 900)
		mux.HandleFunc("/api/users/transfer/create", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(transferCreateLimit(http.HandlerFunc(a.TransferHandler.CreateSession))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/users/transfer/consume", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(transferConsumeLimit(http.HandlerFunc(a.TransferHandler.ConsumeSession))).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 6. CHAT & MESSAGING (Direct, Pin, Forward, Receipt)
	// =========================================================================
	if a.ChatHandler != nil {
		userSearchLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan pencarian pengguna, coba lagi sebentar lagi.", 60)
		userProfileLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(120, time.Minute), "Terlalu banyak permintaan profil pengguna, coba lagi sebentar lagi.", 60)
		mux.HandleFunc("/api/users/search", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(userSearchLimit(http.HandlerFunc(a.ChatHandler.SearchUsers))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/users/profile", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(userProfileLimit(http.HandlerFunc(a.ChatHandler.GetUserProfile))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/conversations", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.StartDirectChat)).ServeHTTP(w, r)
			} else if r.Method == http.MethodDelete {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.ClearConversation)).ServeHTTP(w, r)
			} else {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.GetConversations)).ServeHTTP(w, r)
			}
		}))
		mux.HandleFunc("/api/conversations/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.ConversationAction)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/conversations/clear", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.ClearConversation)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/conversations/pin", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.PinConversation)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/conversations/unpin", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.UnpinConversation)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/conversations/mute", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.MuteConversation)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/conversations/unmute", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.UnmuteConversation)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.GetMessages)).ServeHTTP(w, r)
			} else if r.Method == http.MethodPut {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.EditMessage)).ServeHTTP(w, r)
			} else if r.Method == http.MethodDelete || r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.DeleteMessage)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages/edit", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut || r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.EditMessage)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages/delete", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.DeleteMessage)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/messages/forward", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.ForwardMessage)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages/receipt", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.UpdateReceipt)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages/pin", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.PinMessage)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages/unpin", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.UnpinMessage)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages/pinned", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.GetPinnedMessages)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/messages/search", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				auth.RequireJWT()(http.HandlerFunc(a.ChatHandler.SearchMessages)).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
	}

	// =========================================================================
	// 7. GROUP CHAT & FORUM ENGINE
	// =========================================================================
	if a.GroupHandler != nil {
		groupCreateLimiter := ratelimit.NewIPRateLimiter(15, 10*time.Minute)
		groupCreateRoute := api.UserRateLimitMsg(groupCreateLimiter, "Terlalu banyak pembuatan grup, coba lagi sebentar.", 120)(http.HandlerFunc(a.GroupHandler.CreateGroup))
		mux.HandleFunc("/api/groups", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				auth.RequireJWT()(groupCreateRoute).ServeHTTP(w, r)
			} else {
				http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			}
		}))
		mux.HandleFunc("/api/forums/mine", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.GroupHandler.GetMyForums)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/groups/search", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.GroupHandler.SearchPublicGroups)).ServeHTTP(w, r)
		}))
		groupPurchaseLimiter := ratelimit.NewIPRateLimiter(10, time.Hour)
		groupPaidEditLimiter := ratelimit.NewIPRateLimiter(20, time.Hour)
		groupOwnershipLimiter := ratelimit.NewIPRateLimiter(15, time.Hour)
		groupEditLimiter := ratelimit.NewIPRateLimiter(30, 10*time.Minute)
		groupLiveLimiter := ratelimit.NewIPRateLimiter(60, time.Minute)
		groupPurchaseRoute := api.UserRateLimitMsg(groupPurchaseLimiter, "Terlalu banyak permohonan atau pembayaran, coba lagi nanti.", 600)(http.HandlerFunc(a.GroupHandler.RouteGroupRequest))
		groupPaidEditRoute := api.UserRateLimitMsg(groupPaidEditLimiter, "Terlalu banyak perubahan pengaturan grup berbayar, coba lagi nanti.", 300)(http.HandlerFunc(a.GroupHandler.RouteGroupRequest))
		groupOwnershipRoute := api.UserRateLimitMsg(groupOwnershipLimiter, "Terlalu banyak permintaan pengelolaan kepemilikan/penghapusan grup, coba lagi nanti.", 300)(http.HandlerFunc(a.GroupHandler.RouteGroupRequest))
		groupEditRoute := api.UserRateLimitMsg(groupEditLimiter, "Terlalu banyak perubahan info grup, coba lagi sebentar.", 60)(http.HandlerFunc(a.GroupHandler.RouteGroupRequest))
		groupDefaultRoute := http.HandlerFunc(a.GroupHandler.RouteGroupRequest)
		groupLiveLimit := api.UserRateLimitMsg(groupLiveLimiter, "Terlalu banyak permintaan live streaming, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/groups/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			if a.LiveHandler != nil && (strings.HasSuffix(r.URL.Path, "/lives") || strings.HasSuffix(r.URL.Path, "/lives/active")) {
				auth.RequireJWT()(groupLiveLimit(http.HandlerFunc(a.LiveHandler.HandleGroupLives))).ServeHTTP(w, r)
				return
			}
			if a.VoiceHandler != nil && (strings.HasSuffix(r.URL.Path, "/voice-rooms") || strings.HasSuffix(r.URL.Path, "/voice-rooms/active")) {
				auth.RequireJWT()(groupLiveLimit(http.HandlerFunc(a.VoiceHandler.HandleGroupVoiceRooms))).ServeHTTP(w, r)
				return
			}
			next := http.Handler(groupDefaultRoute)
			if r.Method == http.MethodPost && (strings.HasSuffix(r.URL.Path, "/purchase") || strings.HasSuffix(r.URL.Path, "/join-request")) {
				next = groupPurchaseRoute
			} else if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/paid") {
				next = groupPaidEditRoute
			} else if (r.Method == http.MethodPost && (strings.HasSuffix(r.URL.Path, "/transfer-ownership") || strings.HasSuffix(r.URL.Path, "/restore"))) ||
				(r.Method == http.MethodDelete && !strings.Contains(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/groups/"), "/"), "/")) {
				next = groupOwnershipRoute
			} else if r.Method == http.MethodPatch && !strings.Contains(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/groups/"), "/"), "/") {
				next = groupEditRoute
			}
			auth.RequireJWT()(next).ServeHTTP(w, r)
		}))
	}

	// Tautan undangan grup privat: semua butuh login. Pengajuan gabung 10/jam per pengguna, pratinjau/batal 60/jam.
	if a.GroupHandler != nil {
		inviteJoinLimiter := ratelimit.NewIPRateLimiter(10, time.Hour)
		inviteReadLimiter := ratelimit.NewIPRateLimiter(60, time.Hour)
		inviteJoin := api.UserRateLimitMsg(inviteJoinLimiter, "Terlalu banyak permohonan bergabung, coba lagi nanti.", 600)(http.HandlerFunc(a.GroupHandler.RouteInviteRequest))
		inviteRead := api.UserRateLimitMsg(inviteReadLimiter, "Terlalu banyak permintaan, coba lagi nanti.", 600)(http.HandlerFunc(a.GroupHandler.RouteInviteRequest))
		mux.HandleFunc("/api/invites/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			next := inviteRead
			if r.Method == http.MethodPost {
				next = inviteJoin
			}
			auth.RequireJWT()(next).ServeHTTP(w, r)
		}))
	}

	// Tautan pendek grup/subgrup: pembuatan butuh JWT (anggota), penerjemahan kode publik tetapi dibatasi per IP.
	if a.ShortLinkHandler != nil {
		linkResolveLimiter := ratelimit.NewIPRateLimiter(60, time.Minute)
		mux.HandleFunc("/api/links", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.ShortLinkHandler.Create)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/links/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			api.UserRateLimit(linkResolveLimiter)(http.HandlerFunc(a.ShortLinkHandler.Resolve)).ServeHTTP(w, r)
		}))
	}

	// Star & grup berbayar (V2 Tahap 2a): dompet milik pemanggil dan alat admin. Sakelar mati = handler nil = 404.
	if a.StarsHandler != nil {
		starsAdminLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan, coba lagi sebentar lagi.", 60)
		// Pembelian Star lewat Play (Tahap 2b): dibatasi 30/jam per pengguna; tiap permintaan bisa memanggil Google.
		starsPurchaseLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Hour), "Terlalu banyak percobaan pembelian, coba lagi nanti.", 600)
		mux.HandleFunc("/api/me/stars/purchases", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(starsPurchaseLimit(http.HandlerFunc(a.StarsHandler.HandleMe))).ServeHTTP(w, r)
		}))
		// Daftar menjadi Creator: pengajuan 5/jam per pengguna (pembacaan status lewat rute umum di bawah).
		creatorApplyLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(5, time.Hour), "Terlalu banyak percobaan, coba lagi nanti.", 600)
		mux.HandleFunc("/api/me/stars/creator-application", withCORS(func(w http.ResponseWriter, r *http.Request) {
			next := http.Handler(http.HandlerFunc(a.StarsHandler.HandleMe))
			if r.Method == http.MethodPost {
				next = creatorApplyLimit(next)
			}
			auth.RequireJWT()(next).ServeHTTP(w, r)
		}))
		for _, p := range []string{"/api/me/stars", "/api/me/stars/"} {
			mux.HandleFunc(p, withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(http.HandlerFunc(a.StarsHandler.HandleMe)).ServeHTTP(w, r)
			}))
		}
		mux.HandleFunc("/api/admin/stars/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(starsAdminLimit(http.HandlerFunc(a.StarsHandler.HandleAdmin))).ServeHTTP(w, r)
		}))
	}

	// Sistem Verifikasi Akun (is_verified)
	if a.VerificationHandler != nil {
		verifUserLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Minute), "Terlalu banyak permintaan verifikasi, coba lagi sebentar lagi.", 60)
		verifAdminLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan admin, coba lagi sebentar lagi.", 60)
		verifManualGrantLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(10, 15*time.Minute), "Terlalu banyak percobaan pemberian lencana manual. Coba lagi dalam 15 menit.", 900)
		for _, p := range []string{"/api/me/verification", "/api/me/verification/"} {
			mux.HandleFunc(p, withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(verifUserLimit(http.HandlerFunc(a.VerificationHandler.RouteMe))).ServeHTTP(w, r)
			}))
		}
		mux.HandleFunc("/api/admin/verifications/manual", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(verifManualGrantLimit(http.HandlerFunc(a.VerificationHandler.RouteAdmin))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/admin/verifications/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(verifAdminLimit(http.HandlerFunc(a.VerificationHandler.RouteAdmin))).ServeHTTP(w, r)
		}))
	}

	// Status paket milik pemanggil (batas forum aktif, durasi yang diizinkan).
	if a.EntitlementHandler != nil {
		mux.HandleFunc("/api/me/entitlement", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.EntitlementHandler.HandleMine)).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 8. GROUP MEMORY AI (DRAFT REVIEW & MEMBER KNOWLEDGE)
	// =========================================================================
	if a.MemoryHandler != nil {
		mux.HandleFunc("/api/memory/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.MemoryHandler.RouteMemoryRequest)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/memories/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.MemoryHandler.RouteApprovedMemoryRequest)).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 9. PUSH NOTIFICATIONS (WEB PUSH VAPID)
	// =========================================================================
	if a.NotificationHandler != nil {
		mux.HandleFunc("/api/notifications/vapid-public-key", withCORS(a.NotificationHandler.GetVAPIDPublicKey))
		pushSubLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Minute), "Terlalu banyak permintaan registrasi notifikasi, coba lagi sebentar lagi.", 60)
		mux.HandleFunc("/api/notifications/subscribe", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(pushSubLimit(http.HandlerFunc(a.NotificationHandler.Subscribe))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/notifications/unsubscribe", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.NotificationHandler.Unsubscribe)).ServeHTTP(w, r)
		}))
	}

	mux.HandleFunc("/api/calls/prepare", withCORS(func(w http.ResponseWriter, r *http.Request) {
		auth.RequireJWT()(http.HandlerFunc(a.CallHandler.Prepare)).ServeHTTP(w, r)
	}))

	// Daftar STUN/TURN (kredensial sementara) untuk panggilan suara; selalu tersedia (TURN aktif bila TURN_SECRET diisi).
	if a.Config != nil {
		iceHandler := api.NewIceHandler(a.Config.TURNSecret, a.Config.TURNURLs, a.Config.STUNURLs, a.Config.TURNCredentialTTL)
		// Satu panggilan = 1 permintaan per perangkat; kuota ini mencegah akun terdaftar menimbun kredensial TURN.
		iceLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(20, time.Minute), "Terlalu banyak permintaan, coba lagi sebentar lagi.", 60)
		mux.HandleFunc("/api/calls/ice-servers", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(iceLimit(iceHandler)).ServeHTTP(w, r)
		}))
	}

	if a.ReportHandler != nil {
		// Membatasi pertumbuhan tabel content_reports oleh satu akun (tiap laporan bisa membawa hingga 16 KB).
		reportLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(20, time.Hour), "Terlalu banyak laporan dalam waktu singkat, coba lagi nanti.", 3600)
		mux.HandleFunc("/api/reports", withCORS(func(w http.ResponseWriter, r *http.Request) {
			handler := http.Handler(http.HandlerFunc(a.ReportHandler.Handle))
			if r.Method == http.MethodPost { // daftar untuk moderator (GET) tidak dibatasi
				handler = reportLimit(handler)
			}
			auth.RequireJWT()(handler).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/reports/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.ReportHandler.HandleItem)).ServeHTTP(w, r)
		}))
	}

	// Alat moderasi (hanya staf; peran diperiksa di handler). Rate limit per moderator.
	if a.ModerationHandler != nil {
		modLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(120, time.Minute), "Terlalu banyak permintaan moderasi, coba lagi sebentar lagi.", 60)
		for _, route := range []struct {
			path string
			fn   http.HandlerFunc
		}{
			{"/api/admin/reports", a.ModerationHandler.HandleReports},
			{"/api/admin/reports/", a.ModerationHandler.HandleReportItem},
			{"/api/admin/users", a.ModerationHandler.HandleUser},
			{"/api/admin/users/", a.ModerationHandler.HandleUser},
			{"/api/admin/staff", a.ModerationHandler.HandleStaff},
			{"/api/admin/staff/", a.ModerationHandler.HandleStaff},
			{"/api/admin/entitlements", a.ModerationHandler.HandleEntitlements},
			{"/api/admin/entitlements/", a.ModerationHandler.HandleEntitlements},
		} {
			fn := route.fn
			mux.HandleFunc(route.path, withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(modLimit(fn)).ServeHTTP(w, r)
			}))
		}
	}

	// Manajemen label role grup (server-driven, khusus wuzz_admin).
	if a.RoleLabelsHandler != nil {
		roleLabelLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak perubahan label role, coba lagi sebentar lagi.", 60)
		for _, path := range []string{"/api/admin/group-role-labels", "/api/admin/group-role-labels/"} {
			mux.HandleFunc(path, withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(roleLabelLimit(http.HandlerFunc(a.RoleLabelsHandler.Handle))).ServeHTTP(w, r)
			}))
		}
	}

	// Manajemen dinamis kuota upload harian & blokir .apk (khusus wuzz_admin).
	if a.UploadSettingsHandler != nil {
		uploadSettingsLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak perubahan pengaturan upload, coba lagi sebentar lagi.", 60)
		mux.HandleFunc("/api/admin/upload-settings", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(uploadSettingsLimit(http.HandlerFunc(a.UploadSettingsHandler.Handle))).ServeHTTP(w, r)
		}))
	}

	if a.VPSStatusHandler != nil {
		vpsStatusLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan status VPS.", 60)
		mux.HandleFunc(api.VPSStatusPath, withCORS(vpsStatusLimit(a.VPSStatusHandler).ServeHTTP))
	}

	if a.StorageStatusHandler != nil {
		storageStatusLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Minute), "Terlalu banyak permintaan status penyimpanan.", 30)
		mux.HandleFunc(api.StorageStatusPath, withCORS(storageStatusLimit(a.StorageStatusHandler).ServeHTTP))
	}

	if a.OrphanGroupsHandler != nil {
		orphanAuditLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Minute), "Terlalu banyak permintaan audit grup yatim.", 30)
		mux.HandleFunc(api.OrphanGroupsPath, withCORS(orphanAuditLimit(a.OrphanGroupsHandler).ServeHTTP))
	}

	// Tes notifikasi: sangat dibatasi supaya tidak bisa dipakai membanjiri chat moderator.
	if a.ModerationHandler != nil {
		testLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(5, time.Hour), "Terlalu banyak tes notifikasi, coba lagi nanti.", 3600)
		mux.HandleFunc("/api/admin/notify/test", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(testLimit(http.HandlerFunc(a.ModerationHandler.HandleNotifyTest))).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 9B. COMMUNITY SOCIAL FEED (Milestone M-Mobile-9.2)
	// =========================================================================
	if a.FeedHandler != nil {
		mux.HandleFunc("/api/feed", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.FeedHandler.HandleFeedRoot)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/feed/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.FeedHandler.RouteFeedRequest)).ServeHTTP(w, r)
		}))
	}
	if a.AdminAnnouncementsHandler != nil {
		adminAnnLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan admin pengumuman, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/admin/announcements", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(adminAnnLimit(http.HandlerFunc(a.AdminAnnouncementsHandler.HandleRoot))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/admin/announcements/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(adminAnnLimit(http.HandlerFunc(a.AdminAnnouncementsHandler.HandleSubroute))).ServeHTTP(w, r)
		}))
	}
	if a.StickerHandler != nil {
		stickerUserLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan stiker, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/stickers/catalog", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(stickerUserLimit(http.HandlerFunc(a.StickerHandler.HandleCatalog))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/stickers/favorites", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(stickerUserLimit(http.HandlerFunc(a.StickerHandler.HandleFavoritesRoot))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/stickers/favorites/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(stickerUserLimit(http.HandlerFunc(a.StickerHandler.HandleFavoritesItem))).ServeHTTP(w, r)
		}))
	}
	if a.AdminStickerHandler != nil {
		adminStickerLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan admin stiker, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/admin/stickers/packs", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(adminStickerLimit(http.HandlerFunc(a.AdminStickerHandler.HandlePacksRoot))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/admin/stickers/packs/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(adminStickerLimit(http.HandlerFunc(a.AdminStickerHandler.HandlePacksSubroute))).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 9B2. GAME HARIAN WUZZ GRID (mati kecuali GAME_ENABLED=true; lihat internal/game)
	// =========================================================================
	if a.GameHandler != nil {
		// Start/submit dibatasi per pengguna agar jawaban tidak bisa ditebak dengan brute force.
		gameWriteLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan game, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/game/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(gameWriteLimit(http.HandlerFunc(a.GameHandler.Route))).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 9C. USER CONNECTIONS & FRIENDLIST ENGINE (Milestone M-Mobile-10)
	// =========================================================================
	if a.ConnectionHandler != nil {
		mux.HandleFunc("/api/connections", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.ConnectionHandler.RouteConnectionRequest)).ServeHTTP(w, r)
		}))
		blockLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Hour), "Terlalu banyak aksi blokir, coba lagi nanti.", 3600)
		mux.HandleFunc("/api/connections/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			handler := http.Handler(http.HandlerFunc(a.ConnectionHandler.RouteConnectionRequest))
			if strings.HasPrefix(r.URL.Path, "/api/connections/block") && r.Method != http.MethodGet {
				handler = blockLimit(handler)
			}
			auth.RequireJWT()(handler).ServeHTTP(w, r)
		}))
	}
	// Explicit exact routes take precedence over the target-ID prefix.
	for _, path := range []string{"/api/follows/followers", "/api/follows/following", "/api/follows/requests", "/api/follows/requests/", "/api/follows/status/", "/api/follows/", "/api/auth/me/contact-privacy"} {
		mux.HandleFunc(path, withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.FollowHandler.ServeHTTP)).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 9D. EXCLUSIVE GROUP LIVE STREAMING V1 (fail-closed bawaan via live_settings)
	// =========================================================================
	if a.LiveHandler != nil {
		liveActionLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan live streaming, coba lagi sebentar.", 60)
		liveAdminLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan admin live, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/live/config", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.LiveHandler.HandleConfig)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/lives/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(liveActionLimit(http.HandlerFunc(a.LiveHandler.HandleLiveAction))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/admin/live/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(liveAdminLimit(http.HandlerFunc(a.LiveHandler.HandleAdmin))).ServeHTTP(w, r)
		}))
		// Webhook LiveKit: tanpa RequireJWT pengguna, diverifikasi kriptografi JWT SHA-256 dengan LIVEKIT_API_SECRET + IP rate limit anti-flood.
		liveWebhookLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(180, time.Minute), "Terlalu banyak permintaan webhook, coba lagi sebentar.", 60)
		mux.Handle("/api/webhooks/livekit", liveWebhookLimit(http.HandlerFunc(a.LiveHandler.HandleLiveKitWebhook)))
		mux.Handle("/api/webhooks/livekit-voice", liveWebhookLimit(http.HandlerFunc(a.LiveHandler.HandleVoiceWebhook)))
	}

	// =========================================================================
	// 9E. GROUP VOICE ROOM V1 (fail-closed bawaan via voice_room_settings)
	// =========================================================================
	if a.VoiceHandler != nil {
		voiceActionLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan obrolan suara, coba lagi sebentar.", 60)
		voiceAdminLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(60, time.Minute), "Terlalu banyak permintaan admin obrolan suara, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/voice/config", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.VoiceHandler.HandleConfig)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/voice-rooms/", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(voiceActionLimit(http.HandlerFunc(a.VoiceHandler.HandleVoiceRoomAction))).ServeHTTP(w, r)
		}))
		if a.AdminVoiceHandler != nil {
			mux.HandleFunc("/api/admin/voice/", withCORS(func(w http.ResponseWriter, r *http.Request) {
				auth.RequireJWT()(voiceAdminLimit(http.HandlerFunc(a.AdminVoiceHandler.HandleAdmin))).ServeHTTP(w, r)
			}))
		}
	}

	// =========================================================================
	// 9F. PAKET PRO SELF-SERVICE DUAL-PAYMENT
	// =========================================================================
	if a.ProHandler != nil {
		proLimit := api.UserRateLimitMsg(ratelimit.NewIPRateLimiter(30, time.Minute), "Terlalu banyak permintaan paket PRO, coba lagi sebentar.", 60)
		mux.HandleFunc("/api/me/pro/offer", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(http.HandlerFunc(a.ProHandler.HandleOffer)).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/me/pro/purchase", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(proLimit(http.HandlerFunc(a.ProHandler.HandlePurchase))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/admin/pro/settings", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(proLimit(http.HandlerFunc(a.ProHandler.HandleAdminSettings))).ServeHTTP(w, r)
		}))
		mux.HandleFunc("/api/admin/pro/purchases", withCORS(func(w http.ResponseWriter, r *http.Request) {
			auth.RequireJWT()(proLimit(http.HandlerFunc(a.ProHandler.HandleAdminPurchases))).ServeHTTP(w, r)
		}))
	}

	// =========================================================================
	// 10. WEBSOCKET REALTIME CONNECTION
	// =========================================================================
	if a.WsHandler != nil {
		mux.Handle("/ws", a.WsHandler)
	}

	var handler http.Handler = mux

	// Validasi versi aplikasi klien mobile (Force Update Gatekeeper)
	if a.Config != nil {
		// Pembekuan akun (belum menautkan Google setelah tenggat): dibungkus SEBELUM versionMw sehingga build lama yang
		// terlalu tua tetap mendapat 426 (perbarui aplikasi) lebih dulu, bukan 403.
		handler = api.NewLinkFreezeMiddleware(a.LinkFreeze).Middleware(handler)
		// Penangguhan akun oleh moderator: dibungkus bersama pembekuan, juga sebelum versionMw.
		handler = api.NewSuspensionMiddleware(a.Suspension).Middleware(handler)
		versionMw := api.NewVersionMiddleware(a.Config.MinMobileBuild, a.Config.PlayStoreURL, a.Config.AppStoreURL).WithAPKURL(a.Config.APKDownloadURL)
		handler = versionMw.Middleware(handler)
	}

	// Selalu aktif: guard header/JWT tenant tidak boleh hilang hanya karena TenantService belum terpasang.
	// Tanpa TenantService, middleware tetap menyuntikkan tenant context tetapi melewati validasi registry.
	handler = api.NewTenantMiddleware(a.TenantService).Handler(handler)
	handler = a.maintenanceMiddleware(handler)

	// Batas ukuran body JSON global (512 KB, mengecualikan multipart & upload langsung).
	handler = jsonBodyLimitMiddleware(512 << 10)(handler)

	// Security headers HTTP global (diset sebelum handler agar /api/config & /uploads/ dapat menimpa bila perlu).
	handler = securityHeadersMiddleware(handler)

	// Bungkus dengan request logger middleware di level terluar agar seluruh request tercatat
	handler = requestLoggerMiddleware(handler)

	return handler
}

const maxJSONBodyBytesDefault = 512 << 10

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func jsonBodyLimitMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	if maxBytes <= 0 {
		maxBytes = maxJSONBodyBytesDefault
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete) {
				if r.URL.Path != "/api/media/upload" && !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/") {
					r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// optionalJWTMiddleware menyuntikkan claims ke context bila header/token dikirim.
// Token yang dikirim namun tidak valid/dicabut ditolak 401; error DB revokasi fail-closed 503; permintaan tanpa token diteruskan.
func optionalJWTMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, conflict := auth.ExtractRequestToken(r)
		if conflict {
			http.Error(w, `{"error":"Konflik kredensial autentikasi"}`, http.StatusUnauthorized)
			return
		}
		if tok == "" {
			next.ServeHTTP(w, r)
			return
		}
		claims, err := auth.ValidateToken(tok)
		if err != nil {
			http.Error(w, `{"error":"Token tidak valid atau telah berakhir"}`, http.StatusUnauthorized)
			return
		}
		reason, rerr := auth.CheckClaimsRevocation(claims)
		if rerr != nil {
			http.Error(w, `{"error":"Tidak dapat memverifikasi sesi, coba lagi"}`, http.StatusServiceUnavailable)
			return
		}
		if reason == auth.TokenRevoked || reason == auth.AllSessionsRevoked {
			http.Error(w, `{"error":"Token telah dicabut atau kedaluwarsa"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.SetUserContext(r.Context(), claims)))
	})
}

// responseWriterRecorder membungkus http.ResponseWriter untuk mencatat HTTP status code dan bytes written.
// Mendukung http.Hijacker dan http.Flusher agar kompatibel dengan WebSocket upgrade (/ws) dan streaming.
type responseWriterRecorder struct {
	http.ResponseWriter
	statusCode   int
	bytesWritten int64
}

func (r *responseWriterRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func (r *responseWriterRecorder) Write(b []byte) (int, error) {
	if r.statusCode == 0 {
		r.statusCode = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytesWritten += int64(n)
	return n, err
}

func (r *responseWriterRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := r.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, fmt.Errorf("http.Hijacker tidak didukung oleh underlying response writer")
}

func (r *responseWriterRecorder) Flush() {
	if fl, ok := r.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

// requestLoggerMiddleware mencatat seluruh lalu lintas HTTP yang masuk ke server backend.
func requestLoggerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &responseWriterRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK, // default jika handler tidak memanggil WriteHeader
		}

		next.ServeHTTP(rec, r)

		duration := time.Since(start)

		// Ambil client IP canonical melalui trusted-proxy guard bersama.
		ip := ratelimit.GetClientIP(r)

		ua := r.UserAgent()
		if len(ua) > 60 {
			ua = ua[:60] + "..."
		}

		log.Printf("[HTTP] %s %s %d %v | IP: %s | UA: %s", r.Method, r.URL.Path, rec.statusCode, duration.Round(time.Millisecond), ip, ua)
	})
}
