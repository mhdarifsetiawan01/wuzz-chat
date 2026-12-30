/**
 * WuzzChat Mobile UI - GroupSettingsScreen
 * Layar khusus "Pengaturan & Izin Grup" bergaya Telegram modern:
 * - Seksi AKSES & MONETISASI: Jenis Grup (Publik/Privat + @username), Perlu Persetujuan Admin (+ info escrow),
 *   Grup Berbayar (bottom sheet), Tautan Undangan (bottom sheet untuk grup privat).
 * - Seksi ADMIN GRUP: daftar Pembuat & Admin grup.
 */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaView, useSafeAreaInsets } from 'react-native-safe-area-context';
import { groupsApi } from '../api/groups';
import { invitesApi, InviteLink } from '../api/invites';
import { starsApi, PaidGroupSettings, formatStars } from '../api/stars';
import { AdminPermissions, GroupDetails, GroupMember, MemberPermissions } from '../api/types';
import {
  DEFAULT_ADMIN_PERMISSIONS,
  DEFAULT_MEMBER_PERMISSIONS,
  formatSlowModeLabel,
  getSlowModeOptions,
} from '../utils/groupModeration';
import { useI18n } from '../i18n';
import { Avatar } from '../components/Avatar';
import { DeleteGroupModal, TransferOwnershipModal } from '../components/group';
import { Icon } from '../components/Icon';
import { InviteLinkSection } from '../components/InviteLinkSection';
import { PaidGroupSection } from '../components/PaidGroupSection';
import { GroupedRow, GroupedSection } from '../components/ui/GroupedList';
import { useAuth } from '../context/AuthContext';
import { useLive } from '../context/LiveContext';
import { showAlert } from '../services/dialog';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../theme';
import { formatOwnershipDate, isGroupPendingDeletion } from '../utils/groupOwnership';

const GROUP_USERNAME_REGEX = /^[a-zA-Z0-9_]{3,32}$/;

export interface GroupSettingsScreenProps {
  groupId: string;
  onBack: () => void;
  onOpenUserProfile?: (userId: string) => void;
  onOpenLiveManagement?: () => void;
}

