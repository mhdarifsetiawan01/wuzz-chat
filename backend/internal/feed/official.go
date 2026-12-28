package feed

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ─── Official Announcement Constants ─────────────────────────────────────────

const (
	OfficialCategoryRelease     = "release"
	OfficialCategoryEvent       = "event"
	OfficialCategoryMaintenance = "maintenance"
	OfficialCategoryInfo        = "info"

	OfficialMediaNone    = "none"
	OfficialMediaImages  = "images"
	OfficialMediaVideo   = "video"
	OfficialMediaYouTube = "youtube"

	MaxOfficialTitleRunes    = 140
	MaxOfficialContentRunes  = 4000
	MaxOfficialCTALabelRunes = 40
	MaxOfficialMetadataBytes = 16384
)

var youtubeIDRegex = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

var allowedYouTubeHosts = map[string]bool{
	"youtube.com":       true,
	"www.youtube.com":   true,
	"m.youtube.com":     true,
	"youtu.be":          true,
	"music.youtube.com": true,
}

var allowedVideoExts = map[string]bool{
	".mp4":  true,
	".mov":  true,
	".webm": true,
}

// ─── Official Announcement DTOs ──────────────────────────────────────────────

// OfficialCTA merepresentasikan tombol Call-To-Action opsional (wajib HTTPS).
type OfficialCTA struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// OfficialPostMetadata adalah skema JSON terstruktur di kolom feed_posts.metadata
// untuk postingan bertipe announcement.
type OfficialPostMetadata struct {
	Version          int          `json:"version"`
	Title            string       `json:"title,omitempty"`
	Category         string       `json:"category"`
	CommentsEnabled  bool         `json:"comments_enabled"`
	CTA              *OfficialCTA `json:"cta,omitempty"`
	MediaKind        string       `json:"media_kind"`
	VideoURL         string       `json:"video_url,omitempty"`
	VideoThumbURL    string       `json:"video_thumb_url,omitempty"`
	YouTubeID        string       `json:"youtube_id,omitempty"`
	PushSentAt       string       `json:"push_sent_at,omitempty"`
	EditedBy         string       `json:"edited_by,omitempty"`
	EditedByUsername string       `json:"edited_by_username,omitempty"`
}

// UpsertOfficialInput adalah payload pembuatan atau pembaruan pengumuman resmi oleh wuzz_admin.
type UpsertOfficialInput struct {
	Title           string       `json:"title"`
	Category        string       `json:"category"`
	Content         string       `json:"content"`
	IsPinned        bool         `json:"is_pinned"`
	CommentsEnabled *bool        `json:"comments_enabled,omitempty"`
	CTA             *OfficialCTA `json:"cta,omitempty"`
	MediaKind       string       `json:"media_kind"`
	MediaURLs       []string     `json:"media_urls,omitempty"`
	VideoURL        string       `json:"video_url,omitempty"`
	VideoThumbURL   string       `json:"video_thumb_url,omitempty"`
	YouTubeURL      string       `json:"youtube_url,omitempty"`
	YouTubeID       string       `json:"youtube_id,omitempty"`
	SendPush        bool         `json:"send_push,omitempty"`
}

// ─── Pure Validation & Sanitization Helpers ──────────────────────────────────

// SanitizeOfficialText membersihkan karakter kontrol berbahaya dari teks pengumuman.
func SanitizeOfficialText(raw string, allowNewline bool) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			if allowNewline {
				b.WriteRune(r)
			} else {
				b.WriteByte(' ')
			}
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// NormalizeOfficialCategory memvalidasi kategori pengumuman terhadap allowlist ketat.
func NormalizeOfficialCategory(raw string) (string, bool) {
	cat := strings.ToLower(strings.TrimSpace(raw))
	if cat == "" {
		return OfficialCategoryInfo, true
	}
	switch cat {
	case OfficialCategoryRelease, OfficialCategoryEvent, OfficialCategoryMaintenance, OfficialCategoryInfo:
		return cat, true
	default:
		return "", false
	}
}

