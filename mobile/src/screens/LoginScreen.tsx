/**
 * WuzzChat Mobile UI - LoginScreen
 * Elegant WhatsApp-Grade Dark Mode Login Screen.
 */

import React, { useRef, useState } from 'react';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import {
  Image,
  KeyboardAvoidingView,
  Platform,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { ActiveDeviceItem } from '../api/types';
import { Button, DeviceLimitModal, Input } from '../components';
import { GoogleSignInButton } from '../components/google';
import { useAuth } from '../context';
import { useI18n } from '../i18n';
import { radius, spacing, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { isGoogleSignInAvailable, GoogleAuthError } from '../services/googleAuth';
import { GoogleFlowError, googleErrorMessage, googleIdTokenFromError, isDeviceLimitError } from '../utils/googleErrors';
import { ACCOUNT_SUSPENDED_LOGIN_MESSAGE, isAccountSuspendedError } from '../utils/accountSuspended';
import type { GooglePending } from './GoogleOnboardingScreen';

interface LoginScreenProps {
  onNavigateToRegister: () => void;
  /** Akun Google valid tetapi belum tertaut: lanjut ke layar pilihan daftar/tautkan. */
  onGoogleNotLinked: (pending: GooglePending) => void;
  /** Pesan dari layar sebelumnya (mis. sesi verifikasi Google berakhir). */
  initialMessage?: string | null;
}

export const LoginScreen: React.FC<LoginScreenProps> = ({ onNavigateToRegister, onGoogleNotLinked, initialMessage }) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  const { login, loginWithGoogle } = useAuth();
  const googleAvailable = isGoogleSignInAvailable();
  const [isGoogleLoading, setIsGoogleLoading] = useState(false);
  // ID token Google dipertahankan untuk percobaan ulang konfirmasi ganti perangkat (tanpa pemilih akun kedua).
  const googleIdTokenRef = useRef<string | null>(null);
  // Login Google adalah jalur utama: form username+password disembunyikan di balik tautan "Login menggunakan username"
  // (dipakai akun lama dan akun demo peninjau Play). Build tanpa Google langsung menampilkan form.
  const [showUsernameForm, setShowUsernameForm] = useState(!googleAvailable);
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(initialMessage ?? null);

  // Device limit override state
  const [isDeviceLimitModalOpen, setIsDeviceLimitModalOpen] = useState(false);
  const [activeDevices, setActiveDevices] = useState<ActiveDeviceItem[]>([]);
  const [isOverriding, setIsOverriding] = useState(false);
  const [deviceLimitError, setDeviceLimitError] = useState<string | null>(null);

  const handleLogin = async () => {
    if (!username.trim()) {
      setErrorMessage(t('auth.login.errorUsernameRequired'));
      return;
    }
    if (!password) {
      setErrorMessage(t('auth.login.errorPasswordRequired'));
      return;
    }

    setErrorMessage(null);
    setIsLoading(true);

    try {
      await login({
        username: username.trim().toLowerCase(),
        password,
      });
    } catch (err: any) {
      if (err?.code === 'DEVICE_LIMIT_REACHED' || err?.status === 409) {
        const devices: ActiveDeviceItem[] =
          err?.active_devices || err?.data?.active_devices || [];
        setActiveDevices(devices);
        setDeviceLimitError(null);
        setIsDeviceLimitModalOpen(true);
        return;
      }

      if (isAccountSuspendedError(err)) {
        // Pesan sama dengan jalur Google dan memuat alamat support untuk banding.
        setErrorMessage(ACCOUNT_SUSPENDED_LOGIN_MESSAGE);
        return;
      }

      setErrorMessage(getUserErrorMessage(err, t('auth.login.errorFailed')));
    } finally {
      setIsLoading(false);
    }
  };

  const handleGoogle = async () => {
    if (isGoogleLoading || isLoading) return;
    setErrorMessage(null);
    setIsGoogleLoading(true);
    googleIdTokenRef.current = null;
    try {
      const outcome = await loginWithGoogle();
      if (!outcome) return; // pengguna menutup pemilih akun
      googleIdTokenRef.current = outcome.idToken;
      if (outcome.status === 'not_linked') {
        onGoogleNotLinked({ linkToken: outcome.linkToken, idToken: outcome.idToken, email: outcome.email });
      }
      // signed_in: AuthProvider mengganti layar.
    } catch (err: any) {
      if (isDeviceLimitError(err)) {
        // Simpan token dari galat: tanpa ini "Keluarkan & Masuk" jatuh ke jalur password (username kosong).
        googleIdTokenRef.current = googleIdTokenFromError(err);
        setActiveDevices(err?.active_devices || err?.data?.active_devices || []);
        setDeviceLimitError(null);
        setIsDeviceLimitModalOpen(true);
        return;
      }
      const message =
        err instanceof GoogleAuthError ? err.message : googleErrorMessage(err as GoogleFlowError, t('auth.login.errorGoogleFailed'));
      setErrorMessage(message);
    } finally {
      setIsGoogleLoading(false);
    }
  };

  const handleConfirmKickDevice = async (kickDeviceId: string) => {
    setIsOverriding(true);
    setDeviceLimitError(null);
    try {
      if (!googleIdTokenRef.current && !username.trim()) {
        // Konflik datang dari login Google tetapi tokennya tidak tersedia: jangan memanggil login password kosong.
        setDeviceLimitError(t('auth.login.errorGoogleExpired'));
        return;
      }
      if (googleIdTokenRef.current) {
        // Konflik datang dari login Google: ulangi dengan ID token yang sama.
        await loginWithGoogle({
          idToken: googleIdTokenRef.current,
          confirm_override: true,
          kick_device_id: kickDeviceId,
        });
      } else {
        await login({
          username: username.trim().toLowerCase(),
          password,
          confirm_override: true,
          kick_device_id: kickDeviceId,
        });
      }
      setIsDeviceLimitModalOpen(false);
    } catch (overrideErr: any) {
      setDeviceLimitError(
        getUserErrorMessage(overrideErr, t('auth.login.errorKickFailed'))
      );
    } finally {
      setIsOverriding(false);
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
          {/* Brand Header */}
          <View style={styles.header}>
            <View style={styles.logoBadge}>
              <Image source={require('../../assets/icon.png')} style={styles.logoImage} />
            </View>
            <Text style={styles.title}>WuzzChat</Text>
            <Text style={styles.subtitle}>{t('auth.login.subtitle')}</Text>
          </View>

          {/* Form Card */}
          <View style={styles.formCard}>
            {errorMessage && (
              <View style={styles.errorBanner}>
                <Text style={styles.errorBannerText}>{errorMessage}</Text>
              </View>
            )}

            {googleAvailable && (
              <>
                <GoogleSignInButton
                  title={t('auth.login.googleButton')}
                  isLoading={isGoogleLoading}
                  disabled={isLoading}
                  onPress={handleGoogle}
                />
                <Text style={styles.googleHint}>{t('auth.login.googleHint')}</Text>
                {showUsernameForm ? (
                  <View style={styles.divider}>
                    <View style={styles.dividerLine} />
                    <Text style={styles.dividerText}>{t('auth.login.orUsername')}</Text>
                    <View style={styles.dividerLine} />
                  </View>
                ) : (
                  <TouchableOpacity
                    onPress={() => setShowUsernameForm(true)}
                    disabled={isGoogleLoading}
                    hitSlop={{ top: 10, bottom: 10, left: 16, right: 16 }}
                    accessibilityRole="link"
                    style={styles.usernameLink}
                  >
                    <Text style={styles.usernameLinkText}>{t('auth.login.useUsernameLink')}</Text>
                  </TouchableOpacity>
                )}
              </>
            )}

            {showUsernameForm && (
              <>
                <Input
                  label={t('auth.login.usernameLabel')}
                  placeholder={t('auth.login.usernamePlaceholder')}
                  autoCapitalize="none"
                  autoCorrect={false}
                  value={username}
                  onChangeText={(text) => {
                    setUsername(text);
                    if (errorMessage) setErrorMessage(null);
                  }}
                />

                <Input
                  label={t('auth.login.passwordLabel')}
                  placeholder={t('auth.login.passwordPlaceholder')}
                  secureTextEntry
                  value={password}
                  onChangeText={(text) => {
                    setPassword(text);
                    if (errorMessage) setErrorMessage(null);
                  }}
                />

                <Button
                  title={t('auth.login.submit')}
                  isLoading={isLoading}
                  onPress={handleLogin}
                  style={styles.submitButton}
                />
              </>
            )}

            {!googleAvailable && (
              <View style={styles.footer}>
                <Text style={styles.footerText}>{t('auth.login.noAccount')}</Text>
                <TouchableOpacity onPress={onNavigateToRegister} activeOpacity={0.7}>
                  <Text style={styles.registerLink}>{t('auth.login.registerNow')}</Text>
                </TouchableOpacity>
              </View>
            )}
          </View>
        </ScrollView>
      </KeyboardAvoidingView>

      {/* Modal Dialog Batas Perangkat Tercapai */}
      <DeviceLimitModal
        visible={isDeviceLimitModalOpen}
        activeDevices={activeDevices}
        isLoading={isOverriding}
        errorMessage={deviceLimitError}
        onClose={() => {
          if (!isOverriding) {
            setIsDeviceLimitModalOpen(false);
          }
        }}
        onConfirm={handleConfirmKickDevice}
      />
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
    marginBottom: spacing.xxxl,
  },
  logoBadge: {
    width: 68,
    height: 68,
    borderRadius: radius.xl,
    overflow: 'hidden',
    marginBottom: spacing.md,
  },
  logoImage: {
    width: '100%',
    height: '100%',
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
  googleHint: {
    ...typography.caption,
    color: colors.textMuted,
    textAlign: 'center',
    marginTop: spacing.sm,
  },
  usernameLink: {
    alignSelf: 'center',
    marginTop: spacing.lg,
    paddingVertical: spacing.xs,
  },
  usernameLinkText: {
    ...typography.captionBold,
    color: colors.accentPrimary,
  },
  divider: {
    flexDirection: 'row',
    alignItems: 'center',
    marginVertical: spacing.lg,
  },
  dividerLine: {
    flex: 1,
    height: 1,
    backgroundColor: colors.borderDefault,
  },
  dividerText: {
    ...typography.caption,
    color: colors.textMuted,
    marginHorizontal: spacing.md,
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
  registerLink: {
    ...typography.captionBold,
    color: colors.accentPrimary,
  },
});
};
