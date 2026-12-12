package group

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)

// Alias tipe undangan dari store agar lapisan HTTP tidak bergantung langsung pada store.
type (
	InviteLink       = store.InviteLink
	InvitePreview    = store.InvitePreview
	InviteJoinResult = store.InviteJoinResult
)

// InviteRepository adalah kontrak persistensi tautan undangan grup privat (dipenuhi *store.InviteLinkStore).
type InviteRepository interface {
	GetActive(ctx context.Context, groupID, actorID string) (*store.InviteLink, error)
	CreateOrReset(ctx context.Context, groupID, actorID string, reset bool) (*store.InviteLink, error)
	Revoke(ctx context.Context, groupID, actorID string) error
	RevokeForGroup(ctx context.Context, groupID, actorID string) error
	Preview(ctx context.Context, token, userID string) (*store.InvitePreview, error)
	RequestJoin(ctx context.Context, token, userID string) (*store.InviteJoinResult, error)
	RequestPublicJoin(ctx context.Context, groupID, userID string) (*store.InviteJoinResult, error)
	CancelRequest(ctx context.Context, token, userID string) (string, error)
	CancelPublicRequest(ctx context.Context, groupID, userID string) error
	PublicJoinStatus(ctx context.Context, groupID, userID string) (status string, retryAfterSec int, escrowStars int, err error)
	ListPending(ctx context.Context, groupID, actorID string) ([]store.JoinRequestItem, error)
	Respond(ctx context.Context, groupID, requestID, actorID string, approve bool) (string, error)
	GroupAdmins(ctx context.Context, groupID string) ([]string, error)
	GroupTitle(ctx context.Context, groupID string) string
}

// InviteService mengorkestrasi tautan undangan grup privat dan pengajuan gabung grup utama (V2 Tahap 1).
type InviteService struct {
	repo        InviteRepository
	userRepo    UserLookupRepository
	broadcaster GroupBroadcaster
	notifier    GroupNotifier
}

func NewInviteService(repo InviteRepository, userRepo UserLookupRepository) *InviteService {
	return &InviteService{repo: repo, userRepo: userRepo}
}

func (s *InviteService) SetBroadcaster(b GroupBroadcaster) { s.broadcaster = b }
func (s *InviteService) SetNotifier(n GroupNotifier)       { s.notifier = n }

func (s *InviteService) displayName(userID string) string {
	if s.userRepo == nil || userID == "" {
		return "Seseorang"
	}
	u, err := s.userRepo.GetUserByID(userID)
	if err != nil || u == nil {
		return "Seseorang"
	}
	if u.DisplayName != "" {
		return u.DisplayName
	}
	if u.Username != "" {
		return "@" + u.Username
	}
	return "Seseorang"
}

func (s *InviteService) groupTitle(ctx context.Context, groupID string) string {
	if t := s.repo.GroupTitle(ctx, groupID); t != "" {
		return t
	}
	return "grup privat"
}

func (s *InviteService) GetLink(ctx context.Context, groupID, actorID string) (*InviteLink, error) {
	return s.repo.GetActive(ctx, groupID, actorID)
}

func (s *InviteService) CreateOrResetLink(ctx context.Context, groupID, actorID string, reset bool) (*InviteLink, error) {
	return s.repo.CreateOrReset(ctx, groupID, actorID, reset)
}

func (s *InviteService) RevokeLink(ctx context.Context, groupID, actorID string) error {
	return s.repo.Revoke(ctx, groupID, actorID)
}

// RevokeOnPublic mencabut tautan undangan saat grup dijadikan publik (dipanggil GroupService.UpdateGroupInfo).
// Best-effort: penegakan utama tetap di store (token grup publik selalu ditolak).
func (s *InviteService) RevokeOnPublic(ctx context.Context, groupID, actorID string) {
	if err := s.repo.RevokeForGroup(ctx, groupID, actorID); err != nil {
		log.Printf("⚠️ [Invite] Gagal mencabut tautan grup %s yang dijadikan publik: %v", groupID, err)
	}
}

func (s *InviteService) Preview(ctx context.Context, token, userID string) (*InvitePreview, error) {
	return s.repo.Preview(ctx, token, userID)
}

// RequestJoin mengajukan gabung lewat token (mode approval atau mode direct).
func (s *InviteService) RequestJoin(ctx context.Context, token, userID string) (*InviteJoinResult, error) {
	res, err := s.repo.RequestJoin(ctx, token, userID)
	if err != nil {
		return res, err
	}
	if res.Status == store.InviteStatusMember {
		if res.Created && s.broadcaster != nil {
			s.broadcaster.InvalidateRoomMembersCache(res.GroupID)
			s.broadcaster.BroadcastRoomUsers(res.GroupID)
			s.broadcaster.BroadcastGroupSystemEvent(res.GroupID, "group_member_joined",
				fmt.Sprintf("%s bergabung lewat tautan undangan.", s.displayName(userID)))
		}
		return res, nil
	}
	if res.Created {
		s.notifyAdminsJoinRequest(ctx, res.GroupID, userID, 0)
	}
	return res, nil
}

