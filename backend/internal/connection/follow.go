package connection

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/shared/contactpolicy"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

var (
	ErrInvalidFollow      = errors.New("INVALID_ARGUMENT")
	ErrFollowStale        = errors.New("FOLLOW_REQUEST_STALE")
	ErrContactRestricted  = errors.New("CONTACT_RESTRICTED")
	ErrContactUnavailable = errors.New("CONTACT_POLICY_UNAVAILABLE")
)

type FollowRetryError struct {
	Err     error
	Seconds int
}

func (e *FollowRetryError) Error() string { return e.Err.Error() }
func (e *FollowRetryError) Unwrap() error { return e.Err }

type Relationship struct {
	TargetID          string `json:"target_id"`
	Outgoing          string `json:"outgoing_status"`
	Incoming          string `json:"incoming_status"`
	OutgoingRequestID string `json:"outgoing_request_id,omitempty"`
	IncomingRequestID string `json:"incoming_request_id,omitempty"`
	IsMutual          bool   `json:"is_mutual"`
	IsPrivate         bool   `json:"is_private_account"`
	BlockedByMe       bool   `json:"blocked_by_me"`
	CanStartDM        bool   `json:"can_start_dm"`
	CanSendDM         bool   `json:"can_send_dm"`
	CanCall           bool   `json:"can_call"`
}

type ContactPrivacy struct {
	AudienceChanged bool   `json:"-"`
	IsPrivate       bool   `json:"is_private_account"`
	DM              string `json:"dm_privacy"`
	Call            string `json:"call_privacy"`
}

type PrivacyPatch struct {
	IsPrivate *bool   `json:"is_private_account,omitempty"`
	DM        *string `json:"dm_privacy,omitempty"`
	Call      *string `json:"call_privacy,omitempty"`
}

func (p PrivacyPatch) Valid() bool {
	return (p.DM == nil || *p.DM == "everyone" || *p.DM == "friends" || *p.DM == "followers") &&
		(p.Call == nil || *p.Call == "everyone" || *p.Call == "friends" || *p.Call == "followers" || *p.Call == "nobody")
}

// AllowsContact evaluates the recipient's rule. A follower means actor -> recipient.
// Enforcement at message persistence and call offer is added by P3/P4.
func AllowsContact(rule string, followsRecipient, mutual bool) bool {
	return contactpolicy.Allows(rule, followsRecipient, mutual)
}

