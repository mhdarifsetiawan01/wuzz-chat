package api

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/broker"
	"github.com/bms-del112/wuzz-chat/internal/shared/netutil"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
)

var (
	ogTitleRegex    = regexp.MustCompile(`(?i)<meta\s+[^>]*(?:property|name)=["'](?:og:title|twitter:title|title)["'][^>]*content=["']([^"']*)["']|<meta\s+[^>]*content=["']([^"']*)["'][^>]*(?:property|name)=["'](?:og:title|twitter:title|title)["']`)
	ogDescRegex     = regexp.MustCompile(`(?i)<meta\s+[^>]*(?:property|name)=["'](?:og:description|twitter:description|description)["'][^>]*content=["']([^"']*)["']|<meta\s+[^>]*content=["']([^"']*)["'][^>]*(?:property|name)=["'](?:og:description|twitter:description|description)["']`)
	ogImageRegex    = regexp.MustCompile(`(?i)<meta\s+[^>]*(?:property|name)=["'](?:og:image|twitter:image|twitter:image:src|image)["'][^>]*content=["']([^"']*)["']|<meta\s+[^>]*content=["']([^"']*)["'][^>]*(?:property|name)=["'](?:og:image|twitter:image|twitter:image:src|image)["']`)
	ogSiteNameRegex = regexp.MustCompile(`(?i)<meta\s+[^>]*(?:property|name)=["'](?:og:site_name|site_name)["'][^>]*content=["']([^"']*)["']|<meta\s+[^>]*content=["']([^"']*)["'][^>]*(?:property|name)=["'](?:og:site_name|site_name)["']`)
	htmlTitleRegex  = regexp.MustCompile(`(?i)<title[^>]*>([^<]+)</title>`)
	faviconRegex    = regexp.MustCompile(`(?i)<link\s+[^>]*rel=["'](?:shortcut icon|icon|apple-touch-icon)["'][^>]*href=["']([^"']*)["']|<link\s+[^>]*href=["']([^"']*)["'][^>]*rel=["'](?:shortcut icon|icon|apple-touch-icon)["']`)
)

