/**
 * Tampilan murni layar "akun dibekukan, hubungkan Google" (tanpa konteks/hook) supaya bisa dipratinjau secara visual.
 * Perilaku (menautkan, keluar, hapus akun) disuntikkan lewat props oleh GoogleLinkRequiredScreen.
 */

import React from 'react';
import { ScrollView, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { radius, spacing, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { useI18n } from '../i18n';
import { Button } from './Button';
import { GoogleSignInButton } from './google/GoogleSignInButton';

export interface GoogleLinkRequiredViewProps {
  username?: string;
  isLinking: boolean;
  isLoggingOut: boolean;
  onLink: () => void;
  onLogout: () => void;
  onDelete: () => void;
}

export const GoogleLinkRequiredView: React.FC<GoogleLinkRequiredViewProps> = ({
  username,
  isLinking,
  isLoggingOut,
  onLink,
  onLogout,
  onDelete,
}) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  return (
    <ScrollView contentContainerStyle={styles.scrollContent}>
      <View style={styles.card}>
        <Text style={styles.title}>{t('auth.googleLink.requiredTitle')}</Text>
        <Text style={styles.body}>
          {t('auth.googleLink.requiredBody', { usernamePart: username ? ` @${username}` : '' })}
        </Text>
        <Text style={styles.body}>
          {t('auth.googleLink.requiredSafe')}
        </Text>

        <GoogleSignInButton title={t('auth.googleLink.connectButton')} isLoading={isLinking} onPress={onLink} style={styles.button} />
        <Button title={t('auth.googleLink.logout')} variant="ghost" disabled={isLinking || isLoggingOut} onPress={onLogout} style={styles.button} />

        <TouchableOpacity onPress={onDelete} activeOpacity={0.7} style={styles.deleteLink} disabled={isLinking}>
          <Text style={styles.deleteLinkText}>{t('auth.googleLink.deleteAccount')}</Text>
        </TouchableOpacity>
      </View>
    </ScrollView>
  );
};

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  scrollContent: {
    flexGrow: 1,
    justifyContent: 'center',
    paddingHorizontal: spacing.xl,
    paddingVertical: spacing.xxl,
  },
  card: {
    backgroundColor: colors.bgSurface,
    borderRadius: radius.xl,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    padding: spacing.xxl,
  },
  title: { ...typography.h2, color: colors.textPrimary, marginBottom: spacing.md },
  body: { ...typography.bodySecondary, color: colors.textSecondary, marginBottom: spacing.md },
  button: { marginTop: spacing.sm },
  deleteLink: { alignSelf: 'center', marginTop: spacing.xl, padding: spacing.sm },
  deleteLinkText: { ...typography.captionBold, color: colors.colorError },
});
};
