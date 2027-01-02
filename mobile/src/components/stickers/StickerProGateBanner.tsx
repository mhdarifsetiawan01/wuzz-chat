import React, { useEffect } from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useI18n } from '../../i18n';
import { useThemedStyles, type ColorTokens } from '../../theme';
import { spacing } from '../../theme/spacing';

export interface StickerProGateBannerProps {
  visible: boolean;
  packName?: string | null;
  onUpgradePro: () => void;
  onDismiss: () => void;
}

export const StickerProGateBanner: React.FC<StickerProGateBannerProps> = ({
  visible,
  packName,
  onUpgradePro,
  onDismiss,
}) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();

  useEffect(() => {
    if (!visible) return;
    const timer = setTimeout(() => {
      onDismiss();
    }, 5000);
    return () => clearTimeout(timer);
  }, [visible, packName, onDismiss]);

  if (!visible) return null;

  return (
    <View style={styles.wrapper} pointerEvents="box-none">
      <View style={styles.card}>
        <TouchableOpacity
          activeOpacity={0.85}
          style={styles.infoRow}
          onPress={onDismiss}
          accessibilityRole="button"
        >
          <View style={styles.starCircle}>
            <Text style={styles.starIcon}>★</Text>
          </View>
          <View style={styles.textCol}>
            <Text style={styles.title} numberOfLines={1}>
              {t('stickers.proGateTitle')}
            </Text>
            <Text style={styles.subtitle} numberOfLines={2}>
              {packName
                ? `${packName} · ${t('stickers.proGateSubtitle')}`
                : t('stickers.proGateSubtitle')}
            </Text>
          </View>
        </TouchableOpacity>

        <TouchableOpacity
          activeOpacity={0.85}
          style={styles.upgradeBtn}
          onPress={onUpgradePro}
          accessibilityRole="button"
        >
          <Text style={styles.upgradeBtnText}>{t('stickers.upgradePro')}</Text>
        </TouchableOpacity>
      </View>
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    wrapper: {
      paddingHorizontal: spacing.md,
      paddingBottom: spacing.xs,
    },
    card: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
      backgroundColor: colors.bgElevated,
      borderWidth: 1,
      borderColor: colors.bentoVioletBorder,
      borderRadius: 16,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.sm + 2,
      shadowColor: '#000',
      shadowOpacity: 0.22,
      shadowRadius: 10,
      shadowOffset: { width: 0, height: 4 },
      elevation: 6,
    },
    infoRow: {
      flex: 1,
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
    },
    starCircle: {
      width: 34,
      height: 34,
      borderRadius: 17,
      backgroundColor: 'rgba(245, 158, 11, 0.16)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    starIcon: {
      fontSize: 18,
      color: '#f59e0b',
    },
    textCol: {
      flex: 1,
    },
    title: {
      fontSize: 13,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    subtitle: {
      fontSize: 11.5,
      color: colors.textSecondary,
      marginTop: 1,
    },
    upgradeBtn: {
      backgroundColor: colors.accentPrimary,
      borderRadius: 10,
      paddingHorizontal: spacing.md,
      paddingVertical: spacing.xs + 3,
      flexShrink: 0,
    },
    upgradeBtnText: {
      fontSize: 12.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