// LinkPreview merepresentasikan metadata OpenGraph dari sebuah URL.
type LinkPreview struct {
	URL         string `json:"url"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
	SiteName    string `json:"site_name,omitempty"`
	Favicon     string `json:"favicon,omitempty"`
}

// LinkPreviewHandler mengelola scraping metadata OpenGraph yang aman dari SSRF & DNS Rebinding.
type LinkPreviewHandler struct {
	broker  broker.MessageBroker
	client  *http.Client
	limiter *ratelimit.IPRateLimiter // kuota scrape per user (cache HIT tidak dihitung)
}

// SetClient menyetel HTTP client kustom (terutama untuk unit test / mocking).
func (h *LinkPreviewHandler) SetClient(c *http.Client) {
	h.client = c
}

// NewLinkPreviewHandler membuat instance LinkPreviewHandler baru dengan safeDialContext.
func NewLinkPreviewHandler(b broker.MessageBroker) *LinkPreviewHandler {
	dialer := &net.Dialer{
		Timeout:   3 * time.Second,
		KeepAlive: 10 * time.Second,
	}

	transport := &http.Transport{
		DialContext:           safeDialContext(dialer),
		TLSHandshakeTimeout:   3 * time.Second,
		ResponseHeaderTimeout: 3 * time.Second,
		DisableKeepAlives:     true,
	}

	return &LinkPreviewHandler{
		broker:  b,
		limiter: ratelimit.NewIPRateLimiter(40, time.Minute),
		client: &http.Client{
			Transport: transport,
			Timeout:   5 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("terlalu banyak redirect (maksimal 3)")
				}
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return errors.New("skema URL redirect tidak didukung")
				}
				// Validasi keamanan host target redirect (SSRF Protection)
				if err := isSafeHost(req.URL.Hostname()); err != nil {
					return fmt.Errorf("redirect ke host dilarang (%s): %w", req.URL.Hostname(), err)
				}
				return nil
			},
		},
	}
}

// ServeHTTP menangani request GET /api/link-preview?url=...
func (h *LinkPreviewHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Personal Feed previews never enter the shared URL cache or query string.
	personal := r.Method == http.MethodPost
	var rawURL string
	switch r.Method {
	case http.MethodPost:
		w.Header().Set("Cache-Control", "private, no-store")
		var input struct {
			URL string `json:"url"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if r.URL.RawQuery != "" || dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "Invalid preview request", http.StatusBadRequest)
			return
		}
		rawURL = strings.TrimSpace(input.URL)
	case http.MethodGet:
		rawURL = strings.TrimSpace(r.URL.Query().Get("url"))
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if rawURL == "" {
		http.Error(w, "Query parameter 'url' is required", http.StatusBadRequest)
		return
	}

	// 1. Validasi panjang & skema URL
	if len(rawURL) > 2048 {
		http.Error(w, "URL is too long", http.StatusBadRequest)
		return
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Hostname() == "" || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		http.Error(w, "Invalid URL scheme (only http and https allowed)", http.StatusBadRequest)
		return
	}

	// 2. Cek Cache (Redis / In-Memory) SEBELUM DNS lookup agar cache hit tidak membebani resolver
	cacheKey := "wuzz:preview:" + hashMD5(rawURL)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	if !personal && h.broker != nil {
		if cachedJSON, err := h.broker.Get(ctx, cacheKey); err == nil && cachedJSON != "" {
			var cachedPreview LinkPreview
			if err := json.Unmarshal([]byte(cachedJSON), &cachedPreview); err == nil && cachedPreview.Title != "" {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Cache", "HIT")
				_, _ = w.Write([]byte(cachedJSON))
				return
			}
		}
	}

	// 3. Rate limit per user SEBELUM DNS lookup pada cache MISS (cegah probing DNS internal tanpa batas)
	limitKey := ratelimit.GetClientIP(r)
	if claims, ok := auth.GetUserFromContext(r.Context()); ok && claims != nil && claims.UserID != "" {
		limitKey = claims.UserID
	}
	if h.limiter != nil && !h.limiter.Allow(limitKey) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Too many link preview requests", http.StatusTooManyRequests)
		return
	}

	// 4. Proteksi SSRF (tanpa membocorkan detail error DNS internal ke klien)
	if err := isSafeHost(parsedURL.Hostname()); err != nil {
		http.Error(w, "URL host is not permitted", http.StatusForbidden)
		return
	}

	// 5. Scrape metadata dari URL
	preview, err := h.fetchAndExtract(ctx, rawURL)
	if err != nil {
		http.Error(w, "Failed to scrape link preview", http.StatusBadGateway)
		return
	}

	// Existing clients must also receive a text-only personal preview.
	if personal {
		preview.Image = ""
		preview.Favicon = ""
	}

	// 6. Simpan hasil ke Cache hanya jika Title valid (TTL 24 jam)
	previewJSON, err := json.Marshal(preview)
	if !personal && err == nil && preview.Title != "" && h.broker != nil {
		_ = h.broker.Set(ctx, cacheKey, string(previewJSON), 24*time.Hour)
	}

	w.Header().Set("Content-Type", "application/json")
	if personal {
		w.Header().Set("X-Cache", "BYPASS")
	} else {
		w.Header().Set("X-Cache", "MISS")
	}
	_, _ = w.Write(previewJSON)
}

