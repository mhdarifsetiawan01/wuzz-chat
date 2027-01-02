/**
 * WuzzChat Canonical API Types
 * Derived from docs/openapi.yaml (OpenAPI 3.1.0)
 */

export interface SocialLinks {
  instagram?: string;
  youtube?: string;
  linkedin?: string;
  tiktok?: string;
  [key: string]: string | undefined;
}

export interface UserPrivacySettings {
  allow_direct_messages?: 'everyone' | 'friends';
  allow_calls?: 'everyone' | 'friends';
  [key: string]: any;
}

export interface UserMetadata {
  bio?: string;
  role?: string;
  location?: string;
  website?: string;
  banner_url?: string;
  social_links?: SocialLinks;
  privacy?: UserPrivacySettings;
  [key: string]: any;
}

export interface User {
  id: string;
  follower_count?: number;
  /** Profile count; the following list remains owner-only. */
  following_count?: number;
  social_profile_access?: boolean;
  username: string;
  display_name: string;
  avatar_url?: string;
  status_message?: string;
  bio?: string;
  role?: string;
  system_role?: 'wuzz_admin' | 'wuzz_moderator' | 'user' | string;
  metadata?: UserMetadata;
  is_verified?: boolean;
  is_private_account?: boolean;
  public_key?: string;
  created_at?: string;
  last_seen?: string;
  /** Hanya ada pada respons GET /api/auth/me: akun sudah punya akun Google tertaut. */
  google_linked?: boolean;
  /** Email akun Google yang tertaut (GET /api/auth/me dan login); kosong bila server tak menyimpannya. */
  google_email?: string;
  /** Hanya ada pada respons GET /api/auth/me: false = akun Google-only (tanpa password). */
  has_password?: boolean;
  /** RFC3339: akun belum tertaut diminta menautkan Google sebelum waktu ini (hanya ada bila server mengumumkannya). */
  google_link_required_by?: string;
  /** true bila akun dibekukan: belum menautkan Google setelah batas waktu (hanya ada dari server saat pembekuan aktif). */
  google_link_frozen?: boolean;
  /** true bila akun ditangguhkan moderator (hanya ada pada respons GET /api/auth/me saat ditangguhkan). */
  account_suspended?: boolean;
}

export interface UpdateProfileRequest {
  display_name?: string;
  status_message?: string;
  avatar_url?: string;
  bio?: string;
  role?: string;
  metadata?: UserMetadata;
  is_private_account?: boolean;
}

export interface StartDirectChatRequest {
  target_user_id: string;
}

export interface StartDirectChatResponse {
  room_id: string;
}

export interface AuthTokenResponse {
  token: string;
  user: User;
  expires_in?: number;
  /** false = akun Google-only: aksi sensitif (hapus akun, reset kunci) harus memakai re-auth Google. */
  has_password?: boolean;
  google_linked?: boolean;
  google_email?: string;
  google_link_required_by?: string;
  google_link_frozen?: boolean;
}

export interface LoginRequest {
  username: string;
  password: string;
  device_id?: string;
  device_name?: string;
  confirm_override?: boolean;
  kick_device_id?: string;
}

/** Perangkat yang dikirim pada semua endpoint login Google (opsional bila memakai header X-Device-ID). */
export interface GoogleDeviceFields {
  device_id?: string;
  confirm_override?: boolean;
  kick_device_id?: string;
}

/** Respons POST /api/auth/google bila akun Google belum tertaut ke akun Wuzz mana pun (HTTP 200). */
export interface GoogleNotLinkedResponse {
  code: 'GOOGLE_NOT_LINKED';
  link_token: string;
  email?: string;
  expires_in: number;
}

/** Hasil POST /api/auth/google: sesi penuh atau permintaan melanjutkan pendaftaran/penautan. */
export type GoogleSignInResponse = AuthTokenResponse | GoogleNotLinkedResponse;

export interface GoogleRegisterRequest extends GoogleDeviceFields {
  link_token: string;
  username: string;
  display_name?: string;
}

export interface GoogleLinkRequest extends GoogleDeviceFields {
  link_token: string;
  username: string;
  password: string;
}

/** Bukti kepemilikan untuk aksi sensitif: password ATAU ID token Google yang baru diterbitkan (maks 5 menit). */
export type OwnershipProof = { password: string } | { googleIdToken: string };

export interface RegisterRequest {
  username: string;
  password: string;
  display_name?: string;
  public_key?: string;
  key_version?: number;
}

