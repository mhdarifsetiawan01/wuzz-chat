package live

import (
	"context"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// AdminSettingsPayload menyertakan status kesiapan LiveMediaProvider selain live_settings dinamis.
type AdminSettingsPayload struct {
	Settings           store.LiveSettings `json:"settings"`
	ProviderName       string             `json:"provider_name"`
	ProviderConfigured bool               `json:"provider_configured"`
}

// GetDashboard mengembalikan data Dashboard Manajemen Streaming bagi Creator/Host.
func (s *Service) GetDashboard(ctx context.Context, actorID, tenantID string, filter store.LiveDashboardFilter) (*store.LiveDashboardData, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	return s.liveStore.GetCreatorDashboard(ctx, actorID, filter)
}

// AdminGetSettings mengembalikan seluruh konfigurasi live_settings dan status media provider.
func (s *Service) AdminGetSettings(ctx context.Context) (*AdminSettingsPayload, error) {
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	provName := ""
	provOK := false
	if s.provider != nil {
		provName = s.provider.Name()
		provOK = s.provider.Configured()
	}
	return &AdminSettingsPayload{
		Settings:           cfg,
		ProviderName:       provName,
		ProviderConfigured: provOK,
	}, nil
}

// AdminUpdateSettings memvalidasi dan menyimpan konfigurasi live_settings secara dinamis.
func (s *Service) AdminUpdateSettings(ctx context.Context, actorID string, next store.LiveSettings) (store.LiveSettings, error) {
	return s.liveStore.UpdateSettings(ctx, actorID, next)
}

// AdminListGifts mengembalikan seluruh katalog Gift (aktif maupun nonaktif).
func (s *Service) AdminListGifts(ctx context.Context) ([]store.LiveGift, error) {
	return s.liveStore.ListGifts(ctx, false)
}

// AdminUpsertGift menambah atau memperbarui satu item katalog Gift dinamis.
func (s *Service) AdminUpsertGift(ctx context.Context, g store.LiveGift) (*store.LiveGift, error) {
	return s.liveStore.UpsertGift(ctx, g)
}

// AdminDisableGift menonaktifkan (soft-delete) satu item Gift agar riwayat transaksi lama tetap utuh.
func (s *Service) AdminDisableGift(ctx context.Context, giftID string) (*store.LiveGift, error) {
	return s.liveStore.SoftDisableGift(ctx, giftID)
}

// AdminListSessions mengembalikan seluruh sesi Live global untuk monitor Web Admin /admin/live.
func (s *Service) AdminListSessions(ctx context.Context, status string, limit int) (*store.LiveAdminSessionsData, error) {
	return s.liveStore.ListAdminSessions(ctx, status, limit)
}
