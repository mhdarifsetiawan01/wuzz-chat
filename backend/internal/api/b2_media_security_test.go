package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestMediaHandler_SignedUpload_RejectsZeroSizeAndXSS(t *testing.T) {
	mock := &mockSupabaseStorage{signedResult: &storage.SignedUploadResult{
		SignedURL: "https://s/signed", PublicURL: "https://m.id/uuid.jpg", ObjectKey: "uuid.jpg",
	}}
	h := NewMediaHandler(mock, nil)

	rejectCases := []struct {
		name string
		req  SignedUploadURLRequest
	}{
		{"zero_size", SignedUploadURLRequest{FileName: "photo.jpg", FileSize: 0, MIMEType: "image/jpeg"}},
		{"negative_size", SignedUploadURLRequest{FileName: "photo.jpg", FileSize: -10, MIMEType: "image/jpeg"}},
		{"svg_ext", SignedUploadURLRequest{FileName: "xss.svg", FileSize: 512, MIMEType: "image/png"}},
		{"svgz_ext", SignedUploadURLRequest{FileName: "xss.svgz", FileSize: 512, MIMEType: "application/octet-stream"}},
		{"xml_ext", SignedUploadURLRequest{FileName: "xss.xml", FileSize: 512, MIMEType: "text/plain"}},
		{"html_mime", SignedUploadURLRequest{FileName: "notes.txt", FileSize: 512, MIMEType: "text/html"}},
		{"svg_mime", SignedUploadURLRequest{FileName: "pic.png", FileSize: 512, MIMEType: "image/svg+xml"}},
		{"xhtml_mime", SignedUploadURLRequest{FileName: "doc.pdf", FileSize: 512, MIMEType: "application/xhtml+xml"}},
		{"js_mime", SignedUploadURLRequest{FileName: "doc.txt", FileSize: 512, MIMEType: "text/javascript"}},
		{"xml_mime", SignedUploadURLRequest{FileName: "doc.txt", FileSize: 512, MIMEType: "application/xml"}},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(tc.req)
			rr := httptest.NewRecorder()
			h.CreateSignedUploadURL(rr, httptest.NewRequest(http.MethodPost, "/api/media/signed-upload-url", bytes.NewReader(body)))
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("case %s: expected 400, got %d: %s", tc.name, rr.Code, rr.Body.String())
			}
		})
	}

	allowCases := []SignedUploadURLRequest{
		{FileName: "photo.jpg", FileSize: 1024, MIMEType: "image/jpeg"},
		{FileName: "voice.m4a", FileSize: 2048, MIMEType: "audio/mp4"},
		{FileName: "voice.webm", FileSize: 2048, MIMEType: "audio/webm; codecs=opus"},
		{FileName: "report.pdf", FileSize: 4096, MIMEType: "application/pdf"},
		{FileName: "data.bin", FileSize: 128, MIMEType: "application/octet-stream"},
	}
	for _, ac := range allowCases {
		body, _ := json.Marshal(ac)
		rr := httptest.NewRecorder()
		h.CreateSignedUploadURL(rr, httptest.NewRequest(http.MethodPost, "/api/media/signed-upload-url", bytes.NewReader(body)))
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 for %+v, got %d: %s", ac, rr.Code, rr.Body.String())
		}
	}
}

func TestMediaHandler_AcknowledgeDownload_BlocksSenderSelfAck(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b2_ack.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	alice, _ := us.Register("alice_ack", "Alice", "password123")
	bob, _ := us.Register("bob_ack", "Bob", "password123")
	dmID, _ := us.GetOrCreateDirectConversation(alice.ID, bob.ID)

	_ = ms.Save(store.StoredMessage{
		ID: "msg-ack-1", RoomID: dmID, FromID: alice.ID, Nickname: "Alice",
		MediaURL: "https://media.wuzzhub.id/pic.jpg", MediaStatus: "active", Timestamp: time.Now().UTC(),
	})

	h := NewMediaHandler(&mockSupabaseStorage{}, ms)
	h.SetUserStore(us)

	// 1. Pengirim (Alice) mencoba self-ACK -> harus diabaikan (ignored_sender)
	body, _ := json.Marshal(MediaAckRequest{MessageID: "msg-ack-1"})
	reqAlice := httptest.NewRequest(http.MethodPost, "/api/media/ack", bytes.NewReader(body))
	reqAlice = reqAlice.WithContext(auth.SetUserContext(reqAlice.Context(), &auth.UserClaims{UserID: alice.ID, Username: alice.Username}))
	rrAlice := httptest.NewRecorder()
	h.AcknowledgeDownload(rrAlice, reqAlice)
	if rrAlice.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rrAlice.Code, rrAlice.Body.String())
	}
	var respAlice map[string]any
	_ = json.Unmarshal(rrAlice.Body.Bytes(), &respAlice)
	if respAlice["status"] != "ignored_sender" {
		t.Fatalf("expected ignored_sender for sender self-ACK, got %+v", respAlice)
	}
	msgAfterAlice, _ := ms.GetMessageByID("msg-ack-1")
	if msgAfterAlice.MediaStatus != "active" {
		t.Fatalf("sender self-ACK must not change media_status, got %q", msgAfterAlice.MediaStatus)
	}

	// 2. Penerima (Bob) melakukan ACK -> diproses normal
	reqBob := httptest.NewRequest(http.MethodPost, "/api/media/ack", bytes.NewReader(body))
	reqBob = reqBob.WithContext(auth.SetUserContext(reqBob.Context(), &auth.UserClaims{UserID: bob.ID, Username: bob.Username}))
	rrBob := httptest.NewRecorder()
	h.AcknowledgeDownload(rrBob, reqBob)
	if rrBob.Code != http.StatusOK {
		t.Fatalf("expected 200 for recipient ACK, got %d: %s", rrBob.Code, rrBob.Body.String())
	}
	var respBob map[string]any
	_ = json.Unmarshal(rrBob.Body.Bytes(), &respBob)
	if respBob["status"] != "acknowledged" {
		t.Fatalf("expected acknowledged for recipient, got %+v", respBob)
	}
}
