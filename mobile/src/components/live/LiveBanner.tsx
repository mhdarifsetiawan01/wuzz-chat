/**
 * Sticky pill banner Live Streaming di bawah header ChatScreen grup induk.
 * Mematuhi standar kontras WCAG 2.1 AA, 0 emoji mentah, 100% token useTheme().
 */

import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { ActiveLiveInfo } from '../../api/live';
import { ColorTokens, ResolvedScheme, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { useI18n } from '../../i18n';
import { Icon } from '../Icon';

export interface LiveBannerProps {
  activeInfo: ActiveLiveInfo;
  onPressJoin: () => void;
  onPressResume?: () => void;
}

export const LiveBanner: React.FC<LiveBannerProps> = ({
  activeInfo,
  onPressJoin,
  onPressResume,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const { session, has_ticket, can_manage } = activeInfo;

  if (session.status === 'ended') {
    return null;
  }

  // Sesi paused hanya ditampilkan untuk Host/Creator agar bisa lanjutkan dengan 1 ketuk
  if (session.status === 'paused') {
    if (!can_manage) return null;
    return (
      <View style={[styles.container, styles.pausedContainer]}>
        <View style={styles.leftRow}>
          <View style={[styles.badge, styles.pausedBadge]}>
            <Icon name="pause" size={12} color={colors.textPrimary} />
            <Text style={styles.pausedBadgeText}>{t('live.banner.paused')}</Text>
          </View>
          <View style={styles.textWrap}>
            <Text style={styles.title} numberOfLines={1}>
              {session.title}
            </Text>
            <Text style={styles.subtitle} numberOfLines={1}>
              {t('live.banner.pausedSub')}
            </Text>
          </View>
        </View>
        <TouchableOpacity
          style={styles.resumeBtn}
          onPress={onPressResume || onPressJoin}
          activeOpacity={0.85}
          accessibilityRole="button"
          accessibilityLabel={t('live.banner.resumeA11y')}
        >
          <Text style={styles.resumeBtnText}>{t('live.banner.resume')}</Text>
        </TouchableOpacity>
      </View>
    );
  }

  return (
    <TouchableOpacity
      style={styles.container}
      onPress={onPressJoin}
      activeOpacity={0.9}
      accessibilityRole="button"
      accessibilityLabel={t('live.banner.joinA11y', { title: session.title })}
    >
      <View style={styles.leftRow}>
        <View style={[styles.badge, styles.liveBadge]}>
          <View style={styles.liveDot} />
          <Text style={styles.liveBadgeText}>{t('live.banner.live')}</Text>
        </View>
        <View style={styles.textWrap}>
          <Text style={styles.title} numberOfLines={1}>
            {session.title}
          </Text>
          <View style={styles.metaRow}>
            <Icon name="users" size={12} color={colors.textSecondary} />
            <Text style={styles.subtitle}>
              {t('live.banner.viewers', { count: session.current_viewers })}
              {session.is_paid && !has_ticket ? ` · ${session.ticket_price_stars} Star` : ''}
            </Text>
          </View>
        </View>
      </View>
      <View style={styles.joinPill}>
        <Text style={styles.joinPillText}>
          {session.is_paid && !has_ticket ? t('live.banner.ticket') : t('live.banner.join')}
        </Text>
      </View>
    </TouchableOpacity>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
    container: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      marginHorizontal: 10,
      marginTop: 6,
      marginBottom: 2,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm,
      borderRadius: 16,
      backgroundColor: colors.glassSurfaceStrong,
      borderWidth: 1,
      borderColor: colors.glassBorder,
      gap: spacing.sm,
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 2 },
      shadowOpacity: isDark ? 0.24 : 0.06,
      shadowRadius: 8,
      elevation: 2,
    },
    pausedContainer: {
      backgroundColor: colors.bentoAmberBg,
      borderColor: colors.bentoAmberBorder,
    },
    leftRow: {
      flex: 1,
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
      minWidth: 0,
    },
    badge: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.sm,
      paddingVertical: 4,
      borderRadius: radius.full,
      gap: 4,
    },
    liveBadge: {
      backgroundColor: colors.dangerFill,
    },
    liveDot: {
      width: 6,
      height: 6,
      borderRadius: 3,
      backgroundColor: colors.textOnAccent,
    },
    liveBadgeText: {
      fontSize: 11,
      fontWeight: '700',
      color: colors.textOnAccent,
      letterSpacing: 0.4,
    },
    pausedBadge: {
      backgroundColor: colors.bgElevated,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: colors.borderDefault,
    },
    pausedBadgeText: {
      fontSize: 11,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    textWrap: {
      flex: 1,
      minWidth: 0,
    },
    title: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.textPrimary,
    },
    metaRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
      marginTop: 2,
    },
    subtitle: {
      fontSize: 12,
      color: colors.textSecondary,
    },
    joinPill: {
      backgroundColor: colors.accentFill,
      paddingHorizontal: spacing.md,
      paddingVertical: 6,
      borderRadius: radius.full,
    },
    joinPillText: {
      fontSize: 13,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    resumeBtn: {
      backgroundColor: colors.accentFill,
      paddingHorizontal: spacing.md,
      paddingVertical: 6,
      borderRadius: radius.full,
    },
    resumeBtnText: {
      fontSize: 12,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
};
