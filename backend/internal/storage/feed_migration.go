package storage

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// FeedMigrationRequest signs an operator-side transfer. Source is GET-only.
// New private objects must never overwrite an existing key, even on a retry.
// The caller must use a redirect-free client and never log request URLs.
func (s *R2Storage) FeedMigrationRequest(ctx context.Context, ref string, data []byte, mime string) (*http.Request, error) {
	bad := errors.New("invalid migration request")
	if s == nil || s.privateFeed == nil {
		return nil, bad
	}
	dest := s.privateFeed.IsFeedObject(ref)
	if dest {
		s = s.privateFeed
	}
	key, ok := s.keyFromURL(ref)
	if !ok || ref != s.publicBaseURL+"/"+key || !feedKey.MatchString(key) {
		return nil, bad
	}
	method := http.MethodGet
	var headers map[string]string
	if data != nil {
		if !dest || len(data) == 0 || !strings.HasPrefix(mime, "image/") {
			return nil, bad
		}
		method = http.MethodPut
		headers = map[string]string{"content-type": mime, "content-length": strconv.Itoa(len(data)), "if-none-match": "*", "cache-control": "private, no-store"}
	}
	signed := presignURL(presignParams{Method: method, Host: s.host, Path: "/" + s.bucket + "/" + key,
		Region: "auto", AccessKeyID: s.accessKeyID, SecretKey: s.secretKey, Now: s.now(), Expires: time.Minute, Headers: headers})
	req, err := http.NewRequestWithContext(ctx, method, s.scheme+"://"+s.host+signed, bytes.NewReader(data))
	if err != nil {
		return nil, bad
	}
	for k, v := range headers {
		if k != "content-length" {
			req.Header.Set(k, v)
		}
	}
	return req, nil
}
