package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type fakeR2HeadReader struct {
	owns bool
	head []byte
	err  error
}

func (f *fakeR2HeadReader) OwnsURL(rawURL string) bool {
	return f.owns
}

func (f *fakeR2HeadReader) ReadObjectHead(_ context.Context, _ string, _ int64) ([]byte, error) {
	return f.head, f.err
}

type fakeTicketLookup struct {
	owner *store.UploadTicketOwner
	err   error
}

func (f *fakeTicketLookup) GetTicketOwner(_ context.Context, _ string) (*store.UploadTicketOwner, error) {
	return f.owner, f.err
}

func TestR2GroupAvatarVerifier(t *testing.T) {
	validJPEG := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	validPNG := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}

	t.Run("allows empty and emoji without calling R2", func(t *testing.T) {
		v := &R2GroupAvatarVerifier{
			r2: &fakeR2HeadReader{owns: false, err: storage.ErrObjectNotFound},
		}
		if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "default", ""); err != nil {
			t.Fatalf("expected nil for empty, got %v", err)
		}
		if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "default", "emoji:🚀"); err != nil {
			t.Fatalf("expected nil for emoji, got %v", err)
		}
	})

	t.Run("rejects external non-R2 URL", func(t *testing.T) {
		v := &R2GroupAvatarVerifier{
			r2: &fakeR2HeadReader{owns: false, head: validJPEG},
		}
		if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "default", "https://evil.com/pixel.jpg"); err == nil {
			t.Fatal("expected error for external URL")
		}
	})

	t.Run("rejects ticket owned by another user", func(t *testing.T) {
		v := &R2GroupAvatarVerifier{
			r2:      &fakeR2HeadReader{owns: true, head: validJPEG},
			tickets: &fakeTicketLookup{owner: &store.UploadTicketOwner{UserID: "usr_victim", TenantID: "default", Purpose: "avatar"}},
		}
		if err := v.VerifyGroupAvatar(context.Background(), "usr_attacker", "default", "https://media.wuzzhub.id/a.jpg"); err == nil {
			t.Fatal("expected error for cross-user ticket")
		}
	})

	t.Run("rejects ticket from another tenant", func(t *testing.T) {
		v := &R2GroupAvatarVerifier{
			r2:      &fakeR2HeadReader{owns: true, head: validJPEG},
			tickets: &fakeTicketLookup{owner: &store.UploadTicketOwner{UserID: "usr_1", TenantID: "tenant_b", Purpose: "avatar"}},
		}
		if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "tenant_a", "https://media.wuzzhub.id/a.jpg"); err == nil {
			t.Fatal("expected error for cross-tenant ticket")
		}
	})

	t.Run("rejects non-avatar purpose and allows avatar or empty purpose", func(t *testing.T) {
		for _, badPurpose := range []string{"video", "feed"} {
			v := &R2GroupAvatarVerifier{
				r2:      &fakeR2HeadReader{owns: true, head: validJPEG},
				tickets: &fakeTicketLookup{owner: &store.UploadTicketOwner{UserID: "usr_1", TenantID: "default", Purpose: badPurpose}},
			}
			if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "default", "https://media.wuzzhub.id/a.jpg"); err == nil {
				t.Fatalf("expected error for purpose=%s", badPurpose)
			}
		}
		for _, goodPurpose := range []string{"avatar", ""} {
			v := &R2GroupAvatarVerifier{
				r2:      &fakeR2HeadReader{owns: true, head: validPNG},
				tickets: &fakeTicketLookup{owner: &store.UploadTicketOwner{UserID: "usr_1", TenantID: "default", Purpose: goodPurpose}},
			}
			if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "default", "https://media.wuzzhub.id/a.png"); err != nil {
				t.Fatalf("expected nil for purpose=%s, got %v", goodPurpose, err)
			}
		}
	})

	t.Run("rejects disguised magic bytes (HTML/GIF/SVG) on .jpg", func(t *testing.T) {
		for _, payload := range [][]byte{
			[]byte("<html><body>xss</body></html>"),
			[]byte("GIF89a\x01\x00\x01\x00\x80\x00\x00"),
			[]byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"),
		} {
			v := &R2GroupAvatarVerifier{
				r2: &fakeR2HeadReader{owns: true, head: payload},
			}
			if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "default", "https://media.wuzzhub.id/a.jpg"); err == nil {
				t.Fatalf("expected error for disguised payload %q", string(payload))
			}
		}
	})

	t.Run("rejects query string, fragment, double slash or trailing slash bypass", func(t *testing.T) {
		v := &R2GroupAvatarVerifier{
			r2:      &fakeR2HeadReader{owns: true, head: validJPEG},
			tickets: &fakeTicketLookup{owner: nil}, // mensimulasikan lookup miss akibat URL dimodifikasi
		}
		for _, tampered := range []string{
			"https://media.wuzzhub.id/victim.jpg?x=1",
			"https://media.wuzzhub.id/victim.jpg#frag",
			"https://media.wuzzhub.id//victim.jpg",
			"https://media.wuzzhub.id/victim.jpg/",
		} {
			if err := v.VerifyGroupAvatar(context.Background(), "usr_attacker", "default", tampered); err == nil {
				t.Fatalf("expected error for tampered URL %q", tampered)
			}
		}
	})

	t.Run("rejects missing object in R2", func(t *testing.T) {
		v := &R2GroupAvatarVerifier{
			r2: &fakeR2HeadReader{owns: true, err: storage.ErrObjectNotFound},
		}
		if err := v.VerifyGroupAvatar(context.Background(), "usr_1", "default", "https://media.wuzzhub.id/missing.jpg"); err == nil {
			t.Fatal("expected error for ErrObjectNotFound")
		}
	})
}

func TestMediaHandler_PurposeAvatarValidation(t *testing.T) {
	mh := NewMediaHandler(&fakeSignedStorage{}, nil)
	mh.SetEnabled(true)

	runReq := func(body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/media/signed-upload-url?purpose=avatar", bytes.NewReader(raw))
		ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.UserClaims{
			UserID:     "usr_1",
			Username:   "user1",
			SystemRole: "user",
		})
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		mh.CreateSignedUploadURL(rec, req)
		return rec
	}

	t.Run("rejects gif, svg, pdf and >5MB", func(t *testing.T) {
		cases := []map[string]any{
			{"file_name": "anim.gif", "mime_type": "image/gif", "file_size": 1024},
			{"file_name": "disguised.jpg", "mime_type": "image/gif", "file_size": 1024},
			{"file_name": "disguised.jpg", "mime_type": "image/bmp", "file_size": 1024},
			{"file_name": "icon.svg", "mime_type": "image/svg+xml", "file_size": 1024},
			{"file_name": "doc.pdf", "mime_type": "application/pdf", "file_size": 1024},
			{"file_name": "huge.jpg", "mime_type": "image/jpeg", "file_size": 6 * 1024 * 1024},
		}
		for _, c := range cases {
			rec := runReq(c)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for %v, got %d (%s)", c["file_name"], rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("accepts valid 100KB jpg", func(t *testing.T) {
		rec := runReq(map[string]any{"file_name": "avatar.jpg", "mime_type": "image/jpeg", "file_size": 100 * 1024})
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for valid avatar request, got %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "signed_url") {
			t.Fatalf("expected signed_url in response, got %s", rec.Body.String())
		}
	})
}
