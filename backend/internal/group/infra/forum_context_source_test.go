package infra_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/group"
	"github.com/bms-del112/wuzz-chat/internal/group/infra"
	"github.com/bms-del112/wuzz-chat/internal/memory"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type stubGroupRepo struct {
	group.GroupRepository
	summaryFn func(id string) (*store.GroupDetails, error)
}

func (s *stubGroupRepo) GetGroupSummary(id string) (*store.GroupDetails, error) {
	return s.summaryFn(id)
}

func TestForumContextSource_GetMessages_FailClosedAndFilterE2EE(t *testing.T) {
	memMsgStore := store.NewMemoryMessageStore()
	_ = memMsgStore.Save(store.StoredMessage{
		ID: "m1", RoomID: "sub_valid", Nickname: "alice", FromID: "u1",
		Content: "Halo diskusi forum", Timestamp: time.Now().UTC(),
	})
	_ = memMsgStore.Save(store.StoredMessage{
		ID: "m2", RoomID: "sub_valid", Nickname: "alice", FromID: "u1",
		Content: "e2ee:v1:should-not-leak", Timestamp: time.Now().UTC(),
	})

	repo := &stubGroupRepo{
		summaryFn: func(id string) (*store.GroupDetails, error) {
			switch id {
			case "sub_valid":
				return &store.GroupDetails{ID: "sub_valid", ParentID: "grp_parent", TenantID: "default"}, nil
			case "grp_parent":
				return &store.GroupDetails{ID: "grp_parent", ParentID: "", TenantID: "default"}, nil
			default:
				return nil, errors.New("not found")
			}
		},
	}

	src := infra.NewForumContextSource(repo, memMsgStore)
	ctx := context.Background()

	// 1. DM prefix harus ditolak
	if _, err := src.GetMessages(ctx, "dm_default_u1_u2", 50); !errors.Is(err, memory.ErrUnauthorizedAccess) {
		t.Fatalf("expected ErrUnauthorizedAccess for dm_ room, got %v", err)
	}

	// 2. Grup induk (ParentID == "") harus ditolak
	if _, err := src.GetMessages(ctx, "grp_parent", 50); !errors.Is(err, memory.ErrUnauthorizedAccess) {
		t.Fatalf("expected ErrUnauthorizedAccess for parent group, got %v", err)
	}

	// 3. Error lookup / tidak ditemukan harus fail-closed
	if _, err := src.GetMessages(ctx, "sub_missing", 50); !errors.Is(err, memory.ErrUnauthorizedAccess) {
		t.Fatalf("expected ErrUnauthorizedAccess on lookup error, got %v", err)
	}

	// 4. Subgrup valid hanya mengembalikan pesan non-E2EE
	msgs, err := src.GetMessages(ctx, "sub_valid", 50)
	if err != nil {
		t.Fatalf("unexpected error for valid subgroup: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ID != "m1" {
		t.Fatalf("expected only plaintext message m1, got %+v", msgs)
	}
}
