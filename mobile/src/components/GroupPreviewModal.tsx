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

  let primaryLabel = 'Gabung ke Grup';
  if (isMember) {
    primaryLabel = 'Buka Obrolan';
  } else if (isPending) {
    primaryLabel =
      (activeGroup.my_escrow_stars ?? 0) > 0
        ? 'Batalkan & Kembalikan Star'
        : 'Batalkan Permohonan';
  } else if (isPaid && requireApproval) {
    primaryLabel = `Bayar ${formatStars(priceStars)} & Ajukan Gabung`;
  } else if (isPaid) {
    primaryLabel = `Bayar ${formatStars(priceStars)} & Gabung`;
  } else if (requireApproval) {
    primaryLabel = 'Ajukan Bergabung';
  }

  return (
    <Modal
      visible={visible}
      transparent
      statusBarTranslucent
      animationType="slide"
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
            { paddingBottom: Math.max(insets.bottom, spacing.lg) },
          ]}
        >
          <View style={styles.sheetHandle} />

          <ScrollView
            contentContainerStyle={styles.body}
            showsVerticalScrollIndicator={false}
          >
            {/* Avatar & Identitas */}
            <View style={styles.avatarSection}>
              <View style={styles.avatarGlowContainer}>
                <Avatar name={title} avatarUrl={group.avatar_url} size={74} isGroup />
              </View>

              <Text style={styles.groupTitle} numberOfLines={2}>
                {title}
              </Text>

              <Text style={styles.groupMetaLine} numberOfLines={1}>
                {group.group_username ? `@${group.group_username} · ` : ''}
                {memberCount} anggota
              </Text>

              <View style={styles.badgeRow}>
                <View style={styles.publicBadge}>
                  <Text style={styles.publicBadgeText}>Grup Publik</Text>
                </View>
                {requireApproval ? (
                  <View style={styles.membersBadge}>
                    <Text style={styles.membersBadgeText}>Perlu Persetujuan Admin</Text>
                  </View>
                ) : null}
              </View>
            </View>

            {/* Deskripsi */}
            {group.description && group.description.trim().length > 0 ? (
              <CollapsibleText text={group.description.trim()} style={styles.descTextCentered} />
            ) : null}

            {/* Ringkasan Biaya & Saldo (Grup Berbayar) */}
            {isPaid ? (
              <View style={styles.priceSummaryCard}>
                <View style={styles.priceSummaryRow}>
                  <Text style={styles.priceSummaryLabel}>Biaya Bergabung</Text>
                  <View style={styles.priceStarBadge}>
                    <Icon name="star" size={13} color={colors.colorWarning} active />
                    <Text style={styles.priceStarBadgeText}>{formatStars(priceStars)}</Text>
                  </View>
                </View>
                {myBalance !== undefined ? (
                  <>
                    <View style={styles.priceSummaryDivider} />
                    <View style={styles.priceSummaryRow}>
                      <Text style={styles.priceSummaryLabel}>Saldo Star Anda</Text>
                      <Text style={styles.priceBalanceValue}>{formatStars(myBalance)}</Text>
                    </View>
                  </>
                ) : null}
              </View>
            ) : null}

            {/* Banner info / escrow */}
            <View style={styles.noticeBox}>
              <Icon
                name={isPaid && requireApproval ? 'shield' : 'info'}
                size={18}
                color={colors.accentPrimary}
              />
              <Text style={styles.noticeText}>{noticeText}</Text>
            </View>

            {/* Error Message */}
            {errorMessage ? (
              <View style={styles.errorBox}>
                <Icon name="alert" size={16} color={colors.colorErrorText} />
                <Text style={styles.errorText}>{errorMessage}</Text>
              </View>
            ) : null}
          </ScrollView>

          {/* CTA Penuh & Tombol Tutup */}
          <View style={styles.footerStack}>
            <TouchableOpacity
              style={[
                styles.primaryBtnFull,
                isMember ? styles.memberBtn : styles.joinBtn,
                isLoading && styles.btnDisabled,
              ]}
              onPress={handleAction}
              disabled={isLoading}
              activeOpacity={0.82}
            >
              {isLoading ? (
                <ActivityIndicator size="small" color={colors.textOnAccent} />
              ) : (
                <Text style={styles.primaryBtnText}>{primaryLabel}</Text>
              )}
            </TouchableOpacity>

            <TouchableOpacity
              style={styles.closeTextBtn}
              onPress={onClose}
              disabled={isLoading}
              activeOpacity={0.7}
            >
              <Text style={styles.closeTextBtnLabel}>Tutup</Text>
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
    backgroundColor: colors.bgOverlay,
    justifyContent: 'flex-end',
  },
  backdrop: {
    ...StyleSheet.absoluteFill,
  },
  container: {
    width: '100%',
    maxHeight: '88%',
    backgroundColor: colors.bgElevated,
    borderTopLeftRadius: 24,
    borderTopRightRadius: 24,
    paddingTop: 10,
    overflow: 'hidden',
  },
  sheetHandle: {
    width: 40,
    height: 4,
    borderRadius: 2,
    backgroundColor: colors.borderStrong,
    alignSelf: 'center',
    marginBottom: 8,
  },
  body: {
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.sm,
    paddingBottom: spacing.md,
    alignItems: 'center',
  },
  groupMetaLine: {
    fontSize: 13.5,
    color: colors.textSecondary,
    marginTop: 4,
    marginBottom: 10,
  },
  descTextCentered: {
    fontSize: 13.5,
    lineHeight: 20,
    color: colors.textSecondary,
    textAlign: 'center',
    marginBottom: 16,
  },
  priceSummaryCard: {
    width: '100%',
    backgroundColor: colors.bgInput,
    borderRadius: 14,
    paddingHorizontal: 14,
    paddingVertical: 4,
    marginBottom: 12,
  },
  priceSummaryRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: 11,
  },
  priceSummaryDivider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.borderDefault,
  },
  priceSummaryLabel: {
    fontSize: 14,
    color: colors.textSecondary,
  },
  priceStarBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    paddingHorizontal: 10,
    paddingVertical: 4,
    borderRadius: radius.full,
    backgroundColor: colors.tintWarning10,
  },
  priceStarBadgeText: {
    fontSize: 13.5,
    fontWeight: '700',
    color: colors.colorWarningText,
  },
  priceBalanceValue: {
    fontSize: 14.5,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  footerStack: {
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.xs,
    gap: 6,
  },
  primaryBtnFull: {
    width: '100%',
    height: 52,
    borderRadius: 14,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeTextBtn: {
    width: '100%',
    height: 42,
    alignItems: 'center',
    justifyContent: 'center',
  },
  closeTextBtnLabel: {
    fontSize: 15,
    fontWeight: '600',
    color: colors.textSecondary,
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
