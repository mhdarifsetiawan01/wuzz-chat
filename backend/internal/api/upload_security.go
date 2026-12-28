package api

import (
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
)

// allowedUploadExts: daftar putih ketat ekstensi aman untuk unggahan media & dokumen (menggantikan denylist).
// Ekstensi konten aktif browser/OS (.xht, .xhtm, .rdf, .xsl, .xslt, .mht, .mhtml, .svg, .svgz, .html, .xml,
// skrip, executable) otomatis ditolak untuk mencegah Stored XSS pada origin /uploads/ maupun R2.
// Ekstensi .apk diatur terpisah oleh sakelar dinamis block_apk_uploads.
var allowedUploadExts = map[string]bool{
	// Gambar (tanpa SVG)
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true,
	".gif": true, ".heic": true, ".heif": true, ".bmp": true, ".avif": true,
	// Video
	".mp4": true, ".mov": true, ".m4v": true, ".webm": true,
	".3gp": true, ".mkv": true, ".avi": true,
	// Audio / Voice Note
	".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".opus": true,
	".wav": true, ".amr": true, ".flac": true, ".3gpp": true,
	// Dokumen & Arsip Aman
	".pdf": true, ".txt": true, ".csv": true, ".md": true, ".json": true, ".rtf": true,
	".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
	".odt": true, ".ods": true, ".odp": true,
	".zip": true, ".rar": true, ".7z": true, ".gz": true, ".tar": true,
	".bin": true, "": true,
}

func isBlockedUploadExt(ext string) bool {
	ext = strings.ToLower(ext)
	if isAPKExt(ext) {
		return false // dikendalikan dinamis oleh settings.BlockAPKUploads
	}
	return !allowedUploadExts[ext]
}

// isAPKExt menandai file installer Android (.apk) yang dikendalikan sakelar dinamis block_apk_uploads (bawaan: blokir).
func isAPKExt(ext string) bool {
	return strings.EqualFold(ext, ".apk")
}

const androidAPKMIME = "application/vnd.android.package-archive"

// allowedUploadMIMEs: daftar putih tipe MIME aman untuk unggahan media & dokumen.
// Secara ketat memblokir tipe aktif browser (text/html, image/svg+xml, application/xhtml+xml, *xml, *javascript*, dll.)
// agar origin R2 tidak dapat dimanfaatkan untuk Stored XSS.
var allowedUploadMIMEs = map[string]bool{
	// Gambar (tanpa image/svg+xml)
	"image/jpeg": true, "image/jpg": true, "image/png": true, "image/webp": true,
	"image/gif": true, "image/heic": true, "image/heif": true, "image/bmp": true, "image/avif": true,
	// Video
	"video/mp4": true, "video/quicktime": true, "video/webm": true, "video/x-m4v": true,
	"video/3gpp": true, "video/x-matroska": true, "video/avi": true, "video/x-msvideo": true,
	// Audio / Voice Note
	"audio/mp4": true, "audio/m4a": true, "audio/x-m4a": true, "audio/aac": true,
	"audio/mpeg": true, "audio/mp3": true, "audio/ogg": true, "audio/webm": true,
	"audio/wav": true, "audio/x-wav": true, "audio/3gpp": true, "audio/amr": true, "audio/flac": true,
	// Dokumen & Arsip Aman
	"application/pdf": true, "text/plain": true, "text/csv": true, "text/markdown": true,
	"application/json": true, "application/rtf": true, "application/octet-stream": true,
	"application/zip": true, "application/x-zip-compressed": true,
	"application/x-rar-compressed": true, "application/vnd.rar": true,
	"application/x-7z-compressed": true, "application/gzip": true,
	"application/msword": true, "application/vnd.ms-excel": true, "application/vnd.ms-powerpoint": true,
}

func isAllowedUploadMIME(rawMIME string) bool {
	return isAllowedUploadMIMEWithAPK(rawMIME, false)
}

func isAllowedUploadMIMEWithAPK(rawMIME string, allowAPK bool) bool {
	if strings.ContainsAny(rawMIME, "\r\n") {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(rawMIME))
	if err != nil {
		return false
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if allowAPK && mediaType == androidAPKMIME {
		return true
	}
	if allowedUploadMIMEs[mediaType] {
		return true
	}
	if strings.HasPrefix(mediaType, "application/vnd.openxmlformats-officedocument.") ||
		strings.HasPrefix(mediaType, "application/vnd.oasis.opendocument.") {
		return true
	}
	return false
}

// feedImageExts: satu-satunya ekstensi yang boleh untuk lampiran feed (purpose=feed).
var feedImageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".heic": true, ".heif": true,
}

const uploadPurposeFeed = "feed"

// uploadPurposeVideo menandai unggahan video pesan: ekstensi/MIME video + batas ukuran khusus (MAX_VIDEO_UPLOAD_MB).
const uploadPurposeVideo = "video"

const uploadPurposeAvatar = "avatar"

// maxAvatarUploadMB membatasi ukuran unggahan foto avatar (profil/grup) maksimal 5 MB.
const maxAvatarUploadMB int64 = 5

// avatarImageExts: ekstensi gambar statis yang diizinkan untuk purpose=avatar (tanpa .gif/.svg).
var avatarImageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".heic": true, ".heif": true,
}

// avatarImageMIMEs: daftar putih ketat tipe MIME gambar statis untuk purpose=avatar (menolak image/gif, image/svg+xml, image/bmp, dll.).
var avatarImageMIMEs = map[string]bool{
	"image/jpeg": true, "image/jpg": true, "image/png": true, "image/webp": true,
	"image/heic": true, "image/heif": true,
}

