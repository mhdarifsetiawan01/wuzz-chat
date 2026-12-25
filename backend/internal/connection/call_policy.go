package connection

import (
	"context"
	"errors"
	"strings"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

// CallRepository evaluates current recipient policy, independently of DM rights.
type CallRepository interface {
	PrepareCall(context.Context, string, string, string) (string, error)
	AuthorizeCall(context.Context, string, string, string) error
}

type CallService struct{ repo CallRepository }

func NewCallService(repo CallRepository) *CallService { return &CallService{repo: repo} }

func (s *CallService) Prepare(ctx context.Context, actor, target string) (string, error) {
	if actor == "" || target == "" || actor == target || len(target) > 128 || strings.TrimSpace(target) != target {
		return "", ErrInvalidFollow
	}
	if s == nil || s.repo == nil {
		return "", ErrContactUnavailable
	}
	return s.repo.PrepareCall(ctx, tenantshared.MustFromContext(ctx).TenantID(), actor, target)
}

// IsCallAllowed satisfies the signaling checker. Only generic codes cross the
// transport boundary; neither recipient privacy nor block ownership is exposed.
func (s *CallService) IsCallAllowed(ctx context.Context, tenant, caller, room string) (bool, string) {
	if s == nil || s.repo == nil {
		return false, "CONTACT_POLICY_UNAVAILABLE"
	}
	if caller == "" || !strings.HasPrefix(room, "dm_") || len(room) > 128 {
		return false, "NOT_FOUND"
	}
	if tenant == "" {
		tenant = tenantshared.DefaultTenantID
	}
	err := s.repo.AuthorizeCall(ctx, tenant, caller, room)
	switch {
	case err == nil:
		return true, ""
	case errors.Is(err, ErrConnectionNotFound):
		return false, "NOT_FOUND"
	case errors.Is(err, ErrContactRestricted):
		return false, "CONTACT_RESTRICTED"
	default:
		return false, "CONTACT_POLICY_UNAVAILABLE"
	}
}
