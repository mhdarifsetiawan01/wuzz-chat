package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/shared/netutil"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/google/uuid"
)

const maxImageBytes = 25 << 20

var (
	errOrigin    = errors.New("untrusted source")
	errTransfer  = errors.New("transfer failed")
	errMissing   = errors.New("object missing")
	errIntegrity = errors.New("integrity mismatch")
	bucketName   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	accountID    = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

type transfer struct {
	r2          *storage.R2Storage
	legacy      legacySource
	base, scope string
	client      *http.Client
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func configuredTransfer() (*transfer, error) {
	c := storage.R2Config{AccountID: os.Getenv("R2_ACCOUNT_ID"), AccessKeyID: os.Getenv("R2_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"), Bucket: os.Getenv("R2_BUCKET"),
		FeedBucket: os.Getenv("R2_FEED_BUCKET"), PublicBaseURL: strings.TrimRight(os.Getenv("R2_PUBLIC_BASE_URL"), "/")}
	legacy, ok := legacyConfig(os.Getenv("SUPABASE_URL"), os.Getenv("SUPABASE_STORAGE_BUCKET"))
	u, err := url.Parse(c.PublicBaseURL)
	if err != nil || !ok || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || c.PublicBaseURL != "https://"+u.Host ||
		!bucketName.MatchString(c.Bucket) || !bucketName.MatchString(c.FeedBucket) || !accountID.MatchString(c.AccountID) {
		return nil, errOrigin
	}
	s, err := storage.NewR2Storage(c)
	if err != nil {
		return nil, errOrigin
	}
	scope := checksum([]byte(strings.Join([]string{c.AccountID, c.Bucket, c.FeedBucket, c.PublicBaseURL, legacy.base}, "\n")))
	return &transfer{s, legacy, c.PublicBaseURL, scope, netutil.NewSafeHTTPClient(30*time.Second, false)}, nil
}

// Keys are generated filenames only. Never pass an arbitrary DB URL to HTTP.
func (t *transfer) key(ref string) (string, bool) {
	for _, prefix := range []string{t.base + "/", t.legacy.base + "/", privatePrefix} {
		k, ok := strings.CutPrefix(ref, prefix)
		if !ok {
			continue
		}
		if !storage.ValidFeedHandle(privatePrefix + k) {
			return "", false
		}
		stem := strings.TrimSuffix(path.Base(k), path.Ext(k))
		id, err := uuid.Parse(stem)
		return k, err == nil && id.String() == stem && id != uuid.Nil
	}
	return "", false
}

func imageType(ref string, data []byte) (string, error) {
	ext := path.Ext(ref)
	head := data[:min(512, len(data))]
	if len(data) == 0 || len(data) > maxImageBytes || !api.ValidateFeedImageMagicBytes(ext, head) {
		return "", errIntegrity
	}
	mime := "image/" + strings.TrimPrefix(ext, ".")
	if ext == ".jpg" {
		mime = "image/jpeg"
	}
	if ext != ".heic" && ext != ".heif" && http.DetectContentType(head) != mime {
		return "", errIntegrity
	}
	return mime, nil
}

func (t *transfer) read(ctx context.Context, ref string) ([]byte, error) {
	key, ok := t.key(ref)
	if !ok {
		return nil, errOrigin
	}
	var req *http.Request
	var err error
	if ref == t.legacy.base+"/"+key {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, t.legacy.base+"/"+key, nil)
	} else {
		req, err = t.r2.FeedMigrationRequest(ctx, ref, nil, "")
	}
	if err != nil {
		return nil, errOrigin
	}
	req.Header.Set("Accept-Encoding", "identity")
	res, err := t.client.Do(req)
	if err != nil {
		return nil, errTransfer
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errMissing
	}
	if res.StatusCode != http.StatusOK || res.ContentLength > maxImageBytes {
		return nil, errTransfer
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImageBytes+1))
	if err != nil || (res.ContentLength >= 0 && int64(len(data)) != res.ContentLength) {
		return nil, errTransfer
	}
	if _, err := imageType(ref, data); err != nil {
		return nil, err
	}
	return data, nil
}

func (t *transfer) put(ctx context.Context, ref string, data []byte) error {
	mime, err := imageType(ref, data)
	if err != nil {
		return err
	}
	req, err := t.r2.FeedMigrationRequest(ctx, ref, data, mime)
	if err != nil {
		return errOrigin
	}
	res, err := t.client.Do(req)
	if err != nil {
		return errTransfer
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return errTransfer
	}
	return nil
}