export interface Message {
  id: string;
  /**
   * Kunci lokal stabil di memori untuk React FlatList keyExtractor.
   * Menjaga MessageBubble tidak unmount/remount saat id optimistik diganti server_id.
   * Tidak dikirim ke wire/backend dan tidak wajib disimpan ke SQLite.
   */
  client_key?: string;
  room_id: string;
  sender_id: string;
  content: string;
  from?: string;
  nickname?: string;
  avatar_url?: string;
  is_verified?: boolean;
  sender_username?: string;
  sender_role?: string;
  type?: 'text' | 'image' | 'video' | 'file' | 'audio' | 'system';
  created_at?: string;
  timestamp?: string;
  local_media_uri?: string;
  /** Hanya pesan video yang baru kita kirim: pratinjau lokal sebelum thumbnail di storage dipakai. */
  local_thumb_uri?: string;
  status?: 'sending' | 'sent' | 'delivered' | 'read' | 'failed';
  reply_to?: {
    id: string;
    nickname?: string;
    content?: string;
    media_url?: string;
    media_type?: string;
  };
  /** UUID pengguna yang di-tag (@mention) pada pesan ini (DEC-013) */
  mentions?: string[];
  is_encrypted?: boolean;
  media_url?: string;
  media_type?: string;
  file_name?: string;
  file_size?: number;
  media_status?: string;
  reactions?: ReactionItem[];
  is_deleted?: boolean;
  is_edited?: boolean;
  edited_at?: string;
  is_forwarded?: boolean;
  is_pinned?: boolean;
  /** True bila dekripsi E2EE gagal setelah semua retry (kunci tidak berhasil didapat) */
  decrypt_failed?: boolean;
  pinned_at?: string;
}

export interface ReactionItem {
  emoji: string;
  users: string[];
  count: number;
}

/**
 * Normalizes reactions from any wire format (array, JSON string, null)
 * into a safe, valid ReactionItem array.
 */
export function normalizeReactions(raw: any): ReactionItem[] {
  if (!raw) return [];
  if (Array.isArray(raw)) {
    return raw.map((r: any) => ({
      emoji: typeof r?.emoji === 'string' ? r.emoji : '👍',
      count: typeof r?.count === 'number' ? r.count : (Array.isArray(r?.users) ? r.users.length : 1),
      users: Array.isArray(r?.users) ? r.users.filter((u: any) => typeof u === 'string') : [],
    }));
  }
  if (typeof raw === 'string') {
    const trimmed = raw.trim();
    if (!trimmed || trimmed === '[]' || trimmed === '{}') return [];
    try {
      const parsed = JSON.parse(trimmed);
      if (Array.isArray(parsed)) {
        return parsed.map((r: any) => ({
          emoji: typeof r?.emoji === 'string' ? r.emoji : '👍',
          count: typeof r?.count === 'number' ? r.count : (Array.isArray(r?.users) ? r.users.length : 1),
          users: Array.isArray(r?.users) ? r.users.filter((u: any) => typeof u === 'string') : [],
        }));
      }
    } catch {
      return [];
    }
  }
  return [];
}


export interface MediaUploadResponse {
  url: string;
  file_name: string;
  file_size: number;
  media_type: string;
  mime_type: string;
}

export interface SignedUploadTicketRequest {
  file_name: string;
  file_size: number;
  mime_type: string;
}

export interface SignedUploadTicketResponse {
  signed_url: string;
  public_url: string;
  object_key: string;
  token: string;
  /** Hanya untuk purpose=video: tiket unggah thumbnail (URL publiknya = media_url dengan ekstensi .thumb.jpg). */
  thumb_signed_url?: string;
  thumb_public_url?: string;
}

export interface MediaAckRequest {
  message_id: string;
  room_id?: string;
}

export interface MediaAckResponse {
  status: string;
  media_status: string;
}

export interface PublicKeyResponse {
  user_id?: string;
  public_key?: string;
}

export interface UpdatePublicKeyResponse {
  status: string;
  message?: string;
  public_key?: string;
  key_version?: number;
}

export type ConversationItem = Conversation;

