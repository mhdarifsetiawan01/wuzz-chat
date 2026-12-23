package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type fakeSignedStorage struct{}

func (f *fakeSignedStorage) Upload(context.Context, io.Reader, string, string) (string, error) {
	return "https://media.test/uploaded.bin", nil
}
func (f *fakeSignedStorage) Delete(context.Context, string) error { return nil }
func (f *fakeSignedStorage) DriverName() string                   { return "fake" }
func (f *fakeSignedStorage) CreateSignedUploadURL(context.Context, string, string) (*storage.SignedUploadResult, error) {
	return &storage.SignedUploadResult{
		SignedURL: "https://storage.test/put",
		PublicURL: "https://media.test/obj.bin",
		ObjectKey: "obj.bin",
	}, nil
}

type fakeUploadSettingsProvider struct {
	settings store.UploadSettings
}

func (f *fakeUploadSettingsProvider) Get(context.Context) (*store.UploadSettings, error) {
	s := f.settings
	return &s, nil
}

type fakeQuotaReader struct {
	count int
	bytes int64
}

func (f *fakeQuotaReader) GetUserUsageSince(context.Context, string, time.Time) (int, int64, error) {
	return f.count, f.bytes, nil
}

func TestMediaHandler_APKPolicyAndDailyQuota(t *testing.T) {
	h := NewMediaHandler(&fakeSignedStorage{}, nil)
	settings := &fakeUploadSettingsProvider{settings: store.DefaultUploadSettings()}
	quota := &fakeQuotaReader{}
	h.SetUploadSettings(settings)
	h.SetUploadQuotaStore(quota)

	doSigned := func(fileName, mimeType string, fileSize int64, role string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(SignedUploadURLRequest{
			FileName: fileName,
			MIMEType: mimeType,
			FileSize: fileSize,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/media/signed-upload-url", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.UserClaims{
			UserID:     "u1",
			Username:   "user1",
			SystemRole: role,
		}))
		rec := httptest.NewRecorder()
		h.CreateSignedUploadURL(rec, req)
		return rec
	}

	// 1. Default 1A: .apk diblokir meski pakai application/octet-stream
	if rec := doSigned("app.apk", "application/octet-stream", 1024, "user"); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for .apk octet-stream when blocked, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := doSigned("app.apk", "application/vnd.android.package-archive", 1024, "user"); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for .apk official mime when blocked, got %d", rec.Code)
	}

	// 2. Jika admin mematikan block_apk_uploads -> .apk diizinkan
	settings.settings.BlockAPKUploads = false
	if rec := doSigned("app.apk", "application/vnd.android.package-archive", 1024, "user"); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for .apk when block disabled, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Kuota jumlah file terlampaui -> 429
	quota.count = 100
	if rec := doSigned("photo.jpg", "image/jpeg", 1024, "user"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when daily file count exceeded, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. wuzz_admin dikecualikan saat exempt_admin=true
	if rec := doSigned("photo.jpg", "image/jpeg", 1024, "wuzz_admin"); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for exempt wuzz_admin, got %d", rec.Code)
	}

	// 5. Kuota volume MB terlampaui -> 429
	quota.count = 5
	quota.bytes = 250 * 1024 * 1024
	if rec := doSigned("big.jpg", "image/jpeg", 1024, "user"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when daily bytes exceeded, got %d", rec.Code)
	}

	// 6. Jika admin menonaktifkan kuota harian -> lolos
	settings.settings.DailyQuotaEnabled = false
	if rec := doSigned("big.jpg", "image/jpeg", 1024, "user"); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 when daily quota disabled, got %d", rec.Code)
	}
}
