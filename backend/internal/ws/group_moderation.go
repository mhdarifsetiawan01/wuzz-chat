package ws

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// GroupModerationChecker memvalidasi izin kirim pesan & status bisu pada grup (grp_) dan forum topik (sub_).
type GroupModerationChecker interface {
	CheckGroupSendPermission(ctx context.Context, roomID, userID, content, mediaURL string) (allowed bool, code string, message string, retryAfterSec int)
}

var (
	wsLinkURLRe    = regexp.MustCompile(`(?i)(https?://\S+|www\.\S+|t\.me/\S+|wa\.me/\S+)`)
	wsLinkDomainRe = regexp.MustCompile(`(?i)(^|[\s(])([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.(?:com|id|net|org|io|co|xyz|me|gg|link|ly|app|dev|site|online|info|biz|tv|cc|store|shop|vip|top)(?:/\S*)?)`)
)

// ContainsLink mendeteksi apakah teks mengandung tautan/URL yang perlu dibatasi saat send_links=false.
func ContainsLink(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.HasPrefix(trimmed, "e2ee:") {
		return false
	}
	if wsLinkURLRe.MatchString(trimmed) {
		return true
	}
	return wsLinkDomainRe.MatchString(trimmed)
}

const (
	slowModeMaxEntries = 20000
	slowModeEvictAge   = 10 * time.Minute
)

// StoreGroupModerationChecker menegakkan mute per-member (grp_ & sub_) dan izin member grup induk (grp_).
type StoreGroupModerationChecker struct {
	permStore *store.GroupPermissionStore
	now       func() time.Time

	mu               sync.Mutex
	slowModeLastSent map[string]time.Time
}

// NewStoreGroupModerationChecker membuat checker moderasi grup berbasis GroupPermissionStore.
func NewStoreGroupModerationChecker(ps *store.GroupPermissionStore) *StoreGroupModerationChecker {
	return &StoreGroupModerationChecker{
		permStore:        ps,
		now:              func() time.Time { return time.Now().UTC() },
		slowModeLastSent: make(map[string]time.Time),
	}
}

// SetNowFunc mengganti sumber waktu (khusus unit test deterministik).
func (c *StoreGroupModerationChecker) SetNowFunc(fn func() time.Time) {
	if fn != nil {
		c.now = fn
	}
}

func formatMuteRemainingID(now time.Time, st *store.MemberMuteStatus) string {
	if st == nil {
		return ""
	}
	if st.IsPermanent || st.MutedUntil == nil {
		return "permanen"
	}
	rem := st.MutedUntil.Sub(now)
	if rem <= time.Minute {
		return "kurang dari 1 menit lagi"
	}
	if rem < time.Hour {
		return fmt.Sprintf("%d menit lagi", int(math.Ceil(rem.Minutes())))
	}
	if rem < 24*time.Hour {
		return fmt.Sprintf("%d jam lagi", int(math.Ceil(rem.Hours())))
	}
	days := int(math.Ceil(rem.Hours() / 24))
	return fmt.Sprintf("%d hari lagi", days)
}

func (c *StoreGroupModerationChecker) checkMute(ctx context.Context, parentGroupID, userID string) (bool, string) {
	st, err := c.permStore.GetMemberMuteStatus(ctx, parentGroupID, userID)
	if err != nil || st == nil || !st.IsMuted {
		return false, ""
	}
	remText := formatMuteRemainingID(c.now().UTC(), st)
	msg := fmt.Sprintf("Anda sedang dibisukan di grup ini (%s).", remText)
	if st.Reason != "" {
		msg = fmt.Sprintf("Anda sedang dibisukan di grup ini (%s). Alasan: %s", remText, st.Reason)
	}
	return true, msg
}

