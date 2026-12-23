package storage

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

func TestWave3_LocalStorageTenantTraversalAndSymlinkDelete(t *testing.T) {
	dir := t.TempDir()
	ls, err := NewLocalStorage(dir, "/uploads")
	if err != nil {
		t.Fatalf("NewLocalStorage: %v", err)
	}

	// 1. TenantID dengan path traversal wajib ditolak.
	badCtx := tenantshared.WithTenant(context.Background(), "../escape")
	if _, err := ls.Upload(badCtx, bytes.NewReader([]byte("x")), "a.png", "image/png"); err == nil {
		t.Fatalf("TenantID traversal wajib ditolak pada LocalStorage.Upload")
	}

	// 2. Delete menolak symlink di dalam baseDir.
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	linkPath := filepath.Join(dir, "evil_link.txt")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if err := ls.Delete(context.Background(), "/uploads/evil_link.txt"); err == nil {
		t.Fatalf("LocalStorage.Delete wajib menolak symlink")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("file target di luar baseDir tidak boleh tersentuh: %v", err)
	}
}
