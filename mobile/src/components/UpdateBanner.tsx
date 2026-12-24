/**
 * WuzzChat UpdateBanner
 * Banner tipis (satu baris) di atas layar saat ada versi aplikasi yang lebih baru.
 * Bisa ditutup (state di memori: muncul lagi saat aplikasi dibuka ulang) dan tidak memblokir apa pun.
 * Layout membungkus konten: banner mendorong konten ke bawah dan mengambil alih inset status bar,
 * sehingga header layar tidak tertimpa maupun mendapat padding ganda.
 */

import React, { useCallback, useEffect, useState } from 'react';
import { AppState, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { SafeAreaInsetsContext, useSafeAreaInsets } from 'react-native-safe-area-context';
import { spacing, useTheme, useThemedStyles, ColorTokens, makeTypography } from '../theme';
import { useI18n } from '../i18n';
import { Icon } from './Icon';
import { AppUpdateInfo, fetchAppUpdateInfo, getLatestVersionLabel, isUpdateAvailable } from '../services/appUpdate';
import { useCall } from '../context';
import { APP_CHANNEL } from '../utils/appVersion';
import { safeOpenOfficialUpdateUrl } from '../utils/linkUtils';

export interface UpdateBannerLayoutProps {
  enabled: boolean;
  children: React.ReactNode;
}

export const UpdateBannerLayout: React.FC<UpdateBannerLayoutProps> = ({ enabled, children }) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { activeCall } = useCall();
  const [info, setInfo] = useState<AppUpdateInfo | null>(null);
  const [dismissed, setDismissed] = useState(false);

  // Build Play Store (channel 'play') diperbarui oleh Play Store sendiri (auto update), jadi banner dimatikan.
  // ForceUpdateModal (build di bawah MIN_MOBILE_BUILD) tetap aktif di semua channel.
  const bannerEnabled = enabled && APP_CHANNEL !== 'play';

  // Cek saat login/aplikasi dibuka dan saat kembali ke foreground (di-cache 30 menit di service)
  useEffect(() => {
    if (!bannerEnabled) return;
    let cancelled = false;
    const check = () => {
      fetchAppUpdateInfo().then((res) => {
        if (!cancelled) setInfo(res);
      });
    };
    check();
    const sub = AppState.addEventListener('change', (state) => {
      if (state === 'active') check();
    });
    return () => {
      cancelled = true;
      sub.remove();
    };
  }, [bannerEnabled]);

  const inCall = !!activeCall && activeCall.status !== 'idle' && activeCall.status !== 'ended';
  const versionLabel = getLatestVersionLabel(info);
  const visible = bannerEnabled && !dismissed && !inCall && isUpdateAvailable(info);

  const handleUpdate = useCallback(async () => {
    if (!info?.download_url) return;
    await safeOpenOfficialUpdateUrl(info.download_url);
  }, [info]);

  return (
    <View style={styles.root}>
      {visible && (
        <View style={[styles.banner, { paddingTop: insets.top + spacing.xs }]}>
          <Text style={styles.text} numberOfLines={1}>
            {versionLabel
              ? t('global.updateBanner.versionAvailable', { version: versionLabel })
              : t('global.updateBanner.available')}
          </Text>
          {!!info?.download_url && (
            <TouchableOpacity onPress={handleUpdate} hitSlop={8} accessibilityRole="button">
              <Text style={styles.action}>{t('global.updateBanner.cta')}</Text>
            </TouchableOpacity>
          )}
          <TouchableOpacity
            onPress={() => setDismissed(true)}
            hitSlop={10}
            accessibilityRole="button"
            accessibilityLabel={t('common.close')}
          >
            <Icon name="close" size={14} color={colors.textSecondary} />
          </TouchableOpacity>
        </View>
      )}
      <SafeAreaInsetsContext.Provider value={visible ? { ...insets, top: 0 } : insets}>
        <View style={styles.root}>{children}</View>
      </SafeAreaInsetsContext.Provider>
    </View>
  );
};

const makeStyles = (colors: ColorTokens) => {
  const typography = makeTypography(colors);
  return StyleSheet.create({
  root: {
    flex: 1,
  },
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.lg,
    paddingBottom: spacing.xs,
    backgroundColor: colors.tintAccent20,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderDefault,
  },
  text: {
    ...typography.caption,
    flex: 1,
    color: colors.textPrimary,
  },
  action: {
    ...typography.caption,
    fontWeight: '700',
    color: colors.accentHover,
  },
});
};
