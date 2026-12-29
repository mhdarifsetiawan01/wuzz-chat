/**
 * WuzzChat Mobile - DateSeparator
 * Pil tanggal di tengah linimasa ("Hari ini", "Kemarin", nama hari, atau tanggal).
 */

import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useThemedStyles, ColorTokens, ResolvedScheme } from '../theme';
import { spacing } from '../theme/spacing';
import { useI18n } from '../i18n';
import { formatDayLabel } from '../utils/dayLabel';

interface DateSeparatorProps {
  timestamp: string | number;
}

export const DateSeparator: React.FC<DateSeparatorProps> = React.memo(({ timestamp }) => {
  const styles = useThemedStyles(makeStyles);
  const { language } = useI18n();
  const label = formatDayLabel(timestamp, new Date(), language);
  if (!label) return null;
  return (
    <View style={styles.row} accessibilityRole="header">
      <View style={styles.pill}>
        <Text style={styles.text}>{label}</Text>
      </View>
    </View>
  );
});

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) =>
  StyleSheet.create({
    row: {
      alignItems: 'center',
      marginTop: spacing.md,
      marginBottom: spacing.sm,
    },
    // Cool-slate translucent pill agar memutus dominasi putih di Mode Terang & elegan di Mode Gelap
    pill: {
      backgroundColor: scheme === 'dark' ? 'rgba(30, 41, 59, 0.84)' : 'rgba(15, 35, 66, 0.09)',
      borderWidth: 1,
      borderColor: scheme === 'dark' ? 'rgba(148, 163, 184, 0.16)' : 'rgba(15, 35, 66, 0.08)',
      borderRadius: 999,
      paddingHorizontal: spacing.md,
      paddingVertical: 5,
      elevation: 0,
    },
    text: {
      fontSize: 12,
      fontWeight: '600',
      color: scheme === 'dark' ? '#cbd5e1' : '#334155',
    },
  });
