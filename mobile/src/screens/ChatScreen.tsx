import { useFollowContactEnabled } from '../services/appConfigStore';
import { API_CONFIG } from '../api/config';
import { useContactStatus } from '../hooks/useFollowResource';
import { FollowFeedback } from '../components/follow/FollowFeedback';
import { DMContactActions } from '../components/follow/DMContactActions';
import { BottomSheetModal } from '../components/BottomSheetModal';
import { Button } from '../components/Button';
import { SourceRequest, SOURCE_UNAVAILABLE } from '../services/sourceMessage';
import { useReduceMotion } from '../hooks/useReduceMotion';
import {
  createNewMessageAnimationTracker,
  getStableMessageKey,
  NewMessageAnimationTracker,
} from '../utils/chatBubbleAnimation';
/**
 * WuzzChat ChatScreen Component
 * WhatsApp-grade chat timeline with sticky header, realtime WebSocket messaging,
 * optimistic updates, and Anti-Stale Reprocessing Guards.
 * Conforms to Mandatory Dual-Platform Frontend Architecture Rule.
 *
 * M-Mobile-8.2B: Ephemeral Sub-Group room support (fail-closed lock, breadcrumb)
 * M-Mobile-8.2C: Smart breadcrumb header UX & Forum button
 */

import React, { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import {
  View,
  Text,
  StyleSheet,
  FlatList,
  TouchableOpacity,
  KeyboardAvoidingView,
  Platform,
  ActivityIndicator,
  TextInput,
  BackHandler,
  AppState,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import * as ImagePicker from 'expo-image-picker';
import * as Crypto from 'expo-crypto';
import { normalizeReactions, Conversation, ConversationItem, GroupDetails, GroupMember, MemberMuteStatus, MemberPermissions, Message, PinnedMessage, ConnectionStatusResponse } from '../api/types';
import {
  DEFAULT_MEMBER_PERMISSIONS,
  canModerateDeleteGroupMessage,
  formatMuteRemaining,
  formatSlowModeLabel,
  isMemberCurrentlyMuted,
} from '../utils/groupModeration';
import { formatOwnershipDate, isGroupPendingDeletion } from '../utils/groupOwnership';
import { parseGroupInfoUpdatedEvent, resolveDisplayedGroupAvatarUrl } from '../utils/groupAvatar';
import { getUserPublicKey } from '../api/users';
import { groupsApi } from '../api/groups';
import { mediaApi } from '../api/media';
import { messagesApi } from '../api/messages';
import { websocketClient } from '../services/websocket';
import { mediaCache } from '../services/mediaCache';
import { acknowledgeCachedMedia } from '../services/mediaReceipt';
import { useAuth, useCall, useConversations, useMessageActions, useRoomMessages } from '../context';
import { translate, useI18n, type ResolvedLanguage } from '../i18n';
import { useConnection } from '../context/ConnectionContext';
import {
  deriveRoomAESKey,
  cachePeerPublicKey,
  getCachedPeerPublicKey,
  encryptText,
  decryptText,
  isEncryptedMessage,
  extractDMPeerId,
} from '../services/crypto';
import { ensureRoomAESKey } from '../services/roomKeyStore';
import { Avatar } from '../components/Avatar';
import { MessageBubble } from '../components/MessageBubble';
import { ChatInputBar, StagedMedia } from '../components/ChatInputBar';
import { prepareVideo, VideoPrepError, VIDEO_MAX_DURATION_SEC } from '../services/videoPrep';
import { cleanupTempImageUri, prepareImageForUpload } from '../services/imagePrep';
import { MessageActionSheet } from '../components/MessageActionSheet';
import { ReportModal, ReportTarget } from '../components/ReportModal';
import { SubGroupListModal } from '../components/SubGroupListModal';
import { GroupPreviewModal } from '../components/GroupPreviewModal';
import { AuthorizationShield } from '../components/AuthorizationShield';
import { ForwardMessageModal } from '../components/ForwardMessageModal';
import { PinnedMessagesBanner } from '../components/PinnedMessagesBanner';
import { LiveBanner } from '../components/live/LiveBanner';
import { CreateLiveModal } from '../components/live/CreateLiveModal';
import { LiveTicketSheet } from '../components/live/LiveTicketSheet';
import { GroupHeaderFanMenu } from '../components/voice/GroupHeaderFanMenu';
import { VoiceBanner } from '../components/voice/VoiceBanner';
import { CreateVoiceRoomModal } from '../components/voice/CreateVoiceRoomModal';
import { VoiceTicketSheet } from '../components/voice/VoiceTicketSheet';
import { ProPlanModal } from '../components/pro/ProPlanModal';
import { StickerCatalogSheet, StickerProGateBanner } from '../components/stickers';
import { stickerStore, useStickerStore } from '../services/stickerStore';
import { canUserSendSticker, findStickerMetaByMessage } from '../utils/stickerHelpers';
import type { StickerItem, StickerPack } from '../api/stickers';
import { useLive } from '../context/LiveContext';
import { useVoiceRoom } from '../context/VoiceRoomContext';
import { useUnreadMentions } from '../hooks/useUnreadMentions';
import { MentionJumpButton } from '../components/MentionJumpButton';
import { getMessageMentionTier } from '../utils/mentionUtils';
import { isAnyMediaSessionActive } from '../utils/wsBackgroundPolicy';
import type { VoiceCardMetadata, VoiceMode } from '../utils/voiceSession';
import { ChatMediaGalleryModal } from '../components/ChatMediaGalleryModal';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { PrivateAccountNoticeModal } from '../components/PrivateAccountNoticeModal';
import { useTheme, useThemedStyles, ColorTokens, ResolvedScheme } from '../theme';
import { ChatCanvasBackdrop } from '../components/ui/ChatCanvasBackdrop';
import { IconText } from '../components/IconText';
import { Icon } from '../components/Icon';
import { radius, spacing } from '../theme/spacing';
import { quotePreviewText } from '../utils/quotePreview';
import { dayKey } from '../utils/dayLabel';
import { DateSeparator } from '../components/DateSeparator';
import { SystemMessageRow } from '../components/SystemMessageRow';
import { ChatHeaderStatus } from '../components/ChatHeaderStatus';
import { shouldSendTyping } from '../utils/typingTracker';
import { isSystemMessage } from '../utils/systemMessage';
import { getClusterPosition } from '../utils/groupBubble';
import { useGroupRoleLabels } from '../services/appConfigStore';
import { showAlert } from '../services/dialog';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import { showLivePermissionFailure } from '../services/liveMediaPermissions';

export interface ChatScreenProps {
  sourceMessageId?: string;
  conversation: ConversationItem;
  onBack: () => void;
  onOpenGroupInfo?: (group: GroupDetails | ConversationItem) => void;
  /**
   * M-Mobile-8.2C: Called when user taps the breadcrumb or back from a sub-group
   * to navigate to the parent group conversation.
   */
  onNavigateToParent?: (parentGroupId: string) => void;
  /**
   * M-Mobile-8.2B: Parent group conversation (provided when entering a sub-group).
   * Used to fetch parent info for breadcrumb display.
   */
  parentGroupConversation?: ConversationItem | null;
  /** Panah kembali header topik langsung memanggil onBack (bukan ke grup induk); dipakai bila dibuka dari Bubble Forum. */
  backToOrigin?: boolean;
  /** M-Mobile-8.2B: Directly enter a sub-group conversation from the forum modal */
  onEnterSubGroup?: (subConv: Conversation) => void;
  /** Opens UserProfileScreen for the direct chat peer */
  onOpenUserProfile?: (userId: string, username?: string) => void;
  /** Opens PostReader for a feed post shared into the chat */
  onOpenPost?: (postId: string) => void;
  /** Opens LiveRoomScreen for Exclusive Group Live Streaming */
  onOpenLiveRoom?: () => void;
  /** Opens LiveManagementScreen dashboard */
  onOpenLiveManagement?: () => void;
  /** Opens Stars wallet screen for top-up */
  onOpenStarsWallet?: () => void;
}

// Cache anggota untuk @mention per room: TTL 5 menit, satu request berjalan per room, jeda 60 dtk setelah gagal
const MENTION_MEMBERS_TTL_MS = 5 * 60 * 1000;
const MENTION_MEMBERS_RETRY_MS = 60 * 1000;
const mentionMembersCache = new Map<string, { at: number; members: GroupMember[] }>();
const mentionMembersInFlight = new Map<string, Promise<GroupMember[] | null>>();
const mentionMembersFailedAt = new Map<string, number>();

function loadMentionMembers(roomId: string): Promise<GroupMember[] | null> {
  const cached = mentionMembersCache.get(roomId);
  if (cached && Date.now() - cached.at < MENTION_MEMBERS_TTL_MS) return Promise.resolve(cached.members);
  const failedAt = mentionMembersFailedAt.get(roomId);
  if (failedAt && Date.now() - failedAt < MENTION_MEMBERS_RETRY_MS) return Promise.resolve(null);
  const pending = mentionMembersInFlight.get(roomId);
  if (pending) return pending;
  const task = groupsApi
    .getGroupMembers(roomId)
    .then((res) => {
      const list: GroupMember[] = Array.isArray(res) ? res : (res as any)?.members ?? [];
      mentionMembersCache.set(roomId, { at: Date.now(), members: list });
      mentionMembersFailedAt.delete(roomId);
      return list;
    })
    .catch(() => {
      mentionMembersFailedAt.set(roomId, Date.now());
      return null;
    })
    .finally(() => {
      mentionMembersInFlight.delete(roomId);
    });
  mentionMembersInFlight.set(roomId, task);
  return task;
}

export const ChatScreen: React.FC<ChatScreenProps> = ({
  conversation,
  sourceMessageId,
  onBack,
  onOpenGroupInfo,
  onNavigateToParent,
  parentGroupConversation,
  backToOrigin = false,
  onEnterSubGroup,
  onOpenUserProfile,
  onOpenPost,
  onOpenLiveRoom,
  onOpenLiveManagement,
  onOpenStarsWallet,
}) => {
  const followEnabled = useFollowContactEnabled();
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);

  const insets = useSafeAreaInsets();
  const { user, token, e2eeKeyPair } = useAuth();
  const { startCall } = useCall();
  const {
    conversations,
    markConversationAsRead,
    setActiveRoomId,
    setConversationUnreadMentionCount,
    clearConversation,
  } = useConversations();
  const [showContactActions, setShowContactActions] = useState(false);
  const { checkConnectionStatus, sendFriendRequest } = useConnection();

  const [peerConnStatus, setPeerConnStatus] = useState<ConnectionStatusResponse | null>(null);
  const [showPrivateNoticeModal, setShowPrivateNoticeModal] = useState<boolean>(false);
  const [isAddingFriend, setIsAddingFriend] = useState<boolean>(false);

  const roomId = conversation.id;

  // Register active room and optimistically reset unread count (M-Mobile-8.23)
  useEffect(() => {
    if (roomId) {
      setActiveRoomId(roomId);
      markConversationAsRead(roomId);
    }
    return () => {
      setActiveRoomId(null);
    };
  }, [roomId, markConversationAsRead, setActiveRoomId]);

  // Aksi stabil (tidak memicu render); data reaktif hanya untuk room ini lewat useRoomMessages
  const {
    getRoomMessages,
    hydrateRoomFromLocalDB,
    setRoomMessages,
    removeMessage,
    updateMessage,
    markRoomLoading,
    hasMoreOlderMessages,
    isLoadingOlderMessages,
    loadOlderMessages,
    getRoomAESKey,
  } = useMessageActions();

  const {
    messages: latestMessages,
    isLoading: latestLoading,
    hasMoreOlder: roomHasMoreOlder,
    isLoadingOlder: roomIsLoadingOlder,
  } = useRoomMessages(roomId);

  const [sourceData, setSourceData] = useState<{room: string; session: string | null; rows: Message[]} | null>(null);
  const sourceWindow = sourceData?.room === roomId && sourceData.session === token ? sourceData.rows : null;
  const setSourceWindow = useCallback((update: Message[] | null | ((prev: Message[] | null) => Message[] | null)) => {
    setSourceData(prev => {
      const rows = typeof update === 'function' ? update(prev?.room === roomId && prev.session === token ? prev.rows : null) : update;
      return rows ? { room: roomId, session: token, rows } : null;
    });
  }, [roomId, token]);
  const [sourceLoading, setSourceLoading] = useState(false);
  const [sourceError, setSourceError] = useState('');
  const [sourceAttempt, setSourceAttempt] = useState(0);
  const [sourceDismissed, setSourceDismissed] = useState(false);
  const messages = sourceWindow ?? latestMessages;
  const sourceModeRef = useRef(false);
  sourceModeRef.current = !!sourceMessageId && !sourceDismissed;
  const reduceMotion = useReduceMotion();
  const animTrackerRef = useRef<NewMessageAnimationTracker | null>(null);
  if (!animTrackerRef.current) {
    animTrackerRef.current = createNewMessageAnimationTracker(120);
  }
  useEffect(() => {
    animTrackerRef.current?.clear();
  }, [roomId]);
  const isLoading = sourceLoading || (!sourceWindow && latestLoading);
  useEffect(() => {
    setSourceDismissed(false);
  }, [roomId, sourceMessageId, token]);
  useEffect(() => {
    setSourceWindow(null);
    setSourceError('');
    if (!sourceMessageId || sourceDismissed) { setSourceLoading(false); return; }
    const request = new SourceRequest();
    setSourceLoading(true);
    void request.run(signal => messagesApi.getSourceContext(roomId, sourceMessageId, signal)).then(result => {
      if (!result) return;
      setSourceLoading(false);
      if ('error' in result) setSourceError(result.error);
      else setSourceWindow(result.value);
    });
    return () => request.cancel();
  }, [roomId, sourceMessageId, token, sourceAttempt, sourceDismissed]);

  useEffect(() => {
    const update = (kind: 'delete' | 'edit' | 'reaction', data: any) => {
      if ((data.room || data.room_id) !== roomId) return;
      const id = data.id || data.message_id;
      setSourceWindow(prev => {
        if (!prev) return null;
        if (kind === 'delete' && (data.delete_type === 'for_me' || data.delete_for_me)) return prev.filter(m => m.id !== id);
        return prev.map(m => m.id !== id ? m : kind === 'delete'
          ? { ...m, is_deleted: true, content: '🚫 Pesan ini telah dihapus', media_url: undefined, reactions: [] }
          : kind === 'edit' ? { ...m, content: data.new_content || data.content, is_edited: true }
          : { ...m, reactions: normalizeReactions(data.reactions) });
      });
    };
    const subscriptions = [
      websocketClient.on('message_deleted', data => update('delete', data)),
      websocketClient.on('delete_message', data => update('delete', data)),
      websocketClient.on('message_edited', data => update('edit', data)),
      websocketClient.on('reaction', data => update('reaction', data)),
    ];
    return () => subscriptions.forEach(unsubscribe => unsubscribe());
  }, [roomId, token, setSourceWindow]);

  const setMessages = useCallback(
    (updater: Message[] | ((prev: Message[]) => Message[])) => {
      setRoomMessages(roomId, updater);
      setSourceWindow(prev => prev ? (typeof updater === 'function' ? updater(prev) : updater) : null);
    },
    [roomId, setRoomMessages, setSourceWindow]
  );

  // Synchronized callback refs to prevent room mount effect from looping/thrashing
  const getRoomMessagesRef = useRef(getRoomMessages);
  useEffect(() => {
    getRoomMessagesRef.current = getRoomMessages;
  }, [getRoomMessages]);

  const hydrateRoomFromLocalDBRef = useRef(hydrateRoomFromLocalDB);
  useEffect(() => {
    hydrateRoomFromLocalDBRef.current = hydrateRoomFromLocalDB;
  }, [hydrateRoomFromLocalDB]);

  const markRoomLoadingRef = useRef(markRoomLoading);
  useEffect(() => {
    markRoomLoadingRef.current = markRoomLoading;
  }, [markRoomLoading]);

  const [isSending, setIsSending] = useState(false);
  const [stagedMedia, setStagedMedia] = useState<StagedMedia | null>(null);
  const [isUploadingMedia, setIsUploadingMedia] = useState(false);
  const [isPreparingMedia, setIsPreparingMedia] = useState(false);
  const [mediaProgress, setMediaProgress] = useState<number | null>(null);
  const [roomAESKey, setRoomAESKey] = useState<Uint8Array | null>(null);
  const [replyingTo, setReplyingTo] = useState<Message | null>(null);
  const [actionSheetMessage, setActionSheetMessage] = useState<Message | null>(null);
  const [reportTarget, setReportTarget] = useState<ReportTarget | null>(null);
  const [highlightedMessageId, setHighlightedMessageId] = useState<string | null>(null);
  const [memberCount, setMemberCount] = useState<number>(conversation.member_count || 0);
  const [groupDetails, setGroupDetails] = useState<GroupDetails | null>(null);
  // Topik forum dikunci admin saat kita sedang di dalam ruang: server menolak kirim (ack/ERROR "kedaluwarsa") atau
  // penyegaran berkala melihat expires_at/status berubah. `expiryTick` memaksa hitung ulang saat waktu kedaluwarsa terlewat.
  const [forumLockedByServer, setForumLockedByServer] = useState(false);
  const [expiryTick, setExpiryTick] = useState(0);
  // Anggota untuk autocomplete @mention: dimuat malas (baru saat pengguna mengetik "@"), bukan saat membuka room
  const [fetchedMentionMembers, setFetchedMentionMembers] = useState<GroupMember[] | undefined>(undefined);

  // Milestone 8.3: Message Management Suite States
  const [editingMessage, setEditingMessage] = useState<Message | null>(null);
  const [forwardingMessage, setForwardingMessage] = useState<Message | null>(null);
  const [isForwardModalVisible, setIsForwardModalVisible] = useState<boolean>(false);
  const [pinnedMessages, setPinnedMessages] = useState<Array<Message | PinnedMessage>>([]);

  // In-Chat Search States
  const [isSearching, setIsSearching] = useState<boolean>(false);
  const [searchQuery, setSearchQuery] = useState<string>('');
  const [searchResults, setSearchResults] = useState<Message[]>([]);
  const [currentSearchIndex, setCurrentSearchIndex] = useState<number>(0);
  const currentSearchIndexRef = useRef<number>(0);
  const searchResultsRef = useRef<Message[]>([]);
  const searchTimerRef = useRef<any>(null);
  const searchInputRef = useRef<TextInput>(null);

  // DEC-013: Authorization Shield State (403 Forbidden interceptor)
  const [isAccessDenied, setIsAccessDenied] = useState<boolean>(false);
  const [accessDeniedError, setAccessDeniedError] = useState<string | null>(null);

  // DEC-012: Direct Link Public Group Preview State
  const [directPreviewGroup, setDirectPreviewGroup] = useState<GroupDetails | null>(null);

  const currentUserId = user?.id || '';
  const {
    config: liveConfig,
    liveEnabled,
    activeByGroup,
    refreshGroupLive,
    startGroupLive,
    joinLiveSession,
    resumeLiveSession,
  } = useLive();
  const [showCreateLiveModal, setShowCreateLiveModal] = useState(false);
  const openCreatedLive = useRef(false);
  const [showLiveTicketSheet, setShowLiveTicketSheet] = useState(false);

  const {
    config: voiceConfig,
    voiceEnabled,
    activeByGroup: activeVoiceByGroup,
    currentRoom: currentVoiceRoom,
    refreshConfig: refreshVoiceConfig,
    refreshGroupVoice,
    startVoiceRoom,
    joinVoiceRoom,
    leaveVoiceRoom,
    maximizeRoom: maximizeVoiceRoom,
    buyTicket: buyVoiceTicket,
  } = useVoiceRoom();
  const [showCreateVoiceModal, setShowCreateVoiceModal] = useState(false);
  const [voiceCreateMode, setVoiceCreateMode] = useState<VoiceMode>('meeting');
  const [showVoiceTicketSheet, setShowVoiceTicketSheet] = useState(false);
  const [showProPlanModal, setShowProPlanModal] = useState(false);
  const stickerState = useStickerStore();
  const [showStickerCatalog, setShowStickerCatalog] = useState(false);
  const [catalogHighlightPackId, setCatalogHighlightPackId] = useState<string | null>(null);
  const [focusStickerRequest, setFocusStickerRequest] = useState<{ packId: string; nonce: number } | null>(null);
  const [closePickerNonce, setClosePickerNonce] = useState(0);
  const [proGatePackName, setProGatePackName] = useState<string | null>(null);

  useEffect(() => {
    if (currentUserId) {
      void stickerStore.initForUser(currentUserId);
    }
  }, [currentUserId]);
  const [canAdminStartVoice, setCanAdminStartVoice] = useState(false);
  const [groupMemberPerms, setGroupMemberPerms] = useState<MemberPermissions>(DEFAULT_MEMBER_PERMISSIONS);

  // Derived: room type flags (immutable ID-based checks — DEC-008)
  const isSubGroup =
    typeof conversation.id === 'string' && conversation.id.startsWith('sub_');
  const isParentGroup =
    typeof conversation.id === 'string' && conversation.id.startsWith('grp_');
  const activeLiveInfo = isParentGroup ? activeByGroup[conversation.id] ?? null : null;
  const activeVoiceInfo = isParentGroup ? activeVoiceByGroup[conversation.id] ?? null : null;
  const myGroupRole = groupDetails?.my_role || conversation.my_role;
  const isCreatorOrAdmin = myGroupRole === 'creator' || myGroupRole === 'admin';
  const canCreatePaidVoice = myGroupRole === 'creator' || (myGroupRole === 'admin' && canAdminStartVoice);
  const canMemberStartVoice =
    myGroupRole === 'member' && (groupMemberPerms.start_voice_room ?? groupDetails?.member_permissions?.start_voice_room ?? true);
  const canStartGroupLive = isParentGroup && liveEnabled && isCreatorOrAdmin;
  const canStartGroupVoice = isParentGroup && voiceEnabled && (canCreatePaidVoice || canMemberStartVoice);

  useEffect(() => {
    if (!isParentGroup || !liveEnabled || !conversation.id) return;
    void refreshGroupLive(conversation.id);
  }, [isParentGroup, liveEnabled, conversation.id, refreshGroupLive]);

  useEffect(() => {
    if (!isParentGroup || !voiceEnabled || !conversation.id) return;
    void refreshGroupVoice(conversation.id);
  }, [isParentGroup, voiceEnabled, conversation.id, refreshGroupVoice]);

  const proceedJoinOrBuyVoice = useCallback(async () => {
    if (!activeVoiceInfo) return;
    const rm = activeVoiceInfo.room;
    if (rm.is_paid && !activeVoiceInfo.has_ticket && !activeVoiceInfo.can_manage) {
      setShowVoiceTicketSheet(true);
      return;
    }
    try {
      await joinVoiceRoom(conversation.id, rm.id);
    } catch (err: any) {
      const code = err?.code || err?.data?.code;
      if (code === 'ticket_required') {
        setShowVoiceTicketSheet(true);
        return;
      }
      showAlert('Gagal Masuk Ruang Suara', err?.message || 'Tidak dapat bergabung ke ruang suara.');
    }
  }, [activeVoiceInfo, joinVoiceRoom, conversation.id]);

  const handleJoinOrBuyVoice = useCallback(async () => {
    if (!activeVoiceInfo) return;
    if (currentVoiceRoom && currentVoiceRoom.id === activeVoiceInfo.room.id) {
      maximizeVoiceRoom();
      return;
    }
    if (currentVoiceRoom && currentVoiceRoom.id !== activeVoiceInfo.room.id) {
      showAlert(
        'Pindah Obrolan Suara?',
        `Anda sedang berada di "${currentVoiceRoom.title}". Keluar dari sesi tersebut untuk bergabung ke "${activeVoiceInfo.room.title}"?`,
        [
          { text: 'Batal', style: 'cancel' },
          {
            text: 'Keluar & Gabung',
            onPress: () => {
              void leaveVoiceRoom().then(() => proceedJoinOrBuyVoice());
            },
          },
        ]
      );
      return;
    }
    await proceedJoinOrBuyVoice();
  }, [activeVoiceInfo, currentVoiceRoom, maximizeVoiceRoom, leaveVoiceRoom, proceedJoinOrBuyVoice]);

  const handleSelectVoiceCreate = useCallback(
    (mode: VoiceMode) => {
      const openModal = () => {
        setVoiceCreateMode(mode);
        setShowCreateVoiceModal(true);
      };
      if (currentVoiceRoom) {
        showAlert(
          'Pindah Obrolan Suara?',
          `Anda sedang berada di "${currentVoiceRoom.title}". Keluar dari sesi tersebut untuk memulai obrolan suara baru?`,
          [
            { text: 'Batal', style: 'cancel' },
            { text: 'Keluar & Mulai', onPress: () => { void leaveVoiceRoom().then(openModal); } },
          ]
        );
        return;
      }
      openModal();
    },
    [currentVoiceRoom, leaveVoiceRoom]
  );

  const handlePressVoiceCard = useCallback(
    (_card: VoiceCardMetadata) => {
      void handleJoinOrBuyVoice();
    },
    [handleJoinOrBuyVoice]
  );

  const handleJoinOrBuyLive = useCallback(async () => {
    if (!activeLiveInfo) return;
    const sess = activeLiveInfo.session;
    if (sess.is_paid && !activeLiveInfo.has_ticket && !activeLiveInfo.can_manage) {
      setShowLiveTicketSheet(true);
      return;
    }
    try {
      await joinLiveSession(sess.id);
      onOpenLiveRoom?.();
    } catch (err: any) {
      const code = err?.code || err?.data?.code;
      if (code === 'ticket_required') {
        setShowLiveTicketSheet(true);
      } else {
        showAlert('Tidak Dapat Masuk Live', err?.message || 'Gagal bergabung ke sesi Live.');
      }
    }
  }, [activeLiveInfo, joinLiveSession, onOpenLiveRoom]);

  const handleResumeGroupLive = useCallback(async () => {
    if (!activeLiveInfo) return;
    try {
      await resumeLiveSession(activeLiveInfo.session.id);
      onOpenLiveRoom?.();
    } catch (err: any) {
      if (showLivePermissionFailure(err)) return;
      showAlert('Gagal Melanjutkan Live', err?.message || 'Tidak dapat melanjutkan sesi Live.');
    }
  }, [activeLiveInfo, onOpenLiveRoom, resumeLiveSession]);

  useEffect(() => {
    if (showCreateLiveModal || !openCreatedLive.current) return;
    openCreatedLive.current = false;
    onOpenLiveRoom?.();
  }, [showCreateLiveModal, onOpenLiveRoom]);
  const isGroup =
    conversation.is_group === true ||
    conversation.type === 'group' ||
    conversation.type === 'subgroup' ||
    isParentGroup ||
    isSubGroup;
  const isDirect = !isGroup;
  const isRegularGroup = isGroup && !isSubGroup;

  const liveConversation = conversations.find((c) => c.id === roomId || c.room_id === roomId);
  const isConversationNotifyMuted = Boolean(
    liveConversation?.is_notify_muted ?? conversation.is_notify_muted
  );

  // Pelacakan mention presisi khusus grup reguler (sub-grup di-skip sesuai cakupan saat ini)
  const {
    unreadMentionCount,
    enqueueLiveMention,
    markVisibleMessageIds,
    peekNextMentionId,
  } = useUnreadMentions({
    roomId,
    enabled: isRegularGroup,
    onCountChange: setConversationUnreadMentionCount,
  });
  const enqueueLiveMentionRef = useRef(enqueueLiveMention);
  enqueueLiveMentionRef.current = enqueueLiveMention;
  const markVisibleMentionsRef = useRef(markVisibleMessageIds);
  markVisibleMentionsRef.current = markVisibleMessageIds;

  // Stabilitas Fabric: viewabilityConfig & onViewableItemsChanged wajib dalam useRef tetap (tidak pernah inline)
  const mentionViewabilityConfigRef = useRef({
    itemVisiblePercentThreshold: 40,
    minimumViewTime: 150,
  });
  const onViewableItemsChangedRef = useRef(
    ({ viewableItems }: { viewableItems: Array<{ item?: Message }> }) => {
      const ids: string[] = [];
      for (const entry of viewableItems) {
        if (entry?.item?.id) ids.push(entry.item.id);
      }
      if (ids.length > 0) {
        markVisibleMentionsRef.current(ids);
      }
    }
  );

  // DEC-020 / SWR: Check if this group is already an established/known conversation
  // (opened from chat list, has role, has last_message/history, or cached in SQLite/memory)
  const isKnownGroupMember = useMemo(() => {
    if (!isGroup) return true;
    return Boolean(
      conversation.my_role ||
      conversation.last_message !== undefined ||
      conversation.unread_count !== undefined ||
      conversation.updated_at ||
      (messages && messages.length > 0)
    );
  }, [
    isGroup,
    conversation.my_role,
    conversation.last_message,
    conversation.unread_count,
    conversation.updated_at,
    messages,
  ]);

  // Pre-flight check state for groups (only blocks UI if group is an unverified direct link)
  const [isVerifyingGroup, setIsVerifyingGroup] = useState<boolean>(
    isGroup && !isKnownGroupMember
  );

  // M-Mobile-8.2B: Sub-group / forum topic state
  const [parentGroupDetails, setParentGroupDetails] = useState<GroupDetails | null>(null);
  const [showForumModal, setShowForumModal] = useState(false);

  // Milestone M-Mobile-8.5: Contact Profile & Verified Identity modal

  // Milestone M-Mobile-8.30: Room Media & Document Gallery modal
  const [showMediaGallery, setShowMediaGallery] = useState(false);

  const [peerPublicKey, setPeerPublicKey] = useState<string | undefined>(conversation.peer_public_key);

  const flatListRef = useRef<FlatList>(null);
  const scrollRetryRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const scrollRetryCount = useRef(0);
  useEffect(() => {
    scrollRetryCount.current = 0;
    return () => { if (scrollRetryRef.current) clearTimeout(scrollRetryRef.current); };
  }, [roomId, token, sourceMessageId, sourceAttempt]);
  // Inverted list: newest message at index 0 so the chat opens at the bottom with no scroll jump
  const invertedMessages = useMemo(() => [...messages].reverse(), [messages]);
  const lastHandledMsgIdRef = useRef<string | null>(null);
  const roomAESKeyRef = useRef<Uint8Array | null>(null);
  const isPrependingRef = useRef<boolean>(false);
  const isLoadingOlderRef = useRef<boolean>(false);
  const isNearBottomRef = useRef<boolean>(true);
  const hasInitialScrolledRef = useRef<boolean>(false);
  const [showScrollBottomBtn, setShowScrollBottomBtn] = useState<boolean>(false);
  // Tombol panah-bawah disembunyikan saat picker emoji terbuka (kalau tidak, menimpa grid emoji)
  const [emojiPickerOpen, setEmojiPickerOpen] = useState<boolean>(false);
  const [unreadWhileScrolled, setUnreadWhileScrolled] = useState<number>(0);

  const handleScrollToBottom = useCallback(() => {
    isNearBottomRef.current = true;
    setShowScrollBottomBtn(false);
    setUnreadWhileScrolled(0);
    flatListRef.current?.scrollToOffset({ offset: 0, animated: true });
  }, []);

  // Load older messages for reverse infinite scroll
  const handleLoadOlder = useCallback(async () => {
    if (isLoadingOlderRef.current || isLoadingOlderMessages(roomId) || !hasMoreOlderMessages(roomId)) {
      return;
    }
    isLoadingOlderRef.current = true;
    isPrependingRef.current = true;
    try {
      await loadOlderMessages(roomId);
    } finally {
      isLoadingOlderRef.current = false;
      setTimeout(() => {
        isPrependingRef.current = false;
      }, 400);
    }
  }, [hasMoreOlderMessages, isLoadingOlderMessages, loadOlderMessages, roomId]);

  // Handle scroll and track if user is near bottom
  const handleScroll = useCallback(
    (event: any) => {
      const { contentOffset, contentSize, layoutMeasurement } = event.nativeEvent;
      const offsetY = contentOffset?.y ?? 0;

      // Track if user is near the bottom (<= 150px from bottom)
      // List is inverted: offset 0 is the newest message (visual bottom)
      const distanceFromBottom = offsetY;
      const distanceFromOldest = (contentSize?.height ?? 0) - (offsetY + (layoutMeasurement?.height ?? 0));
      const nearBottom = distanceFromBottom <= 150;
      isNearBottomRef.current = nearBottom;

      // Show scroll-to-bottom FAB when user scrolled up more than 300px
      const shouldShowBtn = distanceFromBottom > 300;
      setShowScrollBottomBtn(shouldShowBtn);
      if (nearBottom) {
        setUnreadWhileScrolled(0);
      }

      // Trigger older messages fetch when scrolling near top
      if (
        distanceFromOldest <= 40 &&
        hasMoreOlderMessages(roomId) &&
        !isLoadingOlderMessages(roomId) &&
        messages.length >= 20
      ) {
        handleLoadOlder();
      }
    },
    [handleLoadOlder, hasMoreOlderMessages, isLoadingOlderMessages, messages.length, roomId]
  );

  // Fail-Closed: a forum topic is locked if expired
  const [myMuteStatus, setMyMuteStatus] = useState<MemberMuteStatus | null>(null);
  const [canAdminDeleteMessages, setCanAdminDeleteMessages] = useState(false);
  const [slowModeRemainingSec, setSlowModeRemainingSec] = useState(0);

  const effectiveParentGroupId = useMemo(() => {
    if (isParentGroup) return roomId;
    if (isSubGroup) return parentGroupDetails?.id || groupDetails?.parent_id || conversation.parent_id || '';
    return '';
  }, [isParentGroup, isSubGroup, roomId, parentGroupDetails?.id, groupDetails?.parent_id, conversation.parent_id]);

  const effectiveGroupRole = useMemo(() => {
    if (isDirect) return undefined;
    if (isSubGroup) {
      return parentGroupDetails?.my_role || groupDetails?.my_role;
    }
    return groupDetails?.my_role;
  }, [isDirect, isSubGroup, parentGroupDetails?.my_role, groupDetails?.my_role]);

  const isOrdinaryGroupMember = !isDirect && effectiveGroupRole !== 'creator' && effectiveGroupRole !== 'admin';

  const refreshGroupModerationState = useCallback(async () => {
    if (!effectiveParentGroupId || !effectiveParentGroupId.startsWith('grp_')) return;
    try {
      const res = await groupsApi.getGroupPermissions(effectiveParentGroupId);
      if (res?.permissions?.member_permissions) {
        setGroupMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...res.permissions.member_permissions });
      }
      if (res?.my_mute) {
        setMyMuteStatus(res.my_mute);
      }
      if (res?.my_role === 'creator') {
        setCanAdminDeleteMessages(true);
        setCanAdminStartVoice(true);
      } else if (res?.my_role === 'admin' && res?.my_effective_admin_permissions) {
        setCanAdminDeleteMessages(Boolean(res.my_effective_admin_permissions.delete_messages));
        setCanAdminStartVoice(Boolean(res.my_effective_admin_permissions.start_voice_room));
      } else {
        setCanAdminDeleteMessages(false);
        setCanAdminStartVoice(false);
      }
    } catch {
      // Abaikan error jaringan sementara; server tetap menegakkan fail-closed
    }
  }, [effectiveParentGroupId]);

  useEffect(() => {
    setGroupMemberPerms(DEFAULT_MEMBER_PERMISSIONS);
    setMyMuteStatus(null);
    setCanAdminDeleteMessages(false);
    setSlowModeRemainingSec(0);
    if (effectiveParentGroupId) {
      refreshGroupModerationState();
    }
  }, [roomId, effectiveParentGroupId, refreshGroupModerationState]);

  useEffect(() => {
    if (!effectiveParentGroupId) return;
    const unsubPerms = websocketClient.on('group_permissions_updated', (data: any) => {
      if (data?.room !== effectiveParentGroupId) return;
      const mp = data?.metadata?.permissions?.member_permissions;
      if (mp) {
        setGroupMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...mp });
      } else {
        refreshGroupModerationState();
      }
    });
    const unsubMuted = websocketClient.on('group_member_muted', (data: any) => {
      if (data?.room !== effectiveParentGroupId) return;
      if (data?.to === currentUserId || data?.metadata?.user_id === currentUserId) {
        if (data?.metadata) {
          setMyMuteStatus(data.metadata as MemberMuteStatus);
        } else {
          refreshGroupModerationState();
        }
      }
    });
    const unsubUnmuted = websocketClient.on('group_member_unmuted', (data: any) => {
      if (data?.room !== effectiveParentGroupId) return;
      if (data?.to === currentUserId || data?.metadata?.user_id === currentUserId) {
        setMyMuteStatus({
          user_id: currentUserId || '',
          group_id: effectiveParentGroupId,
          is_muted: false,
          is_permanent: false,
        });
      }
    });
    const refreshOwnership = (data: any) => {
      if (data?.room !== effectiveParentGroupId && data?.room !== roomId) return;
      if (data?.type === 'group_pending_deletion') {
        setGroupDetails((prev) =>
          prev
            ? {
                ...prev,
                status: 'pending_deletion',
                deleted_at: data?.metadata?.deleted_at ?? prev.deleted_at ?? null,
                purge_after: data?.metadata?.purge_after ?? prev.purge_after ?? null,
              }
            : prev
        );
      } else if (data?.type === 'group_restored') {
        setGroupDetails((prev) =>
          prev
            ? {
                ...prev,
                status: 'active',
                deleted_at: null,
                purge_after: null,
              }
            : prev
        );
      }
      groupsApi
        .getGroupDetails(roomId)
        .then((fresh) => {
          if (fresh) setGroupDetails(fresh);
        })
        .catch(() => {});
      refreshGroupModerationState();
    };
    const unsubTransfer = websocketClient.on('group_ownership_transferred', refreshOwnership);
    const unsubPendingDel = websocketClient.on('group_pending_deletion', refreshOwnership);
    const unsubRestored = websocketClient.on('group_restored', refreshOwnership);
    return () => {
      unsubPerms();
      unsubMuted();
      unsubUnmuted();
      unsubTransfer();
      unsubPendingDel();
      unsubRestored();
    };
  }, [effectiveParentGroupId, currentUserId, refreshGroupModerationState]);

  useEffect(() => {
    if (!isGroup || !roomId) return;
    const unsubInfo = websocketClient.on('group_info_updated', (raw: any) => {
      const ev = parseGroupInfoUpdatedEvent(raw);
      if (!ev || ev.groupId !== roomId) return;
      setGroupDetails((prev) => {
        if (!prev) return prev;
        return {
          ...prev,
          title: ev.title ?? prev.title,
          avatar_url: ev.avatarUrl !== undefined ? ev.avatarUrl : prev.avatar_url,
        };
      });
    });
    return () => {
      unsubInfo();
    };
  }, [isGroup, roomId]);

  // Fallback sinkronisasi metadata grup dari ConversationContext saat WS sempat putus (mis. kembali dari GroupInfoScreen)
  const syncedGroupConv = useMemo(
    () => (isGroup && roomId ? conversations.find((c) => c.id === roomId) : undefined),
    [isGroup, roomId, conversations]
  );
  const prevSyncedGroupRef = useRef<{ roomId: string; title?: string; avatarUrl?: string } | null>(null);
  useEffect(() => {
    if (!syncedGroupConv || !roomId) return;
    const prevSeen = prevSyncedGroupRef.current;
    const nextTitle = syncedGroupConv.title;
    const nextAvatar = syncedGroupConv.avatar_url ?? '';
    prevSyncedGroupRef.current = { roomId, title: nextTitle, avatarUrl: nextAvatar };
    if (!prevSeen || prevSeen.roomId !== roomId) return;
    if (prevSeen.title === nextTitle && prevSeen.avatarUrl === nextAvatar) return;
    setGroupDetails((prev) => {
      if (!prev) return prev;
      const mergedTitle = nextTitle || prev.title;
      if (prev.title === mergedTitle && (prev.avatar_url ?? '') === nextAvatar) return prev;
      return { ...prev, title: mergedTitle, avatar_url: nextAvatar };
    });
  }, [roomId, syncedGroupConv?.title, syncedGroupConv?.avatar_url]);

  useEffect(() => {
    if (slowModeRemainingSec <= 0) return;
    const t = setInterval(() => {
      setSlowModeRemainingSec((s) => (s > 1 ? s - 1 : 0));
    }, 1000);
    return () => clearInterval(t);
  }, [slowModeRemainingSec]);

  const isCurrentUserMuted = useMemo(() => {
    if (isDirect || effectiveGroupRole === 'creator') return false;
    const mutedUntil = myMuteStatus ? myMuteStatus.muted_until : groupDetails?.my_muted_until;
    const isPerm = myMuteStatus ? myMuteStatus.is_permanent : groupDetails?.my_is_muted_permanent;
    return isMemberCurrentlyMuted(mutedUntil, isPerm);
  }, [isDirect, effectiveGroupRole, myMuteStatus, groupDetails?.my_muted_until, groupDetails?.my_is_muted_permanent, expiryTick]);

  const activeMuteLabel = useMemo(() => {
    if (!isCurrentUserMuted) return '';
    const mutedUntil = myMuteStatus ? myMuteStatus.muted_until : groupDetails?.my_muted_until;
    const isPerm = myMuteStatus ? myMuteStatus.is_permanent : groupDetails?.my_is_muted_permanent;
    const rem = formatMuteRemaining(mutedUntil, isPerm, Date.now(), language);
    const reason = (myMuteStatus ? myMuteStatus.reason : groupDetails?.my_mute_reason) || '';
    return reason
      ? t('chat.screen.mutedWithReason', { remaining: rem, reason })
      : t('chat.screen.mutedUntilBanner', { remaining: rem });
  }, [isCurrentUserMuted, myMuteStatus, groupDetails?.my_muted_until, groupDetails?.my_is_muted_permanent, groupDetails?.my_mute_reason, language, t]);

  const isAdminOnlyLocked = isParentGroup && isOrdinaryGroupMember && !groupMemberPerms.send_messages;
  const isMediaBlockedForMember = isParentGroup && isOrdinaryGroupMember && !groupMemberPerms.send_media;
  const isGroupLockedForDeletion = isGroupPendingDeletion((groupDetails as any)?.status);

  const isForumExpired = useMemo(() => {
    if (!isSubGroup) return false;
    if (forumLockedByServer) return true;
    const details = groupDetails as any;
    if (details?.status === 'expired') return true;
    if (details?.expires_at) {
      return new Date(details.expires_at).getTime() <= Date.now();
    }
    return false;
    // expiryTick sengaja jadi dependensi: waktu berjalan walau groupDetails tidak berubah.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isSubGroup, groupDetails, forumLockedByServer, expiryTick]);

  // Reset kunci lokal saat berpindah ruang.
  useEffect(() => {
    setForumLockedByServer(false);
  }, [roomId]);

  // Topik aktif: segarkan expires_at/status tiap 30 dtk agar penguncian oleh admin (akhiri sekarang) terlihat tanpa
  // menunggu pengguna mencoba mengirim, dan kunci otomatis saat waktu kedaluwarsa terlewat.
  useEffect(() => {
    if (!isSubGroup || isForumExpired || isAccessDenied) return;
    let cancelled = false;
    const timer = setInterval(() => {
      setExpiryTick((t) => t + 1);
      groupsApi
        .getGroupDetails(roomId)
        .then((fresh) => {
          if (cancelled || !fresh) return;
          const f = fresh as any;
          setGroupDetails((prev) =>
            prev ? ({ ...prev, expires_at: f.expires_at ?? (prev as any).expires_at, status: f.status ?? (prev as any).status } as any) : prev
          );
        })
        .catch(() => {});
    }, 30_000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [isSubGroup, isForumExpired, isAccessDenied, roomId]);

  const title =
    groupDetails?.title || conversation.title || conversation.peer_nickname || t('chats.item.defaultName');
  const avatarUrl = isGroup
    ? resolveDisplayedGroupAvatarUrl(groupDetails, conversation.avatar_url || conversation.peer_avatar_url)
    : (conversation.avatar_url || conversation.peer_avatar_url || '');

  // Milestone M-Mobile-8.5: Deterministic peer resolution for 1-on-1 direct chat
  const resolvedPeerId = useMemo(() => {
    if (conversation.peer_id) return conversation.peer_id;
    if (roomId.startsWith('dm_')) {
      return extractDMPeerId(roomId, currentUserId);
    }
    if (conversation.participants?.length) {
      const other = conversation.participants.find((p) => p.id !== currentUserId);
      return other?.id || '';
    }
    return '';
  }, [conversation.peer_id, conversation.participants, roomId, currentUserId]);

  const selfDirect = isDirect && resolvedPeerId === currentUserId;
  const contact = useContactStatus(isDirect && !selfDirect ? resolvedPeerId : undefined, roomId);
  const dmRestricted = followEnabled && isDirect && !selfDirect && contact.data?.can_send_dm !== true;
  const dmConfirmedRestricted = followEnabled && isDirect && !selfDirect && contact.data?.can_send_dm === false;
  const showDmRestrictedBanner = dmRestricted && (contact.data?.can_send_dm === false || Boolean(contact.error));
  const dmRestrictedRef = useRef(dmRestricted);
  dmRestrictedRef.current = dmRestricted;

  useEffect(() => websocketClient.on('conversation_cleared', (message: any) => {
    if (!message.cleared_at || (message.room || message.room_id) !== roomId ||
      (message.tenant_id && message.tenant_id !== API_CONFIG.TENANT_ID)) return;
    setSourceWindow(null);
    setSourceDismissed(true);
    setReplyingTo(null);
    setEditingMessage(null);
    setStagedMedia(null);
  }), [roomId, token, setSourceWindow]);

  // Real-time DM peer presence (initialized from GET /api/conversations peer_online + live WS presence/room_users)
  const [isPeerOnline, setIsPeerOnline] = useState<boolean>(Boolean(conversation.peer_online));
  const pendingSendTimersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map());

  useEffect(() => {
    setIsPeerOnline(Boolean(conversation.peer_online));
  }, [conversation.id, conversation.peer_online]);

  useEffect(() => {
    if (!isDirect || !resolvedPeerId) return;
    const unsubPresence = websocketClient.on('presence', (data: any) => {
      if (data?.from === resolvedPeerId) {
        setIsPeerOnline(data.status === 'online');
      }
    });
    const unsubRoomUsers = websocketClient.on('room_users', (data: any) => {
      const targetRoom = data?.room || data?.room_id;
      if (targetRoom !== roomId || !Array.isArray(data?.users)) return;
      const peerPresent = data.users.some((u: any) => u?.id === resolvedPeerId);
      if (peerPresent) {
        setIsPeerOnline(true);
      }
    });
    return () => {
      unsubPresence();
      unsubRoomUsers();
    };
  }, [isDirect, resolvedPeerId, roomId]);

  useEffect(() => {
    const timers = pendingSendTimersRef.current;
    return () => {
      timers.forEach((timer) => clearTimeout(timer));
      timers.clear();
    };
  }, []);

  const scheduleSendAckTimeout = useCallback(
    (msgId: string) => {
      const existing = pendingSendTimersRef.current.get(msgId);
      if (existing) clearTimeout(existing);
      const timer = setTimeout(() => {
        pendingSendTimersRef.current.delete(msgId);
        setRoomMessages(roomId, (prev) =>
          prev.map((m) => (m.id === msgId && m.status === 'sending' ? { ...m, status: 'failed' } : m))
        );
      }, 15000);
      pendingSendTimersRef.current.set(msgId, timer);
    },
    [roomId, setRoomMessages]
  );

  // Subjudul header bebas nested ternary
  const headerSubtitleText = useMemo(() => {
    if (isDirect) {
      const presenceLabel = isPeerOnline ? t('common.online') : t('common.offline');
      return roomAESKey ? `${presenceLabel} · 🔒 E2EE` : presenceLabel;
    }
    return memberCount > 0 ? t('chat.screen.membersCount', { count: memberCount }) : t('chat.screen.groupDefault');
  }, [isDirect, isPeerOnline, roomAESKey, memberCount, t]);

  // Load connection status with peer for 1-on-1 Direct Chat (Milestone M-Mobile-10)
  useEffect(() => {
    if (followEnabled || !isDirect || !resolvedPeerId) return;
    let isMounted = true;
    checkConnectionStatus(resolvedPeerId)
      .then((status) => {
        if (isMounted) setPeerConnStatus(status);
      })
      .catch((err) => {
        console.warn('[ChatScreen] Failed to fetch peer connection status:', err);
      });
    return () => {
      isMounted = false;
    };
  }, [isDirect, resolvedPeerId, checkConnectionStatus, followEnabled]);

  const isCallRestricted = followEnabled ? isDirect && contact.data?.can_call !== true : Boolean(
    isDirect &&
      peerConnStatus &&
      peerConnStatus.is_private_account &&
      peerConnStatus.status !== 'accepted'
  );

  const handleAddFriendFromChat = useCallback(async () => {
    const peerId = resolvedPeerId || conversation.peer_id || '';
    if (!peerId) return;
    setIsAddingFriend(true);
    try {
      await sendFriendRequest(peerId);
      setPeerConnStatus(await checkConnectionStatus(peerId));

    } catch (err) {
      console.warn('[ChatScreen] Failed to send friend request:', err);
    } finally {
      setIsAddingFriend(false);
    }
  }, [resolvedPeerId, conversation.peer_id, sendFriendRequest, checkConnectionStatus]);

  // WebRTC 1-on-1 Voice Calling Handler (DEC-CALL-03: Real Contact User ID)
  const handleVoiceCall = useCallback(async () => {
    if (isGroup) return;
    const peerId = resolvedPeerId || conversation.peer_id || '';
    const peerNickname = title || conversation.name || conversation.peer_nickname || 'Pengguna';
    const peerAvatar = avatarUrl || conversation.avatar_url || conversation.peer_avatar_url;

    if (followEnabled) {
      await startCall(roomId, peerId, peerNickname, peerAvatar);
      return;
    }

    // Guard Akun Privat & Pertemanan
    if (isCallRestricted || (peerConnStatus && !peerConnStatus.can_call)) {
      setShowPrivateNoticeModal(true);
      return;
    }

    // Jika peerConnStatus belum termuat, lakukan pengecekan langsung sebelum menelpon
    if (!peerConnStatus && peerId) {
      try {
        const status = await checkConnectionStatus(peerId);
        setPeerConnStatus(status);
        if (!status.can_call) {
          setShowPrivateNoticeModal(true);
          return;
        }
      } catch {
        setShowPrivateNoticeModal(true);
        return; // A failed lookup must not start a call.
      }
    }

    await startCall(roomId, peerId, peerNickname, peerAvatar);
  }, [
    isGroup,
    followEnabled,
    resolvedPeerId,
    conversation,
    title,
    avatarUrl,
    isCallRestricted,
    peerConnStatus,
    checkConnectionStatus,
    startCall,
    roomId,
  ]);

  // Helper deterministik untuk mendapatkan nama pengirim pesan (human-readable, anti-raw UUID)
  const getMessageSenderName = useCallback(
    (msg?: Message | null, displayLanguage: ResolvedLanguage = 'id') => {
      if (!msg) return '';
      const isSelf =
        msg.sender_id === currentUserId ||
        msg.from === currentUserId ||
        (Boolean(user?.username) && msg.from === user?.username);

      if (isSelf) return translate(displayLanguage, 'common.you');
      if (isDirect) return title;
      if (
        msg.nickname &&
        !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(msg.nickname)
      ) {
        return msg.nickname;
      }
      return translate(displayLanguage, 'chat.input.defaultUser');
    },
    [currentUserId, user?.username, isDirect, title]
  );

  // Breadcrumb parent name (M-Mobile-8.2C)
  const parentGroupName = useMemo(() => {
    if (!isSubGroup) return null;
    return (
      parentGroupDetails?.title ||
      parentGroupConversation?.title ||
      parentGroupConversation?.name ||
      null
    );
  }, [isSubGroup, parentGroupDetails, parentGroupConversation]);

  // onBack (fungsi inline dari navigator) dan isKnownGroupMember berubah tiap render; bila jadi dependensi effect
  // di bawah, request detail grup yang sedang jalan dibatalkan lalu diulang, hasilnya terbuang dan server
  // menerima request berulang. Dibaca lewat ref agar effect hanya jalan sekali per room.
  const onBackRef = useRef(onBack);
  onBackRef.current = onBack;
  const isKnownGroupMemberRef = useRef(isKnownGroupMember);
  isKnownGroupMemberRef.current = isKnownGroupMember;

  const handleRequestMentionMembers = useCallback(() => {
    if (!isGroup || fetchedMentionMembers) return;
    loadMentionMembers(roomId)
      .then((members) => {
        if (members) setFetchedMentionMembers(members);
      })
      .catch(() => {});
  }, [isGroup, roomId, fetchedMentionMembers]);

  // Load & verify group details if group room
  useEffect(() => {
    if (!isGroup) {
      setIsVerifyingGroup(false);
      return;
    }
    let mounted = true;
    if (!isKnownGroupMemberRef.current) {
      setIsVerifyingGroup(true);
    }

    groupsApi
      .getGroupDetails(roomId)
      .then((details) => {
        if (!mounted) return;
        if (details) {
          setGroupDetails(details);
          if (details.member_count) {
            setMemberCount(details.member_count);
          }

          // DEC-012: If group is public and current user is not a member yet, show preview modal
          const isUserMember = Boolean(details.my_role || (details as any).is_member);
          // Subgrup privat via tautan: anggota grup induk pun tidak boleh masuk tanpa
          // keanggotaan subgrup (ajukan izin lewat daftar forum).
          if (!details.is_public && !isUserMember) {
            setIsAccessDenied(true);
            setAccessDeniedError('Akses ditolak: Anda bukan anggota grup ini');
            setIsVerifyingGroup(false);
            markRoomLoading(roomId, false);
            return;
          }
          if (details.is_public && !isUserMember) {
            console.log('[ChatScreen] Direct link to unjoined public group -> show preview modal');
            setDirectPreviewGroup(details);
          }
        }
        setIsVerifyingGroup(false);
      })
      .catch((err: any) => {
        if (!mounted) return;
        console.warn('[ChatScreen] Could not fetch group details:', err);

        // DEC-013: 403 Forbidden Gatekeeper & Authorization Shield
        const isForbidden =
          err?.status === 403 ||
          (err?.detail && err.detail.toLowerCase().includes('akses ditolak')) ||
          (err?.detail && err.detail.toLowerCase().includes('bukan anggota')) ||
          (err?.message && err.message.toLowerCase().includes('akses ditolak')) ||
          (err?.message && err.message.toLowerCase().includes('bukan anggota'));

        if (sourceMessageId) {
          setSourceError([403, 404].includes(err?.status) ? SOURCE_UNAVAILABLE : 'Konteks pesan gagal dimuat. Periksa koneksi lalu coba lagi.');
        } else if (isForbidden) {
          setIsAccessDenied(true);
          setAccessDeniedError(getUserErrorMessage(err, 'Akses ditolak: Anda bukan anggota grup ini'));
        } else if (!isKnownGroupMemberRef.current) {
          showAlert('Gagal Memuat Grup', getUserErrorMessage(err, 'Grup tidak dapat diakses.'));
          onBackRef.current();
        } else {
          // Resilient SWR: if network failed on an already known group, keep viewing cached messages
          console.warn('[ChatScreen] Could not refresh group details in background, keeping local view');
        }
        setIsVerifyingGroup(false);
        markRoomLoading(roomId, false);
      });

    return () => {
      mounted = false;
    };
  }, [isGroup, roomId]);

  // M-Mobile-8.2C: Fetch parent group info for breadcrumb when in a sub-group
  useEffect(() => {
    if (!isSubGroup) return;

    // Try from groupDetails.parent_id (populated after group detail fetch)
    const parentId =
      (groupDetails as any)?.parent_id ||
      conversation.parent_id ||
      parentGroupConversation?.id;

    if (!parentId) return;
    let mounted = true;

    groupsApi
      .getGroupDetails(parentId)
      .then((details) => {
        if (mounted && details) setParentGroupDetails(details);
      })
      .catch((err) => {
        console.log('[ChatScreen] Could not fetch parent group details:', err);
      });

    return () => { mounted = false; };
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isSubGroup, (groupDetails as any)?.parent_id, parentGroupConversation?.id]);


  // 0. Resolve Peer Public Key & Derive Room AES Key (ECDH + HKDF)
  useEffect(() => {
    // Segera bersihkan kunci room sebelumnya saat berpindah room agar pesan tidak pernah terenkripsi dengan kunci room lama!
    roomAESKeyRef.current = null;
    setRoomAESKey(null);
    setPeerPublicKey(undefined);

    if (!isDirect) return;

    let mounted = true;

    async function resolvePeerAndKey() {
      let peerId = conversation.peer_id || '';
      if (!peerId && roomId.startsWith('dm_')) {
        peerId = extractDMPeerId(roomId, currentUserId);
      }
      if (!peerId && conversation.participants?.length) {
        const other = conversation.participants.find((p) => p.id !== currentUserId);
        peerId = other?.id || '';
      }

      let peerPubKey = conversation.peer_public_key || (peerId ? getCachedPeerPublicKey(peerId) : undefined);
      if (!peerPubKey && peerId) {
        try {
          peerPubKey = (await getUserPublicKey(peerId)) || undefined;
          if (peerPubKey) {
            cachePeerPublicKey(peerId, peerPubKey);
          }
        } catch (err) {
          console.warn('[ChatScreen] Could not fetch peer public key:', err);
        }
      } else if (peerPubKey && peerId) {
        cachePeerPublicKey(peerId, peerPubKey);
      }

      if (peerPubKey && mounted) {
        setPeerPublicKey(peerPubKey);
      }

      if (!peerPubKey) {
        console.log('[ChatScreen] Peer does not have a registered public key yet.');
        return;
      }

      if (!e2eeKeyPair?.privateKeyHex) {
        console.log('[ChatScreen] Current device does not have an active private key yet.');
        return;
      }

      try {
        const derived = await ensureRoomAESKey(currentUserId, e2eeKeyPair.privateKeyHex, peerPubKey, roomId);
        if (mounted) {
          roomAESKeyRef.current = derived;
          setRoomAESKey(derived);
        }
      } catch (err) {
        console.error('[ChatScreen] Failed to derive room AES key:', err);
      }
    }

    resolvePeerAndKey();

    return () => {
      mounted = false;
    };
  }, [isDirect, conversation.peer_id, conversation.peer_public_key, conversation.participants, roomId, currentUserId, e2eeKeyPair]);

  // Teks kutipan balasan tidak boleh berupa ciphertext (mis. masuk lewat notifikasi saat kunci belum siap)
  const safeQuotePreview = useCallback(
    (msg: Message): string => {
      if (msg.media_type === 'sticker') {
        return t('stickers.snippetLabel');
      }
      const text = quotePreviewText(msg);
      if (!isEncryptedMessage(text)) return text;
      const key = roomAESKeyRef.current;
      if (key) {
        try {
          return decryptText(key, text);
        } catch {
          /* jatuh ke placeholder */
        }
      }
      return '🔒 Pesan terenkripsi';
    },
    []
  );

  // 0B. Retroactively decrypt loaded messages once AES key is established
  useEffect(() => {
    if (!roomAESKey) return;
    if (!messages.some((m) => isEncryptedMessage(m.content) || isEncryptedMessage(m.reply_to?.content))) return;
    setMessages((prev) =>
      prev.map((m) => {
        if (isEncryptedMessage(m.content)) {
          try {
            const plain = decryptText(roomAESKey, m.content);
            return { ...m, content: plain, is_encrypted: true, decrypt_failed: false };
          } catch {
            return { ...m, content: '🔒 Pesan terenkripsi (kunci tidak cocok)', is_encrypted: true };
          }
        }
        if (m.reply_to && isEncryptedMessage(m.reply_to.content)) {
          let quoted = '🔒 Pesan terenkripsi';
          try {
            quoted = decryptText(roomAESKey, m.reply_to.content ?? '');
          } catch {
            /* biarkan placeholder */
          }
          return { ...m, reply_to: { ...m.reply_to, content: quoted } };
        }
        return m;
      })
    );
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [roomAESKey, messages]);

  // 0C. Fetch initial pinned messages for this room
  useEffect(() => {
    if (isVerifyingGroup || isAccessDenied || directPreviewGroup) return;

    let mounted = true;
    messagesApi
      .getPinnedMessages(roomId)
      .then((pins) => {
        if (!mounted || !pins) return;
        setPinnedMessages(pins);
      })
      .catch((err) => {
        console.warn('[ChatScreen] Could not fetch pinned messages:', err);
      });

    return () => {
      mounted = false;
    };
  }, [roomId, isVerifyingGroup, isAccessDenied, directPreviewGroup]);

  // 1. Load History & Join Room on Mount (Clean History State Sync via WebSocket)
  useEffect(() => {
    hasInitialScrolledRef.current = false;
    isNearBottomRef.current = true;
    setShowScrollBottomBtn(false);
    setUnreadWhileScrolled(0);

    // DEC-013 / DEC-012: Suppress WebSocket join & false timeout if:
    // 1. Still verifying group pre-flight
    // 2. Access is denied (HTTP 403 Forbidden)
    // 3. Waiting for public group preview confirmation
    if (isVerifyingGroup || isAccessDenied || directPreviewGroup) {
      return;
    }

    // Only set loading to true if we don't have cached messages in memory or local SQLite! (0ms SWR render)
    const cached = getRoomMessagesRef.current(roomId);
    if (!cached || cached.length === 0) {
      hydrateRoomFromLocalDBRef.current(roomId).then((localMsgs) => {
        if (!localMsgs || localMsgs.length === 0) {
          markRoomLoadingRef.current(roomId, true);
        }
      });
    }

    // Timeout safety in case history event is empty or room is newly created
    const timeout = setTimeout(() => {
      markRoomLoadingRef.current(roomId, false);
    }, 4000);

    // Event 'history' ditangani SATU kali oleh listener terpusat di MessageContext (merekonsiliasi, menyimpan, dan
    // menurunkan penanda loading). Layar ini hanya menghentikan timeout pengaman saat riwayat room ini tiba.
    const unsubscribeHistory = websocketClient.on('history', (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (targetRoom && targetRoom !== roomId) return;
      clearTimeout(timeout);
    });

    // Join room via WebSocket & send read receipt.
    // If WS is not yet OPEN (e.g. right after QR transfer), joinRoom returns false;
    // the state-change listener below joins once the connection becomes 'connected'.
    const joined = websocketClient.joinRoom(roomId);
    if (joined) {
      websocketClient.sendReceipt(roomId, 'read');
    }

    // Server hanya menaruh koneksi di room setelah 'join', dan koneksi baru (hasil reconnect) belum ada di room mana pun;
    // 'history' juga hanya dikirim saat join, jadi pesan yang masuk selama koneksi putus baru muncul bila join diulang.
    // onStateChange memanggil listener SEKETIKA dengan status saat ini (panggilan pertama): di situ hanya join ulang bila
    // join awal gagal (WS belum OPEN). Setelahnya, SETIAP transisi ke 'connected' = koneksi baru -> join ulang sekali.
    let firstStateCall = true;
    const unsubscribeWsState = websocketClient.onStateChange((state) => {
      const isInitialCall = firstStateCall;
      firstStateCall = false;
      if (state !== 'connected') return;
      if (isInitialCall && joined) return;
      console.log('[ChatScreen] WS connected — (re)joining room:', roomId);
      websocketClient.joinRoom(roomId);
      websocketClient.sendReceipt(roomId, 'read');
    });

    let leftRoomInBg = false;
    const appStateSub = AppState.addEventListener('change', (nextState) => {
      if (nextState === 'background') {
        if (!isAnyMediaSessionActive()) {
          leftRoomInBg = true;
          websocketClient.leaveRoom(roomId);
        }
        return;
      }
      if (nextState === 'active' && leftRoomInBg) {
        leftRoomInBg = false;
        // Jika WS sudah aktif, langsung gabung lagi. Jika belum, listener WS
        // akan bergabung saat koneksi berikutnya mencapai status 'connected'.
        if (websocketClient.getState() === 'connected') {
          websocketClient.joinRoom(roomId);
          websocketClient.sendReceipt(roomId, 'read');
        }
      }
    });

    return () => {
      clearTimeout(timeout);
      appStateSub.remove();
      unsubscribeHistory();
      unsubscribeWsState();
      if (!isAnyMediaSessionActive()) {
        websocketClient.leaveRoom(roomId);
      }
      markRoomLoadingRef.current(roomId, false);
    };
  }, [
    roomId,
    isVerifyingGroup,
    isAccessDenied,
    directPreviewGroup,
  ]);


  // 2. Realtime WebSocket Listeners (Anti-Stale Reprocessing Guard)
  useEffect(() => {
    if (isAccessDenied) return;

    // A. Incoming Message Listener (Active Room: Send read receipt and scroll)
    const unsubscribeMessage = websocketClient.on('message', (incoming: any) => {
      const targetRoom = incoming.room || incoming.room_id;
      if (targetRoom !== roomId) return;

      const incomingId = incoming.id || incoming.request_id;
      if (incomingId && incomingId === lastHandledMsgIdRef.current) {
        return;
      }
      if (incomingId) {
        lastHandledMsgIdRef.current = incomingId;
      }

      const isIncomingFromOther =
        incoming.sender_id !== currentUserId &&
        incoming.from !== currentUserId &&
        !(Boolean(user?.username) && incoming.from === user?.username);
      if (
        incomingId &&
        isIncomingFromOther &&
        !sourceModeRef.current &&
        isNearBottomRef.current
      ) {
        animTrackerRef.current?.markNew(incomingId);
      }

      if (isIncomingFromOther) {
        websocketClient.sendReceipt(roomId, 'read');
        markConversationAsRead(roomId);
        if (
          isRegularGroup &&
          incomingId &&
          getMessageMentionTier(incoming.mentions, currentUserId, incoming.content, user?.username) !== null
        ) {
          enqueueLiveMentionRef.current(incomingId);
        }
      }

      if (!sourceModeRef.current && isNearBottomRef.current) {
        setTimeout(() => {
          flatListRef.current?.scrollToOffset({ offset: 0, animated: true });
        }, 100);
      } else {
        setUnreadWhileScrolled((prev) => prev + 1);
      }
    });

    // A2. Server menolak kirim karena topik sudah dikunci (ack error / pesan sistem "ERROR: ... kedaluwarsa")
    const isExpiredRejection = (text: unknown) =>
      typeof text === 'string' && /kedaluwarsa/i.test(text) && /terkunci|dikunci|kedaluwarsa/i.test(text);
    const unsubscribeAck = websocketClient.on('ack', (ack: any) => {
      if (ack?.status === 'error' && ack?.content === 'STICKER_PRO_REQUIRED') {
        if (ack?.request_id) {
          setMessages((prev) =>
            prev.map((m) => (m.id === ack.request_id ? { ...m, status: 'failed' } : m)),
          );
        }
        setProGatePackName('');
        void stickerStore.refresh(true);
        return;
      }
      if (!isSubGroup) return;
      if (ack?.status === 'error' && isExpiredRejection(ack?.content) && (!ack.room || ack.room === roomId)) {
        setForumLockedByServer(true);
      }
    });
    const unsubscribeSystem = websocketClient.on('system', (msg: any) => {
      if (msg?.code === 'STICKER_PRO_REQUIRED') {
        setProGatePackName('');
        return;
      }
      if (msg?.code === 'MENTION_ALL_COOLDOWN' && (!msg?.room || msg.room === roomId)) {
        showAlert(t('chats.mention.cooldownTitle'), t('chats.mention.cooldownBody'));
        return;
      }
      if (!isSubGroup) return;
      const content = msg?.content;
      if (typeof content === 'string' && content.startsWith('ERROR:') && isExpiredRejection(content)) {
        setForumLockedByServer(true);
      }
    });

    // B. Pinned Messages Banner Sync
    const unsubscribePinned = websocketClient.on('message_pinned', (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (targetRoom !== roomId) return;

      messagesApi
        .getPinnedMessages(roomId)
        .then((pins) => {
          if (pins) {
            setPinnedMessages(pins);
          }
        })
        .catch(() => {});
    });

    // C. Message Unpinned Listener
    const unsubscribeUnpinned = websocketClient.on('message_unpinned', (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (targetRoom !== roomId) return;

      const targetId = data.id || data.message_id;
      if (targetId) {
        setPinnedMessages((prev) =>
          prev.filter((p: any) => (p.message_id || p.id) !== targetId)
        );
      }
    });

    // D. Sinkronisasi kartu rekap Live saat sesi grup berakhir permanen
    let liveRecapSyncTimer: ReturnType<typeof setTimeout> | null = null;
    const unsubscribeLiveEnded = websocketClient.on('live_ended', (data: any) => {
      const targetRoom = data?.room || data?.room_id;
      if (targetRoom && targetRoom !== roomId) return;
      if (liveRecapSyncTimer) clearTimeout(liveRecapSyncTimer);
      liveRecapSyncTimer = setTimeout(() => {
        websocketClient.joinRoom(roomId);
      }, 350);
    });

    return () => {
      if (liveRecapSyncTimer) clearTimeout(liveRecapSyncTimer);
      unsubscribeMessage();
      unsubscribeAck();
      unsubscribeSystem();
      unsubscribePinned();
      unsubscribeUnpinned();
      unsubscribeLiveEnded();
    };
  }, [roomId, currentUserId, user?.username, isAccessDenied, isSubGroup]);

  // 3. Image Picker Handlers
  const handlePickCamera = async () => {
    try {
      const permission = await ImagePicker.requestCameraPermissionsAsync();
      if (!permission.granted) {
        showAlert(
          'Izin Kamera Dibutuhkan',
          'Aplikasi membutuhkan izin kamera untuk mengambil foto secara langsung.'
        );
        return;
      }

      const result = await ImagePicker.launchCameraAsync({
        mediaTypes: ['images'],
        quality: 0.8,
        allowsEditing: false,
        exif: false,
      });

      if (!result.canceled && result.assets && result.assets.length > 0) {
        const asset = result.assets[0];
        setStagedMedia({
          uri: asset.uri,
          fileName: asset.fileName || `camera_${Date.now()}.jpg`,
          fileSize: asset.fileSize,
          mimeType: asset.mimeType || 'image/jpeg',
          width: asset.width,
          height: asset.height,
        });
      }
    } catch (err) {
      console.warn('[ChatScreen] Error launching camera:', err);
      showAlert('Gagal Mengakses Kamera', 'Terjadi kesalahan saat membuka kamera perangkat.');
    }
  };

  // Menyiapkan video (validasi durasi, kompres, thumbnail) lalu menaruhnya sebagai lampiran siap kirim.
  const stageVideoAsset = async (asset: ImagePicker.ImagePickerAsset) => {
    setIsPreparingMedia(true);
    setMediaProgress(0);
    try {
      const prepared = await prepareVideo(asset.uri, {
        fileName: asset.fileName,
        durationMs: asset.duration,
        onProgress: setMediaProgress,
      });
      setStagedMedia({
        uri: prepared.uri,
        fileName: prepared.fileName,
        fileSize: prepared.fileSize,
        mimeType: prepared.mimeType,
        width: prepared.width,
        height: prepared.height,
        mediaType: 'video',
        thumbUri: prepared.thumbUri,
        thumbSize: prepared.thumbSize,
        durationMs: prepared.durationMs,
      });
    } catch (err) {
      console.warn('[ChatScreen] Gagal menyiapkan video:', err);
      showAlert(
        'Video Tidak Bisa Dikirim',
        err instanceof VideoPrepError ? err.message : 'Terjadi kesalahan saat menyiapkan video. Coba video lain.'
      );
    } finally {
      setIsPreparingMedia(false);
      setMediaProgress(null);
    }
  };

  const handlePickVideo = async () => {
    try {
      const permission = await ImagePicker.requestCameraPermissionsAsync();
      if (!permission.granted) {
        showAlert(
          'Izin Kamera Dibutuhkan',
          'Aplikasi membutuhkan izin kamera untuk merekam video secara langsung.'
        );
        return;
      }

      const result = await ImagePicker.launchCameraAsync({
        mediaTypes: ['videos'],
        videoMaxDuration: VIDEO_MAX_DURATION_SEC,
        allowsEditing: false,
      });

      if (!result.canceled && result.assets && result.assets.length > 0) {
        void stageVideoAsset(result.assets[0]);
      }
    } catch (err) {
      console.warn('[ChatScreen] Error launching video camera:', err);
      showAlert('Gagal Mengakses Kamera', 'Terjadi kesalahan saat membuka kamera perangkat.');
    }
  };

  const handlePickGallery = async () => {
    try {
      const permission = await ImagePicker.requestMediaLibraryPermissionsAsync();
      if (!permission.granted) {
        showAlert(
          'Izin Galeri Dibutuhkan',
          'Aplikasi membutuhkan izin akses galeri untuk memilih foto dari perangkat Anda.'
        );
        return;
      }

      const result = await ImagePicker.launchImageLibraryAsync({
        mediaTypes: ['images', 'videos'],
        quality: 0.8,
        allowsEditing: false,
        exif: false,
      });

      if (!result.canceled && result.assets && result.assets.length > 0) {
        const asset = result.assets[0];
        if (asset.type === 'video') {
          void stageVideoAsset(asset);
          return;
        }
        setStagedMedia({
          uri: asset.uri,
          fileName: asset.fileName || `gallery_${Date.now()}.jpg`,
          fileSize: asset.fileSize,
          mimeType: asset.mimeType || 'image/jpeg',
          width: asset.width,
          height: asset.height,
        });
      }
    } catch (err) {
      console.warn('[ChatScreen] Error launching gallery:', err);
      showAlert('Gagal Mengakses Galeri', 'Terjadi kesalahan saat membuka galeri foto.');
    }
  };

  const handleCancelStagedMedia = () => {
    setStagedMedia(null);
  };

  const handleMediaLoaded = useCallback(
    (msg: Message) => {
      acknowledgeCachedMedia(msg, currentUserId, mediaApi.acknowledgeMediaDownload).catch(() => {
        // Do not retry in a loop; a later opening can retry a failed ACK.
        console.warn('[ChatScreen] Media ACK failed');
      });
    },
    [currentUserId, roomId]
  );

  // 4. Handle Send Message (Optimistic UI + Media Upload + Transparent E2EE)
  const handleSendMessage = useCallback(
    async (text: string, media?: StagedMedia | null, mentions?: string[]) => {
      if (dmRestrictedRef.current) { showAlert(t('follow.message'), t('follow.dmUnavailable')); return; }
      const trimmedText = text.trim();
      if (!trimmedText && !media) return;
      if (isCurrentUserMuted) {
        showAlert(t('chat.screen.mutedTitle'), activeMuteLabel || t('chat.screen.mutedError'));
        return;
      }
      if (isAdminOnlyLocked) {
        showAlert(t('chat.screen.announcementTitle'), t('chat.screen.adminOnlyBanner'));
        return;
      }
      if (isMediaBlockedForMember && media) {
        showAlert(t('chat.screen.mediaRestrictedTitle'), t('chat.screen.mediaDisabledError'));
        return;
      }
      if (isParentGroup && isOrdinaryGroupMember && slowModeRemainingSec > 0) {
        showAlert(t('chat.screen.slowModeTitle'), t('chat.screen.slowModeWait', { seconds: slowModeRemainingSec }));
        return;
      }
      if (isParentGroup && isOrdinaryGroupMember && groupMemberPerms.slow_mode_seconds > 0) {
        setSlowModeRemainingSec(groupMemberPerms.slow_mode_seconds);
      }

      const msgId = Crypto.randomUUID();
      const nowIso = new Date().toISOString();

      let uploadedMediaUrl: string | undefined;
      let uploadedFileName: string | undefined;
      let uploadedFileSize: number | undefined;

      // A. Jika ada lampiran media, unggah ke backend storage terlebih dahulu
      if (media) {
        setIsUploadingMedia(true);
        setMediaProgress(0);
        let preparedImageUri: string | null = null;
        try {
          let uploadRes;
          let cacheSourceUri = media.uri;
          if (media.mediaType === 'video' && media.thumbUri && media.thumbSize && media.fileSize) {
            uploadRes = await mediaApi.uploadVideo({
              uri: media.uri,
              fileName: media.fileName || `video_${Date.now()}.mp4`,
              fileSize: media.fileSize,
              thumbUri: media.thumbUri,
              thumbSize: media.thumbSize,
              onProgress: setMediaProgress,
            });
          } else {
            const isImageAttachment =
              media.mediaType === 'image' ||
              (!media.mediaType && (media.mimeType || 'image/jpeg').toLowerCase().startsWith('image/'));
            if (isImageAttachment) {
              const prepared = await prepareImageForUpload(media.uri, {
                fileName: media.fileName,
                mimeType: media.mimeType,
                profile: 'chat',
              });
              preparedImageUri = prepared.uri;
              cacheSourceUri = prepared.uri;
              uploadRes = await mediaApi.uploadMedia(prepared.uri, prepared.fileName, prepared.mimeType);
            } else {
              uploadRes = await mediaApi.uploadMedia(media.uri, media.fileName, media.mimeType);
            }
          }
          uploadedMediaUrl = uploadRes.url;
          uploadedFileName = uploadRes.file_name;
          uploadedFileSize = uploadRes.file_size;

          // DEC-034: Persist local copy of uploaded media to cache before rendering optimistic bubble
          // so CachedChatImage/MessageBubble hits local cache immediately without re-downloading from R2.
          await mediaCache.saveLocalFileToCache(cacheSourceUri, msgId, uploadedMediaUrl, uploadedFileName).catch((cacheErr) => {
            console.warn('[ChatScreen] Failed to cache sent media:', cacheErr);
          });
        } catch (err: any) {
          console.error('[ChatScreen] Media upload failed:', err);
          showAlert(
            media.mediaType === 'video' ? 'Gagal Mengunggah Video' : 'Gagal Mengunggah Gambar',
            getUserErrorMessage(err, 'Terjadi kesalahan saat mengunggah ke server. Coba lagi.')
          );
          setIsUploadingMedia(false);
          return;
        } finally {
          if (preparedImageUri) {
            await cleanupTempImageUri(media.uri, preparedImageUri);
          }
          setIsUploadingMedia(false);
          setMediaProgress(null);
        }
      }

      // B. Enkripsi teks caption via AES-256-GCM jika percakapan direct chat (Fail-Closed: tidak pernah turun diam-diam ke plaintext)
      let payloadToSend = trimmedText;
      let isEncrypted = false;

      if (isDirect && trimmedText) {
        if (!roomAESKeyRef.current) {
          showAlert(
            'Kunci Enkripsi Belum Siap',
            'Sedang menyiapkan enkripsi end-to-end untuk obrolan ini. Tunggu sebentar lalu coba kirim lagi.'
          );
          return;
        }
        try {
          payloadToSend = encryptText(roomAESKeyRef.current, trimmedText);
          isEncrypted = true;
        } catch (err) {
          console.error('[ChatScreen] Encryption failed (fail-closed):', err);
          showAlert(
            'Gagal Mengenkripsi Pesan',
            'Pesan tidak dikirim demi menjaga privasi end-to-end. Silakan coba lagi.'
          );
          return;
        }
      }

      // Quoted Reply Context (plaintext untuk UI lokal, terenkripsi di wire untuk DM E2EE)
      const replyPayload = replyingTo
        ? {
            id: replyingTo.id,
            nickname: getMessageSenderName(replyingTo),
            content: safeQuotePreview(replyingTo),
            media_url: replyingTo.media_url,
            media_type: replyingTo.media_type,
          }
        : undefined;
      let wireReplyPayload = replyPayload;
      if (isDirect && replyPayload?.content && roomAESKeyRef.current && !isEncryptedMessage(replyPayload.content)) {
        try {
          wireReplyPayload = {
            ...replyPayload,
            content: encryptText(roomAESKeyRef.current, replyPayload.content),
          };
        } catch (err) {
          console.warn('[ChatScreen] Reply quote encryption failed, omitting plaintext quote:', err);
          wireReplyPayload = { ...replyPayload, content: '' };
        }
      }

      // C. Render optimistic di timeline
      const optimisticMsg: Message = {
        id: msgId,
        client_key: msgId,
        room_id: roomId,
        sender_id: currentUserId,
        content: trimmedText,
        is_encrypted: isEncrypted,
        created_at: nowIso,
        timestamp: nowIso,
        status: 'sending',
        reply_to: replyPayload,
        mentions,
        media_url: uploadedMediaUrl || (media ? media.uri : undefined),
        media_type: media ? (media.mediaType ?? 'image') : undefined,
        local_thumb_uri: media?.mediaType === 'video' ? media.thumbUri : undefined,
        file_name: uploadedFileName || media?.fileName,
        file_size: uploadedFileSize || media?.fileSize,
      };

      animTrackerRef.current?.markNew(msgId);
      setMessages((prev) => [...prev, optimisticMsg]);
      setStagedMedia(null);
      setReplyingTo(null);
      isNearBottomRef.current = true;
      setTimeout(() => {
        flatListRef.current?.scrollToOffset({ offset: 0, animated: true });
      }, 50);

      // D. Kirim pesan WebSocket lengkap dengan metadata media dan reply_to jika ada
      const mediaOptions = uploadedMediaUrl
        ? {
            media_url: uploadedMediaUrl,
            media_type: media?.mediaType ?? 'image',
            file_name: uploadedFileName,
            file_size: uploadedFileSize,
          }
        : undefined;

      if (dmRestrictedRef.current) { setMessages(prev => prev.map(m => m.id === msgId ? { ...m, status: 'failed' } : m)); return; }
      const sent = websocketClient.sendMessage(
        roomId,
        payloadToSend,
        msgId,
        mediaOptions,
        wireReplyPayload,
        msgId,
        mentions
      );
      if (sent) {
        scheduleSendAckTimeout(msgId);
      } else {
        setMessages((prev) =>
          prev.map((m) => (m.id === msgId ? { ...m, status: 'failed' } : m))
        );
      }
    },
    [roomId, currentUserId, isDirect, replyingTo, title, safeQuotePreview, scheduleSendAckTimeout]
  );

  // 4a-bis. Handle Send Sticker (Optimistic UI + Client/Server PRO Gate)
  const handleSendSticker = useCallback(
    (sticker: StickerItem, pack: StickerPack) => {
      if (
        dmRestrictedRef.current ||
        isGroupLockedForDeletion ||
        isForumExpired ||
        isCurrentUserMuted ||
        isAdminOnlyLocked ||
        isMediaBlockedForMember ||
        slowModeRemainingSec > 0
      ) {
        return;
      }
      if (!canUserSendSticker(pack.access_tier, stickerState.userPlan)) {
        setProGatePackName(pack.name);
        return;
      }
      stickerStore.recordRecent(sticker.id);

      const msgId = `msg_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`;
      const nowIso = new Date().toISOString();
      const replyPayload = replyingTo
        ? {
            id: replyingTo.id,
            nickname: getMessageSenderName(replyingTo),
            content: safeQuotePreview(replyingTo),
            media_url: replyingTo.media_url,
            media_type: replyingTo.media_type,
          }
        : undefined;
      let wireReplyPayload = replyPayload;
      if (isDirect && replyPayload?.content && roomAESKeyRef.current && !isEncryptedMessage(replyPayload.content)) {
        try {
          wireReplyPayload = {
            ...replyPayload,
            content: encryptText(roomAESKeyRef.current, replyPayload.content),
          };
        } catch {
          wireReplyPayload = { ...replyPayload, content: '' };
        }
      }

      const optimisticMsg: Message = {
        id: msgId,
        client_key: msgId,
        room_id: roomId,
        sender_id: currentUserId,
        content: '[Stiker]',
        is_encrypted: false,
        created_at: nowIso,
        timestamp: nowIso,
        status: 'sending',
        reply_to: replyPayload,
        media_url: sticker.image_url,
        media_type: 'sticker',
        file_name: sticker.id,
        file_size: sticker.file_size,
      };

      animTrackerRef.current?.markNew(msgId);
      setMessages((prev) => [...prev, optimisticMsg]);
      setReplyingTo(null);
      isNearBottomRef.current = true;
      setTimeout(() => {
        flatListRef.current?.scrollToOffset({ offset: 0, animated: true });
      }, 50);

      const sent = websocketClient.sendMessage(
        roomId,
        '[Stiker]',
        msgId,
        {
          media_url: sticker.image_url,
          media_type: 'sticker',
          file_name: sticker.id,
          file_size: sticker.file_size,
        },
        wireReplyPayload,
        msgId,
      );
      if (sent) {
        scheduleSendAckTimeout(msgId);
      } else {
        setMessages((prev) =>
          prev.map((m) => (m.id === msgId ? { ...m, status: 'failed' } : m)),
        );
      }
    },
    [
      roomId,
      currentUserId,
      isDirect,
      replyingTo,
      stickerState.userPlan,
      isGroupLockedForDeletion,
      isForumExpired,
      isCurrentUserMuted,
      isAdminOnlyLocked,
      isMediaBlockedForMember,
      slowModeRemainingSec,
      safeQuotePreview,
      scheduleSendAckTimeout,
    ],
  );

  const handleToggleFavoriteSticker = useCallback(
    async (targetStickerId: string) => {
      const res = await stickerStore.toggleFavorite(targetStickerId);
      if (res.limitReached) {
        showAlert(t('stickers.favorites'), t('stickers.favoriteLimitReached'));
      }
    },
    [t],
  );

  const handleViewStickerPack = useCallback(
    (msg: Message) => {
      const meta = findStickerMetaByMessage(stickerState.packs, msg);
      setCatalogHighlightPackId(meta?.pack.id ?? null);
      setShowStickerCatalog(true);
    },
    [stickerState.packs],
  );

  // 4b. Handle Send Audio Voice Note (WhatsApp Store-and-Forward + Optimistic UI)
  const handleSendAudio = useCallback(
    async (uri: string, durationSeconds: number, fileSize?: number) => {
      if (dmRestrictedRef.current) { showAlert(t('follow.message'), t('follow.dmUnavailable')); return; }
      const msgId = Crypto.randomUUID();
      mediaCache.registerLocalSource(msgId, uri);
      const nowIso = new Date().toISOString();
      const fileName = `voice_note_${Date.now()}.m4a`;

      // Quoted Reply Context (plaintext lokal, terenkripsi di wire untuk DM E2EE)
      const replyPayload = replyingTo
        ? {
            id: replyingTo.id,
            nickname: getMessageSenderName(replyingTo),
            content: safeQuotePreview(replyingTo),
            media_url: replyingTo.media_url,
            media_type: replyingTo.media_type,
          }
        : undefined;
      let wireAudioReplyPayload = replyPayload;
      if (isDirect && replyPayload?.content && roomAESKeyRef.current && !isEncryptedMessage(replyPayload.content)) {
        try {
          wireAudioReplyPayload = {
            ...replyPayload,
            content: encryptText(roomAESKeyRef.current, replyPayload.content),
          };
        } catch (err) {
          console.warn('[ChatScreen] Audio reply quote encryption failed:', err);
          wireAudioReplyPayload = { ...replyPayload, content: '' };
        }
      }

      // A. Render optimistic audio bubble in timeline immediately (0ms)
      const optimisticMsg: Message = {
        id: msgId,
        client_key: msgId,
        room_id: roomId,
        sender_id: currentUserId,
        content: '',
        is_encrypted: false,
        created_at: nowIso,
        timestamp: nowIso,
        status: 'sending',
        reply_to: replyPayload,
        media_url: uri, // local uri so user can play their own voice note immediately
        media_type: 'audio',
        file_name: fileName,
        file_size: fileSize,
      };

      animTrackerRef.current?.markNew(msgId);
      setMessages((prev) => [...prev, optimisticMsg]);
      setReplyingTo(null);
      isNearBottomRef.current = true;
      setTimeout(() => {
        flatListRef.current?.scrollToOffset({ offset: 0, animated: true });
      }, 50);

      // B. Upload audio file to storage in background
      try {
        const uploadRes = await mediaApi.uploadMedia(uri, fileName, 'audio/m4a');

        // DEC-034: Persist local copy of sent voice note to cache before switching message to remote URL
        await mediaCache.saveLocalFileToCache(uri, msgId, uploadRes.url, uploadRes.file_name).catch((cacheErr) => {
          console.warn('[ChatScreen] Failed to cache sent voice note:', cacheErr);
        });

        // C. Send WebSocket message with uploaded remote URL
        const mediaOptions = {
          media_url: uploadRes.url,
          media_type: 'audio',
          file_name: uploadRes.file_name,
          file_size: uploadRes.file_size,
        };

        if (dmRestrictedRef.current) { setMessages(prev => prev.map(m => m.id === msgId ? { ...m, status: 'failed' } : m)); return; }
        const sent = websocketClient.sendMessage(
          roomId,
          '',
          msgId,
          mediaOptions,
          wireAudioReplyPayload,
          msgId
        );

        if (sent) {
          // Pertahankan status 'sending' hingga server mengirim ACK/receipt (jangan ubah prematur ke 'sent')
          setMessages((prev) =>
            prev.map((m) =>
              m.id === msgId
                ? {
                    ...m,
                    media_url: uploadRes.url,
                    file_name: uploadRes.file_name,
                    file_size: uploadRes.file_size,
                  }
                : m
            )
          );
          scheduleSendAckTimeout(msgId);
        } else {
          setMessages((prev) =>
            prev.map((m) => (m.id === msgId ? { ...m, status: 'failed' } : m))
          );
        }
      } catch (err: any) {
        console.error('[ChatScreen] Audio upload failed:', err);
        setMessages((prev) =>
          prev.map((m) => (m.id === msgId ? { ...m, status: 'failed' } : m))
        );
        showAlert(
          'Gagal Mengunggah Pesan Suara',
          getUserErrorMessage(err, 'Terjadi kesalahan saat mengunggah rekaman suara ke server.')
        );
      }
    },
    [roomId, currentUserId, replyingTo, title, safeQuotePreview, scheduleSendAckTimeout]
  );

  // Retry mengirim ulang pesan yang berstatus 'failed'
  const handleRetryFailedMessage = useCallback(
    (msg: Message) => {
      if (!msg || msg.status !== 'failed' || dmRestrictedRef.current) return;

      const isStickerRetry = msg.media_type === 'sticker';
      if (isStickerRetry) {
        const meta = findStickerMetaByMessage(stickerState.packs, msg);
        if (meta && !canUserSendSticker(meta.pack.access_tier, stickerState.userPlan)) {
          setProGatePackName(meta.pack.name);
          return;
        }
      }

      const trimmedText = (msg.content || '').trim();
      let payloadToSend = isStickerRetry ? '[Stiker]' : trimmedText;
      if (isDirect && trimmedText && !isStickerRetry) {
        if (!roomAESKeyRef.current) {
          showAlert(
            'Kunci Enkripsi Belum Siap',
            'Tunggu sebentar hingga kunci enkripsi siap, lalu ketuk ulang.'
          );
          return;
        }
        try {
          payloadToSend = encryptText(roomAESKeyRef.current, trimmedText);
        } catch (err) {
          console.error('[ChatScreen] Retry encryption failed:', err);
          showAlert('Gagal Mengenkripsi Pesan', 'Pesan gagal dienkripsi. Silakan coba lagi.');
          return;
        }
      }

      // Pastikan media lokal yang belum sempat terunggah tidak dikirim sebagai file:// URI mentah
      const hasRemoteMedia = Boolean(msg.media_url && !/^(file|content):\/\//i.test(msg.media_url));
      if (msg.media_url && !hasRemoteMedia) {
        showAlert(
          'Unggahan Media Terputus',
          'Lampiran belum sempat terunggah ke server. Silakan kirim ulang berkas tersebut.'
        );
        return;
      }

      setMessages((prev) =>
        prev.map((m) => (m.id === msg.id ? { ...m, status: 'sending' } : m))
      );

      const mediaOptions = hasRemoteMedia
        ? {
            media_url: msg.media_url,
            media_type: msg.media_type,
            file_name: msg.file_name,
            file_size: msg.file_size,
          }
        : undefined;

      let wireRetryReply = msg.reply_to;
      if (isDirect && msg.reply_to?.content && roomAESKeyRef.current && !isEncryptedMessage(msg.reply_to.content)) {
        try {
          wireRetryReply = {
            ...msg.reply_to,
            content: encryptText(roomAESKeyRef.current, msg.reply_to.content),
          };
        } catch (err) {
          console.warn('[ChatScreen] Retry reply quote encryption failed:', err);
          wireRetryReply = { ...msg.reply_to, content: '' };
        }
      }

      const sent = websocketClient.sendMessage(
        roomId,
        payloadToSend,
        msg.id,
        mediaOptions,
        wireRetryReply,
        msg.id,
        msg.mentions
      );
      if (sent) {
        scheduleSendAckTimeout(msg.id);
      } else {
        setMessages((prev) =>
          prev.map((m) => (m.id === msg.id ? { ...m, status: 'failed' } : m))
        );
      }
    },
    [isDirect, roomId, scheduleSendAckTimeout, setMessages, stickerState.packs, stickerState.userPlan]
  );

  // 5. Handle Reaction on Message
  const handleReact = useCallback(
    (messageId: string, emoji: string) => {
      websocketClient.sendReaction(roomId, messageId, emoji);
    },
    [roomId]
  );

  // 6. Handle Delete Message with Optimistic UI Update (Delete for me vs Delete for everyone)
  const handleDeleteMessage = useCallback(
    async (messageId: string, type: 'for_me' | 'for_everyone') => {
      // Snapshot current messages for rollback on network failure
      const previousMessages = messages;
      const previousLatestMessages = getRoomMessages(roomId);

      // Optimistic state mutation
      const targetMsg = messages.find((m) => m.id === messageId);
      const isSelfMsg = !targetMsg || targetMsg.from === currentUserId || targetMsg.sender_id === currentUserId;
      const deletedPlaceholder = isSelfMsg ? '🚫 Pesan ini telah dihapus' : '🚫 Pesan ini dihapus oleh Admin';
      if (type === 'for_everyone') {
        setMessages((prev) =>
          prev.map((m) =>
            m.id === messageId
              ? { ...m, is_deleted: true, content: deletedPlaceholder }
              : m
          )
        );
      } else {
        setMessages((prev) => prev.filter((m) => m.id !== messageId));
      }

      if (replyingTo?.id === messageId) {
        setReplyingTo(null);
      }
      if (editingMessage?.id === messageId) {
        setEditingMessage(null);
      }

      try {
        await messagesApi.deleteMessage(messageId, roomId, type);
        // REST for_me tidak menyiarkan event WebSocket. Konfirmasi juga ke cache
        // persisten; setMessages di atas hanya mengubah tampilan optimistik.
        if (type === 'for_me') {
          removeMessage(roomId, messageId);
        } else {
          updateMessage(roomId, messageId, {
            is_deleted: true,
            content: deletedPlaceholder,
          });
        }
      } catch (err: any) {
        console.warn('[ChatScreen] Delete message failed, rolling back:', err);
        // Rollback state on error
        setRoomMessages(roomId, previousLatestMessages);
        setSourceWindow(prev => prev ? previousMessages : null);
        showAlert('Gagal Menghapus', getUserErrorMessage(err, 'Tidak dapat menghapus pesan.'));
      }
    },
    [roomId, messages, replyingTo?.id, editingMessage?.id, removeMessage, updateMessage, setMessages]
  );

  // 7. Handle Press Quote (Scroll to target message with highlight pulse)
  // Peta info anggota grup/sub-grup (avatar, verified, role efektif termasuk warisan grup induk)
  // untuk memperkaya tampilan bubble grup 0ms dan fallback bila backend belum kirim metadata pengirim.
  const memberInfoMap = useMemo(() => {
    const map = new Map<string, GroupMember>();
    if (isDirect) return map;

    const mergeMember = (m: GroupMember, isParentSource: boolean) => {
      if (!m?.user_id) return;
      const existing = map.get(m.user_id);
      if (!existing) {
        map.set(m.user_id, m);
        return;
      }
      // Pertahankan role non-member (mis. creator/admin dari grup induk jika di sub-grup hanya 'member')
      let resolvedRole = m.role || existing.role;
      if (!isParentSource && m.role && m.role !== 'member') {
        resolvedRole = m.role;
      } else if (existing.role && existing.role !== 'member') {
        resolvedRole = existing.role;
      }
      map.set(m.user_id, {
        ...existing,
        ...m,
        avatar_url: m.avatar_url || existing.avatar_url,
        is_verified: Boolean(m.is_verified || existing.is_verified),
        role: resolvedRole,
      });
    };

    parentGroupDetails?.members?.forEach((m) => mergeMember(m, true));
    fetchedMentionMembers?.forEach((m) => mergeMember(m, false));
    groupDetails?.members?.forEach((m) => mergeMember(m, false));
    return map;
  }, [isDirect, parentGroupDetails?.members, fetchedMentionMembers, groupDetails?.members]);

  // Ketuk @username: buka profil (bukan langsung chat) agar akun privat tetap lewat alur permintaan pertemanan
  const handlePressMention = useCallback(
    (mentionedUsername: string) => {
      if (!onOpenUserProfile) return;
      const uname = mentionedUsername.toLowerCase();
      const member = groupDetails?.members?.find((m) => m.username.toLowerCase() === uname);
      onOpenUserProfile(member?.user_id || '', member ? undefined : mentionedUsername);
    },
    [onOpenUserProfile, groupDetails?.members]
  );

  // Ketuk foto profil atau nama pengirim di chat grup: buka layar profil user tersebut
  const handlePressSender = useCallback(
    (msg: Message) => {
      if (!onOpenUserProfile) return;
      const candidateId = msg.sender_id || msg.from || '';
      const member = candidateId ? memberInfoMap.get(candidateId) : undefined;
      const resolvedUserId = member?.user_id || candidateId;
      const resolvedUsername = member?.username || msg.sender_username;
      if (resolvedUserId || resolvedUsername) {
        onOpenUserProfile(resolvedUserId, resolvedUserId ? undefined : resolvedUsername);
      }
    },
    [onOpenUserProfile, memberInfoMap]
  );

  const handleRetryDecrypt = useCallback(
    async (msg: Message) => {
      setMessages((prev) => prev.map((m) => (m.id === msg.id ? { ...m, decrypt_failed: false } : m)));
      const key = roomAESKeyRef.current || (await getRoomAESKey(roomId));
      let plain: string | null = null;
      if (key) {
        try {
          plain = decryptText(key, msg.content);
        } catch {
          plain = '🔒 Pesan terenkripsi (kunci tidak cocok)';
        }
      }
      setMessages((prev) =>
        prev.map((m) =>
          m.id === msg.id
            ? plain !== null
              ? { ...m, content: plain, decrypt_failed: false }
              : { ...m, decrypt_failed: true }
            : m
        )
      );
    },
    [roomId, getRoomAESKey, setMessages]
  );

  // Ref agar handlePressQuote stabil (tidak berubah tiap pesan baru) dan MessageBubble memo tetap efektif
  const invertedMessagesRef = useRef(invertedMessages);
  invertedMessagesRef.current = invertedMessages;

  const handlePressQuote = useCallback(
    (targetMessageId: string) => {
      const index = invertedMessagesRef.current.findIndex((m) => m.id === targetMessageId);
      if (index !== -1) {
        flatListRef.current?.scrollToIndex({
          index,
          animated: true,
          viewPosition: 0.5,
        });
        setHighlightedMessageId(targetMessageId);
        setTimeout(() => {
          setHighlightedMessageId(null);
        }, 1500);
      } else {
        showAlert('Pesan Tidak Ditemukan', 'Pesan asli mungkin berada di riwayat sebelumnya.');
      }
    },
    []
  );

  const isJumpingMentionRef = useRef(false);
  const activeMentionRoomRef = useRef(roomId);
  activeMentionRoomRef.current = roomId;
  const mentionHighlightTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mentionJumpScrollTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (mentionHighlightTimerRef.current) clearTimeout(mentionHighlightTimerRef.current);
      if (mentionJumpScrollTimerRef.current) clearTimeout(mentionJumpScrollTimerRef.current);
    };
  }, []);

  const flashMentionHighlight = useCallback((targetId: string) => {
    setHighlightedMessageId(targetId);
    if (mentionHighlightTimerRef.current) clearTimeout(mentionHighlightTimerRef.current);
    mentionHighlightTimerRef.current = setTimeout(() => {
      setHighlightedMessageId((cur) => (cur === targetId ? null : cur));
    }, 2200);
  }, []);

  const handleJumpToNextMention = useCallback(async () => {
    const targetId = peekNextMentionId();
    if (!targetId || isJumpingMentionRef.current) return;

    const existingIdx = invertedMessagesRef.current.findIndex((m) => m.id === targetId);
    if (existingIdx !== -1) {
      scrollRetryCount.current = 0;
      flatListRef.current?.scrollToIndex({
        index: existingIdx,
        animated: true,
        viewPosition: 0.5,
      });
      flashMentionHighlight(targetId);
      markVisibleMentionsRef.current([targetId]);
      return;
    }

    // Pesan mention tertimbun di riwayat lebih lama -> ambil jendela konteks dari server
    const targetRoom = roomId;
    isJumpingMentionRef.current = true;
    try {
      const aroundRows = await messagesApi.getMessagesAround(targetRoom, targetId);
      if (activeMentionRoomRef.current !== targetRoom) return;
      if (aroundRows.length > 0) {
        setRoomMessages(targetRoom, (prev) => {
          const map = new Map<string, Message>();
          for (const m of prev) map.set(m.id, m);
          for (const m of aroundRows) {
            if (!map.has(m.id)) map.set(m.id, m);
          }
          return Array.from(map.values()).sort((a, b) => {
            const ta = new Date(a.created_at || a.timestamp || 0).getTime();
            const tb = new Date(b.created_at || b.timestamp || 0).getTime();
            return ta - tb;
          });
        });
        if (mentionJumpScrollTimerRef.current) clearTimeout(mentionJumpScrollTimerRef.current);
        mentionJumpScrollTimerRef.current = setTimeout(() => {
          if (activeMentionRoomRef.current !== targetRoom) return;
          const idx = invertedMessagesRef.current.findIndex((m) => m.id === targetId);
          if (idx !== -1) {
            scrollRetryCount.current = 0;
            flatListRef.current?.scrollToIndex({
              index: idx,
              animated: true,
              viewPosition: 0.5,
            });
            flashMentionHighlight(targetId);
            markVisibleMentionsRef.current([targetId]);
          }
        }, 120);
      } else {
        markVisibleMentionsRef.current([targetId]);
      }
    } catch (err: any) {
      // Hanya bersihkan ghost mention bila server mengonfirmasi 404/403; jangan hapus saat jaringan putus sementara
      const status = err?.status;
      if (activeMentionRoomRef.current === targetRoom && (status === 404 || status === 403)) {
        markVisibleMentionsRef.current([targetId]);
      }
    } finally {
      isJumpingMentionRef.current = false;
    }
  }, [peekNextMentionId, roomId, setRoomMessages, flashMentionHighlight]);

  useEffect(() => {
    if (!sourceWindow || !sourceMessageId || isVerifyingGroup || isAccessDenied) return;
    const timer = setTimeout(() => {
      const index = invertedMessagesRef.current.findIndex(m => m.id === sourceMessageId);
      if (index < 0) return;
      flatListRef.current?.scrollToIndex({ index, animated: true, viewPosition: 0.5 });
      setHighlightedMessageId(sourceMessageId);
    }, 100);
    const highlightTimer = setTimeout(() => setHighlightedMessageId(null), 2500);
    return () => { clearTimeout(timer); clearTimeout(highlightTimer); };
  }, [sourceWindow, sourceMessageId, isVerifyingGroup, isAccessDenied]);

  // Stable callbacks + renderItem for the message FlatList (keeps MessageBubble memoized)
  const handleTyping = useCallback(() => {
    if (!dmRestrictedRef.current) websocketClient.sendTyping(roomId);
  }, [roomId]);
  const handleBubbleReply = useCallback((msg: Message) => setReplyingTo(msg), []);
  const handleBubbleLongPress = useCallback((msg: Message) => setActionSheetMessage(msg), []);
  const messageKeyExtractor = useCallback((item: Message) => getStableMessageKey(item), []);
  const handleBubbleEnterAnimated = useCallback((key: string) => {
    animTrackerRef.current?.markDone(key);
  }, []);
  const username = user?.username;
  const groupRoleLabels = useGroupRoleLabels();

  const renderMessageItem = useCallback(
    ({ item, index }: { item: Message; index: number }) => {
      // Daftar terbalik: indeks berikutnya = pesan yang lebih lama. Pemisah tanggal muncul di atas
      // pesan pertama tiap hari; dihitung per item agar indeks data (scrollToIndex) tidak bergeser.
      const itemTs = item.timestamp || item.created_at;
      const olderMsg = invertedMessagesRef.current[index + 1];
      const newerMsg = invertedMessagesRef.current[index - 1];
      const itemDay = dayKey(itemTs);
      const showDateSeparator =
        itemDay !== null && itemDay !== dayKey(olderMsg ? olderMsg.timestamp || olderMsg.created_at : null);

      const isSelf =
        item.sender_id === currentUserId ||
        item.from === currentUserId ||
        (Boolean(username) && item.from === username);

      const isGroupChat = !isDirect;
      const clusterPos = isGroupChat
        ? getClusterPosition(olderMsg, item, newerMsg)
        : { isFirstInCluster: true, isLastInCluster: true };

      const senderId = item.sender_id || item.from || '';
      const senderMember = isGroupChat && senderId ? memberInfoMap.get(senderId) : undefined;
      const senderDisplayName = senderMember?.display_name || item.nickname || item.from;
      const senderAvatarUrl = isGroupChat
        ? senderMember?.avatar_url || item.avatar_url
        : undefined;
      const senderIsVerified = isGroupChat
        ? Boolean(senderMember?.is_verified || item.is_verified)
        : false;
      let senderRole: string | undefined;
      if (isGroupChat) {
        if (senderMember?.role && senderMember.role !== 'member') {
          senderRole = senderMember.role;
        } else {
          senderRole = item.sender_role || senderMember?.role;
        }
      }

      const stableKey = getStableMessageKey(item);
      const bubble = isSystemMessage(item) ? (
        <SystemMessageRow text={item.content} />
      ) : (
        <MessageBubble
          message={item}
          isSelf={isSelf}
          isGroupChat={isGroupChat}
          isFirstInCluster={clusterPos.isFirstInCluster}
          isLastInCluster={clusterPos.isLastInCluster}
          showSenderName={isGroupChat && !isSelf}
          senderName={senderDisplayName}
          senderAvatarUrl={senderAvatarUrl}
          senderIsVerified={senderIsVerified}
          senderRole={senderRole}
          roleLabelsMap={isGroupChat ? groupRoleLabels : undefined}
          currentUserId={currentUserId}
          currentUsername={username}
          isHighlighted={item.id === highlightedMessageId}
          onMediaLoaded={handleMediaLoaded}
          onReply={handleBubbleReply}
          onLongPress={handleBubbleLongPress}
          onPressQuote={handlePressQuote}
          onReact={handleReact}
          activeVoiceInfo={item.media_type === 'voice_room_card' ? activeVoiceInfo : undefined}
          activeVoiceRoomId={item.media_type === 'voice_room_card' ? (currentVoiceRoom?.id ?? null) : undefined}
          onPressVoiceCard={item.media_type === 'voice_room_card' ? handlePressVoiceCard : undefined}
          onPressSender={isGroupChat ? handlePressSender : undefined}
          onPressPost={onOpenPost}
          onPressMention={handlePressMention}
          onRetryDecrypt={handleRetryDecrypt}
          onRetry={handleRetryFailedMessage}
          enterAnimationKey={stableKey}
          animateEnter={!reduceMotion && Boolean(animTrackerRef.current?.shouldAnimate(stableKey))}
          reduceMotion={reduceMotion}
          onEnterAnimated={handleBubbleEnterAnimated}
        />
      );

      if (!showDateSeparator) return bubble;
      return (
        <View>
          <DateSeparator timestamp={itemTs as string} />
          {bubble}
        </View>
      );
    },
    [
      currentUserId,
      username,
      isDirect,
      memberInfoMap,
      groupRoleLabels,
      highlightedMessageId,
      handleMediaLoaded,
      handleBubbleReply,
      handleBubbleLongPress,
      handlePressQuote,
      handleReact,
      handlePressSender,
      onOpenPost,
      handleRetryDecrypt,
      handlePressMention,
      handleRetryFailedMessage,
      reduceMotion,
      handleBubbleEnterAnimated,
    ]
  );

  // 8. Milestone 8.3: Edit Message Handlers
  const handleStartEdit = useCallback((message: Message) => {
    setReplyingTo(null);
    setEditingMessage(message);
  }, []);

  const handleSaveEdit = useCallback(
    async (messageId: string, newContent: string) => {
      setEditingMessage(null);

      // Fail-closed E2EE pada edit DM
      let payloadContent = newContent;
      if (isDirect) {
        if (!roomAESKeyRef.current) {
          showAlert(
            'Kunci Enkripsi Belum Siap',
            'Tidak dapat mengedit pesan sebelum kunci enkripsi end-to-end siap.'
          );
          return;
        }
        try {
          payloadContent = encryptText(roomAESKeyRef.current, newContent);
        } catch (err) {
          console.error('[ChatScreen] Edit encryption failed:', err);
          showAlert('Gagal Mengenkripsi', 'Edit dibatalkan demi keamanan end-to-end.');
          return;
        }
      }

      // Simpan snapshot sebelumnya agar bisa di-rollback bila server menolak edit
      const previousMsg = getRoomMessages(roomId).find((m) => m.id === messageId);

      // Optimistic update
      setMessages((prev) =>
        prev.map((m) =>
          m.id === messageId
            ? {
                ...m,
                content: newContent,
                is_edited: true,
                edited_at: new Date().toISOString(),
              }
            : m
        )
      );

      try {
        await messagesApi.editMessage(messageId, payloadContent, roomId);
      } catch (err: any) {
        console.error('[ChatScreen] Edit message failed:', err);
        if (previousMsg) {
          setMessages((prev) =>
            prev.map((m) =>
              m.id === messageId
                ? {
                    ...m,
                    content: previousMsg.content,
                    is_edited: previousMsg.is_edited,
                    edited_at: previousMsg.edited_at,
                  }
                : m
            )
          );
        }
        showAlert(
          'Gagal Mengedit Pesan',
          err?.message || 'Batas waktu edit (15 menit) telah lewat atau server bermasalah.'
        );
      }
    },
    [roomId, isDirect, getRoomMessages, setMessages]
  );

  // 9. Milestone 8.3: Forward Message Handlers
  const handleStartForward = useCallback(
    (message: Message) => {
      if (message.media_type === 'sticker') {
        const meta = findStickerMetaByMessage(stickerState.packs, message);
        if (meta && !canUserSendSticker(meta.pack.access_tier, stickerState.userPlan)) {
          setProGatePackName(meta.pack.name);
          return;
        }
      }
      setForwardingMessage(message);
      setIsForwardModalVisible(true);
    },
    [stickerState.packs, stickerState.userPlan],
  );

  const handleSendForward = useCallback(
    async (targetRoomIds: string[], msg: Message) => {
      if (msg.media_type === 'sticker') {
        const meta = findStickerMetaByMessage(stickerState.packs, msg);
        if (meta && !canUserSendSticker(meta.pack.access_tier, stickerState.userPlan)) {
          setProGatePackName(meta.pack.name);
          return;
        }
      }
      // Pass decrypted plaintext so cross-room recipients can read it without key mismatch
      const plaintextContent = msg.media_type === 'sticker' ? '[Stiker]' : msg.content;
      try {
        await messagesApi.forwardMessage(msg.id, targetRoomIds, plaintextContent);
        showAlert('Terkirim', `Pesan berhasil diteruskan ke ${targetRoomIds.length} obrolan.`);
      } catch (err: any) {
        if (err?.code === 'STICKER_PRO_REQUIRED') {
          setProGatePackName('');
          void stickerStore.refresh(true);
          return;
        }
        throw err;
      }
    },
    [stickerState.packs, stickerState.userPlan],
  );

  // 10. Milestone 8.3: Pin Message Handlers
  const handleTogglePin = useCallback(
    async (message: Message) => {
      const isPinned = Boolean(message.is_pinned);
      const targetId = message.id;

      // Optimistic update in messages
      setMessages((prev) =>
        prev.map((m) => (m.id === targetId ? { ...m, is_pinned: !isPinned } : m))
      );

      try {
        if (isPinned) {
          setPinnedMessages((prev) =>
            prev.filter((p: any) => (p.message_id || p.id) !== targetId)
          );
          await messagesApi.unpinMessage(targetId, roomId);
        } else {
          await messagesApi.pinMessage(targetId, roomId);
          const updatedPins = await messagesApi.getPinnedMessages(roomId);
          if (updatedPins) {
            setPinnedMessages(updatedPins);
          }
        }
      } catch (err: any) {
        console.error('[ChatScreen] Pin toggle failed:', err);
        // Rollback optimistic update
        setMessages((prev) =>
          prev.map((m) => (m.id === targetId ? { ...m, is_pinned: isPinned } : m))
        );
        showAlert('Gagal', getUserErrorMessage(err, 'Gagal mengubah status sematan pesan.'));
      }
    },
    [roomId]
  );

  const handleUnpinMessage = useCallback(
    async (item: Message | PinnedMessage) => {
      const targetId = (item as PinnedMessage).message_id || (item as Message).id;
      if (!targetId) return;

      setPinnedMessages((prev) =>
        prev.filter((p: any) => (p.message_id || p.id) !== targetId)
      );
      setMessages((prev) =>
        prev.map((m) => (m.id === targetId ? { ...m, is_pinned: false } : m))
      );

      try {
        await messagesApi.unpinMessage(targetId, roomId);
      } catch (err: any) {
        console.error('[ChatScreen] Unpin message failed:', err);
        showAlert('Gagal', getUserErrorMessage(err, 'Gagal melepas sematan pesan.'));
      }
    },
    [roomId]
  );

  // Milestone 8.3: Enriched Pinned Messages for preview and jump-to
  const enrichedPinnedMessages = useMemo(() => {
    return pinnedMessages.map((pin: any) => {
      const msgId = pin.message_id || pin.id;
      const matchedMsg = messages.find((m) => m.id === msgId);
      if (matchedMsg) {
        return {
          ...pin,
          message: matchedMsg,
          nickname: matchedMsg.nickname || matchedMsg.from,
          content: matchedMsg.content,
          media_type: matchedMsg.media_type,
          media_url: matchedMsg.media_url,
        };
      }
      return pin;
    });
  }, [pinnedMessages, messages]);

  const handleJumpToMessage = useCallback(
    (messageId: string, notifyIfMissing = true) => {
      const index = invertedMessages.findIndex((m) => m.id === messageId);
      if (index !== -1 && flatListRef.current) {
        // Crucial: Disarm near-bottom auto-scroll so list doesn't snap back to bottom
        isNearBottomRef.current = false;

        setHighlightedMessageId(messageId);
        setTimeout(() => {
          setHighlightedMessageId((current) => (current === messageId ? null : current));
        }, 2500);

        try {
          flatListRef.current.scrollToIndex({
            index,
            animated: true,
            viewPosition: 0.5,
          });
        } catch {
          flatListRef.current.scrollToOffset({
            offset: Math.max(0, index * 75),
            animated: true,
          });
        }
      } else if (notifyIfMissing) {
        showAlert('Pesan Tidak Ditemukan', 'Pesan mungkin berada di riwayat sebelumnya.');
      }
    },
    [invertedMessages]
  );

  // 11. Milestone 8.3: In-Chat Search Handlers
  const handleStartSearch = useCallback(() => {
    setIsSearching(true);
    setSearchQuery('');
    setSearchResults([]);
    searchResultsRef.current = [];
    currentSearchIndexRef.current = 0;
    setCurrentSearchIndex(0);
  }, []);

  const handleCloseSearch = useCallback(() => {
    if (searchTimerRef.current) {
      clearTimeout(searchTimerRef.current);
    }
    setIsSearching(false);
    setSearchQuery('');
    setSearchResults([]);
    searchResultsRef.current = [];
    currentSearchIndexRef.current = 0;
    setCurrentSearchIndex(0);
    setHighlightedMessageId(null);
  }, []);

  // Android hardware back button closes search mode before leaving the room
  useEffect(() => {
    if (!isSearching) return;
    const onHardwareBack = () => {
      handleCloseSearch();
      return true;
    };
    const backSub = BackHandler.addEventListener('hardwareBackPress', onHardwareBack);
    return () => backSub.remove();
  }, [isSearching, handleCloseSearch]);

  const handleSearchQueryChange = useCallback(
    (query: string) => {
      setSearchQuery(query);
      if (searchTimerRef.current) {
        clearTimeout(searchTimerRef.current);
      }

      const q = query.trim().toLowerCase();
      if (!q) {
        searchResultsRef.current = [];
        currentSearchIndexRef.current = 0;
        setSearchResults([]);
        setCurrentSearchIndex(0);
        setHighlightedMessageId(null);
        return;
      }

      // Fast, synchronous client-side search over decrypted messages (WhatsApp & Web pattern)
      // Reverse order so index 0 is the newest match (most recent in timeline)
      const matches = messages
        .filter(
          (m) =>
            !m.is_deleted &&
            ((m.content && m.content.toLowerCase().includes(q)) ||
              (m.file_name && m.file_name.toLowerCase().includes(q)))
        )
        .reverse();

      searchResultsRef.current = matches;
      currentSearchIndexRef.current = 0;
      setSearchResults(matches);
      setCurrentSearchIndex(0);

      if (matches.length > 0) {
        setHighlightedMessageId(matches[0].id);
        // Debounce list scroll so active typing is never interrupted by viewport jumping
        searchTimerRef.current = setTimeout(() => {
          handleJumpToMessage(matches[0].id, false);
        }, 500);
      } else {
        setHighlightedMessageId(null);
      }
    },
    [messages, handleJumpToMessage]
  );

  // Re-sync search results if messages change while search is active (e.g. older messages loaded)
  useEffect(() => {
    if (isSearching && searchQuery.trim()) {
      const q = searchQuery.trim().toLowerCase();
      const matches = messages
        .filter(
          (m) =>
            !m.is_deleted &&
            ((m.content && m.content.toLowerCase().includes(q)) ||
              (m.file_name && m.file_name.toLowerCase().includes(q)))
        )
        .reverse();
      searchResultsRef.current = matches;
      setSearchResults(matches);
    }
  }, [isSearching, searchQuery, messages]);

  const handleSearchPrev = useCallback(() => {
    const total = searchResultsRef.current.length;
    if (total === 0) return;
    // Up arrow (▲): navigate to earlier/older matching message in history
    const nextIndex = total === 1 ? 0 : (currentSearchIndexRef.current + 1) % total;
    currentSearchIndexRef.current = nextIndex;
    setCurrentSearchIndex(nextIndex);
    const targetMsg = searchResultsRef.current[nextIndex];
    if (targetMsg) {
      handleJumpToMessage(targetMsg.id, false);
    }
  }, [handleJumpToMessage]);

  const handleSearchNext = useCallback(() => {
    const total = searchResultsRef.current.length;
    if (total === 0) return;
    // Down arrow (▼): navigate to later/newer matching message in history
    const nextIndex = total === 1 ? 0 : (currentSearchIndexRef.current - 1 + total) % total;
    currentSearchIndexRef.current = nextIndex;
    setCurrentSearchIndex(nextIndex);
    const targetMsg = searchResultsRef.current[nextIndex];
    if (targetMsg) {
      handleJumpToMessage(targetMsg.id, false);
    }
  }, [handleJumpToMessage]);

  const handleSearchSubmit = useCallback(() => {
    const total = searchResultsRef.current.length;
    if (total === 0) return;
    const targetMsg = searchResultsRef.current[currentSearchIndexRef.current];
    if (targetMsg) {
      handleJumpToMessage(targetMsg.id, false);
    }
  }, [handleJumpToMessage]);

  if (sourceMessageId && !sourceDismissed && sourceError) {
    return <View style={[styles.root, { paddingTop: insets.top }]}>
      <View style={styles.centerContainer}>
        <Text style={styles.emptySubtitle}>{sourceError}</Text>
        {sourceError !== SOURCE_UNAVAILABLE ? <Button title="Coba Lagi" variant="secondary" onPress={() => setSourceAttempt(n => n + 1)} /> : null}
        <Button title="Kembali" variant="ghost" onPress={onBack} />
      </View>
    </View>;
  }

  // DEC-013: Render Authorization Shield if access is denied (403 Forbidden)
  if (isAccessDenied) {
    return (
      <AuthorizationShield
        onBack={onBack}
        errorDetail={accessDeniedError || undefined}
        groupId={roomId}
      />
    );
  }

  // Pre-flight group verification indicator
  if (isGroup && isVerifyingGroup) {
    return (
      <View style={[styles.root, { justifyContent: 'center', alignItems: 'center' }]}>
        <ActivityIndicator size="large" color={colors.accentPrimary} />
      </View>
    );
  }

  return (
    <View style={[styles.root, { paddingTop: insets.top }]}>
      <ChatCanvasBackdrop />
      {/* Sticky Header — OUTSIDE KeyboardAvoidingView agar tidak terdorong naik oleh keyboard */}
      {isSearching ? (
        <View style={styles.searchHeaderBar}>
          <TouchableOpacity
            style={styles.searchHeaderBackBtn}
            onPress={handleCloseSearch}
            hitSlop={{ top: 12, bottom: 12, left: 12, right: 12 }}
            activeOpacity={0.7}
          >
            <Icon name="back" size={22} color={colors.textPrimary} />
          </TouchableOpacity>

          <View style={styles.searchHeaderInputContainer}>
            <TextInput
              ref={searchInputRef}
              style={styles.searchHeaderInput}
              placeholder="Cari pesan dalam obrolan..."
              placeholderTextColor={colors.textMuted}
              value={searchQuery}
              onChangeText={handleSearchQueryChange}
              autoFocus
              autoCorrect={false}
              autoCapitalize="none"
              returnKeyType="search"
              onSubmitEditing={handleSearchSubmit}
            />
            {searchQuery.length > 0 ? (
              <TouchableOpacity
                onPress={() => {
                  handleSearchQueryChange('');
                  searchInputRef.current?.focus();
                }}
                hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
              >
                <Icon name="close" size={16} color={colors.textMuted} />
              </TouchableOpacity>
            ) : null}
          </View>

          <View style={styles.searchNavCol}>
            {searchQuery.trim().length > 0 ? (
              <Text
                style={[
                  styles.searchCounterText,
                  searchResults.length === 0 && styles.searchCounterEmpty,
                ]}
              >
                {searchResults.length > 0
                  ? `${currentSearchIndex + 1}/${searchResults.length}`
                  : '0/0'}
              </Text>
            ) : null}
            <View style={styles.searchNavButtons}>
              <TouchableOpacity
                style={[
                  styles.searchNavBtn,
                  searchResults.length === 0 && styles.searchNavBtnDisabled,
                ]}
                onPress={handleSearchPrev}
                disabled={searchResults.length === 0}
                hitSlop={{ top: 8, bottom: 8, left: 6, right: 6 }}
                activeOpacity={0.7}
              >
                <IconText
                  style={[
                    styles.searchNavIcon,
                    searchResults.length === 0 && styles.searchNavIconDisabled,
                  ]}
                >
                  ▲
                </IconText>
              </TouchableOpacity>
              <TouchableOpacity
                style={[
                  styles.searchNavBtn,
                  searchResults.length === 0 && styles.searchNavBtnDisabled,
                ]}
                onPress={handleSearchNext}
                disabled={searchResults.length === 0}
                hitSlop={{ top: 8, bottom: 8, left: 6, right: 6 }}
                activeOpacity={0.7}
              >
                <IconText
                  style={[
                    styles.searchNavIcon,
                    searchResults.length === 0 && styles.searchNavIconDisabled,
                  ]}
                >
                  ▼
                </IconText>
              </TouchableOpacity>
            </View>
          </View>
        </View>
      ) : (
        <View style={[styles.header, isSubGroup && styles.headerTall]}>
          {/* Back button: sub-group → navigate to parent group first */}
          <TouchableOpacity
            style={styles.backButton}
            onPress={() => {
              if (isSubGroup && onNavigateToParent && !backToOrigin) {
                const parentId =
                  (groupDetails as any)?.parent_id ||
                  conversation.parent_id ||
                  parentGroupConversation?.id;
                if (parentId) {
                  onNavigateToParent(parentId);
                  return;
                }
              }
              onBack();
            }}
            hitSlop={{ top: 15, bottom: 15, left: 15, right: 15 }}
            activeOpacity={0.7}
          >
            <Icon name="back" size={24} color={colors.textPrimary} />
          </TouchableOpacity>

          {/* Center: avatar + title + subtitle/breadcrumb */}
          <TouchableOpacity
            style={styles.headerInfoTouchable}
            onPress={() => {
              if (isSubGroup) {
                // Tap header in sub-group → navigate to parent (breadcrumb)
                const parentId =
                  (groupDetails as any)?.parent_id ||
                  conversation.parent_id ||
                  parentGroupConversation?.id;
                if (parentId && onNavigateToParent) onNavigateToParent(parentId);
              } else if (isGroup && onOpenGroupInfo) {
                onOpenGroupInfo(groupDetails || conversation);
              } else if (isDirect && resolvedPeerId && onOpenUserProfile) {
                onOpenUserProfile(resolvedPeerId);
              }
            }}
            disabled={!isGroup && !isDirect}
            activeOpacity={isGroup || isDirect ? 0.75 : 1}
          >
            <View style={styles.headerAvatarContainer}>
              <Avatar
                name={title}
                avatarUrl={avatarUrl}
                size={38}
                isGroup={isGroup}
                isOnline={isDirect && isPeerOnline}
              />
            </View>

            <View style={styles.headerInfo}>
              <View style={styles.headerTitleContainer}>
                <Text style={styles.headerTitle} numberOfLines={1}>
                  {title}
                </Text>
                {isDirect && conversation.peer_is_verified && (
                  <VerifiedBadge size={14} />
                )}
                {isConversationNotifyMuted && (
                  <Icon
                    name="bellOff"
                    size={14}
                    color={colors.textMuted}
                    style={{ marginLeft: 5 }}
                  />
                )}
              </View>
              <View style={styles.headerStatusRow}>
                {isDirect && isPeerOnline && <View style={styles.onlineDot} />}

                {/* "Sedang mengetik" menggantikan subjudul selama ada yang mengetik (state-nya di komponen anak) */}
                <ChatHeaderStatus roomId={roomId} isDirect={isDirect}>
                  {isSubGroup ? (
                    /* M-Mobile-8.2C: Interactive breadcrumb for sub-group rooms */
                    <IconText style={styles.headerBreadcrumb} numberOfLines={1}>
                      {'↖ '}
                      {parentGroupName ? `${parentGroupName} • ` : ''}
                      {'Forum'}
                      {memberCount > 0 ? ` • ${t('chat.screen.membersCount', { count: memberCount })}` : ''}
                    </IconText>
                  ) : (
                    <IconText style={styles.headerSubtitle} numberOfLines={1}>
                      {headerSubtitleText}
                    </IconText>
                  )}
                </ChatHeaderStatus>
              </View>
            </View>
          </TouchableOpacity>

          {/* Right-side buttons */}
          <View style={styles.headerRightActions}>
            {followEnabled && isDirect && !selfDirect ? <TouchableOpacity style={styles.headerIconButton}
              accessibilityRole="button" accessibilityLabel={t('follow.privacy')} onPress={() => setShowContactActions(true)}>
              <Icon name="more" size={20} color={colors.textPrimary} />
            </TouchableOpacity> : null}
            {/* Voice Call Button (1-on-1 Direct Chat Only) */}
            {isDirect && (
              <TouchableOpacity
                style={[
                  styles.headerIconButton,
                  isCallRestricted && styles.headerIconButtonRestricted,
                ]}
                disabled={followEnabled && isCallRestricted}
                onPress={handleVoiceCall}
                hitSlop={{ top: 12, bottom: 12, left: 6, right: 6 }}
                activeOpacity={0.75}
              >
                <Icon name="call" size={20} color={colors.textPrimary} />
                {isCallRestricted && (
                  <View style={styles.headerCallLockBadge}>
                    <Icon name="lock" size={9} color={colors.textSecondary} />
                  </View>
                )}
              </TouchableOpacity>
            )}

            {/* In-Chat Search Button */}
            <TouchableOpacity
              style={styles.headerIconButton}
              onPress={handleStartSearch}
              hitSlop={{ top: 12, bottom: 12, left: 6, right: 6 }}
              activeOpacity={0.75}
            >
              <Icon name="search" size={20} color={colors.textPrimary} />
            </TouchableOpacity>

            {/* Milestone M-Mobile-8.30: Media Gallery Button. Grup induk memakainya lewat Info Grup
                ("Media & Berkas Grup"), jadi ikonnya dibuang dari header agar judul tidak terpotong. */}
            {!(isGroup && !isSubGroup && onOpenGroupInfo) && (
              <TouchableOpacity
                style={styles.headerIconButton}
                onPress={() => setShowMediaGallery(true)}
                hitSlop={{ top: 12, bottom: 12, left: 6, right: 6 }}
                activeOpacity={0.75}
              >
                <Icon name="image" size={20} color={colors.textPrimary} />
              </TouchableOpacity>
            )}

            {isParentGroup && !onOpenGroupInfo && (
              // 🏛️ Forum button — only on parent groups, not sub-groups. Bila Info Grup tersedia, Forum
              // dibuka dari tombol "Forum" di sana (ikon dibuang agar judul grup tidak terpotong).
              <TouchableOpacity
                style={styles.forumButton}
                onPress={() => setShowForumModal(true)}
                hitSlop={{ top: 12, bottom: 12, left: 6, right: 6 }}
                activeOpacity={0.75}
              >
                <IconText style={styles.forumButtonText}>🏛️</IconText>
              </TouchableOpacity>
            )}

            {(canStartGroupLive || canStartGroupVoice) && !activeLiveInfo && !activeVoiceInfo && (
              <GroupHeaderFanMenu
                canStartLive={canStartGroupLive}
                liveEnabled={liveEnabled}
                canStartVoice={canStartGroupVoice}
                voiceEnabled={voiceEnabled}
                hasActiveSession={Boolean(activeLiveInfo || activeVoiceInfo)}
                onSelectLive={() => setShowCreateLiveModal(true)}
                onSelectMeeting={() => handleSelectVoiceCreate('meeting')}
                onSelectPodcast={() => handleSelectVoiceCreate('podcast')}
              />
            )}

            {isGroup && !isSubGroup && onOpenGroupInfo && (
              <TouchableOpacity
                style={styles.groupInfoButton}
                onPress={() => onOpenGroupInfo(groupDetails || conversation)}
                hitSlop={{ top: 12, bottom: 12, left: 6, right: 12 }}
                activeOpacity={0.7}
              >
                <IconText style={styles.groupInfoIcon}>ℹ️</IconText>
              </TouchableOpacity>
            )}
          </View>
        </View>
      )}

      {/* KeyboardAvoidingView hanya menampung konten scrollable + input bar */}
      <KeyboardAvoidingView
        style={styles.keyboardContainer}
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      >

        {/* Exclusive Group Live Streaming Banner */}
        {isParentGroup && liveEnabled && activeLiveInfo && (
          <LiveBanner
            activeInfo={activeLiveInfo}
            onPressJoin={handleJoinOrBuyLive}
            onPressResume={handleResumeGroupLive}
          />
        )}

        {/* Group Voice Room Sticky Banner */}
        {isParentGroup && voiceEnabled && activeVoiceInfo && currentVoiceRoom?.id !== activeVoiceInfo.room.id && (
          <VoiceBanner
            activeInfo={activeVoiceInfo}
            isJoined={currentVoiceRoom?.id === activeVoiceInfo.room.id}
            onPressJoin={() => void handleJoinOrBuyVoice()}
          />
        )}

        {/* Milestone 8.3: Pinned Messages Banner */}
        {enrichedPinnedMessages.length > 0 ? (
          <View style={styles.pinnedBannerWrap}>
            <PinnedMessagesBanner
              pinnedMessages={enrichedPinnedMessages}
              onJumpToMessage={handleJumpToMessage}
              onUnpinMessage={handleUnpinMessage}
              canUnpin={true}
            />
          </View>
        ) : null}

        {/* Private Account Connection Banner in Direct Chat */}
        {(followEnabled ? isDirect && contact.data?.can_call === false : isCallRestricted) && (
          <View style={styles.privatePeerBanner}>
            <Icon name="lock" size={16} color={colors.textSecondary} />
            <Text style={styles.privatePeerBannerText} numberOfLines={2}>
              {followEnabled
                ? t('follow.profileCallRestricted')
                : peerConnStatus?.status === 'pending' ? t('chat.screen.privatePendingBanner') : t('chat.screen.privateCallBanner')}
            </Text>
            {!followEnabled && peerConnStatus?.status === 'none' && (
              <TouchableOpacity
                style={styles.privatePeerBannerBtn}
                onPress={handleAddFriendFromChat}
                disabled={isAddingFriend}
                activeOpacity={0.8}
              >
                {isAddingFriend ? (
                  <ActivityIndicator size="small" color="#FFFFFF" />
                ) : (
                  <Text style={styles.privatePeerBannerBtnText}>{t('chat.screen.addFriendShort')}</Text>
                )}
              </TouchableOpacity>
            )}
          </View>
        )}

        {/* Banner grup dijadwalkan dihapus (7 hari masa pemulihan) */}
        {isGroupLockedForDeletion && (
          <View style={styles.expiredBanner}>
            <Text style={styles.expiredBannerText}>
              {t('groups.ownership.pendingBannerBody', {
                date: formatOwnershipDate((groupDetails as any)?.purge_after, language === 'en' ? 'en' : 'id'),
              })}
            </Text>
          </View>
        )}

        {/* M-Mobile-8.2B: Fail-Closed Read-Only Banner for expired forum topics */}
        {!isGroupLockedForDeletion && isForumExpired && (
          <View style={styles.expiredBanner}>
            <IconText style={styles.expiredBannerText}>
              {t('chat.screen.forumEndedBanner')}
            </IconText>
          </View>
        )}

        {/* Group Moderation Banner: Muted / Admin-Only / Active Slow Mode */}
        {!isGroupLockedForDeletion && !isForumExpired && isCurrentUserMuted ? (
          <View style={styles.expiredBanner}>
            <Text style={styles.expiredBannerText}>{activeMuteLabel}</Text>
          </View>
        ) : !isGroupLockedForDeletion && !isForumExpired && isAdminOnlyLocked ? (
          <View style={styles.expiredBanner}>
            <Text style={styles.expiredBannerText}>
              {t('chat.screen.announcementBanner')}
            </Text>
          </View>
        ) : !isGroupLockedForDeletion && !isForumExpired && isParentGroup && isOrdinaryGroupMember && (groupMemberPerms.slow_mode_seconds > 0 || !groupMemberPerms.send_links || !groupMemberPerms.send_media) ? (
          <View style={styles.expiredBanner}>
            <Text style={styles.expiredBannerText}>
              {[
                groupMemberPerms.slow_mode_seconds > 0
                  ? slowModeRemainingSec > 0
                    ? t('chat.screen.slowModeWaitShort', { seconds: slowModeRemainingSec })
                    : t('chat.screen.slowModeLabel', { label: formatSlowModeLabel(groupMemberPerms.slow_mode_seconds, language) })
                  : null,
                !groupMemberPerms.send_media ? t('chat.screen.mediaRestrictedShort') : null,
                !groupMemberPerms.send_links ? t('chat.screen.linksRestrictedShort') : null,
              ]
                .filter(Boolean)
                .join(' · ')}
            </Text>
          </View>
        ) : null}

        {/* Message Timeline */}
        {sourceMessageId && !sourceDismissed ? (
          <View style={[styles.loadingOlderContainer, styles.sourceContextBanner]}>
            <Text style={styles.loadingText}>{sourceError || (sourceLoading ? t('chat.screen.loadingSource') : t('chat.screen.sourceContext'))}</Text>
            {sourceError && sourceError !== SOURCE_UNAVAILABLE ? <Button title={t('common.retry')} variant="ghost" onPress={() => setSourceAttempt(n => n + 1)} /> : null}
            <Button title={t('chat.screen.backToLatest')} variant="ghost" onPress={() => setSourceDismissed(true)} />
          </View>
        ) : null}
        {isLoading ? (
          <View style={styles.centerContainer}>
            <ActivityIndicator size="large" color={colors.accentPrimary} />
            <Text style={styles.loadingText}>{t('chat.screen.loadingMessages')}</Text>
          </View>
        ) : messages.length === 0 ? (
          <View style={styles.centerContainer}>
            <IconText style={styles.emptyIcon}>💬</IconText>
            <Text style={styles.emptyTitle}>{t('chat.screen.emptyTitle')}</Text>
            <Text style={styles.emptySubtitle}>{t('chat.screen.emptySubtitle')}</Text>
          </View>
        ) : (
          <FlatList
            key={`${roomId}:${sourceWindow ? 'source' : 'latest'}`}
            ref={flatListRef}
            data={invertedMessages}
            inverted
            keyExtractor={messageKeyExtractor}
            keyboardShouldPersistTaps="handled"
            onScrollToIndexFailed={(info) => {
              isNearBottomRef.current = false;
              // 1. Instantly jump near target offset to trigger FlatList to mount items
              flatListRef.current?.scrollToOffset({
                offset: Math.max(0, (info.averageItemLength || 75) * info.index),
                animated: false,
              });
              // 2. Retry scrollToIndex once layout is measured so target is cleanly centered
              if (scrollRetryCount.current++ >= 1) return;
              scrollRetryRef.current = setTimeout(() => {
                flatListRef.current?.scrollToIndex({
                  index: info.index,
                  animated: true,
                  viewPosition: 0.5,
                });
              }, 80);
            }}
            renderItem={renderMessageItem}
            initialNumToRender={sourceWindow ? sourceWindow.length : 15}
            maxToRenderPerBatch={10}
            windowSize={11}
            contentContainerStyle={styles.listContent}
            onScroll={sourceWindow ? undefined : handleScroll}
            onScrollBeginDrag={() => {
              if (emojiPickerOpen) {
                setClosePickerNonce((n) => n + 1);
              }
            }}
            scrollEventThrottle={32}
            viewabilityConfig={mentionViewabilityConfigRef.current}
            onViewableItemsChanged={onViewableItemsChangedRef.current}
            ListFooterComponent={
              roomIsLoadingOlder ? (
                <View style={styles.loadingOlderContainer}>
                  <ActivityIndicator size="small" color={colors.accentPrimary} />
                  <Text style={styles.loadingOlderText}>Memuat riwayat pesan terdahulu...</Text>
                </View>
              ) : !sourceWindow && roomHasMoreOlder && messages.length >= 20 ? (
                <TouchableOpacity
                  style={styles.loadOlderButton}
                  onPress={handleLoadOlder}
                  activeOpacity={0.7}
                >
                  <IconText style={styles.loadOlderButtonText}>↑ Muat Pesan Terdahulu</IconText>
                </TouchableOpacity>
              ) : null
            }
            maintainVisibleContentPosition={sourceWindow ? undefined : {
              minIndexForVisible: 0,
              autoscrollToTopThreshold: 10,
            }}
          />
        )}

        {/* Floating Jump-to-Mention Button (@ + angka, khusus grup reguler, tidak tampil saat mode sourceWindow) */}
        {isRegularGroup && !sourceWindow && !emojiPickerOpen && (
          <MentionJumpButton
            count={unreadMentionCount}
            onPress={handleJumpToNextMention}
            bottomOffset={showScrollBottomBtn ? 136 : 82}
          />
        )}

        {/* Floating Scroll to Bottom Button */}
        {showScrollBottomBtn && !emojiPickerOpen && (
          <TouchableOpacity
            style={styles.scrollToBottomFab}
            onPress={handleScrollToBottom}
            activeOpacity={0.8}
          >
            <IconText style={styles.scrollToBottomIcon}>↓</IconText>
            {unreadWhileScrolled > 0 && (
              <View style={styles.scrollToBottomBadge}>
                <Text style={styles.scrollToBottomBadgeText}>
                  {unreadWhileScrolled > 99 ? '99+' : unreadWhileScrolled}
                </Text>
              </View>
            )}
          </TouchableOpacity>
        )}

        {showDmRestrictedBanner ? (
          <View style={styles.dmRestrictedBanner}>
            {contact.data?.can_send_dm === false ? (
              <>
                <Text style={styles.dmRestrictedText}>{t('follow.dmUnavailable')}</Text>
                <Button title={t('follow.retry')} variant="secondary" onPress={contact.refresh} />
              </>
            ) : null}
            <FollowFeedback error={contact.error} retry={contact.refresh} />
          </View>
        ) : null}
        <StickerProGateBanner
          visible={proGatePackName !== null}
          packName={proGatePackName || undefined}
          onUpgradePro={() => {
            setProGatePackName(null);
            setShowProPlanModal(true);
          }}
          onDismiss={() => setProGatePackName(null)}
        />
        {/* Chat Input Bar — disabled when pending deletion, forum expired, muted, admin-only, or slow mode active */}
        <ChatInputBar
          onSend={handleSendMessage}
          onSendSticker={handleSendSticker}
          onLockedProStickerPress={(_stk, pack) => setProGatePackName(pack.name)}
          onLongPressPickerSticker={(stk) => {
            void handleToggleFavoriteSticker(stk.id);
          }}
          onOpenStickerCatalog={() => {
            setCatalogHighlightPackId(null);
            setShowStickerCatalog(true);
          }}
          stickerDisabled={dmRestricted || isGroupLockedForDeletion || isForumExpired || isCurrentUserMuted || isAdminOnlyLocked || isMediaBlockedForMember || slowModeRemainingSec > 0}
          focusStickerPackId={focusStickerRequest?.packId ?? null}
          focusStickerNonce={focusStickerRequest?.nonce ?? 0}
          closePickerNonce={closePickerNonce}
          onSendAudio={dmRestricted || isGroupLockedForDeletion || isForumExpired || isCurrentUserMuted || isAdminOnlyLocked || isMediaBlockedForMember ? undefined : handleSendAudio}
          disabled={(dmConfirmedRestricted && !editingMessage) || isSending || isUploadingMedia || isPreparingMedia || isGroupLockedForDeletion || isForumExpired || isCurrentUserMuted || isAdminOnlyLocked || slowModeRemainingSec > 0}
          sendDisabled={dmRestricted && !editingMessage}
          stagedMedia={stagedMedia}
          isUploading={isUploadingMedia}
          isPreparingMedia={isPreparingMedia}
          mediaProgress={mediaProgress}
          onPickCamera={dmRestricted || isGroupLockedForDeletion || isForumExpired || isCurrentUserMuted || isAdminOnlyLocked || isMediaBlockedForMember ? undefined : handlePickCamera}
          onPickVideo={dmRestricted || isGroupLockedForDeletion || isForumExpired || isCurrentUserMuted || isAdminOnlyLocked || isMediaBlockedForMember ? undefined : handlePickVideo}
          onPickGallery={dmRestricted || isGroupLockedForDeletion || isForumExpired || isCurrentUserMuted || isAdminOnlyLocked || isMediaBlockedForMember ? undefined : handlePickGallery}
          onCancelStagedMedia={handleCancelStagedMedia}
          replyTo={replyingTo ? { ...replyingTo, content: safeQuotePreview(replyingTo) } : null}
          onEmojiPickerChange={setEmojiPickerOpen}
          // Grup besar / jumlah anggota belum diketahui: tidak mengirim typing (lihat TYPING_MAX_GROUP_MEMBERS)
          onTyping={shouldSendTyping(isDirect, memberCount) ? handleTyping : undefined}
          replySenderName={getMessageSenderName(replyingTo, language)}
          onCancelReply={() => setReplyingTo(null)}
          editingMessage={editingMessage}
          onSaveEdit={handleSaveEdit}
          onCancelEdit={() => setEditingMessage(null)}
          mentionMembers={
            isDirect
              ? undefined
              : groupDetails?.members && groupDetails.members.length > 0
                ? groupDetails.members
                : fetchedMentionMembers
          }
          onRequestMentionMembers={isDirect ? undefined : handleRequestMentionMembers}
          allowMentionAll={isRegularGroup}
          mentionAllMemberCount={memberCount || groupDetails?.members?.length || 0}
          currentUserId={currentUserId}
        />
      </KeyboardAvoidingView>

      {followEnabled && isDirect && !selfDirect ? <BottomSheetModal visible={showContactActions} onClose={() => setShowContactActions(false)} title={t('follow.privacy')}>
        {showContactActions ? <DMContactActions key={`${token}:${roomId}`} room={roomId} clear={() => clearConversation(roomId)} onCleared={onBack} /> : null}
      </BottomSheetModal> : null}
      {/* Contextual Message Action Sheet (Reactions, Reply, Edit, Forward, Pin, Copy, Delete) */}
      <MessageActionSheet
        visible={Boolean(actionSheetMessage)}
        message={actionSheetMessage}
        isSelf={Boolean(
          actionSheetMessage &&
            (actionSheetMessage.sender_id === currentUserId ||
              actionSheetMessage.from === currentUserId ||
              (Boolean(user?.username) && actionSheetMessage.from === user?.username))
        )}
        currentUserId={currentUserId}
        onClose={() => setActionSheetMessage(null)}
        onReact={handleReact}
        onReply={(msg) => setReplyingTo(msg)}
        onEdit={handleStartEdit}
        onForward={handleStartForward}
        onTogglePin={handleTogglePin}
        onReport={(msg) =>
          setReportTarget({
            type: 'message',
            id: msg.id,
            userId: msg.sender_id || undefined,
            evidence: msg.content || undefined,
            label: 'pesan',
          })
        }
        canModerateDelete={Boolean(
          actionSheetMessage &&
            canModerateDeleteGroupMessage({
              isGroupOrSub: !isDirect,
              isSystem: actionSheetMessage.type === 'system' || actionSheetMessage.from === 'system',
              isDeleted: Boolean(actionSheetMessage.is_deleted),
              isSender: Boolean(
                currentUserId &&
                  (actionSheetMessage.from === currentUserId || actionSheetMessage.sender_id === currentUserId)
              ),
              actorRole: effectiveGroupRole,
              senderRole:
                actionSheetMessage.sender_role ||
                memberInfoMap.get(actionSheetMessage.from || actionSheetMessage.sender_id || '')?.role ||
                'member',
              canAdminDelete: canAdminDeleteMessages,
            })
        )}
        onDelete={handleDeleteMessage}
        isStickerFavorite={Boolean(
          actionSheetMessage &&
            actionSheetMessage.media_type === 'sticker' &&
            actionSheetMessage.file_name &&
            stickerState.favoriteIds.includes(actionSheetMessage.file_name),
        )}
        stickerPackName={
          actionSheetMessage && actionSheetMessage.media_type === 'sticker'
            ? findStickerMetaByMessage(stickerState.packs, actionSheetMessage)?.pack.name ?? null
            : null
        }
        onToggleFavoriteSticker={(msg) => {
          const meta = findStickerMetaByMessage(stickerState.packs, msg);
          const id = msg.file_name || meta?.sticker.id;
          if (id) void handleToggleFavoriteSticker(id);
        }}
        onViewStickerPack={handleViewStickerPack}
      />

      <ReportModal visible={Boolean(reportTarget)} target={reportTarget} onClose={() => setReportTarget(null)} />

      {/* Milestone 8.3: Forward Message Modal */}
      <ForwardMessageModal
        visible={isForwardModalVisible}
        message={forwardingMessage}
        currentRoomId={roomId}
        onClose={() => {
          setIsForwardModalVisible(false);
          setForwardingMessage(null);
        }}
        onForward={handleSendForward}
      />

      {/* M-Mobile-8.2B: Forum Topics Drawer (parent group only) */}
      {isParentGroup && showForumModal && (
        <SubGroupListModal
          memoryEnabled={groupDetails?.memory_enabled === true}
          visible={showForumModal}
          parentGroupId={roomId}
          parentGroupTitle={title}
          currentUserRole={groupDetails?.my_role}
          currentUserId={currentUserId}
          onClose={() => setShowForumModal(false)}
          onEnterSubGroup={(subConv) => {
            setShowForumModal(false);
            if (onEnterSubGroup) {
              onEnterSubGroup(subConv);
            } else if (onOpenGroupInfo) {
              onOpenGroupInfo(subConv as unknown as ConversationItem);
            }
          }}
        />
      )}

      {/* DEC-012: Direct Link Public Group Preview Confirmation Modal */}
      {directPreviewGroup ? (
        <GroupPreviewModal
          visible={Boolean(directPreviewGroup)}
          group={directPreviewGroup}
          onClose={onBack}
          onJoined={(joinedGroup) => {
            setGroupDetails(joinedGroup);
            setDirectPreviewGroup(null);
          }}
        />
      ) : null}

      {/* Milestone M-Mobile-8.30: Conversation Media & Document Gallery */}
      <ChatMediaGalleryModal
        visible={showMediaGallery}
        roomId={roomId}
        userId={currentUserId}
        roomTitle={title}
        onClose={() => setShowMediaGallery(false)}
      />

      {/* Milestone M-Mobile-10: Private Account Notice Modal for Restricted Calls */}
      {isDirect && (
        <PrivateAccountNoticeModal
          visible={showPrivateNoticeModal}
          onClose={() => setShowPrivateNoticeModal(false)}
          targetUser={{
            id: resolvedPeerId || conversation.peer_id || '',
            display_name: title || conversation.name || 'Pengguna',
            avatar_url: avatarUrl || conversation.avatar_url,
          }}
          mode="call"
          title="Panggilan Dibatasi"
          description={`${title || 'Pengguna'} mengaktifkan akun privat. Panggilan suara dan video hanya dapat dilakukan oleh teman terhubung.`}
          connectionStatus={peerConnStatus?.status || 'none'}
          isAddingFriend={isAddingFriend}
          onAddFriend={handleAddFriendFromChat}
        />
      )}
      {isParentGroup && liveConfig && (
        <CreateLiveModal
          visible={showCreateLiveModal}
          onClose={() => setShowCreateLiveModal(false)}
          config={liveConfig}
          onSubmit={async (input) => {
            await startGroupLive(conversation.id, input);
            openCreatedLive.current = true;
          }}
          onOpenDashboard={onOpenLiveManagement}
        />
      )}

      {isParentGroup && (
        <LiveTicketSheet
          visible={showLiveTicketSheet}
          session={activeLiveInfo?.session ?? null}
          onClose={() => setShowLiveTicketSheet(false)}
          onTicketPurchased={async () => {
            if (!activeLiveInfo) return;
            await refreshGroupLive(conversation.id);
            try {
              await joinLiveSession(activeLiveInfo.session.id);
              onOpenLiveRoom?.();
            } catch (err: any) {
              showAlert('Gagal Masuk Live', err?.message || 'Tiket aktif, silakan ketuk Gabung lagi.');
            }
          }}
          onOpenStarsWallet={onOpenStarsWallet}
        />
      )}

      {isParentGroup && (
        <CreateVoiceRoomModal
          visible={showCreateVoiceModal}
          initialMode={voiceCreateMode}
          config={voiceConfig}
          canCreatePaidVoice={canCreatePaidVoice}
          canSellPaidMedia={myGroupRole === 'creator' || Boolean(groupDetails?.my_role === 'creator')}
          onClose={() => setShowCreateVoiceModal(false)}
          onRequestUpgradePro={() => {
            setShowCreateVoiceModal(false);
            setShowProPlanModal(true);
          }}
          onSubmit={async (input) => {
            await startVoiceRoom(conversation.id, input);
          }}
        />
      )}

      {showStickerCatalog ? (
        <StickerCatalogSheet
          visible={showStickerCatalog}
          packs={stickerState.packs}
          userPlan={stickerState.userPlan}
          highlightPackId={catalogHighlightPackId}
          onClose={() => setShowStickerCatalog(false)}
          onSelectPack={(packId) => {
            setShowStickerCatalog(false);
            setFocusStickerRequest((prev) => ({ packId, nonce: (prev?.nonce ?? 0) + 1 }));
          }}
          onRequestUpgradePro={() => {
            setShowStickerCatalog(false);
            setShowProPlanModal(true);
          }}
        />
      ) : null}

      {showProPlanModal ? (
        <ProPlanModal
          visible={showProPlanModal}
          onClose={() => setShowProPlanModal(false)}
          onUpgraded={() => {
            void stickerStore.refresh(true);
            if (isParentGroup) {
              void refreshVoiceConfig(conversation.id);
            }
          }}
        />
      ) : null}

      {isParentGroup && (
        <VoiceTicketSheet
          visible={showVoiceTicketSheet}
          room={activeVoiceInfo?.room ?? null}
          onClose={() => setShowVoiceTicketSheet(false)}
          onConfirmBuy={async (roomId) => {
            await buyVoiceTicket(roomId);
            await joinVoiceRoom(conversation.id, roomId);
          }}
        />
      )}
    </View>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
  root: {
    flex: 1,
    backgroundColor: colors.chatCanvasBg,
  },
  keyboardContainer: {
    flex: 1,
  },
  header: {
    height: 58,
    flexDirection: 'row',
    alignItems: 'center',
    marginHorizontal: 10,
    marginTop: 6,
    marginBottom: 2,
    paddingHorizontal: spacing.sm,
    borderRadius: 22,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.cardBorderSoft,
    elevation: 1,
    zIndex: 50,
  },
  // M-Mobile-8.2C: taller header to accommodate 2-line breadcrumb
  headerTall: {
    height: 66,
  },
  backButton: {
    width: 34,
    height: 34,
    borderRadius: 17,
    marginRight: 4,
    justifyContent: 'center',
    alignItems: 'center',
  },
  headerInfoTouchable: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
  },
  headerAvatarContainer: {
    marginRight: 10,
  },
  headerInfo: {
    flex: 1,
  },
  groupInfoButton: {
    width: 34,
    height: 34,
    borderRadius: 17,
    backgroundColor: colors.tintAccent10,
    marginLeft: 2,
    justifyContent: 'center',
    alignItems: 'center',
  },
  groupInfoIcon: {
    fontSize: 17,
  },
  // M-Mobile-8.2C: 🏛️ Forum quick-access button in parent group header
  forumButton: {
    width: 34,
    height: 34,
    borderRadius: 17,
    backgroundColor: colors.tintAccent10,
    marginLeft: 2,
    justifyContent: 'center',
    alignItems: 'center',
  },
  forumButtonText: {
    fontSize: 17,
  },
  headerTitleContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
  },
  headerTitle: {
    fontSize: 16,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  headerStatusRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    marginTop: 1,
  },
  onlineDot: {
    width: 7,
    height: 7,
    borderRadius: 3.5,
    backgroundColor: colors.colorOnline,
  },
  headerSubtitle: {
    fontSize: 12,
    color: colors.colorOnline,
  },
  // M-Mobile-8.2C: Interactive breadcrumb line in sub-group header
  headerBreadcrumb: {
    fontSize: 12,
    color: colors.accentPrimary,
    fontWeight: '500',
  },
  headerRightActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 3,
  },
  headerIconButton: {
    width: 34,
    height: 34,
    borderRadius: 17,
    justifyContent: 'center',
    alignItems: 'center',
  },
  searchHeaderBar: {
    height: 58,
    flexDirection: 'row',
    alignItems: 'center',
    marginHorizontal: 10,
    marginTop: 6,
    marginBottom: 2,
    paddingHorizontal: spacing.sm,
    borderRadius: 22,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: isDark ? 0.26 : 0.08,
    shadowRadius: 12,
    elevation: 4,
    zIndex: 50,
  },
  searchHeaderBackBtn: {
    width: 34,
    height: 34,
    borderRadius: 17,
    marginRight: 4,
    justifyContent: 'center',
    alignItems: 'center',
  },
  searchHeaderInputContainer: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bgInput,
    borderRadius: 16,
    paddingHorizontal: 12,
    height: 38,
    borderWidth: 1,
    borderColor: colors.glassBorder,
  },
  searchHeaderInput: {
    flex: 1,
    color: colors.textPrimary,
    fontSize: 14,
    paddingVertical: 0,
  },
  searchNavCol: {
    flexDirection: 'row',
    alignItems: 'center',
    marginLeft: 8,
    gap: 6,
  },
  searchCounterText: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.accentPrimary,
    minWidth: 26,
    textAlign: 'center',
  },
  searchCounterEmpty: {
    color: colors.textMuted,
  },
  searchNavButtons: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
  },
  searchNavBtn: {
    width: 28,
    height: 28,
    borderRadius: 14,
    backgroundColor: colors.bgInput,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    justifyContent: 'center',
    alignItems: 'center',
  },
  searchNavBtnDisabled: {
    opacity: 0.35,
  },
  searchNavIcon: {
    fontSize: 11,
    color: colors.textPrimary,
  },
  searchNavIconDisabled: {
    color: colors.textMuted,
  },
  pinnedBannerWrap: {
    marginHorizontal: 10,
    marginTop: 6,
    borderRadius: 16,
    overflow: 'hidden',
    borderWidth: 1,
    borderColor: colors.glassBorder,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: isDark ? 0.22 : 0.06,
    shadowRadius: 8,
    elevation: 2,
  },
  sourceContextBanner: {
    marginHorizontal: 10,
    marginTop: 6,
    borderRadius: 14,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    paddingHorizontal: spacing.md,
  },
  dmRestrictedBanner: {
    marginHorizontal: 10,
    marginBottom: 4,
    borderRadius: 16,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    gap: spacing.xs,
  },
  dmRestrictedText: {
    color: colors.textSecondary,
    fontSize: 13,
  },
  // M-Mobile-8.2B: Fail-Closed expired banner
  expiredBanner: {
    marginHorizontal: 10,
    marginTop: 6,
    borderRadius: 14,
    backgroundColor: colors.tintError10,
    borderWidth: 1,
    borderColor: colors.colorError,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
  },
  expiredBannerText: {
    fontSize: 12,
    color: colors.colorErrorText,
    fontWeight: '600',
    textAlign: 'center',
  },
  // Load older messages reverse infinite scroll styles
  loadingOlderContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    paddingVertical: spacing.sm,
    marginHorizontal: spacing.md,
  },
  loadingOlderText: {
    fontSize: 12,
    color: colors.textSecondary,
    fontWeight: '500',
  },
  loadOlderButton: {
    alignSelf: 'center',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
    borderRadius: 999,
    backgroundColor: colors.glassPillBg,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    marginVertical: spacing.sm,
  },
  loadOlderButtonText: {
    fontSize: 12,
    color: colors.accentPrimary,
    fontWeight: '600',
  },
  listContent: {
    paddingVertical: spacing.md,
    flexGrow: 1,
    justifyContent: 'flex-start',
  },
  centerContainer: {
    flex: 1,
    justifyContent: 'center',
    alignItems: 'center',
    paddingHorizontal: spacing.xl,
  },
  loadingText: {
    marginTop: spacing.sm,
    fontSize: 14,
    color: colors.textSecondary,
  },
  emptyIcon: {
    fontSize: 48,
    marginBottom: spacing.sm,
  },
  emptyTitle: {
    fontSize: 16,
    fontWeight: '700',
    color: colors.textPrimary,
    marginBottom: 4,
  },
  emptySubtitle: {
    fontSize: 13,
    color: colors.textMuted,
    textAlign: 'center',
    lineHeight: 18,
  },
  scrollToBottomFab: {
    position: 'absolute',
    right: 16,
    bottom: 82,
    width: 44,
    height: 44,
    borderRadius: 22,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    justifyContent: 'center',
    alignItems: 'center',
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: isDark ? 0.28 : 0.14,
    shadowRadius: 10,
    elevation: 6,
    zIndex: 30,
  },
  scrollToBottomIcon: {
    fontSize: 20,
    color: colors.textPrimary,
    fontWeight: '700',
    marginTop: -2,
  },
  scrollToBottomBadge: {
    position: 'absolute',
    top: -5,
    right: -5,
    backgroundColor: colors.accentFill,
    minWidth: 18,
    height: 18,
    borderRadius: 9,
    justifyContent: 'center',
    alignItems: 'center',
    paddingHorizontal: 4,
    borderWidth: 1.5,
    borderColor: colors.bgBase,
  },
  scrollToBottomBadgeText: {
    fontSize: 10,
    fontWeight: '700',
    color: '#ffffff',
  },
  headerIconButtonRestricted: {
    opacity: 0.9,
  },
  headerCallLockBadge: {
    position: 'absolute',
    bottom: 2,
    right: 2,
    backgroundColor: colors.bgSurface,
    borderRadius: radius.full,
    width: 14,
    height: 14,
    justifyContent: 'center',
    alignItems: 'center',
    borderWidth: 1,
    borderColor: colors.borderDefault,
  },
  privatePeerBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    marginHorizontal: 10,
    marginTop: 6,
    borderRadius: 14,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.bentoAzureBorder,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    gap: spacing.sm,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 2 },
    shadowOpacity: isDark ? 0.22 : 0.05,
    shadowRadius: 8,
    elevation: 2,
  },
  privatePeerBannerText: {
    flex: 1,
    fontSize: 12,
    color: colors.textSecondary,
    lineHeight: 16,
  },
  privatePeerBannerBtn: {
    backgroundColor: colors.accentFill,
    paddingHorizontal: spacing.sm + 2,
    paddingVertical: 4,
    borderRadius: 999,
    justifyContent: 'center',
    alignItems: 'center',
    minHeight: 28,
  },
  privatePeerBannerBtnText: {
    color: '#FFFFFF',
    fontSize: 11,
    fontWeight: '700',
  },
});
};