export const GroupSettingsScreen: React.FC<GroupSettingsScreenProps> = ({
  groupId,
  onBack,
  onOpenUserProfile,
  onOpenLiveManagement,
}) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const slowModeOptions = getSlowModeOptions(language);
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { user: currentUser } = useAuth();
  const { liveEnabled } = useLive();

  const [group, setGroup] = useState<GroupDetails | null>(null);
  const [members, setMembers] = useState<GroupMember[]>([]);
  const [paidInfo, setPaidInfo] = useState<PaidGroupSettings | null>(null);
  const [inviteLink, setInviteLink] = useState<InviteLink | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [isSaving, setIsSaving] = useState(false);

  // Editable fields
  const [isPublic, setIsPublic] = useState(false);
  const [requireApproval, setRequireApproval] = useState(false);
  const [groupUsername, setGroupUsername] = useState('');

  // Sheets
  const [showPaidSheet, setShowPaidSheet] = useState(false);
  const [showInviteSheet, setShowInviteSheet] = useState(false);
  const [showSlowModeSheet, setShowSlowModeSheet] = useState(false);
  const [showTransferModal, setShowTransferModal] = useState(false);
  const [showDeleteModal, setShowDeleteModal] = useState(false);
  const [restoringGroup, setRestoringGroup] = useState(false);
  const [inviteRefreshKey, setInviteRefreshKey] = useState(0);
  const [memberPerms, setMemberPerms] = useState<MemberPermissions>(DEFAULT_MEMBER_PERMISSIONS);
  const [adminPerms, setAdminPerms] = useState<AdminPermissions>(DEFAULT_ADMIN_PERMISSIONS);
  const [savingPerm, setSavingPerm] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);

  const abortRef = useRef<AbortController | null>(null);

  const loadData = useCallback(async (showSpinner = false) => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    if (showSpinner) setIsLoading(true);
    setLoadError(null);
    try {
      const [detRes, memRes, paidRes, invRes, permRes] = await Promise.allSettled([
        groupsApi.getGroupDetails(groupId, controller.signal),
        groupsApi.getGroupMembers(groupId, controller.signal),
        starsApi.getGroupPaid(groupId, controller.signal),
        invitesApi.getLink(groupId, controller.signal),
        groupsApi.getGroupPermissions(groupId, controller.signal),
      ]);
      if (controller.signal.aborted) return;
      if (detRes.status === 'rejected') {
        setLoadError(getUserErrorMessage(detRes.reason, t('common.error.network')));
      }
      if (permRes.status === 'fulfilled' && permRes.value?.permissions) {
        const p = permRes.value.permissions;
        setMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...(p.member_permissions || {}) });
        setAdminPerms({ ...DEFAULT_ADMIN_PERMISSIONS, ...(p.default_admin_permissions || {}) });
      }
      if (detRes.status === 'fulfilled' && detRes.value) {
        const d = detRes.value;
        setGroup(d);
        setIsPublic(Boolean(d.is_public));
        setRequireApproval(
          d.require_approval !== undefined ? Boolean(d.require_approval) : !d.is_public,
        );
        setGroupUsername(d.group_username || '');
      }
      if (memRes.status === 'fulfilled') {
        const raw = memRes.value as any;
        setMembers(Array.isArray(raw) ? raw : Array.isArray(raw?.members) ? raw.members : []);
      }
      if (paidRes.status === 'fulfilled') {
        setPaidInfo(paidRes.value);
      } else {
        setPaidInfo(null);
      }
      if (invRes.status === 'fulfilled') {
        setInviteLink(invRes.value);
      } else {
        setInviteLink(null);
      }
    } finally {
      if (!controller.signal.aborted) setIsLoading(false);
    }
  }, [groupId, t]);

  useEffect(() => {
    loadData(true);
    return () => abortRef.current?.abort();
  }, [loadData]);

  const myRole = group?.my_role || members.find((m) => m.user_id === currentUser?.id)?.role;
  const isCreator = myRole === 'creator';
  const isAdmin = myRole === 'admin' || isCreator;
  const isPaidEnabled = Boolean(paidInfo?.paid?.enabled);
  const paidPrice = paidInfo?.paid?.price_stars ?? 0;

  const isDirty = Boolean(
    group &&
      (isPublic !== Boolean(group.is_public) ||
        requireApproval !==
          (group.require_approval !== undefined
            ? Boolean(group.require_approval)
            : !group.is_public) ||
        (isPublic && groupUsername.trim().replace(/^@/, '') !== (group.group_username || ''))),
  );

  const handleSave = useCallback(async () => {
    if (!group || isSaving || !isDirty) return;
    const cleanUsername = isPublic ? groupUsername.trim().replace(/^@/, '') : '';
    if (cleanUsername && !GROUP_USERNAME_REGEX.test(cleanUsername)) {
      showAlert(
        t('groups.settings.invalidUsernameTitle'),
        t('groups.settings.invalidUsernameBody'),
      );
      return;
    }
    setIsSaving(true);
    try {
      await groupsApi.updateGroupInfo(group.id, {
        title: group.title,
        description: group.description || '',
        is_public: isPublic,
        group_username: cleanUsername,
        require_approval: requireApproval,
      });
      await loadData(false);
      setInviteRefreshKey((k) => k + 1);
    } catch (err: any) {
      showAlert(t('groups.settings.saveErrorTitle'), getUserErrorMessage(err, t('groups.settings.saveErrorBody')));
    } finally {
      setIsSaving(false);
    }
  }, [group, isSaving, isDirty, isPublic, groupUsername, requireApproval, loadData]);

  const admins = members.filter((m) => m.role === 'creator' || m.role === 'admin');
  const showPaidRow = Boolean(isCreator && paidInfo && !groupId.startsWith('sub_'));
  const showInviteRow = Boolean(isAdmin && group && !isPublic && !groupId.startsWith('sub_'));

  return (
    <SafeAreaView style={styles.safeArea} edges={['top', 'left', 'right']}>
      {/* Header selalu di luar KeyboardAvoidingView */}
      <View style={styles.header}>
        <TouchableOpacity
          style={styles.headerBtn}
          onPress={onBack}
          hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
          accessibilityRole="button"
          accessibilityLabel={t('common.back')}
        >
          <Icon name="back" size={24} color={colors.textPrimary} />
        </TouchableOpacity>
        <Text style={styles.headerTitle} numberOfLines={1}>
          {t('groups.settings.headerTitle')}
        </Text>
        <TouchableOpacity
          style={[styles.headerBtn, !isDirty && styles.headerBtnHidden]}
          onPress={handleSave}
          disabled={!isDirty || isSaving}
          accessibilityRole="button"
          accessibilityLabel={t('groups.settings.saveA11y')}
        >
          {isSaving ? (
            <ActivityIndicator size="small" color={colors.accentPrimary} />
          ) : (
            <Icon
              name="check"
              size={24}
              color={isDirty ? colors.accentPrimary : colors.textMuted}
            />
          )}
        </TouchableOpacity>
      </View>

      {isLoading ? (
        <View style={styles.centerBox}>
          <ActivityIndicator size="large" color={colors.accentPrimary} />
        </View>
      ) : !group && loadError ? (
        <View style={[styles.centerBox, styles.errorStateWrap]}>
          <Icon name="alert" size={32} color={colors.colorError} />
          <Text style={styles.errorStateTitle}>
            {t('common.error')}
          </Text>
          <Text style={styles.errorStateBody}>
            {loadError}
          </Text>
          <TouchableOpacity
            onPress={() => { void loadData(true); }}
            activeOpacity={0.8}
            accessibilityRole="button"
            style={styles.errorRetryBtn}
          >
            <Text style={styles.errorRetryText}>
              {t('common.retry')}
            </Text>
          </TouchableOpacity>
        </View>
      ) : (
        <KeyboardAvoidingView
          style={styles.flex}
          behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        >
          <ScrollView
            style={styles.flex}
            contentContainerStyle={[
              styles.scrollContent,
              { paddingBottom: Math.max(insets.bottom + 24, 32) },
            ]}
            showsVerticalScrollIndicator={false}
          >
            {loadError ? (
              <View style={styles.errorBanner}>
                <Text style={styles.errorBannerText}>{loadError}</Text>
                <TouchableOpacity
                  onPress={() => { void loadData(false); }}
                  activeOpacity={0.75}
                  accessibilityRole="button"
                  style={styles.errorBannerRetry}
                >
                  <Text style={styles.errorBannerRetryText}>{t('common.retry')}</Text>
                </TouchableOpacity>
              </View>
            ) : null}
            {/* Seksi 1: AKSES & MONETISASI */}
            <GroupedSection
              title={t('groups.settings.sectionAccess')}
              footer={
                isPublic
                  ? t('groups.settings.footerPublic')
                  : t('groups.settings.footerPrivate')
              }
            >
              <GroupedRow
                icon={isPublic ? 'globe' : 'lock'}
                title={t('groups.new.publicTitle')}
                subtitle={isPublic ? t('groups.settings.publicSub') : t('groups.settings.privateSub')}
                rightElement={
                  <Switch
                    value={isPublic}
                    onValueChange={setIsPublic}
                    disabled={!isAdmin || isSaving}
                    trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                    thumbColor={colors.textOnAccent}
                  />
                }
              />

              {isPublic ? (
                <View style={styles.usernameWrap}>
                  <View style={styles.usernameBox}>
                    <Text style={styles.usernamePrefix}>@</Text>
                    <TextInput
                      style={styles.usernameInput}
                      value={groupUsername}
                      onChangeText={(t) => setGroupUsername(t.replace(/[^a-zA-Z0-9_]/g, ''))}
                      placeholder={t('groups.new.usernamePlaceholder')}
                      placeholderTextColor={colors.textMuted}
                      autoCapitalize="none"
                      autoCorrect={false}
                      maxLength={32}
                      editable={isAdmin && !isSaving}
                    />
                  </View>
                  <View style={styles.usernameDivider} />
                </View>
              ) : null}

              <GroupedRow
                icon="shield"
                title={t('groups.settings.requireApproval')}
                subtitle={
                  isPaidEnabled
                    ? t('groups.settings.requireApprovalPaidSub')
                    : t('groups.settings.requireApprovalSub')
                }
                isLast={!showPaidRow && !showInviteRow}
                rightElement={
                  <Switch
                    value={requireApproval}
                    onValueChange={setRequireApproval}
                    disabled={!isAdmin || isSaving}
                    trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                    thumbColor={colors.textOnAccent}
                  />
                }
              />

              {showPaidRow ? (
                <GroupedRow
                  icon="star"
                  iconColor={colors.colorWarning}
                  iconBg={colors.tintWarning10}
                  title={t('groups.settings.paidGroup')}
                  value={isPaidEnabled ? formatStars(paidPrice) : t('groups.settings.disabled')}
                  valueColor={isPaidEnabled ? colors.colorWarningText : colors.textSecondary}
                  onPress={() => setShowPaidSheet(true)}
                  isLast={!showInviteRow}
                />
              ) : null}

              {showInviteRow ? (
                <GroupedRow
                  icon="link"
                  title={t('groups.settings.inviteLink')}
                  value={inviteLink ? t('groups.settings.active') : t('groups.settings.notCreated')}
                  valueColor={inviteLink ? colors.accentPrimary : colors.textSecondary}
                  onPress={() => setShowInviteSheet(true)}
                  isLast
                />
              ) : null}
            </GroupedSection>

            {isDirty ? (
              <View style={styles.saveBar}>
                <TouchableOpacity
                  style={styles.saveBtn}
                  onPress={handleSave}
                  disabled={isSaving}
                  activeOpacity={0.8}
                >
                  {isSaving ? (
                    <ActivityIndicator size="small" color={colors.textOnAccent} />
                  ) : (
                    <Text style={styles.saveBtnText}>{t('groups.settings.saveChanges')}</Text>
                  )}
                </TouchableOpacity>
              </View>
            ) : null}

            {/* Seksi 1A-2: IZIN ANGGOTA GRUP */}
            {isAdmin ? (
              <GroupedSection
                title={t('groups.settings.sectionMemberPerms')}
                footer={t('groups.settings.footerMemberPerms')}
              >
                <GroupedRow
                  icon="chat"
                  iconColor={colors.accentPrimary}
                  iconBg={colors.tintAccent10}
                  title={t('groups.settings.allowSendMessages')}
                  subtitle={
                    memberPerms.send_messages
                      ? t('groups.settings.allowSendMessagesOn')
                      : t('groups.settings.allowSendMessagesOff')
                  }
                  rightElement={
                    <Switch
                      value={memberPerms.send_messages}
                      disabled={savingPerm}
                      onValueChange={async (nextVal) => {
                        const prev = memberPerms;
                        const updated: MemberPermissions = { ...prev, send_messages: nextVal };
                        setSavingPerm(true);
                        setMemberPerms(updated);
                        try {
                          const res = await groupsApi.updateGroupPermissions(groupId, {
                            member_permissions: updated,
                          });
                          if (res?.permissions?.member_permissions) {
                            setMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...res.permissions.member_permissions });
                          }
                        } catch (err: any) {
                          setMemberPerms(prev);
                          showAlert('Gagal Menyimpan Izin', err?.message || 'Tidak dapat mengubah izin kirim pesan.');
                        } finally {
                          setSavingPerm(false);
                        }
                      }}
                      trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                      thumbColor={colors.textOnAccent}
                    />
                  }
                />

                <GroupedRow
                  icon="image"
                  iconColor={colors.accentPrimary}
                  iconBg={colors.tintAccent10}
                  title={t('groups.settings.allowSendMedia')}
                  subtitle={t('groups.settings.allowSendMediaSub')}
                  rightElement={
                    <Switch
                      value={memberPerms.send_media}
                      disabled={savingPerm}
                      onValueChange={async (nextVal) => {
                        const prev = memberPerms;
                        const updated: MemberPermissions = { ...prev, send_media: nextVal };
                        setSavingPerm(true);
                        setMemberPerms(updated);
                        try {
                          const res = await groupsApi.updateGroupPermissions(groupId, {
                            member_permissions: updated,
                          });
                          if (res?.permissions?.member_permissions) {
                            setMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...res.permissions.member_permissions });
                          }
                        } catch (err: any) {
                          setMemberPerms(prev);
                          showAlert('Gagal Menyimpan Izin', err?.message || 'Tidak dapat mengubah izin kirim media.');
                        } finally {
                          setSavingPerm(false);
                        }
                      }}
                      trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                      thumbColor={colors.textOnAccent}
                    />
                  }
                />

                <GroupedRow
                  icon="link"
                  iconColor={colors.accentPrimary}
                  iconBg={colors.tintAccent10}
                  title={t('groups.settings.allowSendLinks')}
                  subtitle={t('groups.settings.allowSendLinksSub')}
                  rightElement={
                    <Switch
                      value={memberPerms.send_links}
                      disabled={savingPerm}
                      onValueChange={async (nextVal) => {
                        const prev = memberPerms;
                        const updated: MemberPermissions = { ...prev, send_links: nextVal };
                        setSavingPerm(true);
                        setMemberPerms(updated);
                        try {
                          const res = await groupsApi.updateGroupPermissions(groupId, {
                            member_permissions: updated,
                          });
                          if (res?.permissions?.member_permissions) {
                            setMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...res.permissions.member_permissions });
                          }
                        } catch (err: any) {
                          setMemberPerms(prev);
                          showAlert('Gagal Menyimpan Izin', err?.message || 'Tidak dapat mengubah izin kirim tautan.');
                        } finally {
                          setSavingPerm(false);
                        }
                      }}
                      trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                      thumbColor={colors.textOnAccent}
                    />
                  }
                />

                <GroupedRow
                  icon="mic"
                  iconColor={colors.accentPrimary}
                  iconBg={colors.tintAccent10}
                  title="Mulai Obrolan Suara"
                  subtitle="Anggota boleh memulai Meeting & Podcast gratis"
                  rightElement={
                    <Switch
                      value={memberPerms.start_voice_room !== false}
                      disabled={savingPerm}
                      onValueChange={async (nextVal) => {
                        const prev = memberPerms;
                        const updated: MemberPermissions = { ...prev, start_voice_room: nextVal };
                        setSavingPerm(true);
                        setMemberPerms(updated);
                        try {
                          const res = await groupsApi.updateGroupPermissions(groupId, {
                            member_permissions: updated,
                          });
                          if (res?.permissions?.member_permissions) {
                            setMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...res.permissions.member_permissions });
                          }
                        } catch (err: any) {
                          setMemberPerms(prev);
                          showAlert('Gagal Menyimpan Izin', err?.message || 'Tidak dapat mengubah izin obrolan suara anggota.');
                        } finally {
                          setSavingPerm(false);
                        }
                      }}
                      trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                      thumbColor={colors.textOnAccent}
                    />
                  }
                />

                <GroupedRow
                  icon="clock"
                  iconColor={colors.colorWarning}
                  iconBg={colors.tintWarning10}
                  title={t('groups.settings.slowMode')}
                  subtitle={t('groups.settings.slowModeSub')}
                  value={formatSlowModeLabel(memberPerms.slow_mode_seconds, language)}
                  valueColor={memberPerms.slow_mode_seconds > 0 ? colors.colorWarningText : colors.textSecondary}
                  onPress={() => setShowSlowModeSheet(true)}
                  disabled={savingPerm}
                  isLast
                />
              </GroupedSection>
            ) : null}

            {/* Seksi 1A-3: IZIN MODERASI ADMIN (Khusus Creator) */}
            {isCreator ? (
              <GroupedSection
                title={t('groups.settings.sectionAdminPerms')}
                footer={t('groups.settings.footerAdminPerms')}
              >
                <GroupedRow
                  icon="mute"
                  iconColor={colors.colorWarning}
                  iconBg={colors.tintWarning10}
                  title={t('groups.settings.allowAdminMute')}
                  subtitle={t('groups.settings.allowAdminMuteSub')}
                  rightElement={
                    <Switch
                      value={adminPerms.mute_members}
                      disabled={savingPerm}
                      onValueChange={async (nextVal) => {
                        const prev = adminPerms;
                        const updated: AdminPermissions = { ...prev, mute_members: nextVal };
                        setSavingPerm(true);
                        setAdminPerms(updated);
                        try {
                          const res = await groupsApi.updateGroupPermissions(groupId, {
                            default_admin_permissions: updated,
                          });
                          if (res?.permissions?.default_admin_permissions) {
                            setAdminPerms({ ...DEFAULT_ADMIN_PERMISSIONS, ...res.permissions.default_admin_permissions });
                          }
                        } catch (err: any) {
                          setAdminPerms(prev);
                          showAlert('Gagal Menyimpan Izin', err?.message || 'Tidak dapat mengubah izin bisukan Admin.');
                        } finally {
                          setSavingPerm(false);
                        }
                      }}
                      trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                      thumbColor={colors.textOnAccent}
                    />
                  }
                />

                <GroupedRow
                  icon="trash"
                  iconColor={colors.colorError}
                  iconBg={colors.tintError10}
                  title={t('groups.settings.allowAdminDelete')}
                  subtitle={t('groups.settings.allowAdminDeleteSub')}
                  rightElement={
                    <Switch
                      value={adminPerms.delete_messages}
                      disabled={savingPerm}
                      onValueChange={async (nextVal) => {
                        const prev = adminPerms;
                        const updated: AdminPermissions = { ...prev, delete_messages: nextVal };
                        setSavingPerm(true);
                        setAdminPerms(updated);
                        try {
                          const res = await groupsApi.updateGroupPermissions(groupId, {
                            default_admin_permissions: updated,
                          });
                          if (res?.permissions?.default_admin_permissions) {
                            setAdminPerms({ ...DEFAULT_ADMIN_PERMISSIONS, ...res.permissions.default_admin_permissions });
                          }
                        } catch (err: any) {
                          setAdminPerms(prev);
                          showAlert(t('groups.settings.permErrorTitle'), err?.message || t('groups.settings.permErrorGeneric'));
                        } finally {
                          setSavingPerm(false);
                        }
                      }}
                      trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                      thumbColor={colors.textOnAccent}
                    />
                  }
                />

                <GroupedRow
                  icon="edit"
                  iconColor={colors.accentPrimary}
                  iconBg={colors.tintAccent10}
                  title={t('groups.settings.allowAdminEditInfo')}
                  subtitle={t('groups.settings.allowAdminEditInfoSub')}
                  isLast
                  rightElement={
                    <Switch
                      value={adminPerms.edit_info}
                      disabled={savingPerm}
                      onValueChange={async (nextVal) => {
                        const prev = adminPerms;
                        const updated: AdminPermissions = { ...prev, edit_info: nextVal };
                        setSavingPerm(true);
                        setAdminPerms(updated);
                        try {
                          const res = await groupsApi.updateGroupPermissions(groupId, {
                            default_admin_permissions: updated,
                          });
                          if (res?.permissions?.default_admin_permissions) {
                            setAdminPerms({ ...DEFAULT_ADMIN_PERMISSIONS, ...res.permissions.default_admin_permissions });
                          }
                        } catch (err: any) {
                          setAdminPerms(prev);
                          showAlert(t('groups.settings.permErrorTitle'), err?.message || t('groups.settings.permErrorGeneric'));
                        } finally {
                          setSavingPerm(false);
                        }
                      }}
                      trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                      thumbColor={colors.textOnAccent}
                    />
                  }
                />
              </GroupedSection>
            ) : null}

            {/* Seksi 1B: LIVE STREAMING (hanya saat live_enabled aktif) */}
            {liveEnabled && isAdmin ? (
              <GroupedSection
                title={t('groups.settings.sectionLive')}
                footer={t('groups.settings.footerLive')}
              >
                {isCreator ? (
                  <GroupedRow
                    icon="video"
                    iconColor={colors.accentPrimary}
                    iconBg={colors.tintAccent10}
                    title={t('groups.settings.allowAdminLive')}
                    subtitle={t('groups.settings.allowAdminLiveSub')}
                    isLast={false}
                    rightElement={
                      <Switch
                        value={adminPerms.start_live}
                        disabled={savingPerm}
                        onValueChange={async (nextVal) => {
                          const prev = adminPerms;
                          const updated: AdminPermissions = { ...prev, start_live: nextVal };
                          setSavingPerm(true);
                          setAdminPerms(updated);
                          try {
                            const res = await groupsApi.updateGroupPermissions(groupId, {
                              default_admin_permissions: updated,
                            });
                            if (res?.permissions?.default_admin_permissions) {
                              setAdminPerms({ ...DEFAULT_ADMIN_PERMISSIONS, ...res.permissions.default_admin_permissions });
                            }
                          } catch (err: any) {
                            setAdminPerms(prev);
                            showAlert('Gagal Menyimpan Izin', err?.message || 'Tidak dapat mengubah izin Live Admin.');
                          } finally {
                            setSavingPerm(false);
                          }
                        }}
                        trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                        thumbColor={colors.textOnAccent}
                      />
                    }
                  />
                ) : null}
                {isCreator ? (
                  <GroupedRow
                    icon="mic"
                    iconColor={colors.accentPrimary}
                    iconBg={colors.tintAccent10}
                    title={t('voice.settings.startVoiceRoom')}
                    isLast={!onOpenLiveManagement}
                    rightElement={
                      <Switch
                        value={Boolean(adminPerms.start_voice_room)}
                        disabled={savingPerm}
                        onValueChange={async (nextVal) => {
                          const prev = adminPerms;
                          const updated: AdminPermissions = { ...prev, start_voice_room: nextVal };
                          setSavingPerm(true);
                          setAdminPerms(updated);
                          try {
                            const res = await groupsApi.updateGroupPermissions(groupId, {
                              default_admin_permissions: updated,
                            });
                            if (res?.permissions?.default_admin_permissions) {
                              setAdminPerms({ ...DEFAULT_ADMIN_PERMISSIONS, ...res.permissions.default_admin_permissions });
                            }
                          } catch (err: any) {
                            setAdminPerms(prev);
                            showAlert('Gagal Menyimpan Izin', err?.message || 'Tidak dapat mengubah izin Obrolan Suara Admin.');
                          } finally {
                            setSavingPerm(false);
                          }
                        }}
                        trackColor={{ false: colors.borderStrong, true: colors.accentPrimary }}
                        thumbColor={colors.textOnAccent}
                      />
                    }
                  />
                ) : null}
                {onOpenLiveManagement ? (
                  <GroupedRow
                    icon="star"
                    iconColor={colors.colorWarning}
                    iconBg={colors.tintWarning10}
                    title={t('groups.settings.liveDashboard')}
                    subtitle={t('groups.settings.liveDashboardSub')}
                    onPress={onOpenLiveManagement}
                    isLast
                  />
                ) : null}
              </GroupedSection>
            ) : null}

            {/* Seksi 2: ADMIN GRUP */}
            <GroupedSection title={t('groups.settings.sectionAdmins', { count: admins.length })}>
              {admins.map((m, idx) => {
                const isLast = idx === admins.length - 1;
                const isOwner = m.role === 'creator';
                return (
                  <View key={m.user_id}>
                    <TouchableOpacity
                      style={styles.adminRow}
                      onPress={() => onOpenUserProfile?.(m.user_id)}
                      disabled={!onOpenUserProfile}
                      activeOpacity={0.7}
                    >
                      <Avatar
                        name={m.display_name || m.username}
                        avatarUrl={m.avatar_url}
                        size={42}
                      />
                      <View style={styles.adminBody}>
                        <Text style={styles.adminName} numberOfLines={1}>
                          {m.display_name || m.username}
                          {m.user_id === currentUser?.id ? t('chats.new.meBadge') : ''}
                        </Text>
                        <Text style={styles.adminSub} numberOfLines={1}>
                          {isOwner ? t('groups.settings.ownerRoleSub') : t('groups.settings.adminRoleSub')}
                        </Text>
                      </View>
                      {onOpenUserProfile ? (
                        <Icon name="forward" size={16} color={colors.textMuted} />
                      ) : null}
                    </TouchableOpacity>
                    {!isLast ? <View style={styles.adminDivider} /> : null}
                  </View>
                );
              })}
            </GroupedSection>

            {/* Seksi 3: KEPEMILIKAN & ZONA BAHAYA (Khusus Pemilik Grup Induk) */}
            {isCreator && group && !group.parent_id ? (
              <GroupedSection title={t('groups.ownership.sectionTitle')}>
                {isGroupPendingDeletion(group.status) ? (
                  <GroupedRow
                    icon="checkCircle"
                    iconColor={colors.accentPrimary}
                    title={t('groups.ownership.restoreTitle')}
                    subtitle={t('groups.ownership.restoreSub', {
                      date: formatOwnershipDate(group.purge_after, language === 'en' ? 'en' : 'id'),
                    })}
                    disabled={restoringGroup}
                    isLast
                    onPress={() => {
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
                                loadData(false);
                              } catch (err: any) {
                                showAlert(t('common.error'), err?.message || t('common.error'));
                              } finally {
                                setRestoringGroup(false);
                              }
                            },
                          },
                        ],
                      );
                    }}
                  />
                ) : (
                  <>
                    {members.length > 1 ? (
                      <GroupedRow
                        icon="crown"
                        iconColor={colors.colorWarning}
                        iconBg={colors.tintWarning10}
                        title={t('groups.ownership.transferTitle')}
                        subtitle={t('groups.ownership.transferSub')}
                        onPress={() => setShowTransferModal(true)}
                      />
                    ) : null}
                    <GroupedRow
                      icon="trash"
                      title={t('groups.ownership.deleteTitle')}
                      subtitle={t('groups.ownership.deleteSub')}
                      destructive
                      isLast
                      onPress={() => setShowDeleteModal(true)}
                    />
                  </>
                )}
              </GroupedSection>
            ) : null}
          </ScrollView>
        </KeyboardAvoidingView>
      )}

      {group && currentUser?.id ? (
        <>
          <TransferOwnershipModal
            visible={showTransferModal}
            groupId={groupId}
            currentUserId={currentUser.id}
            members={members}
            isPaid={Boolean(paidInfo?.paid?.enabled || group.is_paid)}
            onClose={() => setShowTransferModal(false)}
            onTransferred={(target) => {
              setShowTransferModal(false);
              showAlert(
                t('groups.ownership.transferSuccessTitle'),
                t('groups.ownership.transferSuccessBody', {
                  name: target.display_name || `@${target.username}`,
                }),
              );
              loadData(false);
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
              loadData(false);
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
          <Pressable
            style={StyleSheet.absoluteFill}
            onPress={() => setShowPaidSheet(false)}
          />
          <View
            style={[
              styles.sheetCard,
              { paddingBottom: Math.max(insets.bottom, spacing.lg) },
            ]}
          >
            <View style={styles.sheetHandle} />
            <View style={styles.sheetHeader}>
              <Text style={styles.sheetTitle}>{t('groups.settings.paidSheetTitle')}</Text>
              <TouchableOpacity
                onPress={() => setShowPaidSheet(false)}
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
              {group ? (
                <PaidGroupSection
                  groupId={groupId}
                  isPublic={isPublic}
                  requireApproval={requireApproval}
                  onLinkReset={() => {
                    setInviteRefreshKey((k) => k + 1);
                    loadData(false);
                  }}
                />
              ) : null}
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>

      {/* Bottom Sheet: Pilih Mode Lambat (Flush Bottom) */}
      <Modal
        visible={showSlowModeSheet}
        transparent
        statusBarTranslucent
        animationType="slide"
        onRequestClose={() => setShowSlowModeSheet(false)}
      >
        <KeyboardAvoidingView
          style={styles.sheetOverlay}
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        >
          <Pressable
            style={StyleSheet.absoluteFill}
            onPress={() => setShowSlowModeSheet(false)}
          />
          <View
            style={[
              styles.sheetCard,
              { paddingBottom: Math.max(insets.bottom, spacing.lg) },
            ]}
          >
            <View style={styles.sheetHandle} />
            <View style={styles.sheetHeader}>
              <Text style={styles.sheetTitle}>{t('groups.settings.slowModeSheetTitle')}</Text>
              <TouchableOpacity
                onPress={() => setShowSlowModeSheet(false)}
                style={styles.sheetCloseBtn}
                accessibilityLabel={t('common.close')}
              >
                <Icon name="close" size={20} color={colors.textSecondary} />
              </TouchableOpacity>
            </View>
            <ScrollView style={styles.sheetScroll} showsVerticalScrollIndicator={false}>
              {slowModeOptions.map((opt, idx) => {
                const active = memberPerms.slow_mode_seconds === opt.seconds;
                return (
                  <GroupedRow
                    key={opt.seconds}
                    icon="clock"
                    iconColor={active ? colors.accentPrimary : colors.textSecondary}
                    title={opt.label}
                    showChevron={false}
                    isLast={idx === slowModeOptions.length - 1}
                    rightElement={
                      active ? <Icon name="check" size={18} color={colors.accentPrimary} /> : null
                    }
                    onPress={async () => {
                      const prev = memberPerms;
                      const updated: MemberPermissions = { ...prev, slow_mode_seconds: opt.seconds };
                      setShowSlowModeSheet(false);
                      setSavingPerm(true);
                      setMemberPerms(updated);
                      try {
                        const res = await groupsApi.updateGroupPermissions(groupId, {
                          member_permissions: updated,
                        });
                        if (res?.permissions?.member_permissions) {
                          setMemberPerms({ ...DEFAULT_MEMBER_PERMISSIONS, ...res.permissions.member_permissions });
                        }
                      } catch (err: any) {
                        setMemberPerms(prev);
                        showAlert('Gagal Menyimpan', err?.message || 'Tidak dapat mengubah Mode Lambat.');
                      } finally {
                        setSavingPerm(false);
                      }
                    }}
                  />
                );
              })}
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
          <Pressable
            style={StyleSheet.absoluteFill}
            onPress={() => setShowInviteSheet(false)}
          />
          <View
            style={[
              styles.sheetCard,
              { paddingBottom: Math.max(insets.bottom, spacing.lg) },
            ]}
          >
            <View style={styles.sheetHandle} />
            <View style={styles.sheetHeader}>
              <Text style={styles.sheetTitle}>{t('groups.settings.inviteSheetTitle')}</Text>
              <TouchableOpacity
                onPress={() => setShowInviteSheet(false)}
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
              {group ? (
                <InviteLinkSection
                  groupId={groupId}
                  groupTitle={group.title}
                  onMembersChanged={() => loadData(false)}
                  refreshKey={inviteRefreshKey}
                />
              ) : null}
            </ScrollView>
          </View>
        </KeyboardAvoidingView>
      </Modal>
    </SafeAreaView>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    safeArea: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    flex: {
      flex: 1,
    },
    header: {
      height: 56,
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.sm,
      backgroundColor: colors.bgBase,
    },
    headerBtn: {
      width: 44,
      height: 44,
      borderRadius: 22,
      alignItems: 'center',
      justifyContent: 'center',
    },
    headerBtnHidden: {
      opacity: 0.35,
    },
    headerTitle: {
      flex: 1,
      fontSize: 18,
      fontWeight: '700',
      color: colors.textPrimary,
      marginHorizontal: spacing.xs,
    },
    centerBox: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
    },
    scrollContent: {
      paddingTop: spacing.xs,
    },
    usernameWrap: {
      paddingHorizontal: spacing.md,
      paddingTop: 4,
      paddingBottom: 10,
    },
    usernameBox: {
      flexDirection: 'row',
      alignItems: 'center',
      backgroundColor: colors.bgInput,
      borderRadius: radius.md,
      paddingHorizontal: 12,
      height: 44,
    },
    usernamePrefix: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.accentPrimary,
      marginRight: 4,
    },
    usernameInput: {
      flex: 1,
      fontSize: 14.5,
      color: colors.textPrimary,
      paddingVertical: 0,
    },
    usernameDivider: {
      height: StyleSheet.hairlineWidth,
      backgroundColor: colors.borderSubtle,
      marginTop: 10,
    },
    saveBar: {
      paddingHorizontal: spacing.lg,
      marginTop: spacing.md,
    },
    saveBtn: {
      height: 48,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    saveBtnText: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    adminRow: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      paddingVertical: 12,
      gap: 12,
    },
    adminBody: {
      flex: 1,
      minWidth: 0,
    },
    adminName: {
      fontSize: 15,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    adminSub: {
      fontSize: 12.5,
      color: colors.textSecondary,
      marginTop: 2,
    },
    adminDivider: {
      height: StyleSheet.hairlineWidth,
      backgroundColor: colors.borderSubtle,
      marginLeft: 68,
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
    errorStateWrap: {
      paddingHorizontal: spacing.xxl,
      gap: spacing.sm,
    },
    errorStateTitle: {
      fontSize: 16,
      fontWeight: '700',
      color: colors.textPrimary,
      textAlign: 'center',
    },
    errorStateBody: {
      fontSize: 14,
      color: colors.textSecondary,
      textAlign: 'center',
      lineHeight: 20,
    },
    errorRetryBtn: {
      marginTop: spacing.xs,
      paddingHorizontal: spacing.xl,
      paddingVertical: spacing.sm + 2,
      borderRadius: radius.full,
      backgroundColor: colors.accentFill,
    },
    errorRetryText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    errorBanner: {
      marginBottom: spacing.md,
      borderRadius: 12,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.colorError,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm,
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      gap: spacing.sm,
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
  });
