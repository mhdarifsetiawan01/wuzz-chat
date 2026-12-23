package storage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestR2Storage_ReadObjectHead(t *testing.T) {
	jpegHead := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	var sawRange string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRange = r.Header.Get("Range")
		switch r.URL.Path {
		case "/bucket/ok.jpg":
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(jpegHead)
		case "/bucket/missing.jpg":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	r2, err := NewR2Storage(R2Config{
		Endpoint:        srv.URL,
		AccessKeyID:     "AKIA",
		SecretAccessKey: "SECRET",
		Bucket:          "bucket",
		PublicBaseURL:   "https://media.example.com",
	})
	if err != nil {
		t.Fatalf("NewR2Storage: %v", err)
	}

	head, err := r2.ReadObjectHead(context.Background(), "https://media.example.com/ok.jpg", 512)
	if err != nil {
		t.Fatalf("ReadObjectHead ok: %v", err)
	}
	if sawRange != "bytes=0-511" {
		t.Fatalf("expected Range bytes=0-511, got %q", sawRange)
	}
	if len(head) != len(jpegHead) {
		t.Fatalf("head len = %d, want %d", len(head), len(jpegHead))
	}

	if _, err := r2.ReadObjectHead(context.Background(), "https://media.example.com/missing.jpg", 512); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("expected ErrObjectNotFound, got %v", err)
	}
	if _, err := r2.ReadObjectHead(context.Background(), "https://media.example.com/boom.jpg", 512); err == nil {
		t.Fatalf("expected error on 500 response")
	}
}
