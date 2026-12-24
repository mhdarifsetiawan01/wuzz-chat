/**
 * WuzzChat Mobile - SystemMessageRow
 * Pesan sistem di linimasa (mis. "Bob bergabung ke grup.") serta kartu rekap Live Streaming.
 */

import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { ColorTokens, radius, useTheme, useThemedStyles } from '../theme';
import { localizeGroupSystemMessage, localizeLiveRecapDetails, useI18n } from '../i18n';
import { spacing } from '../theme/spacing';
import { parseLiveRecapCard } from '../utils/liveSession';
import { Icon } from './Icon';

interface SystemMessageRowProps {
  text: string;
}

export const SystemMessageRow: React.FC<SystemMessageRowProps> = React.memo(({ text }) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const recap = parseLiveRecapCard(text);

  if (recap) {
    const { durationText, peakViewersText } = localizeLiveRecapDetails(recap, language);
    return (
      <View style={styles.row}>
        <View style={styles.recapCard}>
          <View style={styles.recapHeader}>
            <View style={styles.recapIconWrap}>
              <Icon name="video" size={16} color={colors.accentPrimary} />
            </View>
            <View style={styles.recapTitleWrap}>
              <Text style={styles.recapEyebrow}>{t('chat.system.liveRecapEyebrow')}</Text>
              <Text style={styles.recapTitle} numberOfLines={2}>
                {recap.title}
              </Text>
            </View>
          </View>
          <View style={styles.recapMetaRow}>
            <Text style={styles.recapMeta}>{durationText}</Text>
            <Text style={styles.recapDot}>·</Text>
            <Text style={styles.recapMeta}>{peakViewersText}</Text>
            {recap.starsText ? (
              <>
                <Text style={styles.recapDot}>·</Text>
                <Text style={styles.recapStars}>{recap.starsText}</Text>
              </>
            ) : null}
          </View>
        </View>
      </View>
    );
  }

  return (
    <View style={styles.row}>
      <View style={styles.pill}>
        <Text style={styles.text}>{localizeGroupSystemMessage(text, language)}</Text>
      </View>
    </View>
  );
});

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  row: {
    alignItems: 'center',
    marginVertical: spacing.xs,
    paddingHorizontal: spacing.xxl,
  },
  // Putih + textSecondary: 4,76:1, sama dengan pil tanggal
  pill: {
    backgroundColor: colors.bgSurface,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    borderRadius: 12,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.xs + 2,
    maxWidth: '100%',
  },
  text: {
    fontSize: 12,
    lineHeight: 17,
    color: colors.textSecondary,
    textAlign: 'center',
  },
  recapCard: {
    width: '100%',
    maxWidth: 320,
    backgroundColor: colors.bgSurface,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    borderRadius: radius.lg,
    padding: spacing.md,
    gap: spacing.sm,
  },
  recapHeader: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  recapIconWrap: {
    width: 34,
    height: 34,
    borderRadius: 10,
    backgroundColor: colors.tintAccent10,
    alignItems: 'center',
    justifyContent: 'center',
  },
  recapTitleWrap: {
    flex: 1,
    minWidth: 0,
  },
  recapEyebrow: {
    fontSize: 10,
    fontWeight: '700',
    letterSpacing: 0.6,
    color: colors.accentPrimary,
  },
  recapTitle: {
    fontSize: 14,
    fontWeight: '700',
    color: colors.textPrimary,
    marginTop: 1,
  },
  recapMetaRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: 6,
    paddingTop: spacing.xs,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.borderDefault,
  },
  recapMeta: {
    fontSize: 12,
    color: colors.textSecondary,
  },
  recapDot: {
    fontSize: 12,
    color: colors.textMuted,
  },
  recapStars: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.accentPrimary,
  },
});
