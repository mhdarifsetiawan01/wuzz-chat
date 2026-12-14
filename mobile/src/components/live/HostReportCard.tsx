/**
 * HostReportCard — Kartu rincian performa & kontribusi Star per Admin/Host
 * pada LiveManagementScreen (DEC-LIVE-03, gaya Telegram Modern).
 */

import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { LiveHostBreakdownItem } from '../../api/live';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { formatLiveDuration } from '../../utils/liveSession';
import { Icon } from '../Icon';

export interface HostReportCardProps {
  item: LiveHostBreakdownItem;
  isCurrentUser?: boolean;
}

export const HostReportCard: React.FC<HostReportCardProps> = ({ item, isCurrentUser }) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const displayName = item.host_display_name || item.host_username || item.host_user_id;

  return (
    <View style={styles.card}>
      <View style={styles.header}>
        <View style={styles.iconWrap}>
          <Icon name={isCurrentUser ? 'crown' : 'user'} size={18} color={colors.accentPrimary} />
        </View>
        <View style={styles.headerInfo}>
          <Text style={styles.name} numberOfLines={1}>
            {displayName}
            {isCurrentUser ? ' (Anda)' : ''}
          </Text>
          {item.host_username ? (
            <Text style={styles.handle}>@{item.host_username}</Text>
          ) : null}
        </View>
        <View style={styles.totalPill}>
          <Icon name="star" size={14} color={colors.accentPrimary} />
          <Text style={styles.totalText}>{item.total_stars}</Text>
        </View>
      </View>

      <View style={styles.metricsGrid}>
        <View style={styles.metricCell}>
          <Text style={styles.metricValue}>{item.session_count}</Text>
          <Text style={styles.metricLabel}>Total Sesi</Text>
        </View>
        <View style={styles.metricCell}>
          <Text style={styles.metricValue}>{formatLiveDuration(item.total_duration_seconds)}</Text>
          <Text style={styles.metricLabel}>Durasi Aktif</Text>
        </View>
        <View style={styles.metricCell}>
          <Text style={styles.metricValue}>{item.peak_viewers}</Text>
          <Text style={styles.metricLabel}>Puncak Penonton</Text>
        </View>
      </View>

      <View style={styles.footerRow}>
        <Text style={styles.footerText}>
          Tiket: {item.total_tickets_sold} ({item.total_ticket_stars} Star)
        </Text>
        <Text style={styles.footerText}>Gift: {item.total_gift_stars} Star</Text>
      </View>
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    card: {
      backgroundColor: colors.bgSurface,
      borderRadius: radius.lg,
      padding: spacing.md,
      gap: spacing.sm,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: colors.borderDefault,
    },
    header: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
    },
    iconWrap: {
      width: 36,
      height: 36,
      borderRadius: 10,
      backgroundColor: colors.tintAccent10,
      alignItems: 'center',
      justifyContent: 'center',
    },
    headerInfo: {
      flex: 1,
      minWidth: 0,
    },
    name: {
      fontSize: 15,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    handle: {
      fontSize: 12,
      color: colors.textSecondary,
    },
    totalPill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
      backgroundColor: colors.tintAccent10,
      paddingHorizontal: spacing.sm + 2,
      paddingVertical: 5,
      borderRadius: radius.full,
    },
    totalText: {
      fontSize: 13.5,
      fontWeight: '800',
      color: colors.accentPrimary,
    },
    metricsGrid: {
      flexDirection: 'row',
      backgroundColor: colors.bgBase,
      borderRadius: radius.md,
      paddingVertical: spacing.sm,
    },
    metricCell: {
      flex: 1,
      alignItems: 'center',
      gap: 2,
    },
    metricValue: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    metricLabel: {
      fontSize: 11,
      color: colors.textSecondary,
    },
    footerRow: {
      flexDirection: 'row',
      justifyContent: 'space-between',
      paddingTop: spacing.xs,
      borderTopWidth: StyleSheet.hairlineWidth,
      borderTopColor: colors.borderDefault,
    },
    footerText: {
      fontSize: 12.5,
      fontWeight: '600',
      color: colors.textSecondary,
    },
  });
