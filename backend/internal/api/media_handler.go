package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// MediaUploadResponse adalah struktur JSON respon saat file berhasil diunggah.
type MediaUploadResponse struct {
	URL       string `json:"url"`
	FileName  string `json:"file_name"`
	FileSize  int64  `json:"file_size"`
	MediaType string `json:"media_type"`
	MIMEType  string `json:"mime_type"`
}

// SignedUploadURLRequest adalah struktur request JSON untuk meminta tiket direct signed upload.
type SignedUploadURLRequest struct {
	FileName string `json:"file_name"`
	FileSize int64  `json:"file_size"`
	MIMEType string `json:"mime_type"`
	// ThumbSize: ukuran thumbnail JPEG (byte). Wajib untuk purpose=video pada driver yang mendukung thumbnail.
	ThumbSize int64 `json:"thumb_size,omitempty"`
}

// SignedUploadURLResponse adalah struktur response JSON tiket direct signed upload.
type SignedUploadURLResponse struct {
	SignedURL string `json:"signed_url"`
	PublicURL string `json:"public_url"`
	ObjectKey string `json:"object_key"`
	Token     string `json:"token"`
	// Hanya untuk purpose=video: tiket unggah thumbnail. URL publiknya selalu sama dengan media_url video dengan
	// ekstensi diganti ".thumb.jpg", sehingga tidak disimpan di database.
	ThumbSignedURL string `json:"thumb_signed_url,omitempty"`
	ThumbPublicURL string `json:"thumb_public_url,omitempty"`
}

// AppConfigResponse adalah struktur JSON konfigurasi publik untuk frontend (server-driven UI & media).
// Didesain ekstensibel: field tema chat/grup atau konfigurasi UI masa depan dapat ditambahkan di sini tanpa endpoint baru.
type AppConfigResponse struct {
	FollowContactEnabled  bool                            `json:"follow_contact_enabled"`
	ContactPolicyEnforced bool                            `json:"contact_policy_enforced"`
	MediaUploadEnabled    bool                            `json:"media_upload_enabled"`
	MaxFileSizeMB         int64                           `json:"max_file_size_mb"`
	MaxVideoSizeMB        int64                           `json:"max_video_size_mb"`
	MaxVideoDurationSec   int                             `json:"max_video_duration_seconds"`
	StorageDriver         string                          `json:"storage_driver"`
	MediaRetentionDays    int                             `json:"media_retention_days"`
	AutoDeleteOnDownload  bool                            `json:"auto_delete_on_download"`
	ConfigVersion         string                          `json:"config_version,omitempty"`
	GroupRoleLabels       []store.GroupRoleLabel          `json:"group_role_labels,omitempty"`
	Verification          *store.VerificationPublicConfig `json:"verification,omitempty"`
}

// MediaAckRequest payload untuk konfirmasi download file oleh client.
type MediaAckRequest struct {
	MessageID string `json:"message_id"`
	RoomID    string `json:"room_id,omitempty"`
}

// MediaHandler menangani operasi pengunggahan berkas, konfirmasi unduhan (ACK), dan penyajian konfigurasi media.
type MediaHandler struct {
	followContactEnabled  bool
	contactPolicyEnforced bool
	storage               storage.MediaStorage
	msgStore              store.MessageStore
	userStore             store.UserStore
	enabled               bool
	maxFileSizeMB         int64
	maxVideoSizeMB        int64
	maxVideoDurationSec   int
	retentionDays         int
	autoDeleteOnDownload  bool
	// tickets (opsional): mencatat tiket signed upload yang diterbitkan untuk penyapu unggahan yatim.
	tickets UploadTicketRecorder
	// refChecker (opsional): mencegah penghapusan berkas yang masih dirujuk pesan/avatar/feed lain.
	refChecker MediaRefChecker
	// roleLabels (opsional): sumber label role grup dari RAM cache untuk GET /api/config (0 query DB per request).
	roleLabels *store.GroupRoleLabelStore
	// uploadSettings (opsional): kebijakan dinamis kuota harian & blokir .apk (/admin/uploads).
	uploadSettings UploadSettingsProvider
	// quotaStore (opsional): penghitung pemakaian upload 24 jam terakhir per user.
	quotaStore UploadQuotaReader
	// rolePolicy (opsional): resolusi effective system role untuk pengecualian kuota wuzz_admin.
	rolePolicy *authz.RolePolicy
	// verifStore (opsional): menyediakan flag UI verifikasi akun dari RAM TTL cache 30 dtk.
	verifStore *store.VerificationStore
	// quotaLocks menyerialisasi cek+reservasi kuota harian per user agar request konkuren tidak race TOCTOU (MED-15).
	quotaMu    sync.Mutex
	quotaLocks map[string]*sync.Mutex
}