// fetchAndExtract mengambil metadata OpenGraph / oEmbed dari URL.
func (h *LinkPreviewHandler) fetchAndExtract(ctx context.Context, targetURL string) (*LinkPreview, error) {
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return nil, err
	}

	hostLower := strings.ToLower(parsed.Hostname())

	// Dukungan YouTube oEmbed resmi (pencocokan hostname eksak, bukan strings.Contains)
	if hostLower == "youtube.com" || strings.HasSuffix(hostLower, ".youtube.com") || hostLower == "youtu.be" {
		if ytPreview, ytErr := h.fetchYouTubeOEmbed(ctx, targetURL); ytErr == nil && ytPreview != nil {
			return ytPreview, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}

	// Gunakan WhatsApp/Facebook Crawler User-Agent yang diakui universal oleh web servers
	req.Header.Set("User-Agent", "facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,id;q=0.8")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http fetch error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, fmt.Errorf("remote returned HTTP %d", resp.StatusCode)
	}

	if ct := strings.ToLower(resp.Header.Get("Content-Type")); ct != "" &&
		!strings.Contains(ct, "text/html") && !strings.Contains(ct, "application/xhtml") {
		return nil, errors.New("remote content is not HTML")
	}

	// Batasi pembacaan body maks 512KB untuk mencegah memory exhaustion
	limitReader := io.LimitReader(resp.Body, 512*1024)
	bodyBytes, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, fmt.Errorf("failed to read body: %w", err)
	}

	bodyStr := string(bodyBytes)
	baseURL, _ := url.Parse(targetURL)

	preview := &LinkPreview{
		URL: targetURL,
	}

	// Ekstrak Title (og:title -> <title>)
	if match := extractMatch(ogTitleRegex, bodyStr); match != "" {
		preview.Title = cleanText(match)
	} else if match := extractMatch(htmlTitleRegex, bodyStr); match != "" {
		preview.Title = cleanText(match)
	}

	// Ekstrak Description (og:description -> meta description)
	if match := extractMatch(ogDescRegex, bodyStr); match != "" {
		preview.Description = cleanText(match)
	}

	// Ekstrak Image (og:image)
	if match := extractMatch(ogImageRegex, bodyStr); match != "" {
		preview.Image = resolveRelativeURL(baseURL, cleanText(match))
	}

	// Ekstrak Site Name (og:site_name -> fallback host)
	if match := extractMatch(ogSiteNameRegex, bodyStr); match != "" {
		preview.SiteName = cleanText(match)
	} else if baseURL != nil {
		preview.SiteName = baseURL.Hostname()
	}

	// Ekstrak Favicon
	if match := extractMatch(faviconRegex, bodyStr); match != "" {
		preview.Favicon = resolveRelativeURL(baseURL, cleanText(match))
	} else if baseURL != nil {
		preview.Favicon = fmt.Sprintf("%s://%s/favicon.ico", baseURL.Scheme, baseURL.Host)
	}

	// Hanya http/https yang boleh diteruskan ke klien (cegah javascript:/file:/data:)
	preview.Image = safeAssetURL(preview.Image)
	preview.Favicon = safeAssetURL(preview.Favicon)
	preview.Title = truncateRunes(preview.Title, 200)
	preview.Description = truncateRunes(preview.Description, 300)
	preview.SiteName = truncateRunes(preview.SiteName, 100)

	return preview, nil
}

// safeAssetURL mengembalikan "" jika URL bukan http/https absolut berhost atau terlalu panjang.
func safeAssetURL(raw string) string {
	if raw == "" || len(raw) > 2048 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return raw
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// validateIP mendelegasikan ke netutil.ValidateIP (mencakup blok IPv4 + IPv6 transisi/reserved).
func validateIP(ip net.IP) error {
	return netutil.ValidateIP(ip)
}

// safeDialContext mendelegasikan ke netutil.SafeDialContext (IP pinning anti DNS Rebinding / TOCTOU SSRF).
func safeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return netutil.SafeDialContext(dialer)
}

// isSafeHost mendelegasikan ke netutil.IsSafeHost.
func isSafeHost(hostname string) error {
	return netutil.IsSafeHost(hostname)
}

func extractMatch(re *regexp.Regexp, s string) string {
	matches := re.FindStringSubmatch(s)
	if len(matches) == 0 {
		return ""
	}
	for i := 1; i < len(matches); i++ {
		if matches[i] != "" {
			return matches[i]
		}
	}
	return ""
}

func cleanText(s string) string {
	decoded := html.UnescapeString(s)
	return strings.TrimSpace(decoded)
}

func resolveRelativeURL(base *url.URL, target string) string {
	if target == "" || base == nil {
		return target
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return target
	}
	return base.ResolveReference(parsed).String()
}

type youTubeOEmbedResponse struct {
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	ThumbnailURL string `json:"thumbnail_url"`
	ProviderName string `json:"provider_name"`
}

func (h *LinkPreviewHandler) fetchYouTubeOEmbed(ctx context.Context, targetURL string) (*LinkPreview, error) {
	oembedURL := fmt.Sprintf("https://www.youtube.com/oembed?url=%s&format=json", url.QueryEscape(targetURL))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, oembedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("youtube oembed status %d", resp.StatusCode)
	}

	var yt youTubeOEmbedResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&yt); err != nil {
		return nil, err
	}

	if yt.Title == "" {
		return nil, errors.New("empty youtube title")
	}

	desc := yt.AuthorName
	if desc != "" {
		desc = fmt.Sprintf("Video oleh %s di YouTube", desc)
	}

	siteName := yt.ProviderName
	if siteName == "" {
		siteName = "YouTube"
	}

	return &LinkPreview{
		URL:         targetURL,
		Title:       truncateRunes(yt.Title, 200),
		Description: truncateRunes(desc, 300),
		Image:       safeAssetURL(yt.ThumbnailURL),
		SiteName:    truncateRunes(siteName, 100),
		Favicon:     "https://www.youtube.com/favicon.ico",
	}, nil
}

func hashMD5(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}
