/**
 * Drawer Katalog Gift Star Dinamis untuk LiveRoomScreen.
 * 0 emoji mentah di UI chrome — memakai ikon vektor <Icon /> & token tema penuh.
 */

import React, { useEffect, useState } from 'react';
import {
  ActivityIndicator,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { LiveGift } from '../../api/live';
import { starsApi } from '../../api/stars';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { BottomSheetModal } from '../BottomSheetModal';
import { Icon } from '../Icon';
import type { IconName } from '../icons/registry';

export interface GiftDrawerProps {
  visible: boolean;
  gifts: LiveGift[];
  onClose: () => void;
  onSendGift: (gift: LiveGift, quantity: number) => Promise<number | null>;
  onOpenStarsWallet?: () => void;
}

const GIFT_ICON_MAP: Record<string, IconName> = {
  fire: 'bolt',
  coffee: 'bulb',
  rose: 'heart',
  star: 'star',
  rocket: 'sparkle',
  crown: 'crown',
  meteor: 'sparkle',
};

const QUANTITIES = [1, 5, 10];

export const GiftDrawer: React.FC<GiftDrawerProps> = ({
  visible,
  gifts,
  onClose,
  onSendGift,
  onOpenStarsWallet,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  const [selected, setSelected] = useState<LiveGift | null>(null);
  const [quantity, setQuantity] = useState(1);
  const [balance, setBalance] = useState<number | null>(null);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!visible) return;
    setError('');
    if (!selected && gifts.length > 0) {
      setSelected(gifts[0]);
    }
    let cancelled = false;
    starsApi
      .getWallet()
      .then((w) => {
        if (!cancelled) setBalance(w.balance);
      })
      .catch(() => {
        if (!cancelled) setBalance(null);
      });
    return () => {
      cancelled = true;
    };
  }, [visible, gifts]);

  const totalCost = selected ? selected.price_stars * quantity : 0;
  const insufficient = balance !== null && selected !== null && balance < totalCost;

  const handleSend = async () => {
    if (!selected || sending) return;
    setSending(true);
    setError('');
    try {
      const nextBal = await onSendGift(selected, quantity);
      if (typeof nextBal === 'number') {
        setBalance(nextBal);
      }
      onClose();
    } catch (err: any) {
      const code = err?.code || err?.data?.code;
      if (code === 'insufficient_stars') {
        setError('Saldo Star Anda tidak mencukupi.');
      } else if (code === 'stars_debt') {
        setError('Anda memiliki tanggungan Star. Selesaikan di Dompet Star dulu.');
      } else if (code === 'live_rate_limited') {
        setError('Terlalu cepat mengirim Gift, tunggu sebentar.');
      } else {
        setError(err?.message || 'Gagal mengirim Gift.');
      }
    } finally {
      setSending(false);
    }
  };

  return (
    <BottomSheetModal visible={visible} onClose={onClose} title="Kirim Gift Star">
      <View style={styles.wrap}>
        <View style={styles.walletRow}>
          <View style={styles.walletLeft}>
            <Icon name="star" size={16} color={colors.accentPrimary} />
            <Text style={styles.walletText}>
              Saldo: {balance !== null ? `${balance} Star` : '—'}
            </Text>
          </View>
          {onOpenStarsWallet && (
            <TouchableOpacity
              onPress={() => {
                onClose();
                onOpenStarsWallet();
              }}
              activeOpacity={0.8}
            >
              <Text style={styles.topUpLink}>Isi Ulang</Text>
            </TouchableOpacity>
          )}
        </View>

        <ScrollView
          style={styles.gridScroll}
          contentContainerStyle={styles.grid}
          showsVerticalScrollIndicator={false}
        >
          {gifts.map((g) => {
            const isSel = selected?.id === g.id;
            const iconName: IconName = GIFT_ICON_MAP[g.icon_key] || 'star';
            return (
              <TouchableOpacity
                key={g.id}
                style={[styles.giftCard, isSel && styles.giftCardSelected]}
                onPress={() => setSelected(g)}
                activeOpacity={0.85}
              >
                <View style={[styles.giftIconWrap, isSel && styles.giftIconWrapSelected]}>
                  <Icon
                    name={iconName}
                    size={22}
                    color={isSel ? colors.textOnAccent : colors.accentPrimary}
                  />
                </View>
                <Text style={styles.giftName} numberOfLines={1}>
                  {g.name}
                </Text>
                <Text style={styles.giftPrice}>{g.price_stars} Star</Text>
              </TouchableOpacity>
            );
          })}
        </ScrollView>

        <View style={styles.qtyRow}>
          <Text style={styles.qtyLabel}>Jumlah</Text>
          <View style={styles.qtyPills}>
            {QUANTITIES.map((q) => (
              <TouchableOpacity
                key={q}
                style={[styles.qtyPill, quantity === q && styles.qtyPillActive]}
                onPress={() => setQuantity(q)}
                activeOpacity={0.85}
              >
                <Text style={[styles.qtyPillText, quantity === q && styles.qtyPillTextActive]}>
                  ×{q}
                </Text>
              </TouchableOpacity>
            ))}
          </View>
        </View>

        {error ? <Text style={styles.errorText}>{error}</Text> : null}

        <TouchableOpacity
          style={[styles.sendBtn, (!selected || sending || insufficient) && styles.sendBtnDisabled]}
          onPress={handleSend}
          disabled={!selected || sending || insufficient}
          activeOpacity={0.85}
        >
          {sending ? (
            <ActivityIndicator size="small" color={colors.textOnAccent} />
          ) : (
            <Text style={styles.sendBtnText}>
              {selected
                ? insufficient
                  ? `Saldo Kurang (${totalCost} Star)`
                  : `Kirim ${selected.name} ×${quantity} (${totalCost} Star)`
                : 'Pilih Gift'}
            </Text>
          )}
        </TouchableOpacity>
      </View>
    </BottomSheetModal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    wrap: {
      gap: spacing.md,
    },
    walletRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      backgroundColor: colors.bgBase,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm,
      borderRadius: radius.md,
    },
    walletLeft: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
    },
    walletText: {
      fontSize: 13.5,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    topUpLink: {
      fontSize: 13,
      fontWeight: '700',
      color: colors.accentPrimary,
    },
    gridScroll: {
      flexShrink: 1,
      maxHeight: 240,
    },
    grid: {
      flexDirection: 'row',
      flexWrap: 'wrap',
      gap: spacing.sm,
    },
    giftCard: {
      width: '31%',
      backgroundColor: colors.bgBase,
      borderRadius: radius.md,
      paddingVertical: spacing.sm + 2,
      paddingHorizontal: spacing.xs,
      alignItems: 'center',
      borderWidth: 1.5,
      borderColor: 'transparent',
      gap: 4,
    },
    giftCardSelected: {
      borderColor: colors.accentPrimary,
      backgroundColor: colors.tintAccent10,
    },
    giftIconWrap: {
      width: 40,
      height: 40,
      borderRadius: 12,
      backgroundColor: colors.tintAccent10,
      alignItems: 'center',
      justifyContent: 'center',
    },
    giftIconWrapSelected: {
      backgroundColor: colors.accentFill,
    },
    giftName: {
      fontSize: 12.5,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    giftPrice: {
      fontSize: 11.5,
      fontWeight: '700',
      color: colors.textSecondary,
    },
    qtyRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
    },
    qtyLabel: {
      fontSize: 13,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    qtyPills: {
      flexDirection: 'row',
      gap: spacing.xs,
    },
    qtyPill: {
      paddingHorizontal: spacing.md,
      paddingVertical: 6,
      borderRadius: radius.full,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderDefault,
    },
    qtyPillActive: {
      backgroundColor: colors.accentFill,
      borderColor: colors.accentFill,
    },
    qtyPillText: {
      fontSize: 13,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    qtyPillTextActive: {
      color: colors.textOnAccent,
    },
    errorText: {
      fontSize: 12.5,
      color: colors.colorErrorText,
      textAlign: 'center',
    },
    sendBtn: {
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    sendBtnDisabled: {
      opacity: 0.55,
    },
    sendBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
