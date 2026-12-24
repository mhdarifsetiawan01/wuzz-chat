/**
 * WuzzChat Mobile UI — InviteScreen (Tautan Undangan Grup Privat, V2 Tahap 1)
 * Dibuka dari https://chat.wuzzhub.id/join/<token> atau wuzzchat://join/<token>.
 * Menampilkan pratinjau minimal (nama, avatar, jumlah anggota) lalu "Ajukan Bergabung"; admin grup yang memutuskan.
 *
 * Grup berbayar (V2 Tahap 2a, mode "paid"): menampilkan harga dan Saldo Star, lalu "Bayar N Star & Masuk" (bayar dan masuk
 * atomik di server). Kunci idempoten disimpan per niat bayar dan dipakai ulang saat mencoba lagi setelah timeout, sehingga
 * Star tidak terpotong dua kali. Tidak ada tombol beli Star di Tahap 2a.
 *
 * Ketahanan jaringan: setiap permintaan punya AbortController (dibatalkan saat layar ditutup), tombol dikunci selama
 * permintaan berjalan dan selalu dibuka lagi di finally (juga saat load() membatalkan controller aksi), dan status selalu diambil dari jawaban server (POST join idempoten, aman diulang).
 */

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, AppState, ScrollView, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useFocusEffect } from '@react-navigation/native';
import { invitesApi, InvitePreview } from '../api/invites';
import { formatStars, newIdempotencyKey, starsApi } from '../api/stars';
import { Avatar } from '../components/Avatar';
import { Icon } from '../components/Icon';
import { useTheme, useThemedStyles, ColorTokens } from '../theme';
import { showAlert } from '../services/dialog';
import { useI18n } from '../i18n';

export interface InviteScreenProps {
  token: string;
  onBack: () => void;
  /** Membuka chat grup setelah pengguna menjadi anggota. */
  onOpenGroup: (group: { id: string; title: string; avatarUrl?: string }) => void;
  /** Membuka layar Saldo Star (Tambah Star, Tahap 2b). */
  onOpenStars?: () => void;
}

type LoadError = 'invalid' | 'network' | null;

/** "sekitar 5 jam" / "in about 5 hours" untuk sisa jeda pengajuan ulang. */
export function formatRetryAfter(seconds?: number, lang: 'id' | 'en' = 'id'): string {
  const isEn = lang === 'en';
  if (!seconds || seconds <= 0) return isEn ? 'shortly' : 'sebentar lagi';
  if (seconds < 3600) {
    const mins = Math.max(1, Math.ceil(seconds / 60));
    return isEn ? `in about ${mins} minutes` : `sekitar ${mins} menit lagi`;
  }
  const hrs = Math.ceil(seconds / 3600);
  return isEn ? `in about ${hrs} hours` : `sekitar ${hrs} jam lagi`;
}

