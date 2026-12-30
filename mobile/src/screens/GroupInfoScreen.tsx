/**
 * WuzzChat Mobile UI - GroupInfoScreen (Redesain Standar Telegram & WhatsApp)
 * Hero header lapang, 4 quick-action tiles, seksi terkelompok PENGELOLAAN GRUP (tanpa form inline kaku),
 * tab konten Anggota / Media / Forum, serta bottom sheet flush-bottom untuk Grup Berbayar & Tautan Undangan.
 */

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator,
  BackHandler,
  FlatList,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  Share,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import { SafeAreaView, useSafeAreaInsets } from 'react-native-safe-area-context';
import { APP_LINK_CONFIG } from '../api/config';
import { groupsApi } from '../api/groups';
import { invitesApi, InviteLink } from '../api/invites';
import { linksApi } from '../api/links';
import { formatStars, PaidGroupSettings, starsApi } from '../api/stars';
import { subgroupsApi } from '../api/subgroups';
import { Conversation, GroupDetails, GroupMember, MuteDurationCode, User } from '../api/types';
import {
  formatMuteRemaining,
  getMuteDurationOptions,
  isMemberCurrentlyMuted,
} from '../utils/groupModeration';
import { useI18n } from '../i18n';
import { searchUsers } from '../api/users';
import { Avatar } from '../components/Avatar';
import { ChatMediaGalleryModal } from '../components/ChatMediaGalleryModal';
import { CollapsibleText } from '../components/CollapsibleText';
import { EditGroupInfoModal } from '../components/EditGroupInfoModal';
import { Icon } from '../components/Icon';
import { InviteLinkSection, buildInviteShareMessage } from '../components/InviteLinkSection';
import { JoinRequestsModal } from '../components/JoinRequestsModal';
import { memoryDraftTargetError } from '../components/memory/memoryDraftTarget';
import { MemoryArchiveModal } from '../components/memory/MemoryArchiveModal';
import { PaidGroupSection } from '../components/PaidGroupSection';
import { SubGroupListModal } from '../components/SubGroupListModal';
import { GroupedRow, GroupedSection, QuickActionBar, QuickActionTile } from '../components/ui/GroupedList';
import { ProfileHeroBackdrop } from '../components/ui/ProfileHeroBackdrop';
import { BentoHighlightCard } from '../components/ui/BentoHighlightCard';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { useAuth } from '../context/AuthContext';
import { useConversations } from '../context/ConversationContext';
import { showAlert } from '../services/dialog';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import { uploadGroupAvatarImage } from '../services/groupAvatarUpload';
import { useGroupRoleLabels } from '../services/appConfigStore';
import { hasGroupAvatar, isRemoteGroupPhotoUrl } from '../utils/groupAvatar';
import { getGroupRoleDisplayName } from '../utils/groupBubble';
import { formatOwnershipDate, isGroupPendingDeletion } from '../utils/groupOwnership';
import { DeleteGroupModal, GroupAvatarPickerSheet, TransferOwnershipModal } from '../components/group';
import { MediaViewerModal } from '../components/MediaViewerModal';
import { ColorTokens, ResolvedScheme, makeTypography, radius, spacing, useTheme, useThemedStyles } from '../theme';

export interface GroupInfoScreenProps {
  groupId: string;
  openMemoryDraftId?: string;
  memoryForumId?: string;
  onMemoryIntentConsumed?: () => void;
  onBack: () => void;
  onLeaveSuccess?: () => void;
  onGroupUpdated?: (updated: GroupDetails) => void;
  onOpenForum?: (groupId: string) => void;
  onOpenUserProfile?: (userId: string) => void;
  onOpenGroupSettings?: (groupId: string) => void;
  onEnterSubGroup?: (subConversation: Conversation) => void;
}

type InfoTab = 'members' | 'media' | 'forum';

function formatDate(dateStr?: string): string {
  if (!dateStr) return '';
  const d = new Date(dateStr);
  if (isNaN(d.getTime())) return '';
  return d.toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric' });
}

