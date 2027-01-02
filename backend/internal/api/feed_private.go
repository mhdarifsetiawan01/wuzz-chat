package api

import (
	"bufio"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	"github.com/bms-del112/wuzz-chat/internal/storage"
)

type feedImageSample struct {
	Requests    uint64  `json:"requests"`
	Failures    uint64  `json:"failures"`
	BytesServed uint64  `json:"bytes_served"`
	MeanMS      float64 `json:"mean_ms"`
}

type feedImageTraffic struct {
	mu      sync.Mutex
	sample  feedImageSample
	totalMS float64
}

func (s *feedImageTraffic) record(start time.Time, sent int64, complete bool) {
	elapsedMS := float64(time.Since(start)) / float64(time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sample.Requests++
	if !complete {
		s.sample.Failures++
	}
	s.sample.BytesServed += uint64(sent)
	s.totalMS += elapsedMS
}

func (s *feedImageTraffic) snapshot() feedImageSample {
	s.mu.Lock()
	defer s.mu.Unlock()
	sample := s.sample
	if sample.Requests > 0 {
		sample.MeanMS = s.totalMS / float64(sample.Requests)
	}
	return sample
}

func (h *FeedHandler) SetPrivateMedia(media *storage.R2Storage, tickets uploadTicketOwnerLookup) {
	h.media, h.tickets = media, tickets
	h.mediaLimit = ratelimit.NewIPRateLimiter(240, time.Minute)
	h.thumbnails = newFeedThumbnailCache()
}

func (h *FeedHandler) ownsImages(r *http.Request, c *auth.UserClaims, urls []string) bool {
	if len(urls) > 4 || h.tickets == nil {
		return false
	}
	tenant := c.TenantID
	if tenant == "" {
		tenant = "default"
	}
	for _, u := range urls {
		if !h.media.IsFeedObject(u) {
			return false
		}
		ticket, err := h.tickets.GetTicketOwner(r.Context(), u)
		if err != nil || ticket == nil || ticket.UserID != c.UserID || ticket.TenantID != tenant || ticket.Purpose != uploadPurposeFeed {
			return false
		}
	}
	return true
}

// The response never carries a personal storage key, including historic public URLs.
func (h *FeedHandler) projectMedia(r *http.Request, p *feed.FeedPost) {
	if p.PostType == feed.PostTypeAnnouncement {
		return
	}
	if feed.LegacyClient(r.Context()) {
		p.MediaURLs = []string{}
		return
	}
	paths := make([]string, 0, len(p.MediaURLs))
	for i, u := range p.MediaURLs {
		if h.media.IsFeedObject(u) {
			paths = append(paths, "/api/feed/"+p.ID+"/media/"+strconv.Itoa(i))
		}
	}
	p.MediaURLs = paths
}

func (h *FeedHandler) profilePostPreview(r *http.Request, p *feed.FeedPost) feed.ProfilePostPreview {
	item := feed.ProfilePostPreview{
		ID: p.ID, UserID: p.UserID, PostType: p.PostType, Content: p.Content,
		LikesCount: p.LikesCount, CommentsCount: p.CommentsCount, IsLiked: p.IsLiked,
	}
	if text := []rune(item.Content); len(text) > feed.ProfilePreviewTextLimit {
		item.Content = string(text[:feed.ProfilePreviewTextLimit]) + "…"
	}
	if !feed.LegacyClient(r.Context()) {
		for i, handle := range p.MediaURLs[:min(len(p.MediaURLs), 4)] {
			if !h.media.IsFeedObject(handle) {
				continue
			}
			item.HasImage = true
			if supportsFeedThumbnail(handle) {
				item.PreviewImageURL = "/api/feed/" + p.ID + "/thumbnail/" + strconv.Itoa(i)
				break
			}
		}
	}
	return item
}

func (h *FeedHandler) serveImage(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, id, index string, thumbnail bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if h.mediaLimit != nil && !h.mediaLimit.Allow(c.TenantID+":"+c.UserID) {
		writeFeedError(w, 429, "Coba lagi nanti")
		return
	}
	if feed.LegacyClient(r.Context()) {
		http.NotFound(w, r)
		return
	}
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || i >= 4 || strconv.Itoa(i) != index {
		http.NotFound(w, r)
		return
	}
	media, err := h.feedService.GetPostMedia(r.Context(), c.TenantID, id, c.UserID)
	if err != nil || i >= len(media) {
		http.NotFound(w, r)
		return
	}
	handle := media[i]
	started := time.Now()
	var sent int64
	var complete bool
	if thumbnail {
		defer func() { h.thumbnailTraffic.record(started, sent, complete) }()
		if h.thumbnails == nil || !h.media.IsFeedObject(handle) || !supportsFeedThumbnail(handle) {
			http.NotFound(w, r)
			return
		}
		key := feedThumbnailKey{tenant: c.TenantID, post: id, handle: handle}
		data, err := h.thumbnails.get(r.Context(), key, h.media.OpenFeedImage)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		n, err := w.Write(data)
		sent, complete = int64(n), err == nil && n == len(data)
		return
	}
	defer func() { h.imageTraffic.record(started, sent, complete) }()
	res, err := h.media.OpenFeedImage(r.Context(), handle)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer res.Body.Close()
	// PUT tickets may still be valid after publication. Recheck bytes on each read.
	reader := bufio.NewReader(io.LimitReader(res.Body, res.ContentLength))
	head, _ := reader.Peek(512)
	ext := filepath.Ext(handle)
	if !ValidateFeedImageMagicBytes(ext, head) {
		http.NotFound(w, r)
		return
	}
	if ext == ".jpg" {
		ext = ".jpeg"
	}
	w.Header().Set("Content-Type", "image/"+ext[1:])
	w.Header().Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
	sent, err = io.Copy(w, reader)
	complete = err == nil && sent == res.ContentLength
}
