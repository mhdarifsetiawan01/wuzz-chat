package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/bms-del112/wuzz-chat/internal/ai"
	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	authzgoogle "github.com/bms-del112/wuzz-chat/internal/authz/google"
	authzinfra "github.com/bms-del112/wuzz-chat/internal/authz/infra"
	authzworker "github.com/bms-del112/wuzz-chat/internal/authz/worker"
	"github.com/bms-del112/wuzz-chat/internal/broker"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	feedinfra "github.com/bms-del112/wuzz-chat/internal/feed/infra"
	"github.com/bms-del112/wuzz-chat/internal/game"
	gameinfra "github.com/bms-del112/wuzz-chat/internal/game/infra"
	"github.com/bms-del112/wuzz-chat/internal/group"
	groupinfra "github.com/bms-del112/wuzz-chat/internal/group/infra"
	groupworker "github.com/bms-del112/wuzz-chat/internal/group/worker"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/maintenance"
	"github.com/bms-del112/wuzz-chat/internal/memory"
	"github.com/bms-del112/wuzz-chat/internal/messaging"
	messaginginfra "github.com/bms-del112/wuzz-chat/internal/messaging/infra"
	"github.com/bms-del112/wuzz-chat/internal/notify"
	"github.com/bms-del112/wuzz-chat/internal/playbilling"
	"github.com/bms-del112/wuzz-chat/internal/push"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/shared/cors"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/tenant"
	tenantinfra "github.com/bms-del112/wuzz-chat/internal/tenant/infra"
	"github.com/bms-del112/wuzz-chat/internal/voice"
	"github.com/bms-del112/wuzz-chat/internal/worker"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)

// Application bertindak sebagai Container utama sistem Wuzz Chat (Modular Monolith Container).
// Struct ini memegang seluruh referensi komponen (stores, services, handlers, workers, server)
// dan mengelola siklus hidup aplikasi (startup, running, dan graceful shutdown).
type Application struct {
	Config      *config.Config
	Server      *http.Server
	Maintenance maintenance.Gate

	// LinkFreeze membekukan akun yang belum menautkan Google setelah tenggat; nil bila tidak aktif.
	LinkFreeze *authz.LinkFreezePolicy

	// Infrastructure & Stores
	Broker        broker.MessageBroker
	MessageStore  store.MessageStore
	UserStore     store.UserStore
	GroupStore    store.GroupStore
	MemoryStore   store.MemoryStore
	MemoryGate    *store.MemoryGate
	Storage       storage.MediaStorage
	TenantRepo    tenant.TenantRepository
	TenantService tenant.TenantService

	// Realtime Hub
	Hub *ws.Hub

	// Background Workers
	PurgeWorker       *storage.PurgeWorker
	GroupPurgeWorker  *worker.GroupPurgeWorker
	SubGroupWorker    *groupworker.SubGroupTTLWorker
	MemoryWorker      *worker.MemoryJobWorker
	AuthCleanupWorker *authzworker.AuthCleanupWorker

	// Transport Handlers & Validators
	CorsValidator         *cors.CORSValidator
	AuthLimiter           *ratelimit.DualTierRateLimiter
	AuthHandler           *api.AuthHandler
	DeviceHandler         *api.DeviceHandler
	CredentialHandler     *api.CredentialHandler
	ChatHandler           *api.ChatHandler
	GroupHandler          *api.GroupHandler
	MemoryHandler         *api.MemoryHandler
	NotificationHandler   *api.NotificationHandler
	MediaHandler          *api.MediaHandler
	LinkPreviewHandler    *api.LinkPreviewHandler
	TransferHandler       *api.TransferHandler
	ProvisioningHandler   *api.ProvisioningHandler
	OpenAPIHandler        *api.OpenAPIHandler
	FeedHandler               *api.FeedHandler
	AdminAnnouncementsHandler *api.AdminAnnouncementsHandler
	StickerHandler            *api.StickerHandler
	AdminStickerHandler       *api.AdminStickerHandler
	GameHandler           *api.GameHandler
	ReportHandler         *api.ReportHandler
	ModerationHandler     *api.ModerationHandler
	RoleLabelsHandler     *api.RoleLabelsHandler
	UploadSettingsHandler *api.UploadSettingsHandler
	VPSStatusHandler      *api.VPSStatusHandler
	StorageStatusHandler  *api.StorageStatusHandler
	OrphanGroupsHandler   *api.OrphanGroupsHandler
	storageHistory        func(context.Context)
	stopStorageHistory    context.CancelFunc
	EntitlementHandler    *api.EntitlementHandler
	ShortLinkHandler      *api.ShortLinkHandler
	// StarsHandler: Star & grup berbayar (V2 Tahap 2a). nil = STARS_ENABLED mati.
	StarsHandler *api.StarsHandler
	// VerificationHandler & VerificationWorker: Sistem verifikasi akun (is_verified).
	VerificationHandler *api.VerificationHandler
	VerificationWorker  *worker.VerificationWorker
	// EvidenceWorker menghapus bukti laporan yang melewati masa simpan; nil bila alat moderasi/retensi tidak aktif.
	EvidenceWorker *worker.EvidenceRetentionWorker
	// PlayBillingWorker: konsumsi tertunda + pembalikan voided pembelian Star (Tahap 2b); nil bila STARS_PLAY_BILLING mati.
	PlayBillingWorker *worker.PlayBillingWorker
	// EscrowExpiryWorker: mengembalikan Star otomatis bila pengajuan gabung grup berbayar lewat masa tunggu.
	EscrowExpiryWorker *worker.EscrowExpiryWorker
	// LiveHandler & LiveWorker: Exclusive Group Live Streaming V1 (fail-closed bawaan lewat live_settings).
	LiveHandler *api.LiveHandler
	LiveWorker  *worker.LiveLifecycleWorker
	// VoiceHandler, AdminVoiceHandler & VoiceWorker: Group Voice Room V1 (fail-closed bawaan lewat voice_room_settings).
	VoiceHandler      *api.VoiceHandler
	AdminVoiceHandler *api.AdminVoiceHandler
	VoiceWorker       *worker.VoiceLifecycleWorker
	ProHandler        *api.ProHandler
	// Notifier mengirim pemberitahuan laporan baru ke Telegram dll; nil bila tidak ada saluran aktif.
	Notifier *notify.Dispatcher
	// Suspension menolak akun yang ditangguhkan moderator; nil bila alat moderasi tidak aktif.
	Suspension        *authz.SuspensionPolicy
	ConnectionHandler *api.ConnectionHandler
	FollowHandler     *api.FollowHandler
	CallHandler       *api.CallHandler
	ConnectionService *connection.ConnectionService
	WsHandler         *ws.Handler
}