func (h *MediaHandler) lockUserQuota(userID string) func() {
	if userID == "" {
		return func() {}
	}
	h.quotaMu.Lock()
	if h.quotaLocks == nil {
		h.quotaLocks = make(map[string]*sync.Mutex)
	}
	if len(h.quotaLocks) > 5000 {
		h.quotaLocks = make(map[string]*sync.Mutex)
	}
	mu, ok := h.quotaLocks[userID]
	if !ok {
		mu = &sync.Mutex{}
		h.quotaLocks[userID] = mu
	}
	h.quotaMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// UploadSettingsProvider membaca kebijakan upload dinamis terkini (biasanya dari RAM cache).
type UploadSettingsProvider interface {
	Get(ctx context.Context) (*store.UploadSettings, error)
}

// UploadQuotaReader menghitung pemakaian unggahan satu user sejak timestamp tertentu.
type UploadQuotaReader interface {
	GetUserUsageSince(ctx context.Context, userID string, since time.Time) (int, int64, error)
}

// SetUploadSettings memasang penyedia kebijakan upload dinamis.
func (h *MediaHandler) SetUploadSettings(p UploadSettingsProvider) { h.uploadSettings = p }

// SetUploadQuotaStore memasang pembaca pemakaian kuota upload harian.
func (h *MediaHandler) SetUploadQuotaStore(q UploadQuotaReader) { h.quotaStore = q }

// SetRolePolicy memasang resolver role efektif untuk pengecualian kuota wuzz_admin.
func (h *MediaHandler) SetRolePolicy(rp *authz.RolePolicy) { h.rolePolicy = rp }

func (h *MediaHandler) effectiveUploadSettings(ctx context.Context) store.UploadSettings {
	if h.uploadSettings != nil {
		if s, err := h.uploadSettings.Get(ctx); err == nil && s != nil {
			return *s
		}
	}
	return store.DefaultUploadSettings()
}

func (h *MediaHandler) checkDailyUploadQuota(w http.ResponseWriter, r *http.Request, settings store.UploadSettings, fileSize int64) bool {
	if !settings.DailyQuotaEnabled || h.quotaStore == nil {
		return true
	}
	if settings.DailyMaxFiles <= 0 && settings.DailyMaxMB <= 0 {
		return true
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok || claims == nil || claims.UserID == "" {
		return true
	}
	effRole := claims.SystemRole
	if h.rolePolicy != nil {
		effRole = h.rolePolicy.EffectiveSystemRole(r.Context(), claims.UserID, claims.SystemRole)
	}
	if settings.ExemptAdmin && store.IsAdmin(effRole) {
		return true
	}

	since := time.Now().UTC().Add(-24 * time.Hour)
	count, totalBytes, err := h.quotaStore.GetUserUsageSince(r.Context(), claims.UserID, since)
	if err != nil {
		// Fail-open pada galat baca DB sementara agar upload sah tidak lumpuh total, tetap tercatat di log.
		log.Print("[UploadQuota] Gagal membaca pemakaian harian")
		return true
	}
	if settings.DailyMaxFiles > 0 && count+1 > settings.DailyMaxFiles {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprintf("Batas unggah harian tercapai (%d file / 24 jam). Coba lagi nanti.", settings.DailyMaxFiles),
			"code":  "daily_upload_files_exceeded",
		})
		return false
	}
	if settings.DailyMaxMB > 0 && totalBytes+fileSize > int64(settings.DailyMaxMB)*1024*1024 {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprintf("Batas volume unggah harian tercapai (%d MB / 24 jam). Coba lagi nanti.", settings.DailyMaxMB),
			"code":  "daily_upload_bytes_exceeded",
		})
		return false
	}
	return true
}

