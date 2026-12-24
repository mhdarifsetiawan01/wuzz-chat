/**
 * WuzzChat Mobile UI - AboutWuzzChatModal
 * Dialog informasi profil, visi, dan filosofi platform WuzzChat.
 */

import React from 'react';
import { Image, StyleSheet, Text, View } from 'react-native';
import { BottomSheetModal } from './BottomSheetModal';
import { Button } from './Button';
import { radius, spacing, useTheme, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { useI18n } from '../i18n';
import { IconText } from './IconText';
import { getAppVersionInfo } from '../utils/appVersion';

interface AboutWuzzChatModalProps {
  visible: boolean;
  onClose: () => void;
}

export const AboutWuzzChatModal: React.FC<AboutWuzzChatModalProps> = ({
  visible,
  onClose,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const appVersion = getAppVersionInfo();

  return (
    <BottomSheetModal visible={visible} onClose={onClose} title={t('settings.about')}>
      <View style={styles.container}>
        {/* App Logo & Title */}
        <View style={styles.headerBlock}>
          <View style={styles.logoBadge}>
            <Image source={require('../../assets/icon.png')} style={styles.logoImage} />
          </View>
          <Text style={styles.appName}>
            <Text style={{ color: colors.accentPrimary }}>Wuzz</Text>
            <Text style={{ color: colors.monoAmber }}>Chat</Text>
          </Text>
          <Text style={styles.tagline}>
            {t('settings.aboutModal.tagline')}
          </Text>
        </View>

        {/* Mission Statement Box */}
        <View style={styles.missionCard}>
          <IconText style={styles.missionIcon}>💡</IconText>
          <Text style={styles.missionText}>
            {t('settings.aboutModal.mission')}
          </Text>
        </View>

        {/* Core Pillars */}
        <View style={styles.pillarsContainer}>
          <View style={styles.pillarItem}>
            <IconText style={styles.pillarIcon}>🛡️</IconText>
            <View style={styles.pillarContent}>
              <Text style={styles.pillarTitle}>{t('settings.aboutModal.e2eeTitle')}</Text>
              <Text style={styles.pillarDesc}>
                {t('settings.aboutModal.e2eeDesc')}
              </Text>
            </View>
          </View>

          <View style={styles.pillarItem}>
            <Text style={styles.pillarIcon}>🧠</Text>
            <View style={styles.pillarContent}>
              <Text style={styles.pillarTitle}>{t('settings.aboutModal.memoryTitle')}</Text>
              <Text style={styles.pillarDesc}>
                {t('settings.aboutModal.memoryDesc')}
              </Text>
            </View>
          </View>

          <View style={styles.pillarItem}>
            <IconText style={styles.pillarIcon}>⚡</IconText>
            <View style={styles.pillarContent}>
              <Text style={styles.pillarTitle}>{t('settings.aboutModal.fastTitle')}</Text>
              <Text style={styles.pillarDesc}>
                {t('settings.aboutModal.fastDesc')}
              </Text>
            </View>
          </View>
        </View>

        {/* Version & Build */}
        <View style={styles.versionRow}>
          <Text style={styles.versionText}>
            {t('settings.aboutModal.versionLine', { version: appVersion.version, build: appVersion.buildNumber })}
          </Text>
        </View>

        {/* Action Button */}
        <Button
          title={t('common.close')}
          variant="primary"
          onPress={onClose}
          style={styles.closeBtn}
        />
      </View>
    </BottomSheetModal>
  );
};

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  container: {
    paddingHorizontal: spacing.sm,
    paddingTop: spacing.xs,
  },
  headerBlock: {
    alignItems: 'center',
    marginBottom: spacing.md,
  },
  logoBadge: {
    width: 56,
    height: 56,
    borderRadius: 20,
    overflow: 'hidden',
    marginBottom: spacing.xs,
  },
  logoImage: {
    width: '100%',
    height: '100%',
  },
  appName: {
    ...typography.h2,
    fontWeight: '700',
    letterSpacing: -0.5,
  },
  tagline: {
    ...typography.captionBold,
    color: colors.textSecondary,
    marginTop: 2,
  },
  missionCard: {
    backgroundColor: colors.tintAccent10,
    borderWidth: 1,
    borderColor: `${colors.accentPrimary}30`,
    borderRadius: radius.md,
    padding: spacing.md,
    marginBottom: spacing.md,
    flexDirection: 'row',
    gap: spacing.sm,
    alignItems: 'flex-start',
  },
  missionIcon: {
    fontSize: 18,
    marginTop: 1,
  },
  missionText: {
    ...typography.bodySecondary,
    color: colors.textPrimary,
    flex: 1,
    lineHeight: 20,
    fontWeight: '500',
  },
  pillarsContainer: {
    gap: spacing.sm,
    marginBottom: spacing.md,
  },
  pillarItem: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    paddingVertical: spacing.xs,
  },
  pillarIcon: {
    fontSize: 18,
    marginTop: 1,
  },
  pillarContent: {
    flex: 1,
  },
  pillarTitle: {
    ...typography.captionBold,
    color: colors.textPrimary,
  },
  pillarDesc: {
    ...typography.caption,
    color: colors.textSecondary,
    marginTop: 1,
    lineHeight: 16,
  },
  versionRow: {
    alignItems: 'center',
    marginBottom: spacing.md,
    paddingTop: spacing.xs,
    borderTopWidth: 1,
    borderTopColor: colors.borderSubtle,
  },
  versionText: {
    ...typography.caption,
    color: colors.textMuted,
    fontSize: 11,
  },
  closeBtn: {
    marginTop: spacing.xs,
  },
});
};
