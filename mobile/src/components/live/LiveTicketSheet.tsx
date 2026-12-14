/**
 * Bottom Sheet konfirmasi pembelian Tiket Live Berbayar.
 * Memuat saldo Star pengguna, teks transparansi kebijakan Host (DEC-LIVE-02), dan Idempotency-Key.
 */

import React, { useEffect, useState } from 'react';
import { ActivityIndicator, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { generateLiveIdempotencyKey, liveApi, LiveSession } from '../../api/live';
import { starsApi } from '../../api/stars';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { LIVE_TICKET_TRANSPARENCY_NOTICE } from '../../utils/liveSession';
import { BottomSheetModal } from '../BottomSheetModal';
import { Icon } from '../Icon';

export interface LiveTicketSheetProps {
  visible: boolean;
  session: LiveSession | null;
  onClose: () => void;
  onTicketPurchased: () => void;
  onOpenStarsWallet?: () => void;
}

export const LiveTicketSheet: React.FC<LiveTicketSheetProps> = ({
  visible,
  session,
  onClose,
  onTicketPurchased,
  onOpenStarsWallet,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  const [balance, setBalance] = useState<number | null>(null);
  const [debt, setDebt] = useState(0);
  const [loadingWallet, setLoadingWallet] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!visible || !session) return;
    let cancelled = false;
    setLoadingWallet(true);
    setError('');
    starsApi
      .getWallet()
      .then((w) => {
        if (cancelled) return;
        setBalance(w.balance);
        setDebt(w.debt || 0);
      })
      .catch(() => {
        if (!cancelled) setBalance(null);
      })
      .finally(() => {
        if (!cancelled) setLoadingWallet(false);
      });
    return () => {
      cancelled = true;
    };
  }, [visible, session?.id]);

  if (!session) return null;

  const price = session.ticket_price_stars;
  const insufficient = balance !== null && balance < price;
  const hasDebt = debt > 0;

  const handleBuy = async () => {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await liveApi.buyTicket(session.id, generateLiveIdempotencyKey());
      onClose();
      onTicketPurchased();
    } catch (err: any) {
      const code = err?.code || err?.data?.code;
      if (code === 'stars_debt') {
        setError('Anda memiliki tanggungan Star dari pembelian dibatalkan. Selesaikan di Dompet Star terlebih dahulu.');
      } else if (code === 'insufficient_stars') {
        setError('Saldo Star Anda tidak mencukupi untuk membeli tiket ini.');
      } else if (code === 'live_not_active' || code === 'live_already_ended') {
        setError('Sesi Live sedang dijeda atau sudah berakhir. Star Anda tidak dipotong.');
      } else {
        setError(err?.message || 'Gagal membeli tiket Live.');
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <BottomSheetModal visible={visible} onClose={onClose} title="Tiket Live Berbayar">
      <View style={styles.content}>
        <View style={styles.summaryCard}>
          <Text style={styles.liveTitle} numberOfLines={2}>
            {session.title}
          </Text>
          <View style={styles.priceRow}>
            <Icon name="star" size={20} color={colors.accentPrimary} />
            <Text style={styles.priceValue}>{price} Star</Text>
          </View>
          <View style={styles.balanceRow}>
            <Text style={styles.balanceLabel}>Saldo Star Anda:</Text>
            {loadingWallet ? (
              <ActivityIndicator size="small" color={colors.accentPrimary} />
            ) : (
              <Text style={[styles.balanceValue, insufficient && styles.balanceShort]}>
                {balance !== null ? `${balance} Star` : '—'}
              </Text>
            )}
          </View>
        </View>

        <View style={styles.noticeBox}>
          <Icon name="info" size={16} color={colors.accentPrimary} />
          <Text style={styles.noticeText}>{LIVE_TICKET_TRANSPARENCY_NOTICE}</Text>
        </View>

        {hasDebt && (
          <View style={styles.errorBox}>
            <Icon name="alert" size={16} color={colors.colorErrorText} />
            <Text style={styles.errorText}>
              Dompet Anda memiliki tanggungan {debt} Star. Pembelian tiket ditahan sampai tanggungan selesai.
            </Text>
          </View>
        )}

        {error ? (
          <View style={styles.errorBox}>
            <Icon name="alert" size={16} color={colors.colorErrorText} />
            <Text style={styles.errorText}>{error}</Text>
          </View>
        ) : null}

        <View style={styles.actions}>
          <TouchableOpacity style={styles.secondaryBtn} onPress={onClose} disabled={busy} activeOpacity={0.85}>
            <Text style={styles.secondaryBtnText}>Batal</Text>
          </TouchableOpacity>
          {insufficient && onOpenStarsWallet ? (
            <TouchableOpacity
              style={styles.primaryBtn}
              onPress={() => {
                onClose();
                onOpenStarsWallet();
              }}
              activeOpacity={0.85}
            >
              <Icon name="star" size={16} color={colors.textOnAccent} />
              <Text style={styles.primaryBtnText}>Isi Ulang Star</Text>
            </TouchableOpacity>
          ) : (
            <TouchableOpacity
              style={[styles.primaryBtn, (busy || hasDebt) && styles.disabledBtn]}
              onPress={handleBuy}
              disabled={busy || hasDebt}
              activeOpacity={0.85}
            >
              {busy ? (
                <ActivityIndicator size="small" color={colors.textOnAccent} />
              ) : (
                <Text style={styles.primaryBtnText}>Bayar {price} Star & Gabung</Text>
              )}
            </TouchableOpacity>
          )}
        </View>
      </View>
    </BottomSheetModal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    content: {
      gap: spacing.md,
      paddingTop: spacing.xs,
    },
    summaryCard: {
      backgroundColor: colors.bgBase,
      borderRadius: radius.lg,
      padding: spacing.md,
      gap: spacing.sm,
    },
    liveTitle: {
      fontSize: 16,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    priceRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.xs,
    },
    priceValue: {
      fontSize: 20,
      fontWeight: '800',
      color: colors.textPrimary,
    },
    balanceRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingTop: spacing.xs,
      borderTopWidth: StyleSheet.hairlineWidth,
      borderTopColor: colors.borderDefault,
    },
    balanceLabel: {
      fontSize: 13,
      color: colors.textSecondary,
    },
    balanceValue: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    balanceShort: {
      color: colors.colorErrorText,
    },
    noticeBox: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      gap: spacing.sm,
      backgroundColor: colors.tintAccent10,
      padding: spacing.md,
      borderRadius: radius.md,
    },
    noticeText: {
      flex: 1,
      fontSize: 12.5,
      color: colors.textPrimary,
      lineHeight: 18,
    },
    errorBox: {
      flexDirection: 'row',
      alignItems: 'flex-start',
      gap: spacing.xs,
      backgroundColor: colors.tintError10,
      padding: spacing.sm + 2,
      borderRadius: radius.md,
    },
    errorText: {
      flex: 1,
      fontSize: 13,
      color: colors.colorErrorText,
      lineHeight: 18,
    },
    actions: {
      flexDirection: 'row',
      gap: spacing.sm,
    },
    secondaryBtn: {
      flex: 1,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderDefault,
      alignItems: 'center',
      justifyContent: 'center',
    },
    secondaryBtnText: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    primaryBtn: {
      flex: 1.8,
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'center',
      gap: 6,
    },
    disabledBtn: {
      opacity: 0.6,
    },
    primaryBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
