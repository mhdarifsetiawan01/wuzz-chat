package group

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)

func (s *GroupService) notifyGroupOwnershipEvent(groupID string, msgType ws.MessageType, meta map[string]any) {
	if s.broadcaster == nil {
		return
	}
	members, err := s.repo.GetGroupMembers(groupID)
	if err != nil || len(members) == 0 {
		return
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		if m.UserID != "" {
			ids = append(ids, m.UserID)
		}
	}
	if len(ids) == 0 {
		return
	}
	s.broadcaster.NotifyUsers(ids, ws.Message{
		Type:      msgType,
		Room:      groupID,
		Timestamp: time.Now().UTC(),
		Metadata:  meta,
	})
}

type ownershipRepository interface {
	TransferGroupOwnership(ctx context.Context, groupID, actorUserID, targetUserID string) (*store.TransferOwnershipResult, error)
	SoftDeleteGroup(ctx context.Context, groupID, actorUserID, confirmTitle string, retention time.Duration) (*store.SoftDeleteGroupResult, error)
	RestoreGroup(ctx context.Context, groupID, actorUserID string) error
}

// TransferOwnership mengalihkan kepemilikan grup induk (grp_) ke anggota aktif lain secara atomik.
func (s *GroupService) TransferOwnership(ctx context.Context, groupID, actorUserID, targetUserID string) (*store.TransferOwnershipResult, error) {
	ownRepo, ok := s.repo.(ownershipRepository)
	if !ok {
		return nil, errors.New("penyimpanan tidak mendukung transfer kepemilikan grup")
	}
	res, err := ownRepo.TransferGroupOwnership(ctx, groupID, actorUserID, targetUserID)
	if err != nil {
		return nil, err
	}

	if s.broadcaster != nil {
		s.broadcaster.InvalidateRoomMembersCache(groupID)
		s.broadcaster.BroadcastRoomUsers(groupID)
		actorName := s.resolveDisplayName(actorUserID)
		targetName := s.resolveDisplayName(targetUserID)
		eventText := fmt.Sprintf("%s mengalihkan kepemilikan grup kepada %s.", actorName, targetName)
		s.broadcaster.BroadcastGroupSystemEvent(groupID, "group_ownership_transferred", eventText)
		s.notifyGroupOwnershipEvent(groupID, ws.TypeGroupOwnershipTransferred, map[string]any{
			"group_id":              groupID,
			"new_creator_id":        targetUserID,
			"previous_creator_id":   actorUserID,
			"previous_creator_role": res.PreviousCreatorRole,
		})
	}
	if s.notifier != nil {
		actorName := s.resolveDisplayName(actorUserID)
		groupTitle := "Grup"
		if sum, serr := s.repo.GetGroupSummary(groupID); serr == nil && sum != nil && sum.Title != "" {
			groupTitle = sum.Title
		}
		s.notifier.NotifyUsers(
			[]string{targetUserID},
			"Anda menjadi pemilik grup",
			fmt.Sprintf("%s mengalihkan kepemilikan %s kepada Anda.", actorName, groupTitle),
			"group-transfer-"+groupID,
			"/g/"+groupID,
		)
	}
	return res, nil
}

// SoftDeleteGroup menjadwalkan penghapusan grup induk (masa pemulihan 7 hari, terkunci read-only).
func (s *GroupService) SoftDeleteGroup(ctx context.Context, groupID, actorUserID, confirmTitle string) (*store.SoftDeleteGroupResult, error) {
	ownRepo, ok := s.repo.(ownershipRepository)
	if !ok {
		return nil, errors.New("penyimpanan tidak mendukung penghapusan grup")
	}
	res, err := ownRepo.SoftDeleteGroup(ctx, groupID, actorUserID, confirmTitle, store.DefaultGroupSoftDeleteRetention)
	if err != nil {
		return nil, err
	}

	if s.broadcaster != nil {
		s.broadcaster.InvalidateRoomMembersCache(groupID)
		actorName := s.resolveDisplayName(actorUserID)
		eventText := fmt.Sprintf("%s menjadwalkan penghapusan grup ini. Grup akan dihapus permanen setelah 7 hari jika tidak dipulihkan.", actorName)
		s.broadcaster.BroadcastGroupSystemEvent(groupID, "group_pending_deletion", eventText)
		s.notifyGroupOwnershipEvent(groupID, ws.TypeGroupPendingDeletion, map[string]any{
			"group_id":    groupID,
			"status":      res.Status,
			"deleted_at":  res.DeletedAt.UTC().Format(time.RFC3339),
			"purge_after": res.PurgeAfter.UTC().Format(time.RFC3339),
		})
	}
	return res, nil
}

// RestoreGroup membatalkan jadwal penghapusan grup induk dalam masa pemulihan 7 hari.
func (s *GroupService) RestoreGroup(ctx context.Context, groupID, actorUserID string) error {
	ownRepo, ok := s.repo.(ownershipRepository)
	if !ok {
		return errors.New("penyimpanan tidak mendukung pemulihan grup")
	}
	if err := ownRepo.RestoreGroup(ctx, groupID, actorUserID); err != nil {
		return err
	}

	if s.broadcaster != nil {
		s.broadcaster.InvalidateRoomMembersCache(groupID)
		actorName := s.resolveDisplayName(actorUserID)
		eventText := fmt.Sprintf("%s memulihkan grup ini dari jadwal penghapusan.", actorName)
		s.broadcaster.BroadcastGroupSystemEvent(groupID, "group_restored", eventText)
		s.notifyGroupOwnershipEvent(groupID, ws.TypeGroupRestored, map[string]any{
			"group_id": groupID,
			"status":   "active",
		})
	}
	return nil
}
