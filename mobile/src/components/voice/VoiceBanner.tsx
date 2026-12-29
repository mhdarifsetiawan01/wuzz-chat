import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { ActiveVoiceInfo } from '../../api/voice';
import { useI18n } from '../../i18n';
import { ColorTokens, ResolvedScheme, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { Icon } from '../Icon';

export interface VoiceBannerProps {
  activeInfo: ActiveVoiceInfo;
  isJoined: boolean;
  onPressJoin: () => void;
}

export const VoiceBanner: React.FC<VoiceBannerProps> = ({ activeInfo, isJoined, onPressJoin }) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const { room, has_ticket } = activeInfo;

  if (room.status === 'ended') return null;

  const isPodcast = room.mode === 'podcast';
  const badgeColor = isPodcast ? '#7C3AED' : colors.accentFill;
  const badgeLabel = isPodcast ? t('voice.banner.podcast') : t('voice.banner.meeting');

  let ctaLabel = t('voice.banner.join');
  if (isJoined) {
    ctaLabel = t('voice.banner.return');
  } else if (room.is_paid && !has_ticket) {
    ctaLabel = `${t('voice.banner.ticket')} ${room.ticket_price_stars} ★`;
  }

  return (
    <View style={styles.container}>
      <View style={styles.leftRow}>
        <View style={styles.liveDot} />
        <View style={[styles.badge, { backgroundColor: badgeColor }]}>
          <Icon name={isPodcast ? 'mic' : 'headphones'} size={12} color="#FFFFFF" />
          <Text style={styles.badgeText}>{badgeLabel}</Text>
        </View>
        <View style={styles.textWrap}>
          <Text style={[styles.title, { color: colors.textPrimary }]} numberOfLines={1}>
            {room.title}
          </Text>
          <Text style={[styles.subtitle, { color: colors.textSecondary }]} numberOfLines={1}>
            {room.current_participants === 0 && room.plan_tier === 'pro' && !room.is_paid
              ? t('voice.banner.proOpen')
              : t('voice.banner.participants', {
                  count: String(room.current_participants),
                  max: String(room.max_participants),
                })}
          </Text>
        </View>
      </View>
      <TouchableOpacity
        style={[styles.ctaBtn, { backgroundColor: badgeColor }]}
        onPress={onPressJoin}
        activeOpacity={0.85}
      >
        <Text style={styles.ctaText}>{ctaLabel}</Text>
      </TouchableOpacity>
    </View>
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
    leftRow: {
      flex: 1,
      flexDirection: 'row',
      alignItems: 'center',
      gap: 7,
      minWidth: 0,
    },
    liveDot: {
      width: 7,
      height: 7,
      borderRadius: 3.5,
      backgroundColor: colors.colorOnline,
      flexShrink: 0,
    },
    badge: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
      paddingHorizontal: 8,
      paddingVertical: 4,
      borderRadius: radius.sm,
    },
    badgeText: {
      color: '#FFFFFF',
      fontSize: 10,
      fontWeight: '800',
      letterSpacing: 0.4,
    },
    textWrap: {
      flex: 1,
      minWidth: 0,
    },
    title: {
      fontSize: 13,
      fontWeight: '700',
    },
    subtitle: {
      fontSize: 11,
      marginTop: 1,
    },
    ctaBtn: {
      paddingHorizontal: spacing.md,
      paddingVertical: 7,
      borderRadius: 999,
    },
    ctaText: {
      color: '#FFFFFF',
      fontSize: 12,
      fontWeight: '700',
    },
  });
};
