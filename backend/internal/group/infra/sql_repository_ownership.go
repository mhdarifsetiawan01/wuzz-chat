package infra

import (
	"context"
	"errors"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type sqlOwnershipStore interface {
	TransferGroupOwnership(ctx context.Context, groupID, actorUserID, targetUserID string) (*store.TransferOwnershipResult, error)
	SoftDeleteGroup(ctx context.Context, groupID, actorUserID, confirmTitle string, retention time.Duration) (*store.SoftDeleteGroupResult, error)
	RestoreGroup(ctx context.Context, groupID, actorUserID string) error
}

func (r *SQLGroupRepository) TransferGroupOwnership(ctx context.Context, groupID, actorUserID, targetUserID string) (*store.TransferOwnershipResult, error) {
	if s, ok := r.groupStore.(sqlOwnershipStore); ok {
		return s.TransferGroupOwnership(ctx, groupID, actorUserID, targetUserID)
	}
	return nil, errors.New("store grup tidak mendukung transfer kepemilikan")
}

func (r *SQLGroupRepository) SoftDeleteGroup(ctx context.Context, groupID, actorUserID, confirmTitle string, retention time.Duration) (*store.SoftDeleteGroupResult, error) {
	if s, ok := r.groupStore.(sqlOwnershipStore); ok {
		return s.SoftDeleteGroup(ctx, groupID, actorUserID, confirmTitle, retention)
	}
	return nil, errors.New("store grup tidak mendukung penghapusan grup")
}

func (r *SQLGroupRepository) RestoreGroup(ctx context.Context, groupID, actorUserID string) error {
	if s, ok := r.groupStore.(sqlOwnershipStore); ok {
		return s.RestoreGroup(ctx, groupID, actorUserID)
	}
	return errors.New("store grup tidak mendukung pemulihan grup")
}
