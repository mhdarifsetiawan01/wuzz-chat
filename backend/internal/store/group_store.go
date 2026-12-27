package store

import (
	"context"
	"errors"
	"time"
)

// ─── Error Sentinels ─────────────────────────────────────────────────────────

var (
	ErrGroupNotFound           = errors.New("grup tidak ditemukan")
	ErrUnauthorizedGroup       = errors.New("anda tidak memiliki izin untuk tindakan ini di grup")
	ErrGroupUsernameTaken      = errors.New("username grup sudah digunakan oleh grup lain")
	ErrCannotKickCreator       = errors.New("pembuat grup (creator) tidak dapat dikeluarkan")
	ErrCannotDemoteCreator     = errors.New("role pembuat grup (creator) tidak dapat diubah")
	ErrAlreadyGroupMember      = errors.New("user sudah menjadi anggota grup ini")
	ErrNotPublicGroup          = errors.New("grup ini adalah grup privat")
	ErrApprovalRequired        = errors.New("grup ini memerlukan persetujuan admin")
	ErrCreatorMustTransfer     = errors.New("pembuat grup wajib mengalihkan kepemilikan ke anggota lain sebelum keluar")
	ErrCreatorMustDelete       = errors.New("anda adalah satu-satunya anggota; hapus grup untuk menutupnya")
	ErrGroupPendingDeletion    = errors.New("grup sedang dijadwalkan untuk dihapus dan terkunci")
	ErrGroupNotPendingDeletion = errors.New("grup tidak dalam status dijadwalkan dihapus")
	ErrGroupRestoreExpired     = errors.New("masa pemulihan grup telah berakhir")
	ErrActiveLiveSession       = errors.New("akhiri sesi siaran langsung yang sedang aktif atau dijeda terlebih dahulu")
	ErrPendingCreatorEarnings  = errors.New("grup belum dapat dihapus karena masih ada pendapatan Star dalam masa tahan")
	ErrConfirmTitleMismatch    = errors.New("nama grup konfirmasi tidak cocok")
	ErrInvalidTransferTarget   = errors.New("penerima kepemilikan harus anggota aktif lain di grup ini")
)

// PendingCreatorEarningsError membungkus ErrPendingCreatorEarnings dengan jadwal terawal seluruh
// pendapatan Star yang tertahan akan bebas (bila tersedia) agar klien dapat menampilkannya.
type PendingCreatorEarningsError struct {
	EarliestClearAt *time.Time
	PendingCount    int
}

func (e *PendingCreatorEarningsError) Error() string {
	return ErrPendingCreatorEarnings.Error()
}

func (e *PendingCreatorEarningsError) Unwrap() error {
	return ErrPendingCreatorEarnings
}

// TransferOwnershipResult adalah hasil transaksi transfer kepemilikan grup induk.
type TransferOwnershipResult struct {
	GroupID             string `json:"group_id"`
	NewCreatorID        string `json:"new_creator_id"`
	PreviousCreatorRole string `json:"previous_creator_role"`
	PaidDisabled        bool   `json:"paid_disabled"`
	EscrowsRefunded     int    `json:"escrows_refunded"`
}

// SoftDeleteGroupResult adalah hasil transaksi penjadwalan hapus grup (soft-delete 7 hari).
type SoftDeleteGroupResult struct {
	GroupID         string    `json:"group_id"`
	Status          string    `json:"status"`
	DeletedAt       time.Time `json:"deleted_at"`
	PurgeAfter      time.Time `json:"purge_after"`
	PaidDisabled    bool      `json:"paid_disabled"`
	EscrowsRefunded int       `json:"escrows_refunded"`
}

// ─── Entity Types ─────────────────────────────────────────────────────────────

// GroupMemberItem merepresentasikan profil seorang anggota dalam grup.
type GroupMemberItem struct {
	UserID           string     `json:"user_id"`
	Username         string     `json:"username"`
	DisplayName      string     `json:"display_name"`
	AvatarURL        string     `json:"avatar_url"`
	Role             string     `json:"role"` // "creator", "admin", "member"
	IsVerified       bool       `json:"is_verified"`
	JoinedAt         time.Time  `json:"joined_at"`
	MutedUntil       *time.Time `json:"muted_until,omitempty"`
	IsMuted          bool       `json:"is_muted,omitempty"`
	IsMutedPermanent bool       `json:"is_muted_permanent,omitempty"`
	MuteReason       string     `json:"mute_reason,omitempty"`
}

