/**
 * InviteLinkSection — Tautan Undangan grup privat untuk creator/admin (V2 Tahap 1).
 * Tampil di GroupInfoScreen. Bagikan / Salin / Reset / Matikan tautan, plus pintu ke daftar permohonan bergabung
 * (JoinRequestsModal memakai endpoint join-requests yang sama dengan forum, dengan ID grp_).
 */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Share, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import * as Clipboard from 'expo-clipboard';
import { APP_LINK_CONFIG } from '../api/config';
import { invitesApi, InviteLink } from '../api/invites';
import { subgroupsApi } from '../api/subgroups';
import { Icon } from './Icon';
import { JoinRequestsModal } from './JoinRequestsModal';
import { useTheme, useThemedStyles, ColorTokens } from '../theme';
import { useI18n } from '../i18n';
import { showAlert } from '../services/dialog';

export interface InviteLinkSectionProps {
  groupId: string;
  groupTitle: string;
  /** Dipanggil setelah ada permohonan yang disetujui, agar daftar anggota dimuat ulang. */
  onMembersChanged?: () => void;
  /** Naikkan nilainya untuk memuat ulang tautan (mis. setelah status grup berbayar berubah dan server mereset tautan). */
  refreshKey?: number;
}

/** Pesan bagikan tautan undangan; dipakai juga tombol "Bagikan" di Info Grup. */
export const buildInviteShareMessage = (groupTitle: string, link: InviteLink): string =>
  `Gabung grup privat WuzzChat: ${groupTitle}\n${APP_LINK_CONFIG.getShortShareUrl(link.path)}\n` +
  (link.mode === 'paid' ? '(Grup berbayar: bayar dengan Star lalu langsung masuk)' : '(Admin grup akan menyetujui permohonan Anda)');

