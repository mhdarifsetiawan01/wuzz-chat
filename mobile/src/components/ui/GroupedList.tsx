/**
 * WuzzChat Design System — Inset Grouped List & Quick Action Bar
 * Bahasa visual modern ala Telegram / WhatsApp: kanvas bersih, seksi terkelompok tanpa border keras,
 * hairline divider ber-indent sejajar teks, dan quick-action tiles yang mudah dijangkau jempol.
 * Mendukung Mode Gelap & Mode Terang secara otomatis lewat useTheme().
 */

import React from 'react';
import {
  ActivityIndicator,
  StyleProp,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
  ViewStyle,
} from 'react-native';
import { Icon } from '../Icon';
import type { IconName } from '../icons/registry';
import { ColorTokens, ResolvedScheme, radius, spacing, useTheme, useThemedStyles } from '../../theme';

export interface GroupedSectionProps {
  title?: string;
  footer?: string;
  children: React.ReactNode;
  style?: StyleProp<ViewStyle>;
}

export const GroupedSection: React.FC<GroupedSectionProps> = ({
  title,
  footer,
  children,
  style,
}) => {
  const styles = useThemedStyles(makeStyles);
  return (
    <View style={[styles.sectionWrap, style]}>
      {title ? <Text style={styles.sectionHeader}>{title}</Text> : null}
      <View style={styles.sectionCard}>{children}</View>
      {footer ? <Text style={styles.sectionFooter}>{footer}</Text> : null}
    </View>
  );
};

export interface GroupedRowProps {
  icon?: IconName;
  iconColor?: string;
  iconBg?: string;
  title: string;
  titleExpanded?: boolean;
  subtitle?: string;
  value?: string;
  valueColor?: string;
  badge?: number | string;
  rightElement?: React.ReactNode;
  onPress?: () => void;
  disabled?: boolean;
  isLoading?: boolean;
  destructive?: boolean;
  showChevron?: boolean;
  isLast?: boolean;
  accessibilityLabel?: string;
}

