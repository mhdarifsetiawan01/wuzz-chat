package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func testR2Config() R2Config {
	return R2Config{
		AccountID: "acc", AccessKeyID: "AK", SecretAccessKey: "SK",
		Bucket: "bkt", PublicBaseURL: "https://media.contoh.id/",
	}
}

func TestNewR2Storage_FailClosedOnMissingConfig(t *testing.T) {
	for _, mutate := range []func(*R2Config){
		func(c *R2Config) { c.AccessKeyID = "" },
		func(c *R2Config) { c.SecretAccessKey = "" },
		func(c *R2Config) { c.Bucket = "" },
		func(c *R2Config) { c.PublicBaseURL = "" },
		func(c *R2Config) { c.AccountID = "" },
		func(c *R2Config) { c.PublicBaseURL = "bukan-url" },
	} {
		cfg := testR2Config()
		mutate(&cfg)
		if _, err := NewR2Storage(cfg); err == nil {
			t.Fatalf("konfigurasi %+v seharusnya ditolak", cfg)
		}
	}
}

func TestNewMediaStorageFromEnv_R2MissingConfigDoesNotFallBack(t *testing.T) {
	t.Setenv("STORAGE_DRIVER", "r2")
	for _, k := range []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET", "R2_PUBLIC_BASE_URL", "R2_ENDPOINT"} {
		t.Setenv(k, "")
	}
	ms, err := NewMediaStorageFromEnv()
	if err == nil || ms != nil {
		t.Fatalf("driver r2 tanpa konfigurasi harus galat, dapat storage=%v err=%v", ms, err)
	}
}

func TestR2Storage_RelayUploadDisabled(t *testing.T) {
	s, _ := NewR2Storage(testR2Config())
	if !s.RelayUploadDisabled() {
		t.Fatal("RelayUploadDisabled harus true")
	}
	if _, err := s.Upload(context.Background(), strings.NewReader("x"), "a.mp4", "video/mp4"); !errors.Is(err, ErrRelayUploadDisabled) {
		t.Fatalf("Upload harus ErrRelayUploadDisabled, dapat %v", err)
	}
}

func TestR2Storage_SignedUploadURL(t *testing.T) {
	s, _ := NewR2Storage(testR2Config())
	res, err := s.CreateSignedUploadURLSized(context.Background(), "Klip.MP4", "video/mp4", 12345)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.SignedURL, "https://acc.r2.cloudflarestorage.com/bkt/") || !strings.HasSuffix(res.ObjectKey, ".mp4") {
		t.Fatalf("URL/kunci tidak sesuai: %s | %s", res.SignedURL, res.ObjectKey)
	}
	if res.PublicURL != "https://media.contoh.id/"+res.ObjectKey {
		t.Fatalf("public URL salah: %s", res.PublicURL)
	}
	u, err := url.Parse(res.SignedURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("X-Amz-SignedHeaders") != "content-length;content-type;host" || q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Expires") != "600" {
		t.Fatalf("query presign tidak sesuai: %v", q)
	}

	// Tanpa ukuran (size <= 0): wajib ditolak fail-closed (cegah bypass kuota 5 GB R2).
	if _, err := s.CreateSignedUploadURL(context.Background(), "a.jpg", "image/jpeg"); err == nil {
		t.Fatalf("expected CreateSignedUploadURL (size=0) to fail-closed")
	}
	if _, err := s.CreateSignedUploadURLSized(context.Background(), "a.jpg", "image/jpeg", -10); err == nil {
		t.Fatalf("expected negative size to fail-closed")
	}
	// Ekstensi video dengan MIME application/octet-stream tetap wajib masuk prefix video/.
	resOctetVid, err := s.CreateSignedUploadURLSized(context.Background(), "stealth.mp4", "application/octet-stream", 500)
	if err != nil {
		t.Fatalf("unexpected error for mp4 octet-stream: %v", err)
	}
	if !strings.HasPrefix(resOctetVid.ObjectKey, VideoKeyPrefix) {
		t.Fatalf("expected video prefix for .mp4 octet-stream, got %s", resOctetVid.ObjectKey)
	}
	// Voice note .webm dengan audio/webm tidak diarahkan ke prefix video/.
	resVoiceWebm, err := s.CreateSignedUploadURLSized(context.Background(), "voice.webm", "audio/webm", 500)
	if err != nil {
		t.Fatalf("unexpected error for audio/webm: %v", err)
	}
	if strings.HasPrefix(resVoiceWebm.ObjectKey, VideoKeyPrefix) {
		t.Fatalf("audio/webm should not get video prefix, got %s", resVoiceWebm.ObjectKey)
	}
}

