package api

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	feedThumbnailEdge       = 320
	feedThumbnailMaxBytes   = 64 << 10
	feedThumbnailMaxSource  = 8 << 20
	feedThumbnailMaxPixels  = 8_000_000
	feedThumbnailCacheSize  = 128
	feedThumbnailTTL        = 2 * time.Minute
	feedThumbnailMaxPending = 16
)

var errFeedThumbnailUnavailable = errors.New("feed thumbnail unavailable")

type feedThumbnailKey struct{ tenant, post, handle string }

type feedThumbnailEntry struct {
	key       feedThumbnailKey
	data      []byte
	expiresAt time.Time
}

type feedThumbnailRequest struct {
	done chan struct{}
	data []byte
	err  error
}

// Bytes are shared only on the backend. The image route authorizes each request
// before looking up the cache and serves it with private, no-store headers.
type feedThumbnailCache struct {
	mu      sync.Mutex
	items   map[feedThumbnailKey]*list.Element
	lru     list.List
	pending map[feedThumbnailKey]*feedThumbnailRequest
	workers chan struct{}
}

func newFeedThumbnailCache() *feedThumbnailCache {
	return &feedThumbnailCache{
		items:   make(map[feedThumbnailKey]*list.Element),
		pending: make(map[feedThumbnailKey]*feedThumbnailRequest),
		workers: make(chan struct{}, 2),
	}
}

func supportsFeedThumbnail(handle string) bool {
	switch filepath.Ext(handle) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func (c *feedThumbnailCache) get(ctx context.Context, key feedThumbnailKey, open func(context.Context, string) (*http.Response, error)) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	c.mu.Lock()
	if e := c.items[key]; e != nil {
		entry := e.Value.(feedThumbnailEntry)
		if time.Now().Before(entry.expiresAt) {
			c.lru.MoveToFront(e)
			c.mu.Unlock()
			return entry.data, nil
		}
		c.lru.Remove(e)
		delete(c.items, key)
	}
	if request := c.pending[key]; request != nil {
		c.mu.Unlock()
		select {
		case <-request.done:
			return request.data, request.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if len(c.pending) >= feedThumbnailMaxPending {
		c.mu.Unlock()
		return nil, errFeedThumbnailUnavailable
	}
	request := &feedThumbnailRequest{done: make(chan struct{})}
	c.pending[key] = request
	c.mu.Unlock()

	data, err := c.generate(ctx, key.handle, open)
	c.mu.Lock()
	if err == nil {
		entry := feedThumbnailEntry{key: key, data: data, expiresAt: time.Now().Add(feedThumbnailTTL)}
		c.items[key] = c.lru.PushFront(entry)
		if c.lru.Len() > feedThumbnailCacheSize {
			old := c.lru.Back()
			delete(c.items, old.Value.(feedThumbnailEntry).key)
			c.lru.Remove(old)
		}
	}
	delete(c.pending, key)
	request.data, request.err = data, err
	close(request.done)
	c.mu.Unlock()
	return data, err
}

func (c *feedThumbnailCache) generate(ctx context.Context, handle string, open func(context.Context, string) (*http.Response, error)) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case c.workers <- struct{}{}:
		defer func() { <-c.workers }()
	}
	res, err := open(ctx, handle)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.ContentLength <= 0 || res.ContentLength > feedThumbnailMaxSource {
		return nil, errFeedThumbnailUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, res.ContentLength+1))
	if err != nil || int64(len(raw)) != res.ContentLength || !ValidateFeedImageMagicBytes(filepath.Ext(handle), raw) {
		return nil, errFeedThumbnailUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return resizeFeedThumbnail(raw)
}

func resizeFeedThumbnail(raw []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > feedThumbnailMaxPixels/cfg.Height {
		return nil, errFeedThumbnailUnavailable
	}
	source, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errFeedThumbnailUnavailable
	}
	width, height := cfg.Width, cfg.Height
	if edge := max(width, height); edge > feedThumbnailEdge {
		width = max(1, width*feedThumbnailEdge/edge)
		height = max(1, height*feedThumbnailEdge/edge)
	}
	preview := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(preview, preview.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(preview, preview.Bounds(), source, source.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, preview, &jpeg.Options{Quality: 68}); err != nil || out.Len() > feedThumbnailMaxBytes {
		return nil, errFeedThumbnailUnavailable
	}
	return out.Bytes(), nil
}