// ExtractYouTubeID mengekstrak ID video YouTube 11-karakter dari URL resmi YouTube atau ID langsung.
func ExtractYouTubeID(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 512 {
		return "", false
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	if youtubeIDRegex.MatchString(trimmed) {
		return trimmed, true
	}

	u, err := url.Parse(trimmed)
	if err != nil || u.User != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if !allowedYouTubeHosts[host] {
		return "", false
	}

	var candidate string
	if host == "youtu.be" {
		seg := strings.Trim(u.Path, "/")
		if idx := strings.IndexByte(seg, '/'); idx >= 0 {
			seg = seg[:idx]
		}
		candidate = seg
	} else {
		p := strings.Trim(u.Path, "/")
		switch {
		case p == "watch" || strings.HasPrefix(p, "watch/"):
			candidate = u.Query().Get("v")
		case strings.HasPrefix(p, "shorts/"):
			candidate = firstPathSegment(strings.TrimPrefix(p, "shorts/"))
		case strings.HasPrefix(p, "embed/"):
			candidate = firstPathSegment(strings.TrimPrefix(p, "embed/"))
		case strings.HasPrefix(p, "live/"):
			candidate = firstPathSegment(strings.TrimPrefix(p, "live/"))
		}
	}

	if !youtubeIDRegex.MatchString(candidate) {
		return "", false
	}
	return candidate, true
}

func firstPathSegment(s string) string {
	s = strings.Trim(s, "/")
	if idx := strings.IndexByte(s, '/'); idx >= 0 {
		return s[:idx]
	}
	return s
}

// ValidateOfficialCTA memvalidasi tombol CTA agar selalu menggunakan URL https:// yang aman.
func ValidateOfficialCTA(cta *OfficialCTA) (*OfficialCTA, error) {
	if cta == nil {
		return nil, nil
	}
	label := SanitizeOfficialText(cta.Label, false)
	rawURL := strings.TrimSpace(cta.URL)
	if label == "" && rawURL == "" {
		return nil, nil
	}
	labelLen := utf8.RuneCountInString(label)
	if labelLen == 0 || labelLen > MaxOfficialCTALabelRunes {
		return nil, ErrInvalidOfficialPayload
	}
	if len(rawURL) == 0 || len(rawURL) > 1024 {
		return nil, ErrInvalidOfficialPayload
	}
	for _, r := range rawURL {
		if r < 0x20 || r == 0x7f {
			return nil, ErrInvalidOfficialPayload
		}
	}
	u, err := url.Parse(rawURL)
	if err != nil || strings.ToLower(u.Scheme) != "https" || u.Host == "" || u.User != nil {
		return nil, ErrInvalidOfficialPayload
	}
	return &OfficialCTA{
		Label: label,
		URL:   u.String(),
	}, nil
}

// ParseOfficialMetadata mem-parsing metadata pengumuman dengan nilai default aman.
func ParseOfficialMetadata(raw json.RawMessage) OfficialPostMetadata {
	meta := OfficialPostMetadata{
		Version:         1,
		Category:        OfficialCategoryInfo,
		CommentsEnabled: true,
		MediaKind:       OfficialMediaNone,
	}
	if len(raw) == 0 || !json.Valid(raw) {
		return meta
	}
	// Deteksi eksplisit apakah comments_enabled ada di JSON agar default tetap true jika tidak diset.
	var probe struct {
		CommentsEnabled *bool `json:"comments_enabled"`
	}
	_ = json.Unmarshal(raw, &probe)

	var parsed OfficialPostMetadata
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return meta
	}
	if parsed.Version <= 0 {
		parsed.Version = 1
	}
	if cat, ok := NormalizeOfficialCategory(parsed.Category); ok {
		parsed.Category = cat
	} else {
		parsed.Category = OfficialCategoryInfo
	}
	if probe.CommentsEnabled == nil {
		parsed.CommentsEnabled = true
	}
	switch parsed.MediaKind {
	case OfficialMediaNone, OfficialMediaImages, OfficialMediaVideo, OfficialMediaYouTube:
	default:
		parsed.MediaKind = OfficialMediaNone
	}
	return parsed
}

// MaskOfficialAuthor menimpa identitas author postingan announcement menjadi persona resmi
// "WuzzChat Official" dan membersihkan field audit internal (edited_by, edited_by_username, push_sent_at)
// dari metadata agar identitas pribadi admin tidak bocor ke endpoint publik.
func MaskOfficialAuthor(post *FeedPost) {
	if post == nil || post.PostType != PostTypeAnnouncement {
		return
	}
	post.UserID = OfficialAuthorID
	post.Author = FeedAuthor{
		ID:          OfficialAuthorID,
		Username:    OfficialAuthorUsername,
		DisplayName: OfficialAuthorDisplayName,
		AvatarURL:   "",
		Role:        SystemRoleWuzzOfficial,
		IsVerified:  true,
	}
	if len(post.Metadata) > 0 && json.Valid(post.Metadata) {
		meta := ParseOfficialMetadata(post.Metadata)
		meta.EditedBy = ""
		meta.EditedByUsername = ""
		meta.PushSentAt = ""
		if scrubbed, err := json.Marshal(meta); err == nil {
			post.Metadata = scrubbed
		}
	}
}

// CollectPostMediaURLs mengumpulkan seluruh URL media (gambar, video MP4/WebM, dan thumbnail)
// agar dapat dilepas secara tuntas lewat MediaReleaser saat postingan diedit atau dihapus.
func CollectPostMediaURLs(post *FeedPost) []string {
	if post == nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, u := range post.MediaURLs {
		add(u)
	}
	if post.PostType == PostTypeAnnouncement {
		meta := ParseOfficialMetadata(post.Metadata)
		add(meta.VideoURL)
		add(meta.VideoThumbURL)
	}
	return out
}

func isSafeVideoURL(raw string) bool {
	if len(raw) == 0 || len(raw) > 2048 {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(raw, "/uploads/") {
		return !strings.Contains(raw, "..") && allowedVideoExts[strings.ToLower(filepath.Ext(strings.SplitN(raw, "?", 2)[0]))]
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return allowedVideoExts[strings.ToLower(filepath.Ext(u.Path))]
}
