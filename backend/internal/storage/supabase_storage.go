package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/google/uuid"
)

// SupabaseStorage mengimplementasikan MediaStorage dengan mengunggah file ke Supabase Storage via REST API.
type SupabaseStorage struct {
	supabaseURL string
	serviceKey  string
	bucket      string
	httpClient  *http.Client
}

// NewSupabaseStorage membuat instance baru SupabaseStorage.
func NewSupabaseStorage(supabaseURL, serviceKey, bucket string) *SupabaseStorage {
	baseURL := strings.TrimRight(supabaseURL, "/")
	if bucket == "" {
		bucket = "chat-media"
	}

	return &SupabaseStorage{
		supabaseURL: baseURL,
		serviceKey:  serviceKey,
		bucket:      bucket,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Upload mengirimkan stream binary file ke REST endpoint Supabase Storage.
func (s *SupabaseStorage) Upload(ctx context.Context, file io.Reader, filename string, contentType string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" || len(ext) > 10 {
		ext = ".bin"
	}

	uniqueName := fmt.Sprintf("%s%s", uuid.New().String(), ext)

	// Cek apakah ada tenant non-default
	var objectKey string
	if t, ok := tenantshared.FromContext(ctx); ok && t.TenantID() != "" && t.TenantID() != "default" {
		objectKey = fmt.Sprintf("%s/%s", t.TenantID(), uniqueName)
	} else {
		objectKey = uniqueName
	}

	uploadURL := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.supabaseURL, s.bucket, objectKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, file)
	if err != nil {
		return "", fmt.Errorf("gagal membuat request upload supabase: %w", err)
	}

	if contentType == "" {
		contentType = "application/octet-stream"
	}

	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)
	req.Header.Set("Content-Type", contentType)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("gagal menghubungi supabase storage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("supabase storage menolak upload (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	// Bentuk Public CDN URL standar Supabase Storage
	publicURL := fmt.Sprintf("%s/storage/v1/object/public/%s/%s", s.supabaseURL, s.bucket, objectKey)
	return publicURL, nil
}

// Delete menghapus file dari Supabase bucket.
func (s *SupabaseStorage) Delete(ctx context.Context, fileKey string) error {
	prefix := fmt.Sprintf("/storage/v1/object/public/%s/", s.bucket)
	var key string
	if idx := strings.Index(fileKey, prefix); idx != -1 {
		key = fileKey[idx+len(prefix):]
	} else {
		key = filepath.Base(fileKey)
	}
	if idx := strings.Index(key, "?"); idx != -1 {
		key = key[:idx]
	}

	// 1. Coba endpoint delete file langsung: DELETE /storage/v1/object/{bucket}/{filename}
	deleteURL := fmt.Sprintf("%s/storage/v1/object/%s/%s", s.supabaseURL, s.bucket, key)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, deleteURL, nil)
	if err == nil {
		req.Header.Set("Authorization", "Bearer "+s.serviceKey)
		req.Header.Set("apikey", s.serviceKey)

		resp, errDo := s.httpClient.Do(req)
		if errDo == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
		}
	}

	// 2. Fallback ke endpoint bulk delete resmi Supabase: DELETE /storage/v1/object/{bucket} dengan body {"prefixes": ["filename"]}
	bulkURL := fmt.Sprintf("%s/storage/v1/object/%s", s.supabaseURL, s.bucket)
	bodyBytesPayload, errMarshal := json.Marshal(map[string][]string{"prefixes": {key}})
	if errMarshal != nil {
		return fmt.Errorf("gagal menyusun payload bulk delete supabase: %w", errMarshal)
	}
	bulkReq, errBulk := http.NewRequestWithContext(ctx, http.MethodDelete, bulkURL, bytes.NewReader(bodyBytesPayload))
	if errBulk != nil {
		return fmt.Errorf("gagal membuat request bulk delete supabase: %w", errBulk)
	}

	bulkReq.Header.Set("Authorization", "Bearer "+s.serviceKey)
	bulkReq.Header.Set("apikey", s.serviceKey)
	bulkReq.Header.Set("Content-Type", "application/json")

	bulkResp, errBulkDo := s.httpClient.Do(bulkReq)
	if errBulkDo != nil {
		return fmt.Errorf("gagal menghubungi supabase storage untuk delete: %w", errBulkDo)
	}
	defer bulkResp.Body.Close()

	if bulkResp.StatusCode < 200 || bulkResp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(bulkResp.Body)
		return fmt.Errorf("supabase storage gagal menghapus file (status %d): %s", bulkResp.StatusCode, string(bodyBytes))
	}

	return nil
}

// CreateSignedUploadURL membuat tiket upload bertanda tangan (pre-signed URL) langsung ke Supabase Storage via REST API.
// Endpoint: POST /storage/v1/object/upload/sign/{bucket}/{objectKey}
func (s *SupabaseStorage) CreateSignedUploadURL(ctx context.Context, filename string, contentType string) (*SignedUploadResult, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" || len(ext) > 10 {
		ext = ".bin"
	}

	uniqueName := fmt.Sprintf("%s%s", uuid.New().String(), ext)

	// Cek apakah ada tenant non-default
	var objectKey string
	if t, ok := tenantshared.FromContext(ctx); ok && t.TenantID() != "" && t.TenantID() != "default" {
		objectKey = fmt.Sprintf("%s/%s", t.TenantID(), uniqueName)
	} else {
		objectKey = uniqueName
	}

	uploadSignURL := fmt.Sprintf("%s/storage/v1/object/upload/sign/%s/%s", s.supabaseURL, s.bucket, objectKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadSignURL, bytes.NewReader([]byte("{}")))
	if err != nil {
		return nil, fmt.Errorf("gagal membuat request upload/sign supabase: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+s.serviceKey)
	req.Header.Set("apikey", s.serviceKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal menghubungi supabase storage untuk create signed upload url: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("supabase storage menolak pembuatan signed upload url (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var signResp struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&signResp); err != nil {
		return nil, fmt.Errorf("gagal decode respon signed upload url supabase: %w", err)
	}

	signedURL := signResp.URL
	if strings.HasPrefix(signedURL, "/") {
		if strings.HasPrefix(signedURL, "/storage/v1") {
			signedURL = s.supabaseURL + signedURL
		} else {
			signedURL = s.supabaseURL + "/storage/v1" + signedURL
		}
	} else if !strings.HasPrefix(signedURL, "http://") && !strings.HasPrefix(signedURL, "https://") {
		signedURL = fmt.Sprintf("%s/storage/v1/%s", s.supabaseURL, strings.TrimPrefix(signedURL, "/"))
	}

	// Pastikan query token tersemat jika token dikembalikan terpisah
	if signResp.Token != "" && !strings.Contains(signedURL, "token=") {
		if strings.Contains(signedURL, "?") {
			signedURL = signedURL + "&token=" + signResp.Token
		} else {
			signedURL = signedURL + "?token=" + signResp.Token
		}
	}

	publicURL := fmt.Sprintf("%s/storage/v1/object/public/%s/%s", s.supabaseURL, s.bucket, objectKey)

	log.Printf("☁️ [SupabaseStorage] Pre-signed upload URL di-mint: bucket=%s, objectKey=%s", s.bucket, objectKey)

	return &SignedUploadResult{
		SignedURL: signedURL,
		PublicURL: publicURL,
		ObjectKey: objectKey,
		Token:     signResp.Token,
	}, nil
}

// DriverName mengembalikan identifier driver.
func (s *SupabaseStorage) DriverName() string {
	return "supabase"
}

var _ MediaStorage = (*SupabaseStorage)(nil)