// Feed relies on a durable ownership record before the client receives a PUT URL.
// Other upload paths keep their existing best-effort behavior.
func (h *MediaHandler) recordTicket(ctx context.Context, publicURL, tenantID, userID, purpose string, fileSize int64) bool {
	if h.tickets == nil {
		return false
	}
	if sized, ok := h.tickets.(interface {
		RecordSized(ctx context.Context, publicURL, tenantID, userID, purpose string, fileSize int64) error
	}); ok {
		if err := sized.RecordSized(ctx, publicURL, tenantID, userID, purpose, fileSize); err != nil {
			log.Print("[UploadTicket] Pencatatan gagal")
			return false
		}
		return true
	}
	if purpose == uploadPurposeFeed {
		return false
	}
	h.tickets.Record(ctx, publicURL, tenantID, userID, purpose)
	return true
}

// SetGroupRoleLabelStore memasang store label role grup untuk diekspos melalui GET /api/config.
func (h *MediaHandler) SetGroupRoleLabelStore(s *store.GroupRoleLabelStore) { h.roleLabels = s }

// MediaRefChecker memeriksa apakah URL media masih dirujuk oleh entitas aktif lain.
type MediaRefChecker interface {
	IsReferencedElsewhere(ctx context.Context, mediaURL, excludeMsgID string) (bool, error)
}

// SetRefChecker memasang pemeriksa referensi sebelum penghapusan fisik media.
func (h *MediaHandler) SetRefChecker(c MediaRefChecker) { h.refChecker = c }

// UploadTicketRecorder mencatat tiket unggah (best-effort, tidak mengembalikan galat).
type UploadTicketRecorder interface {
	Record(ctx context.Context, publicURL, tenantID, userID, purpose string)
}

// SetUploadTicketRecorder memasang pencatat tiket. nil = tiket tidak dicatat.
func (h *MediaHandler) SetUploadTicketRecorder(r UploadTicketRecorder) { h.tickets = r }

// NewMediaHandler membuat instance baru MediaHandler dengan membaca environment variable.
func NewMediaHandler(mediaStorage storage.MediaStorage, msgStore store.MessageStore) *MediaHandler {
	// Fitur toggle on/off: Default true, jika diset "false" / "0" maka off
	enabledStr := strings.ToLower(os.Getenv("ENABLE_MEDIA_UPLOAD"))
	enabled := true
	if enabledStr == "false" || enabledStr == "0" || enabledStr == "off" {
		enabled = false
	}

	maxSize := int64(25) // Default 25 MB
	if envMax := os.Getenv("MAX_UPLOAD_SIZE_MB"); envMax != "" {
		if val, err := strconv.ParseInt(envMax, 10, 64); err == nil && val > 0 {
			maxSize = val
		}
	}

	maxVideoSize := int64(25) // Default 25 MB per video
	if envMax := os.Getenv("MAX_VIDEO_UPLOAD_MB"); envMax != "" {
		if val, err := strconv.ParseInt(envMax, 10, 64); err == nil && val > 0 {
			maxVideoSize = val
		}
	}
	maxVideoDuration := 60 // Default 60 detik (ditegakkan klien; server hanya menyajikan nilainya)
	if envDur := os.Getenv("MAX_VIDEO_DURATION_SEC"); envDur != "" {
		if val, err := strconv.Atoi(envDur); err == nil && val > 0 {
			maxVideoDuration = val
		}
	}

	retentionDays := 7 // Default TTL 7 hari
	if envRetention := os.Getenv("MEDIA_RETENTION_DAYS"); envRetention != "" {
		if val, err := strconv.Atoi(envRetention); err == nil && val >= 0 {
			retentionDays = val
		}
	}

	autoDelete := true // Default auto delete setelah diunduh (WhatsApp Store-and-Forward)
	if envAutoDel := strings.ToLower(os.Getenv("MEDIA_AUTO_DELETE_ON_DOWNLOAD")); envAutoDel == "false" || envAutoDel == "0" {
		autoDelete = false
	}

	return &MediaHandler{
		storage:              mediaStorage,
		msgStore:             msgStore,
		enabled:              enabled,
		maxFileSizeMB:        maxSize,
		maxVideoSizeMB:       maxVideoSize,
		maxVideoDurationSec:  maxVideoDuration,
		retentionDays:        retentionDays,
		autoDeleteOnDownload: autoDelete,
	}
}