// GroupDetails merepresentasikan informasi detail sebuah grup.
type GroupDetails struct {
	ID            string            `json:"id"`
	TenantID      string            `json:"tenant_id,omitempty"`
	Title         string            `json:"title"`
	Description   string            `json:"description"`
	AvatarURL     string            `json:"avatar_url"`
	IsPublic      bool              `json:"is_public"`
	GroupUsername string            `json:"group_username,omitempty"`
	ParentID      string            `json:"parent_id,omitempty"`
	CreatedBy     string            `json:"created_by"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
	MemberCount   int               `json:"member_count"`
	MyRole            string            `json:"my_role,omitempty"`
	Status            string            `json:"status,omitempty"`
	DeletedAt         *time.Time        `json:"deleted_at,omitempty"`
	PurgeAfter        *time.Time        `json:"purge_after,omitempty"`
	ExpiresAt         *time.Time        `json:"expires_at,omitempty"`
	AISummary         string            `json:"ai_summary,omitempty"`
	RequireApproval   bool              `json:"require_approval"`
	IsPaid            bool              `json:"is_paid,omitempty"`
	PriceStars        int               `json:"price_stars,omitempty"`
	MyJoinStatus      string            `json:"my_join_status,omitempty"`
	RetryAfterSeconds int               `json:"retry_after_seconds,omitempty"`
	MyEscrowStars     int                `json:"my_escrow_stars,omitempty"`
	MyBalance         *int               `json:"my_balance,omitempty"`
	MemberPermissions *MemberPermissions `json:"member_permissions,omitempty"`
	MyMutedUntil      *time.Time         `json:"my_muted_until,omitempty"`
	MyIsMuted         bool               `json:"my_is_muted,omitempty"`
	MyIsMutedPerm     bool               `json:"my_is_muted_permanent,omitempty"`
	MyMuteReason      string             `json:"my_mute_reason,omitempty"`
	Members           []GroupMemberItem  `json:"members,omitempty"`
}

// SubGroupItem merepresentasikan ringkasan subgrup aktif di bawah grup induk.
type SubGroupItem struct {
	ID                   string     `json:"id"`
	ParentID             string     `json:"parent_id"`
	Title                string     `json:"title"`
	Description          string     `json:"description"`
	MemberCount          int        `json:"member_count"`
	ExpiresAt            *time.Time `json:"expires_at"`
	RemainingSeconds     int64      `json:"remaining_seconds"`
	CreatedBy            string     `json:"created_by"`
	CreatedAt            time.Time  `json:"created_at"`
	Status               string     `json:"status"`
	IsMember             bool       `json:"is_member"`
	IsPublic             bool       `json:"is_public"`
	HasPendingRequest    bool       `json:"has_pending_request"`
	ExtendedDays         int        `json:"extended_days"`
	PendingRequestsCount int        `json:"pending_requests_count,omitempty"`
}

// UserForumItem merepresentasikan satu forum tempat user menjadi anggota topik ("Forum saya").
// Aktif/tidak aktif ditentukan server (IsActive) agar klien tidak menebak dari jam perangkat.
type UserForumItem struct {
	ParentRole     string `json:"parent_role"`
	MemoryEnabled  bool   `json:"memory_enabled"`
	MemoryState    string `json:"memory_state"`
	MemoryID       string `json:"memory_id,omitempty"`
	DraftID        string `json:"draft_id,omitempty"`
	JobStatus      string `json:"-"`
	DraftStatus    string `json:"-"`
	PendingDraftID string `json:"-"`

	ID               string     `json:"id"`
	ParentID         string     `json:"parent_id"`
	ParentTitle      string     `json:"parent_title"`
	ParentAvatarURL  string     `json:"parent_avatar_url,omitempty"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	MemberCount      int        `json:"member_count"`
	MyRole           string     `json:"my_role"`
	IsPublic         bool       `json:"is_public"`
	Status           string     `json:"status"`
	IsActive         bool       `json:"is_active"`
	ExpiresAt        *time.Time `json:"expires_at"`
	RemainingSeconds int64      `json:"remaining_seconds"`
	CreatedAt        time.Time  `json:"created_at"`
	// HasApprovedMemory: topik ini sudah punya memori yang disetujui admin (pintas ke arsip memori).
	HasApprovedMemory bool `json:"has_approved_memory"`
}

