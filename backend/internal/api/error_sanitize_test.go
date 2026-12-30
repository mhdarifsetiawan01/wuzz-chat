package api

import (
	"errors"
	"strings"
	"testing"
)

func TestSafePublicErrorMasksInternalLeaks(t *testing.T) {
	const fallback = "Terjadi kesalahan pada server. Silakan coba lagi."
	leaks := []string{
		"pq: duplicate key value violates unique constraint \"users_pkey\"",
		"sql: no rows in result set",
		"UNIQUE constraint failed: users.username",
		"database is locked",
		"no such table: memory_drafts",
		"gagal query daftar koneksi: dial tcp 127.0.0.1:5432: connection refused",
		"read tcp 10.0.0.1:5432: i/o timeout",
		"tls: failed to verify certificate: x509: certificate has expired",
		"json: cannot unmarshal number into Go struct field",
		"cursor tidak valid: illegal base64 data at input byte 4",
		"cursor tidak valid: parsing time \"bad\" as RFC3339",
		"context deadline exceeded",
		"bcrypt: hashedPassword is not the hash of the given password",
		"runtime error: invalid memory address or nil pointer dereference",
		"",
	}
	for _, raw := range leaks {
		got := safePublicError(errors.New(raw), fallback)
		if got != fallback {
			t.Fatalf("expected fallback for %q, got %q", raw, got)
		}
	}
}

func TestSafePublicErrorPreservesFriendlyDomainMessages(t *testing.T) {
	const fallback = "Terjadi kesalahan pada server. Silakan coba lagi."
	friendly := []string{
		"Anda bukan anggota grup ini.",
		"Nama grup minimal 3 karakter.",
		"Batas waktu edit pesan sudah lewat.",
	}
	for _, msg := range friendly {
		got := safePublicError(errors.New(msg), fallback)
		if got != msg {
			t.Fatalf("expected friendly message %q to pass through, got %q", msg, got)
		}
	}
}

func TestLogAndFallback500AlwaysReturnsFallback(t *testing.T) {
	const fallback = "Layanan sedang gangguan."
	got := logAndFallback500(errors.New("unrecognized internal driver state"), fallback)
	if got != fallback {
		t.Fatalf("expected %q, got %q", fallback, got)
	}
}

func TestSanitizeLogLineStripsCRLFAndTruncates(t *testing.T) {
	in := "line1\r\nforged log line\n" + strings.Repeat("a", 600)
	out := sanitizeLogLine(in)
	if strings.ContainsAny(out, "\r\n") {
		t.Fatalf("expected CRLF stripped, got %q", out)
	}
	if !strings.HasSuffix(out, "...(truncated)") {
		t.Fatalf("expected truncation suffix for long log line, len=%d", len(out))
	}
}