// RequestPublicJoin mengajukan gabung ke grup publik gratis yang menyalakan require_approval=true.
func (s *InviteService) RequestPublicJoin(ctx context.Context, groupID, userID string) (*InviteJoinResult, error) {
	res, err := s.repo.RequestPublicJoin(ctx, groupID, userID)
	if err != nil {
		return res, err
	}
	if res.Created {
		s.notifyAdminsJoinRequest(ctx, res.GroupID, userID, 0)
	}
	return res, nil
}

// NotifyEscrowJoinRequest memberi tahu admin/creator saat pendaftar baru menitipkan Star di escrow.
func (s *InviteService) NotifyEscrowJoinRequest(ctx context.Context, groupID, userID string, escrowStars int) {
	s.notifyAdminsJoinRequest(ctx, groupID, userID, escrowStars)
}

func (s *InviteService) notifyAdminsJoinRequest(ctx context.Context, groupID, userID string, escrowStars int) {
	admins, aerr := s.repo.GroupAdmins(ctx, groupID)
	if aerr != nil || len(admins) == 0 {
		return
	}
	var content string
	if escrowStars > 0 {
		content = fmt.Sprintf("%s meminta bergabung ke grup '%s' (⭐ %d Star ditahan)", s.displayName(userID), s.groupTitle(ctx, groupID), escrowStars)
	} else {
		content = fmt.Sprintf("%s meminta bergabung ke grup '%s'", s.displayName(userID), s.groupTitle(ctx, groupID))
	}
	if s.broadcaster != nil {
		s.broadcaster.NotifyUsers(admins, ws.Message{
			ID: uuid.New().String(), Type: ws.TypeJoinRequest, Room: groupID, From: userID,
			Nickname: s.displayName(userID), Content: content, Timestamp: time.Now().UTC(),
		})
	}
	if s.notifier != nil {
		s.notifier.NotifyUsers(admins, "Permohonan Bergabung Grup", content, "join-request-"+groupID, "/chat?room="+groupID)
	}
}

func (s *InviteService) CancelRequest(ctx context.Context, token, userID string) error {
	_, err := s.repo.CancelRequest(ctx, token, userID)
	return err
}

func (s *InviteService) CancelPublicRequest(ctx context.Context, groupID, userID string) error {
	return s.repo.CancelPublicRequest(ctx, groupID, userID)
}

func (s *InviteService) PublicJoinStatus(ctx context.Context, groupID, userID string) (string, int, int, error) {
	return s.repo.PublicJoinStatus(ctx, groupID, userID)
}

func (s *InviteService) ListPending(ctx context.Context, groupID, actorID string) ([]JoinRequestItem, error) {
	return s.repo.ListPending(ctx, groupID, actorID)
}

// Respond menyetujui/menolak pengajuan grup utama, lalu memberi tahu grup (bila disetujui) dan pemohon.
func (s *InviteService) Respond(ctx context.Context, groupID, requestID, actorID string, approve bool) error {
	targetID, err := s.repo.Respond(ctx, groupID, requestID, actorID, approve)
	if err != nil {
		return err
	}
	title := s.groupTitle(ctx, groupID)
	if approve && s.broadcaster != nil {
		s.broadcaster.InvalidateRoomMembersCache(groupID)
		s.broadcaster.BroadcastRoomUsers(groupID)
		s.broadcaster.BroadcastGroupSystemEvent(groupID, "group_member_joined",
			fmt.Sprintf("%s bergabung lewat tautan undangan.", s.displayName(targetID)))
	}
	action := "ditolak"
	if approve {
		action = "disetujui"
	}
	content := fmt.Sprintf("Permohonan bergabung Anda ke grup '%s' telah %s.", title, action)
	if s.broadcaster != nil {
		s.broadcaster.NotifyUsers([]string{targetID}, ws.Message{
			ID: uuid.New().String(), Type: ws.TypeJoinRequest, Room: groupID, From: "server",
			Nickname: "Sistem", Content: content, Timestamp: time.Now().UTC(),
		})
	}
	if s.notifier != nil {
		s.notifier.NotifyUsers([]string{targetID}, "Status Permohonan Grup", content, "join-response-"+groupID, "/chat?room="+groupID)
	}
	return nil
}
