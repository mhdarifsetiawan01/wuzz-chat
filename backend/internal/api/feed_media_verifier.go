package api

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/storage"
)

// R2FeedMediaVerifier memverifikasi magic bytes berkas lampiran feed yang tersimpan di Cloudflare R2.
// URL di luar bucket R2 (mis. tautan eksternal/storage lama) tetap lolos pemeriksaan ini dan ditangani oleh validator URL.
type R2FeedMediaVerifier struct {
	r2 *storage.R2Storage
}

// NewR2FeedMediaVerifier membuat verifier pasca-upload R2 untuk FeedService.
func NewR2FeedMediaVerifier(r2 *storage.R2Storage) *R2FeedMediaVerifier {
	return &R2FeedMediaVerifier{r2: r2}
}

// VerifyFeedImage membaca 512 byte pertama objek R2 via Range GET dan memvalidasi kecocokan ekstensi & magic bytes gambar.
func (v *R2FeedMediaVerifier) VerifyFeedImage(ctx context.Context, mediaURL string) (bool, error) {
	if v == nil || v.r2 == nil || !v.r2.OwnsURL(mediaURL) {
		return true, nil
	}
	u, err := url.Parse(mediaURL)
	if err != nil {
		return false, nil
	}
	ext := strings.ToLower(filepath.Ext(u.Path))
	head, err := v.r2.ReadObjectHead(ctx, mediaURL, 512)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			return false, nil
		}
		return false, err
	}
	return ValidateFeedImageMagicBytes(ext, head), nil
}
