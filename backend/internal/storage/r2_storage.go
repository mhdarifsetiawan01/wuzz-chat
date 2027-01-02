package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/google/uuid"
)

// ErrRelayUploadDisabled dikembalikan saat unggah lewat VPS diminta pada driver yang mewajibkan direct upload.
var ErrRelayUploadDisabled = errors.New("unggah lewat server dinonaktifkan: gunakan direct signed upload")

// ErrObjectNotFound dikembalikan saat objek yang diminta tidak ditemukan di bucket R2 (HTTP 404).
var ErrObjectNotFound = errors.New("objek tidak ditemukan di bucket R2")

// r2SignedUploadTTL adalah masa berlaku URL unggah presigned.
const r2SignedUploadTTL = 10 * time.Minute

// R2Config adalah konfigurasi Cloudflare R2 (API kompatibel S3).
type R2Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	FeedBucket      string
	PublicBaseURL   string // basis URL publik bucket, mis. https://media.contoh.id (tanpa garis miring akhir)
	Endpoint        string // opsional; bawaan https://<AccountID>.r2.cloudflarestorage.com (dipakai tes)
}

// R2Storage mengimplementasikan MediaStorage untuk Cloudflare R2. Unggah SELALU langsung dari klien lewat URL presigned;
// server tidak pernah menjadi perantara berkas (tidak ada fallback VPS).
type R2Storage struct {
	privateFeed   *R2Storage
	host          string
	scheme        string
	bucket        string
	accessKeyID   string
	secretKey     string
	publicBaseURL string
	httpClient    *http.Client
	now           func() time.Time
	legacy        MediaStorage // opsional: penghapus URL lama (mis. Supabase) selama masa transisi
}

// NewR2Storage memvalidasi konfigurasi dan membuat driver. Konfigurasi tidak lengkap = galat (fail-closed).
func NewR2Storage(cfg R2Config) (*R2Storage, error) {
	var missing []string
	if cfg.AccessKeyID == "" {
		missing = append(missing, "R2_ACCESS_KEY_ID")
	}
	if cfg.SecretAccessKey == "" {
		missing = append(missing, "R2_SECRET_ACCESS_KEY")
	}
	if cfg.Bucket == "" {
		missing = append(missing, "R2_BUCKET")
	}
	if cfg.PublicBaseURL == "" {
		missing = append(missing, "R2_PUBLIC_BASE_URL")
	}
	endpoint := strings.TrimRight(cfg.Endpoint, "/")
	if endpoint == "" {
		if cfg.AccountID == "" {
			missing = append(missing, "R2_ACCOUNT_ID")
		} else {
			endpoint = "https://" + cfg.AccountID + ".r2.cloudflarestorage.com"
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("konfigurasi R2 tidak lengkap, wajib diisi: %s", strings.Join(missing, ", "))
	}

	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("endpoint R2 tidak valid: %q", endpoint)
	}
	base := strings.TrimRight(cfg.PublicBaseURL, "/")
	if pu, err := url.Parse(base); err != nil || pu.Host == "" || (pu.Scheme != "https" && pu.Scheme != "http") {
		return nil, fmt.Errorf("R2_PUBLIC_BASE_URL tidak valid: %q", cfg.PublicBaseURL)
	}

	s := &R2Storage{
		host:          u.Host,
		scheme:        u.Scheme,
		bucket:        cfg.Bucket,
		accessKeyID:   cfg.AccessKeyID,
		secretKey:     cfg.SecretAccessKey,
		publicBaseURL: base,
		httpClient:    &http.Client{Timeout: 30 * time.Second},
		now:           time.Now,
	}
	if cfg.FeedBucket != "" {
		if cfg.FeedBucket == cfg.Bucket || strings.ContainsAny(cfg.FeedBucket, "/\\?# ") || base == privateFeedOrigin {
			return nil, errors.New("R2_FEED_BUCKET harus bucket privat terpisah")
		}
		private := *s
		private.bucket = cfg.FeedBucket
		private.publicBaseURL = privateFeedOrigin
		private.httpClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		s.privateFeed = &private
	}
	return s, nil
}

// SetLegacyDeleter mendaftarkan driver lama untuk menghapus berkas yang URL-nya bukan milik R2.
func (s *R2Storage) SetLegacyDeleter(legacy MediaStorage) { s.legacy = legacy }

// Upload tidak didukung: berkas pengguna harus diunggah langsung ke R2.
func (s *R2Storage) Upload(ctx context.Context, file io.Reader, filename string, contentType string) (string, error) {
	return "", ErrRelayUploadDisabled
}

