package infra

import (
	"context"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/connection"
)

// One indexed query; legacy response shape and cursor are retained. Only mutual
// accepted directions of live users in this tenant can appear.
func (r *SQLConnectionRepository) ListMutualFriends(ctx context.Context, t, actor string, at time.Time, id string, limit int) ([]*connection.FriendItem, error) {
	q := `SELECT u.id,u.username,u.display_name,COALESCE(u.avatar_url,''),COALESCE(u.status_message,''),COALESCE(u.bio,''),COALESCE(u.role,''),
	COALESCE(u.is_verified,FALSE),COALESCE(u.is_private_account,FALSE),f.id,f.created_at
	FROM user_follows f JOIN users u ON u.tenant_id=f.tenant_id AND u.id=f.followee_id
	WHERE f.tenant_id=? AND f.follower_id=? AND f.status='accepted'
	AND EXISTS(SELECT 1 FROM user_follows rev WHERE rev.tenant_id=f.tenant_id AND rev.follower_id=f.followee_id AND rev.followee_id=f.follower_id AND rev.status='accepted')` + visibleFollowUsers
	args := []any{t, actor}
	if id != "" {
		q += ` AND (f.created_at<? OR (f.created_at=? AND f.id<?))`
		args = append(args, at, at, id)
	}
	q += ` ORDER BY f.created_at DESC,f.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := r.db.QueryContext(ctx, r.q(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*connection.FriendItem{}
	for rows.Next() {
		f := &connection.FriendItem{}
		if err = rows.Scan(&f.ID, &f.Username, &f.DisplayName, &f.AvatarURL, &f.StatusMessage, &f.Bio, &f.Role, &f.IsVerified, &f.IsPrivateAccount, &f.ConnectionID, &f.ConnectedAt); err != nil {
			return nil, err
		}
		items = append(items, f)
	}
	return items, rows.Err()
}
