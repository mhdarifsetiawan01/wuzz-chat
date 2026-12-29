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
    // Frosted glass pill dengan teks textSecondary (>= 4.5:1 di Light & Dark)
    pill: {
      backgroundColor: colors.glassPillBg,
      borderWidth: 1,
      borderColor: colors.glassBorder,
      borderRadius: 999,
      paddingHorizontal: spacing.md,
      paddingVertical: 5,
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 2 },
      shadowOpacity: scheme === 'dark' ? 0.22 : 0.07,
      shadowRadius: 6,
      elevation: 1,
    },
    text: {
      fontSize: 12,
      fontWeight: '600',
      color: colors.textSecondary,
    },
  });
