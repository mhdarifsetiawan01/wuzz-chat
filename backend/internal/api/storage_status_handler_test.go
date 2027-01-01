package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type fakeStorageStatus struct {
	purgeReads int
}

func (f *fakeStorageStatus) Status(context.Context, time.Time) (*store.PurgeStatus, error) {
	f.purgeReads++
	return &store.PurgeStatus{Retrying: 2}, nil
}

func (f *fakeStorageStatus) BucketHistory(context.Context, string) ([]store.BucketUsageSample, error) {
	return nil, errors.New("private bucket credential detail")
}

func TestStorageStatusScopesAccessAndReturnsPartialMetrics(t *testing.T) {
	original := auth.GetTokenChecker()
	t.Cleanup(func() { auth.SetTokenChecker(original) })
	token, _, err := auth.GenerateSessionTokenWithRole("storage-admin", "admin", "Admin", "default", "", "wuzz_admin")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	at := time.Now().Add(-6 * time.Minute).UTC().Format(time.RFC3339)
	snapshot := `{"collected_at":"` + at + `","history":[{"at":"` + at + `"}],
		"disk":{"total_bytes":100,"available_bytes":50},"memory":{"total_bytes":100,"available_bytes":50},
		"docker":{"images":{"used_bytes":25,"reclaimable_bytes":5,"host_path":"/private"}}}`
	if err := os.WriteFile(filepath.Join(dir, vpsStatusFile), []byte(snapshot), 0600); err != nil {
		t.Fatal(err)
	}
	reader := &fakeStorageStatus{}
	feed := &FeedHandler{}
	feed.imageTraffic.record(time.Now(), 50, true)
	feed.imageTraffic.record(time.Now(), 10, false)
	for _, tc := range []struct {
		name, method, bearer, role string
		revoked                    bool
		want                       int
	}{
		{"anonymous", "GET", "", "wuzz_admin", false, 401},
		{"demoted", "GET", token, "wuzz_moderator", false, 403},
		{"revoked", "GET", token, "wuzz_admin", true, 401},
		{"write", "POST", token, "wuzz_admin", false, 405},
		{"admin", "GET", token, "wuzz_admin", false, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth.SetTokenChecker(vpsTestRevocation{revoked: tc.revoked})
			req := httptest.NewRequest(tc.method, StorageStatusPath, nil)
			if tc.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tc.bearer)
			}
			res := httptest.NewRecorder()
			handler := NewStorageStatusHandler(dir, vpsTestRole{role: tc.role}, reader, "scope")
			handler.SetFeedStorage("feed-scope", feed)
			handler.ServeHTTP(res, req)
			if res.Code != tc.want || res.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("status=%d body=%s", res.Code, res.Body)
			}
			body := res.Body.String()
			if tc.want == http.StatusOK {
				for _, want := range []string{`"stale":true`, `"images":{"used_bytes":25,"reclaimable_bytes":5}`, `"bucket":null`, `"retrying":2`,
					`"feed":{"bucket":null,"traffic":{"requests":2,"failures":1,"bytes_served":60`} {
					if !strings.Contains(body, want) {
						t.Errorf("missing %s in %s", want, body)
					}
				}
				if strings.Contains(body, "private") || strings.Contains(body, "scope") {
					t.Errorf("internal details in %s", body)
				}
			} else if strings.Contains(body, "bytes_served") {
				t.Error("traffic counters exposed on rejected request")
			}
		})
	}
	if reader.purgeReads != 1 {
		t.Fatalf("storage read on rejected request: %d reads", reader.purgeReads)
	}
}
