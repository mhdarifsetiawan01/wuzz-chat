package storage

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// This reserved, non-resolving origin is a storage handle, never a download URL.
// Using a distinct bucket keeps both custom domains and public thumbnails out.
const privateFeedOrigin = "https://feed.invalid"

var feedKey = regexp.MustCompile(`^([A-Za-z0-9_-]{1,64}/)?[0-9a-f-]{36}\.(jpg|jpeg|png|webp|gif|heic|heif)$`)

func (s *R2Storage) PrivateFeed() *R2Storage { return s.privateFeed }

// ValidFeedHandle checks syntax only. It does not establish ownership or access.
func ValidFeedHandle(handle string) bool {
	key, ok := strings.CutPrefix(handle, privateFeedOrigin+"/")
	return ok && feedKey.MatchString(key)
}

func (s *R2Storage) IsFeedObject(handle string) bool {
	return s != nil && s.publicBaseURL == privateFeedOrigin && ValidFeedHandle(handle)
}

// OpenFeedImage signs only the internal hop. Never redirect the viewer or expose
// a presigned GET, even briefly. The caller owns the response body.
func (s *R2Storage) OpenFeedImage(ctx context.Context, handle string) (*http.Response, error) {
	if !s.IsFeedObject(handle) {
		return nil, ErrObjectNotFound
	}
	key, _ := s.keyFromURL(handle)
	signed := presignURL(presignParams{Method: http.MethodGet, Host: s.host, Path: "/" + s.bucket + "/" + key,
		Region: "auto", AccessKeyID: s.accessKeyID, SecretKey: s.secretKey, Now: s.now(), Expires: time.Minute})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.scheme+"://"+s.host+signed, nil)
	if err != nil {
		return nil, ErrObjectNotFound
	}
	res, err := s.httpClient.Do(req)
	if err != nil {
		return nil, errors.New("feed storage unavailable")
	}
	if res.StatusCode != http.StatusOK || res.ContentLength <= 0 {
		res.Body.Close()
		return nil, ErrObjectNotFound
	}
	return res, nil
}