export interface Conversation {
  id: string;
  room_id?: string;
  title?: string;
  name?: string;
  description?: string;
  type?: 'direct' | 'group' | 'subgroup';
  is_group?: boolean;
  is_subgroup?: boolean;
  avatar_url?: string;
  peer_id?: string;
  peer_nickname?: string;
  peer_avatar_url?: string;
  peer_public_key?: string;
  peer_is_verified?: boolean;
  /** Status online real-time lawan bicara DM dari RAM Hub server (Batch B4). */
  peer_online?: boolean;
  last_message?: string | Message;
  last_sender?: string;
  last_sender_id?: string;
  last_status?: string;
  unread_count?: number;
  /** Jumlah mention belum dibaca pada percakapan ini (pesan personal @username & @all). */
  unread_mention_count?: number;
  /** Preferensi bisukan notifikasi pribadi user pada percakapan ini (terpisah dari moderasi admin). */
  is_notify_muted?: boolean;
  member_count?: number;
  my_role?: GroupRole;
  /** Peran user pada item daftar obrolan: server mengirim `role` (bukan `my_role`) di GET /api/conversations. */
  role?: GroupRole;
  /** Grup induk: AI Memory aktif (tahap uji terbatas, ditentukan server). Tombol Memori disembunyikan bila bukan true. */
  memory_enabled?: boolean;
  is_pinned?: boolean;
  pinned?: boolean;
  participants?: User[];
  updated_at?: string;
  /** M-Mobile-8.2B: Parent group ID for sub-group (forum topic) rooms */
  parent_id?: string;
}

export type GroupRole = 'creator' | 'admin' | 'member';

export type MuteDurationCode = '15m' | '1h' | '24h' | '7d' | 'permanent';

export interface MemberPermissions {
  send_messages: boolean;
  send_media: boolean;
  send_links: boolean;
  slow_mode_seconds: number;
  invite_members: boolean;
  pin_messages: boolean;
  start_voice_room?: boolean;
}

export interface AdminPermissions {
  approve_join_requests: boolean;
  invite_members: boolean;
  remove_members: boolean;
  edit_info: boolean;
  create_forum: boolean;
  pin_messages: boolean;
  mute_members: boolean;
  delete_messages: boolean;
  sell_paid_media: boolean;
  start_live: boolean;
  start_voice_room?: boolean;
}

export interface GroupPermissions {
  group_id: string;
  require_approval: boolean;
  member_permissions: MemberPermissions;
  default_admin_permissions: AdminPermissions;
  updated_by?: string;
  updated_at?: string;
}

export interface MemberMuteStatus {
  user_id: string;
  group_id: string;
  is_muted: boolean;
  is_permanent: boolean;
  muted_until?: string | null;
  muted_by?: string;
  reason?: string;
}

export interface GroupPermissionsResponse {
  permissions: GroupPermissions;
  my_role?: GroupRole;
  my_mute?: MemberMuteStatus;
  my_effective_admin_permissions?: AdminPermissions;
}

export interface GroupMember {
  user_id: string;
  username: string;
  display_name: string;
  avatar_url?: string;
  role: GroupRole;
  is_verified?: boolean;
  joined_at: string;
  muted_until?: string | null;
  is_muted?: boolean;
  is_muted_permanent?: boolean;
  mute_reason?: string;
}

export interface GroupDetails {
  id: string;
  title: string;
  description?: string;
  avatar_url?: string;
  is_public: boolean;
  group_username?: string;
  parent_id?: string;
  created_by: string;
  created_at: string;
  updated_at?: string;
  member_count: number;
  my_role?: GroupRole;
  status?: 'active' | 'expired' | 'pending_deletion';
  deleted_at?: string | null;
  purge_after?: string | null;
  /** AI Memory aktif untuk grup ini (tahap uji terbatas, ditentukan server). */
  memory_enabled?: boolean;
  /** Apakah bergabung ke grup memerlukan persetujuan admin. */
  require_approval?: boolean;
  /** Grup publik/privat berbayar (Star). */
  is_paid?: boolean;
  price_stars?: number;
  my_join_status?: 'member' | 'pending' | 'rejected' | 'none';
  retry_after_seconds?: number;
  my_escrow_stars?: number;
  my_balance?: number;
  member_permissions?: MemberPermissions;
  my_muted_until?: string | null;
  my_is_muted?: boolean;
  my_is_muted_permanent?: boolean;
  my_mute_reason?: string;
  members?: GroupMember[];
}

export interface CreateGroupRequest {
  title: string;
  description?: string;
  avatar_url?: string;
  is_public?: boolean;
  group_username?: string;
  member_ids?: string[];
}

export interface UpdateGroupInfoRequest {
  title?: string;
  description?: string;
  avatar_url?: string;
  remove_avatar?: boolean;
  is_public?: boolean;
  group_username?: string;
  require_approval?: boolean;
}

export interface CreateGroupResponse {
  success: boolean;
  group: GroupDetails;
  message?: string;
}

export interface TransferOwnershipResponse {
  success: boolean;
  group_id: string;
  new_creator_id: string;
  previous_creator_role: 'admin';
  paid_disabled: boolean;
  escrows_refunded: number;
}

