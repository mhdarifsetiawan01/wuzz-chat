/**
 * GroupPreviewModal — DEC-012: Public Group Discovery & Preview Confirmation
 * Aurora Glassmorphism modal to prevent accidental auto-joins when discovering public groups.
 *
 * Conforms to:
 *  - Mandatory Dual-Platform Frontend Architecture Rule
 *  - Slow & Flaky Server Resilience Rule (AbortController 15s, anti-double-action)
 *  - Mandatory Frontend Design System & Token Compliance Rule
 */

import React, { useState, useEffect, useRef } from 'react';
import {
  View,
  Text,
  StyleSheet,
  Modal,
  TouchableOpacity,
  ActivityIndicator,
  ScrollView,
  Platform,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { groupsApi } from '../api/groups';
import { formatStars, newIdempotencyKey, starsApi } from '../api/stars';
import { GroupDetails } from '../api/types';
import { Avatar } from './Avatar';
import { useTheme, useThemedStyles, ColorTokens } from '../theme';
import { IconText } from './IconText';
import { Icon } from './Icon';
import { CollapsibleText } from './CollapsibleText';
import { spacing, radius, shadows } from '../theme/spacing';
import { typography } from '../theme/typography';
import { showAlert } from '../services/dialog';

export interface GroupPreviewModalProps {
  visible: boolean;
  group: GroupDetails | null;
  onClose: () => void;
  onJoined: (group: GroupDetails) => void;
}

export const GroupPreviewModal: React.FC<GroupPreviewModalProps> = ({
  visible,
  group,
  onClose,
  onJoined,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const [isLoading, setIsLoading] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [freshGroup, setFreshGroup] = useState<GroupDetails | null>(null);
  const abortControllerRef = useRef<AbortController | null>(null);
  const payIntentRef = useRef<{ key: string; price: number } | null>(null);

  useEffect(() => {
    if (visible && group?.id) {
      setIsLoading(false);
      setErrorMessage(null);
      setFreshGroup(group);
      payIntentRef.current = null;
      const controller = new AbortController();
      groupsApi
        .getGroupDetails(group.id, controller.signal)
        .then((det) => {
          if (!controller.signal.aborted && det) setFreshGroup(det);
        })
        .catch(() => {});
      return () => controller.abort();
    } else {
      if (abortControllerRef.current) {
        abortControllerRef.current.abort();
        abortControllerRef.current = null;
      }
      setFreshGroup(null);
    }
  }, [visible, group]);

  if (!visible || !group) return null;

  const activeGroup = freshGroup || group;
  const isMember = Boolean(activeGroup.my_role || (activeGroup as any).is_member || activeGroup.my_join_status === 'member');
  const isPaid = Boolean(activeGroup.is_paid && (activeGroup.price_stars ?? 0) > 0);
  const priceStars = activeGroup.price_stars ?? 0;
  const requireApproval = Boolean(activeGroup.require_approval);
  const isPending = !isMember && activeGroup.my_join_status === 'pending';
  const myBalance = activeGroup.my_balance;
  const enoughBalance = myBalance === undefined || myBalance >= priceStars;
  const memberCount = activeGroup.member_count ?? 1;
  const title = activeGroup.title || (activeGroup as any).name || 'Grup Publik';

  const runPublicPurchase = async () => {
    setIsLoading(true);
    setErrorMessage(null);
    const intent =
      payIntentRef.current && payIntentRef.current.price === priceStars
        ? payIntentRef.current
        : { key: newIdempotencyKey(), price: priceStars };
    payIntentRef.current = intent;
    const controller = new AbortController();
    abortControllerRef.current = controller;
    const timeoutId = setTimeout(() => controller.abort(), 15000);

    try {
      const res = await starsApi.purchasePublicGroup(activeGroup.id, priceStars, intent.key, controller.signal);
      clearTimeout(timeoutId);
      payIntentRef.current = null;
      if (res.status === 'member') {
        onJoined({ ...activeGroup, my_role: 'member', my_join_status: 'member', member_count: memberCount + 1 });
      } else {
        setFreshGroup({
          ...activeGroup,
          my_join_status: 'pending',
          my_escrow_stars: res.stars_paid,
          my_balance: res.balance,
        });
      }
    } catch (err: any) {
      clearTimeout(timeoutId);
      const definitive = err?.status >= 400 && err?.status < 500 && err?.status !== 408 && err?.status !== 429;
      if (definitive) payIntentRef.current = null;
      if (err?.name === 'AbortError' || err?.status === 408) {
        setErrorMessage('Pembayaran belum terkonfirmasi (timeout). Ketuk lagi — Star tidak akan terpotong dua kali.');
      } else if (err?.code === 'insufficient_stars') {
        setErrorMessage('Saldo Star Anda belum cukup. Tambah Star melalui Pengaturan → Saldo Star.');
      } else if (err?.code === 'stars_debt') {
        setErrorMessage('Ada pembelian Star yang dibatalkan. Lunasi dulu melalui Pengaturan → Saldo Star.');
      } else if (err?.code === 'price_changed') {
        setErrorMessage('Harga grup baru saja berubah. Tutup lalu buka ulang pratinjau.');
      } else {
        setErrorMessage(err?.detail || err?.message || 'Gagal membayar akses grup.');
      }
    } finally {
      setIsLoading(false);
      abortControllerRef.current = null;
    }
  };

  const handleCancelPending = async () => {
    if (isLoading) return;
    setIsLoading(true);
    setErrorMessage(null);
    const controller = new AbortController();
    abortControllerRef.current = controller;
    const timeoutId = setTimeout(() => controller.abort(), 15000);
    try {
      await groupsApi.cancelPublicJoinRequest(activeGroup.id, controller.signal);
      clearTimeout(timeoutId);
      const refunded = activeGroup.my_escrow_stars ?? 0;
      setFreshGroup({
        ...activeGroup,
        my_join_status: 'none',
        my_escrow_stars: 0,
        my_balance: myBalance !== undefined ? myBalance + refunded : undefined,
      });
    } catch (err: any) {
      clearTimeout(timeoutId);
      setErrorMessage(err?.detail || err?.message || 'Gagal membatalkan permohonan.');
    } finally {
      setIsLoading(false);
      abortControllerRef.current = null;
    }
  };

  const handleAction = async () => {
    if (isLoading) return;

    if (isMember) {
      onJoined(activeGroup);
      return;
    }

    if (isPending) {
      const esc = activeGroup.my_escrow_stars ?? 0;
      const msg = esc > 0
        ? `${formatStars(esc)} yang ditahan akan langsung dikembalikan ke Saldo Star Anda.`
        : 'Admin tidak akan melihat permohonan Anda lagi.';
      showAlert('Batalkan Permohonan?', msg, [
        { text: 'Tidak', style: 'cancel' },
        { text: esc > 0 ? 'Batalkan & Kembalikan' : 'Batalkan', style: 'destructive', onPress: () => void handleCancelPending() },
      ]);
      return;
    }

    if (isPaid) {
      if (!enoughBalance) {
        setErrorMessage('Saldo Star Anda belum cukup. Isi saldo melalui Pengaturan → Saldo Star.');
        return;
      }
      const msg = requireApproval
        ? `${formatStars(priceStars)} akan ditahan sementara di escrow hingga admin menyetujui. Otomatis dikembalikan bila ditolak, dibatalkan, atau lewat 7 hari.`
        : `${formatStars(priceStars)} akan dipotong dari Saldo Star Anda dan Anda langsung masuk ke grup ini.`;
      showAlert(`Bayar ${formatStars(priceStars)}?`, msg, [
        { text: 'Batal', style: 'cancel' },
        { text: requireApproval ? 'Bayar & Ajukan' : 'Bayar & Gabung', onPress: () => void runPublicPurchase() },
      ]);
      return;
    }

    setIsLoading(true);
    setErrorMessage(null);

    const controller = new AbortController();
    abortControllerRef.current = controller;
    const timeoutId = setTimeout(() => {
      controller.abort();
    }, 15000);

    try {
      if (requireApproval) {
        const res = await groupsApi.requestPublicJoin(activeGroup.id, controller.signal);
        clearTimeout(timeoutId);
        if (res.status === 'member') {
          onJoined({ ...activeGroup, my_role: 'member', my_join_status: 'member', member_count: memberCount + 1 });
        } else {
          setFreshGroup({ ...activeGroup, my_join_status: 'pending' });
        }
      } else {
        await groupsApi.joinPublicGroup(activeGroup.id, controller.signal);
        clearTimeout(timeoutId);
        onJoined({
          ...activeGroup,
          my_role: 'member',
          my_join_status: 'member',
          member_count: memberCount + 1,
        });
      }
    } catch (err: any) {
      clearTimeout(timeoutId);
      console.warn('[GroupPreviewModal] Failed to join group:', err);
      if (err?.name === 'AbortError' || err?.status === 408) {
        setErrorMessage('Koneksi timeout (15 detik). Periksa jaringan Anda dan coba lagi.');
      } else {
        setErrorMessage(err?.detail || err?.message || 'Gagal bergabung ke grup publik.');
      }
    } finally {
      setIsLoading(false);
      abortControllerRef.current = null;
    }
  };

  let noticeText = 'Grup ini bersifat publik dan dapat diikuti oleh siapa saja. Anda akan mendapatkan pembaruan pesan setelah bergabung.';
  if (isMember) {
    noticeText = 'Anda sudah menjadi anggota grup publik ini. Tekan tombol di bawah untuk langsung membuka ruang obrolan.';
  } else if (isPending && (activeGroup.my_escrow_stars ?? 0) > 0) {
    noticeText = `Menunggu persetujuan admin. ${formatStars(activeGroup.my_escrow_stars!)} ditahan aman di escrow dan otomatis kembali jika ditolak, dibatalkan, atau tidak ditanggapi dalam 7 hari.`;
  } else if (isPending) {
    noticeText = 'Permohonan bergabung Anda sedang menunggu persetujuan admin grup.';
  } else if (isPaid && requireApproval) {
    noticeText = `Grup publik berbayar (${formatStars(priceStars)}) + izin admin. Star ditahan di escrow sampai disetujui.${myBalance !== undefined ? ` Saldo Anda: ${formatStars(myBalance)}.` : ''}`;
  } else if (isPaid) {
    noticeText = `Grup publik berbayar. Bayar sekali ${formatStars(priceStars)} untuk langsung masuk.${myBalance !== undefined ? ` Saldo Anda: ${formatStars(myBalance)}.` : ''}`;
  } else if (requireApproval) {
    noticeText = 'Grup publik ini memerlukan persetujuan admin sebelum Anda bisa masuk.';
  }

  let primaryLabel = '➕ Gabung ke Grup';
  if (isMember) {
    primaryLabel = '💬 Buka Obrolan';
  } else if (isPending) {
    primaryLabel = (activeGroup.my_escrow_stars ?? 0) > 0 ? 'Batalkan & Kembalikan Star' : 'Batalkan Permohonan';
  } else if (isPaid && requireApproval) {
    primaryLabel = `⭐ Bayar ${formatStars(priceStars)} & Ajukan`;
  } else if (isPaid) {
    primaryLabel = `⭐ Bayar ${formatStars(priceStars)} & Gabung`;
  } else if (requireApproval) {
    primaryLabel = 'Ajukan Bergabung';
  }

  return (
      <Modal
        visible={visible}
        transparent
        statusBarTranslucent
        animationType="fade"
      onRequestClose={() => {
        if (!isLoading) onClose();
      }}
    >
      <View style={styles.overlay}>
        <TouchableOpacity
          style={styles.backdrop}
          activeOpacity={1}
          onPress={() => {
            if (!isLoading) onClose();
          }}
        />

        <View
          style={[
            styles.container,
            { paddingBottom: Math.max(insets.bottom, spacing.xl) },
          ]}
        >
          {/* Header */}
          <View style={styles.header}>
            <View style={styles.headerTitleRow}>
              <IconText style={styles.headerIcon}>🌐</IconText>
              <Text style={styles.headerTitle}>Pratinjau Grup Publik</Text>
            </View>
            <TouchableOpacity
              style={styles.closeBtn}
              onPress={onClose}
              disabled={isLoading}
              hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
            >
              <Icon name="close" size={16} color={colors.textSecondary} />
            </TouchableOpacity>
          </View>

          <ScrollView
            contentContainerStyle={styles.body}
            showsVerticalScrollIndicator={false}
          >
            {/* Avatar & Badges */}
            <View style={styles.avatarSection}>
              <View style={styles.avatarGlowContainer}>
                <Avatar
                  name={title}
                  avatarUrl={group.avatar_url}
                  size={76}
                />
              </View>

              <View style={styles.badgeRow}>
                <View style={styles.publicBadge}>
                  <IconText style={styles.publicBadgeIcon}>🌐</IconText>
                  <Text style={styles.publicBadgeText}>Publik</Text>
                </View>
                <View style={styles.membersBadge}>
                  <IconText style={styles.membersBadgeText}>👥 {memberCount} Anggota</IconText>
                </View>
                {isPaid ? (
                  <View style={styles.publicBadge}>
                    <IconText style={styles.publicBadgeText}>⭐ {formatStars(priceStars)}</IconText>
                  </View>
                ) : null}
                {requireApproval ? (
                  <View style={styles.membersBadge}>
                    <IconText style={styles.membersBadgeText}>🔒 Perlu Izin</IconText>
                  </View>
                ) : null}
              </View>

              <Text style={styles.groupTitle} numberOfLines={2}>
                {title}
              </Text>

              {group.group_username ? (
                <Text style={styles.groupHandle} numberOfLines={1}>
                  @{group.group_username}
                </Text>
              ) : null}
            </View>

            {/* Description Card */}
            <View style={styles.descCard}>
              <Text style={styles.descLabel}>TENTANG GRUP</Text>
              <CollapsibleText
                text={
                  group.description && group.description.trim().length > 0
                    ? group.description.trim()
                    : 'Tidak ada deskripsi untuk grup ini.'
                }
                style={styles.descText}
              />
            </View>

            {/* Info notice */}
            <View style={styles.noticeBox}>
              <IconText style={styles.noticeIcon}>ℹ️</IconText>
              <Text style={styles.noticeText}>{noticeText}</Text>
            </View>

            {/* Error Message */}
            {errorMessage ? (
              <View style={styles.errorBox}>
                <IconText style={styles.errorText}>⚠️ {errorMessage}</IconText>
              </View>
            ) : null}
          </ScrollView>

          {/* Action Buttons */}
          <View style={styles.footer}>
            <TouchableOpacity
              style={styles.cancelBtn}
              onPress={onClose}
              disabled={isLoading}
              activeOpacity={0.7}
            >
              <Text style={styles.cancelBtnText}>Batal</Text>
            </TouchableOpacity>

            <TouchableOpacity
              style={[
                styles.primaryBtn,
                isMember ? styles.memberBtn : styles.joinBtn,
                isLoading && styles.btnDisabled,
              ]}
              onPress={handleAction}
              disabled={isLoading}
              activeOpacity={0.8}
            >
              {isLoading ? (
                <ActivityIndicator size="small" color={colors.textPrimary} />
              ) : (
                <IconText style={styles.primaryBtnText}>{primaryLabel}</IconText>
              )}
            </TouchableOpacity>
          </View>
        </View>
      </View>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  overlay: {
    flex: 1,
    backgroundColor: 'rgba(9, 13, 22, 0.80)',
    justifyContent: 'center',
    alignItems: 'center',
    padding: spacing.lg,
  },
  backdrop: {
    ...StyleSheet.absoluteFill,
  },
  container: {
    width: '100%',
    maxWidth: 420,
    maxHeight: '85%',
    backgroundColor: colors.bgCardSolid,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    borderRadius: radius.xl,
    overflow: 'hidden',
    ...shadows.modal,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  headerTitleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  headerIcon: {
    fontSize: 18,
  },
  headerTitle: {
    ...typography.h3,
    fontSize: 16,
    color: colors.textPrimary,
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
  body: {
    padding: spacing.lg,
    alignItems: 'center',
  },
  avatarSection: {
    alignItems: 'center',
    marginBottom: spacing.lg,
    width: '100%',
  },
  avatarGlowContainer: {
    padding: 4,
    borderRadius: radius.full,
    backgroundColor: colors.tintAccent10,
    borderWidth: 1,
    borderColor: colors.tintAccent30,
    marginBottom: spacing.md,
    ...shadows.card,
  },
  badgeRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    marginBottom: spacing.sm,
  },
  publicBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.tintAccent10,
    borderWidth: 1,
    borderColor: colors.accentPrimary,
    paddingHorizontal: spacing.sm,
    paddingVertical: 3,
    borderRadius: radius.full,
    gap: 4,
  },
  publicBadgeIcon: {
    fontSize: 11,
  },
  publicBadgeText: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.accentPrimary,
  },
  membersBadge: {
    backgroundColor: colors.bgElevated,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    paddingHorizontal: spacing.sm,
    paddingVertical: 3,
    borderRadius: radius.full,
  },
  membersBadgeText: {
    fontSize: 11,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  groupTitle: {
    ...typography.h2,
    fontSize: 19,
    color: colors.textPrimary,
    textAlign: 'center',
    marginTop: spacing.xs,
  },
  groupHandle: {
    ...typography.caption,
    color: colors.accentPrimary,
    marginTop: 2,
  },
  descCard: {
    width: '100%',
    backgroundColor: colors.bgElevated,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    padding: spacing.md,
    marginBottom: spacing.md,
  },
  descLabel: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.textMuted,
    marginBottom: spacing.xs,
    letterSpacing: 0.5,
  },
  descText: {
    ...typography.body,
    fontSize: 13,
    color: colors.textSecondary,
    lineHeight: 18,
  },
  noticeBox: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    width: '100%',
    backgroundColor: colors.tintAccent10,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: colors.tintAccent20,
    padding: spacing.md,
    gap: spacing.sm,
  },
  noticeIcon: {
    fontSize: 14,
    marginTop: 1,
  },
  noticeText: {
    flex: 1,
    fontSize: 12,
    color: colors.textSecondary,
    lineHeight: 17,
  },
  errorBox: {
    width: '100%',
    backgroundColor: colors.tintError10,
    borderWidth: 1,
    borderColor: colors.colorDanger,
    borderRadius: radius.md,
    padding: spacing.md,
    marginTop: spacing.md,
  },
  errorText: {
    fontSize: 12,
    color: colors.colorDanger,
    lineHeight: 16,
  },
  footer: {
    flexDirection: 'row',
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.md,
    borderTopWidth: 1,
    borderTopColor: colors.borderSubtle,
    gap: spacing.md,
  },
  cancelBtn: {
    flex: 1,
    height: 46,
    borderRadius: radius.lg,
    backgroundColor: colors.bgElevated,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cancelBtnText: {
    ...typography.button,
    color: colors.textSecondary,
  },
  primaryBtn: {
    flex: 1.6,
    height: 46,
    borderRadius: radius.lg,
    alignItems: 'center',
    justifyContent: 'center',
    ...shadows.card,
  },
  joinBtn: {
    backgroundColor: colors.accentFill,
  },
  memberBtn: {
    backgroundColor: colors.tintAccent20,
    borderWidth: 1,
    borderColor: colors.accentPrimary,
  },
  btnDisabled: {
    opacity: 0.6,
  },
  primaryBtnText: {
    ...typography.button,
    color: colors.textPrimary,
    fontWeight: '700',
  },
});
