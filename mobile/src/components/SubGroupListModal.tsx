/**
 * SubGroupListModal — M-Mobile-8.2B & 8.2C
 * Bottom-sheet drawer showing all active forum topics under a parent group.
 *
 * Features:
 *  - Real-time TTL countdown badge per topic
 *  - Access control flow: Join (public) / Request (private) / Pending / Admin review
 *  - "Buat Topik Baru" (admin/creator only) → opens CreateSubGroupModal
 *  - Admin join-request review → opens JoinRequestsModal
 *
 * Conforms to:
 *  - Mandatory Dual-Platform Frontend Architecture Rule
 *  - Slow & Flaky Server Resilience Rule (AbortController 15s)
 *  - Immutable UUID-Only Checking (DEC-008 / DEC-031)
 *  - Mandatory Frontend Design System & Token Compliance Rule
 */

import React, {
  useState,
  useEffect,
  useCallback,
  useRef,
  useMemo,
} from 'react';
import {
  View,
  Text,
  StyleSheet,
  Modal,
  FlatList,
  TouchableOpacity,
  ActivityIndicator,
  RefreshControl,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { subgroupsApi } from '../api/subgroups';
import { SubGroup, GroupRole, Conversation } from '../api/types';
import { Avatar } from './Avatar';
import { CreateSubGroupModal } from './CreateSubGroupModal';
import { JoinRequestsModal } from './JoinRequestsModal';
import { useTheme, useThemedStyles, ColorTokens } from '../theme';
import { useI18n } from '../i18n';
import { IconText } from './IconText';
import { Icon } from './Icon';
import { spacing, radius, shadows } from '../theme/spacing';
import { showAlert } from '../services/dialog';
import { getUserErrorMessage, isAbortedByCaller } from '../utils/errorNormalizer';
import { formatTtlRemaining } from '../utils/ttlCountdown';
import { expireOutcomeMessage, extendChoices, extendSuccessMessage } from '../utils/entitlement';

// ─── Props ────────────────────────────────────────────────────────────────────

export interface SubGroupListModalProps {
  memoryEnabled?: boolean;
  visible: boolean;
  parentGroupId: string;
  parentGroupTitle: string;
  /** Current user's role in the parent group */
  currentUserRole: GroupRole | undefined;
  /** Current user's UUID (immutable) */
  currentUserId: string;
  onClose: () => void;
  /** Called when user successfully joins / is approved for a sub-group */
  onEnterSubGroup: (subGroupConversation: Conversation) => void;
}

// ─── TTL Countdown Helpers ────────────────────────────────────────────────────

function isExpired(expiresAt: string): boolean {
  return new Date(expiresAt).getTime() <= Date.now();
}

// ─── Component ────────────────────────────────────────────────────────────────

export const SubGroupListModal: React.FC<SubGroupListModalProps> = ({
  visible,
  memoryEnabled = false,
  parentGroupId,
  parentGroupTitle,
  currentUserRole,
  currentUserId,
  onClose,
  onEnterSubGroup,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();

  const [subGroups, setSubGroups] = useState<SubGroup[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [isRefreshing, setIsRefreshing] = useState(false);
  const [joiningId, setJoiningId] = useState<string | null>(null);
  const [requestingId, setRequestingId] = useState<string | null>(null);
  const [expiringId, setExpiringId] = useState<string | null>(null);
  const [extendingId, setExtendingId] = useState<string | null>(null);

  // Child modal state
  const [showCreate, setShowCreate] = useState(false);
  const [joinRequestsSubGroup, setJoinRequestsSubGroup] = useState<SubGroup | null>(null);

  const abortRef = useRef<AbortController | null>(null);

  const isAdminOrCreator = currentUserRole === 'admin' || currentUserRole === 'creator';

  // ── Load sub-groups ───────────────────────────────────────────────────────

  const loadSubGroups = useCallback(async (silent = false) => {
    if (!visible || !parentGroupId) return;

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    if (!silent) setIsLoading(true);
    try {
      const data = await subgroupsApi.listSubGroups(parentGroupId, controller.signal);
      const list = Array.isArray(data) ? data : ((data as any)?.subgroups || []);
      setSubGroups(list);
    } catch (err: any) {
      if (!isAbortedByCaller(err) && err?.name !== 'AbortError') {
        showAlert('Gagal memuat topik', getUserErrorMessage(err, 'Silakan tarik ke bawah untuk mencoba lagi.'));
      }
    } finally {
      setIsLoading(false);
      setIsRefreshing(false);
    }
  }, [visible, parentGroupId]);

  useEffect(() => {
    if (visible) loadSubGroups();
    return () => { abortRef.current?.abort(); };
  }, [visible, loadSubGroups]);

  const handleRefresh = useCallback(() => {
    setIsRefreshing(true);
    loadSubGroups(true);
  }, [loadSubGroups]);

  // ── Akhiri topik sekarang (admin/creator) ────────────────────────────────

  const handleExpireNow = useCallback(
    (sub: SubGroup) => {
      if (expiringId) return;
      showAlert(
        'Akhiri topik sekarang?',
        `Forum "${sub.title}" akan berakhir dan tidak dapat menerima pesan baru. Riwayat diskusi tetap dapat dibaca.${memoryEnabled ? ' Ringkasan topik dibuat untuk ditinjau admin bila kuota ringkasan AI masih tersedia.' : ''}`,
        [
          { text: 'Batal', style: 'cancel' },
          {
            text: 'Akhiri',
            style: 'destructive',
            onPress: async () => {
              setExpiringId(sub.id);
              const controller = new AbortController();
              const timer = setTimeout(() => controller.abort(), 15_000);
              try {
                const outcome = await subgroupsApi.expireSubGroup(parentGroupId, sub.id, controller.signal);
                await loadSubGroups(true);
                showAlert('Topik diakhiri', expireOutcomeMessage(outcome.memory, !!memoryEnabled));
              } catch (err: any) {
                if (!isAbortedByCaller(err) && err?.name !== 'AbortError') {
                  showAlert('Gagal mengakhiri topik', getUserErrorMessage(err, 'Silakan coba lagi.'));
                }
              } finally {
                clearTimeout(timer);
                setExpiringId(null);
              }
            },
          },
        ]
      );
    },
    [expiringId, parentGroupId, loadSubGroups, memoryEnabled]
  );

  // ── Perpanjang masa aktif topik (pembuat forum berpaket Pro; server memutuskan) ──

  const doExtend = useCallback(
    async (sub: SubGroup, days: number) => {
      setExtendingId(sub.id);
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 15_000);
      try {
        const res = await subgroupsApi.extendSubGroup(parentGroupId, sub.id, days, controller.signal);
        await loadSubGroups(true);
        showAlert('Topik diperpanjang', extendSuccessMessage(res.added_days, res.extend_remaining_days));
      } catch (err: any) {
        if (!isAbortedByCaller(err) && err?.name !== 'AbortError') {
          showAlert('Gagal memperpanjang topik', getUserErrorMessage(err, 'Silakan coba lagi.'));
        }
      } finally {
        clearTimeout(timer);
        setExtendingId(null);
      }
    },
    [parentGroupId, loadSubGroups]
  );

  const handleExtend = useCallback(
    (sub: SubGroup) => {
      if (extendingId) return;
      const choices = extendChoices(sub.extended_days);
      if (choices.length === 0) {
        showAlert('Jatah perpanjangan habis', 'Forum ini sudah diperpanjang sampai batas 30 hari dan tidak dapat diperpanjang lagi.');
        return;
      }
      showAlert(
        'Perpanjang masa aktif topik?',
        `Forum "${sub.title}" akan diperpanjang. Pilih 1 sampai 3 hari per perpanjangan; total maksimal 30 hari per forum. Perpanjangan hanya bisa dilakukan selagi forum masih aktif.`,
        [
          { text: 'Batal', style: 'cancel' },
          ...choices.map((d) => ({ text: `+${d} hari`, onPress: () => { void doExtend(sub, d); } })),
        ]
      );
    },
    [extendingId, doExtend]
  );

  // ── Join public topic ─────────────────────────────────────────────────────

  const handleJoinPublic = useCallback(async (sub: SubGroup) => {
    if (joiningId) return;
    setJoiningId(sub.id);

    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 15_000);
    try {
      await subgroupsApi.joinPublicSubGroup(sub.id, controller.signal);
      // Build a lightweight Conversation object to open ChatScreen
      const conv: Conversation = {
        id: sub.id,
        title: sub.title,
        description: sub.description,
        type: 'subgroup',
        is_subgroup: true,
        member_count: sub.member_count,
        my_role: sub.my_role,
      };
      onClose();
      onEnterSubGroup(conv);
    } catch (err: any) {
      if (!isAbortedByCaller(err) && err?.name !== 'AbortError') {
        showAlert('Gagal bergabung', getUserErrorMessage(err, 'Silakan coba lagi.'));
      }
    } finally {
      clearTimeout(timer);
      setJoiningId(null);
    }
  }, [joiningId, onClose, onEnterSubGroup]);

  // ── Open already-joined topic ─────────────────────────────────────────────

  const handleOpenMember = useCallback((sub: SubGroup) => {
    const conv: Conversation = {
      id: sub.id,
      title: sub.title,
      description: sub.description,
      type: 'subgroup',
      is_subgroup: true,
      member_count: sub.member_count,
      my_role: sub.my_role,
    };
    onClose();
    onEnterSubGroup(conv);
  }, [onClose, onEnterSubGroup]);

  // ── Request join for private topic ────────────────────────────────────────

  const handleRequestJoin = useCallback(async (sub: SubGroup) => {
    if (requestingId) return;
    setRequestingId(sub.id);

    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 15_000);
    try {
      await subgroupsApi.requestJoinPrivateSubGroup(sub.id, controller.signal);
      // Update local state: mark as pending
      setSubGroups((prev) =>
        prev.map((s) =>
          s.id === sub.id ? { ...s, has_pending_request: true } : s
        )
      );
    } catch (err: any) {
      if (!isAbortedByCaller(err) && err?.name !== 'AbortError') {
        showAlert('Gagal mengajukan izin', getUserErrorMessage(err, 'Silakan coba lagi.'));
      }
    } finally {
      clearTimeout(timer);
      setRequestingId(null);
    }
  }, [requestingId]);

  // ── Created callback ──────────────────────────────────────────────────────

  const handleSubGroupCreated = useCallback((newSub: SubGroup) => {
    setSubGroups((prev) => [newSub, ...prev]);
  }, []);

  // ── Sorted: active first, expired last ───────────────────────────────────

  const sortedSubGroups = useMemo(() => {
    const list = Array.isArray(subGroups) ? subGroups : [];
    return [...list].sort((a, b) => {
      const aExp = isExpired(a.expires_at) ? 1 : 0;
      const bExp = isExpired(b.expires_at) ? 1 : 0;
      if (aExp !== bExp) return aExp - bExp;
      return new Date(b.created_at).getTime() - new Date(a.created_at).getTime();
    });
  }, [subGroups]);

  // ── Render each forum topic card ──────────────────────────────────────────

  const renderSubGroup = useCallback(
    ({ item: sub }: { item: SubGroup }) => {
      const expired = isExpired(sub.expires_at) || sub.status === 'expired';
      const ttlLabel = formatTtlRemaining(sub.expires_at);
      const isJoining = joiningId === sub.id;
      const isRequesting = requestingId === sub.id;

      return (
        <View style={[styles.card, expired && styles.cardExpired]}>
          {/* Card header */}
          <View style={styles.cardHeader}>
            <View style={styles.cardTitleRow}>
              <Text style={styles.cardTitle} numberOfLines={1}>
                {sub.title}
              </Text>
              <View style={[styles.accessBadge, !sub.is_public && styles.accessBadgePrivate]}>
                <IconText style={styles.accessBadgeText}>
                  {sub.is_public ? t('groups.forum.publicBadge') : t('groups.forum.privateBadge')}
                </IconText>
              </View>
            </View>

            {/* TTL badge */}
            <View style={[styles.ttlBadge, expired && styles.ttlBadgeExpired]}>
              <IconText style={[styles.ttlBadgeText, expired && styles.ttlBadgeTextExpired]}>
                ⏱ {ttlLabel}
              </IconText>
            </View>
          </View>

          {/* Description */}
          {sub.description ? (
            <Text style={styles.cardDesc} numberOfLines={2}>
              {sub.description}
            </Text>
          ) : null}

          {/* Footer: member count + action */}
          <View style={styles.cardFooter}>
            <IconText style={styles.memberCount}>
              👥 {t('chats.new.membersCount', { count: sub.member_count })}
            </IconText>

            {expired && !sub.is_member ? (
              <View style={styles.expiredChip}>
                <IconText style={styles.expiredChipText}>{t('groups.forum.lockedChip')}</IconText>
              </View>
            ) : sub.is_member ? (
              // Already a member → open directly
              <TouchableOpacity
                style={[styles.actionBtn, styles.actionBtnPrimary]}
                onPress={() => handleOpenMember(sub)}
                activeOpacity={0.8}
              >
                <Text style={styles.actionBtnPrimaryText}>{expired ? t('groups.forum.openHistory') : t('groups.forum.openChat')}</Text>
              </TouchableOpacity>
            ) : sub.is_public !== false ? (
              // Public topic → join directly
              <TouchableOpacity
                style={[styles.actionBtn, styles.actionBtnPrimary, isJoining && styles.actionBtnDisabled]}
                onPress={() => handleJoinPublic(sub)}
                disabled={!!isJoining}
                activeOpacity={0.8}
              >
                {isJoining ? (
                  <ActivityIndicator size="small" color={colors.textOnAccent} />
                ) : (
                  <Text style={styles.actionBtnPrimaryText}>{t('groups.forum.joinAndOpen')}</Text>
                )}
              </TouchableOpacity>
            ) : sub.has_pending_request ? (
              // Private + pending request
              <View style={[styles.actionBtn, styles.actionBtnPending]}>
                <IconText style={styles.actionBtnPendingText}>{t('groups.forum.pendingPermission')}</IconText>
              </View>
            ) : (
              // Private + no request yet → request to join
              <TouchableOpacity
                style={[styles.actionBtn, styles.actionBtnSecondary, isRequesting && styles.actionBtnDisabled]}
                onPress={() => handleRequestJoin(sub)}
                disabled={!!isRequesting}
                activeOpacity={0.8}
              >
                {isRequesting ? (
                  <ActivityIndicator size="small" color={colors.accentPrimary} />
                ) : (
                  <IconText style={styles.actionBtnSecondaryText}>{t('groups.forum.requestPermission')}</IconText>
                )}
              </TouchableOpacity>
            )}
          </View>

          {/* Admin: join-request review button */}
          {isAdminOrCreator && !sub.is_public && !expired && (
            <TouchableOpacity
              style={styles.reviewRequestsBtn}
              onPress={() => setJoinRequestsSubGroup(sub)}
              activeOpacity={0.75}
            >
              <IconText style={styles.reviewRequestsBtnText}>
                📋 Tinjau Permohonan Izin
              </IconText>
            </TouchableOpacity>
          )}

          {/* Pembuat forum: perpanjang masa aktif (Pro) */}
          {!expired && sub.created_by === currentUserId && (
            <TouchableOpacity
              style={[styles.reviewRequestsBtn, extendingId === sub.id && styles.actionBtnDisabled]}
              onPress={() => handleExtend(sub)}
              disabled={!!extendingId}
              activeOpacity={0.75}
              accessibilityRole="button"
              accessibilityLabel={`Perpanjang topik ${sub.title}`}
            >
              {extendingId === sub.id ? (
                <ActivityIndicator size="small" color={colors.accentPrimary} />
              ) : (
                <Text style={styles.reviewRequestsBtnText}>Perpanjang Masa Aktif</Text>
              )}
            </TouchableOpacity>
          )}

          {/* Admin: akhiri topik sekarang (bypass TTL) */}
          {isAdminOrCreator && !expired && (
            <TouchableOpacity
              style={[styles.reviewRequestsBtn, expiringId === sub.id && styles.actionBtnDisabled]}
              onPress={() => handleExpireNow(sub)}
              disabled={!!expiringId}
              activeOpacity={0.75}
              accessibilityRole="button"
              accessibilityLabel={`Akhiri topik ${sub.title}`}
            >
              {expiringId === sub.id ? (
                <ActivityIndicator size="small" color={colors.colorError} />
              ) : (
                <Text style={styles.expireBtnText}>Akhiri Topik Sekarang</Text>
              )}
            </TouchableOpacity>
          )}
        </View>
      );
    },
    [joiningId, requestingId, expiringId, extendingId, currentUserId, isAdminOrCreator, handleJoinPublic, handleOpenMember, handleRequestJoin, handleExpireNow, handleExtend]
  );

  const ListEmpty = (
    <View style={styles.emptyContainer}>
      <IconText style={styles.emptyIcon}>🏛️</IconText>
      <Text style={styles.emptyTitle}>Belum Ada Topik</Text>
      <Text style={styles.emptyDesc}>
        {isAdminOrCreator
          ? 'Buat topik forum pertama untuk memulai diskusi terfokus.'
          : 'Admin grup belum membuat topik forum.'}
      </Text>
    </View>
  );

  // ─── Render ───────────────────────────────────────────────────────────────

  return (
    <>
      <Modal
        visible={visible}
        animationType="slide"
        transparent
        statusBarTranslucent
        onRequestClose={onClose}
      >
        <View style={styles.backdrop}>
          <View style={[styles.sheet, { paddingBottom: Math.max(insets.bottom, spacing.sm) }]}>
            {/* Header */}
            <View style={styles.header}>
              <View style={styles.headerLeft}>
                <IconText style={styles.headerTitle}>🏛️ Forum</IconText>
                <Text style={styles.headerSubtitle} numberOfLines={1}>
                  {parentGroupTitle}
                </Text>
              </View>

              <View style={styles.headerActions}>
                {/* Create topic (admin only) */}
                {isAdminOrCreator && (
                  <TouchableOpacity
                    style={styles.createBtn}
                    onPress={() => setShowCreate(true)}
                    activeOpacity={0.8}
                    hitSlop={{ top: 8, bottom: 8, left: 8, right: 8 }}
                  >
                    <Text style={styles.createBtnText}>+ Buat Topik</Text>
                  </TouchableOpacity>
                )}

                <TouchableOpacity
                  style={styles.closeBtn}
                  onPress={onClose}
                  hitSlop={{ top: 12, bottom: 12, left: 12, right: 12 }}
                >
                  <Icon name="close" size={16} color={colors.textSecondary} />
                </TouchableOpacity>
              </View>
            </View>

            {/* List */}
            {isLoading ? (
              <View style={styles.loadingContainer}>
                <ActivityIndicator size="large" color={colors.accentPrimary} />
                <Text style={styles.loadingText}>Memuat topik forum...</Text>
              </View>
            ) : (
              <FlatList
                data={sortedSubGroups}
                keyExtractor={(item) => item.id}
                renderItem={renderSubGroup}
                contentContainerStyle={
                  sortedSubGroups.length === 0 ? { flex: 1 } : { padding: spacing.lg }
                }
                ItemSeparatorComponent={() => <View style={{ height: spacing.md }} />}
                ListEmptyComponent={ListEmpty}
                showsVerticalScrollIndicator={false}
                refreshControl={
                  <RefreshControl
                    refreshing={isRefreshing}
                    onRefresh={handleRefresh}
                    tintColor={colors.accentPrimary}
                  />
                }
              />
            )}
          </View>
        </View>
      </Modal>

      {/* Create sub-group modal */}
      <CreateSubGroupModal
        visible={showCreate}
        parentGroupId={parentGroupId}
        parentGroupTitle={parentGroupTitle}
        showMemoryHint={memoryEnabled}
        onClose={() => setShowCreate(false)}
        onCreated={handleSubGroupCreated}
      />

      {/* Join requests modal (admin only) */}
      {joinRequestsSubGroup && (
        <JoinRequestsModal
          visible={!!joinRequestsSubGroup}
          subGroupId={joinRequestsSubGroup.id}
          subGroupTitle={joinRequestsSubGroup.title}
          onClose={() => setJoinRequestsSubGroup(null)}
          onRequestActioned={() => loadSubGroups(true)}
        />
      )}
    </>
  );
};

