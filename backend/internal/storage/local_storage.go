package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/google/uuid"
)

// LocalStorage mengimplementasikan MediaStorage dengan menyimpan file langsung ke filesystem lokal.
type LocalStorage struct {
	baseDir    string // direktori fisik, misal "./uploads"
	publicPath string // prefix URL publik, misal "/uploads"
}

// NewLocalStorage membuat instance baru LocalStorage dan memastikan baseDir tersedia.
func NewLocalStorage(baseDir, publicPath string) (*LocalStorage, error) {
	if err := EnsureDir(baseDir); err != nil {
		return nil, err
	}
	if publicPath == "" {
		publicPath = "/uploads"
	}
	// Pastikan publicPath diawali "/"
	if !strings.HasPrefix(publicPath, "/") {
		publicPath = "/" + publicPath
	}

	return &LocalStorage{
		baseDir:    baseDir,
		publicPath: publicPath,
	}, nil
}

// Upload menyimpan stream data file ke baseDir dengan nama acak berbasis UUID yang aman.
// Jika tenant non-default terdeteksi di context, file disimpan dalam subfolder direktori tenant.
func (l *LocalStorage) Upload(ctx context.Context, file io.Reader, filename string, contentType string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	// Jika ekstensi kosong atau tidak wajar, berikan fallback
	if ext == "" || len(ext) > 10 {
		ext = ".bin"
	}

	// Buat nama file unik anti-collision & anti-traversal
	uniqueName := fmt.Sprintf("%s%s", uuid.New().String(), ext)

	// Cek apakah ada tenant non-default dengan validasi anti-traversal
	var subFolder string
	if t, ok := tenantshared.FromContext(ctx); ok && t.TenantID() != "" && t.TenantID() != "default" {
		tid := strings.TrimSpace(t.TenantID())
		if strings.ContainsAny(tid, `/\`) || strings.Contains(tid, "..") || strings.ContainsRune(tid, 0) || tid == "." {
			return "", fmt.Errorf("id tenant tidak valid untuk penyimpanan lokal")
		}
		subFolder = tid
	}

	var targetDir string
	var publicURL string
	if subFolder != "" {
		targetDir = filepath.Join(l.baseDir, subFolder)
		if err := os.MkdirAll(targetDir, 0755); err != nil {
			return "", fmt.Errorf("gagal membuat direktori tenant storage (%s): %w", targetDir, err)
		}
		publicURL = fmt.Sprintf("%s/%s/%s", strings.TrimRight(l.publicPath, "/"), subFolder, uniqueName)
	} else {
		targetDir = l.baseDir
		publicURL = strings.TrimRight(l.publicPath, "/") + "/" + uniqueName
	}

	targetPath := filepath.Join(targetDir, uniqueName)

	dst, err := os.Create(targetPath)
	if err != nil {
		return "", fmt.Errorf("gagal membuat file tujuan (%s): %w", targetPath, err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		_ = os.Remove(targetPath) // Bersihkan file parsial jika gagal
		return "", fmt.Errorf("gagal menulis isi file: %w", err)
	}

	return publicURL, nil
}

// Delete menghapus file dari baseDir dengan proteksi anti path traversal.
func (l *LocalStorage) Delete(ctx context.Context, fileKey string) error {
	absBase, err := filepath.Abs(l.baseDir)
	if err != nil {
		return fmt.Errorf("gagal resolve baseDir: %w", err)
	}
	isInsideBase := func(target string) bool {
		absTarget, aerr := filepath.Abs(target)
		if aerr != nil {
			return false
		}
		rel, rerr := filepath.Rel(absBase, absTarget)
		return rerr == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}

	cleaned := strings.TrimPrefix(fileKey, l.publicPath)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if idx := strings.Index(cleaned, "?"); idx != -1 {
		cleaned = cleaned[:idx]
	}

	// Tolak path traversal eksplisit (../ atau path absolut yang keluar dari baseDir) dan symlink
	targetPath := filepath.Join(absBase, filepath.Clean(cleaned))
	if !isInsideBase(targetPath) {
		return fmt.Errorf("path file tidak valid atau di luar direktori storage")
	}
	if info, lerr := os.Lstat(targetPath); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlink tidak diizinkan untuk penghapusan lokal")
	}
	if err := os.Remove(targetPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("gagal menghapus file lokal (%s): %w", targetPath, err)
	}

	// Fallback ke safeFilename di root baseDir untuk file flat / legacy
	safeFilename := filepath.Base(cleaned)
	if safeFilename == "" || safeFilename == "." || safeFilename == ".." {
		return nil
	}
	targetPathFlat := filepath.Join(absBase, safeFilename)
	if !isInsideBase(targetPathFlat) {
		return fmt.Errorf("path file tidak valid atau di luar direktori storage")
	}
	if info, lerr := os.Lstat(targetPathFlat); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlink tidak diizinkan untuk penghapusan lokal")
	}
	if err := os.Remove(targetPathFlat); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("gagal menghapus file lokal (%s): %w", targetPathFlat, err)
	}
	return nil
}

// CreateSignedUploadURL mengembalikan ErrSignedUploadNotSupported karena LocalStorage hanya mendukung direct stream ke VPS.
func (l *LocalStorage) CreateSignedUploadURL(ctx context.Context, filename string, contentType string) (*SignedUploadResult, error) {
	return nil, ErrSignedUploadNotSupported
}

// DriverName mengembalikan identifier driver.
func (l *LocalStorage) DriverName() string {
	return "local"
}

var _ MediaStorage = (*LocalStorage)(nil)
