/**
 * WuzzChat Mobile - MentionJumpButton
 * Tombol melayang '@' + badge angka di pojok kanan bawah ChatScreen untuk melompat ke pesan mention belum dibaca.
 * Stabil untuk React Native New Architecture (Fabric): tanpa swap Animated.Value dengan angka primitif.
 */

import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { ColorTokens, ResolvedScheme, useThemedStyles } from '../theme';
import { useI18n } from '../i18n';

export interface MentionJumpButtonProps {
  count: number;
  onPress: () => void;
  /** Jarak dari sisi bawah area timeline (otomatis di atas tombol scroll-to-bottom jika ada). */
  bottomOffset?: number;
}

export const MentionJumpButton: React.FC<MentionJumpButtonProps> = ({
  count,
  onPress,
  bottomOffset = 16,
}) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();

  if (count <= 0) return null;

  const badgeText = count > 99 ? '99+' : String(count);

  return (
    <TouchableOpacity
      style={[styles.container, { bottom: bottomOffset }]}
      onPress={onPress}
      activeOpacity={0.82}
      accessibilityRole="button"
      accessibilityLabel={t('chats.mention.jumpLabel', { count: String(count) })}
      hitSlop={{ top: 6, bottom: 6, left: 6, right: 6 }}
    >
      <Text style={styles.atSymbol}>@</Text>
      <View style={styles.badge}>
        <Text style={styles.badgeText}>{badgeText}</Text>
      </View>
    </TouchableOpacity>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
    container: {
      position: 'absolute',
      right: 14,
      width: 44,
      height: 44,
      borderRadius: 22,
      backgroundColor: colors.bgElevated,
      borderWidth: 1,
      borderColor: colors.borderDefault,
      alignItems: 'center',
      justifyContent: 'center',
      shadowColor: '#000000',
      shadowOffset: { width: 0, height: 3 },
      shadowOpacity: isDark ? 0.36 : 0.14,
      shadowRadius: 8,
      elevation: 5,
      zIndex: 30,
    },
    atSymbol: {
      fontSize: 20,
      fontWeight: '700',
      color: colors.accentPrimary,
      includeFontPadding: false,
    },
    badge: {
      position: 'absolute',
      top: -5,
      right: -5,
      minWidth: 20,
      height: 20,
      borderRadius: 10,
      paddingHorizontal: 5,
      backgroundColor: colors.mentionBadgeBg,
      alignItems: 'center',
      justifyContent: 'center',
      borderWidth: 1.5,
      borderColor: colors.bgElevated,
    },
    badgeText: {
      fontSize: 10,
      fontWeight: '700',
      color: colors.mentionBadgeText,
      lineHeight: 13,
    },
  });
};