// ─── Styles ───────────────────────────────────────────────────────────────────

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(9, 13, 22, 0.80)',
    justifyContent: 'flex-end',
  },
  sheet: {
    backgroundColor: colors.bgCardSolid,
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    maxHeight: '88%',
    ...shadows.modal,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.xl,
    paddingBottom: spacing.lg,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  headerLeft: { flex: 1 },
  headerTitle: {
    fontSize: 18,
    fontWeight: '800',
    color: colors.textPrimary,
    letterSpacing: 0.2,
  },
  headerSubtitle: {
    fontSize: 13,
    color: colors.textSecondary,
    marginTop: 2,
  },
  headerActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  createBtn: {
    backgroundColor: colors.tintAccent20,
    borderWidth: 1,
    borderColor: colors.accentPrimary,
    borderRadius: radius.full,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs + 2,
  },
  createBtnText: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.accentPrimary,
  },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    backgroundColor: colors.bgElevated,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    alignItems: 'center',
    justifyContent: 'center',
  },
  loadingContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingVertical: spacing.huge,
    gap: spacing.md,
  },
  loadingText: {
    fontSize: 14,
    color: colors.textMuted,
  },
  // ── Topic card ──────────────────────────────────────────────────────────────
  card: {
    backgroundColor: colors.bgElevated,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    borderRadius: radius.lg,
    padding: spacing.lg,
    ...shadows.card,
  },
  cardExpired: {
    opacity: 0.55,
    borderColor: colors.borderSubtle,
  },
  cardHeader: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
    marginBottom: spacing.sm,
    gap: spacing.sm,
  },
  cardTitleRow: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    flexWrap: 'wrap',
  },
  cardTitle: {
    fontSize: 15,
    fontWeight: '700',
    color: colors.textPrimary,
    flexShrink: 1,
  },
  accessBadge: {
    backgroundColor: 'rgba(16, 185, 129, 0.12)',
    borderWidth: 1,
    borderColor: colors.colorSuccess,
    borderRadius: radius.full,
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
  },
  accessBadgePrivate: {
    backgroundColor: colors.tintError10,
    borderColor: colors.colorError,
  },
  accessBadgeText: {
    fontSize: 10,
    fontWeight: '700',
    color: colors.textSecondary,
  },
  ttlBadge: {
    backgroundColor: colors.tintAccent10,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.sm,
    paddingVertical: 2,
  },
  ttlBadgeExpired: {
    backgroundColor: colors.tintError10,
  },
  ttlBadgeText: {
    fontSize: 11,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  ttlBadgeTextExpired: {
    color: colors.colorError,
  },
  cardDesc: {
    fontSize: 13,
    color: colors.textSecondary,
    marginBottom: spacing.md,
    lineHeight: 18,
  },
  cardFooter: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.sm,
    marginTop: spacing.sm,
  },
  memberCount: {
    fontSize: 12,
    color: colors.textMuted,
  },
  // ── Action buttons ──────────────────────────────────────────────────────────
  actionBtn: {
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.sm,
    borderRadius: radius.md,
    minHeight: 36,
    alignItems: 'center',
    justifyContent: 'center',
    minWidth: 110,
  },
  actionBtnDisabled: { opacity: 0.55 },
  actionBtnPrimary: {
    backgroundColor: colors.accentFill,
  },
  actionBtnPrimaryText: {
    fontSize: 13,
    fontWeight: '700',
    color: colors.textOnAccent,
  },
  actionBtnSecondary: {
    backgroundColor: colors.tintError10,
    borderWidth: 1,
    borderColor: colors.colorError,
  },
  actionBtnSecondaryText: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.colorError,
  },
  actionBtnPending: {
    backgroundColor: colors.bgElevated,
    borderWidth: 1,
    borderColor: colors.borderDefault,
  },
  actionBtnPendingText: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.textMuted,
  },
  expiredChip: {
    backgroundColor: colors.tintError10,
    borderRadius: radius.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs,
  },
  expiredChipText: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.colorError,
  },
  reviewRequestsBtn: {
    marginTop: spacing.md,
    paddingVertical: spacing.sm,
    borderTopWidth: 1,
    borderTopColor: colors.borderSubtle,
    alignItems: 'center',
  },
  reviewRequestsBtnText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  expireBtnText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.colorError,
  },
  // ── Empty state ─────────────────────────────────────────────────────────────
  emptyContainer: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.xxl,
    paddingVertical: spacing.huge,
  },
  emptyIcon: { fontSize: 48, marginBottom: spacing.lg },
  emptyTitle: {
    fontSize: 17,
    fontWeight: '700',
    color: colors.textPrimary,
    marginBottom: spacing.sm,
    textAlign: 'center',
  },
  emptyDesc: {
    fontSize: 13,
    color: colors.textMuted,
    textAlign: 'center',
    lineHeight: 18,
  },
});
