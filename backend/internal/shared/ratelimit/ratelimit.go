// Package ratelimit menyediakan sliding window rate limiter berbasis IP dan username
// untuk perlindungan Anti-DDoS dan Anti-Brute-Force.
package ratelimit

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const maxRateLimitKeys = 10000

var (
	trustedProxyMu     sync.RWMutex
	trustedProxyCIDRs  = parseTrustedCIDRs([]string{"127.0.0.1/32", "::1/128", "172.16.0.0/12", "10.0.0.0/8"})
	trustedProxyHeader = "X-Real-IP"
)

func parseTrustedCIDRs(cidrs []string) []*net.IPNet {
	nets := make([]*net.IPNet, 0, len(cidrs))
	for _, raw := range cidrs {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		if _, ipNet, err := net.ParseCIDR(c); err == nil {
			nets = append(nets, ipNet)
		}
	}
	return nets
}

// ConfigureTrustedProxies mengatur daftar CIDR reverse proxy tepercaya dan satu header IP kanonik
// (mis. X-Real-IP untuk Nginx VPS) agar klien tidak dapat memalsukan CF-Connecting-IP/X-Forwarded-For.
func ConfigureTrustedProxies(cidrs []string, header string) {
	trustedProxyMu.Lock()
	defer trustedProxyMu.Unlock()
	if len(cidrs) > 0 {
		trustedProxyCIDRs = parseTrustedCIDRs(cidrs)
	} else {
		trustedProxyCIDRs = nil
	}
	trustedProxyHeader = strings.TrimSpace(header)
}

func isFromTrustedProxy(remoteIP net.IP) bool {
	if remoteIP == nil {
		return false
	}
	trustedProxyMu.RLock()
	nets := trustedProxyCIDRs
	trustedProxyMu.RUnlock()
	for _, n := range nets {
		if n.Contains(remoteIP) {
			return true
		}
	}
	return false
}

// IPRateLimiter mengimplementasikan sliding window rate limiter berbasis alamat IP.
type IPRateLimiter struct {
	mu          sync.Mutex
	requests    map[string][]time.Time
	limit       int
	window      time.Duration
	lastCleanup time.Time
}

// NewIPRateLimiter membuat rate limiter baru dengan limit N request per window waktu.
func NewIPRateLimiter(limit int, window time.Duration) *IPRateLimiter {
	return &IPRateLimiter{
		requests:    make(map[string][]time.Time),
		limit:       limit,
		window:      window,
		lastCleanup: time.Now(),
	}
}

// Allow memeriksa apakah IP diizinkan membuat request baru.
func (rl *IPRateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()

	// Bersihkan riwayat lama secara berkala
	if now.Sub(rl.lastCleanup) > rl.window*2 {
		for k, timestamps := range rl.requests {
			var valid []time.Time
			for _, t := range timestamps {
				if now.Sub(t) <= rl.window {
					valid = append(valid, t)
				}
			}
			if len(valid) == 0 {
				delete(rl.requests, k)
			} else {
				rl.requests[k] = valid
			}
		}
		rl.lastCleanup = now
	}

	// Filter timestamp request dalam window aktif
	var recent []time.Time
	for _, t := range rl.requests[ip] {
		if now.Sub(t) <= rl.window {
			recent = append(recent, t)
		}
	}

	if len(recent) >= rl.limit {
		rl.requests[ip] = recent
		return false
	}

	// Pastikan kapasitas map tetap terbatas untuk mencegah OOM akibat rotasi IP/key massal.
	if _, exists := rl.requests[ip]; !exists && len(rl.requests) >= maxRateLimitKeys {
		for k, timestamps := range rl.requests {
			var valid []time.Time
			for _, t := range timestamps {
				if now.Sub(t) <= rl.window {
					valid = append(valid, t)
				}
			}
			if len(valid) == 0 {
				delete(rl.requests, k)
			} else {
				rl.requests[k] = valid
			}
		}
		rl.lastCleanup = now
		if len(rl.requests) >= maxRateLimitKeys {
			for k := range rl.requests {
				delete(rl.requests, k)
				break
			}
		}
	}

	recent = append(recent, now)
	rl.requests[ip] = recent
	return true
}

