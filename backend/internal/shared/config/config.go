package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config menampung seluruh konfigurasi runtime backend Wuzz Chat.
// Didesain terpusat dan berstruktur rapi agar mudah dibaca dan dipahami
// oleh developer pemula maupun senior.
type Config struct {
	// TURN/STUN untuk panggilan suara (kredensial sementara via GET /api/calls/ice-servers).
	// TURNSecret kosong = TURN nonaktif (klien hanya menerima STUN).
	TURNSecret        string
	TURNURLs          string // daftar URL dipisah koma, mis. "turn:turn.example.com:3478?transport=udp,turn:turn.example.com:3478?transport=tcp"
	STUNURLs          string
	TURNCredentialTTL time.Duration

	// Exclusive Group Live Streaming (Pluggable LiveKit Cloud / Self-Hosted VPS)
	LiveKitURL         string
	LiveKitAPIKey      string
	LiveKitAPISecret   string
	LiveWorkerInterval time.Duration

	// Hybrid Voice Room LiveKit (opsional; fallback ke LiveKitURL/APIKey/APISecret jika kosong)
	VoiceLiveKitURL       string
	VoiceLiveKitAPIKey    string
	VoiceLiveKitAPISecret string

	// Server & Network
	Port               string
	CORSAllowedOrigins string
	JWTSecret          string
	// TrustedProxyCIDRs & TrustedProxyHeader menentukan reverse proxy mana yang boleh menyuplai IP klien
	// (default cocok dengan Nginx VPS: X-Real-IP dari loopback/bridge Docker).
	TrustedProxyCIDRs  []string
	TrustedProxyHeader string
	// RequirePasswordForGoogleLink (env REQUIRE_PASSWORD_FOR_GOOGLE_LINK=true): mengaktifkan mode ketat Opsi 4B
	// untuk POST /api/auth/me/google (wajib password saat ini pada akun ber-password). Default false agar
	// kompatibel mundur dengan APK Play Store 1.47.1 (Opsi 4A).
	RequirePasswordForGoogleLink bool

	// EnableAPIDocs mengaktifkan /api/docs dan /api/openapi.yaml (default false untuk produksi).
	EnableAPIDocs bool

	// Media Storage & Uploads
	UploadDir          string
	MediaRetentionDays int

	// Rate Limiting (Dual-Tier Anti-Abuse)
	AuthRateLimitIP   int
	AuthRateLimitUser int

	// Background Worker Intervals & Batch
	MemoryWorkerInterval time.Duration
	// MemoryWorkerDisabled mematikan seluruh jalur AI Memory (env MEMORY_WORKER_ENABLED=false): job tidak dibuat saat topik
	// forum kedaluwarsa/ditutup dan tidak ada teks pesan yang dikirim ke penyedia LLM. Zero value (false) = tetap aktif.
	MemoryWorkerDisabled bool
	// MemoryEnabledGroups daftar grup induk yang boleh memakai AI Memory (env MEMORY_ENABLED_GROUPS): kosong = tidak ada,
	// "*" = semua, "id1,id2" = hanya yang disebut. Lihat store.MemoryGate.
	MemoryEnabledGroups string
	// ForumLimitsEnabled menyalakan penegakan batas forum aktif per paket (env FORUM_LIMITS_ENABLED=true).
	// Default mati: tanpa env ini perilaku pembuatan forum tidak berubah.
	ForumLimitsEnabled bool
	// ShortLinksEnabled mengizinkan pembuatan tautan pendek grup (env SHORT_LINKS_ENABLED=true); mati = klien memakai tautan panjang.
	ShortLinksEnabled bool
	// Star & grup berbayar (V2 Tahap 2a, bawaan mati). StarsEnabled: dompet, riwayat, dan endpoint admin Star.
	// PaidGroupsEnabled: grup berbayar (butuh StarsEnabled). StarsTestGrants: staf boleh mengkreditkan Star uji;
	// jangan dinyalakan di produksi setelah ada pengguna nyata.
	StarsEnabled      bool
	PaidGroupsEnabled bool
	StarsTestGrants   bool
	// StarsPlayBilling: pembelian Star lewat Google Play (V2 Tahap 2b; butuh StarsEnabled dan berkas service account).
	StarsPlayBilling       bool
	PlayPackageName        string
	PlayServiceAccountFile string
	// PlayServiceAccountJSON: isi JSON service account satu baris (alternatif berkas; kontainer produksi tidak me-mount berkas).
	PlayServiceAccountJSON string
	// PlayTestPurchaseAllowlist adalah daftar putih username (atau user_id; "*" untuk staging) yang diizinkan menerima
	// kredit dari pembelian uji Google Play (testPurchaseContext != nil; env PLAY_TEST_PURCHASE_ALLOWLIST, CSV, case-insensitive).
	// Bawaan kosong (fail-closed): semua pembelian uji ditolak di produksi sebagai jaring pengaman lapis kedua selain Play Console.
	PlayTestPurchaseAllowlist []string
	// MemoryQuotaEnabled menyalakan kuota ringkasan AI per paket (env MEMORY_QUOTA_ENABLED=true). Default mati.
	MemoryQuotaEnabled bool
	// GameEnabled menyalakan game harian Wuzz Grid (env GAME_ENABLED=true). Default mati: endpoint /api/game/* menolak.
	GameEnabled bool
	// GameReminderTime adalah jam pengingat harian Wuzz Grid, format HH:MM waktu perangkat pemain (env GAME_REMINDER_TIME,
	// bawaan 19:00). Dikirim ke aplikasi lewat /api/game/today, jadi dapat diubah tanpa build APK baru.
	GameReminderTime string
	// UploadOrphanSweep: mode penyapu unggahan yatim (env UPLOAD_ORPHAN_SWEEP): kosong/off = mati (bawaan), dry = hanya
	// log, true = antrekan penghapusan. UploadOrphanMinAge: umur minimum tiket sebelum disapu (env
	// UPLOAD_ORPHAN_MIN_AGE_HOURS, bawaan 72, minimum 24).
	UploadOrphanSweep       string
	UploadOrphanMinAge      time.Duration
	MemoryJobBatchSize      int
	SubGroupWorkerInterval  time.Duration
	PurgeWorkerInterval     time.Duration
	TokenCleanupInterval    time.Duration
	SessionCleanupInterval  time.Duration
	TransferCleanupInterval time.Duration

	// User Connections & Private Profile Shield (Milestone M-Mobile-10)
	Connection ConfigConnection
	// Recovery pauses follow/review/privacy writes, retaining all sealed enforcement.
	FollowContactRecovery bool

	// Client Version Gatekeeper (Force Update Protection)
	MinMobileBuild int
	PlayStoreURL   string
	AppStoreURL    string

	// Info pembaruan opsional (banner "Pembaruan tersedia"); 0 = tidak ada info build terbaru
	LatestMobileBuild   int
	LatestMobileVersion string
	APKDownloadURL      string // channel "apk" (sideload); kosong -> fallback PlayStoreURL
	MobileReleaseNotes  string

	// GoogleOAuthClientIDs adalah daftar OAuth client ID (Android, iOS, Web) yang diterima sebagai audience ID token
	// Google. Kosong = login Google nonaktif (endpoint membalas 503 GOOGLE_NOT_CONFIGURED).
	GoogleOAuthClientIDs []string

	// GoogleLinkDeadline adalah batas waktu pengumuman agar akun lama menautkan akun Google (env GOOGLE_LINK_DEADLINE).
	// Zero = tidak ada batas waktu: server tidak mengumumkan kewajiban apa pun. Hanya mengatur pengumuman di klien;
	// pembekuan akun setelah batas waktu adalah fase terpisah.
	GoogleLinkDeadline time.Time

	// GoogleLinkFreeze menyalakan pembekuan akun yang belum menautkan Google setelah GoogleLinkDeadline lewat
	// (env GOOGLE_LINK_FREEZE=true). Default MATI: saklar terpisah dari tenggat sebagai kill switch. Pembekuan tidak
	// menghapus data dan berakhir begitu Google ditautkan.
	GoogleLinkFreeze bool

	// GoogleLinkFreezeExempt adalah daftar putih username yang TIDAK dibekukan walau belum menautkan Google
	// (env GOOGLE_LINK_FREEZE_EXEMPT, CSV, tidak peka huruf besar/kecil). Untuk akun yang memang tidak bisa memakai Google,
	// mis. akun demo peninjau Play Store. Kosong = tidak ada pengecualian. Berlaku hanya bila pembekuan aktif.
	GoogleLinkFreezeExempt []string

	// ModerationNotify adalah daftar saluran pemberitahuan laporan baru (env MODERATION_NOTIFY, CSV; saat ini: telegram).
	// Kosong = tanpa pemberitahuan. Token dan chat id TIDAK pernah dicatat di log.
	ModerationNotify []string
	TelegramBotToken string
	TelegramChatID   string
	// ReportEvidenceRetentionDays adalah masa simpan teks bukti dan rincian pelapor setelah laporan ditutup (env
	// REPORT_EVIDENCE_RETENTION_DAYS, bawaan 90). 0 atau negatif = tidak dihapus otomatis.
	ReportEvidenceRetentionDays int
	// ModerationAdminURL adalah alamat dasar halaman moderator yang ditautkan di pemberitahuan.
	ModerationAdminURL string
}