export const InviteScreen: React.FC<InviteScreenProps> = ({ token, onBack, onOpenGroup, onOpenStars }) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();

  const [preview, setPreview] = useState<InvitePreview | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<LoadError>(null);
  const [isActing, setIsActing] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  // Tautan "Tambah Star" hanya bila penjualan Star aktif di server (GET /packages tidak 404).
  const [canTopUp, setCanTopUp] = useState(false);
  const isPaidMode = preview?.mode === 'paid' || preview?.mode === 'paid_approval';
  const needsTopUp =
    isPaidMode && preview?.my_status !== 'member' && preview?.my_status !== 'pending' && (preview.my_balance ?? 0) < (preview.price_stars ?? 0);
  useEffect(() => {
    if (!needsTopUp || !onOpenStars || canTopUp) return;
    const controller = new AbortController();
    starsApi
      .getPackages(controller.signal)
      .then((r) => {
        if (!controller.signal.aborted && r.packages.length > 0) setCanTopUp(true);
      })
      .catch(() => {});
    return () => controller.abort();
  }, [needsTopUp, onOpenStars, canTopUp]);

  // Niat bayar yang belum mendapat jawaban pasti (mis. timeout): kunci yang sama dipakai ulang untuk harga yang sama.
  const payIntentRef = useRef<{ key: string; price: number } | null>(null);

  const newController = () => {
    abortRef.current?.abort();
    const c = new AbortController();
    abortRef.current = c;
    return c;
  };

  const load = useCallback(
    async (silent = false) => {
      const controller = newController();
      if (!silent) {
        setIsLoading(true);
        setLoadError(null);
      }
      try {
        const p = await invitesApi.preview(token, controller.signal);
        if (controller.signal.aborted) return;
        setPreview(p);
        setLoadError(null);
      } catch (err: any) {
        if (controller.signal.aborted) return;
        // Saat penyegaran diam-diam gagal, data lama tetap ditampilkan.
        if (silent) return;
        setLoadError(err?.status === 404 ? 'invalid' : 'network');
      } finally {
        if (!controller.signal.aborted) setIsLoading(false);
      }
    },
    [token]
  );

  useEffect(() => {
    load();
    return () => abortRef.current?.abort();
  }, [load]);

  // Kembali dari layar Saldo Star (mis. setelah Tambah Star): segarkan saldo dan status tanpa spinner.
  const focusedOnce = useRef(false);
  useFocusEffect(
    useCallback(() => {
      if (!focusedOnce.current) {
        focusedOnce.current = true;
        return;
      }
      load(true);
    }, [load])
  );

  // Saat kembali ke aplikasi (mis. setelah menerima notifikasi persetujuan), segarkan status pengajuan.
  useEffect(() => {
    const sub = AppState.addEventListener('change', (state) => {
      if (state === 'active' && preview && preview.my_status !== 'member') load(true);
    });
    return () => sub.remove();
  }, [load, preview]);

  const handleRequest = async () => {
    if (isActing || !preview) return;
    setIsActing(true);
    setNotice(null);
    const controller = newController();
    try {
      const res = await invitesApi.requestJoin(token, controller.signal);
      setPreview({ ...preview, my_status: res.status, retry_after_seconds: undefined });
    } catch (err: any) {
      if (controller.signal.aborted) return;
      if (err?.code === 'rejoin_cooldown') {
        setPreview({ ...preview, my_status: 'rejected', retry_after_seconds: err?.data?.retry_after_seconds });
      } else if (err?.status === 404) {
        setLoadError('invalid');
      } else if (err?.code === 'payment_required') {
        // Grup baru saja dijadikan berbayar: muat ulang agar harga tampil.
        load(true);
      } else if (err?.code === 'too_many_pending') {
        setNotice(t('chats.invite.tooManyPending'));
      } else if (err?.status === 429) {
        setNotice(t('chats.invite.rateLimited'));
      } else {
        // Timeout/jaringan: server mungkin sudah mencatat pengajuan; POST idempoten sehingga aman dicoba lagi.
        setNotice(err?.detail || t('chats.invite.requestFailed'));
      }
    } finally {
      setIsActing(false);
    }
  };

  const doPay = async (price: number) => {
    if (isActing || !preview) return;
    setIsActing(true);
    setNotice(null);
    const intent =
      payIntentRef.current && payIntentRef.current.price === price ? payIntentRef.current : { key: newIdempotencyKey(), price };
    payIntentRef.current = intent;
    const controller = newController();
    try {
      const res = await starsApi.purchase(token, price, intent.key, controller.signal);
      payIntentRef.current = null;
      setPreview({
        ...preview,
        my_status: res.status,
        my_balance: res.balance,
        my_escrow_stars: res.status === 'pending' ? res.stars_paid : undefined,
        escrow_expires_at: res.expires_at,
      });
      // Jumlah anggota dan status lain diambil ulang dari server (tanpa spinner) agar tidak menampilkan angka lama.
      load(true);
    } catch (err: any) {
      if (controller.signal.aborted) return;
      const definitive = err?.status >= 400 && err?.status < 500 && err?.status !== 408 && err?.status !== 429;
      if (definitive) payIntentRef.current = null;
      if (err?.code === 'stars_debt') {
        setNotice(t('chats.invite.starsDebt'));
      } else if (err?.code === 'insufficient_stars') {
        setNotice(t('chats.invite.insufficientStars'));
        load(true);
      } else if (err?.code === 'price_changed') {
        setNotice(t('chats.invite.priceChanged'));
        load(true);
      } else if (err?.status === 404) {
        // Token dicabut atau grup tidak lagi berbayar: muat ulang untuk menampilkan keadaan terbaru.
        load();
      } else if (err?.status === 429) {
        setNotice(t('chats.invite.rateLimited'));
      } else {
        // Timeout/jaringan: server mungkin sudah memproses; mencoba lagi memakai kunci yang sama sehingga tidak terpotong dua kali.
        setNotice(t('chats.invite.payUnconfirmed'));
      }
    } finally {
      setIsActing(false);
    }
  };

  const handlePay = () => {
    if (isActing || !preview || preview.price_stars == null) return;
    const price = preview.price_stars;
    const priceLabel = formatStars(price);
    const isEscrow = preview.mode === 'paid_approval';
    const msg = isEscrow
      ? t('chats.invite.payEscrowMsg', { price: priceLabel })
      : t('chats.invite.payDirectMsg', { price: priceLabel });
    showAlert(
      t('chats.invite.payTitle', { price: priceLabel }),
      msg,
      [
        { text: t('common.cancel'), style: 'cancel' },
        { text: isEscrow ? t('chats.invite.payAndRequest') : t('chats.invite.payAndJoin'), onPress: () => void doPay(price) },
      ]
    );
  };

  const handleCancel = () => {
    if (isActing || !preview) return;
    const hasEscrow = (preview.my_escrow_stars ?? 0) > 0;
    const msg = hasEscrow
      ? t('chats.invite.cancelEscrowMsg', { price: formatStars(preview.my_escrow_stars!) })
      : t('chats.invite.cancelRegularMsg');
    showAlert(t('chats.invite.cancelTitle'), msg, [
      { text: t('common.no'), style: 'cancel' },
      {
        text: hasEscrow ? t('chats.invite.cancelAndRefund') : t('chats.invite.cancelConfirm'),
        style: 'destructive',
        onPress: async () => {
          setIsActing(true);
          setNotice(null);
          const controller = newController();
          try {
            await invitesApi.cancelRequest(token, controller.signal);
            setPreview({ ...preview, my_status: 'none', my_escrow_stars: undefined, escrow_expires_at: undefined });
            load(true);
          } catch (err: any) {
            if (controller.signal.aborted) return;
            if (err?.code === 'request_not_found') {
              load(true);
            } else {
              setNotice(err?.detail || t('chats.invite.cancelFailed'));
            }
          } finally {
            setIsActing(false);
          }
        },
      },
    ]);
  };

  const renderPaid = () => {
    if (!preview || preview.price_stars == null) return null;
    const price = preview.price_stars;
    const balance = preview.my_balance ?? 0;
    const enough = balance >= price;
    const isEscrow = preview.mode === 'paid_approval';
    const isPendingEscrow = isEscrow && preview.my_status === 'pending';

    return (
      <>
        <View style={styles.priceBox}>
          <View style={styles.priceRow}>
            <Icon name="star" size={18} color={colors.accentPrimary} />
            <Text style={styles.priceText}>{formatStars(price)}</Text>
          </View>
          <Text style={styles.balanceText}>{t('chats.invite.balanceLabel', { balance: formatStars(balance) })}</Text>
        </View>

        {isPendingEscrow ? (
          <>
            <View style={styles.pendingBadge}>
              <Icon name="hourglass" size={16} color={colors.colorWarningText} />
              <Text style={styles.pendingText}>
                {t('chats.invite.pendingEscrowBadge', { price: formatStars(preview.my_escrow_stars ?? price) })}
              </Text>
            </View>
            <Text style={styles.statusText}>
              {t('chats.invite.pendingEscrowInfo')}
            </Text>
            <TouchableOpacity style={[styles.secondaryBtn, isActing && styles.btnDisabled]} onPress={() => load()} disabled={isActing} accessibilityRole="button">
              <Text style={styles.secondaryBtnText}>{t('chats.invite.checkStatus')}</Text>
            </TouchableOpacity>
            <TouchableOpacity onPress={handleCancel} disabled={isActing} accessibilityRole="button" style={styles.linkBtn}>
              <Text style={styles.dangerLinkText}>{t('chats.invite.cancelAndRefund')}</Text>
            </TouchableOpacity>
          </>
        ) : (
          <>
            <Text style={styles.statusText}>
              {isEscrow
                ? t('chats.invite.paidEscrowInfo')
                : t('chats.invite.paidDirectInfo')}
            </Text>
            {preview.my_status === 'rejected' ? (
              <Text style={styles.statusText}>
                {t('chats.invite.rejectedInfo', { retry: formatRetryAfter(preview.retry_after_seconds, language) })}
              </Text>
            ) : (
              <>
                <TouchableOpacity
                  style={[styles.primaryBtn, (isActing || !enough) && styles.btnDisabled]}
                  onPress={handlePay}
                  disabled={isActing || !enough}
                  accessibilityRole="button"
                  accessibilityState={{ disabled: isActing || !enough }}
                >
                  {isActing ? (
                    <ActivityIndicator color={colors.textOnAccent} />
                  ) : (
                    <Text style={styles.primaryBtnText}>
                      {isEscrow
                        ? t('chats.invite.payAndRequestPrice', { price: formatStars(price) })
                        : t('chats.invite.payAndJoinPrice', { price: formatStars(price) })}
                    </Text>
                  )}
                </TouchableOpacity>
                {!enough ? <Text style={styles.statusText}>{t('chats.invite.notEnoughStars')}</Text> : null}
                {!enough && canTopUp && onOpenStars ? (
                  <TouchableOpacity style={styles.secondaryBtn} onPress={onOpenStars} accessibilityRole="button">
                    <Text style={styles.secondaryBtnText}>{t('chats.invite.addStars')}</Text>
                  </TouchableOpacity>
                ) : null}
              </>
            )}
          </>
        )}
      </>
    );
  };

  const renderBody = () => {
    if (isLoading) {
      return (
        <View style={styles.center}>
          <ActivityIndicator size="large" color={colors.accentPrimary} />
        </View>
      );
    }
    if (loadError === 'invalid') {
      return (
        <View style={styles.center}>
          <Icon name="link" size={40} color={colors.textMuted} />
          <Text style={styles.stateTitle}>{t('chats.invite.invalidTitle')}</Text>
          <Text style={styles.stateText}>
            {t('chats.invite.invalidText')}
          </Text>
        </View>
      );
    }
    if (loadError === 'network' || !preview) {
      return (
        <View style={styles.center}>
          <Icon name="alert" size={40} color={colors.textMuted} />
          <Text style={styles.stateTitle}>{t('chats.invite.loadErrorTitle')}</Text>
          <Text style={styles.stateText}>{t('chats.invite.loadErrorText')}</Text>
          <TouchableOpacity style={styles.secondaryBtn} onPress={() => load()} accessibilityRole="button">
            <Text style={styles.secondaryBtnText}>{t('common.retry')}</Text>
          </TouchableOpacity>
        </View>
      );
    }

    const title = preview.title || t('chats.invite.privateGroup');
    const isPaid = (preview.mode === 'paid' || preview.mode === 'paid_approval') && preview.price_stars != null;
    const isDirect = preview.mode === 'direct';
    return (
      <ScrollView contentContainerStyle={styles.content}>
        <Avatar name={title} avatarUrl={preview.avatar_url} size={88} />
        <Text style={styles.groupTitle} numberOfLines={2}>
          {title}
        </Text>
        <View style={styles.metaRow}>
          <Icon name="lock" size={14} color={colors.textSecondary} />
          <Text style={styles.metaText}>{t('chats.invite.meta', { count: preview.member_count })}</Text>
        </View>

        {preview.my_status === 'member' && (
          <>
            <Text style={styles.statusText}>{t('chats.invite.alreadyMember')}</Text>
            <TouchableOpacity
              style={styles.primaryBtn}
              onPress={() => onOpenGroup({ id: preview.group_id, title, avatarUrl: preview.avatar_url })}
              accessibilityRole="button"
            >
              <Text style={styles.primaryBtnText}>{t('chats.invite.openGroup')}</Text>
            </TouchableOpacity>
          </>
        )}

        {isPaid && preview.my_status !== 'member' && renderPaid()}

        {!isPaid && preview.my_status === 'none' && (
          <>
            <Text style={styles.statusText}>
              {isDirect
                ? t('chats.invite.directInfo')
                : t('chats.invite.approvalInfo')}
            </Text>
            <TouchableOpacity
              style={[styles.primaryBtn, isActing && styles.btnDisabled]}
              onPress={handleRequest}
              disabled={isActing}
              accessibilityRole="button"
            >
              {isActing ? (
                <ActivityIndicator color={colors.textOnAccent} />
              ) : (
                <Text style={styles.primaryBtnText}>{isDirect ? t('chats.invite.joinGroup') : t('chats.invite.requestJoin')}</Text>
              )}
            </TouchableOpacity>
          </>
        )}

        {!isPaid && preview.my_status === 'pending' && (
          <>
            <View style={styles.pendingBadge}>
              <Icon name="hourglass" size={16} color={colors.colorWarningText} />
              <Text style={styles.pendingText}>{t('chats.invite.pendingBadge')}</Text>
            </View>
            <Text style={styles.statusText}>
              {t('chats.invite.pendingInfo')}
            </Text>
            <TouchableOpacity
              style={[styles.secondaryBtn, isActing && styles.btnDisabled]}
              onPress={() => load()}
              disabled={isActing}
              accessibilityRole="button"
            >
              <Text style={styles.secondaryBtnText}>{t('chats.invite.checkStatus')}</Text>
            </TouchableOpacity>
            <TouchableOpacity onPress={handleCancel} disabled={isActing} accessibilityRole="button" style={styles.linkBtn}>
              <Text style={styles.dangerLinkText}>{t('chats.invite.cancelRequest')}</Text>
            </TouchableOpacity>
          </>
        )}

        {!isPaid && preview.my_status === 'rejected' && (
          <Text style={styles.statusText}>
            {t('chats.invite.rejectedInfo', { retry: formatRetryAfter(preview.retry_after_seconds, language) })}
          </Text>
        )}

        {notice ? <Text style={styles.noticeText}>{notice}</Text> : null}
      </ScrollView>
    );
  };

  return (
    <View style={[styles.container, { paddingTop: insets.top, paddingBottom: insets.bottom }]}>
      <View style={styles.header}>
        <TouchableOpacity onPress={onBack} hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }} accessibilityLabel={t('common.back')}>
          <Icon name="back" size={24} color={colors.textPrimary} />
        </TouchableOpacity>
        <Text style={styles.headerTitle}>{t('chats.invite.headerTitle')}</Text>
        <View style={styles.headerSpacer} />
      </View>
      {renderBody()}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: { flex: 1, backgroundColor: colors.bgSurface },
    header: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: 16,
      paddingVertical: 12,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderDefault,
    },
    headerTitle: { fontSize: 16, fontWeight: '700', color: colors.textPrimary },
    headerSpacer: { width: 24 },
    center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 32, gap: 12 },
    stateTitle: { fontSize: 17, fontWeight: '700', color: colors.textPrimary, textAlign: 'center' },
    stateText: { fontSize: 14, lineHeight: 20, color: colors.textSecondary, textAlign: 'center' },
    content: { alignItems: 'center', paddingHorizontal: 24, paddingTop: 40, paddingBottom: 32 },
    groupTitle: { fontSize: 22, fontWeight: '700', color: colors.textPrimary, textAlign: 'center', marginTop: 16 },
    metaRow: { flexDirection: 'row', alignItems: 'center', gap: 6, marginTop: 6 },
    metaText: { fontSize: 14, color: colors.textSecondary },
    statusText: { fontSize: 14, lineHeight: 21, color: colors.textSecondary, textAlign: 'center', marginTop: 24 },
    primaryBtn: {
      alignSelf: 'stretch',
      marginTop: 24,
      minHeight: 48,
      borderRadius: 14,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    primaryBtnText: { fontSize: 16, fontWeight: '700', color: colors.textOnAccent },
    secondaryBtn: {
      alignSelf: 'stretch',
      marginTop: 20,
      minHeight: 46,
      borderRadius: 14,
      backgroundColor: colors.tintAccent10,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: 20,
    },
    secondaryBtnText: { fontSize: 15, fontWeight: '600', color: colors.accentPrimary },
    btnDisabled: { opacity: 0.6 },
    pendingBadge: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      marginTop: 24,
      paddingHorizontal: 14,
      paddingVertical: 8,
      borderRadius: 999,
      backgroundColor: colors.tintWarning10,
    },
    pendingText: { fontSize: 14, fontWeight: '600', color: colors.colorWarningText },
    priceBox: {
      alignSelf: 'stretch',
      alignItems: 'center',
      marginTop: 24,
      paddingVertical: 16,
      borderRadius: 14,
      backgroundColor: colors.tintAccent10,
    },
    priceRow: { flexDirection: 'row', alignItems: 'center', gap: 8 },
    priceText: { fontSize: 22, fontWeight: '800', color: colors.textPrimary },
    balanceText: { fontSize: 13, color: colors.textSecondary, marginTop: 6 },
    linkBtn: { marginTop: 16, padding: 8 },
    dangerLinkText: { fontSize: 14, fontWeight: '600', color: colors.colorErrorText },
    noticeText: { fontSize: 13, lineHeight: 19, color: colors.colorErrorText, textAlign: 'center', marginTop: 16 },
  });
