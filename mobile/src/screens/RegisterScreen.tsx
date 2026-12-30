/**
 * WuzzChat Mobile UI - RegisterScreen
 * Clean WhatsApp-Grade Dark Mode Registration Screen.
 */

import React, { useState } from 'react';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import {
  KeyboardAvoidingView,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { Button, Input } from '../components';
import { AgeConsentCheckbox } from '../components/AgeConsentCheckbox';
import { useAuth } from '../context';
import { useI18n } from '../i18n';
import { radius, spacing, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { MIN_AGE_YEARS, validateAgeConfirmed } from '../utils/ageGate';

interface RegisterScreenProps {
  onNavigateToLogin: () => void;
}

export const RegisterScreen: React.FC<RegisterScreenProps> = ({ onNavigateToLogin }) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  const { register } = useAuth();
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [ageConfirmed, setAgeConfirmed] = useState(false);

  const [isLoading, setIsLoading] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  const handleRegister = async () => {
    const cleanUsername = username.trim().toLowerCase();
    const cleanDisplayName = displayName.trim();

    if (!cleanUsername) {
      setErrorMessage(t('auth.register.errorUsernameRequired'));
      return;
    }
    if (cleanUsername.length < 3) {
      setErrorMessage(t('auth.register.errorUsernameMin'));
      return;
    }
    if (!password) {
      setErrorMessage(t('auth.register.errorPasswordRequired'));
      return;
    }
    if (password.length < 6) {
      setErrorMessage(t('auth.register.errorPasswordMin'));
      return;
    }
    if (password !== confirmPassword) {
      setErrorMessage(t('auth.register.errorPasswordMismatch'));
      return;
    }
    const ageError = validateAgeConfirmed(ageConfirmed);
    if (ageError) {
      setErrorMessage(t('auth.ageConsent.error', { age: MIN_AGE_YEARS }));
      return;
    }

    setErrorMessage(null);
    setIsLoading(true);

    try {
      await register({
        username: cleanUsername,
        display_name: cleanDisplayName || cleanUsername,
        password,
      });
    } catch (err: any) {
      setErrorMessage(getUserErrorMessage(err, t('auth.register.errorFailed')));
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <SafeAreaView style={styles.safeArea}>
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.keyboardView}
      >
        <ScrollView
          contentContainerStyle={styles.scrollContent}
          keyboardShouldPersistTaps="handled"
        >
          {/* Header */}
          <View style={styles.header}>
            <Text style={styles.title}>{t('auth.register.title')}</Text>
            <Text style={styles.subtitle}>
              {t('auth.register.subtitle')}
            </Text>
          </View>

          {/* Form Card */}
          <View style={styles.formCard}>
            {errorMessage && (
              <View style={styles.errorBanner}>
                <Text style={styles.errorBannerText}>{errorMessage}</Text>
              </View>
            )}

            <Input
              label={t('auth.login.usernameLabel')}
              placeholder={t('auth.register.usernamePlaceholder')}
              autoCapitalize="none"
              autoCorrect={false}
              value={username}
              onChangeText={(text) => {
                setUsername(text);
                if (errorMessage) setErrorMessage(null);
              }}
            />

            <Input
              label={t('auth.register.displayNameLabel')}
              placeholder={t('auth.register.displayNamePlaceholder')}
              value={displayName}
              onChangeText={setDisplayName}
            />

            <Input
              label={t('auth.login.passwordLabel')}
              placeholder={t('auth.register.passwordPlaceholder')}
              secureTextEntry
              value={password}
              onChangeText={(text) => {
                setPassword(text);
                if (errorMessage) setErrorMessage(null);
              }}
            />

            <Input
              label={t('auth.register.confirmPasswordLabel')}
              placeholder={t('auth.register.confirmPasswordPlaceholder')}
              secureTextEntry
              value={confirmPassword}
              onChangeText={(text) => {
                setConfirmPassword(text);
                if (errorMessage) setErrorMessage(null);
              }}
            />

            <AgeConsentCheckbox
              checked={ageConfirmed}
              disabled={isLoading}
              hasError={!!errorMessage && !ageConfirmed}
              onToggle={() => {
                setAgeConfirmed((v) => !v);
                if (errorMessage) setErrorMessage(null);
              }}
            />

            <Button
              title={t('auth.register.submit')}
              isLoading={isLoading}
              onPress={handleRegister}
              style={styles.submitButton}
            />

            <View style={styles.footer}>
              <Text style={styles.footerText}>{t('auth.register.hasAccount')}</Text>
              <TouchableOpacity onPress={onNavigateToLogin} activeOpacity={0.7}>
                <Text style={styles.loginLink}>{t('auth.login.submit')}</Text>
              </TouchableOpacity>
            </View>
          </View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
};

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  safeArea: {
    flex: 1,
    backgroundColor: colors.bgBase,
  },
  keyboardView: {
    flex: 1,
  },
  scrollContent: {
    flexGrow: 1,
    justifyContent: 'center',
    paddingHorizontal: spacing.xl,
    paddingVertical: spacing.xxl,
  },
  header: {
    alignItems: 'center',
    marginBottom: spacing.xxl,
  },
  title: {
    ...typography.h1,
    color: colors.textPrimary,
    marginBottom: spacing.xs,
  },
  subtitle: {
    ...typography.bodySecondary,
    color: colors.textSecondary,
    textAlign: 'center',
    paddingHorizontal: spacing.md,
  },
  formCard: {
    backgroundColor: colors.bgSurface,
    borderRadius: radius.xl,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    padding: spacing.xxl,
  },
  errorBanner: {
    backgroundColor: colors.tintError10,
    borderWidth: 1,
    borderColor: colors.colorError,
    borderRadius: radius.md,
    padding: spacing.md,
    marginBottom: spacing.lg,
  },
  errorBannerText: {
    ...typography.caption,
    color: colors.colorError,
    fontWeight: '500',
  },
  submitButton: {
    marginTop: spacing.sm,
  },
  footer: {
    flexDirection: 'row',
    justifyContent: 'center',
    alignItems: 'center',
    marginTop: spacing.xl,
  },
  footerText: {
    ...typography.caption,
    color: colors.textMuted,
    marginRight: spacing.xs,
  },
  loginLink: {
    ...typography.captionBold,
    color: colors.accentPrimary,
  },
});
};
