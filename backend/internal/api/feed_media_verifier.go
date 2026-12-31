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
// Saat R2 aktif, URL eksternal di luar bucket R2 ditolak (fail-closed, LOW-07).
type R2FeedMediaVerifier struct {
	r2 *storage.R2Storage
}

// NewR2FeedMediaVerifier membuat verifier pasca-upload R2 untuk FeedService.
func NewR2FeedMediaVerifier(r2 *storage.R2Storage) *R2FeedMediaVerifier {
	return &R2FeedMediaVerifier{r2: r2}
}

// VerifyFeedImage membaca 512 byte pertama objek R2 via Range GET dan memvalidasi kecocokan ekstensi & magic bytes gambar.
func (v *R2FeedMediaVerifier) VerifyFeedImage(ctx context.Context, mediaURL string) (bool, error) {
	if v == nil || v.r2 == nil {
		return true, nil
	}
	if v.r2.PrivateFeed().IsFeedObject(mediaURL) {
		return NewR2FeedMediaVerifier(v.r2.PrivateFeed()).VerifyFeedImage(ctx, mediaURL)
	}
	if _, ok := v.r2.KeyFromURL(mediaURL); !ok {
		return false, nil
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

// VerifyFeedVideo membaca 512 byte pertama objek R2 via Range GET dan memvalidasi magic bytes video MP4/MOV/WebM.
func (v *R2FeedMediaVerifier) VerifyFeedVideo(ctx context.Context, mediaURL string) (bool, error) {
	if v == nil || v.r2 == nil {
		return true, nil
	}
	if _, ok := v.r2.KeyFromURL(mediaURL); !ok {
		return false, nil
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
	return ValidateFeedVideoMagicBytes(ext, head), nil
}