// SetUserStore menyuntikkan UserStore untuk validasi otorisasi anggota percakapan.
func (h *MediaHandler) SetUserStore(us store.UserStore) {
	h.userStore = us
}

// SetEnabled mengubah status aktif fitur upload (untuk dynamic toggling runtime / test).
func (h *MediaHandler) SetEnabled(enabled bool) {
	h.enabled = enabled
}

// SetVerificationStore memasang store verifikasi akun untuk mengekspos flag UI pada GET /api/config.
func (h *MediaHandler) SetVerificationStore(vs *store.VerificationStore) {
	h.verifStore = vs
}

// Config menyajikan status fitur publik ke frontend.
func (h *MediaHandler) Config(w http.ResponseWriter, r *http.Request) {
	driverName := "none"
	if h.storage != nil {
		driverName = h.storage.DriverName()
	}

	var roleLabels []store.GroupRoleLabel
	var cfgVersion string
	if h.roleLabels != nil {
		roleLabels, cfgVersion = h.roleLabels.GetPublicConfig(r.Context())
	} else {
		roleLabels = store.DefaultGroupRoleLabels()
	}

	var verifCfg *store.VerificationPublicConfig
	if h.verifStore != nil {
		if vc, err := h.verifStore.GetPublicConfig(r.Context()); err == nil {
			verifCfg = &vc
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "" || r.URL.Query().Has("maintenance_probe") {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=60")
	}
	_ = json.NewEncoder(w).Encode(AppConfigResponse{
		FollowContactEnabled:  h.followContactEnabled,
		ContactPolicyEnforced: h.contactPolicyEnforced,
		MediaUploadEnabled:    h.enabled,
		MaxFileSizeMB:         h.maxFileSizeMB,
		MaxVideoSizeMB:        h.maxVideoSizeMB,
		MaxVideoDurationSec:   h.maxVideoDurationSec,
		StorageDriver:         driverName,
		MediaRetentionDays:    h.retentionDays,
		AutoDeleteOnDownload:  h.autoDeleteOnDownload,
		ConfigVersion:         cfgVersion,
		GroupRoleLabels:       roleLabels,
		Verification:          verifCfg,
	})
}

// Upload menerima multipart/form-data ("file") dan mengunggahnya ke storage engine.
func (h *MediaHandler) Upload(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("purpose") == uploadPurposeFeed {
		writeFeedError(w, 410, "Gunakan unggahan Feed langsung")
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// 1. Validasi Dynamic Toggle
	if !h.enabled {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Fitur unggah media sedang dinonaktifkan oleh administrator.",
		})
		return
	}

	if h.storage == nil {
		http.Error(w, `{"error":"Media storage engine tidak terkonfigurasi"}`, http.StatusInternalServerError)
		return
	}

	// 1b. Driver yang mewajibkan direct upload (R2) menolak relay lewat VPS sebelum membaca body.
	if rd, ok := h.storage.(interface{ RelayUploadDisabled() bool }); ok && rd.RelayUploadDisabled() {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusGone)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Unggah lewat server tidak tersedia. Perbarui aplikasi atau coba lagi (unggah langsung ke penyimpanan).",
		})
		return
	}

	// 2. Batasi ukuran maksimal request body
	isAvatar := r.URL.Query().Get("purpose") == uploadPurposeAvatar
	limitMB := h.maxFileSizeMB
	if isAvatar && limitMB > maxAvatarUploadMB {
		limitMB = maxAvatarUploadMB
	}
	maxBytes := limitMB * 1024 * 1024
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	if err := r.ParseMultipartForm(maxBytes); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprintf("Ukuran file melebihi batas maksimal (%d MB) atau format form tidak valid", limitMB),
		})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Field 'file' wajib disertakan dalam form-data",
		})
		return
	}
	defer file.Close()

	// 3. Deteksi MIME type berbasis Magic Bytes
	buffer := make([]byte, 512)
	n, readErr := file.Read(buffer)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Gagal membaca isi file unggahan"})
		return
	}
	detectedMIME := http.DetectContentType(buffer[:n])

	// Kembalikan pointer pembacaan ke awal file
	if seeker, ok := file.(io.Seeker); ok {
		_, _ = seeker.Seek(0, io.SeekStart)
	}

	// Tentukan MIME type final (prioritaskan header jika browser mengirim MIME audio/video spesifik)
	finalMIME := detectedMIME
	if header.Header.Get("Content-Type") != "" && header.Header.Get("Content-Type") != "application/octet-stream" {
		headerMIME := header.Header.Get("Content-Type")
		if strings.HasPrefix(headerMIME, "audio/") || strings.HasPrefix(headerMIME, "video/") || strings.HasPrefix(headerMIME, "image/") {
			finalMIME = headerMIME
		}
	}

	// 4. Validasi Ekstensi, Kebijakan .apk Dinamis & Keamanan MIME (anti eksekusi & Stored XSS)
	settings := h.effectiveUploadSettings(r.Context())
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if isAPKExt(ext) && settings.BlockAPKUploads {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Pengiriman file installer (.apk) dinonaktifkan demi keamanan pengguna.",
			"code":  "apk_upload_blocked",
		})
		return
	}
	allowAPK := !settings.BlockAPKUploads && isAPKExt(ext)
	if isBlockedUploadExt(ext) || !isAllowedUploadMIMEWithAPK(finalMIME, allowAPK) || !isAllowedUploadMIMEWithAPK(detectedMIME, allowAPK) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Tipe file atau MIME tidak diizinkan demi keamanan sistem.",
		})
		return
	}

	// 4a. Kuota upload harian dinamis per user (24 jam terakhir) — diserialisasi per user (anti-TOCTOU)
	var unlockQuota func()
	if claims, ok := auth.GetUserFromContext(r.Context()); ok && claims != nil && claims.UserID != "" {
		unlockQuota = h.lockUserQuota(claims.UserID)
		defer unlockQuota()
	}
	if !h.checkDailyUploadQuota(w, r, settings, header.Size) {
		return
	}

	// 4b. Gambar Resmi. Lampiran Feed pribadi hanya lewat direct upload.
	// Klien lama tidak mengirim purpose sehingga perilakunya tidak berubah.
	if r.URL.Query().Get("purpose") == "official" && !validateFeedImage(ext, buffer[:n]) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Lampiran postingan hanya boleh berupa gambar (JPG, PNG, WebP, GIF, HEIC).",
		})
		return
	}
	if isAvatar && header.Size > maxAvatarUploadMB*1024*1024 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprintf("Ukuran foto avatar melebihi batas maksimal (%d MB).", maxAvatarUploadMB),
		})
		return
	}
	if isAvatar && !ValidateAvatarImageMagicBytes(ext, buffer[:n]) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Foto avatar hanya boleh berupa gambar statis valid (JPG, PNG, WebP, HEIC).",
		})
		return
	}

	// 5. Klasifikasi MediaType
	mediaType := classifyMediaType(finalMIME, ext)

	// 6. Eksekusi Upload ke Storage Driver
	publicURL, err := h.storage.Upload(r.Context(), file, header.Filename, finalMIME)
	if err != nil {
		log.Printf("[MediaHandler] Gagal mengunggah file (ext=%s, mime=%s): %v", ext, finalMIME, err)
		log.Printf("[Media] gagal menyimpan file ke storage: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Gagal menyimpan file ke storage",
		})
		return
	}

	// 7. Berikan respon sukses & catat tiket untuk statistik/kuota harian
	userTagLegacy := "anonymous"
	ticketUser, tenantID := "", ""
	if claims, ok := auth.GetUserFromContext(r.Context()); ok && claims != nil {
		ticketUser = claims.UserID
		if claims.Username != "" {
			userTagLegacy = fmt.Sprintf("%s (%s)", claims.Username, claims.UserID)
		}
	}
	if t, ok := tenantshared.FromContext(r.Context()); ok {
		tenantID = t.TenantID()
	}
	h.recordTicket(r.Context(), publicURL, tenantID, ticketUser, r.URL.Query().Get("purpose"), header.Size)
	log.Printf("⚠️ [LegacyUpload] User=%s mengunggah via relay VPS (1x Egress): ext=%s (%d bytes, %s) -> %s", userTagLegacy, ext, header.Size, finalMIME, publicURL)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(MediaUploadResponse{
		URL:       publicURL,
		FileName:  header.Filename,
		FileSize:  header.Size,
		MediaType: mediaType,
		MIMEType:  finalMIME,
	})
}