// PutImmutablePublicObject mengunggah aset statis kecil milik sistem (mis. stiker resmi admin maks 512 KB)
// langsung dari server ke bucket publik R2 dengan Cache-Control immutable agar hemat biaya Class B R2.
func (s *R2Storage) PutImmutablePublicObject(ctx context.Context, objectKey string, data []byte, contentType string) (string, error) {
	key := strings.Trim(strings.TrimSpace(objectKey), "/")
	if key == "" || strings.Contains(key, "..") || strings.ContainsAny(key, "\\?# \t\r\n") {
		return "", errors.New("object key R2 tidak valid")
	}
	if len(data) == 0 {
		return "", errors.New("isi berkas kosong")
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	const immutableCacheControl = "public, max-age=31536000, immutable"
	signed := presignURL(presignParams{
		Method:      http.MethodPut,
		Host:        s.host,
		Path:        "/" + s.bucket + "/" + key,
		Region:      "auto",
		AccessKeyID: s.accessKeyID,
		SecretKey:   s.secretKey,
		Now:         s.now(),
		Expires:     time.Minute,
		Headers: map[string]string{
			"cache-control":  immutableCacheControl,
			"content-length": strconv.FormatInt(int64(len(data)), 10),
			"content-type":   contentType,
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.scheme+"://"+s.host+signed, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("gagal membuat request upload R2: %w", err)
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Cache-Control", immutableCacheControl)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", errors.New("gagal menghubungi R2 untuk mengunggah objek")
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("R2 menolak unggahan objek (status %d)", resp.StatusCode)
	}
	return s.publicBaseURL + "/" + key, nil
}

// RelayUploadDisabled memberi tahu handler agar menolak /api/media/upload sebelum membaca body.
func (s *R2Storage) RelayUploadDisabled() bool { return true }

// CreateSignedUploadURL membuat tiket tanpa penguncian ukuran (dipertahankan untuk antarmuka MediaStorage).
func (s *R2Storage) CreateSignedUploadURL(ctx context.Context, filename string, contentType string) (*SignedUploadResult, error) {
	return s.CreateSignedUploadURLSized(ctx, filename, contentType, 0)
}

// CreateSignedUploadURLSized membuat URL PUT presigned dengan Content-Length yang selalu dikunci di tanda tangan SigV4.
// Ukuran <= 0 ditolak (fail-closed) untuk menutup celah bypass kuota 5 GB pada R2.
func (s *R2Storage) CreateSignedUploadURLSized(ctx context.Context, filename string, contentType string, size int64) (*SignedUploadResult, error) {
	if size <= 0 {
		return nil, fmt.Errorf("ukuran file wajib > 0 byte untuk signed upload R2")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" || len(ext) > 10 {
		ext = ".bin"
	}
	key := uuid.New().String() + ext
	if t, ok := tenantshared.FromContext(ctx); ok && t.TenantID() != "" && t.TenantID() != "default" {
		key = t.TenantID() + "/" + key
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	// Video hidup di bawah awalan sendiri supaya aturan lifecycle R2 (jaring pengaman berkas yatim) bisa dibatasi ke
	// "video/" tanpa menyentuh foto profil dan media Feed yang disimpan selama akun aktif.
	// Cek ekstensi video juga agar pengirim tidak bisa membypass prefix "video/" dengan MIME application/octet-stream.
	// Khusus .webm dengan audio/* (voice note web) tidak diarahkan ke prefix video/.
	lowerCT := strings.ToLower(contentType)
	if strings.HasPrefix(lowerCT, "video/") ||
		ext == ".mp4" || ext == ".mov" || ext == ".m4v" ||
		(ext == ".webm" && !strings.HasPrefix(lowerCT, "audio/")) {
		key = VideoKeyPrefix + key
	}

	headers := map[string]string{
		"content-type":   contentType,
		"content-length": strconv.FormatInt(size, 10),
	}
	signed := presignURL(presignParams{
		Method:      http.MethodPut,
		Host:        s.host,
		Path:        "/" + s.bucket + "/" + key,
		Region:      "auto",
		AccessKeyID: s.accessKeyID,
		SecretKey:   s.secretKey,
		Now:         s.now(),
		Expires:     r2SignedUploadTTL,
		Headers:     headers,
	})
	return &SignedUploadResult{
		SignedURL: s.scheme + "://" + s.host + signed,
		PublicURL: s.publicBaseURL + "/" + key,
		ObjectKey: key,
	}, nil
}

// CreateSignedThumbnailURL membuat URL PUT presigned untuk thumbnail JPEG sebuah video. Kuncinya diturunkan dari
// kunci video (lihat ThumbnailKey); Content-Length ikut ditandatangani sehingga ukurannya terkunci.
func (s *R2Storage) CreateSignedThumbnailURL(ctx context.Context, videoKey string, size int64) (*SignedUploadResult, error) {
	if size <= 0 || size > MaxThumbnailBytes {
		return nil, fmt.Errorf("ukuran thumbnail harus 1..%d byte", MaxThumbnailBytes)
	}
	key := ThumbnailKey(videoKey)
	signed := presignURL(presignParams{
		Method:      http.MethodPut,
		Host:        s.host,
		Path:        "/" + s.bucket + "/" + key,
		Region:      "auto",
		AccessKeyID: s.accessKeyID,
		SecretKey:   s.secretKey,
		Now:         s.now(),
		Expires:     r2SignedUploadTTL,
		Headers: map[string]string{
			"content-type":   "image/jpeg",
			"content-length": strconv.FormatInt(size, 10),
		},
	})
	return &SignedUploadResult{
		SignedURL: s.scheme + "://" + s.host + signed,
		PublicURL: s.publicBaseURL + "/" + key,
		ObjectKey: key,
	}, nil
}

// keyFromURL mengembalikan kunci objek bila URL milik bucket R2 ini.
func (s *R2Storage) keyFromURL(fileURL string) (string, bool) {
	prefix := s.publicBaseURL + "/"
	if strings.HasPrefix(fileURL, prefix) {
		key := strings.TrimPrefix(fileURL, prefix)
		if i := strings.IndexAny(key, "?#"); i >= 0 {
			key = key[:i]
		}
		if key = strings.Trim(key, "/"); key != "" && !strings.Contains(key, "..") {
			return key, true
		}
	}
	return "", false
}

// OwnsURL melaporkan apakah URL menunjuk objek di bucket R2 ini (awalan R2_PUBLIC_BASE_URL). URL asing, termasuk media
// lama Supabase, dianggap bukan milik sehingga tidak pernah dihapus lewat jalur pelepasan otomatis.
func (s *R2Storage) OwnsURL(fileURL string) bool {
	_, ok := s.keyFromURL(fileURL)
	return ok || s.privateFeed.IsFeedObject(fileURL)
}

// ReadObjectHead membaca byte awal objek R2 (maks maxBytes, biasanya 512 byte untuk sniff magic bytes)
// memakai presigned GET S3 + header Range agar tidak bergantung cache CDN dan hemat egress.
func (s *R2Storage) ReadObjectHead(ctx context.Context, fileURL string, maxBytes int64) ([]byte, error) {
	key, ok := s.keyFromURL(fileURL)
	if !ok {
		return nil, fmt.Errorf("URL bukan milik bucket R2: %q", fileURL)
	}
	if maxBytes <= 0 {
		maxBytes = 512
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	signed := presignURL(presignParams{
		Method:      http.MethodGet,
		Host:        s.host,
		Path:        "/" + s.bucket + "/" + key,
		Region:      "auto",
		AccessKeyID: s.accessKeyID,
		SecretKey:   s.secretKey,
		Now:         s.now(),
		Expires:     time.Minute,
	})
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, s.scheme+"://"+s.host+signed, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat request verifikasi R2: %w", err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", maxBytes-1))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, errors.New("gagal menghubungi R2 untuk verifikasi objek")
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrObjectNotFound
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return nil, fmt.Errorf("R2 mengembalikan status tidak terduga (%d) saat verifikasi objek", resp.StatusCode)
	}
	head, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca header objek R2: %w", err)
	}
	return head, nil
}

// Delete menghapus objek R2 (404 dianggap sukses). URL yang bukan milik R2 diteruskan ke driver lama bila ada.
func (s *R2Storage) Delete(ctx context.Context, fileKey string) error {
	if s.privateFeed.IsFeedObject(fileKey) {
		return s.privateFeed.Delete(ctx, fileKey)
	}
	key, ok := s.keyFromURL(fileKey)
	if !ok {
		if s.legacy != nil {
			return s.legacy.Delete(ctx, fileKey)
		}
		return errors.New("URL bukan milik bucket R2")
	}

	signed := presignURL(presignParams{
		Method:      http.MethodDelete,
		Host:        s.host,
		Path:        "/" + s.bucket + "/" + key,
		Region:      "auto",
		AccessKeyID: s.accessKeyID,
		SecretKey:   s.secretKey,
		Now:         s.now(),
		Expires:     time.Minute,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.scheme+"://"+s.host+signed, nil)
	if err != nil {
		return errors.New("gagal membuat request hapus R2")
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return &r2DeleteError{cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return &r2DeleteError{status: resp.StatusCode}
}

type r2DeleteError struct {
	status int
	cause  error
}

func (e *r2DeleteError) Error() string {
	if e.status == 0 {
		return "gagal menghubungi R2 untuk menghapus objek"
	}
	return fmt.Sprintf("R2 gagal menghapus objek (status %d)", e.status)
}

func (e *r2DeleteError) Unwrap() error { return e.cause }

// DriverName mengembalikan identifier driver.
func (s *R2Storage) DriverName() string { return "r2" }

var _ MediaStorage = (*R2Storage)(nil)