export const GroupedRow: React.FC<GroupedRowProps> = ({
  icon,
  iconColor,
  iconBg,
  title,
  titleExpanded = false,
  subtitle,
  value,
  valueColor,
  badge,
  rightElement,
  onPress,
  disabled = false,
  isLoading = false,
  destructive = false,
  showChevron,
  isLast = false,
  accessibilityLabel,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  const resolvedIconColor =
    iconColor ?? (destructive ? colors.colorErrorText : colors.accentPrimary);
  const resolvedIconBg =
    iconBg ?? (destructive ? colors.tintError10 : colors.tintAccent10);
  const shouldShowChevron =
    showChevron !== undefined ? showChevron : Boolean(onPress && !rightElement && !isLoading);

  const content = (
    <>
      <View style={[styles.rowInner, disabled && styles.rowDisabled]}>
        {icon ? (
          <View style={[styles.rowIconWrap, { backgroundColor: resolvedIconBg }]}>
            <Icon name={icon} size={18} color={resolvedIconColor} />
          </View>
        ) : null}

        <View style={styles.rowBody}>
          <Text
            style={[styles.rowTitle, destructive && styles.rowTitleDestructive]}
            numberOfLines={titleExpanded ? undefined : 2}
          >
            {title}
          </Text>
          {subtitle ? (
            <Text style={styles.rowSubtitle} numberOfLines={3}>
              {subtitle}
            </Text>
          ) : null}
        </View>

        <View style={styles.rowTrailing}>
          {isLoading ? (
            <ActivityIndicator size="small" color={colors.accentPrimary} />
          ) : (
            <>
              {value ? (
                <Text
                  style={[styles.rowValue, valueColor ? { color: valueColor } : null]}
                  numberOfLines={1}
                >
                  {value}
                </Text>
              ) : null}
              {badge !== undefined && badge !== 0 && badge !== '' ? (
                <View style={styles.rowBadge}>
                  <Text style={styles.rowBadgeText}>{String(badge)}</Text>
                </View>
              ) : null}
              {rightElement}
              {shouldShowChevron ? (
                <Icon name="forward" size={16} color={colors.textMuted} />
              ) : null}
            </>
          )}
        </View>
      </View>

      {!isLast ? (
        <View style={[styles.hairline, icon ? styles.hairlineIndented : styles.hairlineFlush]} />
      ) : null}
    </>
  );

  if (onPress) {
    return (
      <TouchableOpacity
        onPress={onPress}
        disabled={disabled || isLoading}
        activeOpacity={0.68}
        accessibilityRole="button"
        accessibilityLabel={accessibilityLabel || title}
      >
        {content}
      </TouchableOpacity>
    );
  }

  return <View accessibilityLabel={accessibilityLabel || title}>{content}</View>;
};

export interface QuickActionTileProps {
  icon: IconName;
  label: string;
  onPress?: () => void;
  variant?: 'default' | 'primary' | 'tinted' | 'danger';
  /** 'card' (default kotak membulat untuk grid 4-tile) | 'pill' (pil bulat penuh ramping untuk tombol aksi profil). */
  shape?: 'card' | 'pill';
  disabled?: boolean;
  isLoading?: boolean;
  badge?: number;
  compact?: boolean;
  style?: StyleProp<ViewStyle>;
  indicator?: boolean;
  accessibilityLabel?: string;
}

export const QuickActionTile: React.FC<QuickActionTileProps> = ({
  icon,
  label,
  onPress,
  variant = 'default',
  shape = 'card',
  disabled = false,
  isLoading = false,
  badge,
  compact = false,
  style,
  indicator = false,
  accessibilityLabel,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  const isPrimary = variant === 'primary';
  const isTinted = variant === 'tinted';
  const isDanger = variant === 'danger';
  const isPill = shape === 'pill';
  const iconColor = {
    default: colors.accentPrimary,
    primary: colors.textOnAccent,
    tinted: colors.colorInfoText,
    danger: colors.colorErrorText,
  }[variant];

  return (
    <TouchableOpacity
      style={[
        styles.tile,
        isPill ? styles.tilePill : compact ? styles.tileCompact : styles.tileRegular,
        isPrimary && styles.tilePrimary,
        isTinted && styles.tileTinted,
        isDanger && styles.tileDanger,
        style,
        disabled && styles.tileDisabled,
      ]}
      onPress={onPress}
      disabled={disabled || isLoading || !onPress}
      activeOpacity={0.72}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel || label}
      accessibilityState={{ disabled: disabled || !onPress, busy: isLoading }}
    >
      <View style={styles.tileIconBox}>
        {isLoading ? (
          <ActivityIndicator
            size="small"
            color={iconColor}
          />
        ) : (
          <Icon name={icon} size={isPill || compact ? 15 : 20} color={iconColor} />
        )}
        {badge !== undefined && badge > 0 ? (
          <View style={styles.tileBadge}>
            <Text style={styles.tileBadgeText}>{badge > 99 ? '99+' : String(badge)}</Text>
          </View>
        ) : indicator ? <View style={styles.tileIndicator} /> : null}
      </View>
      <Text
        style={[
          styles.tileLabel,
          (compact || isPill) && styles.tileLabelCompact,
          isPrimary && styles.tileLabelPrimary,
          isTinted && styles.tileLabelTinted,
          isDanger && styles.tileLabelDanger,
        ]}
        numberOfLines={compact && !isPill ? undefined : 1}
      >
        {label}
      </Text>
    </TouchableOpacity>
  );
};

export interface QuickActionBarProps {
  children: React.ReactNode;
  style?: StyleProp<ViewStyle>;
}

export const QuickActionBar: React.FC<QuickActionBarProps> = ({ children, style }) => {
  const styles = useThemedStyles(makeStyles);
  return <View style={[styles.tileRow, style]}>{children}</View>;
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
    sectionWrap: {
      paddingHorizontal: spacing.lg,
      marginTop: spacing.lg,
    },
    sectionHeader: {
      fontSize: 11.5,
      fontWeight: '700',
      letterSpacing: 0.7,
      textTransform: 'uppercase',
      color: colors.textMuted,
      marginLeft: spacing.sm,
      marginBottom: 8,
    },
    sectionCard: {
      backgroundColor: colors.bgSurface,
      borderRadius: 18,
      borderWidth: 1,
      borderColor: colors.cardBorderSoft,
      elevation: 0,
      overflow: 'hidden',
    },
    sectionFooter: {
      fontSize: 12,
      lineHeight: 17,
      color: colors.textMuted,
      marginLeft: spacing.sm,
      marginRight: spacing.sm,
      marginTop: 7,
    },
    rowInner: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      paddingVertical: 13,
      minHeight: 54,
      gap: 12,
    },
    rowDisabled: {
      opacity: 0.55,
    },
    rowIconWrap: {
      width: 34,
      height: 34,
      borderRadius: 10,
      alignItems: 'center',
      justifyContent: 'center',
    },
    rowBody: {
      flex: 1,
      minWidth: 0,
    },
    rowTitle: {
      fontSize: 15,
      fontWeight: '500',
      color: colors.textPrimary,
      lineHeight: 20,
    },
    rowTitleDestructive: {
      color: colors.colorErrorText,
      fontWeight: '600',
    },
    rowSubtitle: {
      fontSize: 12.5,
      color: colors.textSecondary,
      lineHeight: 17,
      marginTop: 2,
    },
    rowTrailing: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 6,
      flexShrink: 0,
      maxWidth: '46%',
    },
    rowValue: {
      fontSize: 13.5,
      fontWeight: '500',
      color: colors.textSecondary,
    },
    rowBadge: {
      minWidth: 22,
      height: 22,
      borderRadius: 11,
      paddingHorizontal: 7,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    rowBadgeText: {
      fontSize: 11.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    hairline: {
      height: StyleSheet.hairlineWidth,
      backgroundColor: colors.borderSubtle,
    },
    hairlineIndented: {
      marginLeft: 62,
    },
    hairlineFlush: {
      marginLeft: spacing.md,
    },
    tileRow: {
      flexDirection: 'row',
      paddingHorizontal: spacing.lg,
      gap: 8,
    },
    tile: {
      flex: 1,
      borderRadius: 16,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.cardBorderSoft,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: 6,
      gap: 5,
      elevation: 0,
    },
    tileRegular: { height: 62 },
    tileCompact: {
      flexDirection: 'row',
      minHeight: 42,
      minWidth: 80,
      paddingVertical: spacing.sm,
      borderRadius: radius.md,
      gap: spacing.xs,
    },
    tilePill: {
      flexDirection: 'row',
      minHeight: 40,
      paddingVertical: 8,
      paddingHorizontal: 10,
      borderRadius: radius.full,
      gap: 6,
    },
    tilePrimary: {
      backgroundColor: isDark ? colors.accentFill : '#147ae6',
      borderColor: isDark ? colors.accentFill : '#147ae6',
    },
    tileTinted: {
      backgroundColor: colors.tintAccent20,
      borderColor: colors.tintAccent30,
    },
    tileDanger: {
      backgroundColor: colors.tintError10,
      borderColor: colors.tintError20,
    },
    tileDisabled: {
      opacity: 0.45,
    },
    tileIconBox: {
      position: 'relative',
      alignItems: 'center',
      justifyContent: 'center',
    },
    tileBadge: {
      position: 'absolute',
      top: -6,
      right: -12,
      minWidth: 18,
      height: 18,
      borderRadius: 9,
      paddingHorizontal: 4,
      backgroundColor: colors.dangerFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    tileBadgeText: {
      fontSize: 10,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    tileIndicator: {
      position: 'absolute',
      width: 6,
      height: 6,
      borderRadius: radius.full,
      backgroundColor: colors.accentPrimary,
      top: -2,
      right: -3,
    },
    tileLabel: {
      fontSize: 12,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    tileLabelCompact: { flexShrink: 1, textAlign: 'center' },
    tileLabelPrimary: {
      color: colors.textOnAccent,
    },
    tileLabelTinted: {
      color: colors.colorInfoText,
    },
    tileLabelDanger: {
      color: colors.colorErrorText,
    },
  });
};
