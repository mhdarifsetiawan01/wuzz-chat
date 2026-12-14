/**
 * Overlay animasi Gift Star bertingkat (mini / banner / floating / fullscreen) dengan combo counter.
 * Non-blocking (pointerEvents="none") agar penonton tetap bebas chat & klik tombol aksi.
 */

import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { LiveGiftComboItem } from '../../utils/liveSession';
import { Icon } from '../Icon';

export interface GiftAnimationOverlayProps {
  combos: LiveGiftComboItem[];
}

export const GiftAnimationOverlay: React.FC<GiftAnimationOverlayProps> = ({ combos }) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  if (combos.length === 0) return null;

  const fullscreenItem = combos.find((c) => c.event.animation_tier === 'fullscreen');
  const banners = combos.filter((c) => c.event.animation_tier !== 'fullscreen');

  return (
    <View style={styles.container} pointerEvents="none">
      {fullscreenItem ? (
        <View style={styles.fullscreenCard}>
          <View style={styles.fullscreenBadge}>
            <Icon name="sparkle" size={22} color={colors.textOnAccent} />
          </View>
          <Text style={styles.fullscreenTitle}>
            {fullscreenItem.event.sender_name} mengirim {fullscreenItem.event.gift_name}
          </Text>
          <Text style={styles.fullscreenMeta}>
            ×{fullscreenItem.comboCount} · {fullscreenItem.totalStarsAccum} Star
          </Text>
        </View>
      ) : null}

      {banners.map((item) => {
        const isFloating = item.event.animation_tier === 'floating';
        return (
          <View key={item.key} style={[styles.bannerPill, isFloating && styles.floatingPill]}>
            <View style={styles.iconWrap}>
              <Icon
                name={isFloating ? 'crown' : 'star'}
                size={16}
                color={colors.textOnAccent}
              />
            </View>
            <View style={styles.bannerTextWrap}>
              <Text style={styles.senderText} numberOfLines={1}>
                {item.event.sender_name}
              </Text>
              <Text style={styles.giftText} numberOfLines={1}>
                kirim {item.event.gift_name} ({item.totalStarsAccum} Star)
              </Text>
            </View>
            <View style={styles.comboPill}>
              <Text style={styles.comboText}>×{item.comboCount}</Text>
            </View>
          </View>
        );
      })}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: {
      gap: spacing.xs,
      paddingHorizontal: spacing.md,
      marginBottom: spacing.sm,
    },
    fullscreenCard: {
      alignSelf: 'center',
      backgroundColor: colors.accentFill,
      borderRadius: radius.xl,
      paddingHorizontal: spacing.lg,
      paddingVertical: spacing.md,
      alignItems: 'center',
      gap: 4,
      marginBottom: spacing.xs,
    },
    fullscreenBadge: {
      width: 40,
      height: 40,
      borderRadius: 20,
      backgroundColor: 'rgba(255,255,255,0.2)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    fullscreenTitle: {
      fontSize: 15,
      fontWeight: '800',
      color: colors.textOnAccent,
      textAlign: 'center',
    },
    fullscreenMeta: {
      fontSize: 13,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    bannerPill: {
      alignSelf: 'flex-start',
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
      backgroundColor: 'rgba(15, 23, 42, 0.78)',
      borderRadius: radius.full,
      paddingVertical: 6,
      paddingLeft: 6,
      paddingRight: spacing.md,
      maxWidth: '88%',
    },
    floatingPill: {
      backgroundColor: colors.accentFill,
    },
    iconWrap: {
      width: 28,
      height: 28,
      borderRadius: 14,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    bannerTextWrap: {
      flexShrink: 1,
    },
    senderText: {
      fontSize: 12.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    giftText: {
      fontSize: 11.5,
      color: 'rgba(255,255,255,0.88)',
    },
    comboPill: {
      backgroundColor: colors.dangerFill,
      borderRadius: radius.full,
      paddingHorizontal: 8,
      paddingVertical: 2,
    },
    comboText: {
      fontSize: 13,
      fontWeight: '800',
      color: colors.textOnAccent,
    },
  });