export const InviteLinkSection: React.FC<InviteLinkSectionProps> = ({ groupId, groupTitle, onMembersChanged, refreshKey }) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);

  const [link, setLink] = useState<InviteLink | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const [isBusy, setIsBusy] = useState(false);
  const [pendingCount, setPendingCount] = useState<number | null>(null);
  const [showRequests, setShowRequests] = useState(false);
  const abortRef = useRef<AbortController | null>(null);

  const load = useCallback(async () => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setIsLoading(true);
    setLoadFailed(false);
    const [linkRes, reqRes] = await Promise.allSettled([
      invitesApi.getLink(groupId, controller.signal),
      subgroupsApi.listJoinRequests(groupId, controller.signal),
    ]);
    if (controller.signal.aborted) return;
    if (linkRes.status === 'fulfilled') {
      setLink(linkRes.value);
    } else {
      setLoadFailed(true);
    }
    setPendingCount(reqRes.status === 'fulfilled' ? reqRes.value.filter((r) => r.status === 'pending').length : null);
    setIsLoading(false);
  }, [groupId]);

  useEffect(() => {
    load();
    return () => abortRef.current?.abort();
  }, [load, refreshKey]);

  const runAction = async (action: () => Promise<void>, failTitle: string) => {
    if (isBusy) return;
    setIsBusy(true);
    try {
      await action();
    } catch (err: any) {
      showAlert(failTitle, err?.detail || 'Periksa koneksi lalu coba lagi.');
    } finally {
      setIsBusy(false);
    }
  };

  const handleCreate = () =>
    runAction(async () => {
      setLink(await invitesApi.createLink(groupId, false));
    }, 'Gagal membuat tautan');

  const handleShare = () => {
    if (!link) return;
    Share.share({ message: buildInviteShareMessage(groupTitle, link), title: `Undang ke ${groupTitle}` }).catch(() => {});
  };

  const handleCopy = async () => {
    if (!link) return;
    try {
      await Clipboard.setStringAsync(APP_LINK_CONFIG.getShortShareUrl(link.path));
      showAlert(t('groups.invite.copiedTitle'), t('groups.invite.copiedBody'));
    } catch {
      showAlert(t('groups.invite.copyFailedTitle'), t('common.retry'));
    }
  };

  const handleReset = () => {
    showAlert(t('groups.invite.resetTitle'), t('groups.invite.resetBody'), [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('groups.invite.resetBtn'),
        style: 'destructive',
        onPress: () =>
          runAction(async () => {
            setLink(await invitesApi.createLink(groupId, true));
          }, t('groups.settings.saveErrorTitle')),
      },
    ]);
  };

  const handleRevoke = () => {
    showAlert(t('groups.invite.revokeTitle'), t('groups.invite.revokeBody'), [
      { text: t('common.cancel'), style: 'cancel' },
      {
        text: t('groups.invite.revokeBtn'),
        style: 'destructive',
        onPress: () =>
          runAction(async () => {
            await invitesApi.revokeLink(groupId);
            setLink(null);
          }, t('groups.settings.saveErrorTitle')),
      },
    ]);
  };

  const url = link ? APP_LINK_CONFIG.getShortShareUrl(link.path) : '';

  return (
    <View style={styles.card}>
      <View style={styles.titleRow}>
        <Icon name="link" size={18} color={colors.accentPrimary} />
        <Text style={styles.title}>{t('groups.settings.inviteLink')}</Text>
        {isBusy ? <ActivityIndicator size="small" color={colors.accentPrimary} style={styles.busy} /> : null}
      </View>
      <Text style={styles.caption}>
        {link?.mode === 'paid'
          ? t('groups.invite.captionPaid')
          : t('groups.invite.captionApproval')}
      </Text>

      {isLoading ? (
        <ActivityIndicator size="small" color={colors.accentPrimary} style={styles.loader} />
      ) : loadFailed ? (
        <TouchableOpacity onPress={load} style={styles.retryBtn} accessibilityRole="button">
          <Text style={styles.retryText}>{t('groups.invite.loadFailed')}</Text>
        </TouchableOpacity>
      ) : link ? (
        <>
          <Text style={styles.url} selectable numberOfLines={1}>
            {url}
          </Text>
          <View style={styles.actionsRow}>
            <TouchableOpacity style={styles.actionBtn} onPress={handleShare} disabled={isBusy} accessibilityRole="button" accessibilityLabel={t('common.share')}>
              <Icon name="share" size={18} color={colors.accentPrimary} />
              <Text style={styles.actionText}>{t('common.share')}</Text>
            </TouchableOpacity>
            <TouchableOpacity style={styles.actionBtn} onPress={handleCopy} disabled={isBusy} accessibilityRole="button" accessibilityLabel={t('common.copy')}>
              <Icon name="copy" size={18} color={colors.accentPrimary} />
              <Text style={styles.actionText}>{t('common.copy')}</Text>
            </TouchableOpacity>
            <TouchableOpacity style={styles.actionBtn} onPress={handleReset} disabled={isBusy} accessibilityRole="button" accessibilityLabel={t('groups.invite.resetBtn')}>
              <Icon name="broom" size={18} color={colors.accentPrimary} />
              <Text style={styles.actionText}>{t('groups.invite.resetBtn')}</Text>
            </TouchableOpacity>
          </View>
          <TouchableOpacity onPress={handleRevoke} disabled={isBusy} style={styles.revokeBtn} accessibilityRole="button">
            <Text style={styles.revokeText}>{t('groups.invite.revokeLink')}</Text>
          </TouchableOpacity>
        </>
      ) : (
        <TouchableOpacity style={styles.createBtn} onPress={handleCreate} disabled={isBusy} accessibilityRole="button">
          <Text style={styles.createText}>{t('groups.invite.createLink')}</Text>
        </TouchableOpacity>
      )}

      <TouchableOpacity style={styles.requestsRow} onPress={() => setShowRequests(true)} accessibilityRole="button" accessibilityLabel={t('groups.invite.joinRequests')}>
        <Icon name="userPlus" size={18} color={colors.textSecondary} />
        <Text style={styles.requestsText}>{t('groups.invite.joinRequests')}</Text>
        {pendingCount ? (
          <View style={styles.countBadge}>
            <Text style={styles.countText}>{pendingCount > 99 ? '99+' : pendingCount}</Text>
          </View>
        ) : null}
        <Icon name="forward" size={16} color={colors.textMuted} />
      </TouchableOpacity>

      {showRequests && (
        <JoinRequestsModal
          visible={showRequests}
          subGroupId={groupId}
          subGroupTitle={groupTitle}
          onClose={() => {
            setShowRequests(false);
            load();
          }}
          onRequestActioned={onMembersChanged}
        />
      )}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    card: {
      marginHorizontal: 16,
      marginTop: 6,
      marginBottom: 8,
      padding: 16,
      borderRadius: 16,
      backgroundColor: colors.bgSurface,
    },
    titleRow: { flexDirection: 'row', alignItems: 'center', gap: 8 },
    title: { fontSize: 15, fontWeight: '700', color: colors.textPrimary },
    busy: { marginLeft: 'auto' },
    caption: { fontSize: 13, lineHeight: 18, color: colors.textSecondary, marginTop: 6 },
    loader: { marginVertical: 16 },
    retryBtn: { paddingVertical: 12 },
    retryText: { fontSize: 13, color: colors.accentPrimary },
    url: {
      marginTop: 12,
      paddingHorizontal: 12,
      paddingVertical: 10,
      borderRadius: 10,
      backgroundColor: colors.bgInput,
      fontSize: 13,
      color: colors.textPrimary,
    },
    actionsRow: { flexDirection: 'row', gap: 8, marginTop: 12 },
    actionBtn: {
      flex: 1,
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'center',
      gap: 6,
      minHeight: 40,
      borderRadius: 10,
      backgroundColor: colors.tintAccent10,
    },
    actionText: { fontSize: 13, fontWeight: '600', color: colors.accentPrimary },
    revokeBtn: { alignSelf: 'flex-start', marginTop: 10, paddingVertical: 4 },
    revokeText: { fontSize: 13, fontWeight: '600', color: colors.colorErrorText },
    createBtn: {
      marginTop: 12,
      minHeight: 44,
      borderRadius: 12,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    createText: { fontSize: 14, fontWeight: '700', color: colors.textOnAccent },
    requestsRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 10,
      marginTop: 14,
      paddingTop: 12,
      borderTopWidth: StyleSheet.hairlineWidth,
      borderTopColor: colors.borderDefault,
    },
    requestsText: { flex: 1, fontSize: 14, color: colors.textPrimary },
    countBadge: {
      minWidth: 22,
      height: 22,
      paddingHorizontal: 6,
      borderRadius: 11,
      backgroundColor: colors.unreadBadgeBg,
      alignItems: 'center',
      justifyContent: 'center',
    },
    countText: { fontSize: 12, fontWeight: '700', color: colors.unreadBadgeText },
  });