// Load membaca konfigurasi dari file .env (jika tersedia) dan variabel lingkungan sistem (OS Environment).
// Setiap parameter memiliki nilai default yang aman jika tidak dispesifikasikan di environment.
func Load() (*Config, error) {
	// Muat konfigurasi dari file .env (jika ada di direktori kerja)
	if err := godotenv.Load(); err != nil {
		log.Printf("ℹ️ File .env tidak ditemukan, membaca konfigurasi dari system environment.")
	}

	cfg := &Config{
		Port:                         getEnv("PORT", "8080"),
		CORSAllowedOrigins:           getEnv("CORS_ALLOWED_ORIGINS", "https://chat.wuzzhub.id,https://wuzz-chat.vercel.app"),
		JWTSecret:                    strings.TrimSpace(os.Getenv("JWT_SECRET")),
		TrustedProxyCIDRs:            splitCSV(getEnv("TRUSTED_PROXY_CIDRS", "127.0.0.1/32,::1/128,172.16.0.0/12,10.0.0.0/8")),
		TrustedProxyHeader:           getEnv("TRUSTED_PROXY_HEADER", "X-Real-IP"),
		RequirePasswordForGoogleLink: isTrueEnv(os.Getenv("REQUIRE_PASSWORD_FOR_GOOGLE_LINK")),
		EnableAPIDocs:                isTrueEnv(os.Getenv("ENABLE_API_DOCS")),
		FollowContactRecovery:        isTrueEnv(os.Getenv("FOLLOW_CONTACT_RECOVERY")),

		UploadDir:          getEnv("UPLOAD_DIR", "./uploads"),
		MediaRetentionDays: getEnvInt("MEDIA_RETENTION_DAYS", 1), // 24 jam (1 hari) untuk multi-device media sharing grace period

		AuthRateLimitIP:   getEnvInt("AUTH_RATE_LIMIT_IP", 100),
		AuthRateLimitUser: getEnvInt("AUTH_RATE_LIMIT_USER", 15),

		MemoryWorkerInterval:    getEnvDurationSeconds("MEMORY_WORKER_INTERVAL_SECONDS", 15*time.Second),
		LiveKitURL:              strings.TrimSpace(os.Getenv("LIVEKIT_URL")),
		LiveKitAPIKey:           strings.TrimSpace(os.Getenv("LIVEKIT_API_KEY")),
		LiveKitAPISecret:        strings.TrimSpace(os.Getenv("LIVEKIT_API_SECRET")),
		VoiceLiveKitURL:         strings.TrimSpace(os.Getenv("VOICE_LIVEKIT_URL")),
		VoiceLiveKitAPIKey:      strings.TrimSpace(os.Getenv("VOICE_LIVEKIT_API_KEY")),
		VoiceLiveKitAPISecret:   strings.TrimSpace(os.Getenv("VOICE_LIVEKIT_API_SECRET")),
		LiveWorkerInterval:      getEnvDurationSeconds("LIVE_WORKER_INTERVAL_SECONDS", 15*time.Second),
		MemoryJobBatchSize:      getEnvInt("MEMORY_JOB_BATCH_SIZE", 5),
		MemoryWorkerDisabled:    isFalseEnv(os.Getenv("MEMORY_WORKER_ENABLED")),
		MemoryEnabledGroups:     strings.TrimSpace(os.Getenv("MEMORY_ENABLED_GROUPS")),
		ForumLimitsEnabled:      isTrueEnv(os.Getenv("FORUM_LIMITS_ENABLED")),
		ShortLinksEnabled:       isTrueEnv(os.Getenv("SHORT_LINKS_ENABLED")),
		StarsEnabled:            isTrueEnv(os.Getenv("STARS_ENABLED")),
		PaidGroupsEnabled:       isTrueEnv(os.Getenv("STARS_ENABLED")) && isTrueEnv(os.Getenv("PAID_GROUPS_ENABLED")),
		StarsTestGrants:         isTrueEnv(os.Getenv("STARS_ENABLED")) && isTrueEnv(os.Getenv("STARS_TEST_GRANTS")),
		StarsPlayBilling:        isTrueEnv(os.Getenv("STARS_ENABLED")) && isTrueEnv(os.Getenv("STARS_PLAY_BILLING")),
		PlayPackageName:         getEnv("PLAY_PACKAGE_NAME", "com.wuzzchat.mobile"),
		PlayServiceAccountFile:  strings.TrimSpace(os.Getenv("PLAY_SERVICE_ACCOUNT_FILE")),
		PlayServiceAccountJSON:  strings.TrimSpace(os.Getenv("PLAY_SERVICE_ACCOUNT_JSON")),
		MemoryQuotaEnabled:      isTrueEnv(os.Getenv("MEMORY_QUOTA_ENABLED")),
		GameEnabled:             isTrueEnv(os.Getenv("GAME_ENABLED")),
		GameReminderTime:        strings.TrimSpace(os.Getenv("GAME_REMINDER_TIME")),
		UploadOrphanSweep:       strings.TrimSpace(os.Getenv("UPLOAD_ORPHAN_SWEEP")),
		UploadOrphanMinAge:      time.Duration(getEnvInt("UPLOAD_ORPHAN_MIN_AGE_HOURS", 72)) * time.Hour,
		SubGroupWorkerInterval:  15 * time.Minute,
		PurgeWorkerInterval:     1 * time.Hour,
		TokenCleanupInterval:    1 * time.Hour,
		SessionCleanupInterval:  1 * time.Hour,
		TransferCleanupInterval: 10 * time.Minute,

		Connection: LoadConnectionConfig(),

		TURNSecret:        getEnv("TURN_SECRET", ""),
		TURNURLs:          getEnv("TURN_URLS", ""),
		STUNURLs:          getEnv("STUN_URLS", "stun:stun.l.google.com:19302,stun:stun1.l.google.com:19302"),
		TURNCredentialTTL: getEnvDurationSeconds("TURN_CREDENTIAL_TTL_SECONDS", 10*time.Minute),

		MinMobileBuild: getEnvInt("MIN_MOBILE_BUILD", 1),
		PlayStoreURL:   getEnv("PLAY_STORE_URL", "https://play.google.com/store/apps/details?id=com.wuzzchat.mobile"),
		AppStoreURL:    getEnv("APP_STORE_URL", "https://apps.apple.com/app/wuzz-chat/id000000000"),

		LatestMobileBuild:   getEnvInt("LATEST_MOBILE_BUILD", 0),
		LatestMobileVersion: getEnv("LATEST_MOBILE_VERSION", ""),
		APKDownloadURL:      getEnv("APK_DOWNLOAD_URL", ""),
		MobileReleaseNotes:  getEnv("MOBILE_RELEASE_NOTES", ""),

		GoogleOAuthClientIDs: splitCSV(getEnv("GOOGLE_OAUTH_CLIENT_IDS", "")),
		GoogleLinkFreeze:     strings.EqualFold(strings.TrimSpace(os.Getenv("GOOGLE_LINK_FREEZE")), "true"),

		ModerationNotify:   splitCSV(getEnv("MODERATION_NOTIFY", "")),
		TelegramBotToken:   strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")),
		TelegramChatID:     strings.TrimSpace(os.Getenv("TELEGRAM_CHAT_ID")),
		ModerationAdminURL: getEnv("MODERATION_ADMIN_URL", "https://chat.wuzzhub.id/admin"),

		ReportEvidenceRetentionDays: getEnvInt("REPORT_EVIDENCE_RETENTION_DAYS", 90),
	}

	for _, name := range strings.Split(os.Getenv("GOOGLE_LINK_FREEZE_EXEMPT"), ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			cfg.GoogleLinkFreezeExempt = append(cfg.GoogleLinkFreezeExempt, name)
		}
	}

	seenPlayTest := map[string]bool{}
	for _, raw := range strings.Split(os.Getenv("PLAY_TEST_PURCHASE_ALLOWLIST"), ",") {
		name := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "@"))
		if name == "" || seenPlayTest[name] {
			continue
		}
		seenPlayTest[name] = true
		cfg.PlayTestPurchaseAllowlist = append(cfg.PlayTestPurchaseAllowlist, name)
	}

	if raw := strings.TrimSpace(os.Getenv("GOOGLE_LINK_DEADLINE")); raw != "" {
		if deadline, err := ParseDeadline(raw); err != nil {
			// Nilai salah tidak boleh menggagalkan start server: fitur pengumuman dimatikan dan dicatat.
			log.Printf("⚠️ GOOGLE_LINK_DEADLINE=%q tidak valid (%v); pengumuman batas waktu Google dinonaktifkan", raw, err)
		} else {
			cfg.GoogleLinkDeadline = deadline
		}
	}

	return cfg, nil
}

