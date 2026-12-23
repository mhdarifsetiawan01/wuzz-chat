package netutil

import (
	"net"
	"testing"
)

func TestValidateIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"192.0.0.1",
		"198.18.0.1",
		"240.0.0.1",
		"::1",
		"::",
		"fc00::1",
		"fe80::1",
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
		"::127.0.0.1",
		"64:ff9b::169.254.169.254",
		"64:ff9b:1::1",
		"fec0::1",
		"2002:7f00:1::1",
		"2001::1",
		"100::1",
		"2001:db8::1",
	}
	for _, s := range blocked {
		ip := net.ParseIP(s)
		if err := ValidateIP(ip); err == nil {
			t.Errorf("expected IP %s to be BLOCKED", s)
		}
	}

	allowed := []string{
		"8.8.8.8",
		"1.1.1.1",
		"::ffff:8.8.8.8",
		"2606:4700:4700::1111",
	}
	for _, s := range allowed {
		ip := net.ParseIP(s)
		if err := ValidateIP(ip); err != nil {
			t.Errorf("expected public IP %s to be ALLOWED, got error: %v", s, err)
		}
	}
}
