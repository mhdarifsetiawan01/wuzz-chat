package netutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

var (
	blockedIPv4Nets = parseCIDRs([]string{
		"0.0.0.0/8",     // "This network" (RFC 1122)
		"100.64.0.0/10", // Carrier-Grade NAT (RFC 6598)
		"192.0.0.0/24",  // IETF Protocol Assignments
		"198.18.0.0/15", // Benchmarking (RFC 2544)
		"240.0.0.0/4",   // Reserved (RFC 1112)
	})
	blockedIPv6Nets = parseCIDRs([]string{
		"::/96",         // IPv4-compatible IPv6 (deprecated, e.g. ::127.0.0.1)
		"::ffff:0:0/96", // IPv4-mapped (handled before this via To4; kept as defense-in-depth)
		"64:ff9b::/96",  // NAT64 well-known prefix (RFC 6052)
		"64:ff9b:1::/48",
		"fec0::/10",    // Site-local (deprecated RFC 3879)
		"2002::/16",    // 6to4 (can embed private IPv4)
		"2001::/32",    // Teredo (can embed private IPv4)
		"100::/64",     // Discard-only prefix (RFC 6666)
		"2001:db8::/32",
	})
	metadataIP = net.ParseIP("169.254.169.254")
)

func parseCIDRs(cidrs []string) []*net.IPNet {
	nets := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		if _, n, err := net.ParseCIDR(c); err == nil {
			nets = append(nets, n)
		}
	}
	return nets
}

// ValidateIP memeriksa apakah alamat IP aman untuk koneksi outbound server-side.
// Memblokir loopback, RFC1918/RFC4193 private, link-local/cloud metadata, CGNAT,
// multicast, unspecified, serta prefix IPv6 transisi/reserved.
func ValidateIP(ip net.IP) error {
	if ip == nil {
		return errors.New("nil IP address")
	}

	// Unwrap IPv4-mapped IPv6 (mis. ::ffff:127.0.0.1 -> 127.0.0.1, ::ffff:8.8.8.8 -> 8.8.8.8)
	if ip4 := ip.To4(); ip4 != nil {
		if ip4.IsLoopback() {
			return errors.New("loopback IP address not allowed (127.0.0.0/8)")
		}
		if ip4.IsPrivate() {
			return errors.New("private IP subnet not allowed (RFC 1918)")
		}
		if ip4.IsLinkLocalUnicast() || ip4.IsLinkLocalMulticast() {
			return errors.New("link-local IP address not allowed (169.254.0.0/16)")
		}
		if ip4.IsUnspecified() {
			return errors.New("unspecified IP address not allowed (0.0.0.0)")
		}
		if ip4.Equal(metadataIP) {
			return errors.New("cloud metadata endpoint not allowed")
		}
		if ip4.IsMulticast() {
			return errors.New("multicast IP address not allowed")
		}
		for _, n := range blockedIPv4Nets {
			if n.Contains(ip4) {
				return errors.New("reserved/CGNAT/benchmark IP range not allowed")
			}
		}
		return nil
	}

	// Pure 16-byte IPv6
	if ip.IsLoopback() {
		return errors.New("loopback IP address not allowed (::1)")
	}
	if ip.IsPrivate() {
		return errors.New("private IP subnet not allowed (RFC 4193)")
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return errors.New("link-local IP address not allowed (fe80::/10)")
	}
	if ip.IsUnspecified() {
		return errors.New("unspecified IP address not allowed (::)")
	}
	if ip.IsMulticast() {
		return errors.New("multicast IP address not allowed")
	}
	for _, n := range blockedIPv6Nets {
		if n.Contains(ip) {
			return errors.New("IPv6 transition/reserved IP range not allowed")
		}
	}
	return nil
}

// IsSafeHost memeriksa apakah hostname aman dan tidak meresolusi ke IP privat/internal.
func IsSafeHost(hostname string) error {
	if hostname == "" {
		return errors.New("empty hostname")
	}

	hostLower := strings.ToLower(hostname)
	if hostLower == "localhost" || strings.HasSuffix(hostLower, ".local") {
		return errors.New("localhost/local addresses not allowed")
	}

	if ip := net.ParseIP(hostname); ip != nil {
		return ValidateIP(ip)
	}

	ips, err := net.LookupIP(hostname)
	if err != nil {
		return fmt.Errorf("dns resolution failed: %w", err)
	}
	if len(ips) == 0 {
		return errors.New("no IP address found for host")
	}

	for _, ip := range ips {
		if err := ValidateIP(ip); err != nil {
			return err
		}
	}
	return nil
}

// SafeDialContext membuat DialContext yang memvalidasi setiap IP tepat saat dial TCP
// dan mem-pin koneksi ke IP terverifikasi untuk mencegah DNS Rebinding / TOCTOU SSRF.
func SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}

		hostLower := strings.ToLower(host)
		if hostLower == "localhost" || strings.HasSuffix(hostLower, ".local") {
			return nil, errors.New("localhost/local addresses not allowed")
		}

		if ip := net.ParseIP(host); ip != nil {
			if err := ValidateIP(ip); err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, addr)
		}

		ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if err != nil {
			return nil, fmt.Errorf("dns lookup failed: %w", err)
		}
		if len(ips) == 0 {
			return nil, errors.New("no IP address found for host")
		}

		var targetIP net.IP
		for _, ip := range ips {
			if err := ValidateIP(ip); err != nil {
				return nil, fmt.Errorf("ip %s is forbidden: %w", ip.String(), err)
			}
			if targetIP == nil {
				targetIP = ip
			}
		}

		targetAddr := net.JoinHostPort(targetIP.String(), port)
		return dialer.DialContext(ctx, network, targetAddr)
	}
}

// NewSafeHTTPClient mengembalikan http.Client dengan IP-pinned SafeDialContext,
// tanpa env proxy bypass, timeout eksplisit, dan kontrol redirect opsional.
func NewSafeHTTPClient(timeout time.Duration, allowRedirects bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
	}
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                 nil, // jangan bypass SSRF dialer lewat HTTP_PROXY/HTTPS_PROXY
			DialContext:           SafeDialContext(dialer),
			TLSHandshakeTimeout:   timeout,
			ResponseHeaderTimeout: timeout,
			MaxIdleConns:          50,
			IdleConnTimeout:       60 * time.Second,
		},
	}
	if !allowRedirects {
		client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return client
}