export const GroupInfoScreen: React.FC<GroupInfoScreenProps> = ({
  groupId,
  openMemoryDraftId,
  memoryForumId,
  onMemoryIntentConsumed,
  onBack,
  onLeaveSuccess,
  onGroupUpdated,
  onOpenForum,
  onOpenUserProfile,
  onOpenGroupSettings,
  onEnterSubGroup,
}) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const muteDurationOptions = getMuteDurationOptions(language);
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { user: currentUser } = useAuth();
  const { refreshConversations } = useConversations();

  const [group, setGroup] = useState<GroupDetails | null>(null);
  const [members, setMembers] = useState<GroupMember[]>([]);
  const [paidInfo, setPaidInfo] = useState<PaidGroupSettings | null>(null);
  const [inviteLink, setInviteLink] = useState<InviteLink | null>(null);
  const [pendingCount, setPendingCount] = useState<number>(0);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [myAdminEditInfo, setMyAdminEditInfo] = useState<boolean>(false);
  const [showAvatarSheet, setShowAvatarSheet] = useState<boolean>(false);
  const [showAvatarPreview, setShowAvatarPreview] = useState<boolean>(false);
  const [isUpdatingAvatar, setIsUpdatingAvatar] = useState<boolean>(false);
  const [isHeroScrolled, setIsHeroScrolled] = useState<boolean>(false);
  useEffect(() => {
    setIsHeroScrolled(false);
  }, [groupId]);

  const [activeTab, setActiveTab] = useState<InfoTab>('members');
  const [memberFilter, setMemberFilter] = useState<string>('');

  // Modals & Sheets
  const [showForumModal, setShowForumModal] = useState(false);
  const [showMemoryArchive, setShowMemoryArchive] = useState(false);
  const [showMediaGallery, setShowMediaGallery] = useState(false);
  const [showEditModal, setShowEditModal] = useState(false);
  const [showJoinRequests, setShowJoinRequests] = useState(false);
  const [showPaidSheet, setShowPaidSheet] = useState(false);
  const [showInviteSheet, setShowInviteSheet] = useState(false);
  const [showTransferModal, setShowTransferModal] = useState(false);
  const [showDeleteModal, setShowDeleteModal] = useState(false);
  const [leaveAfterTransfer, setLeaveAfterTransfer] = useState(false);
  const [restoringGroup, setRestoringGroup] = useState(false);
  const [inviteRefreshKey, setInviteRefreshKey] = useState(0);

  // Add Member Modal State
  const [isAddModalOpen, setIsAddModalOpen] = useState<boolean>(false);
  const [contactSearchQuery, setContactSearchQuery] = useState<string>('');
  const [availableContacts, setAvailableContacts] = useState<User[]>([]);
  const [selectedUserIds, setSelectedUserIds] = useState<string[]>([]);
  const [isSearchingContacts, setIsSearchingContacts] = useState<boolean>(false);
  const [isAddingMembers, setIsAddingMembers] = useState<boolean>(false);

  // Action Sheet for Member Management
  const [selectedMember, setSelectedMember] = useState<GroupMember | null>(null);
  const [muteTarget, setMuteTarget] = useState<GroupMember | null>(null);
  const [muteDuration, setMuteDuration] = useState<MuteDurationCode>('1h');
  const [muteReason, setMuteReason] = useState('');
  const [isMuting, setIsMuting] = useState(false);
  const [isActionLoading, setIsActionLoading] = useState<boolean>(false);

  const onGroupUpdatedRef = useRef(onGroupUpdated);
  useEffect(() => {
    onGroupUpdatedRef.current = onGroupUpdated;
  }, [onGroupUpdated]);

  const groupAbortRef = useRef<AbortController | null>(null);
  const hasLoadedOnceRef = useRef(false);

  const isMainGroup = !groupId.startsWith('sub_');

  const loadGroupData = useCallback(
    async (showLoading = true) => {
      if (!groupId) return;
      groupAbortRef.current?.abort();
      const controller = new AbortController();
      groupAbortRef.current = controller;
      if (showLoading) {
        setIsLoading(true);
      }
      setErrorMessage(null);

      try {
        const [details, memberList] = await Promise.all([
          groupsApi.getGroupDetails(groupId, controller.signal),
          groupsApi.getGroupMembers(groupId, controller.signal),
        ]);
        if (controller.signal.aborted) return;
        setGroup(details);
        const memberArray: GroupMember[] = Array.isArray(memberList)
          ? memberList
          : (memberList as any)?.members && Array.isArray((memberList as any).members)
            ? (memberList as any).members
            : [];
        setMembers(memberArray);
        hasLoadedOnceRef.current = true;

        if (onGroupUpdatedRef.current && details) {
          onGroupUpdatedRef.current(details);
        }

        const resolvedRole =
          details?.my_role || memberArray.find((m) => m.user_id === currentUser?.id)?.role;
        const resolvedCreator = resolvedRole === 'creator';
        const resolvedAdmin = resolvedRole === 'admin' || resolvedCreator;

        if (isMainGroup && resolvedAdmin) {
          const [paidRes, invRes, reqRes, permRes] = await Promise.allSettled([
            resolvedCreator ? starsApi.getGroupPaid(groupId, controller.signal) : Promise.resolve(null),
            !details.is_public ? invitesApi.getLink(groupId, controller.signal) : Promise.resolve(null),
            !details.is_public || details.require_approval
              ? subgroupsApi.listJoinRequests(groupId, controller.signal)
              : Promise.resolve([]),
            groupsApi.getGroupPermissions(groupId, controller.signal),
          ]);
          if (controller.signal.aborted) return;
          if (paidRes.status === 'fulfilled') setPaidInfo(paidRes.value);
          if (invRes.status === 'fulfilled') setInviteLink(invRes.value);
          if (reqRes.status === 'fulfilled' && Array.isArray(reqRes.value)) {
            setPendingCount(reqRes.value.filter((r) => r.status === 'pending').length);
          }
          if (resolvedCreator) {
            setMyAdminEditInfo(true);
          } else if (permRes.status === 'fulfilled' && permRes.value) {
            if (permRes.value.my_effective_admin_permissions) {
              setMyAdminEditInfo(Boolean(permRes.value.my_effective_admin_permissions.edit_info));
            } else {
              setMyAdminEditInfo(Boolean(permRes.value.permissions?.default_admin_permissions?.edit_info ?? false));
            }
          } else {
            setMyAdminEditInfo(false);
          }
        } else {
          setMyAdminEditInfo(resolvedCreator);
        }
      } catch (err: any) {
        if (controller.signal.aborted) return;
        console.warn('[GroupInfoScreen] Failed to load group data:', err);
        setErrorMessage(
          err?.status === 403 || err?.status === 404
            ? memoryDraftTargetError(err)
            : getUserErrorMessage(err, 'Gagal memuat informasi grup'),
        );
      } finally {
        if (!controller.signal.aborted) setIsLoading(false);
      }
    },
    [groupId, currentUser?.id, isMainGroup],
  );

  // Muat awal dan segarkan otomatis saat kembali dari GroupSettingsScreen
  useFocusEffect(
    useCallback(() => {
      loadGroupData(!hasLoadedOnceRef.current);
      return () => groupAbortRef.current?.abort();
    }, [loadGroupData]),
  );

  const reloadMembers = useCallback(async () => {
    try {
      const [memberList, reqs] = await Promise.allSettled([
        groupsApi.getGroupMembers(groupId),
        subgroupsApi.listJoinRequests(groupId),
      ]);
      if (memberList.status === 'fulfilled') {
        const raw = memberList.value as any;
        setMembers(Array.isArray(raw) ? raw : Array.isArray(raw?.members) ? raw.members : []);
      }
      if (reqs.status === 'fulfilled' && Array.isArray(reqs.value)) {
        setPendingCount(reqs.value.filter((r) => r.status === 'pending').length);
      }
    } catch (err) {
      console.warn('[GroupInfoScreen] Failed to reload members:', err);
    }
  }, [groupId]);

  useEffect(() => {
    const backAction = () => {
      if (showAvatarPreview) {
        setShowAvatarPreview(false);
        return true;
      }
      if (showAvatarSheet) {
        if (!isUpdatingAvatar) setShowAvatarSheet(false);
        return true;
      }
      if (isAddModalOpen) {
        setIsAddModalOpen(false);
        return true;
      }
      if (selectedMember) {
        setSelectedMember(null);
        return true;
      }
      if (showPaidSheet) {
        setShowPaidSheet(false);
        return true;
      }
      if (showInviteSheet) {
        setShowInviteSheet(false);
        return true;
      }
      onBack();
      return true;
    };
    const subscription = BackHandler.addEventListener('hardwareBackPress', backAction);
    return () => subscription.remove();
  }, [showAvatarPreview, showAvatarSheet, isUpdatingAvatar, isAddModalOpen, selectedMember, showPaidSheet, showInviteSheet, onBack]);

  useEffect(() => {
    if (!openMemoryDraftId || !group || group.id !== groupId) return;
    if (group.memory_enabled === true && (group.my_role === 'admin' || group.my_role === 'creator')) {
      setShowMemoryArchive(true);
    } else {
      showAlert(
        'Draf tidak dapat dibuka',
        'Anda tidak memiliki akses review atau AI Memory tidak aktif untuk grup ini.',
      );
      onMemoryIntentConsumed?.();
    }
  }, [openMemoryDraftId, group, groupId, onMemoryIntentConsumed]);

  const myRole = group?.my_role || members.find((m) => m.user_id === currentUser?.id)?.role;
  const isCreator = myRole === 'creator';
  const isAdmin = myRole === 'admin' || isCreator;
  const groupPendingDel = isGroupPendingDeletion(group?.status);
  const canEditInfo = Boolean(
    isMainGroup && group && !groupPendingDel && (isCreator || (myRole === 'admin' && myAdminEditInfo))
  );
  const canShareGroup = Boolean(group && myRole && (group.is_public || isAdmin));

  const handleHeroAvatarPress = useCallback(() => {
    if (isUpdatingAvatar) return;
    if (canEditInfo) {
      setShowAvatarSheet(true);
    } else if (isRemoteGroupPhotoUrl(group?.avatar_url)) {
      setShowAvatarPreview(true);
    }
  }, [isUpdatingAvatar, canEditInfo, group?.avatar_url]);

  const handleDirectAvatarPicked = useCallback(
    async (uri: string) => {
      if (isUpdatingAvatar) return;
      setIsUpdatingAvatar(true);
      try {
        const uploadedUrl = await uploadGroupAvatarImage(uri);
        await groupsApi.updateGroupAvatar(groupId, uploadedUrl);
        await loadGroupData(false);
        void refreshConversations(true);
      } catch (err: any) {
        showAlert(t('groups.avatar.sheetTitle'), getUserErrorMessage(err, t('groups.avatar.uploadFailed')));
      } finally {
        setIsUpdatingAvatar(false);
      }
    },
    [isUpdatingAvatar, groupId, loadGroupData, refreshConversations, t]
  );

  const handleDirectAvatarRemove = useCallback(() => {
    if (isUpdatingAvatar) return;
    showAlert(t('groups.avatar.removeConfirmTitle'), t('groups.avatar.removeConfirmBody'), [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('groups.avatar.removeConfirmAction'),
        style: 'destructive',
        onPress: () => {
          void (async () => {
            setIsUpdatingAvatar(true);
            try {
              await groupsApi.removeGroupAvatar(groupId);
              await loadGroupData(false);
              void refreshConversations(true);
            } catch (err: any) {
              showAlert(t('groups.avatar.sheetTitle'), getUserErrorMessage(err, t('groups.avatar.removeFailed')));
            } finally {
              setIsUpdatingAvatar(false);
            }
          })();
        },
      },
    ]);
  }, [isUpdatingAvatar, groupId, loadGroupData, refreshConversations, t]);

  const isPaidActive = Boolean(paidInfo?.paid?.enabled || group?.is_paid);
  const activePrice = paidInfo?.paid?.enabled
    ? paidInfo.paid.price_stars
    : group?.price_stars || 0;

  const filteredMembers = useMemo(() => {
    const q = memberFilter.trim().toLowerCase();
    if (!q) return members;
    return members.filter(
      (m) =>
        (m.display_name || '').toLowerCase().includes(q) ||
        (m.username || '').toLowerCase().includes(q),
    );
  }, [members, memberFilter]);

  const handleShareGroup = useCallback(async () => {
    if (!group) return;
    if (!group.is_public && isMainGroup) {
      try {
        const link = await invitesApi.createLink(groupId, false);
        setInviteLink(link);
        await Share.share({
          message: buildInviteShareMessage(group.title, link),
          title: `Undang ke ${group.title}`,
        });
      } catch (err: any) {
        console.warn('[GroupInfoScreen] Failed to share invite link:', err);
        showAlert(
          'Gagal membagikan',
          getUserErrorMessage(err, 'Tautan undangan belum bisa dibuat. Periksa koneksi lalu coba lagi.'),
        );
      }
      return;
    }
    try {
      let shareUrl = !isMainGroup
        ? APP_LINK_CONFIG.getSubGroupShareUrl(groupId)
        : APP_LINK_CONFIG.getGroupShareUrl(groupId);
      try {
        const short = await linksApi.createShortLink(groupId);
        shareUrl = APP_LINK_CONFIG.getShortShareUrl(short.path);
      } catch (linkErr) {
        console.warn('[GroupInfoScreen] Short link unavailable, using long link:', linkErr);
      }
      const privateNote = group.is_public
        ? ''
        : '\n(Grup privat: hanya anggota yang dapat membuka tautan ini)';
      await Share.share({
        message: `Gabung grup WuzzChat: ${group.title}\n${shareUrl}${privateNote}`,
        title: `Bagikan Grup ${group.title}`,
      });
    } catch (err) {
      console.warn('[GroupInfoScreen] Failed to share group:', err);
    }
  }, [group, groupId, isMainGroup]);

  const handleOpenAddModal = async () => {
    setIsAddModalOpen(true);
    setSelectedUserIds([]);
    setContactSearchQuery('');
    setIsSearchingContacts(true);
    try {
      const users = await searchUsers('a');
      const existingMemberIds = new Set(members.map((m) => m.user_id));
      setAvailableContacts(
        (users || []).filter((u) => !existingMemberIds.has(u.id) && u.id !== currentUser?.id),
      );
    } catch (err) {
      console.warn('[GroupInfoScreen] Search users failed:', err);
      setAvailableContacts([]);
    } finally {
      setIsSearchingContacts(false);
    }
  };

  const handleSearchContacts = async (query: string) => {
    setContactSearchQuery(query);
    setIsSearchingContacts(true);
    try {
      const users = await searchUsers(query.trim() || 'a');
      const existingMemberIds = new Set(members.map((m) => m.user_id));
      setAvailableContacts(
        (users || []).filter((u) => !existingMemberIds.has(u.id) && u.id !== currentUser?.id),
      );
    } catch (err) {
      console.warn('[GroupInfoScreen] Search users failed:', err);
    } finally {
      setIsSearchingContacts(false);
    }
  };

  const handleToggleSelectUser = (userId: string) => {
    setSelectedUserIds((prev) =>
      prev.includes(userId) ? prev.filter((id) => id !== userId) : [...prev, userId],
    );
  };

  const handleConfirmAddMembers = async () => {
    if (selectedUserIds.length === 0 || isAddingMembers) return;
    setIsAddingMembers(true);
    try {
      await groupsApi.addGroupMembers(groupId, selectedUserIds);
      setIsAddModalOpen(false);
      setSelectedUserIds([]);
      await loadGroupData(false);
      showAlert('Sukses', 'Anggota berhasil ditambahkan ke grup');
    } catch (err: any) {
      console.warn('[GroupInfoScreen] Add members failed:', err);
      showAlert('Gagal', getUserErrorMessage(err, 'Gagal menambahkan anggota'));
    } finally {
      setIsAddingMembers(false);
    }
  };

  const handleMemberPress = (member: GroupMember) => {
    const isSelf = member.user_id === currentUser?.id;
    if (isSelf) return;
    if (isCreator || (isAdmin && member.role === 'member')) {
      setSelectedMember(member);
    } else if (onOpenUserProfile && member.user_id) {
      onOpenUserProfile(member.user_id);
    }
  };

  const handleChangeRole = async (targetRole: 'admin' | 'member') => {
    if (!selectedMember || isActionLoading) return;
    setIsActionLoading(true);
    try {
      await groupsApi.updateMemberRole(groupId, selectedMember.user_id, targetRole);
      setSelectedMember(null);
      await loadGroupData(false);
      showAlert(
        'Sukses',
        `Peran ${selectedMember.display_name || selectedMember.username} berhasil diubah menjadi ${
          targetRole === 'admin' ? 'Admin' : 'Anggota'
        }`,
      );
    } catch (err: any) {
      showAlert('Gagal', getUserErrorMessage(err, 'Gagal mengubah peran anggota'));
    } finally {
      setIsActionLoading(false);
    }
  };

  const handleUnmuteMember = async (member: GroupMember) => {
    if (isActionLoading) return;
    setIsActionLoading(true);
    try {
      await groupsApi.unmuteGroupMember(groupId, member.user_id);
      setSelectedMember(null);
      await loadGroupData(false);
      showAlert(t('common.success'), t('groups.info.unmutedSuccess', { name: member.display_name || member.username }));
    } catch (err: any) {
      showAlert(t('chats.recent.pinFailedTitle'), getUserErrorMessage(err, t('groups.info.unmuteFailed')));
    } finally {
      setIsActionLoading(false);
    }
  };

  const handleConfirmMute = async () => {
    if (!muteTarget || isMuting) return;
    setIsMuting(true);
    try {
      await groupsApi.muteGroupMember(groupId, muteTarget.user_id, muteDuration, muteReason);
      const name = muteTarget.display_name || muteTarget.username;
      setMuteTarget(null);
      setMuteReason('');
      await loadGroupData(false);
      showAlert(t('groups.info.mutedTitle'), t('groups.info.mutedSuccess', { name }));
    } catch (err: any) {
      showAlert(t('groups.info.muteFailedTitle'), getUserErrorMessage(err, t('groups.info.muteFailed')));
    } finally {
      setIsMuting(false);
    }
  };

  const handleKickMember = () => {
    if (!selectedMember || isActionLoading) return;
    const targetName = selectedMember.display_name || selectedMember.username;
    showAlert(
      'Keluarkan Anggota',
      `Apakah Anda yakin ingin mengeluarkan ${targetName} dari grup?`,
      [
        { text: 'Batal', style: 'cancel' },
        {
          text: 'Keluarkan',
          style: 'destructive',
          onPress: async () => {
            setIsActionLoading(true);
            try {
              await groupsApi.removeGroupMember(groupId, selectedMember.user_id);
              setSelectedMember(null);
              await loadGroupData(false);
              showAlert('Sukses', `${targetName} telah dikeluarkan dari grup`);
            } catch (err: any) {
              showAlert('Gagal', getUserErrorMessage(err, 'Gagal mengeluarkan anggota'));
            } finally {
              setIsActionLoading(false);
            }
          },
        },
      ],
    );
  };

  const executeLeaveGroup = async () => {
    if (!currentUser?.id) return;
    try {
      await groupsApi.leaveGroup(groupId, currentUser.id);
      if (onLeaveSuccess) {
        onLeaveSuccess();
      } else {
        onBack();
      }
    } catch (err: any) {
      showAlert('Gagal', getUserErrorMessage(err, 'Gagal keluar dari grup'));
    }
  };

  const handleLeaveGroup = () => {
    const isMainGroup = !group?.parent_id;
    if (isCreator && isMainGroup) {
      if (members.length > 1) {
        showAlert(
          t('groups.ownership.mustTransferTitle'),
          t('groups.ownership.mustTransferBody'),
          [
            { text: t('common.cancel'), style: 'cancel' },
            {
              text: t('groups.ownership.chooseNewOwnerBtn'),
              onPress: () => {
                setLeaveAfterTransfer(true);
                setShowTransferModal(true);
              },
            },
          ],
        );
        return;
      }
      // Pemilik tunggal (memberCount <= 1): arahkan langsung ke dialog konfirmasi Hapus Grup (DEC-OWN-07).
      if (!isGroupPendingDeletion(group?.status)) {
        setShowDeleteModal(true);
      }
      return;
    }
    showAlert(
      'Keluar dari Grup',
      'Apakah Anda yakin ingin keluar dari grup ini? Anda tidak akan lagi menerima pesan dari grup ini.',
      [
        { text: 'Batal', style: 'cancel' },
        {
          text: 'Keluar',
          style: 'destructive',
          onPress: () => {
            void executeLeaveGroup();
          },
        },
      ],
    );
  };

  const handleRestoreGroup = () => {
    showAlert(
      t('groups.ownership.restoreConfirmTitle'),
      t('groups.ownership.restoreConfirmBody'),
      [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('groups.ownership.restoreTitle'),
          onPress: async () => {
            setRestoringGroup(true);
            try {
              await groupsApi.restoreGroup(groupId);
              showAlert(
                t('groups.ownership.restoreSuccessTitle'),
                t('groups.ownership.restoreSuccessBody'),
              );
              loadGroupData(false);
            } catch (err: any) {
              showAlert(t('common.error'), getUserErrorMessage(err, t('common.error')));
            } finally {
              setRestoringGroup(false);
            }
          },
        },
      ],
    );
  };

  const groupRoleLabels = useGroupRoleLabels();

  const roleLabel = (role?: string) => getGroupRoleDisplayName(role, groupRoleLabels, language);

  const openForumAction = () => {
    if (onOpenForum) {
      onOpenForum(groupId);
    } else {
      setShowForumModal(true);
    }
  };

  if (isLoading) {
    return (
      <SafeAreaView style={styles.safeArea} edges={['left', 'right']}>
        <ProfileHeroBackdrop variant="azureMesh" height={136 + insets.top} />
        <View style={[styles.topBar, { paddingTop: insets.top + 6, height: insets.top + 54 }]}>
          <TouchableOpacity style={styles.heroIconBtn} onPress={onBack}>
            <Icon name="back" size={21} color={colors.textOnAccent} />
          </TouchableOpacity>
        </View>
        <View style={styles.centerContainer}>
          <ActivityIndicator size="large" color={colors.accentPrimary} />
          <Text style={styles.loadingText}>Memuat info grup...</Text>
        </View>
      </SafeAreaView>
    );
  }

  const showPaidManageRow = Boolean(isCreator && isMainGroup && paidInfo !== null);
  const showInviteManageRow = Boolean(isAdmin && isMainGroup && group && !group.is_public);
  const showRequestsManageRow = Boolean(
    isAdmin && isMainGroup && group && (!group.is_public || group.require_approval),
  );
  const showManagementSection = Boolean(isAdmin && isMainGroup && group);
  const showInitialLoadError = !group && Boolean(errorMessage);
  const topIconColor = isHeroScrolled || showInitialLoadError ? colors.textPrimary : colors.textOnAccent;

  return (
    <SafeAreaView style={styles.safeArea} edges={['left', 'right']}>
      {/* Top Bar kaca terang di atas Hero Banner; otomatis beralih ke surface solid saat di-scroll */}
      <View
        pointerEvents="box-none"
        style={[styles.topBar, { paddingTop: insets.top + 6, height: insets.top + 54 }]}
      >
        <TouchableOpacity
          style={[styles.heroIconBtn, (isHeroScrolled || showInitialLoadError) && styles.heroBtnScrolled]}
          onPress={onBack}
          hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
          accessibilityRole="button"
          accessibilityLabel="Kembali"
        >
          <Icon name="back" size={21} color={topIconColor} />
        </TouchableOpacity>
        <View style={styles.topBarSpacer} />
        {canEditInfo && !showInitialLoadError ? (
          <TouchableOpacity
            style={[styles.heroEditPill, isHeroScrolled && styles.heroBtnScrolled]}
            onPress={() => setShowEditModal(true)}
            activeOpacity={0.75}
            hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
            accessibilityRole="button"
            accessibilityLabel="Edit Info Grup"
          >
            <Icon name="edit" size={15} color={topIconColor} />
            <Text style={[styles.heroEditText, isHeroScrolled && styles.heroEditTextScrolled]}>Edit</Text>
          </TouchableOpacity>
        ) : null}
      </View>

      {showInitialLoadError ? (
        <View style={[styles.offlineStateWrap, { paddingTop: insets.top + 72 }]}>
          <View style={styles.offlineIconCircle}>
            <Icon name="alert" size={28} color={colors.colorError} />
          </View>
          <Text style={styles.offlineStateTitle}>{t('common.error')}</Text>
          <Text style={styles.offlineStateMessage}>{errorMessage}</Text>
          <TouchableOpacity
            style={styles.offlineRetryBtn}
            activeOpacity={0.8}
            onPress={() => {
              void loadGroupData(true);
            }}
            accessibilityRole="button"
            accessibilityLabel={t('common.retry')}
          >
            <Text style={styles.offlineRetryText}>{t('common.retry')}</Text>
          </TouchableOpacity>
        </View>
      ) : (
      <ScrollView
        style={styles.contentScroll}
        contentContainerStyle={[
          styles.heroScrollContent,
          {
            paddingTop: insets.top + 82,
            paddingBottom: Math.max(insets.bottom + 28, 36),
          },
        ]}
        onScroll={(e) => {
          const next = e.nativeEvent.contentOffset.y >= 92;
          if (next !== isHeroScrolled) setIsHeroScrolled(next);
        }}
        scrollEventThrottle={32}
        showsVerticalScrollIndicator={false}
      >
        {/* Hero Azure Mesh potongan tegas tepat di tengah avatar grup (siap custom bannerSource) */}
        <ProfileHeroBackdrop variant="azureMesh" height={136 + insets.top} />

        {errorMessage ? (
          <View style={styles.errorBanner}>
            <Text style={styles.errorBannerText}>{errorMessage}</Text>
            <TouchableOpacity
              style={styles.errorBannerRetry}
              activeOpacity={0.75}
              onPress={() => {
                void loadGroupData(false);
              }}
              accessibilityRole="button"
            >
              <Text style={styles.errorBannerRetryText}>{t('common.retry')}</Text>
            </TouchableOpacity>
          </View>
        ) : null}

        {/* Hero Header */}
        <View style={styles.heroSection}>
          <TouchableOpacity
            style={styles.avatarHalo}
            activeOpacity={0.8}
            disabled={isUpdatingAvatar || (!canEditInfo && !isRemoteGroupPhotoUrl(group?.avatar_url))}
            onPress={handleHeroAvatarPress}
            accessibilityRole="button"
            accessibilityLabel={t('groups.avatar.sheetTitle')}
          >
            <View style={styles.heroAvatarBtn}>
              <Avatar
                name={group?.title || 'Grup'}
                avatarUrl={group?.avatar_url}
                size={92}
                isGroup={true}
              />
              {isUpdatingAvatar ? (
                <View style={styles.heroAvatarLoadingOverlay}>
                  <ActivityIndicator size="small" color={colors.textOnAccent} />
                </View>
              ) : null}
              {canEditInfo ? (
                <View style={styles.heroAvatarCameraBadge}>
                  <Icon name="camera" size={14} color={colors.textOnAccent} />
                </View>
              ) : null}
            </View>
          </TouchableOpacity>

          <Text style={styles.heroTitle} numberOfLines={2}>
            {group?.title || 'Grup'}
          </Text>

          <View style={styles.heroMetaRow}>
            <View style={styles.heroMetaPill}>
              <Text style={styles.heroMetaText}>
                {group?.is_public ? 'Grup Publik' : 'Grup Privat'} · {members.length} anggota
              </Text>
            </View>
            {isPaidActive && activePrice > 0 ? (
              <View style={styles.heroStarPill}>
                <Icon name="star" size={12} color={colors.colorWarningText} active />
                <Text style={styles.heroStarText}>{formatStars(activePrice)}</Text>
              </View>
            ) : null}
          </View>

          {group?.group_username ? (
            <Text style={styles.heroUsername}>@{group.group_username}</Text>
          ) : null}

          {group?.description ? (
            <CollapsibleText text={group.description} style={styles.heroDesc} />
          ) : null}

          {group?.created_at ? (
            <Text style={styles.heroDate}>Dibuat {formatDate(group.created_at)}</Text>
          ) : null}
        </View>

        {/* 4 Quick Action Tiles (Media hanya di tab bawah, tanpa duplikasi) */}
        <QuickActionBar style={styles.actionBar}>
          <QuickActionTile icon="forum" label="Forum" onPress={openForumAction} />
          {canShareGroup ? (
            <QuickActionTile icon="share" label="Bagikan" onPress={handleShareGroup} />
          ) : null}
          {isAdmin ? (
            <QuickActionTile icon="userPlus" label="Tambah" onPress={handleOpenAddModal} />
          ) : null}
          {group?.memory_enabled === true ? (
            <QuickActionTile
              icon="bulb"
              label="Memori"
              onPress={() => setShowMemoryArchive(true)}
            />
          ) : null}
        </QuickActionBar>

        {/* Banner Jadwal Hapus Grup (7 Hari Masa Pemulihan) */}
        {group && isGroupPendingDeletion(group.status) ? (
          <GroupedSection>
            <GroupedRow
              icon="alert"
              iconColor={colors.colorDanger}
              iconBg={colors.tintError10}
              title={t('groups.ownership.pendingBannerTitle')}
              subtitle={t('groups.ownership.pendingBannerBody', {
                date: formatOwnershipDate(group.purge_after, language === 'en' ? 'en' : 'id'),
              })}
              showChevron={false}
              isLast={!isCreator}
            />
            {isCreator ? (
              <GroupedRow
                icon="checkCircle"
                iconColor={colors.accentPrimary}
                title={t('groups.ownership.restoreTitle')}
                subtitle={t('groups.ownership.restoreSub', {
                  date: formatOwnershipDate(group.purge_after, language === 'en' ? 'en' : 'id'),
                })}
                disabled={restoringGroup}
                onPress={handleRestoreGroup}
                isLast
              />
            ) : null}
          </GroupedSection>
        ) : null}

        {/* Seksi PENGELOLAAN GRUP (Bento Sorotan + Inset Grouped) */}
        {showManagementSection ? (
          <>
            {showPaidManageRow || showRequestsManageRow ? (
              <View style={styles.bentoRow}>
                {showPaidManageRow ? (
                  <BentoHighlightCard
                    tone="amber"
                    icon="star"
                    label="Grup Berbayar"
                    value={isPaidActive && activePrice > 0 ? formatStars(activePrice) : 'Nonaktif'}
                    subtext="Kelola akses →"
                    compactRow={!showRequestsManageRow}
                    onPress={() => setShowPaidSheet(true)}
                  />
                ) : null}
                {showRequestsManageRow ? (
                  <BentoHighlightCard
                    tone="violet"
                    icon="users"
                    label="Permohonan"
                    value={pendingCount > 0 ? `${pendingCount} Menunggu` : '0 Menunggu'}
                    badge={pendingCount > 0 ? pendingCount : undefined}
                    subtext="Tinjau anggota →"
                    compactRow={!showPaidManageRow}
                    onPress={() => setShowJoinRequests(true)}
                  />
                ) : null}
              </View>
            ) : null}

            <GroupedSection title="PENGELOLAAN GRUP">
              <GroupedRow
                icon="settings"
                title="Pengaturan & Izin Grup"
                value={group?.require_approval ? 'Perlu Persetujuan' : 'Terbuka'}
                onPress={() => {
                  if (onOpenGroupSettings) {
                    onOpenGroupSettings(groupId);
                  } else {
                    setShowEditModal(true);
                  }
                }}
                isLast={!showInviteManageRow}
              />

              {showInviteManageRow ? (
                <GroupedRow
                  icon="link"
                  title="Tautan Undangan"
                  value={inviteLink ? 'Aktif' : 'Belum dibuat'}
                  valueColor={inviteLink ? colors.accentPrimary : colors.textSecondary}
                  onPress={() => setShowInviteSheet(true)}
                  isLast
                />
              ) : null}
            </GroupedSection>
          </>
        ) : null}

        {/* Tab Konten bergaya Telegram: Anggota | Media | Forum */}
        <View style={styles.tabBar}>
          {(
            [
              { key: 'members', label: t('groups.info.tabMembers', { count: members.length }) },
              { key: 'media', label: 'Media' },
              { key: 'forum', label: 'Forum' },
            ] as const
          ).map((t) => {
            const active = activeTab === t.key;
            return (
              <TouchableOpacity
                key={t.key}
                style={[styles.tabItem, active && styles.tabItemActive]}
                onPress={() => setActiveTab(t.key)}
                activeOpacity={0.75}
                accessibilityRole="tab"
                accessibilityState={{ selected: active }}
              >
                <Text style={[styles.tabLabel, active && styles.tabLabelActive]}>{t.label}</Text>
              </TouchableOpacity>
            );
          })}
        </View>

        {activeTab === 'members' ? (
          <View style={styles.tabContent}>
            {members.length > 5 ? (
              <View style={styles.memberSearchWrap}>
                <Icon name="search" size={16} color={colors.textMuted} />
                <TextInput
                  style={styles.memberSearchInput}
                  placeholder="Cari anggota..."
                  placeholderTextColor={colors.textMuted}
                  value={memberFilter}
                  onChangeText={setMemberFilter}
                  autoCapitalize="none"
                />
                {memberFilter ? (
                  <TouchableOpacity onPress={() => setMemberFilter('')}>
                    <Icon name="close" size={16} color={colors.textMuted} />
                  </TouchableOpacity>
                ) : null}
              </View>
            ) : null}

            <View style={styles.memberCard}>
              {filteredMembers.map((item, idx) => {
                const isSelf = item.user_id === currentUser?.id;
                const isLast = idx === filteredMembers.length - 1;
                const canManageThisUser =
                  !isSelf && (isCreator || (isAdmin && item.role === 'member'));

                return (
                  <View key={item.user_id}>
                    <TouchableOpacity
                      style={styles.memberRow}
                      onPress={() => handleMemberPress(item)}
                      disabled={isSelf}
                      activeOpacity={isSelf ? 1 : 0.7}
                    >
                      <TouchableOpacity
                        onPress={() =>
                          onOpenUserProfile && item.user_id
                            ? onOpenUserProfile(item.user_id)
                            : undefined
                        }
                        activeOpacity={0.7}
                      >
                        <Avatar
                          name={item.display_name || item.username}
                          avatarUrl={item.avatar_url}
                          size={44}
                        />
                      </TouchableOpacity>

                      <View style={styles.memberInfo}>
                        <View style={styles.memberNameRow}>
                          <Text style={styles.memberDisplayName} numberOfLines={1}>
                            {item.display_name || item.username}
                          </Text>
                          {item.is_verified ? (
                            <VerifiedBadge size={14} style={{ marginLeft: 4 }} />
                          ) : null}
                          {isSelf ? <Text style={styles.meTag}> (Anda)</Text> : null}
                        </View>
                        <Text style={styles.memberUsername} numberOfLines={1}>
                          @{item.username}
                        </Text>
                        {isMemberCurrentlyMuted(item.muted_until, item.is_muted_permanent) ? (
                          <View style={{ flexDirection: 'row', alignItems: 'center', marginTop: 2, gap: 4 }}>
                            <Icon name="mute" size={12} color={colors.colorWarningText} />
                            <Text style={{ fontSize: 11, color: colors.colorWarningText, fontWeight: '600' }} numberOfLines={1}>
                              {t('groups.info.mutedBadge', {
                                remaining: formatMuteRemaining(item.muted_until, item.is_muted_permanent, Date.now(), language),
                              })}
                            </Text>
                          </View>
                        ) : null}
                      </View>

                      <View style={styles.memberMetaRow}>
                        {item.role && item.role !== 'member' ? (
                          <View
                            style={[
                              styles.rolePill,
                              item.role === 'creator' ? styles.creatorPill : styles.adminPill,
                            ]}
                          >
                            <Text
                              style={
                                item.role === 'creator' ? styles.creatorPillText : styles.adminPillText
                              }
                            >
                              {roleLabel(item.role)}
                            </Text>
                          </View>
                        ) : null}
                        {canManageThisUser ? (
                          <Icon name="forward" size={15} color={colors.textMuted} />
                        ) : null}
                      </View>
                    </TouchableOpacity>
                    {!isLast ? <View style={styles.memberDivider} /> : null}
                  </View>
                );
              })}

              {filteredMembers.length === 0 ? (
                <View style={styles.emptyTabBox}>
                  <Text style={styles.emptyTabText}>{t('groups.info.membersNotFound')}</Text>
                </View>
              ) : null}
            </View>
          </View>
        ) : null}

        {activeTab === 'media' ? (
          <GroupedSection style={styles.tabGroupedSection}>
            <GroupedRow
              icon="image"
              title="Galeri Media, Foto & Berkas"
              subtitle="Lihat semua gambar, video, dan dokumen yang dibagikan di grup ini."
              onPress={() => setShowMediaGallery(true)}
              isLast
            />
          </GroupedSection>
        ) : null}

        {activeTab === 'forum' ? (
          <GroupedSection style={styles.tabGroupedSection}>
            <GroupedRow
              icon="forum"
              title="Buka Daftar Topik Forum"
              subtitle="Diskusi terstruktur berdasarkan topik di dalam grup."
              onPress={openForumAction}
              isLast={group?.memory_enabled !== true}
            />
            {group?.memory_enabled === true ? (
              <GroupedRow
                icon="bulb"
                iconColor={colors.colorPurple}
                iconBg={colors.tintPurple10}
                title="Arsip Memori Grup"
                subtitle="Ringkasan dan keputusan penting dari topik forum."
                onPress={() => setShowMemoryArchive(true)}
                isLast
              />
            ) : null}
          </GroupedSection>
        ) : null}

        {/* Aksi destruktif lembut di paling bawah */}
        {!(isCreator && !group?.parent_id && isGroupPendingDeletion(group?.status)) ? (
          <GroupedSection>
            <GroupedRow
              icon="exit"
              title="Keluar dari Grup"
              destructive
              showChevron={false}
              onPress={handleLeaveGroup}
              isLast
            />
          </GroupedSection>
        ) : null}
      </ScrollView>
      )}

      {group && currentUser?.id ? (
        <>
          <TransferOwnershipModal
            visible={showTransferModal}
            groupId={groupId}
            currentUserId={currentUser.id}
            members={members}
            isPaid={Boolean(paidInfo?.paid?.enabled || group.is_paid)}
            onClose={() => {
              setShowTransferModal(false);
              setLeaveAfterTransfer(false);
            }}
            onTransferred={(target) => {
              const shouldPromptLeave = leaveAfterTransfer;
              setShowTransferModal(false);
              setLeaveAfterTransfer(false);
              loadGroupData(false);
              if (shouldPromptLeave) {
                showAlert(
                  t('groups.ownership.transferAndLeaveTitle'),
                  t('groups.ownership.transferAndLeaveBody'),
                  [
                    { text: t('groups.ownership.stayBtn'), style: 'cancel' },
                    {
                      text: t('groups.ownership.leaveNowBtn'),
                      style: 'destructive',
                      onPress: () => {
                        void executeLeaveGroup();
                      },
                    },
                  ],
                );
              } else {
                showAlert(
                  t('groups.ownership.transferSuccessTitle'),
                  t('groups.ownership.transferSuccessBody', {
                    name: target.display_name || `@${target.username}`,
                  }),
                );
              }
            }}
          />
          <DeleteGroupModal
            visible={showDeleteModal}
            groupId={groupId}
            groupTitle={group.title}
            isPaid={Boolean(paidInfo?.paid?.enabled || group.is_paid)}
            onClose={() => setShowDeleteModal(false)}
            onDeleted={(res) => {
              setShowDeleteModal(false);
              showAlert(
                t('groups.ownership.deleteSuccessTitle'),
                t('groups.ownership.deleteSuccessBody', {
                  date: formatOwnershipDate(res.purge_after, language === 'en' ? 'en' : 'id'),
                }),
              );
              loadGroupData(false);
            }}
          />
        </>
      ) : null}

      {/* Bottom Sheet: Grup Berbayar (Flush Bottom) */}
      <Modal
        visible={showPaidSheet}
        transparent
        statusBarTranslucent
        animationType="slide"
        onRequestClose={() => setShowPaidSheet(false)}
      >
        <KeyboardAvoidingView
          style={styles.sheetOverlay}
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowPaidSheet(false)} />
          <View style={[styles.sheetCard, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
            <View style={styles.sheetHandle} />
            <View style={styles.sheetHeader}>
              <Text style={styles.sheetTitle}>Pengaturan Grup Berbayar</Text>
              <TouchableOpacity
                onPress={() => setShowPaidSheet(false)}
                style={styles.sheetCloseBtn}
                accessibilityLabel="Tutup"
              >
                <Icon name="close" size={20} color={colors.textSecondary} />
              </TouchableOpacity>
            </View>
            <ScrollView
              style={styles.sheetScroll}
              showsVerticalScrollIndicator={false}
              keyboardShouldPersistTaps="handled"
            >
              {group ? (
                <PaidGroupSection
                  groupId={groupId}
                  isPublic={group.is_public}
                  requireApproval={Boolean(group.require_approval)}
                  onLinkReset={() => {
                    setInviteRefreshKey((k) => k + 1);
                    loadGroupData(false);
                  }}
                />
              ) : null}
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Bottom Sheet: Tautan Undangan (Flush Bottom) */}
      <Modal
        visible={showInviteSheet}
        transparent
        statusBarTranslucent
        animationType="slide"
        onRequestClose={() => setShowInviteSheet(false)}
      >
        <KeyboardAvoidingView
          style={styles.sheetOverlay}
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowInviteSheet(false)} />
          <View style={[styles.sheetCard, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
            <View style={styles.sheetHandle} />
            <View style={styles.sheetHeader}>
              <Text style={styles.sheetTitle}>Tautan Undangan</Text>
              <TouchableOpacity
                onPress={() => setShowInviteSheet(false)}
                style={styles.sheetCloseBtn}
                accessibilityLabel="Tutup"
              >
                <Icon name="close" size={20} color={colors.textSecondary} />
              </TouchableOpacity>
            </View>
            <ScrollView
              style={styles.sheetScroll}
              showsVerticalScrollIndicator={false}
              keyboardShouldPersistTaps="handled"
            >
              {group ? (
                <InviteLinkSection
                  groupId={groupId}
                  groupTitle={group.title}
                  onMembersChanged={reloadMembers}
                  refreshKey={inviteRefreshKey}
                />
              ) : null}
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Forum Topics Drawer */}
      {showForumModal && group ? (
        <SubGroupListModal
          memoryEnabled={group.memory_enabled === true}
          visible={showForumModal}
          parentGroupId={groupId}
          parentGroupTitle={group.title}
          currentUserRole={group.my_role}
          currentUserId={currentUser?.id || ''}
          onClose={() => setShowForumModal(false)}
          onEnterSubGroup={(subConv) => {
            setShowForumModal(false);
            if (onEnterSubGroup) {
              onEnterSubGroup(subConv);
            } else {
              onBack();
            }
          }}
        />
      ) : null}

      {showMemoryArchive && group?.id === groupId ? (
        <MemoryArchiveModal
          visible={showMemoryArchive}
          groupId={groupId}
          groupTitle={group.title}
          currentUserRole={group.my_role}
          initialDraftId={openMemoryDraftId}
          initialDraftForumId={memoryForumId}
          onClose={() => {
            setShowMemoryArchive(false);
            onMemoryIntentConsumed?.();
          }}
        />
      ) : null}

      {/* Modal: Tambah Anggota */}
      <Modal
        visible={isAddModalOpen}
        animationType="slide"
        transparent={false}
        onRequestClose={() => setIsAddModalOpen(false)}
      >
        <SafeAreaView style={styles.modalSafeArea}>
          <View style={styles.modalHeader}>
            <TouchableOpacity style={styles.iconBtn} onPress={() => setIsAddModalOpen(false)}>
              <Icon name="back" size={24} color={colors.textPrimary} />
            </TouchableOpacity>
            <View style={styles.modalHeaderTitleWrap}>
              <Text style={styles.modalHeaderTitle}>Tambah Anggota</Text>
              <Text style={styles.modalHeaderSub}>
                {selectedUserIds.length > 0
                  ? `${selectedUserIds.length} kontak dipilih`
                  : 'Pilih kontak untuk ditambahkan'}
              </Text>
            </View>
            <TouchableOpacity
              style={[
                styles.confirmAddButton,
                (selectedUserIds.length === 0 || isAddingMembers) && styles.confirmAddDisabled,
              ]}
              onPress={handleConfirmAddMembers}
              disabled={selectedUserIds.length === 0 || isAddingMembers}
            >
              {isAddingMembers ? (
                <ActivityIndicator size="small" color={colors.textOnAccent} />
              ) : (
                <Text style={styles.confirmAddText}>Tambah</Text>
              )}
            </TouchableOpacity>
          </View>

          <View style={styles.modalSearchContainer}>
            <View style={styles.searchBar}>
              <Icon name="search" size={18} color={colors.textMuted} />
              <TextInput
                style={styles.searchInput}
                placeholder="Cari kontak..."
                placeholderTextColor={colors.textMuted}
                value={contactSearchQuery}
                onChangeText={handleSearchContacts}
                autoCapitalize="none"
              />
              {isSearchingContacts ? (
                <ActivityIndicator size="small" color={colors.accentPrimary} />
              ) : null}
            </View>
          </View>

          <FlatList
            data={availableContacts}
            keyExtractor={(item) => item.id}
            contentContainerStyle={styles.modalContactList}
            renderItem={({ item }) => {
              const isSelected = selectedUserIds.includes(item.id);
              return (
                <TouchableOpacity
                  style={[styles.modalContactItem, isSelected && styles.modalContactItemSelected]}
                  onPress={() => handleToggleSelectUser(item.id)}
                  activeOpacity={0.7}
                >
                  <Avatar
                    name={item.display_name || item.username}
                    avatarUrl={item.avatar_url}
                    size={44}
                  />
                  <View style={styles.contactInfo}>
                    <Text style={styles.contactDisplayName} numberOfLines={1}>
                      {item.display_name || item.username}
                    </Text>
                    <Text style={styles.contactUsername} numberOfLines={1}>
                      @{item.username}
                    </Text>
                  </View>
                  <View style={[styles.checkbox, isSelected && styles.checkboxSelected]}>
                    {isSelected ? <Icon name="check" size={14} color={colors.textOnAccent} /> : null}
                  </View>
                </TouchableOpacity>
              );
            }}
            ListEmptyComponent={
              !isSearchingContacts ? (
                <View style={styles.emptyContacts}>
                  <Text style={styles.emptyContactsText}>
                    Tidak ada kontak baru yang dapat ditambahkan.
                  </Text>
                </View>
              ) : null
            }
          />
        </SafeAreaView>
      </Modal>

      {/* Action Sheet Flush Bottom: Manajemen Anggota */}
      <Modal
        visible={Boolean(selectedMember)}
        animationType="slide"
        transparent
        statusBarTranslucent
        onRequestClose={() => setSelectedMember(null)}
      >
        <View style={styles.sheetOverlay}>
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setSelectedMember(null)} />
          <View style={[styles.sheetCard, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
            <View style={styles.sheetHandle} />
            <View style={styles.memberSheetHeader}>
              <Text style={styles.sheetTitle} numberOfLines={1}>
                {selectedMember?.display_name || selectedMember?.username}
              </Text>
              <Text style={styles.memberSheetSub}>
                Peran saat ini: {roleLabel(selectedMember?.role)}
              </Text>
            </View>

            <View style={styles.memberSheetList}>
              {onOpenUserProfile && selectedMember?.user_id ? (
                <GroupedRow
                  icon="user"
                  title="Lihat Profil"
                  onPress={() => {
                    const uid = selectedMember.user_id;
                    setSelectedMember(null);
                    onOpenUserProfile(uid);
                  }}
                />
              ) : null}

              {isCreator && selectedMember?.role === 'member' ? (
                <GroupedRow
                  icon="shield"
                  title={t('groups.info.makeAdmin')}
                  onPress={() => handleChangeRole('admin')}
                  disabled={isActionLoading}
                />
              ) : null}

              {isCreator && selectedMember?.role === 'admin' ? (
                <GroupedRow
                  icon="userMinus"
                  title={t('groups.info.removeAdmin')}
                  onPress={() => handleChangeRole('member')}
                  disabled={isActionLoading}
                />
              ) : null}

              {selectedMember && (isCreator || (isAdmin && selectedMember.role === 'member')) ? (
                isMemberCurrentlyMuted(selectedMember.muted_until, selectedMember.is_muted_permanent) ? (
                  <GroupedRow
                    icon="volume"
                    iconColor={colors.accentPrimary}
                    iconBg={colors.tintAccent10}
                    title={t('groups.info.unmuteMember')}
                    subtitle={t('groups.info.unmuteSub', {
                      remaining: formatMuteRemaining(selectedMember.muted_until, selectedMember.is_muted_permanent, Date.now(), language),
                    })}
                    onPress={() => handleUnmuteMember(selectedMember)}
                    disabled={isActionLoading}
                  />
                ) : (
                  <GroupedRow
                    icon="mute"
                    iconColor={colors.colorWarning}
                    iconBg={colors.tintWarning10}
                    title={t('groups.info.muteMember')}
                    subtitle={t('groups.info.muteMemberSub')}
                    onPress={() => {
                      const target = selectedMember;
                      setSelectedMember(null);
                      setMuteDuration('1h');
                      setMuteReason('');
                      setMuteTarget(target);
                    }}
                    disabled={isActionLoading}
                  />
                )
              ) : null}

              <GroupedRow
                icon="ban"
                title={t('groups.info.kickMember')}
                destructive
                showChevron={false}
                onPress={handleKickMember}
                disabled={isActionLoading}
                isLast
              />
            </View>

            <TouchableOpacity
              style={styles.sheetCancelBtn}
              onPress={() => setSelectedMember(null)}
              activeOpacity={0.75}
            >
              <Text style={styles.sheetCancelText}>{t('common.cancel')}</Text>
            </TouchableOpacity>
          </View>
        </View>
      </Modal>

      {/* Bottom Sheet Flush Bottom: Bisukan Anggota */}
      <Modal
        visible={Boolean(muteTarget)}
        animationType="slide"
        transparent
        statusBarTranslucent
        onRequestClose={() => !isMuting && setMuteTarget(null)}
      >
        <KeyboardAvoidingView
          style={styles.sheetOverlay}
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => !isMuting && setMuteTarget(null)} />
          <View style={[styles.sheetCard, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
            <View style={styles.sheetHandle} />
            <View style={styles.sheetHeader}>
              <Text style={styles.sheetTitle} numberOfLines={1}>
                {t('groups.info.muteSheetTitle', { name: muteTarget?.display_name || muteTarget?.username || '' })}
              </Text>
              <TouchableOpacity
                onPress={() => !isMuting && setMuteTarget(null)}
                style={styles.sheetCloseBtn}
                accessibilityLabel={t('common.close')}
              >
                <Icon name="close" size={20} color={colors.textSecondary} />
              </TouchableOpacity>
            </View>
            <ScrollView
              style={styles.sheetScroll}
              showsVerticalScrollIndicator={false}
              keyboardShouldPersistTaps="handled"
            >
              {muteDurationOptions.map((opt, idx) => {
                const selected = muteDuration === opt.code;
                return (
                  <GroupedRow
                    key={opt.code}
                    icon="clock"
                    iconColor={selected ? colors.colorWarning : colors.textSecondary}
                    title={opt.label}
                    subtitle={opt.subtitle}
                    showChevron={false}
                    isLast={idx === muteDurationOptions.length - 1}
                    rightElement={
                      selected ? <Icon name="check" size={18} color={colors.accentPrimary} /> : null
                    }
                    onPress={() => setMuteDuration(opt.code)}
                  />
                );
              })}
              <View style={{ paddingHorizontal: spacing.md, paddingTop: spacing.md }}>
                <Text style={{ fontSize: 12, fontWeight: '600', color: colors.textSecondary, marginBottom: 6 }}>
                  {t('groups.info.muteReasonLabel')}
                </Text>
                <TextInput
                  value={muteReason}
                  onChangeText={setMuteReason}
                  placeholder={t('groups.info.muteReasonPlaceholder')}
                  placeholderTextColor={colors.textMuted}
                  maxLength={200}
                  style={{
                    backgroundColor: colors.bgSurface,
                    borderWidth: 1,
                    borderColor: colors.borderSubtle,
                    borderRadius: radius.md,
                    paddingHorizontal: spacing.md,
                    paddingVertical: spacing.sm,
                    color: colors.textPrimary,
                    fontSize: 14,
                  }}
                />
                <TouchableOpacity
                  onPress={handleConfirmMute}
                  disabled={isMuting}
                  activeOpacity={0.8}
                  style={{
                    marginTop: spacing.md,
                    backgroundColor: colors.colorError,
                    borderRadius: radius.md,
                    paddingVertical: 13,
                    alignItems: 'center',
                    justifyContent: 'center',
                  }}
                >
                  {isMuting ? (
                    <ActivityIndicator size="small" color={colors.textOnAccent} />
                  ) : (
                    <Text style={{ color: colors.textOnAccent, fontSize: 15, fontWeight: '700' }}>
                      {t('groups.info.muteSubmit')}
                    </Text>
                  )}
                </TouchableOpacity>
              </View>
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Edit Info Grup */}
      {group ? (
        <EditGroupInfoModal
          visible={showEditModal}
          group={group}
          onClose={() => setShowEditModal(false)}
          onSaved={() => {
            void loadGroupData(false);
            void refreshConversations(true);
          }}
        />
      ) : null}

      <GroupAvatarPickerSheet
        visible={showAvatarSheet}
        hasPhoto={isRemoteGroupPhotoUrl(group?.avatar_url)}
        hasAnyAvatar={hasGroupAvatar(group?.avatar_url)}
        canEdit={canEditInfo}
        busy={isUpdatingAvatar}
        onClose={() => setShowAvatarSheet(false)}
        onViewPhoto={() => {
          setShowAvatarSheet(false);
          setShowAvatarPreview(true);
        }}
        onPickedUri={(uri) => {
          void handleDirectAvatarPicked(uri);
        }}
        onRemovePhoto={handleDirectAvatarRemove}
      />

      <MediaViewerModal
        visible={showAvatarPreview && isRemoteGroupPhotoUrl(group?.avatar_url)}
        mediaUrl={isRemoteGroupPhotoUrl(group?.avatar_url) ? (group?.avatar_url || null) : null}
        mediaType="image"
        senderName={group?.title || 'Grup'}
        onClose={() => setShowAvatarPreview(false)}
      />

      {/* Permohonan Bergabung (Publik & Privat) */}
      {group ? (
        <JoinRequestsModal
          visible={showJoinRequests}
          subGroupId={groupId}
          subGroupTitle={group.title}
          onClose={() => setShowJoinRequests(false)}
          onRequestActioned={reloadMembers}
        />
      ) : null}

      {/* Galeri Media Grup */}
      <ChatMediaGalleryModal
        visible={showMediaGallery}
        roomId={groupId}
        userId={currentUser?.id || ''}
        roomTitle={group?.title || 'Grup'}
        onClose={() => setShowMediaGallery(false)}
      />
    </SafeAreaView>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  const typography = makeTypography(colors);
  return StyleSheet.create({
    safeArea: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    topBar: {
      position: 'absolute',
      top: 0,
      left: 0,
      right: 0,
      height: 54,
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      backgroundColor: 'transparent',
      zIndex: 20,
    },
    topBarSpacer: {
      flex: 1,
    },
    heroIconBtn: {
      width: 38,
      height: 38,
      borderRadius: 19,
      backgroundColor: colors.heroGlassBtnBg,
      borderWidth: 1,
      borderColor: colors.heroGlassBtnBorder,
      alignItems: 'center',
      justifyContent: 'center',
    },
    heroEditPill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      height: 36,
      paddingHorizontal: 14,
      borderRadius: 18,
      backgroundColor: colors.heroGlassBtnBg,
      borderWidth: 1,
      borderColor: colors.heroGlassBtnBorder,
    },
    heroBtnScrolled: {
      backgroundColor: colors.bgSurface,
      borderColor: colors.cardBorderSoft,
    },
    heroEditText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    heroEditTextScrolled: {
      color: colors.textPrimary,
    },
    iconBtn: {
      width: 44,
      height: 44,
      borderRadius: 22,
      alignItems: 'center',
      justifyContent: 'center',
    },
    centerContainer: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
    },
    loadingText: {
      ...typography.bodySecondary,
      color: colors.textMuted,
      marginTop: spacing.sm,
    },
    errorBanner: {
      marginHorizontal: spacing.lg,
      marginBottom: spacing.sm,
      borderRadius: 14,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.colorError,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm,
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      gap: spacing.sm,
      elevation: 0,
    },
    errorBannerText: {
      flex: 1,
      fontSize: 13,
      fontWeight: '600',
      color: colors.colorErrorText,
    },
    errorBannerRetry: {
      paddingHorizontal: spacing.sm + 2,
      paddingVertical: spacing.xs,
      borderRadius: radius.full,
      backgroundColor: colors.tintError10,
    },
    errorBannerRetryText: {
      fontSize: 12,
      fontWeight: '700',
      color: colors.colorErrorText,
    },
    offlineStateWrap: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.xxl,
      gap: spacing.sm,
    },
    offlineIconCircle: {
      width: 56,
      height: 56,
      borderRadius: 28,
      backgroundColor: colors.tintError10,
      alignItems: 'center',
      justifyContent: 'center',
      marginBottom: spacing.xs,
    },
    offlineStateTitle: {
      ...typography.h3,
      color: colors.textPrimary,
      textAlign: 'center',
    },
    offlineStateMessage: {
      ...typography.bodySecondary,
      color: colors.textSecondary,
      textAlign: 'center',
      lineHeight: 20,
      marginBottom: spacing.sm,
    },
    offlineRetryBtn: {
      paddingHorizontal: spacing.xl,
      paddingVertical: spacing.sm + 2,
      borderRadius: radius.full,
      backgroundColor: colors.accentFill,
    },
    offlineRetryText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    contentScroll: {
      flex: 1,
    },
    heroScrollContent: {
      position: 'relative',
    },
    heroSection: {
      alignItems: 'center',
      paddingHorizontal: spacing.xl,
      paddingTop: spacing.xs,
      paddingBottom: spacing.md,
    },
    avatarHalo: {
      padding: 4,
      borderRadius: 56,
      backgroundColor: colors.bgSurface,
      borderWidth: 1.5,
      borderColor: isDark ? 'rgba(48, 175, 255, 0.35)' : 'rgba(48, 175, 255, 0.25)',
      marginBottom: 10,
      elevation: 2,
    },
    heroAvatarBtn: {
      position: 'relative',
    },
    heroAvatarLoadingOverlay: {
      position: 'absolute',
      top: 0,
      left: 0,
      right: 0,
      bottom: 0,
      borderRadius: 46,
      backgroundColor: colors.bgOverlay,
      alignItems: 'center',
      justifyContent: 'center',
    },
    heroAvatarCameraBadge: {
      position: 'absolute',
      right: 0,
      bottom: 0,
      width: 28,
      height: 28,
      borderRadius: 14,
      backgroundColor: colors.accentPrimary,
      borderWidth: 2,
      borderColor: colors.bgSurface,
      alignItems: 'center',
      justifyContent: 'center',
    },
    heroTitle: {
      fontSize: 22,
      fontWeight: '700',
      color: colors.textPrimary,
      textAlign: 'center',
      letterSpacing: -0.3,
    },
    heroMetaRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'center',
      flexWrap: 'wrap',
      gap: 8,
      marginTop: 8,
    },
    heroMetaPill: {
      paddingHorizontal: 11,
      paddingVertical: 4,
      borderRadius: 999,
      backgroundColor: colors.glassPillBg,
      borderWidth: 1,
      borderColor: colors.glassBorder,
    },
    heroMetaText: {
      fontSize: 12.5,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    heroStarPill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
      paddingHorizontal: 10,
      paddingVertical: 4,
      borderRadius: radius.full,
      backgroundColor: colors.bentoAmberBg,
      borderWidth: 1,
      borderColor: colors.bentoAmberBorder,
    },
    heroStarText: {
      fontSize: 12,
      fontWeight: '700',
      color: colors.colorWarningText,
    },
    heroUsername: {
      fontSize: 13.5,
      fontWeight: '600',
      color: colors.accentPrimary,
      marginTop: 6,
    },
    heroDesc: {
      fontSize: 14,
      lineHeight: 20,
      color: colors.textSecondary,
      textAlign: 'center',
      marginTop: 10,
    },
    heroDate: {
      fontSize: 12,
      color: colors.textMuted,
      marginTop: 6,
    },
    actionBar: {
      marginBottom: spacing.xs,
    },
    bentoRow: {
      flexDirection: 'row',
      paddingHorizontal: spacing.lg,
      gap: 10,
      marginTop: spacing.lg,
    },
    tabBar: {
      flexDirection: 'row',
      marginTop: spacing.xl,
      marginHorizontal: spacing.lg,
      padding: 4,
      borderRadius: 16,
      backgroundColor: colors.bgInput,
      borderWidth: 1,
      borderColor: colors.glassBorder,
      gap: 4,
    },
    tabItem: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
      paddingVertical: 9,
      borderRadius: 12,
    },
    tabItemActive: {
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.cardBorderSoft,
      elevation: 0,
    },
    tabLabel: {
      fontSize: 13.5,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    tabLabelActive: {
      color: colors.textPrimary,
      fontWeight: '700',
    },
    tabContent: {
      paddingHorizontal: spacing.lg,
      paddingTop: spacing.md,
    },
    tabGroupedSection: {
      marginTop: spacing.md,
    },
    memberSearchWrap: {
      flexDirection: 'row',
      alignItems: 'center',
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.cardBorderSoft,
      borderRadius: 14,
      paddingHorizontal: 12,
      height: 42,
      gap: 8,
      marginBottom: spacing.sm,
    },
    memberSearchInput: {
      flex: 1,
      fontSize: 14,
      color: colors.textPrimary,
      paddingVertical: 0,
    },
    memberCard: {
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.cardBorderSoft,
      borderRadius: 18,
      overflow: 'hidden',
      elevation: 0,
    },
    memberRow: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      paddingVertical: 11,
      gap: 12,
    },
    memberInfo: {
      flex: 1,
      minWidth: 0,
    },
    memberNameRow: {
      flexDirection: 'row',
      alignItems: 'center',
    },
    memberDisplayName: {
      fontSize: 15,
      fontWeight: '600',
      color: colors.textPrimary,
      flexShrink: 1,
    },
    meTag: {
      fontSize: 12.5,
      color: colors.textMuted,
    },
    memberUsername: {
      fontSize: 12.5,
      color: colors.textSecondary,
      marginTop: 1,
    },
    memberMetaRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
    },
    rolePill: {
      paddingHorizontal: 9,
      paddingVertical: 3,
      borderRadius: radius.full,
    },
    creatorPill: {
      backgroundColor: colors.tintAccent20,
    },
    creatorPillText: {
      fontSize: 11.5,
      fontWeight: '700',
      color: colors.colorInfoText,
    },
    adminPill: {
      backgroundColor: colors.tintPurple10,
    },
    adminPillText: {
      fontSize: 11.5,
      fontWeight: '700',
      color: colors.colorPurple,
    },
    memberDivider: {
      height: StyleSheet.hairlineWidth,
      backgroundColor: colors.borderSubtle,
      marginLeft: 70,
    },
    emptyTabBox: {
      paddingVertical: spacing.xl,
      alignItems: 'center',
    },
    emptyTabText: {
      fontSize: 13.5,
      color: colors.textMuted,
    },
    sheetOverlay: {
      flex: 1,
      backgroundColor: colors.bgOverlay,
      justifyContent: 'flex-end',
    },
    sheetCard: {
      backgroundColor: colors.bgElevated,
      borderTopLeftRadius: 24,
      borderTopRightRadius: 24,
      paddingTop: 10,
      maxHeight: '85%',
    },
    sheetHandle: {
      width: 40,
      height: 4,
      borderRadius: 2,
      backgroundColor: colors.borderStrong,
      alignSelf: 'center',
      marginBottom: 12,
    },
    sheetHeader: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: spacing.lg,
      paddingBottom: 12,
    },
    sheetTitle: {
      fontSize: 17,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    sheetCloseBtn: {
      width: 34,
      height: 34,
      borderRadius: 17,
      backgroundColor: colors.bgInput,
      alignItems: 'center',
      justifyContent: 'center',
    },
    sheetScroll: {
      flexShrink: 1,
    },
    memberSheetHeader: {
      paddingHorizontal: spacing.lg,
      paddingBottom: spacing.sm,
    },
    memberSheetSub: {
      fontSize: 13,
      color: colors.textSecondary,
      marginTop: 2,
    },
    memberSheetList: {
      marginHorizontal: spacing.lg,
      marginTop: spacing.xs,
      backgroundColor: colors.bgSurface,
      borderRadius: radius.lg,
      overflow: 'hidden',
    },
    sheetCancelBtn: {
      marginHorizontal: spacing.lg,
      marginTop: spacing.md,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.bgInput,
      alignItems: 'center',
      justifyContent: 'center',
    },
    sheetCancelText: {
      fontSize: 15,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    modalSafeArea: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    modalHeader: {
      height: 56,
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.sm,
      backgroundColor: colors.bgSurface,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderSubtle,
    },
    modalHeaderTitleWrap: {
      flex: 1,
      marginHorizontal: spacing.xs,
    },
    modalHeaderTitle: {
      fontSize: 16.5,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    modalHeaderSub: {
      fontSize: 12,
      color: colors.textSecondary,
    },
    confirmAddButton: {
      paddingHorizontal: 14,
      height: 36,
      borderRadius: radius.full,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    confirmAddDisabled: {
      opacity: 0.45,
    },
    confirmAddText: {
      fontSize: 13.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    modalSearchContainer: {
      padding: spacing.md,
    },
    searchBar: {
      flexDirection: 'row',
      alignItems: 'center',
      backgroundColor: colors.bgSurface,
      borderRadius: radius.md,
      paddingHorizontal: 12,
      height: 44,
      gap: 8,
    },
    searchInput: {
      flex: 1,
      fontSize: 14.5,
      color: colors.textPrimary,
    },
    modalContactList: {
      paddingHorizontal: spacing.md,
      paddingBottom: spacing.xl,
    },
    modalContactItem: {
      flexDirection: 'row',
      alignItems: 'center',
      padding: spacing.md,
      borderRadius: radius.md,
      marginBottom: 6,
      backgroundColor: colors.bgSurface,
      gap: 12,
    },
    modalContactItemSelected: {
      backgroundColor: colors.tintAccent10,
    },
    contactInfo: {
      flex: 1,
      minWidth: 0,
    },
    contactDisplayName: {
      fontSize: 15,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    contactUsername: {
      fontSize: 12.5,
      color: colors.textSecondary,
    },
    checkbox: {
      width: 22,
      height: 22,
      borderRadius: 11,
      borderWidth: 2,
      borderColor: colors.borderStrong,
      alignItems: 'center',
      justifyContent: 'center',
    },
    checkboxSelected: {
      backgroundColor: colors.accentFill,
      borderColor: colors.accentFill,
    },
    emptyContacts: {
      paddingVertical: spacing.xxl,
      alignItems: 'center',
    },
    emptyContactsText: {
      fontSize: 14,
      color: colors.textMuted,
    },
  });
};