// New mengorkestrasi perakitan dependency injection secara berurutan dalam 7 tahap:
// 1. Storage & Database Layer
// 2. Infrastructure Layer (Broker, CORS, Push, Media Storage)
// 3. Domain Repositories & Adapters (DDD Clean Architecture)
// 4. Application Services (Use Cases)
// 5. Background Workers
// 6. Transport Handlers
// 7. WebSocket Hub & Handlers
func New(cfg *config.Config) (*Application, error) {
	if cfg != nil {
		if !testing.Testing() {
			if err := auth.InitJWTSecret(cfg.JWTSecret); err != nil {
				return nil, fmt.Errorf("konfigurasi JWT_SECRET tidak aman: %w", err)
			}
		} else if cfg.JWTSecret != "" {
			if err := auth.InitJWTSecret(cfg.JWTSecret); err != nil {
				log.Printf("⚠️ [Test] JWT_SECRET tidak memenuhi syarat produksi: %v", err)
			}
		}
		ratelimit.ConfigureTrustedProxies(cfg.TrustedProxyCIDRs, cfg.TrustedProxyHeader)
	}

	app := &Application{
		Config:      cfg,
		Maintenance: maintenance.Gate{Dir: os.Getenv("MAINTENANCE_STATE_DIR")},
	}

	// -------------------------------------------------------------------------
	// TAHAP 1: Storage Layer (Database & Client Storage)
	// -------------------------------------------------------------------------
	clientStore := store.NewMemoryClientStore()

	messageStore, err := store.NewMessageStoreFromEnv()
	if err != nil {
		return nil, fmt.Errorf("gagal menginisialisasi message store: %w", err)
	}
	app.MessageStore = messageStore
	contactActive := false
	if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
		contactActive, err = sqlStore.ResolveFollowContactRuntime(context.Background())
		if err != nil {
			sqlStore.Close()
			return nil, fmt.Errorf("contact cutover: %w", err)
		}
	}

	var userStore store.UserStore
	var groupStore store.GroupStore
	var transferStore store.TransferStore
	var memoryStore store.MemoryStore
	// jobStore dipakai semua jalur yang MEMBUAT atau MEMPROSES job AI Memory; nil bila MEMORY_WORKER_ENABLED=false.
	// Handler baca/setujui draf tetap memakai memoryStore karena tidak membuat job dan tidak memanggil LLM.
	var jobStore store.MemoryStore
	var tokenStore store.TokenStore
	var sessionStore store.SessionStore
	var deviceStore store.DeviceStore
	var credentialStore store.CredentialStore
	var tenantRepo tenant.TenantRepository
	var tenantSvc tenant.TenantService
	var accountEraser store.AccountEraser
	var reportStore store.ReportStore
	var moderationStore *store.SQLModerationStore
	var suspension *authz.SuspensionPolicy
	var rolePolicy *authz.RolePolicy
	var roleResolver auth.RoleResolver // peran istimewa diverifikasi ke database; nil bila alat moderasi tidak aktif
	var feedRepo *feedinfra.SQLFeedRepository
	var gameRepo game.Repository
	var connRepo connection.ConnectionRepository
	var entitlementStore store.EntitlementStore
	var shortLinkStore *store.ShortLinkStore

	if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
		sqlUserStore := store.NewSQLUserStore(sqlStore.DB(), sqlStore.DriverName())
		userStore = sqlUserStore
		sqlGroupStore := store.NewSQLGroupStore(sqlStore.DB(), sqlStore.DriverName())
		// Batas forum aktif per paket: mati kecuali FORUM_LIMITS_ENABLED=true (tanpa cfg/pengujian juga mati).
		sqlGroupStore.SetForumLimitsEnabled(cfg != nil && cfg.ForumLimitsEnabled)
		groupStore = sqlGroupStore
		entitlementStore = store.NewSQLEntitlementStore(sqlStore.DB(), sqlStore.DriverName())
		shortLinkStore = store.NewShortLinkStore(sqlStore.DB(), sqlStore.DriverName())
		transferStore = store.NewSQLTransferStore(sqlStore.DB(), sqlStore.DriverName())
		memoryStore = store.NewSQLMemoryStore(sqlStore.DB(), sqlStore.DriverName())
		sqlTokenStore := store.NewSQLTokenStore(sqlStore.DB(), sqlStore.DriverName())
		tokenStore = sqlTokenStore
		auth.SetTokenChecker(sqlTokenStore)
		sessionStore = store.NewSQLSessionStore(sqlStore.DB(), sqlStore.DriverName())
		deviceStore = store.NewSQLDeviceStore(sqlStore.DB(), sqlStore.DriverName())
		credentialStore = store.NewSQLCredentialStore(sqlStore.DB(), sqlStore.DriverName())
		accountEraser = store.NewSQLAccountEraser(sqlStore.DB(), sqlStore.DriverName())
		if rs, err := store.NewSQLReportStore(sqlStore.DB(), sqlStore.DriverName()); err != nil {
			log.Printf("⚠️ Laporan konten dinonaktifkan: %v", err)
		} else {
			reportStore = rs
		}
		if ms, err := store.NewSQLModerationStore(sqlStore.DB(), sqlStore.DriverName()); err != nil {
			log.Printf("⚠️ Alat moderasi dan penangguhan akun dinonaktifkan (role resolver fail-closed): %v", err)
			roleResolver = failClosedRoleResolver{}
		} else {
			moderationStore = ms
			suspension = authz.NewSuspensionPolicy(ms)
			rolePolicy = authz.NewRolePolicy(ms)
			roleResolver = rolePolicy
		}
		sqlUserStore.SetCredentialStore(credentialStore)

		sqlTenantRepo := tenantinfra.NewSQLTenantRepository(sqlStore.DB(), sqlStore.DriverName())
		tenantRepo = sqlTenantRepo
		tenantSvc = tenant.NewTenantService(sqlTenantRepo)
		// Validasi tenant per permintaan (middleware) disimpan 30 detik; jalur kunci API tetap membaca langsung.
		if c, ok := tenantSvc.(interface{ SetActiveCacheTTL(time.Duration) }); ok {
			c.SetActiveCacheTTL(tenant.DefaultActiveTenantCacheTTL)
		}

		feedRepo = feedinfra.NewSQLFeedRepository(sqlStore.DB(), sqlStore.DriverName())
		gameRepo = gameinfra.NewSQLRepository(sqlStore.DB(), sqlStore.DriverName())
		if contactActive {
			gameRepo = gameinfra.NewFollowSQLRepository(sqlStore.DB(), sqlStore.DriverName())
		}
		connRepo = connectioninfra.NewSQLConnectionRepository(sqlStore.DB(), sqlStore.DriverName())
	}

	app.UserStore = userStore
	app.GroupStore = groupStore
	app.MemoryStore = memoryStore
	jobStore = memoryStore
	// memoryGate membatasi grup induk yang boleh memakai AI Memory (MEMORY_ENABLED_GROUPS: kosong = tidak ada, "*" = semua).
	// Tanpa cfg (pengujian) tidak ada pembatas. MEMORY_WORKER_ENABLED=false tetap menjadi saklar mati global.
	memoryGate := store.AllowAllMemoryGate()
	if cfg != nil {
		memoryGate = store.ParseMemoryGate(cfg.MemoryEnabledGroups)
	}
	if memoryStore != nil && cfg != nil && cfg.MemoryWorkerDisabled {
		jobStore = nil
		memoryGate = store.ParseMemoryGate("")
		log.Printf("⏸️ AI Memory DINONAKTIFKAN (MEMORY_WORKER_ENABLED=false): job tidak dibuat dan tidak ada teks pesan yang dikirim ke penyedia LLM")
	} else if memoryStore != nil && cfg != nil {
		gatedStore := store.NewGatedMemoryStore(memoryStore, memoryGate)
		// Kuota ringkasan AI per paket: mati kecuali MEMORY_QUOTA_ENABLED=true; whitelist grup di atas tetap berlaku lebih dulu.
		if cfg.MemoryQuotaEnabled {
			if qc, ok := entitlementStore.(store.MemoryQuotaChecker); ok {
				gatedStore.SetQuota(qc)
				log.Printf("🎟️ Kuota ringkasan AI per paket DITEGAKKAN (MEMORY_QUOTA_ENABLED=true)")
			}
		}
		jobStore = gatedStore
		if cfg.MemoryEnabledGroups == "" {
			log.Printf("🧠 AI Memory: MEMORY_ENABLED_GROUPS kosong, tidak ada grup yang diproses (tidak ada teks pesan yang dikirim ke penyedia LLM)")
		} else {
			log.Printf("🧠 AI Memory aktif untuk grup: %s", cfg.MemoryEnabledGroups)
		}
	}
	app.MemoryGate = memoryGate
	app.TenantRepo = tenantRepo
	app.TenantService = tenantSvc

	// -------------------------------------------------------------------------
	// TAHAP 2: Infrastructure Layer (Broker, CORS, Push, Storage)
	// -------------------------------------------------------------------------
	messageBroker, err := broker.NewBrokerFromEnv()
	if err != nil {
		log.Printf("⚠️ Gagal inisialisasi broker: %v, fallback ke InMemory", err)
		messageBroker = broker.NewInMemoryBroker()
	}
	app.Broker = messageBroker

	pushService := push.NewService(userStore)
	corsValidator := cors.NewCORSValidatorFromEnv()
	app.CorsValidator = corsValidator

	mediaStorage, err := storage.NewMediaStorageFromEnv()
	if err != nil {
		log.Printf("⚠️ Gagal inisialisasi media storage: %v", err)
	}
	app.Storage = mediaStorage

	// Pelepas media: postingan Feed dihapus / foto profil diganti -> berkas lama masuk media_purge_queue (dihapus
	// PurgeWorker). Hanya aktif bila driver storage bisa memastikan kepemilikan URL (R2); driver lain = tanpa pelepasan.
	// Tiket unggah dicatat pada kondisi yang sama (butuh OwnsURL) supaya penyapu unggahan yatim punya dasar data;
	// penyapunya sendiri mati kecuali UPLOAD_ORPHAN_SWEEP=dry|true.
	var (
		mediaReleaser   *store.MediaReleaser
		uploadTickets   *store.UploadTicketStore
		orphanSweeper   *store.UploadOrphanSweeper
		stickerStore    store.StickerStore
		liveSvc         *live.Service
		groupModChecker *ws.StoreGroupModerationChecker
	)
	if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
		stickerStore = store.NewSQLStickerStore(sqlStore.DB(), sqlStore.DriverName())
		// Selalu catat tiket unggah pada SQL store agar kuota upload harian & statistik /admin/uploads aktif di semua driver.
		uploadTickets = store.NewUploadTicketStore(sqlStore.DB(), sqlStore.DriverName())
		if mediaStorage != nil {
			if o, ok := mediaStorage.(interface{ OwnsURL(string) bool }); ok {
				if sqlEraser, ok := accountEraser.(*store.SQLAccountEraser); ok {
					sqlEraser.SetMediaOwnershipCheck(o.OwnsURL)
				}
				mediaReleaser = store.NewMediaReleaser(sqlStore.DB(), sqlStore.DriverName(),
					store.NewSQLMediaPurgeQueue(sqlStore.DB(), sqlStore.DriverName()), o.OwnsURL)
				if mode := store.ParseOrphanSweepMode(cfg.UploadOrphanSweep); mode != store.OrphanSweepOff {
					orphanSweeper = store.NewUploadOrphanSweeper(uploadTickets, mediaReleaser, mode, cfg.UploadOrphanMinAge)
					log.Printf("🧹 Penyapu unggahan yatim AKTIF (mode=%s, umur minimum %v)", mode, cfg.UploadOrphanMinAge)
				}
			}
		}
	}

	// -------------------------------------------------------------------------
	// TAHAP 3 & 4: Domain Repositories & Application Services
	// -------------------------------------------------------------------------
	var messagingRepo *messaginginfra.SQLMessagingRepository
	var forumContextSource *groupinfra.ForumContextSource
	var memoryRegistry *memory.Registry
	var verifStore *store.VerificationStore
	var starStore *store.StarStore

	if userStore != nil {
		authRepo := authzinfra.NewSQLAuthRepository(userStore, sessionStore, deviceStore, tokenStore, transferStore)
		authSvc := authz.NewAuthService(authRepo, nil)
		authSvc.SetMaintenanceGate(app.Maintenance.Allows)
		authSvc.SetSuspension(suspension)
		if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok && cfg != nil && len(cfg.GoogleOAuthClientIDs) > 0 {
			authSvc.SetGoogleAuth(
				authzgoogle.NewJWKSVerifier(cfg.GoogleOAuthClientIDs),
				store.NewSQLOAuthStore(sqlStore.DB(), sqlStore.DriverName()),
			)
			log.Printf("🔐 Login Google aktif (%d client ID)", len(cfg.GoogleOAuthClientIDs))

			// Pembekuan akun yang belum menautkan Google setelah tenggat (kill switch GOOGLE_LINK_FREEZE, default mati).
			if cfg.GoogleLinkFreeze {
				if cfg.GoogleLinkDeadline.IsZero() {
					log.Printf("⚠️ GOOGLE_LINK_FREEZE=true diabaikan: GOOGLE_LINK_DEADLINE belum diatur")
				} else {
					app.LinkFreeze = authz.NewLinkFreezePolicy(true, cfg.GoogleLinkDeadline, store.NewSQLOAuthStore(sqlStore.DB(), sqlStore.DriverName()))
					log.Printf("🧊 Pembekuan akun belum menautkan Google AKTIF mulai %s", cfg.GoogleLinkDeadline.Format(time.RFC3339))
					if len(cfg.GoogleLinkFreezeExempt) > 0 {
						app.LinkFreeze.SetExempt(cfg.GoogleLinkFreezeExempt, func(_ context.Context, userID string) (string, error) {
							u, err := userStore.GetUserByID(userID)
							if err != nil || u == nil {
								return "", fmt.Errorf("user %s tidak ditemukan: %v", userID, err)
							}
							return u.Username, nil
						})
						log.Printf("🧊 Daftar putih pembekuan: %d username dikecualikan", len(cfg.GoogleLinkFreezeExempt))
					}
				}
			}
		}
		app.AuthHandler = api.NewAuthHandlerWithService(authSvc, userStore)
		if cfg != nil && cfg.RequirePasswordForGoogleLink {
			app.AuthHandler.SetRequirePasswordForGoogleLink(true)
			log.Printf("🔒 Mode ketat Opsi 4B aktif: penautan Google pada akun ber-password wajib menyertakan password")
		}
		if mediaReleaser != nil {
			app.AuthHandler.SetMediaReleaser(mediaReleaser)
		}
		if tokenStore != nil {
			app.AuthHandler.SetTokenStore(tokenStore)
		}
		if accountEraser != nil {
			app.AuthHandler.SetAccountEraser(accountEraser)
		}
		app.AuthHandler.SetLinkFreeze(app.LinkFreeze)
		// Handler juga butuh kebijakan penangguhan (bukan hanya service) agar GET /api/auth/me memberi tahu klien lewat flag.
		app.AuthHandler.SetSuspension(suspension)
		if cfg != nil && !cfg.GoogleLinkDeadline.IsZero() {
			app.AuthHandler.SetGoogleLinkDeadline(cfg.GoogleLinkDeadline)
			log.Printf("📣 Pengumuman penautan Google aktif (batas waktu: %s)", cfg.GoogleLinkDeadline.Format(time.RFC3339))
		}
		if tenantSvc != nil {
			tenantSvc.SetUserStore(userStore)
			tenantSvc.SetAuthzRepo(authRepo)
			app.ProvisioningHandler = api.NewProvisioningHandler(tenantSvc)
		}
		if sessionStore != nil {
			app.AuthHandler.SetSessionStore(sessionStore)
		}
		if deviceStore != nil {
			app.AuthHandler.SetDeviceStore(deviceStore)
			app.DeviceHandler = api.NewDeviceHandler(deviceStore)
			if sessionStore != nil {
				app.DeviceHandler.SetSessionStore(sessionStore)
			}
			if userStore != nil {
				app.DeviceHandler.SetUserStore(userStore)
			}
		}
		if credentialStore != nil {
			app.CredentialHandler = api.NewCredentialHandler(credentialStore)
		}

		messagingRepo = messaginginfra.NewSQLMessagingRepository(messageStore, userStore)
		messagingSvc := messaging.NewMessageService(messagingRepo, messagingRepo, messagingRepo, nil)
		if mediaReleaser != nil {
			messagingSvc.SetMediaReleaser(mediaReleaser)
		}
		app.ChatHandler = api.NewChatHandlerWithService(messagingSvc, userStore, messageStore, authSvc)

		groupRepo := groupinfra.NewSQLGroupRepository(groupStore, userStore)
		groupSvc := group.NewGroupService(groupRepo, groupRepo, nil, nil)
		if mediaReleaser != nil {
			groupSvc.SetMediaReleaser(mediaReleaser)
		}
		if r2Storage, ok := mediaStorage.(*storage.R2Storage); ok {
			groupSvc.SetAvatarVerifier(api.NewR2GroupAvatarVerifier(r2Storage, uploadTickets))
		}
		forumSvc := group.NewForumService(groupRepo, groupRepo, jobStore, nil, nil)
		app.GroupHandler = api.NewGroupHandlerWithServices(groupSvc, forumSvc, groupStore, userStore)
		if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
			verifStore = store.NewVerificationStore(sqlStore.DB(), sqlStore.DriverName())
			if app.AuthHandler != nil {
				app.AuthHandler.SetVerificationStore(verifStore)
			}
			permStore := store.NewGroupPermissionStore(sqlStore.DB(), sqlStore.DriverName())
			app.GroupHandler.SetPermissionStore(permStore)
			groupSvc.SetPermissionChecker(permStore)
			groupModChecker = ws.NewStoreGroupModerationChecker(permStore)
			messagingSvc.SetGroupModerationChecker(groupModChecker)
			messagingSvc.SetGroupDeleteAuthorizer(permStore)
			// Exclusive Group Live Streaming V1 (fail-closed via live_settings.live_enabled=false).
			liveStore := store.NewLiveStore(sqlStore.DB(), sqlStore.DriverName())
			var lkURL, lkKey, lkSecret string
			var liveInterval time.Duration
			if cfg != nil {
				lkURL, lkKey, lkSecret, liveInterval = cfg.LiveKitURL, cfg.LiveKitAPIKey, cfg.LiveKitAPISecret, cfg.LiveWorkerInterval
			}
			liveProvider := live.NewLiveKitProvider(lkURL, lkKey, lkSecret)
			liveSvc = live.NewService(liveStore, groupStore, permStore, userStore, liveProvider)
			liveSvc.SetEventHook(func(ev live.ServiceEvent) {
				if app.Hub == nil || ev.Session == nil {
					return
				}
				if ev.Payload != nil {
					ws.BroadcastLivePayloadEvent(app.Hub, ev.Session.GroupID, ev.Session.TenantID, ws.MessageType(ev.Type), ev.Payload)
					return
				}
				ws.BroadcastLiveSessionEvent(app.Hub, ws.MessageType(ev.Type), ev.Session, ev.Reason)
				if ev.Type == live.EventLiveEnded {
					recap := ws.BuildLiveRecapContent(ev.Session)
					if recap != "" {
						app.Hub.BroadcastGroupSystemEvent(ev.Session.GroupID, "live_recap", recap)
					}
				}
			})
			app.LiveHandler = api.NewLiveHandler(liveSvc)
			app.LiveWorker = worker.NewLiveLifecycleWorker(liveSvc, liveInterval)
			inviteStore := store.NewInviteLinkStore(sqlStore.DB(), sqlStore.DriverName())
			inviteSvc := group.NewInviteService(inviteStore, groupRepo)
			app.GroupHandler.SetInviteService(inviteSvc)
			// Star & grup berbayar: semua sakelar bawaan mati (STARS_ENABLED, PAID_GROUPS_ENABLED, STARS_TEST_GRANTS).
			if cfg != nil && cfg.StarsEnabled {
				starStore = store.NewStarStore(sqlStore.DB(), sqlStore.DriverName(), inviteStore)
				liveSvc.SetStarStore(starStore)
				if cfg.PaidGroupsEnabled {
					inviteStore.SetStarStore(starStore)
					groupSvc.SetPaidGroupChecker(starStore)
				}
				app.StarsHandler = api.NewStarsHandler(starStore, cfg.StarsEnabled, cfg.PaidGroupsEnabled, cfg.StarsTestGrants)
				app.StarsHandler.SetOnEscrowRequested(func(ctx context.Context, groupID, userID string, stars int) {
					inviteSvc.NotifyEscrowJoinRequest(ctx, groupID, userID, stars)
				})
				app.GroupHandler.SetStarsHandler(app.StarsHandler)
				app.EscrowExpiryWorker = worker.NewEscrowExpiryWorker(starStore, 15*time.Minute, func(n store.ExpiredEscrowNotice) {
					msg := fmt.Sprintf("Permohonan gabung ke grup '%s' kedaluwarsa. ⭐ %d Star telah dikembalikan ke dompet Anda.", n.GroupTitle, n.Stars)
					if app.Hub != nil {
						app.Hub.NotifyUsers([]string{n.BuyerID}, ws.Message{
							ID: uuid.New().String(), Type: ws.TypeJoinRequest, Room: n.GroupID, From: "server",
							Nickname: "Sistem", Content: msg, Timestamp: time.Now().UTC(),
						})
					}
					if pushService != nil {
						pushService.NotifyUsers([]string{n.BuyerID}, "Star Dikembalikan", msg, "escrow-expired-"+n.GroupID, "/chat")
					}
				})
				playOn := false
				if cfg.StarsPlayBilling {
					if svc, err := newPlayBillingService(cfg, starStore); err != nil {
						log.Printf("⚠️ Pembelian Star (STARS_PLAY_BILLING) tidak aktif: %v", err)
					} else {
						if len(cfg.PlayTestPurchaseAllowlist) > 0 {
							svc.SetTestPurchaseAllowlist(cfg.PlayTestPurchaseAllowlist, func(_ context.Context, userID string) (string, error) {
								u, err := userStore.GetUserByID(userID)
								if err != nil || u == nil {
									return "", fmt.Errorf("user %s tidak ditemukan: %v", userID, err)
								}
								return u.Username, nil
							})
							log.Printf("🧪 Daftar putih pembelian uji Play: %d entri diizinkan", len(cfg.PlayTestPurchaseAllowlist))
						}
						svc.SetOnVoidKick(func(groupID, userID string) {
							if app.Hub != nil {
								app.Hub.InvalidateRoomMembersCache(groupID)
								app.Hub.BroadcastRoomUsers(groupID)
								app.Hub.BroadcastGroupSystemEvent(groupID, "group_member_removed", "Anggota dikeluarkan otomatis karena pembayaran Star dibatalkan.")
							}
						})
						svc.SetOnLiveTicketVoided(func(liveID, userID string) {
							if liveSvc != nil {
								go func() {
									ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
									defer cancel()
									liveSvc.EvictViewerFromLive(ctx, liveID, userID)
								}()
							}
						})
						if verifStore != nil {
							svc.SetExtraProductStarsProvider(func(ctx context.Context) map[string]int {
								vst, err := verifStore.GetSettings(ctx)
								if err != nil || vst.VerifiedPlayProductID == "" || vst.VerifiedPlayProductStars <= 0 {
									return nil
								}
								return map[string]int{vst.VerifiedPlayProductID: vst.VerifiedPlayProductStars}
							})
						}
						svc.SetOnVerificationVoided(func(userID string) {
							if app.Hub != nil && userStore != nil {
								if u, err := userStore.GetUserByID(userID); err == nil && u != nil {
									app.Hub.UpdateClientProfile(u.ID, u.DisplayName, u.AvatarURL, false)
								}
							}
							if pushService != nil {
								go pushService.NotifyUsers([]string{userID}, "Lencana Verifikasi Dicabut", "Lencana verifikasi dinonaktifkan karena pembelian Google Play dibatalkan.", "verification-voided-"+userID, "/settings/verification")
							}
						})
						app.StarsHandler.SetPlayBilling(svc)
						app.PlayBillingWorker = worker.NewPlayBillingWorker(svc, time.Hour)
						playOn = true
					}
				}
				log.Printf("⭐ Star aktif (grup berbayar: %v, kredit uji: %v, pembelian Play: %v)", cfg.PaidGroupsEnabled, cfg.StarsTestGrants, playOn)
			}
			// Group Voice Room V2 (fail-closed via voice_room_settings.voice_enabled=false).
			// Hybrid provider: gunakan VOICE_LIVEKIT_* jika terisi, atau fallback ke liveProvider.
			voiceProvider := liveProvider
			voiceDedicated := false
			if cfg != nil && cfg.VoiceLiveKitURL != "" {
				voiceProvider = live.NewLiveKitProvider(cfg.VoiceLiveKitURL, cfg.VoiceLiveKitAPIKey, cfg.VoiceLiveKitAPISecret)
				voiceDedicated = true
			}
			voiceStore := store.NewVoiceStore(sqlStore.DB(), sqlStore.DriverName(), starStore)
			voiceSvc := voice.NewService(voiceStore, groupStore, permStore, userStore, starStore, entitlementStore, voiceProvider)
			if voiceDedicated {
				voiceSvc.SetProviderMode("self_host")
			} else {
				voiceSvc.SetProviderMode("shared_cloud")
			}
			voiceSvc.SetEventHandler(func(ev voice.ServiceEvent) {
				if app.Hub == nil || ev.Room == nil {
					return
				}
				if ev.Type == voice.EventVoiceStarted {
					if cardID := ws.PersistAndBroadcastVoiceCard(app.Hub, messageStore, ev.Room, ev.HostHandle); cardID != "" {
						_ = voiceStore.SetCardMessageID(context.Background(), ev.Room.ID, cardID)
						ev.Room.CardMessageID = cardID
					}
				} else if ev.Type == voice.EventVoiceEnded {
					ws.ArchiveVoiceCard(messageStore, ev.Room, ev.HostHandle)
				}
				ws.BroadcastVoiceEvent(app.Hub, ev)
			})
			app.LiveHandler.SetVoiceWebhookHandler(voiceProvider, voiceDedicated, voiceSvc.HandleVerifiedEvent)
			app.VoiceHandler = api.NewVoiceHandler(voiceSvc)
			app.AdminVoiceHandler = api.NewAdminVoiceHandler(voiceStore, voiceSvc)
			app.VoiceWorker = worker.NewVoiceLifecycleWorker(voiceSvc, liveInterval)

			// Paket PRO Self-Service Dual-Payment (Star + Google Play star_pro_30d)
			proStore := store.NewProStore(sqlStore.DB(), sqlStore.DriverName())
			playBillingActive := false
			if app.StarsHandler != nil && cfg != nil && cfg.StarsPlayBilling {
				if pbSvc := app.StarsHandler.PlayBilling(); pbSvc != nil {
					playBillingActive = true
					pbSvc.SetExtraProductStarsProvider(func(ctx context.Context) map[string]int {
						out := make(map[string]int)
						if verifStore != nil {
							if vst, err := verifStore.GetSettings(ctx); err == nil && vst.VerifiedPlayProductID != "" && vst.VerifiedPlayProductStars > 0 {
								out[vst.VerifiedPlayProductID] = vst.VerifiedPlayProductStars
							}
						}
						if pst, err := proStore.GetSettings(ctx); err == nil && pst.PlayProductID != "" && pst.PlayProductStars > 0 {
							out[pst.PlayProductID] = pst.PlayProductStars
						}
						if len(out) == 0 {
							return nil
						}
						return out
					})
					pbSvc.SetOnProVoided(func(userID string) {
						ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						defer cancel()
						// Pencabutan DB sudah atomik di VoidPlayPurchaseDetailed; pastikan sesi Voice PRO aktif ikut dihentikan & beri notifikasi.
						voiceSvc.EndActiveProRoomsForHost(ctx, userID, "pro_voided")
						if pushService != nil {
							go pushService.NotifyUsers([]string{userID}, "Paket PRO Dicabut", "Paket PRO dinonaktifkan karena pembelian Google Play dibatalkan.", "pro-voided-"+userID, "/settings")
						}
					})
				}
			}
			app.ProHandler = api.NewProHandler(proStore, starStore, entitlementStore, playBillingActive, func(ctx context.Context, userID string) []*store.VoiceRoom {
				rooms, _ := voiceSvc.UpgradeActiveRoomsForHost(ctx, userID)
				return rooms
			})
		}

		app.NotificationHandler = api.NewNotificationHandler(pushService, userStore)

		if memoryStore != nil {
			forumContextSource = groupinfra.NewForumContextSource(groupRepo, messageStore)
			memoryRegistry = memory.NewRegistry()
			memoryRegistry.Register(memory.ContextTypeForum, forumContextSource)

			// MemoryHandler juga menjadi store job milik ForumService (GroupHandler.SetMemoryHandler), sehingga jalur "akhiri
			// forum manual" HARUS melewati gerbang grup dan kuota yang sama dengan jalur TTL. Store mentah di sini
			// melewati keduanya. Bila AI Memory dimatikan (jobStore nil), pakai gerbang tertutup agar tidak ada job yang dibuat.
			memoryHandlerStore := jobStore
			if memoryHandlerStore == nil {
				memoryHandlerStore = store.NewGatedMemoryStore(memoryStore, store.ParseMemoryGate(""))
			}
			app.MemoryHandler = api.NewMemoryHandler(memoryHandlerStore, groupStore, userStore)
			app.MemoryHandler.SetGate(memoryGate)
		}
	}

	if transferStore != nil {
		app.TransferHandler = api.NewTransferHandler(transferStore)
		if sessionStore != nil {
			app.TransferHandler.SetSessionStore(sessionStore)
		}
	}

	app.MediaHandler = api.NewMediaHandler(mediaStorage, messageStore)
	app.MediaHandler.SetContactCapabilities(contactActive, cfg != nil && cfg.FollowContactRecovery)
	if uploadTickets != nil {
		app.MediaHandler.SetUploadTicketRecorder(uploadTickets)
	}
	if userStore != nil {
		app.MediaHandler.SetUserStore(userStore)
	}
	if mediaReleaser != nil {
		app.MediaHandler.SetRefChecker(mediaReleaser)
	} else if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
		app.MediaHandler.SetRefChecker(store.NewMediaReleaser(sqlStore.DB(), sqlStore.DriverName(), nil, nil))
	}

	if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
		roleLabelsStore := store.NewGroupRoleLabelStore(sqlStore.DB(), sqlStore.DriverName())
		app.MediaHandler.SetGroupRoleLabelStore(roleLabelsStore)
		app.RoleLabelsHandler = api.NewRoleLabelsHandler(roleLabelsStore, rolePolicy)

		uploadSettingsStore := store.NewUploadSettingsStore(sqlStore.DB(), sqlStore.DriverName())
		app.MediaHandler.SetUploadSettings(uploadSettingsStore)
		if uploadTickets != nil {
			app.MediaHandler.SetUploadQuotaStore(uploadTickets)
		}
		app.MediaHandler.SetRolePolicy(rolePolicy)
		app.UploadSettingsHandler = api.NewUploadSettingsHandler(uploadSettingsStore, uploadTickets, rolePolicy)
		if verifStore == nil {
			verifStore = store.NewVerificationStore(sqlStore.DB(), sqlStore.DriverName())
		}
		if app.AuthHandler != nil {
			app.AuthHandler.SetVerificationStore(verifStore)
		}
		app.MediaHandler.SetVerificationStore(verifStore)
		app.VerificationHandler = api.NewVerificationHandler(verifStore, starStore, userStore)
		app.VerificationHandler.SetSuspension(suspension)
		app.VerificationWorker = worker.NewVerificationWorker(verifStore, starStore, 15*time.Minute, worker.VerificationWorkerHooks{
			OnVerificationExpired: func(ctx context.Context, userID string) {
				if app.Hub != nil && userStore != nil {
					if u, err := userStore.GetUserByID(userID); err == nil && u != nil {
						app.Hub.UpdateClientProfile(u.ID, u.DisplayName, u.AvatarURL, false)
					}
				}
			},
			OnApplicationExpired: func(ctx context.Context, n store.ExpiredVerifAppNotice) {
				if pushService != nil {
					go pushService.NotifyUsers([]string{n.UserID}, "Pengajuan Verifikasi Kedaluwarsa", fmt.Sprintf("Pengajuan verifikasi melewati batas waktu tinjauan. %d Star telah dikembalikan.", n.Stars), "verification-expired-"+n.ApplicationID, "/settings/verification")
				}
			},
			OnH3Reminder: func(ctx context.Context, target store.VerifReminderTarget) error {
				if pushService != nil {
					pushService.NotifyUsers([]string{target.UserID}, "Verifikasi Segera Berakhir", "Masa aktif centang biru Anda tersisa kurang dari 3 hari. Perpanjang sekarang agar tidak terputus.", "verification-h3-"+target.UserID, "/settings/verification")
				}
				return nil
			},
		})
	}

	app.LinkPreviewHandler = api.NewLinkPreviewHandler(messageBroker)
	app.OpenAPIHandler = api.NewOpenAPIHandler()
	app.AuthLimiter = ratelimit.NewDualTierRateLimiter(cfg.AuthRateLimitIP, cfg.AuthRateLimitUser, 1*time.Minute)

	if reportStore != nil {
		app.ReportHandler = api.NewReportHandler(reportStore)
	}
	app.Suspension = suspension
	if moderationStore != nil {
		if sqlGroupStore, ok := groupStore.(*store.SQLGroupStore); ok {
			app.OrphanGroupsHandler = api.NewOrphanGroupsHandler(moderationStore, sqlGroupStore)
		}
	}
	if dir := os.Getenv("VPS_STATUS_DIR"); moderationStore != nil && dir != "" {
		app.VPSStatusHandler = api.NewVPSStatusHandler(dir, moderationStore, app.Maintenance.Mode, cfg.MinMobileBuild)
		if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
			queue := store.NewSQLMediaPurgeQueue(sqlStore.DB(), sqlStore.DriverName())
			bucket, _ := mediaStorage.(*storage.R2Storage)
			var scope string
			var privateBucket *storage.R2Storage
			if bucket != nil {
				scope = bucket.BucketUsageScope()
				privateBucket = bucket.PrivateFeed()
			}
			app.StorageStatusHandler = api.NewStorageStatusHandler(dir, moderationStore, queue, scope)
			app.storageHistory = func(ctx context.Context) { storage.RunStorageHistory(ctx, queue, bucket, privateBucket) }
		}
	}
	// Selalu dipasang (juga nil) agar resolver instans lain/tes sebelumnya tidak tertinggal.
	auth.SetRoleResolver(roleResolver)
	limitsEnforced := cfg != nil && cfg.ForumLimitsEnabled
	quotaEnforced := cfg != nil && cfg.MemoryQuotaEnabled
	if shortLinkStore != nil {
		app.ShortLinkHandler = api.NewShortLinkHandler(shortLinkStore, cfg != nil && cfg.ShortLinksEnabled)
	}
	if entitlementStore != nil {
		app.EntitlementHandler = api.NewEntitlementHandler(entitlementStore, limitsEnforced, quotaEnforced)
		if limitsEnforced {
			log.Printf("🎟️ Batas forum aktif per paket DITEGAKKAN (FORUM_LIMITS_ENABLED=true)")
		}
	}
	if moderationStore != nil {
		app.ModerationHandler = api.NewModerationHandler(moderationStore, suspension)
		if entitlementStore != nil {
			app.ModerationHandler.SetEntitlements(entitlementStore, limitsEnforced, quotaEnforced)
		}
		app.ModerationHandler.SetRolePolicy(rolePolicy)
		if accountEraser != nil {
			app.ModerationHandler.SetAccountEraser(accountEraser)
		}
		app.ModerationHandler.SetEvidenceRetention(cfg.ReportEvidenceRetentionDays)
		if cfg.ReportEvidenceRetentionDays > 0 {
			app.EvidenceWorker = worker.NewEvidenceRetentionWorker(moderationStore, time.Duration(cfg.ReportEvidenceRetentionDays)*24*time.Hour, 0)
		}
	}
	if cfg != nil && len(cfg.ModerationNotify) > 0 {
		app.Notifier = notify.Build(notify.Settings{
			Channels: cfg.ModerationNotify, AdminURL: cfg.ModerationAdminURL,
			TelegramBotToken: cfg.TelegramBotToken, TelegramChatID: cfg.TelegramChatID,
		})
		if app.Notifier != nil {
			log.Printf("🔔 Notifikasi moderasi aktif: %v", app.Notifier.Channels())
			if app.ReportHandler != nil {
				app.ReportHandler.SetNotifier(app.Notifier)
			}
			if app.ModerationHandler != nil {
				app.ModerationHandler.SetNotifier(app.Notifier)
			}
			if app.StarsHandler != nil {
				app.StarsHandler.SetNotifier(app.Notifier)
			}
			if app.VerificationHandler != nil {
				app.VerificationHandler.SetNotifier(app.Notifier)
			}
		}
	}

	// Inisialisasi Community Social Feed Engine (Milestone M-Mobile-9.2)
	if feedRepo != nil {
		feedRepo.SetFollowActive(contactActive)
		feedSvc := feed.NewFeedService(feedRepo)
		if mediaReleaser != nil {
			feedSvc.SetMediaReleaser(mediaReleaser)
		}
		if r2Storage, ok := mediaStorage.(*storage.R2Storage); ok {
			verifier := api.NewR2FeedMediaVerifier(r2Storage)
			feedSvc.SetMediaVerifier(verifier)
			feedSvc.SetVideoVerifier(verifier)
		}
		app.FeedHandler = api.NewFeedHandlerWithService(feedSvc)
		if r2, ok := mediaStorage.(*storage.R2Storage); ok && r2.PrivateFeed() != nil {
			app.FeedHandler.SetPrivateMedia(r2.PrivateFeed(), uploadTickets)
			if app.StorageStatusHandler != nil {
				app.StorageStatusHandler.SetFeedStorage(r2.PrivateFeed().BucketUsageScope(), app.FeedHandler)
			}
		}
		app.AdminAnnouncementsHandler = api.NewAdminAnnouncementsHandler(feedSvc, pushService)
	}
	if stickerStore != nil {
		app.StickerHandler = api.NewStickerHandler(stickerStore, entitlementStore)
		app.AdminStickerHandler = api.NewAdminStickerHandler(stickerStore, mediaStorage, mediaReleaser)
		app.AdminStickerHandler.SetOnCatalogChanged(app.StickerHandler.InvalidateCatalogCache)
	}

	// Game harian Wuzz Grid: mati kecuali GAME_ENABLED=true (tanpa cfg/pengujian juga mati).
	if gameRepo != nil {
		gameEnabled := cfg != nil && cfg.GameEnabled
		gameSvc := game.NewService(gameRepo, gameEnabled)
		if cfg != nil {
			gameSvc.SetReminderTime(cfg.GameReminderTime)
		}
		app.GameHandler = api.NewGameHandler(gameSvc)
		if app.ModerationHandler != nil {
			app.ModerationHandler.SetGameBoardModerator(gameSvc)
		}
		if gameEnabled {
			log.Printf("🎮 Game harian Wuzz Grid AKTIF (GAME_ENABLED=true)")
		}
	}

	// Inisialisasi User Connections & Friendlist Engine (Milestone M-Mobile-10)
	if connRepo != nil {
		connSvc := connection.NewConnectionService(connRepo, userStore, cfg.Connection)
		connSvc.ConfigureContactPolicy(contactActive, cfg.FollowContactRecovery)
		app.ConnectionService = connSvc
		app.ConnectionHandler = api.NewConnectionHandlerWithService(connSvc)
		// Persistent seal coordinates follow, DM, calls, legacy projection and game.
		app.FollowHandler = &api.FollowHandler{Service: connSvc.FollowService(), Ready: contactActive, Limiter: ratelimit.NewIPRateLimiter(120, time.Minute)}
		if callRepo, ok := connRepo.(connection.CallRepository); ok {
			app.CallHandler = &api.CallHandler{Service: connection.NewCallService(callRepo), Ready: contactActive, Limiter: ratelimit.NewIPRateLimiter(20, time.Minute)}
		}
		app.AuthHandler.SetFollowHandler(app.FollowHandler)
	}

	// -------------------------------------------------------------------------
	// TAHAP 5: Background Workers
	// -------------------------------------------------------------------------
	// 5.1 Auth Cleaner Worker (Membersihkan token, session, dan transfer QR expired)
	if tokenStore != nil || sessionStore != nil || transferStore != nil {
		app.AuthCleanupWorker = authzworker.NewAuthCleanupWorker(
			tokenStore,
			sessionStore,
			transferStore,
			authzworker.CleanerConfig{
				TokenInterval:    cfg.TokenCleanupInterval,
				SessionInterval:  cfg.SessionCleanupInterval,
				TransferInterval: cfg.TransferCleanupInterval,
			},
		)
	}

	// 5.2 Purge Worker (Pembersihan file media kedaluwarsa sesuai retensi)
	if mediaStorage != nil && messageStore != nil {
		app.PurgeWorker = storage.NewPurgeWorker(mediaStorage, messageStore, cfg.MediaRetentionDays, cfg.PurgeWorkerInterval)
		if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
			app.PurgeWorker.SetQueue(store.NewSQLMediaPurgeQueue(sqlStore.DB(), sqlStore.DriverName()))
			if mediaReleaser != nil {
				app.PurgeWorker.SetRefChecker(mediaReleaser)
			} else {
				app.PurgeWorker.SetRefChecker(store.NewMediaReleaser(sqlStore.DB(), sqlStore.DriverName(), nil, nil))
			}
		}
		if orphanSweeper != nil {
			app.PurgeWorker.SetSweeper(orphanSweeper)
		}
	}

	// 5.3 SubGroup TTL Worker (Auto-expire topik subgrup/forum)
	if groupStore != nil {
		groupRepo := groupinfra.NewSQLGroupRepository(groupStore, userStore)
		app.SubGroupWorker = groupworker.NewSubGroupTTLWorker(groupRepo, cfg.SubGroupWorkerInterval)
		if sqlGroupStore, ok := groupStore.(*store.SQLGroupStore); ok {
			var groupReleaser worker.GroupMediaReleaser
			if mediaReleaser != nil {
				groupReleaser = mediaReleaser
			}
			app.GroupPurgeWorker = worker.NewGroupPurgeWorker(sqlGroupStore, groupReleaser, cfg.SubGroupWorkerInterval)
		}
		if jobStore != nil {
			app.SubGroupWorker.SetMemoryStore(jobStore)
		}
	}

	// 5.4 Group Memory AI Job Worker (Analisis LLM latar belakang)
	if jobStore != nil {
		aiService := ai.NewAIServiceFromEnv()
		memoryProcessor := ai.NewMemoryProcessor(memoryStore, messageStore, groupStore, aiService)
		if memoryRegistry != nil {
			memoryProcessor.SetRegistry(memoryRegistry)
		}
		if forumContextSource != nil {
			memoryProcessor.SetContextSource(forumContextSource)
		}
		if pushService != nil {
			memoryProcessor.SetPushService(pushService)
		}
		app.MemoryWorker = worker.NewMemoryJobWorker(jobStore, messageStore, cfg.MemoryWorkerInterval)
		if cfg.MemoryJobBatchSize > 0 {
			app.MemoryWorker.SetBatchSize(cfg.MemoryJobBatchSize)
		}
		app.MemoryWorker.SetProcessor(memoryProcessor)
	}

	// -------------------------------------------------------------------------
	// TAHAP 6 & 7: WebSocket Hub & Handlers Interconnection
	// -------------------------------------------------------------------------
	hub := ws.NewHub(clientStore, messageStore)
	if app.Maintenance.Dir != "" {
		hub.SetMaintenanceGate(app.Maintenance.Allows)
	}
	if messagingRepo != nil {
		hub.SetRoomAuth(messagingRepo)
		hub.SetMessageManager(messagingRepo)
	} else if userStore != nil {
		hub.SetUserStore(userStore)
	}
	hub.SetPushService(pushService)
	if pushService != nil && groupStore != nil {
		pushService.SetGroupTitleResolver(func(groupID string) string {
			if grp, err := groupStore.GetGroupSummary(groupID); err == nil && grp != nil {
				return grp.Title
			}
			return ""
		})
	}
	var freezeFilter func([]string) []string
	if app.LinkFreeze != nil {
		freeze := app.LinkFreeze
		// Koneksi yang sudah terbuka sebelum tenggat diputus begitu akun beku mengirim apa pun.
		hub.SetAccessGate(func(userID, tenantID string) bool {
			return !freeze.IsFrozen(context.Background(), userID, tenantID)
		})
		// Akun beku tidak menerima notifikasi push (isinya pesan terenkripsi yang didekripsi di perangkat).
		freezeFilter = func(userIDs []string) []string {
			if !freeze.Active() {
				return userIDs
			}
			allowed := make([]string, 0, len(userIDs))
			for _, id := range userIDs {
				tenantID := ""
				if u, err := userStore.GetUserByID(id); err == nil && u != nil {
					tenantID = u.TenantID
				}
				if !freeze.IsFrozen(context.Background(), id, tenantID) {
					allowed = append(allowed, id)
				}
			}
			return allowed
		}
	}
	// Akun yang ditangguhkan moderator juga tidak menerima notifikasi push.
	if freezeFilter != nil || suspension != nil || app.Maintenance.Dir != "" {
		pushService.SetRecipientFilter(func(userIDs []string) []string {
			if freezeFilter != nil {
				userIDs = freezeFilter(userIDs)
			}
			allowed := make([]string, 0, len(userIDs))
			for _, id := range userIDs {
				if app.Maintenance.Allows(id) && (suspension == nil || !suspension.IsSuspended(context.Background(), id)) {
					allowed = append(allowed, id)
				}
			}
			return allowed
		})
	}
	hub.SetBroker(messageBroker)
	if messageBroker != nil {
		hub.SetAsyncBrokerPublish(true)
	}
	app.Hub = hub
	if sqlStore, ok := messageStore.(*store.SQLMessageStore); ok {
		// Enforcement remains active in recovery even when follow writes are paused.
		sqlStore.ConfigureDMContactPolicy(contactActive, func(e store.ContactEvent) {
			msg := ws.Message{Type: ws.MessageType("contact_policy_changed"), TenantID: e.TenantID, TargetUserID: e.PeerID, Room: e.RoomID}
			if !e.ClearedAt.IsZero() {
				msg.Type = ws.MessageType("conversation_cleared")
				msg.ClearedAt = &e.ClearedAt
			}
			hub.NotifyUsers([]string{e.UserID}, msg)
		})
	}
	if app.FollowHandler != nil && app.FollowHandler.Service != nil {
		app.FollowHandler.Service.SetFeedInvalidator(hub.InvalidateFeed)
		app.FollowHandler.Service.SetNotifier(func(tenant, user, peer string) {
			hub.NotifyUsers([]string{user}, ws.Message{Type: ws.MessageType("contact_policy_changed"), TenantID: tenant, TargetUserID: peer})
		})
	}

	if liveSvc != nil {
		hub.SetLiveChatValidator(func(ctx context.Context, liveID, userID, tenantID, content string) (string, string, string, error) {
			res, err := liveSvc.ValidateLiveChatMessage(ctx, liveID, userID, tenantID, content)
			if err != nil {
				return "", "", "", err
			}
			return res.GroupID, res.SenderName, res.Content, nil
		})
		hub.SetLiveEventAccessFilter(liveSvc.CanReceiveLiveEvents)
	}

	if suspension != nil {
		hub.SetSuspensionGate(func(userID string) bool { return suspension.IsSuspended(context.Background(), userID) })
	}
	if app.ModerationHandler != nil {
		// Pesan grup yang dihapus moderator langsung hilang di ruang yang sedang terbuka (seperti penarikan pesan oleh pengirim).
		app.ModerationHandler.SetMessageDeletedHook(func(dm store.DeletedMessage) {
			hub.BroadcastRoom(dm.RoomID, ws.Message{
				ID: dm.MessageID, Type: ws.TypeMessageDeleted, Room: dm.RoomID, TenantID: dm.TenantID,
				Content: "🚫 Pesan ini telah dihapus", IsDeleted: true, Timestamp: time.Now().UTC(),
			}, "")
		})
		app.ModerationHandler.SetSessionControl(func(userID, reason string) { hub.KickClientByUserID(userID, "", reason) })
	}

	if app.ConnectionService != nil {
		pcc := connection.NewPrivacyCallChecker(userStore, app.ConnectionService)
		if app.CallHandler != nil {
			pcc.ConfigureContactPolicy(app.CallHandler.Service, contactActive)
		}
		hub.SetPrivacyCallChecker(pcc)
	}
	if groupModChecker != nil {
		hub.SetGroupModerationChecker(groupModChecker)
	}
	if stickerStore != nil {
		stickerGate := ws.NewStoreStickerGate(stickerStore, entitlementStore)
		hub.SetStickerGate(stickerGate)
		if app.ChatHandler != nil {
			app.ChatHandler.SetStickerGate(stickerGate)
		}
	}

	if app.TransferHandler != nil {
		app.TransferHandler.SetHub(hub)
	}
	if app.AuthHandler != nil {
		app.AuthHandler.SetHub(hub)
	}
	if app.VerificationHandler != nil {
		app.VerificationHandler.SetHub(hub)
		app.VerificationHandler.SetPushService(pushService)
	}
	if app.DeviceHandler != nil {
		app.DeviceHandler.SetHub(hub)
	}
	if app.ChatHandler != nil {
		app.ChatHandler.SetHub(hub)
		if app.ConnectionService != nil {
			app.ChatHandler.SetConnectionService(app.ConnectionService)
			app.ChatHandler.SetFollowHandler(app.FollowHandler)
		}
	}
	if app.GroupHandler != nil {
		app.GroupHandler.SetHub(hub)
		app.GroupHandler.SetPushService(pushService)
	}
	if app.MemoryHandler != nil {
		app.MemoryHandler.SetHub(hub)
		app.MemoryHandler.SetPushService(pushService)
		if app.GroupHandler != nil {
			app.GroupHandler.SetMemoryHandler(app.MemoryHandler)
		}
	}

	wsHandler := ws.NewHandler(hub, corsValidator)
	wsHandler.SetUserStore(userStore)
	if deviceStore != nil {
		wsHandler.SetDeviceStore(deviceStore)
	}
	app.WsHandler = wsHandler

	// -------------------------------------------------------------------------
	// Inisialisasi HTTP Server dengan Timeout Aman
	// -------------------------------------------------------------------------
	addr := ":" + cfg.Port
	app.Server = &http.Server{
		Addr:         addr,
		Handler:      app.setupRouter(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return app, nil
}

// Run memulai background workers dan menyalakan HTTP & WebSocket server.
func (a *Application) Run() error {
	// 1. Jalankan seluruh background workers
	if a.storageHistory != nil {
		var ctx context.Context
		ctx, a.stopStorageHistory = context.WithCancel(context.Background())
		go a.storageHistory(ctx)
	}
	if a.PurgeWorker != nil {
		a.PurgeWorker.Start()
	}
	if a.GroupPurgeWorker != nil {
		a.GroupPurgeWorker.Start()
	}
	if a.SubGroupWorker != nil {
		a.SubGroupWorker.Start()
	}
	if a.MemoryWorker != nil {
		a.MemoryWorker.Start()
	}
	if a.AuthCleanupWorker != nil {
		a.AuthCleanupWorker.Start()
	}
	a.Notifier.Start()
	a.EvidenceWorker.Start()
	a.PlayBillingWorker.Start()
	a.EscrowExpiryWorker.Start()
	a.LiveWorker.Start()
	a.VoiceWorker.Start()
	a.VerificationWorker.Start()

	// 2. Banner info server
	log.Printf("🚀 Wuzz Chat backend berjalan di ws://localhost%s/ws", a.Server.Addr)
	log.Printf("   Health check: http://localhost%s/health", a.Server.Addr)

	// 3. ListenAndServe (blocking sampai shutdown dipanggil)
	if err := a.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Shutdown mematikan HTTP server secara anggun dan menghentikan seluruh background workers.
func (a *Application) Shutdown(ctx context.Context) error {
	// 1. Matikan background workers terlebih dahulu
	if a.stopStorageHistory != nil {
		a.stopStorageHistory()
	}
	a.Notifier.Stop()
	a.EvidenceWorker.Stop()
	a.PlayBillingWorker.Stop()
	a.EscrowExpiryWorker.Stop()
	a.LiveWorker.Stop()
	a.VoiceWorker.Stop()
	a.VerificationWorker.Stop()
	if a.AuthCleanupWorker != nil {
		a.AuthCleanupWorker.Stop()
	}
	if a.SubGroupWorker != nil {
		a.SubGroupWorker.Stop()
	}
	if a.PurgeWorker != nil {
		a.PurgeWorker.Stop()
	}
	if a.GroupPurgeWorker != nil {
		a.GroupPurgeWorker.Stop()
	}
	if a.MemoryWorker != nil {
		a.MemoryWorker.Stop()
	}

	// 2. Graceful shutdown HTTP server
	if a.Server != nil {
		if err := a.Server.Shutdown(ctx); err != nil {
			return fmt.Errorf("http server shutdown error: %w", err)
		}
	}
	return nil
}

// failClosedRoleResolver menurunkan peran istimewa menjadi "user" apabila store moderasi gagal diinisialisasi.
type failClosedRoleResolver struct{}

func (failClosedRoleResolver) EffectiveSystemRole(_ context.Context, _, _ string) string {
	return "user"
}

// Close menutup resource sistem yang terbuka (broker, koneksi database, dll).
func (a *Application) Close() error {
	if a.Broker != nil {
		a.Broker.Close()
	}
	return nil
}

// newPlayBillingService merakit layanan pembelian Star lewat Google Play (Tahap 2b). Berkas service account wajib ada.
func newPlayBillingService(cfg *config.Config, starStore *store.StarStore) (*playbilling.Service, error) {
	var sa *playbilling.ServiceAccount
	var err error
	switch {
	case cfg.PlayServiceAccountJSON != "":
		sa, err = playbilling.ParseServiceAccountJSON([]byte(cfg.PlayServiceAccountJSON))
	case cfg.PlayServiceAccountFile != "":
		sa, err = playbilling.LoadServiceAccountFile(cfg.PlayServiceAccountFile)
	default:
		return nil, fmt.Errorf("PLAY_SERVICE_ACCOUNT_JSON dan PLAY_SERVICE_ACCOUNT_FILE kosong")
	}
	if err != nil {
		return nil, err
	}
	tokens, err := playbilling.NewServiceAccountTokenSource(sa, playbilling.AndroidPublisherScope, nil)
	if err != nil {
		return nil, err
	}
	client := playbilling.NewClient("", cfg.PlayPackageName, tokens, nil)
	return playbilling.NewService(client, starStore), nil
}
