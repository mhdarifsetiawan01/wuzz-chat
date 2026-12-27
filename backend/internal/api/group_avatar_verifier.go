package api

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type r2HeadReader interface {
	OwnsURL(rawURL string) bool
	ReadObjectHead(ctx context.Context, publicURL string, maxBytes int64) ([]byte, error)
}

type uploadTicketOwnerLookup interface {
	GetTicketOwner(ctx context.Context, publicURL string) (*store.UploadTicketOwner, error)
}

// R2GroupAvatarVerifier memverifikasi avatar grup yang diunggah ke R2:
// (1) wajib berasal dari origin R2 sendiri (tolak URL eksternal/SSRF/tracking),
// (2) bila tercatat di upload_tickets, wajib milik actor & tenant sama dengan purpose avatar/kosong,
// (3) 512 byte pertama objek R2 wajib lulus magic bytes gambar statis.
type R2GroupAvatarVerifier struct {
	r2      r2HeadReader
	tickets uploadTicketOwnerLookup
}

// NewR2GroupAvatarVerifier membuat verifier avatar grup untuk GroupService.
func NewR2GroupAvatarVerifier(r2 *storage.R2Storage, tickets *store.UploadTicketStore) *R2GroupAvatarVerifier {
	if r2 == nil {
		return nil
	}
	return &R2GroupAvatarVerifier{r2: r2, tickets: tickets}
}

func (v *R2GroupAvatarVerifier) VerifyGroupAvatar(ctx context.Context, actorUserID, actorTenantID, avatarURL string) error {
	if v == nil || v.r2 == nil {
		return nil
	}
	trimmed := strings.TrimSpace(avatarURL)
	if trimmed == "" || strings.HasPrefix(trimmed, "emoji:") {
		return nil
	}
	if !v.r2.OwnsURL(trimmed) {
		return fmt.Errorf("foto grup wajib diunggah melalui layanan media WuzzChat")
	}

	// Tolak query string, fragment, double-slash, atau trailing slash sebelum lookup upload_tickets
	// agar penyerang tidak dapat membypass GetTicketOwner (exact match public_url) memakai "?x=1" atau "#x".
	u, err := url.Parse(trimmed)
	if err != nil || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Path, "//") || strings.HasSuffix(u.Path, "/") {
		return fmt.Errorf("URL foto grup tidak valid")
	}
	ext := strings.ToLower(filepath.Ext(u.Path))
	if !avatarImageExts[ext] {
		return fmt.Errorf("ekstensi foto grup tidak didukung")
	}

	if v.tickets != nil {
		owner, err := v.tickets.GetTicketOwner(ctx, trimmed)
		if err != nil {
			return fmt.Errorf("gagal memverifikasi kepemilikan foto grup: %w", err)
		}
		if owner != nil {
			effTenant := strings.TrimSpace(actorTenantID)
			if effTenant == "" {
				effTenant = "default"
			}
			ownerTenant := strings.TrimSpace(owner.TenantID)
			if ownerTenant == "" {
				ownerTenant = "default"
			}
			if owner.UserID != "" && actorUserID != "" && owner.UserID != actorUserID {
				return fmt.Errorf("foto grup tidak dapat memakai media milik pengguna lain")
			}
			if ownerTenant != effTenant {
				return fmt.Errorf("foto grup tidak sesuai tenant")
			}
			if owner.Purpose != "" && owner.Purpose != uploadPurposeAvatar {
				return fmt.Errorf("media ini bukan unggahan foto avatar")
			}
		}
	}

	verCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	head, err := v.r2.ReadObjectHead(verCtx, trimmed, 512)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			return fmt.Errorf("berkas foto grup tidak ditemukan di penyimpanan")
		}
		return fmt.Errorf("gagal memverifikasi berkas foto grup: %w", err)
	}
	if !ValidateAvatarImageMagicBytes(ext, head) {
		return fmt.Errorf("isi berkas foto grup bukan gambar statis yang valid")
	}
	return nil
}
