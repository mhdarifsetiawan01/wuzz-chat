package api

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
)

func TestFeedThumbnailCoalescesConcurrentRequests(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 640, 480))); err != nil {
		t.Fatal(err)
	}
	cache := newFeedThumbnailCache()
	key := feedThumbnailKey{tenant: "tenant", post: "post", handle: "image.png"}
	var reads atomic.Int64
	started := make(chan struct{}, 1)
	ready := make(chan struct{})
	open := func(ctx context.Context, _ string) (*http.Response, error) {
		reads.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
			return &http.Response{Body: io.NopCloser(bytes.NewReader(raw.Bytes())), ContentLength: int64(raw.Len())}, nil
		}
	}
	const callers = 6
	type result struct {
		data []byte
		err  error
	}
	results := make(chan result, callers)
	for range callers {
		go func() {
			data, err := cache.get(t.Context(), key, open)
			results <- result{data: data, err: err}
		}()
	}
	<-started
	close(ready)
	for range callers {
		got := <-results
		if got.err != nil || len(got.data) == 0 {
			t.Fatalf("thumbnail missing: %v", got.err)
		}
	}
	if reads.Load() != 1 {
		t.Fatalf("want one original fetch, got %d", reads.Load())
	}
}

func TestFeedThumbnailRejectsOversizedDimensions(t *testing.T) {
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewGray(image.Rect(0, 0, 4000, 2100))); err != nil {
		t.Fatal(err)
	}
	if _, err := resizeFeedThumbnail(raw.Bytes()); !errors.Is(err, errFeedThumbnailUnavailable) {
		t.Fatalf("oversized image was not rejected: %v", err)
	}
}