// JoinRequestItem merepresentasikan permohonan bergabung ke subgrup privat.
type JoinRequestItem struct {
	ID             string    `json:"id"`
	ConversationID string    `json:"conversation_id"`
	UserID         string    `json:"user_id"`
	Username       string    `json:"username"`
	DisplayName    string    `json:"display_name"`
	AvatarURL      string    `json:"avatar_url"`
	IsVerified     bool      `json:"is_verified"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	EscrowStars     int        `json:"escrow_stars,omitempty"`
	EscrowExpiresAt *time.Time `json:"escrow_expires_at,omitempty"`
}

// ExpiredSubGroupItem merepresentasikan forum dan parent group yang kedaluwarsa.
type ExpiredSubGroupItem struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id"`
}

// UpdateGroupInfoOptions memuat parameter fleksibel untuk memperbarui info grup induk/subgrup.
// RemoveAvatar=true menghapus avatar_url secara eksplisit (tidak bergantung pada avatar_url kosong).
// Avatar-only mode aktif saat Title kosong, DescriptionSet=false, dan (AvatarURL != "" || RemoveAvatar).
type UpdateGroupInfoOptions struct {
	ConversationID string
	ActorUserID    string
	Title          string
	Description    string
	DescriptionSet bool
	AvatarURL      string
	RemoveAvatar   bool
	IsPublic       *bool
	GroupUsername  *string
}

// ─── GroupStore Interface ──────────────────────────────────────────────────────

// GroupStore mendefinisikan operasi pengelolaan grup dan subgrup.
// SQL implementation tersedia via SQLGroupStore (lihat: sql_group_store.go).
type GroupStore interface {
	CreateGroup(title, description, avatarURL, creatorID, groupUsername string, isPublic bool, memberIDs []string) (*GroupDetails, error)
	CreateGroupWithContext(ctx context.Context, title, description, avatarURL, creatorID, groupUsername string, isPublic bool, memberIDs []string) (*GroupDetails, error)
	GetGroupDetails(conversationID, currentUserID string) (*GroupDetails, error)
	// GetGroupSummary membaca metadata dasar grup/subgrup (judul, induk, tenant, status) TANPA pemeriksaan akses pemanggil.
	// Hanya untuk kode internal yang sudah/akan mengotorisasi sendiri (mis. AI Memory); jangan diekspos langsung ke klien.
	GetGroupSummary(conversationID string) (*GroupDetails, error)
	GetGroupMembers(conversationID string) ([]GroupMemberItem, error)
	JoinPublicGroup(conversationID, userID string) error
	AddGroupMembers(conversationID, actorUserID string, userIDs []string) error
	RemoveGroupMember(conversationID, actorUserID, targetUserID string) error
	UpdateMemberRole(conversationID, actorUserID, targetUserID, newRole string) error
	UpdateGroupInfo(conversationID, actorUserID, title, description, avatarURL string, isPublic *bool, groupUsername *string) error
	SearchPublicGroups(query string, limit int) ([]GroupDetails, error)
	SearchPublicGroupsWithContext(ctx context.Context, query string, limit int) ([]GroupDetails, error)
	GetUserRoleInGroup(conversationID, userID string) (string, error)
	// Milestone 8.2B: Ephemeral Sub-Groups & TTL Lifecycle
	CreateSubGroup(parentID, title, description, creatorID, duration string, isPublic bool) (*GroupDetails, error)
	CreateSubGroupWithContext(ctx context.Context, parentID, title, description, creatorID, duration string, isPublic bool) (*GroupDetails, error)
	GetActiveSubGroups(parentID, currentUserID string) ([]SubGroupItem, error)
	GetActiveSubGroupsWithContext(ctx context.Context, parentID, currentUserID string) ([]SubGroupItem, error)
	IsParentMember(parentID, userID string) (bool, error)
	// GetUserForumsWithContext mengembalikan forum tempat user menjadi anggota topik, terisolasi per tenant.
	GetUserForumsWithContext(ctx context.Context, userID string) ([]UserForumItem, error)
	JoinSubGroup(subGroupID, userID string) error
	RequestToJoinSubGroup(subGroupID, userID string) error
	GetPendingJoinRequests(subGroupID, adminUserID string) ([]JoinRequestItem, error)
	RespondJoinRequest(subGroupID, requestID, adminUserID string, approve bool) (string, error)
	GetSubGroupAdmins(subGroupID string) ([]string, error)
	ExpireSubGroupsBatch() (int, error)
	ExpireSubGroupsBatchDetailed() ([]ExpiredSubGroupItem, error)
	ExpireSubGroupNow(subGroupID string) error
	// ExtendSubGroup memperpanjang forum aktif 1..3 hari (maks 30 hari total), khusus pembuat berpaket Pro.
	ExtendSubGroup(ctx context.Context, parentID, subID, userID string, days int) (*ExtendResult, error)
}
