import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { Image } from 'expo-image';
import { useTheme, useThemedStyles, type ColorTokens } from '../../theme';

export interface StickerMessageContentProps {
  imageUrl: string;
  isSelf: boolean;
  timestampText: string;
  receiptStatus?: 'sending' | 'sent' | 'delivered' | 'read' | 'failed';
  onRetryFailed?: () => void;
}

export const StickerMessageContent: React.FC<StickerMessageContentProps> = ({
  imageUrl,
  isSelf,
  timestampText,
  receiptStatus,
  onRetryFailed,
}) => {
  const { isDark } = useTheme();
  const styles = useThemedStyles(makeStyles);

  const checkSymbol =
    receiptStatus === 'sending'
      ? '🕒'
      : receiptStatus === 'sent'
        ? '✓'
        : receiptStatus === 'delivered' || receiptStatus === 'read'
          ? '✓✓'
          : '';

  return (
    <View style={styles.container}>
      <Image
        source={{ uri: imageUrl }}
        style={styles.stickerImage}
        contentFit="contain"
        cachePolicy="disk"
        transition={120}
      />

      {receiptStatus === 'failed' && onRetryFailed ? (
        <TouchableOpacity
          activeOpacity={0.8}
          style={styles.failedPill}
          onPress={onRetryFailed}
        >
          <Text style={styles.failedText}>! Ketuk ulang</Text>
        </TouchableOpacity>
      ) : (
        <View style={[styles.timePill, isDark ? styles.timePillDark : styles.timePillLight]}>
          <Text style={[styles.timeText, isDark ? styles.timeTextDark : styles.timeTextLight]}>
            {timestampText}
          </Text>
          {isSelf && checkSymbol ? (
            <Text
              style={[
                styles.checkText,
                receiptStatus === 'read'
                  ? styles.checkRead
                  : isDark
                    ? styles.timeTextDark
                    : styles.timeTextLight,
              ]}
            >
              {checkSymbol}
            </Text>
          ) : null}
        </View>
      )}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: {
      width: 152,
      height: 152,
      position: 'relative',
      alignItems: 'center',
      justifyContent: 'center',
    },
    stickerImage: {
      width: 152,
      height: 152,
    },
    timePill: {
      position: 'absolute',
      right: 2,
      bottom: 2,
      flexDirection: 'row',
      alignItems: 'center',
      gap: 3,
      paddingHorizontal: 7,
      paddingVertical: 2.5,
      borderRadius: 999,
    },
    timePillDark: {
      backgroundColor: 'rgba(15, 23, 42, 0.58)',
    },
    timePillLight: {
      backgroundColor: 'rgba(255, 255, 255, 0.88)',
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: colors.borderSubtle,
    },
    timeText: {
      fontSize: 10.5,
      fontWeight: '600',
    },
    timeTextDark: {
      color: '#f8fafc',
    },
    timeTextLight: {
      color: '#334155',
    },
    checkText: {
      fontSize: 10.5,
      fontWeight: '700',
    },
    checkRead: {
      color: '#30AFFF',
    },
    failedPill: {
      position: 'absolute',
      right: 2,
      bottom: 2,
      backgroundColor: 'rgba(220, 38, 38, 0.92)',
      paddingHorizontal: 8,
      paddingVertical: 3,
      borderRadius: 999,
    },
    failedText: {
      fontSize: 10.5,
      fontWeight: '700',
      color: '#ffffff',
    },
  });