// CreateSignedUploadURL menerbitkan tiket signed URL berbatas waktu untuk direct upload dari client ke Supabase Storage (0 MB Egress VPS).
func (h *MediaHandler) CreateSignedUploadURL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// 1. Validasi Dynamic Toggle
	if !h.enabled {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Fitur unggah media sedang dinonaktifkan oleh administrator.",
		})
		return
	}

	if h.storage == nil {
		http.Error(w, `{"error":"Media storage engine tidak terkonfigurasi"}`, http.StatusInternalServerError)
		return
	}

	// 2. Decode JSON body (batas 8 KB untuk metadata signed upload)
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var req SignedUploadURLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.FileName) == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Request body tidak valid atau field 'file_name' kosong",
		})
		return
	}

	// 3. Validasi batas ukuran file (MAX_UPLOAD_SIZE_MB; video: MAX_VIDEO_UPLOAD_MB; avatar: maks 5 MB)
	purpose := r.URL.Query().Get("purpose")
	if purpose == uploadPurposeFeed {
		w.Header().Set("Cache-Control", "private, no-store")
	}
	isVideo := purpose == uploadPurposeVideo
	isAvatar := purpose == uploadPurposeAvatar
	limitMB := h.maxFileSizeMB
	if isVideo {
		limitMB = h.maxVideoSizeMB
	} else if isAvatar && limitMB > maxAvatarUploadMB {
		limitMB = maxAvatarUploadMB
	}
	maxBytes := limitMB * 1024 * 1024
	if req.FileSize <= 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Ukuran file wajib diisi (> 0) pada field 'file_size'",
		})
		return
	}
	if req.FileSize > maxBytes {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprintf("Ukuran file (%d byte) melebihi batas maksimal (%d MB)", req.FileSize, limitMB),
		})
		return
	}

	// 4. Validasi Ekstensi, Kebijakan .apk Dinamis & MIME Berbahaya (anti eksekusi & Stored XSS pada origin R2)
	settings := h.effectiveUploadSettings(r.Context())
	ext := strings.ToLower(filepath.Ext(req.FileName))
	if isAPKExt(ext) && settings.BlockAPKUploads {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Pengiriman file installer (.apk) dinonaktifkan demi keamanan pengguna.",
			"code":  "apk_upload_blocked",
		})
		return
	}
	if isBlockedUploadExt(ext) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Tipe file yang dapat dieksekusi (.exe, .sh, .bat, .svg, script) dilarang demi keamanan sistem.",
		})
		return
	}

	req.MIMEType = strings.TrimSpace(req.MIMEType)
	if req.MIMEType == "" {
		req.MIMEType = "application/octet-stream"
	}
	allowAPK := !settings.BlockAPKUploads && isAPKExt(ext)
	if !isAllowedUploadMIMEWithAPK(req.MIMEType, allowAPK) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Tipe MIME tidak diizinkan untuk unggah media.",
		})
		return
	}

	// 4a. Kuota upload harian dinamis per user (24 jam terakhir) — hitung juga ukuran thumbnail video (MED-15)
	quotaBytes := req.FileSize
	if isVideo && req.ThumbSize > 0 {
		quotaBytes += req.ThumbSize
	}
	if claims, ok := auth.GetUserFromContext(r.Context()); ok && claims != nil && claims.UserID != "" {
		unlockQuota := h.lockUserQuota(claims.UserID)
		defer unlockQuota()
	}
	if !h.checkDailyUploadQuota(w, r, settings, quotaBytes) {
		return
	}

	if (purpose == uploadPurposeFeed || purpose == "official") &&
		(!feedImageExts[ext] || !strings.HasPrefix(strings.ToLower(req.MIMEType), "image/")) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Lampiran postingan hanya boleh berupa gambar (JPG, PNG, WebP, GIF, HEIC).",
		})
		return
	}

	if isAvatar && (!avatarImageExts[ext] || !isAllowedAvatarMIME(req.MIMEType)) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Foto avatar hanya boleh berupa gambar statis (JPG, PNG, WebP, HEIC).",
		})
		return
	}

	if isVideo && (!videoUploadExts[ext] || !strings.HasPrefix(strings.ToLower(req.MIMEType), "video/")) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Video hanya boleh berformat MP4, MOV, M4V, atau WebM.",
		})
		return
	}

	// 5. Mint signed upload URL dari storage provider (driver yang mendukung mengunci Content-Length)
	var (
		res *storage.SignedUploadResult
		err error
	)
	signer := h.storage
	if purpose == uploadPurposeFeed {
		if r.Header.Get("X-Feed-Privacy") != "1" {
			writeFeedError(w, 400, "Perbarui aplikasi untuk mengunggah foto Feed")
			return
		}
		r2, ok := h.storage.(*storage.R2Storage)
		if !ok || r2.PrivateFeed() == nil || h.tickets == nil {
			writeFeedError(w, 503, "Penyimpanan Feed belum tersedia")
			return
		}
		signer = r2.PrivateFeed()
	}
	if sized, ok := signer.(interface {
		CreateSignedUploadURLSized(ctx context.Context, filename, contentType string, size int64) (*storage.SignedUploadResult, error)
	}); ok {
		res, err = sized.CreateSignedUploadURLSized(r.Context(), req.FileName, req.MIMEType, req.FileSize)
	} else {
		res, err = signer.CreateSignedUploadURL(r.Context(), req.FileName, req.MIMEType)
	}
	if err != nil {
		if err == storage.ErrSignedUploadNotSupported {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "Direct signed upload tidak didukung oleh storage driver aktif (gunakan fallback /api/media/upload)",
				"code":  "NOT_SUPPORTED",
			})
			return
		}

		log.Print("[MediaHandler] Gagal membuat signed upload URL")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Gagal membuat signed upload URL",
		})
		return
	}

	// 5b. Video: terbitkan juga tiket thumbnail (URL turunan dari kunci video).
	var thumbSigned, thumbPublic string
	if isVideo {
		if ts, ok := h.storage.(interface {
			CreateSignedThumbnailURL(ctx context.Context, videoKey string, size int64) (*storage.SignedUploadResult, error)
		}); ok {
			thumb, terr := ts.CreateSignedThumbnailURL(r.Context(), res.ObjectKey, req.ThumbSize)
			if terr != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error": fmt.Sprintf("Thumbnail video tidak valid: ukuran wajib 1..%d byte (field 'thumb_size')", storage.MaxThumbnailBytes),
				})
				return
			}
			thumbSigned, thumbPublic = thumb.SignedURL, thumb.PublicURL
		}
	}

	ticketUser, tenantID := "", ""
	if claims, ok := auth.GetUserFromContext(r.Context()); ok && claims != nil {
		ticketUser, tenantID = claims.UserID, claims.TenantID
	}
	if t, ok := tenantshared.FromContext(r.Context()); ok {
		if purpose == uploadPurposeFeed && tenantID != "" && tenantID != t.TenantID() {
			writeFeedError(w, 403, "Akses ditolak")
			return
		}
		tenantID = t.TenantID()
	}
	if purpose == uploadPurposeFeed && (ticketUser == "" || !storage.ValidFeedHandle(res.PublicURL)) {
		writeFeedError(w, 503, "Tiket Feed tidak tersedia")
		return
	}
	if recorded := h.recordTicket(r.Context(), res.PublicURL, tenantID, ticketUser, purpose, quotaBytes); !recorded && purpose == uploadPurposeFeed {
		writeFeedError(w, 503, "Tiket Feed tidak tersedia")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(SignedUploadURLResponse{
		SignedURL: res.SignedURL,
		PublicURL: res.PublicURL,
		ObjectKey: res.ObjectKey,
		Token:     res.Token,

		ThumbSignedURL: thumbSigned,
		ThumbPublicURL: thumbPublic,
	})
}