export interface SoftDeleteGroupResponse {
  success: boolean;
  group_id: string;
  status: 'pending_deletion';
  deleted_at: string;
  purge_after: string;
  paid_disabled: boolean;
  escrows_refunded: number;
}

export interface RestoreGroupResponse {
  success: boolean;
  group_id: string;
  status: 'active';
}

export interface ActiveDeviceItem {
  id: string;
  name: string;
  platform: string;
  user_agent?: string;
  last_seen_at?: string;
  created_at?: string;
}

export interface ApiError {
  status: number;
  title: string;
  detail: string;
  message?: string;
  code?: string;
  data?: any;
  active_devices?: ActiveDeviceItem[];
}

// ─── Sub-Groups / Forum Topics (Milestone 8.2B) ────────────────────────────

/** Duration options for ephemeral forum topics. */
export type SubGroupTTL = '7_days' | '30_days';

/** Lifecycle status for a forum topic. */
export type SubGroupStatus = 'active' | 'expired';

/**
 * A forum topic (ephemeral sub-group) nested under a parent group.
 * ID format: `sub_<UUIDv4>`; parent format: `grp_<UUIDv4>`.
 */
export interface SubGroup {
  /** Immutable ID: "sub_<UUIDv4>" */
  id: string;
  /** Immutable parent group ID: "grp_<UUIDv4>" */
  parent_id: string;
  title: string;
  description?: string;
  /** true = 🌐 Terbuka (anyone in parent can join directly) */
  is_public: boolean;
  status: SubGroupStatus;
  /** ISO 8601 expiry timestamp */
  expires_at: string;
  /** UUID of creator — immutable, never mutable display_name */
  created_by: string;
  created_at: string;
  member_count: number;
  my_role?: GroupRole;
  /** Whether the current user is already a member */
  is_member?: boolean;
  /** Whether the current user has a pending join-request */
  has_pending_request?: boolean;
  /** Total hari perpanjangan masa aktif yang sudah dipakai (maks 30). Server lama tanpa field = 0. */
  extended_days?: number;
}

/** Satu baris "Forum saya": forum tempat user menjadi anggota topik (GET /api/forums/mine). */
export interface MyForum {
  parent_role?: GroupRole;
  memory_enabled?: boolean;
  memory_state?: 'active' | 'ended' | 'processing' | 'under_review' | 'review_required' | 'published' | 'rejected' | 'failed' | 'quota_exceeded';
  memory_id?: string;
  draft_id?: string;
  id: string;
  parent_id: string;
  parent_title: string;
  parent_avatar_url?: string;
  title: string;
  description?: string;
  member_count: number;
  /** Peran user di topik ini. */
  my_role: GroupRole;
  is_public: boolean;
  status: SubGroupStatus;
  /** Ditentukan server (status + expires_at), bukan dari jam perangkat. */
  is_active: boolean;
  expires_at: string | null;
  remaining_seconds: number;
  created_at: string;
  /** Memori topik ini sudah disetujui admin (pintas ke arsip memori). */
  has_approved_memory: boolean;
}

/** Payload for creating a new forum topic. */
export interface CreateSubGroupRequest {
  title: string;
  description?: string;
  /** Expiry duration. Default: '7_days'. */
  ttl: SubGroupTTL;
  /** Access control: true = public, false = private (requires join-request). */
  is_public: boolean;
}

/** Response envelope for creating a sub-group. */
export interface CreateSubGroupResponse {
  success: boolean;
  group: SubGroup;
  message?: string;
}

/** A pending join-request for a private forum topic. */
export interface JoinRequest {
  id: string;
  conversation_id: string;
  /** UUID of requester — immutable */
  user_id: string;
  username: string;
  display_name: string;
  avatar_url?: string;
  status: 'pending' | 'approved' | 'rejected';
  created_at: string;
  escrow_stars?: number;
  escrow_expires_at?: string;
}

/** Milestone 8.3: Edit Message Request/Response */
export interface EditMessageRequest {
  message_id: string;
  content: string;
}

export interface EditMessageResponse {
  success: boolean;
  message_id: string;
  room_id: string;
  content: string;
  is_edited: boolean;
  edited_at: string;
}

/** Milestone 8.3: Forward Message Request/Response */
export interface ForwardMessageRequest {
  message_id: string;
  target_room_ids: string[];
  plaintext_content?: string;
}

export interface ForwardMessageResponse {
  success: boolean;
  forwarded_count: number;
  messages: Array<{
    id: string;
    room: string;
    from: string;
    content: string;
    is_forwarded: boolean;
    timestamp: string;
  }>;
}