type FollowUser struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
	IsVerified  bool   `json:"is_verified"`
}
type FollowItem struct {
	User      FollowUser `json:"user"`
	Status    string     `json:"status"`
	RequestID string     `json:"request_id,omitempty"`
	FollowID  string     `json:"follow_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ID        string     `json:"-"`
}
type FollowPage struct {
	Items      []FollowItem `json:"items"`
	NextCursor *string      `json:"next_cursor"`
	HasMore    bool         `json:"has_more"`
}
type FollowCounts struct {
	Followers      int  `json:"follower_count"`
	Following      *int `json:"following_count,omitempty"`
	FollowingTotal int  `json:"-"`
	Private        bool `json:"-"`
	Blocked        bool `json:"-"`
	CanViewProfile bool `json:"-"`
}
type FollowCursor struct {
	Tenant string    `json:"t"`
	Owner  string    `json:"o"`
	Kind   string    `json:"k"`
	Time   time.Time `json:"at"`
	ID     string    `json:"id"`
}

// Implementations commit every mutation, including quotas, before returning changed=true.
type FollowRepository interface {
	RemoveFollower(ctx context.Context, tenant, owner, follower, followID string) error
	MutateFollow(context.Context, string, string, string, string, config.ConfigConnection) (*Relationship, bool, error)
	ReviewFollow(context.Context, string, string, string, string) (*Relationship, bool, error)
	Relationship(context.Context, string, string, string) (*Relationship, error)
	ListFollows(context.Context, string, string, string, FollowCursor, int) ([]FollowItem, error)
	ContactPrivacy(context.Context, string, string, *PrivacyPatch) (*ContactPrivacy, error)
	FollowCounts(context.Context, string, string, string) (*FollowCounts, error)
}

type FollowService struct {
	recovery    bool
	repo        FollowRepository
	cfg         config.ConfigConnection
	notify      func(tenant, user, peer string)
	feedChanged func(string)
}

func NewFollowService(repo FollowRepository, cfg config.ConfigConnection) *FollowService {
	if cfg.RateLimitPerMinute <= 0 {
		cfg.RateLimitPerMinute = 10
	}
	if cfg.DailyLimit <= 0 {
		cfg.DailyLimit = 50
	}
	if cfg.MaxPendingRequests <= 0 {
		cfg.MaxPendingRequests = 100
	}
	if cfg.DeclineCooldownHours <= 0 {
		cfg.DeclineCooldownHours = 168
	}
	if cfg.PageDefaultLimit <= 0 {
		cfg.PageDefaultLimit = 20
	}
	if cfg.PageMaxLimit <= 0 {
		cfg.PageMaxLimit = 50
	}
	return &FollowService{repo: repo, cfg: cfg}
}
func (s *FollowService) SetFeedInvalidator(fn func(string))             { s.feedChanged = fn }
func (s *FollowService) SetNotifier(fn func(tenant, user, peer string)) { s.notify = fn }
func (s *FollowService) changed(t, a, b string) {
	if s.notify != nil {
		s.notify(t, a, b)
		if b != "" {
			s.notify(t, b, a)
		}
	}
}
func (s *FollowService) Mutate(ctx context.Context, actor, target, op string) (*Relationship, error) {
	if s.recovery && op != "block" && op != "unblock" {
		return nil, ErrContactUnavailable
	}
	if actor == "" || target == "" || actor == target {
		return nil, ErrInvalidFollow
	}
	if op != "follow" && op != "unfollow" && op != "block" && op != "unblock" {
		return nil, ErrInvalidFollow
	}
	t := tenantshared.MustFromContext(ctx).TenantID()
	r, changed, err := s.repo.MutateFollow(ctx, t, actor, target, op, s.cfg)
	if err == nil && changed {
		s.changed(t, actor, target)
	}
	return r, err
}

// RemoveFollower only invalidates existing policy snapshots. No push or inbox event.
func (s *FollowService) RemoveFollower(ctx context.Context, actor, follower, followID string) error {
	if s.recovery {
		return ErrContactUnavailable
	}
	if actor == "" || follower == "" || actor == follower || followID == "" || len(followID) > 64 || len(follower) > 64 {
		return ErrInvalidFollow
	}
	tenant := tenantshared.MustFromContext(ctx).TenantID()
	if err := s.repo.RemoveFollower(ctx, tenant, actor, follower, followID); err != nil {
		return err
	}
	s.changed(tenant, actor, follower)
	return nil
}

func (s *FollowService) Review(ctx context.Context, actor, id, decision string) (*Relationship, error) {
	if s.recovery {
		return nil, ErrContactUnavailable
	}
	if id == "" || (decision != "accept" && decision != "decline") {
		return nil, ErrInvalidFollow
	}
	t := tenantshared.MustFromContext(ctx).TenantID()
	r, changed, err := s.repo.ReviewFollow(ctx, t, actor, id, decision)
	if err == nil && changed {
		s.changed(t, actor, r.TargetID)
	}
	return r, err
}
func (s *FollowService) Status(ctx context.Context, actor, target string) (*Relationship, error) {
	if actor == "" || target == "" {
		return nil, ErrInvalidFollow
	}
	return s.repo.Relationship(ctx, tenantshared.MustFromContext(ctx).TenantID(), actor, target)
}
func (s *FollowService) Privacy(ctx context.Context, actor string, patch *PrivacyPatch) (*ContactPrivacy, error) {
	if s.recovery && patch != nil {
		return nil, ErrContactUnavailable
	}
	if patch != nil && !patch.Valid() {
		return nil, ErrInvalidFollow
	}
	t := tenantshared.MustFromContext(ctx).TenantID()
	p, err := s.repo.ContactPrivacy(ctx, t, actor, patch)
	if err == nil && patch != nil {
		s.changed(t, actor, "")
		if p != nil && p.AudienceChanged && s.feedChanged != nil {
			s.feedChanged(t)
		}
	}
	return p, err
}
func (s *FollowService) Counts(ctx context.Context, actor, target string) (*FollowCounts, error) {
	return s.repo.FollowCounts(ctx, tenantshared.MustFromContext(ctx).TenantID(), actor, target)
}
func (s *FollowService) List(ctx context.Context, actor, kind, cursor string, limit int) (*FollowPage, error) {
	if kind != "followers" && kind != "following" && kind != "incoming" && kind != "outgoing" {
		return nil, ErrInvalidFollow
	}
	t := tenantshared.MustFromContext(ctx).TenantID()
	c := FollowCursor{Tenant: t, Owner: actor, Kind: kind}
	if cursor != "" {
		if len(cursor) > 2800 {
			return nil, ErrInvalidFollow
		}
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || len(b) > 2048 {
			return nil, ErrInvalidFollow
		}
		if json.Unmarshal(b, &c) != nil || c.Tenant != t || c.Owner != actor || c.Kind != kind || c.ID == "" || c.Time.IsZero() {
			return nil, ErrInvalidFollow
		}
	}
	if limit <= 0 {
		limit = s.cfg.PageDefaultLimit
	}
	if limit > s.cfg.PageMaxLimit {
		limit = s.cfg.PageMaxLimit
	}
	items, err := s.repo.ListFollows(ctx, t, actor, kind, c, limit+1)
	if err != nil {
		return nil, err
	}
	p := &FollowPage{Items: items, HasMore: len(items) > limit}
	if p.Items == nil {
		p.Items = []FollowItem{}
	}
	if p.HasMore {
		p.Items = p.Items[:limit]
		last := p.Items[limit-1]
		c.Time = last.CreatedAt
		c.ID = last.ID
		b, _ := json.Marshal(c)
		next := base64.RawURLEncoding.EncodeToString(b)
		p.NextCursor = &next
	}
	return p, nil
}
