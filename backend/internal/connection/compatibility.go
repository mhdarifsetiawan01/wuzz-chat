package connection

import (
	"context"
	"errors"
	"time"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

var ErrUpgradeRequired = errors.New("perbarui aplikasi untuk mengelola follow")

type mutualFriendRepository interface {
	ListMutualFriends(context.Context, string, string, time.Time, string, int) ([]*FriendItem, error)
}

// ConfigureContactPolicy is startup-only and shared by every legacy projection.
func (s *ConnectionService) ConfigureContactPolicy(enabled, recovery bool) {
	s.contactPolicy = enabled
	if s.follow != nil {
		s.follow.recovery = enabled && recovery
	}
}

func (s *ConnectionService) contactStatus(ctx context.Context, actor, target string) (*ConnectionStatusResponse, error) {
	r, err := s.follow.Status(ctx, actor, target)
	if err != nil {
		return nil, err
	}
	out := &ConnectionStatusResponse{Status: StatusNone, IsPrivateAccount: r.IsPrivate, CanMessage: r.CanSendDM, CanCall: r.CanCall, BlockedByMe: r.BlockedByMe}
	switch {
	case r.BlockedByMe:
		out.Status = StatusBlocked
	case r.IsMutual:
		out.Status = StatusAccepted
	case r.Outgoing == "pending" && r.Incoming == "none":
		out.Status, out.Direction, out.ConnectionID = StatusPending, "outgoing", r.OutgoingRequestID
	case r.Incoming == "pending" && r.Outgoing == "none":
		out.Status, out.Direction, out.ConnectionID = StatusPending, "incoming", r.IncomingRequestID
	}
	return out, nil
}

func (s *ConnectionService) mutualFriends(ctx context.Context, user, cursor string, limit int) (*FriendsListResponse, error) {
	repo, ok := s.repo.(mutualFriendRepository)
	if !ok {
		return nil, ErrContactUnavailable
	}
	if limit <= 0 {
		limit = s.cfg.PageDefaultLimit
	}
	if limit <= 0 {
		limit = 20
	}
	max := s.cfg.PageMaxLimit
	if max <= 0 {
		max = 50
	}
	if limit > max {
		limit = max
	}
	at, id, err := DecodeCursor(cursor)
	if err != nil {
		return nil, err
	}
	items, err := repo.ListMutualFriends(ctx, tenantshared.MustFromContext(ctx).TenantID(), user, at, id, limit+1)
	if err != nil {
		return nil, err
	}
	out := &FriendsListResponse{Friends: items, HasMore: len(items) > limit}
	if out.HasMore {
		out.Friends = items[:limit]
		last := out.Friends[limit-1]
		out.NextCursor = EncodeCursor(last.ConnectedAt, last.ConnectionID)
	}
	return out, nil
}
