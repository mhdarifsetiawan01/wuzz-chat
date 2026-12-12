/**
 * WuzzChat Mobile UI - GroupInfoScreen
 * Group Profile Details & Member Management Screen with RBAC
 * Supports Add Member, Kick Member, Promote/Demote Admin, and Leave Group.
 * Follows WhatsApp-grade single-screen flow & Design System tokens.
 */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ActivityIndicator,
  BackHandler,
  FlatList,
  Modal,
  ScrollView,
  Share,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { APP_LINK_CONFIG } from '../api/config';
import { memoryDraftTargetError } from '../components/memory/memoryDraftTarget';
import { groupsApi } from '../api/groups';
import { linksApi } from '../api/links';
import { searchUsers } from '../api/users';
import { Conversation, GroupDetails, GroupMember, User } from '../api/types';
import { Avatar } from '../components/Avatar';
import { CollapsibleText } from '../components/CollapsibleText';
import { EditGroupInfoModal } from '../components/EditGroupInfoModal';
import { JoinRequestsModal } from '../components/JoinRequestsModal';
import { SubGroupListModal } from '../components/SubGroupListModal';
import { MemoryArchiveModal } from '../components/memory/MemoryArchiveModal';
import { ChatMediaGalleryModal } from '../components/ChatMediaGalleryModal';
import { InviteLinkSection, buildInviteShareMessage } from '../components/InviteLinkSection';
import { PaidGroupSection } from '../components/PaidGroupSection';
import { invitesApi } from '../api/invites';
import { useAuth } from '../context/AuthContext';
import { radius, spacing, useTheme, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { IconText } from '../components/IconText';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { Icon } from '../components/Icon';
import { showAlert } from '../services/dialog';

export interface GroupInfoScreenProps {
  groupId: string;
  openMemoryDraftId?: string;
  memoryForumId?: string;
  onMemoryIntentConsumed?: () => void;
  onBack: () => void;
  onLeaveSuccess?: () => void;
  onGroupUpdated?: (updated: GroupDetails) => void;
  /** M-Mobile-8.2B: Opens SubGroupListModal for this group. */
  onOpenForum?: (groupId: string) => void;
  /** Opens UserProfileScreen for a specific member */
  onOpenUserProfile?: (userId: string) => void;
  /** Masuk ke topik forum yang dipilih dari tombol Forum; tanpa ini hanya kembali ke chat induk. */
  onEnterSubGroup?: (subConversation: Conversation) => void;
}

function formatDate(dateStr?: string): string {
  if (!dateStr) return '';
  const d = new Date(dateStr);
  if (isNaN(d.getTime())) return '';
  // Format tanggal sama dengan layar profil ("18 September 2026"); dd/mm/yyyy ambigu dan berbeda dari layar lain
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
  onEnterSubGroup,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const { user: currentUser } = useAuth();
  const [group, setGroup] = useState<GroupDetails | null>(null);
  const [members, setMembers] = useState<GroupMember[]>([]);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  // M-Mobile-8.2B: Forum modal state (inline fallback if no onOpenForum prop)
  const [showForumModal, setShowForumModal] = useState(false);
  const [showMemoryArchive, setShowMemoryArchive] = useState(false);
  // Milestone M-Mobile-8.30: Media Gallery Modal state
  const [showMediaGallery, setShowMediaGallery] = useState(false);
  const [showEditModal, setShowEditModal] = useState(false);
  const [showPublicJoinRequests, setShowPublicJoinRequests] = useState(false);
  // Naik saat status grup berbayar berubah: server mereset tautan undangan, jadi InviteLinkSection memuat ulang.
  const [inviteRefreshKey, setInviteRefreshKey] = useState(0);

  const onGroupUpdatedRef = useRef(onGroupUpdated);
  useEffect(() => {
    onGroupUpdatedRef.current = onGroupUpdated;
  }, [onGroupUpdated]);

  const groupAbortRef = useRef<AbortController | null>(null);

  // Add Member Modal State
  const [isAddModalOpen, setIsAddModalOpen] = useState<boolean>(false);
  const [contactSearchQuery, setContactSearchQuery] = useState<string>('');
  const [availableContacts, setAvailableContacts] = useState<User[]>([]);
  const [selectedUserIds, setSelectedUserIds] = useState<string[]>([]);
  const [isSearchingContacts, setIsSearchingContacts] = useState<boolean>(false);
  const [isAddingMembers, setIsAddingMembers] = useState<boolean>(false);

  // Action Sheet for Member Management
  const [selectedMember, setSelectedMember] = useState<GroupMember | null>(null);
  const [isActionLoading, setIsActionLoading] = useState<boolean>(false);

  // Hardware Back button support
  useEffect(() => {
    const backAction = () => {
      if (isAddModalOpen) {
        setIsAddModalOpen(false);
        return true;
      }
      if (selectedMember) {
        setSelectedMember(null);
        return true;
      }
      onBack();
      return true;
    };
    const subscription = BackHandler.addEventListener('hardwareBackPress', backAction);
    return () => subscription.remove();
  }, [isAddModalOpen, selectedMember, onBack]);

  // Load group details & members
  const loadGroupData = useCallback(
    async (showLoading = true) => {
      if (!groupId) return;
      groupAbortRef.current?.abort();
      const controller = new AbortController();
      groupAbortRef.current = controller;
      setGroup(null);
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
        const memberArray = Array.isArray(memberList)
          ? memberList
          : (memberList as any)?.members && Array.isArray((memberList as any).members)
          ? (memberList as any).members
          : [];
        setMembers(memberArray);

        if (onGroupUpdatedRef.current && details) {
          onGroupUpdatedRef.current(details);
        }
      } catch (err: any) {
        if (controller.signal.aborted) return;
        console.warn('[GroupInfoScreen] Failed to load group data:', err);
        setErrorMessage(err?.status === 403 || err?.status === 404 ? memoryDraftTargetError(err) : err?.detail || err?.message || 'Gagal memuat informasi grup');
      } finally {
        if (!controller.signal.aborted) setIsLoading(false);
      }
    },
    [groupId]
  );

  useEffect(() => {
    loadGroupData(true);
    return () => groupAbortRef.current?.abort();
  }, [loadGroupData]);

  // Muat ulang daftar anggota saja (mis. setelah permohonan bergabung disetujui) tanpa mengosongkan layar,
  // agar lembar permohonan yang sedang terbuka tidak ikut tertutup.
  const reloadMembers = useCallback(async () => {
    try {
      const memberList = await groupsApi.getGroupMembers(groupId);
      const memberArray = Array.isArray(memberList)
        ? memberList
        : (memberList as any)?.members && Array.isArray((memberList as any).members)
        ? (memberList as any).members
        : [];
      setMembers(memberArray);
    } catch (err) {
      console.warn('[GroupInfoScreen] Failed to reload members:', err);
    }
  }, [groupId]);


  useEffect(() => {
    if (!openMemoryDraftId || !group || group.id !== groupId) return;
    if (group.memory_enabled === true && (group.my_role === 'admin' || group.my_role === 'creator')) {
      setShowMemoryArchive(true);
    } else {
      showAlert('Draf tidak dapat dibuka', 'Anda tidak memiliki akses review atau AI Memory tidak aktif untuk grup ini.');
      onMemoryIntentConsumed?.();
    }
  }, [openMemoryDraftId, group, groupId, onMemoryIntentConsumed]);

  // Determine current user's role in this group
  const myRole = group?.my_role || members.find((m) => m.user_id === currentUser?.id)?.role;
  const isCreator = myRole === 'creator';
  const isAdmin = myRole === 'admin' || isCreator;
  // Grup publik: semua anggota boleh membagikan. Grup privat: hanya admin/creator,
  // dan tautannya tetap tidak membuka akses (non-anggota ditolak 403 di server).
  const canShareGroup = Boolean(group && myRole && (group.is_public || isAdmin));

  const handleShareGroup = useCallback(async () => {
    if (!group) return;
    // Grup privat: bagikan tautan undangan (bisa dicabut, butuh persetujuan admin). Tautan /g/ tidak membuka akses
    // bagi non-anggota, jadi tidak dipakai lagi untuk grup privat.
    if (!group.is_public && !groupId.startsWith('sub_')) {
      try {
        const link = await invitesApi.createLink(groupId, false);
        await Share.share({ message: buildInviteShareMessage(group.title, link), title: `Undang ke ${group.title}` });
      } catch (err: any) {
        console.warn('[GroupInfoScreen] Failed to share invite link:', err);
        showAlert('Gagal membagikan', err?.detail || 'Tautan undangan belum bisa dibuat. Periksa koneksi lalu coba lagi.');
      }
      return;
    }
    try {
      const isSub = groupId.startsWith('sub_');
      // Tautan pendek dari server; bila gagal (offline/timeout) pakai tautan panjang agar berbagi tidak terhambat.
      let shareUrl = isSub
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
  }, [group, groupId]);

  // Open Add Member Modal & search contacts
  const handleOpenAddModal = async () => {
    setIsAddModalOpen(true);
    setSelectedUserIds([]);
    setContactSearchQuery('');
    setIsSearchingContacts(true);

    try {
      const users = await searchUsers('a');
      const existingMemberIds = new Set(members.map((m) => m.user_id));
      const filtered = (users || []).filter(
        (u) => !existingMemberIds.has(u.id) && u.id !== currentUser?.id
      );
      setAvailableContacts(filtered);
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
      const filtered = (users || []).filter(
        (u) => !existingMemberIds.has(u.id) && u.id !== currentUser?.id
      );
      setAvailableContacts(filtered);
    } catch (err) {
      console.warn('[GroupInfoScreen] Search users failed:', err);
    } finally {
      setIsSearchingContacts(false);
    }
  };

  const handleToggleSelectUser = (userId: string) => {
    setSelectedUserIds((prev) =>
      prev.includes(userId) ? prev.filter((id) => id !== userId) : [...prev, userId]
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
      showAlert('Gagal', err?.message || 'Gagal menambahkan anggota');
    } finally {
      setIsAddingMembers(false);
    }
  };

  // Member Management Actions
  const handleMemberPress = (member: GroupMember) => {
    const isSelf = member.user_id === currentUser?.id;
    if (isSelf) return; // Cannot manage self from member list

    // Check if current user has privilege to manage this target member
    if (isCreator) {
      // Creator can manage everyone
      setSelectedMember(member);
    } else if (isAdmin) {
      // Admin can only manage ordinary members (not creator or other admins)
      if (member.role === 'member') {
        setSelectedMember(member);
      }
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
        }`
      );
    } catch (err: any) {
      console.warn('[GroupInfoScreen] Change role failed:', err);
      showAlert('Gagal', err?.message || 'Gagal mengubah peran anggota');
    } finally {
      setIsActionLoading(false);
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
              console.warn('[GroupInfoScreen] Kick member failed:', err);

              showAlert('Gagal', err?.message || 'Gagal mengeluarkan anggota');
            } finally {
              setIsActionLoading(false);
            }
          },
        },
      ]
    );
  };

  // Leave Group
  const handleLeaveGroup = () => {
    if (isCreator && members.length > 1) {
      showAlert(
        'Tidak Dapat Keluar',
        'Anda adalah pembuat grup. Alihkan status pembuat ke anggota lain terlebih dahulu sebelum keluar dari grup.'
      );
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
          onPress: async () => {
            if (!currentUser?.id) return;
            try {
              await groupsApi.leaveGroup(groupId, currentUser.id);
              if (onLeaveSuccess) {
                onLeaveSuccess();
              } else {
                onBack();
              }
            } catch (err: any) {
              console.warn('[GroupInfoScreen] Leave group failed:', err);
              showAlert('Gagal', err?.message || 'Gagal keluar dari grup');
            }
          },
        },
      ]
    );
  };

  // Label peran berbahasa Indonesia untuk teks biasa (lencana memakai render sendiri di bawah).
  const roleLabel = (role?: string) => (role === 'creator' ? 'Pembuat' : role === 'admin' ? 'Admin' : 'Anggota');

  const renderRoleBadge = (role: string) => {
    if (role === 'creator') {
      return (
        <View style={[styles.roleBadge, styles.creatorBadge]}>
          <IconText style={styles.creatorBadgeText}>👑 Pembuat</IconText>
        </View>
      );
    }
    if (role === 'admin') {
      return (
        <View style={[styles.roleBadge, styles.adminBadge]}>
          <IconText style={styles.adminBadgeText}>🛡️ Admin</IconText>
        </View>
      );
    }
    return (
      <View style={[styles.roleBadge, styles.memberBadge]}>
        <Text style={styles.memberBadgeText}>Anggota</Text>
      </View>
    );
  };

  const renderMemberRow = ({ item }: { item: GroupMember }) => {
    const isSelf = item.user_id === currentUser?.id;
    const canManageThisUser =
      !isSelf && (isCreator || (isAdmin && item.role === 'member'));

    return (
      <TouchableOpacity
        style={styles.memberRow}
        onPress={() => handleMemberPress(item)}
        disabled={!canManageThisUser}
        activeOpacity={canManageThisUser ? 0.7 : 1}
      >
        <TouchableOpacity
          onPress={() => onOpenUserProfile && item.user_id ? onOpenUserProfile(item.user_id) : undefined}
          activeOpacity={0.7}
        >
          <Avatar
            name={item.display_name || item.username}
            avatarUrl={item.avatar_url}
            size={46}
          />
        </TouchableOpacity>
        <View style={styles.memberInfo}>
          <View style={styles.memberNameRow}>
            <Text style={styles.memberDisplayName} numberOfLines={1}>
              {item.display_name || item.username}
            </Text>
            {item.is_verified && <VerifiedBadge size={14} style={{ marginLeft: spacing.xs }} />}
            {isSelf && <Text style={styles.meTag}> (Anda)</Text>}
          </View>
          <Text style={styles.memberUsername} numberOfLines={1}>
            @{item.username}
          </Text>
        </View>

        <View style={styles.memberMetaRow}>
          {renderRoleBadge(item.role)}
          {canManageThisUser && <Text style={styles.manageChevron}>›</Text>}
        </View>
      </TouchableOpacity>
    );
  };

  if (isLoading) {
    return (
      <SafeAreaView style={styles.safeArea}>
        <View style={styles.header}>
          <TouchableOpacity style={styles.backButton} onPress={onBack}>
            <Icon name="back" size={24} color={colors.textPrimary} />
          </TouchableOpacity>
          <Text style={styles.headerTitle}>Info Grup</Text>
        </View>
        <View style={styles.centerContainer}>
          <ActivityIndicator size="large" color={colors.accentPrimary} />
          <Text style={styles.loadingText}>Memuat info grup...</Text>
        </View>
      </SafeAreaView>
    );
  }

  return (
    <SafeAreaView style={styles.safeArea}>
      {/* Header */}
      <View style={styles.header}>
        <TouchableOpacity
          style={styles.backButton}
          onPress={onBack}
          hitSlop={{ top: 12, bottom: 12, left: 12, right: 12 }}
        >
          <Icon name="back" size={24} color={colors.textPrimary} />
        </TouchableOpacity>
        <View style={styles.headerTitleContainer}>
          <Text style={styles.headerTitle} numberOfLines={1}>
            Info Grup
          </Text>
        </View>
      </View>

      {errorMessage && (
        <View style={styles.errorBanner}>
          <Text style={styles.errorBannerText}>{errorMessage}</Text>
        </View>
      )}

      <ScrollView style={styles.contentScroll} showsVerticalScrollIndicator={false}>
        {/* Profile Card */}
        <View style={styles.profileSection}>
          <Avatar
            name={group?.title || 'Grup'}
            avatarUrl={group?.avatar_url}
            size={80}
            isGroup={true}
          />
          <Text style={styles.groupTitleText}>{group?.title || 'Grup'}</Text>
          {group?.group_username ? (
            <Text style={styles.groupUsernameText}>@{group.group_username}</Text>
          ) : null}

          {group?.description ? (
            <CollapsibleText text={group.description} style={styles.groupDescText} />
          ) : (
            <Text style={styles.noDescText}>Belum ada deskripsi grup</Text>
          )}

          <View style={styles.visibilityBadge}>
            <IconText style={styles.visibilityBadgeText}>
              {group?.is_public ? '🌐 Grup Publik' : '🔒 Grup Privat'}
            </IconText>
          </View>

          {isAdmin && group ? (
            <TouchableOpacity
              style={styles.editInfoButton}
              onPress={() => setShowEditModal(true)}
              activeOpacity={0.7}
            >
              <Text style={styles.editInfoButtonText}>Edit Info Grup</Text>
            </TouchableOpacity>
          ) : null}

          <View style={styles.metaRow}>
            <Text style={styles.createdDateText}>
              Dibuat pada {formatDate(group?.created_at)}
            </Text>
          </View>
        </View>

        {/* Baris aksi ringkas: Forum, Bagikan, Tambah Anggota (admin), Media */}
        <View style={styles.quickActionsRow}>
          <TouchableOpacity
            style={styles.quickActionButton}
            onPress={() => {
              if (onOpenForum) {
                onOpenForum(groupId);
              } else {
                setShowForumModal(true);
              }
            }}
            activeOpacity={0.7}
            accessibilityRole="button"
            accessibilityLabel="Forum"
          >
            <Icon name="forum" size={22} color={colors.accentPrimary} />
            <Text style={styles.quickActionText} numberOfLines={1}>Forum</Text>
          </TouchableOpacity>

          {group?.memory_enabled === true && (
            <TouchableOpacity
              style={styles.quickActionButton}
              onPress={() => setShowMemoryArchive(true)}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Arsip Memori"
            >
              <Icon name="bulb" size={22} color={colors.accentPrimary} />
              <Text style={styles.quickActionText} numberOfLines={1}>Memori</Text>
            </TouchableOpacity>
          )}

          {canShareGroup && (
            <TouchableOpacity
              style={styles.quickActionButton}
              onPress={handleShareGroup}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Bagikan Grup"
            >
              <Icon name="share" size={22} color={colors.accentPrimary} />
              <Text style={styles.quickActionText} numberOfLines={1}>Bagikan</Text>
            </TouchableOpacity>
          )}

          {isAdmin && (
            <TouchableOpacity
              style={styles.quickActionButton}
              onPress={handleOpenAddModal}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Tambah Anggota"
            >
              <Icon name="userPlus" size={22} color={colors.accentPrimary} />
              <Text style={styles.quickActionText} numberOfLines={1}>Tambah</Text>
            </TouchableOpacity>
          )}

          {/* Milestone M-Mobile-8.30: Media & Berkas Grup */}
          <TouchableOpacity
            style={styles.quickActionButton}
            onPress={() => setShowMediaGallery(true)}
            activeOpacity={0.7}
            accessibilityRole="button"
            accessibilityLabel="Media dan Berkas Grup"
          >
            <Icon name="image" size={22} color={colors.accentPrimary} />
            <Text style={styles.quickActionText} numberOfLines={1}>Media</Text>
          </TouchableOpacity>
        </View>

        {/* Grup berbayar: tampil untuk pembuat grup (Publik maupun Privat; tersembunyi bila sakelar mati) */}
        {isCreator && group && !groupId.startsWith('sub_') ? (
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

        {/* Permohonan bergabung grup publik ber-approval */}
        {isAdmin && group && group.is_public && group.require_approval && !groupId.startsWith('sub_') ? (
          <TouchableOpacity
            style={styles.publicRequestsBtn}
            onPress={() => setShowPublicJoinRequests(true)}
            activeOpacity={0.75}
          >
            <Icon name="users" size={18} color={colors.accentPrimary} />
            <Text style={styles.publicRequestsText}>Permohonan Bergabung</Text>
            <Icon name="forward" size={18} color={colors.textMuted} />
          </TouchableOpacity>
        ) : null}

        {isAdmin && group && !group.is_public && !groupId.startsWith('sub_') ? (
          <InviteLinkSection
            groupId={groupId}
            groupTitle={group.title}
            onMembersChanged={reloadMembers}
            refreshKey={inviteRefreshKey}
          />
        ) : null}

        {/* Member Section Header */}
        <View style={styles.membersSectionHeader}>
          <Text style={styles.membersSectionTitle}>
            Daftar Anggota ({members.length})
          </Text>
        </View>

        {/* Member List */}
        <View style={styles.membersContainer}>
          {members.map((item) => (
            <React.Fragment key={item.user_id}>
              {renderMemberRow({ item })}
            </React.Fragment>
          ))}
        </View>

        {/* Aksi destruktif dipisah dari aksi biasa, di paling bawah */}
        <View style={styles.leaveSection}>
          <TouchableOpacity
            style={styles.leaveButton}
            onPress={handleLeaveGroup}
            activeOpacity={0.7}
            accessibilityRole="button"
            accessibilityLabel="Keluar dari Grup"
          >
            <Icon name="exit" size={20} color={colors.colorDanger} />
            <Text style={styles.leaveButtonText}>Keluar dari Grup</Text>
          </TouchableOpacity>
        </View>

        <View style={styles.footerSpacing} />
      </ScrollView>

      {/* M-Mobile-8.2B: Forum Topics Drawer (inline fallback when no onOpenForum prop) */}
      {showForumModal && group && (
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
              // Tanpa handler navigasi: kembali ke chat induk
              onBack();
            }
          }}
        />
      )}

      {showMemoryArchive && group?.id === groupId && (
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
      )}

      {/* Modal: Tambah Anggota */}
      <Modal
        visible={isAddModalOpen}
        animationType="slide"
        transparent={false}
        onRequestClose={() => setIsAddModalOpen(false)}
      >
        <SafeAreaView style={styles.modalSafeArea}>
          <View style={styles.modalHeader}>
            <TouchableOpacity
              style={styles.backButton}
              onPress={() => setIsAddModalOpen(false)}
            >
              <Icon name="back" size={24} color={colors.textPrimary} />
            </TouchableOpacity>
            <View style={styles.headerTitleContainer}>
              <Text style={styles.headerTitle}>Tambah Anggota</Text>
              <Text style={styles.headerSubtitle}>
                {selectedUserIds.length > 0
                  ? `${selectedUserIds.length} kontak dipilih`
                  : 'Pilih kontak untuk ditambahkan'}
              </Text>
            </View>
            <TouchableOpacity
              style={[
                styles.confirmAddButton,
                (selectedUserIds.length === 0 || isAddingMembers) &&
                  styles.confirmAddButtonDisabled,
              ]}
              onPress={handleConfirmAddMembers}
              disabled={selectedUserIds.length === 0 || isAddingMembers}
            >
              {isAddingMembers ? (
                <ActivityIndicator size="small" color="#ffffff" />
              ) : (
                <Text style={styles.confirmAddText}>Tambah</Text>
              )}
            </TouchableOpacity>
          </View>

          {/* Search Bar in Modal */}
          <View style={styles.modalSearchContainer}>
            <View style={styles.searchBar}>
              <IconText style={styles.searchIcon}>🔍</IconText>
              <TextInput
                style={styles.searchInput}
                placeholder="Cari kontak..."
                placeholderTextColor={colors.textMuted}
                value={contactSearchQuery}
                onChangeText={handleSearchContacts}
                autoCapitalize="none"
              />
              {isSearchingContacts && (
                <ActivityIndicator size="small" color={colors.accentPrimary} />
              )}
            </View>
          </View>

          {/* Contacts List */}
          <FlatList
            data={availableContacts}
            keyExtractor={(item) => item.id}
            contentContainerStyle={styles.modalContactList}
            renderItem={({ item }) => {
              const isSelected = selectedUserIds.includes(item.id);
              return (
                <TouchableOpacity
                  style={[
                    styles.modalContactItem,
                    isSelected && styles.modalContactItemSelected,
                  ]}
                  onPress={() => handleToggleSelectUser(item.id)}
                  activeOpacity={0.7}
                >
                  <Avatar
                    name={item.display_name || item.username}
                    avatarUrl={item.avatar_url}
                    size={46}
                  />
                  <View style={styles.contactInfo}>
                    <Text style={styles.contactDisplayName} numberOfLines={1}>
                      {item.display_name || item.username}
                    </Text>
                    <Text style={styles.contactUsername} numberOfLines={1}>
                      @{item.username}
                    </Text>
                  </View>
                  <View
                    style={[
                      styles.checkbox,
                      isSelected && styles.checkboxSelected,
                    ]}
                  >
                    {isSelected && <IconText style={styles.checkMark}>✓</IconText>}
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

      {/* Modal / Action Sheet: Manajemen Anggota */}
      <Modal
        visible={Boolean(selectedMember)}
        animationType="fade"
        transparent={true}
        onRequestClose={() => setSelectedMember(null)}
      >
        <TouchableOpacity
          style={styles.actionSheetOverlay}
          activeOpacity={1}
          onPress={() => setSelectedMember(null)}
        >
          <View style={styles.actionSheetCard}>
            <View style={styles.actionSheetHeader}>
              <Text style={styles.actionSheetTitle} numberOfLines={1}>
                {selectedMember?.display_name || selectedMember?.username}
              </Text>
              <Text style={styles.actionSheetSubtitle}>
                Peran saat ini: {roleLabel(selectedMember?.role)}
              </Text>
            </View>

            {isCreator && selectedMember?.role === 'member' && (
              <TouchableOpacity
                style={styles.sheetOption}
                onPress={() => handleChangeRole('admin')}
                disabled={isActionLoading}
              >
                <IconText style={styles.sheetOptionText}>🛡️ Jadikan Admin Grup</IconText>
              </TouchableOpacity>
            )}

            {isCreator && selectedMember?.role === 'admin' && (
              <TouchableOpacity
                style={styles.sheetOption}
                onPress={() => handleChangeRole('member')}
                disabled={isActionLoading}
              >
                <IconText style={styles.sheetOptionText}>👤 Turunkan dari Admin</IconText>
              </TouchableOpacity>
            )}

            <TouchableOpacity
              style={[styles.sheetOption, styles.sheetOptionDestructive]}
              onPress={handleKickMember}
              disabled={isActionLoading}
            >
              <IconText style={styles.sheetOptionDestructiveText}>
                🚫 Keluarkan dari Grup
              </IconText>
            </TouchableOpacity>

            <TouchableOpacity
              style={styles.sheetCancelOption}
              onPress={() => setSelectedMember(null)}
            >
              <Text style={styles.sheetCancelText}>Batal</Text>
            </TouchableOpacity>
          </View>
        </TouchableOpacity>
      </Modal>

      {/* Edit info grup (admin / creator) */}
      {group ? (
        <EditGroupInfoModal
          visible={showEditModal}
          group={group}
          onClose={() => setShowEditModal(false)}
          onSaved={() => loadGroupData(false)}
        />
      ) : null}

      {/* Permohonan bergabung grup publik ber-approval */}
      {group && group.is_public ? (
        <JoinRequestsModal
          visible={showPublicJoinRequests}
          subGroupId={groupId}
          subGroupTitle={group.title}
          onClose={() => setShowPublicJoinRequests(false)}
          onRequestActioned={reloadMembers}
        />
      ) : null}

      {/* Milestone M-Mobile-8.30: Group Media & Document Gallery */}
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

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  safeArea: {
    flex: 1,
    backgroundColor: colors.bgBase,
  },
  header: {
    height: 56,
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: spacing.sm,
    backgroundColor: colors.bgCardSolid,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  backButton: {
    padding: spacing.xs,
    marginRight: spacing.sm,
  },
  headerTitleContainer: {
    flex: 1,
  },
  headerTitle: {
    ...typography.h3,
    color: colors.textPrimary,
  },
  headerSubtitle: {
    ...typography.caption,
    color: colors.textSecondary,
    marginTop: 1,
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
    backgroundColor: colors.tintError10,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    borderBottomWidth: 1,
    borderBottomColor: colors.colorError,
  },
  errorBannerText: {
    ...typography.caption,
    color: colors.colorError,
  },
  contentScroll: {
    flex: 1,
  },
  profileSection: {
    alignItems: 'center',
    paddingVertical: spacing.xl,
    paddingHorizontal: spacing.lg,
    backgroundColor: colors.bgSurface,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  groupTitleText: {
    ...typography.h2,
    color: colors.textPrimary,
    marginTop: spacing.md,
    textAlign: 'center',
  },
  groupUsernameText: {
    ...typography.caption,
    color: colors.colorCyanNeon,
    marginTop: 2,
  },
  visibilityBadge: {
    marginTop: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: 3,
    borderRadius: radius.full,
    backgroundColor: colors.tintAccent10,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
  },
  visibilityBadgeText: {
    ...typography.caption,
    color: colors.textSecondary,
  },
  editInfoButton: {
    marginTop: spacing.sm,
    paddingVertical: spacing.xs,
    paddingHorizontal: spacing.md,
  },
  editInfoButtonText: {
    ...typography.caption,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  groupDescText: {
    ...typography.bodySecondary,
    color: colors.textSecondary,
    marginTop: spacing.sm,
    textAlign: 'center',
    lineHeight: 20,
  },
  noDescText: {
    ...typography.caption,
    color: colors.textMuted,
    fontStyle: 'italic',
    marginTop: spacing.sm,
  },
  metaRow: {
    marginTop: spacing.md,
  },
  createdDateText: {
    ...typography.caption,
    color: colors.textMuted,
    fontSize: 11,
  },
  publicRequestsBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    marginHorizontal: spacing.lg,
    marginTop: spacing.md,
    padding: spacing.md,
    borderRadius: radius.lg,
    backgroundColor: colors.bgCard,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.borderDefault,
  },
  publicRequestsText: {
    flex: 1,
    fontSize: 14,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  quickActionsRow: {
    flexDirection: 'row',
    gap: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.md,
    backgroundColor: colors.bgBase,
  },
  quickActionButton: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.xs,
    paddingVertical: spacing.md,
    backgroundColor: colors.bgCardSolid,
    borderRadius: radius.lg,
    borderWidth: 1,
    // borderSubtle nyaris sama dengan latar bgBase sehingga kartu tampak tanpa border
    borderColor: colors.borderDefault,
  },
  quickActionText: {
    ...typography.caption,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  leaveSection: {
    paddingHorizontal: spacing.md,
    paddingTop: spacing.lg,
    backgroundColor: colors.bgBase,
  },
  leaveButton: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    paddingVertical: spacing.md,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: colors.tintError20,
    backgroundColor: colors.tintError10,
  },
  leaveButtonText: {
    ...typography.body,
    fontWeight: '600',
    color: colors.colorDanger,
  },
  membersSectionHeader: {
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm,
    backgroundColor: colors.bgBase,
  },
  membersSectionTitle: {
    ...typography.caption,
    color: colors.textMuted,
    textTransform: 'uppercase',
    fontWeight: '700',
    letterSpacing: 0.5,
  },
  membersContainer: {
    backgroundColor: colors.bgBase,
    borderTopWidth: 1,
    borderTopColor: colors.borderSubtle,
  },
  memberRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.lg,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
    backgroundColor: colors.bgBase,
  },
  memberInfo: {
    flex: 1,
    marginLeft: spacing.md,
  },
  memberNameRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  memberDisplayName: {
    ...typography.body,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  meTag: {
    ...typography.caption,
    color: colors.textMuted,
    fontStyle: 'italic',
  },
  memberUsername: {
    ...typography.caption,
    color: colors.textMuted,
    marginTop: 2,
  },
  memberMetaRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  roleBadge: {
    paddingHorizontal: spacing.xs + 2,
    paddingVertical: 2,
    borderRadius: radius.sm,
  },
  creatorBadge: {
    backgroundColor: 'rgba(168, 85, 247, 0.15)',
    borderWidth: 1,
    borderColor: 'rgba(168, 85, 247, 0.4)',
  },
  creatorBadgeText: {
    ...typography.caption,
    color: colors.colorPurple,
    fontWeight: '700',
    fontSize: 11,
  },
  adminBadge: {
    backgroundColor: colors.tintAccent10,
    borderWidth: 1,
    borderColor: colors.accentPrimary,
  },
  adminBadgeText: {
    ...typography.caption,
    color: colors.accentPrimary,
    fontWeight: '700',
    fontSize: 11,
  },
  memberBadge: {
    backgroundColor: 'rgba(255, 255, 255, 0.05)',
  },
  memberBadgeText: {
    ...typography.caption,
    color: colors.textMuted,
    fontSize: 11,
  },
  manageChevron: {
    fontSize: 20,
    color: colors.textMuted,
    marginLeft: spacing.xs,
  },
  footerSpacing: {
    height: 40,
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
    backgroundColor: colors.bgCardSolid,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  confirmAddButton: {
    backgroundColor: colors.accentFill,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs + 2,
    borderRadius: radius.md,
    minWidth: 64,
    alignItems: 'center',
    justifyContent: 'center',
  },
  confirmAddButtonDisabled: {
    opacity: 0.4,
  },
  confirmAddText: {
    ...typography.body,
    fontWeight: '700',
    color: '#ffffff',
  },
  modalSearchContainer: {
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    backgroundColor: colors.bgBase,
  },
  searchBar: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bgInput,
    borderRadius: radius.md,
    paddingHorizontal: spacing.sm,
    height: 40,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
  },
  searchIcon: {
    fontSize: 14,
    marginRight: spacing.xs,
  },
  searchInput: {
    flex: 1,
    ...typography.bodySecondary,
    color: colors.textPrimary,
  },
  modalContactList: {
    paddingBottom: spacing.xxl,
  },
  modalContactItem: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  modalContactItemSelected: {
    backgroundColor: colors.tintAccent10,
  },
  contactInfo: {
    flex: 1,
    marginLeft: spacing.md,
  },
  contactDisplayName: {
    ...typography.body,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  contactUsername: {
    ...typography.caption,
    color: colors.accentPrimary,
    marginTop: 1,
  },
  checkbox: {
    width: 22,
    height: 22,
    borderRadius: radius.full,
    borderWidth: 2,
    borderColor: colors.textMuted,
    alignItems: 'center',
    justifyContent: 'center',
    marginLeft: spacing.sm,
  },
  checkboxSelected: {
    backgroundColor: colors.accentFill,
    borderColor: colors.accentPrimary,
  },
  checkMark: {
    fontSize: 12,
    color: '#ffffff',
    fontWeight: '700',
    lineHeight: 14,
  },
  emptyContacts: {
    padding: spacing.xl,
    alignItems: 'center',
  },
  emptyContactsText: {
    ...typography.caption,
    color: colors.textMuted,
    textAlign: 'center',
  },
  actionSheetOverlay: {
    flex: 1,
    backgroundColor: 'rgba(0, 0, 0, 0.65)',
    justifyContent: 'flex-end',
  },
  actionSheetCard: {
    backgroundColor: colors.bgCardSolid,
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.lg,
    borderTopWidth: 1,
    borderColor: colors.borderSubtle,
  },
  actionSheetHeader: {
    alignItems: 'center',
    paddingBottom: spacing.md,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
    marginBottom: spacing.xs,
  },
  actionSheetTitle: {
    ...typography.h3,
    color: colors.textPrimary,
  },
  actionSheetSubtitle: {
    ...typography.caption,
    color: colors.textMuted,
    marginTop: 2,
  },
  sheetOption: {
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
    alignItems: 'center',
  },
  sheetOptionText: {
    ...typography.body,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  sheetOptionDestructive: {
    borderBottomWidth: 0,
  },
  sheetOptionDestructiveText: {
    ...typography.body,
    fontWeight: '600',
    color: colors.colorDanger,
  },
  sheetCancelOption: {
    marginTop: spacing.md,
    paddingVertical: spacing.md,
    backgroundColor: 'rgba(255, 255, 255, 0.05)',
    borderRadius: radius.md,
    alignItems: 'center',
  },
  sheetCancelText: {
    ...typography.body,
    fontWeight: '600',
    color: colors.textSecondary,
  },
});
};
