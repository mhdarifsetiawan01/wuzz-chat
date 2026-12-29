/**
 * WuzzChat Design System — BentoHighlightCard
 * Kartu sorotan Bento 2-kolom dengan gradien diagonal SVG sejati (Amber, Violet, Azure)
 * untuk Saldo Star, Paket PRO, Grup Berbayar, dan Permohonan Bergabung.
 */

import React, { useId } from 'react';
import {
  StyleProp,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
  ViewStyle,
} from 'react-native';
import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';
import { Icon } from '../Icon';
import type { IconName } from '../icons/registry';
import { ColorTokens, ResolvedScheme, useTheme, useThemedStyles } from '../../theme';

export type BentoTone = 'amber' | 'violet' | 'azure';

export interface BentoHighlightCardProps {
  tone: BentoTone;
  icon: IconName;
  label: string;
  value: string;
  subtext?: string;
  badge?: number | string;
  /** Mode baris horizontal ringkas saat hanya 1 kartu Bento yang tampil penuh lebar layar. */
  compactRow?: boolean;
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
  compactRow = false,
  onPress,
  disabled = false,
  accessibilityLabel,
  style,
}) => {
  const { colors, isDark } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const gradId = `${useId()}-bento-${tone}`;

  const toneStyle =
    tone === 'amber'
      ? {
          gradStart: colors.bentoAmberGradStart,
          gradEnd: colors.bentoAmberGradEnd,
          border: colors.bentoAmberBorder,
          iconColor: colors.bentoAmberAccent,
          iconBg: isDark ? 'rgba(251, 191, 36, 0.16)' : 'rgba(245, 158, 11, 0.16)',
          subColor: colors.bentoAmberAccent,
        }
      : tone === 'violet'
        ? {
            gradStart: colors.bentoVioletGradStart,
            gradEnd: colors.bentoVioletGradEnd,
            border: colors.bentoVioletBorder,
            iconColor: colors.bentoVioletAccent,
            iconBg: isDark ? 'rgba(192, 132, 252, 0.18)' : 'rgba(124, 58, 237, 0.12)',
            subColor: colors.bentoVioletAccent,
          }
        : {
            gradStart: colors.bentoAzureGradStart,
            gradEnd: colors.bentoAzureGradEnd,
            border: colors.bentoAzureBorder,
            iconColor: colors.colorInfoText,
            iconBg: colors.tintAccent10,
            subColor: colors.colorInfoText,
          };

  const backgroundSvg = (
    <View pointerEvents="none" style={StyleSheet.absoluteFill}>
      <Svg width="100%" height="100%" preserveAspectRatio="none">
        <Defs>
          <LinearGradient id={gradId} x1="0%" y1="0%" x2="100%" y2="100%">
            <Stop offset="0%" stopColor={toneStyle.gradStart} stopOpacity={1} />
            <Stop offset="100%" stopColor={toneStyle.gradEnd} stopOpacity={1} />
          </LinearGradient>
        </Defs>
        <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${gradId})`} />
      </Svg>
    </View>
  );

  const inner = compactRow ? (
    <>
      {backgroundSvg}
      <View style={styles.compactRowWrap}>
        <View style={[styles.iconWrapCompact, { backgroundColor: toneStyle.iconBg }]}>
          <Icon name={icon} size={17} color={toneStyle.iconColor} />
        </View>
        <View style={styles.compactBody}>
          <Text style={styles.label} numberOfLines={1}>
            {label}
          </Text>
          <Text style={styles.value} numberOfLines={1}>
            {value}
          </Text>
        </View>
        {subtext ? (
          <Text style={[styles.compactSubtext, { color: toneStyle.subColor }]} numberOfLines={1}>
            {subtext}
          </Text>
        ) : null}
      </View>
    </>
  ) : (
    <>
      {backgroundSvg}
      <View style={styles.topRow}>
        <View style={[styles.iconWrap, { backgroundColor: toneStyle.iconBg }]}>
          <Icon name={icon} size={15} color={toneStyle.iconColor} />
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
    compactRow && styles.cardCompactRow,
    { borderColor: toneStyle.border },
    disabled && styles.disabled,
    style,
  ];

  if (onPress) {
    return (
      <TouchableOpacity
        style={cardStyle}
        onPress={onPress}
        disabled={disabled}
        activeOpacity={0.78}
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
      paddingVertical: 11,
      overflow: 'hidden',
      elevation: 0,
    },
    cardCompactRow: {
      paddingVertical: 12,
      paddingHorizontal: 14,
    },
    disabled: {
      opacity: 0.5,
    },
    topRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      marginBottom: 6,
    },
    iconWrap: {
      width: 26,
      height: 26,
      borderRadius: 8,
      alignItems: 'center',
      justifyContent: 'center',
    },
    iconWrapCompact: {
      width: 34,
      height: 34,
      borderRadius: 11,
      alignItems: 'center',
      justifyContent: 'center',
    },
    compactRowWrap: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 11,
    },
    compactBody: {
      flex: 1,
      minWidth: 0,
    },
    compactSubtext: {
      fontSize: 12,
      fontWeight: '700',
      flexShrink: 0,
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
      color: isDark ? colors.textSecondary : '#475569',
      marginBottom: 1,
    },
    value: {
      fontSize: 15.5,
      fontWeight: '800',
      color: colors.textPrimary,
      letterSpacing: -0.2,
    },
    subtext: {
      fontSize: 11.5,
      fontWeight: '700',
      marginTop: 4,
    },
  });
};
