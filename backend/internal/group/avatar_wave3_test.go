package group

import (
	"strings"
	"testing"
)

func TestWave3_IsSafeGroupAvatarURL(t *testing.T) {
	for _, ok := range []string{
		"",
		"emoji:🚀",
		"/uploads/avatar.webp",
		"https://media.wuzzhub.id/avatar/1.webp",
		"data:image/webp;base64,UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA=",
	} {
		if !isSafeGroupAvatarURL(ok) {
			t.Fatalf("avatar valid %q seharusnya lolos", ok)
		}
	}

	for _, bad := range []string{
		"javascript:alert(1)",
		"data:image/svg+xml;base64,PHN2Zz4=",
		"file:///etc/passwd",
		"/uploads/../secret",
		"https://example.com/" + strings.Repeat("a", 2100),
		"emoji:   ",
		"https://user:pass@media.wuzzhub.id/a.jpg",
		"https://media.wuzzhub.id/a.jpg\r\nX-Inject: 1",
		"https://media.wuzzhub.id/a b.jpg",
	} {
		if isSafeGroupAvatarURL(bad) {
			t.Fatalf("avatar berbahaya %q wajib ditolak", bad)
		}
	}
}
