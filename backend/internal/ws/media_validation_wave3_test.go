package ws

import "testing"

func TestWave3_WSMediaValidationHelpers(t *testing.T) {
	if !isSafeWSMediaURL("https://media.wuzzhub.id/img/a.webp") {
		t.Fatalf("URL https valid harus lolos")
	}
	if !isSafeWSMediaURL("/uploads/abc.png") {
		t.Fatalf("URL /uploads/ lokal valid harus lolos")
	}
	for _, bad := range []string{
		"javascript:alert(1)",
		"data:image/svg+xml,<svg>",
		"file:///etc/passwd",
		"//evil.example/a.png",
		"https://evil.example/a\nb.png",
	} {
		if isSafeWSMediaURL(bad) {
			t.Fatalf("URL berbahaya %q wajib ditolak", bad)
		}
	}
	if !isAllowedWSMediaType("image") || !isAllowedWSMediaType("") {
		t.Fatalf("tipe media sah harus lolos")
	}
	if isAllowedWSMediaType("html") {
		t.Fatalf("tipe media html wajib ditolak")
	}
	if got := sanitizeWSFileName("a\x00b\nc.pdf"); got != "abc.pdf" {
		t.Fatalf("sanitizeWSFileName salah: %q", got)
	}
}