func TestR2Storage_Delete(t *testing.T) {
	var gotMethod, gotPath, gotSig string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotSig = r.Method, r.URL.Path, r.URL.Query().Get("X-Amz-Signature")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cfg := testR2Config()
	cfg.Endpoint = srv.URL
	s, err := NewR2Storage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(context.Background(), "https://media.contoh.id/t1/abc.mp4"); err != nil {
		t.Fatalf("Delete gagal: %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/bkt/t1/abc.mp4" || gotSig == "" {
		t.Fatalf("request hapus tidak sesuai: %s %s sig=%q", gotMethod, gotPath, gotSig)
	}

	// Kunci berbahaya ditolak, URL asing tanpa driver lama = galat.
	if err := s.Delete(context.Background(), "https://media.contoh.id/../x"); err == nil {
		t.Fatal("path traversal harus ditolak")
	}
	if err := s.Delete(context.Background(), "https://proj.supabase.co/storage/v1/object/public/b/x.jpg"); err == nil {
		t.Fatal("URL asing tanpa legacy harus galat")
	}
}

type fakeLegacy struct{ deleted []string }

func (f *fakeLegacy) Upload(context.Context, io.Reader, string, string) (string, error) {
	return "", nil
}
func (f *fakeLegacy) CreateSignedUploadURL(context.Context, string, string) (*SignedUploadResult, error) {
	return nil, ErrSignedUploadNotSupported
}
func (f *fakeLegacy) Delete(_ context.Context, k string) error {
	f.deleted = append(f.deleted, k)
	return nil
}
func (f *fakeLegacy) DriverName() string { return "fake" }

func TestR2Storage_DeleteDelegatesForeignURLToLegacy(t *testing.T) {
	s, _ := NewR2Storage(testR2Config())
	legacy := &fakeLegacy{}
	s.SetLegacyDeleter(legacy)
	const old = "https://proj.supabase.co/storage/v1/object/public/b/x.jpg"
	if err := s.Delete(context.Background(), old); err != nil {
		t.Fatal(err)
	}
	if len(legacy.deleted) != 1 || legacy.deleted[0] != old {
		t.Fatalf("legacy tidak dipanggil: %v", legacy.deleted)
	}
}

func TestR2Storage_VideoKeysUseVideoPrefix(t *testing.T) {
	s, _ := NewR2Storage(testR2Config())

	v, _ := s.CreateSignedUploadURLSized(context.Background(), "klip.mp4", "video/mp4", 1000)
	if !strings.HasPrefix(v.ObjectKey, VideoKeyPrefix) || !strings.HasSuffix(v.ObjectKey, ".mp4") {
		t.Fatalf("kunci video harus berawalan %q: %s", VideoKeyPrefix, v.ObjectKey)
	}
	if v.PublicURL != "https://media.contoh.id/"+v.ObjectKey {
		t.Fatalf("public URL salah: %s", v.PublicURL)
	}
	thumb, _ := s.CreateSignedThumbnailURL(context.Background(), v.ObjectKey, 2048)
	if !strings.HasPrefix(thumb.ObjectKey, VideoKeyPrefix) || !strings.HasSuffix(thumb.ObjectKey, ".thumb.jpg") {
		t.Fatalf("thumbnail harus mewarisi awalan video: %s", thumb.ObjectKey)
	}

	// Foto, audio, dan dokumen (termasuk avatar/Feed yang disimpan selama akun aktif) TIDAK boleh berawalan video/.
	for _, c := range []struct{ name, mime string }{{"a.jpg", "image/jpeg"}, {"v.m4a", "audio/mp4"}, {"d.pdf", "application/pdf"}} {
		r, _ := s.CreateSignedUploadURLSized(context.Background(), c.name, c.mime, 100)
		if strings.HasPrefix(r.ObjectKey, VideoKeyPrefix) {
			t.Errorf("%s (%s) tidak boleh berawalan %q: %s", c.name, c.mime, VideoKeyPrefix, r.ObjectKey)
		}
	}
}

func TestR2Storage_OwnsURL(t *testing.T) {
	s, _ := NewR2Storage(testR2Config())
	for url, want := range map[string]bool{
		"https://media.contoh.id/abc.jpg":                                   true,
		"https://media.contoh.id/video/abc.mp4":                             true,
		"https://media.contoh.id/../etc/passwd":                             false,
		"https://media.contoh.id/":                                          false,
		"https://asing.id/abc.jpg":                                          false,
		"https://xyz.supabase.co/storage/v1/object/public/chat-media/a.jpg": false,
		"/uploads/a.jpg":                                                    false,
		"":                                                                  false,
	} {
		if got := s.OwnsURL(url); got != want {
			t.Errorf("OwnsURL(%q) = %v, want %v", url, got, want)
		}
	}
}
