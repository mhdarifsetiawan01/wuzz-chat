/**
 * WuzzChat Design System — BentoHighlightCard
 * Kartu sorotan Bento 2-kolom bernuansa Tinted Glass (Amber, Violet, Azure)
 * untuk Saldo Star, Paket PRO, Grup Berbayar, dan Permohonan Bergabung.
 */

import React from 'react';
import {
  StyleProp,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
  ViewStyle,
} from 'react-native';
import { Icon } from '../Icon';
import type { IconName } from '../icons/registry';
import { ColorTokens, ResolvedScheme, spacing, useTheme, useThemedStyles } from '../../theme';

export type BentoTone = 'amber' | 'violet' | 'azure';

export interface BentoHighlightCardProps {
  tone: BentoTone;
  icon: IconName;
  label: string;
  value: string;
  subtext?: string;
  badge?: number | string;
  onPress?: () => void;
  disabled?: boolean;
  accessibilityLabel?: string;
  style?: StyleProp<ViewStyle>;
}

export const BentoHighlightCard: React.FC<BentoHighlightCardProps> = ({
  tone,
  icon,
  label,
  value,
  subtext,
  badge,
  onPress,
  disabled = false,
  accessibilityLabel,
  style,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  const toneStyle =
    tone === 'amber'
      ? {
          bg: colors.bentoAmberBg,
          border: colors.bentoAmberBorder,
          iconColor: colors.colorWarningText,
          iconBg: colors.tintWarning10,
          subColor: colors.colorWarningText,
        }
      : tone === 'violet'
        ? {
            bg: colors.bentoVioletBg,
            border: colors.bentoVioletBorder,
            iconColor: colors.colorPurple,
            iconBg: colors.tintPurple10,
            subColor: colors.colorPurple,
          }
        : {
            bg: colors.bentoAzureBg,
            border: colors.bentoAzureBorder,
            iconColor: colors.colorInfoText,
            iconBg: colors.tintAccent10,
            subColor: colors.colorInfoText,
          };

  const inner = (
    <>
      <View style={styles.topRow}>
        <View style={[styles.iconWrap, { backgroundColor: toneStyle.iconBg }]}>
          <Icon name={icon} size={17} color={toneStyle.iconColor} />
        </View>
        {badge !== undefined && badge !== 0 && badge !== '' ? (
          <View style={[styles.badge, { backgroundColor: toneStyle.iconBg, borderColor: toneStyle.border }]}>
            <Text style={[styles.badgeText, { color: toneStyle.iconColor }]}>{String(badge)}</Text>
          </View>
        ) : null}
      </View>

      <Text style={styles.label} numberOfLines={1}>
        {label}
      </Text>
      <Text style={styles.value} numberOfLines={1}>
        {value}
      </Text>
      {subtext ? (
        <Text style={[styles.subtext, { color: toneStyle.subColor }]} numberOfLines={1}>
          {subtext}
        </Text>
      ) : null}
    </>
  );

  const cardStyle = [
    styles.card,
    { backgroundColor: toneStyle.bg, borderColor: toneStyle.border },
    disabled && styles.disabled,
    style,
  ];

  if (onPress) {
    return (
      <TouchableOpacity
        style={cardStyle}
        onPress={onPress}
        disabled={disabled}
        activeOpacity={0.76}
        accessibilityRole="button"
        accessibilityLabel={accessibilityLabel || `${label}: ${value}`}
      >
        {inner}
      </TouchableOpacity>
    );
  }

  return (
    <View style={cardStyle} accessibilityLabel={accessibilityLabel || `${label}: ${value}`}>
      {inner}
    </View>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
    card: {
      flex: 1,
      minWidth: 0,
      borderRadius: 18,
      borderWidth: 1,
      paddingHorizontal: 13,
      paddingVertical: 12,
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 3 },
      shadowOpacity: isDark ? 0.24 : 0.06,
      shadowRadius: 10,
      elevation: 2,
    },
    disabled: {
      opacity: 0.5,
    },
    topRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      marginBottom: 8,
    },
    iconWrap: {
      width: 30,
      height: 30,
      borderRadius: 10,
      alignItems: 'center',
      justifyContent: 'center',
    },
    badge: {
      minWidth: 22,
      height: 20,
      borderRadius: 10,
      borderWidth: 1,
      paddingHorizontal: 6,
      alignItems: 'center',
      justifyContent: 'center',
    },
    badgeText: {
      fontSize: 11,
      fontWeight: '700',
    },
    label: {
      fontSize: 11.5,
      fontWeight: '600',
      color: colors.textSecondary,
      marginBottom: 2,
    },
    value: {
      fontSize: 15.5,
      fontWeight: '800',
      color: colors.textPrimary,
      letterSpacing: -0.2,
    },
    subtext: {
      fontSize: 11.5,
      fontWeight: '600',
      marginTop: spacing.xs,
    },
  });
};