// jakarta dipakai untuk tanggal tanpa jam: batas waktu "2026-12-31" berarti akhir hari itu menurut WIB, bukan UTC.
var jakarta = time.FixedZone("WIB", 7*60*60)

// ParseDeadline membaca batas waktu dari "YYYY-MM-DD" (berlaku sampai 23:59:59 WIB hari itu) atau RFC3339 penuh.
func ParseDeadline(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if t, err := time.ParseInLocation("2006-01-02", raw, jakarta); err == nil {
		return t.Add(24*time.Hour - time.Second), nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("gunakan format YYYY-MM-DD atau RFC3339")
}

// splitCSV memecah string dipisah koma menjadi daftar tanpa elemen kosong.
func splitCSV(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// getEnv membaca environment variable string dengan fallback ke default.
// isFalseEnv true bila nilai env secara eksplisit "mati" (false/0/no/off). Kosong atau nilai lain = bukan mati.
func isTrueEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes", "on":
		return true
	}
	return false
}

func isFalseEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "false", "0", "no", "off":
		return true
	}
	return false
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

// getEnvInt membaca environment variable integer dengan fallback ke default.
func getEnvInt(key string, defaultVal int) int {
	if valStr := os.Getenv(key); valStr != "" {
		if val, err := strconv.Atoi(valStr); err == nil && val >= 0 {
			return val
		}
	}
	return defaultVal
}

// getEnvDurationSeconds membaca integer detik dari env dan mengonversi ke time.Duration.
func getEnvDurationSeconds(key string, defaultVal time.Duration) time.Duration {
	if valStr := os.Getenv(key); valStr != "" {
		if val, err := strconv.Atoi(valStr); err == nil && val > 0 {
			return time.Duration(val) * time.Second
		}
	}
	return defaultVal
}