/** Milestone 8.3: Pin Message Request/Response */
export interface PinMessageRequest {
  message_id: string;
  room_id: string;
}

export interface PinMessageResponse {
  success: boolean;
  message_id: string;
  room_id: string;
  is_pinned: boolean;
}

/** Milestone 8.3: Pinned Message Entity */
export interface PinnedMessage {
  id: string;
  conversation_id: string;
  message_id: string;
  pinned_by: string;
  pinned_at: string;
  expires_at?: string;
  message?: Message;
}

/** Milestone 8.3: Pin Conversation Request/Response */
export interface PinConversationRequest {
  room_id: string;
}

export interface PinConversationResponse {
  success: boolean;
  room_id: string;
  is_pinned: boolean;
}

/** Milestone M-Mobile-9.3: Community Social Feed Types */
export interface FeedAuthor {
  id: string;
  username: string;
  display_name: string;
  avatar_url?: string;
  role?: string;
  system_role?: string;
  is_verified?: boolean;
}

export type FeedPostType = 'standard' | 'announcement' | 'article' | 'sponsored' | string;
export type FeedTabKey = 'for_you' | 'following' | 'explore' | 'official';
export type FeedForYouSort = 'recommended' | 'latest';

export interface FeedPost {
  id: string;
  tenant_id: string;
  user_id?: string;
  content: string;
  media_urls?: string[];
  post_type: FeedPostType;
  is_pinned: boolean;
  metadata?: Record<string, any>;
  likes_count: number;
  comments_count: number;
  is_liked: boolean;
  author: FeedAuthor;
  created_at: string;
  updated_at: string;
}

export interface ProfilePostPreview {
  id: string;
  user_id?: string;
  post_type: FeedPostType;
  content: string;
  has_image: boolean;
  preview_image_url?: string;
  likes_count: number;
  comments_count: number;
  is_liked: boolean;
}

export interface FeedComment {
  id: string;
  tenant_id: string;
  post_id: string;
  user_id?: string;
  content: string;
  author: FeedAuthor;
  created_at: string;
}

export interface FeedTimelineResponse {
  posts: FeedPost[];
  next_cursor?: string;
  has_more: boolean;
  latest_official_at?: string;
}

export interface FeedCommentsResponse {
  comments: FeedComment[];
  next_cursor?: string;
  has_more: boolean;
}

export interface FeedLikeResponse {
  liked: boolean;
  likes_count: number;
}

export interface CreateFeedPostRequest {
  content: string;
  media_urls?: string[];
  post_type?: FeedPostType;
  is_pinned?: boolean;
  metadata?: Record<string, any>;
}

export interface CreateFeedCommentRequest {
  content: string;
}

// =========================================================================
// USER CONNECTIONS & FRIENDLIST (Milestone M-Mobile-10)
// =========================================================================
export type ConnectionStatus = 'none' | 'pending' | 'accepted' | 'declined' | 'blocked';
export type ConnectionSourceType = 'in_app_request' | 'phone_contact';

export interface UserConnection {
  id: string;
  tenant_id: string;
  requester_id: string;
  receiver_id: string;
  status: ConnectionStatus;
  source_type: ConnectionSourceType;
  created_at: string;
  updated_at: string;
}

export interface FriendItem {
  id: string;
  username: string;
  display_name: string;
  avatar_url?: string;
  status_message?: string;
  bio?: string;
  role?: string;
  is_verified?: boolean;
  is_private_account?: boolean;
  connection_id: string;
  connected_at: string;
}

export interface PendingRequestItem {
  id: string;
  requester_id: string;
  receiver_id: string;
  direction: 'incoming' | 'outgoing';
  status: ConnectionStatus;
  source_type: ConnectionSourceType;
  peer_id: string;
  peer_username: string;
  peer_display_name: string;
  peer_avatar_url?: string;
  peer_is_verified?: boolean;
  created_at: string;
  updated_at: string;
}

export interface FriendsListResponse {
  friends: FriendItem[];
  next_cursor?: string;
  has_more: boolean;
}

export interface ConnectionStatusResponse {
  status: ConnectionStatus;
  direction?: 'incoming' | 'outgoing' | '';
  connection_id?: string;
  is_private_account: boolean;
  can_message: boolean;
  can_call: boolean;
  blocked_by_me?: boolean;
  blocked_by_them?: boolean;
}

// =========================================================================
// LINK PREVIEW (OpenGraph / oEmbed)
// =========================================================================
export interface LinkPreview {
  url: string;
  title: string;
  description?: string;
  image?: string;
  site_name?: string;
  favicon?: string;
}



