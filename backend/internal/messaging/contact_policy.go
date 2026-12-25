package messaging

import (
	"context"
	"strings"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// DMContactRepository is optional during the staged cutover. The SQL adapter
// shares the same store/transaction protocol with WS sends and P2 block.
type DMContactRepository interface {
	DMContactPolicyEnabled() bool
	RevokeReplyPermission(context.Context, string, string, string) error
	ClearOwnConversation(context.Context, string, string, string) error
}

func (s *MessageService) RevokeReplyPermission(ctx context.Context, room, actor string) error {
	repo, ok := s.msgRepo.(DMContactRepository)
	if !ok || !repo.DMContactPolicyEnabled() {
		return store.ErrContactUnavailable
	}
	if strings.TrimSpace(room) == "" {
		return ErrBadRequest
	}
	return repo.RevokeReplyPermission(ctx, tenantshared.MustFromContext(ctx).TenantID(), room, actor)
}
