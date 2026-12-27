import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { ActiveVoiceInfo } from '../../api/voice';
import { useI18n } from '../../i18n';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { VoiceCardMetadata } from '../../utils/voiceSession';
import { Icon } from '../Icon';

export interface VoiceCardBubbleProps {
  card: VoiceCardMetadata;
  activeVoiceInfo: ActiveVoiceInfo | null;
  isJoinedToThisRoom: boolean;
  onPressJoin: (card: VoiceCardMetadata) => void;
}

export const VoiceCardBubble: React.FC<VoiceCardBubbleProps> = ({
  card,
  activeVoiceInfo,
  isJoinedToThisRoom,
  onPressJoin,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);

  const isLive =
    card.st === 'active' &&
    activeVoiceInfo !== null &&
    activeVoiceInfo.room.id === card.rid &&
    activeVoiceInfo.room.status === 'active';

  const isPodcast = card.m === 'podcast';
  const accent = isPodcast ? '#7C3AED' : '#30AFFF';

  if (!isLive) {
    const dur = card.d ?? activeVoiceInfo?.room.base_duration_minutes ?? 0;
    const pk = card.pk ?? 1;
    return (
      <View style={[styles.card, styles.endedCard]}>
        <View style={styles.headerRow}>
          <Icon name={isPodcast ? 'mic' : 'headphones'} size={16} color={colors.textSecondary} />
          <Text style={[styles.endedBadge, { color: colors.textSecondary }]}>
            {t('voice.card.ended')}
          </Text>
        </View>
        {card.title ? (
          <Text style={[styles.title, { color: colors.textPrimary }]} numberOfLines={2}>
            {card.title}
          </Text>
        ) : null}
        <Text style={[styles.meta, { color: colors.textSecondary }]}>
          {t('voice.card.summary', { duration: String(dur), peak: String(pk) })}
        </Text>
      </View>
    );
  }

  const hasTicket = activeVoiceInfo.has_ticket;
  let ctaText = t('voice.card.join');
  if (isJoinedToThisRoom) {
    ctaText = t('voice.card.return');
  } else if (card.p > 0 && !hasTicket) {
    ctaText = t('voice.card.buyTicket', { price: String(card.p) });
  }

  return (
    <View style={[styles.card, { borderColor: accent }]}>
      <View style={styles.headerRow}>
        <View style={[styles.livePill, { backgroundColor: accent }]}>
          <Icon name={isPodcast ? 'mic' : 'headphones'} size={12} color="#FFFFFF" />
          <Text style={styles.livePillText}>
            {isPodcast ? t('voice.card.activePodcast') : t('voice.card.activeMeeting')}
          </Text>
        </View>
        <Text style={[styles.pricePill, { color: colors.textSecondary }]}>
          {card.p > 0 ? `${card.p} ★` : t('voice.card.free')}
        </Text>
      </View>

      {card.title ? (
        <Text style={[styles.title, { color: colors.textPrimary }]} numberOfLines={2}>
          {card.title}
        </Text>
      ) : null}

      <Text style={[styles.meta, { color: colors.textSecondary }]}>
        {card.h ? `${card.h} · ` : ''}
        {t('voice.banner.participants', {
          count: String(activeVoiceInfo.room.current_participants),
          max: String(activeVoiceInfo.room.max_participants),
        })}
      </Text>

      <TouchableOpacity
        style={[styles.ctaBtn, { backgroundColor: accent }]}
        activeOpacity={0.85}
        onPress={() => onPressJoin(card)}
      >
        <Text style={styles.ctaText}>{ctaText}</Text>
      </TouchableOpacity>
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    card: {
      width: 248,
      borderRadius: radius.lg,
      padding: spacing.md,
      backgroundColor: colors.bgSurface,
      borderWidth: 1.5,
      gap: 6,
    },
    endedCard: {
      borderColor: colors.borderSubtle,
      opacity: 0.86,
    },
    headerRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      gap: 6,
    },
    livePill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
      paddingHorizontal: 8,
      paddingVertical: 3,
      borderRadius: radius.sm,
    },
    livePillText: {
      color: '#FFFFFF',
      fontSize: 10,
      fontWeight: '800',
    },
    endedBadge: {
      fontSize: 11,
      fontWeight: '700',
    },
    pricePill: {
      fontSize: 11,
      fontWeight: '700',
    },
    title: {
      fontSize: 14,
      fontWeight: '700',
    },
    meta: {
      fontSize: 12,
    },
    ctaBtn: {
      marginTop: 4,
      paddingVertical: 9,
      borderRadius: radius.md,
      alignItems: 'center',
    },
    ctaText: {
      color: '#FFFFFF',
      fontSize: 13,
      fontWeight: '700',
    },
  });