func isAllowedAvatarMIME(rawMIME string) bool {
	if strings.ContainsAny(rawMIME, "\r\n") {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(rawMIME))
	if err != nil {
		return false
	}
	return avatarImageMIMEs[strings.ToLower(strings.TrimSpace(mediaType))]
}

// ValidateAvatarImageMagicBytes memastikan file avatar adalah gambar statis valid (ekstensi allowlist + magic bytes).
// GIF dan SVG ditolak; MIME header dari klien tidak dipercaya.
func ValidateAvatarImageMagicBytes(ext string, head []byte) bool {
	ext = strings.ToLower(ext)
	if !avatarImageExts[ext] {
		return false
	}
	if ext == ".heic" || ext == ".heif" {
		if len(head) < 12 || string(head[4:8]) != "ftyp" {
			return false
		}
		switch string(head[8:12]) {
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1", "heim", "heis", "avif", "avis":
			return true
		default:
			return false
		}
	}
	switch http.DetectContentType(head) {
	case "image/jpeg", "image/png", "image/webp":
		return true
	}
	return false
}

// videoUploadExts: ekstensi video yang boleh dikirim lewat chat.
var videoUploadExts = map[string]bool{".mp4": true, ".mov": true, ".m4v": true, ".webm": true}

// ValidateFeedImageMagicBytes mengekspor validasi gambar feed (ekstensi allowlist + magic bytes)
// agar dapat dipakai ulang oleh verifier pasca-upload R2 pada POST /api/feed.
func ValidateFeedImageMagicBytes(ext string, head []byte) bool {
	return validateFeedImage(ext, head)
}

// validateFeedImage memastikan file benar-benar gambar: ekstensi ada di allowlist DAN magic bytes cocok.
// head adalah awal file (maks 512 byte); MIME dari header klien sengaja diabaikan.
func validateFeedImage(ext string, head []byte) bool {
	ext = strings.ToLower(ext)
	if !feedImageExts[ext] {
		return false
	}
	if ext == ".heic" || ext == ".heif" {
		if len(head) < 12 || string(head[4:8]) != "ftyp" {
			return false
		}
		switch string(head[8:12]) {
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1", "heim", "heis", "avif", "avis":
			return true
		default:
			return false
		}
	}
	switch http.DetectContentType(head) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	}
	return false
}

// ValidateFeedVideoMagicBytes memvalidasi 512 byte pertama video pengumuman resmi (MP4/MOV/WebM).
func ValidateFeedVideoMagicBytes(ext string, head []byte) bool {
	ext = strings.ToLower(ext)
	switch ext {
	case ".mp4", ".mov":
		if len(head) < 12 || string(head[4:8]) != "ftyp" {
			return false
		}
		switch string(head[8:12]) {
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1", "heim", "heis", "avif", "avis":
			return false
		default:
			return true
		}
	case ".webm":
		return len(head) >= 4 && head[0] == 0x1A && head[1] == 0x45 && head[2] == 0xDF && head[3] == 0xA3
	default:
		return false
	}
}

// UserRateLimit membatasi request per user (fallback ke IP). Dipasang setelah RequireJWT.
func UserRateLimit(limiter *ratelimit.IPRateLimiter) func(http.Handler) http.Handler {
	return UserRateLimitMsg(limiter, "Terlalu banyak permintaan unggah, coba lagi sebentar lagi.", 60)
}

// UserRateLimitMsg sama seperti UserRateLimit dengan pesan 429 dan Retry-After (detik) khusus endpoint.
func UserRateLimitMsg(limiter *ratelimit.IPRateLimiter, message string, retryAfterSeconds int) func(http.Handler) http.Handler {
	body, _ := json.Marshal(map[string]string{"error": message})
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := ratelimit.GetClientIP(r)
			if claims, ok := auth.GetUserFromContext(r.Context()); ok && claims != nil && claims.UserID != "" {
				key = claims.UserID
			}
			if !limiter.Allow(key) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write(body)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// safeInlineMediaExts: hanya media pasif yang diizinkan tampil inline di /uploads/.
// Semua tipe lain dipaksa Content-Disposition: attachment.
var safeInlineMediaExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true,
	".gif": true, ".heic": true, ".heif": true, ".avif": true,
	".mp4": true, ".mov": true, ".m4v": true, ".webm": true,
	".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".wav": true, ".flac": true,
}

// UploadsSecurityHeaders menambahkan header pengaman tanpa syarat pada seluruh respons /uploads/.
// CSP sandbox + nosniff berlaku untuk semua file; selain media pasif dipaksa attachment.
func UploadsSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		if !safeInlineMediaExts[strings.ToLower(filepath.Ext(r.URL.Path))] {
			w.Header().Set("Content-Disposition", "attachment")
		}
		next.ServeHTTP(w, r)
	})
}

// uploadsFileSystem membungkus http.Dir agar direktori tidak pernah dilayani sebagai daftar isi.
// Tanpa ini http.FileServer menampilkan listing /uploads/ dan /uploads/<tenant>/, sehingga nama file
// acak (UUID) semua tenant bisa dienumerasi tanpa autentikasi.
type uploadsFileSystem struct {
	fs http.FileSystem
}

// NewUploadsFileSystem membuat http.FileSystem untuk /uploads/ yang hanya melayani file, bukan direktori.
func NewUploadsFileSystem(dir string) http.FileSystem {
	return uploadsFileSystem{fs: http.Dir(dir)}
}

func (u uploadsFileSystem) Open(name string) (http.File, error) {
	f, err := u.fs.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}