// GetClientIP mengekstrak IP client secara aman: hanya mempercayai TRUSTED_PROXY_HEADER
// bila TCP RemoteAddr berada di dalam TRUSTED_PROXY_CIDRS (mencegah bypass via header spoofed).
func GetClientIP(r *http.Request) string {
	remoteHost := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		remoteHost = host
	}
	remoteIP := net.ParseIP(strings.TrimSpace(remoteHost))

	trustedProxyMu.RLock()
	headerName := trustedProxyHeader
	trustedProxyMu.RUnlock()

	if isFromTrustedProxy(remoteIP) && headerName != "" {
		rawHeader := strings.TrimSpace(r.Header.Get(headerName))
		if rawHeader != "" {
			if strings.EqualFold(headerName, "X-Forwarded-For") {
				parts := strings.Split(rawHeader, ",")
				rawHeader = strings.TrimSpace(parts[0])
			}
			if parsed := net.ParseIP(rawHeader); parsed != nil {
				return parsed.String()
			}
		}
	}

	if remoteIP != nil {
		return remoteIP.String()
	}
	return strings.TrimSpace(remoteHost)
}

// RateLimitMiddleware membungkus handler dengan rate limiter HTTP 429 berbasis IP (Legacy/Simple).
func RateLimitMiddleware(limiter *IPRateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := GetClientIP(r)
			if !limiter.Allow(ip) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"Terlalu banyak permintaan. Silakan coba beberapa saat lagi."}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// DualTierRateLimiter menggabungkan rate limit per-IP (anti-DDoS) dan per-Username (anti-brute-force).
type DualTierRateLimiter struct {
	ipLimiter   *IPRateLimiter
	userLimiter *IPRateLimiter
}

// NewDualTierRateLimiter membuat rate limiter bertingkat baru.
// ipLimit: batas request per IP (misal 100/menit)
// userLimit: batas request per username (misal 15/menit)
func NewDualTierRateLimiter(ipLimit, userLimit int, window time.Duration) *DualTierRateLimiter {
	return &DualTierRateLimiter{
		ipLimiter:   NewIPRateLimiter(ipLimit, window),
		userLimiter: NewIPRateLimiter(userLimit, window),
	}
}

// Allow memeriksa apakah kombinasi IP dan Username diizinkan.
func (d *DualTierRateLimiter) Allow(ip, username string) (bool, string) {
	if !d.ipLimiter.Allow(ip) {
		return false, "ip"
	}
	if username != "" {
		normalizedUser := strings.ToLower(strings.TrimSpace(username))
		if !d.userLimiter.Allow(normalizedUser) {
			return false, "user"
		}
	}
	return true, ""
}

// ExtractUsernameFromBody mencoba mengekstrak field "username" dari JSON body request
// tanpa merusak stream body untuk handler berikutnya.
func ExtractUsernameFromBody(r *http.Request) string {
	if r.Body == nil || r.Method != http.MethodPost {
		return ""
	}

	// Batasi pembacaan maksimal 4KB untuk mencegah memory exhaustion
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil || len(bodyBytes) == 0 {
		return ""
	}

	// Kembalikan r.Body agar dapat dibaca kembali oleh handler berikutnya
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	var payload struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(bodyBytes, &payload); err == nil && payload.Username != "" {
		return payload.Username
	}

	return ""
}

// DualRateLimitMiddleware membungkus handler dengan perlindungan rate limit IP + Username.
func DualRateLimitMiddleware(limiter *DualTierRateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := GetClientIP(r)
			username := ExtractUsernameFromBody(r)

			allowed, reason := limiter.Allow(ip, username)
			if !allowed {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)

				if reason == "user" {
					_, _ = w.Write([]byte(`{"error":"Terlalu banyak percobaan pada akun ini. Silakan coba lagi setelah 1 menit."}`))
				} else {
					_, _ = w.Write([]byte(`{"error":"Terlalu banyak permintaan dari jaringan ini. Silakan coba beberapa saat lagi."}`))
				}
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
