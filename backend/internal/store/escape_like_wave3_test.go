package store

import (
	"testing"
)

func TestWave3_EscapeLikePatternAndStarValueBound(t *testing.T) {
	if got := escapeLikePattern(`a%b_c\d`); got != `a\%b\_c\\d` {
		t.Fatalf("escapeLikePattern salah: got %q", got)
	}

	s := DefaultStarSettings()
	s.StarValueMinor = 1_000_001
	if err := s.validate(); err == nil {
		t.Fatalf("StarValueMinor > 1_000_000 wajib ditolak")
	}
	s.StarValueMinor = 1_000_000
	if err := s.validate(); err != nil {
		t.Fatalf("StarValueMinor == 1_000_000 harus lolos, got %v", err)
	}
}