// CheckGroupSendPermission memeriksa izin kirim pesan di grup induk (grp_) dan forum topik (sub_).
func (c *StoreGroupModerationChecker) CheckGroupSendPermission(ctx context.Context, roomID, userID, content, mediaURL string) (bool, string, string, int) {
	if c == nil || c.permStore == nil {
		return true, "", "", 0
	}
	isMainGroup := strings.HasPrefix(roomID, "grp_")
	isSubGroup := strings.HasPrefix(roomID, "sub_")
	if !isMainGroup && !isSubGroup {
		return true, "", "", 0
	}

	parentGroupID, err := c.permStore.ResolveParentGroupID(ctx, roomID)
	if err != nil || parentGroupID == "" {
		return true, "", "", 0
	}

	// 1. Cek pembisuan member (berlaku di grp_ DAN sub_ di bawah grup induk)
	if muted, errMsg := c.checkMute(ctx, parentGroupID, userID); muted {
		return false, "member_muted", errMsg, 0
	}

	// 2. Izin grup induk (send_messages, send_media, send_links, slow_mode_seconds) hanya berlaku di grp_
	if !isMainGroup {
		return true, "", "", 0
	}

	role, _, err := c.permStore.EffectiveAdminPermissions(ctx, parentGroupID, userID)
	if err != nil || role == "creator" || role == "admin" {
		return true, "", "", 0
	}

	perms, err := c.permStore.Get(ctx, parentGroupID)
	if err != nil || perms == nil {
		return true, "", "", 0
	}

	if !perms.Member.SendMessages {
		return false, "send_messages_disabled", "Hanya Admin yang dapat mengirim pesan di grup ini.", 0
	}
	if !perms.Member.SendMedia && strings.TrimSpace(mediaURL) != "" {
		return false, "send_media_disabled", "Admin membatasi pengiriman media di grup ini.", 0
	}
	if !perms.Member.SendLinks && ContainsLink(content) {
		return false, "send_links_disabled", "Admin melarang pengiriman tautan di grup ini.", 0
	}

	if perms.Member.SlowModeSeconds > 0 {
		now := c.now().UTC()
		key := roomID + ":" + userID
		c.mu.Lock()
		if last, ok := c.slowModeLastSent[key]; ok {
			elapsed := now.Sub(last)
			limit := time.Duration(perms.Member.SlowModeSeconds) * time.Second
			if elapsed < limit {
				remSec := int(math.Ceil((limit - elapsed).Seconds()))
				if remSec < 1 {
					remSec = 1
				}
				c.mu.Unlock()
				return false, "slow_mode_active", fmt.Sprintf("Mode lambat aktif. Tunggu %d detik lagi.", remSec), remSec
			}
		}
		if len(c.slowModeLastSent) >= slowModeMaxEntries {
			cutoff := now.Add(-slowModeEvictAge)
			for k, ts := range c.slowModeLastSent {
				if ts.Before(cutoff) {
					delete(c.slowModeLastSent, k)
				}
			}
		}
		c.slowModeLastSent[key] = now
		c.mu.Unlock()
	}

	return true, "", "", 0
}

// CheckGroupEditPermission memvalidasi edit pesan di grup (tolak bila dibisukan atau melanggar larangan tautan).
func (c *StoreGroupModerationChecker) CheckGroupEditPermission(ctx context.Context, roomID, userID, newContent string) (bool, string) {
	if c == nil || c.permStore == nil {
		return true, ""
	}
	isMainGroup := strings.HasPrefix(roomID, "grp_")
	isSubGroup := strings.HasPrefix(roomID, "sub_")
	if !isMainGroup && !isSubGroup {
		return true, ""
	}
	parentGroupID, err := c.permStore.ResolveParentGroupID(ctx, roomID)
	if err != nil || parentGroupID == "" {
		return true, ""
	}
	if muted, errMsg := c.checkMute(ctx, parentGroupID, userID); muted {
		return false, errMsg
	}
	if !isMainGroup {
		return true, ""
	}
	role, _, err := c.permStore.EffectiveAdminPermissions(ctx, parentGroupID, userID)
	if err != nil || role == "creator" || role == "admin" {
		return true, ""
	}
	perms, err := c.permStore.Get(ctx, parentGroupID)
	if err != nil || perms == nil {
		return true, ""
	}
	if !perms.Member.SendLinks && ContainsLink(newContent) {
		return false, "Admin melarang pengiriman tautan di grup ini."
	}
	return true, ""
}