// AcknowledgeDownload menangani laporan penerima bahwa file media telah berhasil diunduh ke penyimpanan lokal.
// Jika auto-delete aktif, file fisik di storage akan langsung dihapus untuk menghemat server disk.
func (h *MediaHandler) AcknowledgeDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req MediaAckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MessageID == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "message_id wajib diisi"})
		return
	}

	if h.msgStore == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": "acknowledged"})
		return
	}
	if h.userStore == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Layanan verifikasi akses tidak tersedia"})
		return
	}

	// Validasi Otorisasi (IDOR Prevention): Pastikan user pengirim ACK adalah anggota sah dari percakapan pesan ini
	claims, _ := auth.GetUserFromContext(r.Context())
	var targetMsg *store.StoredMessage
	if h.msgStore != nil {
		targetMsg, _ = h.msgStore.GetMessageByID(req.MessageID)
	}

	if claims != nil && claims.UserID != "" && h.userStore != nil {
		if targetMsg == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Pesan media tidak ditemukan"})
			return
		}
		if targetMsg.RoomID != "" {
			allowed, err := h.userStore.IsUserInConversation(targetMsg.RoomID, claims.UserID)
			if err != nil {
				// Gagal-tertutup: tanpa kepastian keanggotaan, ACK bisa memicu penghapusan media milik orang lain.
				log.Printf("[Security] Cek keanggotaan gagal untuk ACK media %s (user %s): %v", req.MessageID, claims.UserID, err)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "Tidak dapat memverifikasi akses, coba lagi"})
				return
			}
			if !allowed {
				log.Printf("[Security] Akses ditolak: User %s (%s) bukan anggota room %s untuk ACK media %s", claims.UserID, claims.Username, targetMsg.RoomID, req.MessageID)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "Akses ditolak: Anda bukan anggota percakapan media ini"})
				return
			}
		}
	}

	// Cegah pengirim melakukan self-ACK yang dapat menandai/menghapus media sebelum penerima mengunduh.
	if claims != nil && claims.UserID != "" && targetMsg != nil && targetMsg.FromID != "" && claims.UserID == targetMsg.FromID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":       "ignored_sender",
			"media_status": targetMsg.MediaStatus,
		})
		return
	}

	mediaURL, status, canDelete, err := h.msgStore.AcknowledgeMediaDownload(req.MessageID)
	if err != nil {
		log.Printf("[MediaHandler] Gagal memproses ACK download media (%s): %v", req.MessageID, err)
	}

	// Defense in Depth: Pastikan canDelete tidak pernah true jika room adalah grup atau subgrup/forum
	if targetMsg != nil && (strings.HasPrefix(targetMsg.RoomID, "grp_") || strings.HasPrefix(targetMsg.RoomID, "sub_")) {
		canDelete = false
	}

	// Jika file sudah siap dihapus dan auto-delete aktif, pastikan tidak dirujuk entitas lain sebelum hapus fisik
	if canDelete && h.autoDeleteOnDownload && mediaURL != "" && h.storage != nil {
		stillUsed := false
		if h.refChecker != nil {
			excludeID := req.MessageID
			if targetMsg != nil && targetMsg.ID != "" {
				excludeID = targetMsg.ID
			}
			used, refErr := h.refChecker.IsReferencedElsewhere(r.Context(), mediaURL, excludeID)
			if refErr != nil || used {
				stillUsed = true
			}
		}
		if !stillUsed {
			if delErr := h.storage.Delete(r.Context(), mediaURL); delErr != nil {
				log.Printf("⚠️ [MediaHandler] Gagal menghapus file fisik setelah download (%s): %v", mediaURL, delErr)
			} else {
				log.Printf("🗑️ [Store-and-Forward] File fisik berhasil dihapus dari storage setelah diunduh client: %s", mediaURL)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":       "acknowledged",
		"media_status": status,
	})
}

// classifyMediaType menentukan kategori media ('image', 'audio', 'video', 'document')
func classifyMediaType(mimeType string, ext string) string {
	lowerMIME := strings.ToLower(mimeType)
	lowerExt := strings.ToLower(ext)

	if strings.HasPrefix(lowerMIME, "image/") || lowerExt == ".jpg" || lowerExt == ".jpeg" || lowerExt == ".png" || lowerExt == ".webp" || lowerExt == ".gif" {
		return "image"
	}
	if strings.HasPrefix(lowerMIME, "audio/") || lowerExt == ".mp3" || lowerExt == ".wav" || lowerExt == ".ogg" || lowerExt == ".webm" || lowerExt == ".m4a" || lowerExt == ".aac" {
		return "audio"
	}
	if strings.HasPrefix(lowerMIME, "video/") || lowerExt == ".mp4" || lowerExt == ".webm" || lowerExt == ".mov" || lowerExt == ".avi" {
		return "video"
	}
	return "document"
}

// SetContactCapabilities advertises UI availability separately from irreversible enforcement.
func (h *MediaHandler) SetContactCapabilities(enforced, recovery bool) {
	h.contactPolicyEnforced = enforced
	h.followContactEnabled = enforced && !recovery
}
