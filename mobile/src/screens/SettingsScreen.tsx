import { appConfigStore, useFollowContactEnabled } from '../services/appConfigStore';
/**
 * WuzzChat Mobile UI — SettingsScreen
 * Tab Pengaturan & Profil bergaya Telegram modern:
 *  - Hero profil atmosfer lega (tanpa kartu kotak kaku & tanpa menu dobel)
 *  - Daftar menu GroupedSection/GroupedRow dengan ikon squircle vektor (0 emoji mentah)
 *  - Akses langsung ke Profil Saya, Edit Profil, Privasi Interaksi, Star, Perangkat & Keamanan
 */

import React, { useCallback, useRef, useState } from 'react';
import {
  ScrollView,
  Share,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { safeOpenOfficialUpdateUrl, safeOpenUrl } from '../utils/linkUtils';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useFocusEffect, useNavigation } from '@react-navigation/native';
import { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { RootStackParamList } from '../navigation/types';
import { useAuth } from '../context/AuthContext';
import { useConnection } from '../context/ConnectionContext';
import { proApi, ProOffer } from '../api/pro';
import { ProPlanModal } from '../components/pro/ProPlanModal';
import { APP_LINK_CONFIG, getLegalUrls } from '../api/config';
import {
  LanguageMode,
  SELECTABLE_LANGUAGE_MODES,
  useI18n,
} from '../i18n';
import {
  ColorTokens,
  radius,
  SELECTABLE_THEME_MODES,
  spacing,
  ThemeMode,
  useTheme,
  useThemedStyles,
} from '../theme';
import { Icon } from '../components/Icon';
import { GroupedRow, GroupedSection } from '../components/ui/GroupedList';
import { ProfileHeroBackdrop } from '../components/ui/ProfileHeroBackdrop';
import { LinkedDevicesModal } from '../components/LinkedDevicesModal';
import { useDevice } from '../context/DeviceContext';
import {
  AboutWuzzChatModal,
  Avatar,
  DeleteAccountModal,
  DeviceTransferModal,
  E2EEKeyModal,
  EditProfileModal,
  NotificationSettingsModal,
  StorageSettingsModal,
  VerifiedBadge,
} from '../components';
import type { EditProfileSection } from '../components/EditProfileModal';
import { getAppVersionInfo } from '../utils/appVersion';
import {
  fetchAppUpdateInfo,
  getLatestVersionLabel,
  isUpdateAvailable,
} from '../services/appUpdate';
import { showAlert } from '../services/dialog';
import { isGoogleSignInAvailable } from '../services/googleAuth';
import { useLinkGoogle } from '../hooks/useLinkGoogle';
import { useReplaceGoogle } from '../hooks/useReplaceGoogle';
import { formatDeadlineDate, getLinkDeadlineState } from '../utils/googleLinkDeadline';
import { formatStars, starsApi } from '../api/stars';
import { verificationApi, VerificationMeResponse } from '../api/verification';
import {
  getSettingsVerificationDisplay,
  shouldPrefetchVerificationOnSettings,
  shouldShowSettingsVerificationRow,
} from '../utils/verificationUi';
import { useLive } from '../context/LiveContext';

const THEME_MODE_LABEL: Record<ThemeMode, string> = {
  light: 'Terang',
  dark: 'Gelap',
  system: 'Ikuti sistem',
};

export const SettingsScreen: React.FC = () => {
  const followEnabled = useFollowContactEnabled();
  const { colors, mode: themeMode, scheme, setMode: setThemeMode } = useTheme();
  const { mode: languageMode, language, setMode: setLanguageMode, t } = useI18n();
  const legalUrls = getLegalUrls(language);
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { user, token, logout, deleteAccount, e2eeStatus, initE2EEKeys, updateCurrentUser } = useAuth();
  const { deviceId } = useDevice();
  const googleAvailable = isGoogleSignInAvailable();
  const { link: linkGoogle, isLinking: isLinkingGoogle } = useLinkGoogle();
  const { replace: replaceGoogle, isReplacing: isReplacingGoogle } = useReplaceGoogle();
  const linkDeadline = getLinkDeadlineState(
    user?.google_link_required_by,
    user?.google_linked,
    new Date()
  );
  const { friends, pendingCount } = useConnection();
  const { liveEnabled } = useLive();
  const [isLoggingOut, setIsLoggingOut] = useState(false);

  // Saldo Star (V2 Tahap 2a): baris hanya tampil bila server menjawab (sakelar STARS_ENABLED menyala).
  // 404 = sakelar mati, baris disembunyikan; galat jaringan tidak mengubah keadaan terakhir.
  const [starBalance, setStarBalance] = useState<number | null>(null);
  const [proOffer, setProOffer] = useState<ProOffer | null>(null);
  const [showProModal, setShowProModal] = useState(false);
  const [verifStatus, setVerifStatus] = useState<VerificationMeResponse | null>(null);
  const verifCheckedOnceRef = useRef(false);
  const verifHasActiveRef = useRef(false);
  useFocusEffect(
    useCallback(() => {
      const controller = new AbortController();
      starsApi
        .getWallet(controller.signal)
        .then((w) => {
          if (!controller.signal.aborted) setStarBalance(w.balance);
        })
        .catch((err: any) => {
          if (!controller.signal.aborted && err?.status === 404) setStarBalance(null);
        });
      proApi
        .getOffer(controller.signal)
        .then((off) => {
          if (!controller.signal.aborted) setProOffer(off);
        })
        .catch(() => {});
      const shouldFetchVerif = shouldPrefetchVerificationOnSettings(
        appConfigStore.getSnapshot().raw,
        Boolean(user?.is_verified),
        verifCheckedOnceRef.current,
        verifHasActiveRef.current,
      );
      if (shouldFetchVerif) {
        verificationApi
          .getStatus(controller.signal)
          .then((v) => {
            if (controller.signal.aborted) return;
            verifCheckedOnceRef.current = true;
            verifHasActiveRef.current =
              v.verification.status === 'active' ||
              v.verification.status === 'pending_rereview' ||
              v.active_application?.status === 'pending_review';
            setVerifStatus(v);
          })
          .catch(() => {
            // 404 / non-default tenant / network error: biarkan state terakhir
          });
      }
      return () => controller.abort();
    }, [user?.is_verified])
  );

  // Modals state
  const [isLinkedDevicesVisible, setIsLinkedDevicesVisible] = useState(false);
  const [isDeviceTransferVisible, setIsDeviceTransferVisible] = useState(false);
  const [isNotificationsVisible, setIsNotificationsVisible] = useState(false);
  const [isE2EEKeysVisible, setIsE2EEKeysVisible] = useState(false);
  const [isStorageVisible, setIsStorageVisible] = useState(false);
  const [isEditProfileVisible, setIsEditProfileVisible] = useState(false);
  const [editInitialSection, setEditInitialSection] = useState<EditProfileSection>('main');
  const [isAboutVisible, setIsAboutVisible] = useState(false);
  const [isDeleteAccountVisible, setIsDeleteAccountVisible] = useState(false);

  const openEditProfile = useCallback((section: EditProfileSection = 'main') => {
    setEditInitialSection(section);
    setIsEditProfileVisible(true);
  }, []);

  const handleOpenMyProfile = useCallback(() => {
    if (!user?.id) {
      openEditProfile('main');
      return;
    }
    navigation.navigate('UserProfile', {
      userId: user.id,
      username: user.username,
      initialUser: user,
    });
  }, [navigation, openEditProfile, user]);

  const handleLinkGoogle = async () => {
    if (user?.google_linked) {
      showAlert(
        t('settings.googleConnectedTitle'),
        user.google_email
          ? t('settings.googleConnectedEmailBody', { email: user.google_email })
          : t('settings.googleConnectedGenericBody'),
        [
          { text: t('common.close'), style: 'cancel' },
          {
            text: t('settings.googleReplaceBtn'),
            onPress: () =>
              showAlert(
                t('settings.googleReplaceBtn'),
                t('settings.googleReplaceBody'),
                [
                  { text: t('common.cancel'), style: 'cancel' },
                  { text: t('common.next'), onPress: () => void replaceGoogle() },
                ]
              ),
          },
        ]
      );
      return;
    }
    await linkGoogle();
  };

  const handleLogout = useCallback(() => {
    showAlert(
      t('settings.logout'),
      t('settings.logoutConfirmBody'),
      [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('chats.recent.logoutConfirm'),
          style: 'destructive',
          onPress: async () => {
            setIsLoggingOut(true);
            try {
              await logout();
            } catch (err) {
              console.error('[SettingsScreen] Logout failed:', err);
              showAlert(t('chats.recent.pinFailedTitle'), t('settings.logoutFailedBody'));
            } finally {
              setIsLoggingOut(false);
            }
          },
        },
      ]
    );
  }, [logout, t]);

  const displayName = user?.display_name ?? t('chat.input.defaultUser');
  const username = user?.username ?? '';
  const appVersion = getAppVersionInfo();

  const [isCheckingUpdate, setIsCheckingUpdate] = useState(false);
  const handleCheckUpdate = useCallback(async () => {
    setIsCheckingUpdate(true);
    const info = await fetchAppUpdateInfo(true);
    setIsCheckingUpdate(false);
    if (!info) {
      showAlert(t('settings.checkUpdateFailedTitle'), t('settings.checkUpdateFailedBody'));
      return;
    }
    if (!isUpdateAvailable(info)) {
      showAlert(t('settings.upToDateTitle'), t('settings.upToDateBody'));
      return;
    }
    const url = info.download_url;
    const versionLabel = getLatestVersionLabel(info);
    showAlert(
      t('settings.updateAvailableTitle'),
      versionLabel ? t('settings.updateVersionBody', { version: versionLabel }) : t('settings.updateGenericBody'),
      url
        ? [
            { text: t('common.later'), style: 'cancel' },
            { text: t('global.updateBanner.cta'), onPress: () => void safeOpenOfficialUpdateUrl(url) },
          ]
        : [{ text: t('common.ok') }]
    );
  }, [t]);

  const handleShareMyProfile = useCallback(async () => {
    if (!username) return;
    try {
      const shareUrl = APP_LINK_CONFIG.getProfileShareUrl(username);
      await Share.share({
        message: t('settings.shareMessage', { name: displayName, username, url: shareUrl }),
        title: t('settings.shareTitle', { name: displayName }),
      });
    } catch (err) {
      console.warn('[SettingsScreen] Failed to share profile:', err);
    }
  }, [displayName, username, t]);

  const getGoogleSubtitle = (): string => {
    if (isLinkingGoogle) return t('settings.googleLinking');
    if (isReplacingGoogle) return t('settings.googleReplacing');
    if (user?.google_linked) {
      return user.google_email ?? t('settings.googleConnectedSub');
    }
    if (linkDeadline.urgency !== 'none' && user?.google_link_required_by) {
      return t('settings.googleDeadlineSub', { date: formatDeadlineDate(new Date(user.google_link_required_by), language) });
    }
    return t('settings.googleConnectSub');
  };
  const googleSubtitle = getGoogleSubtitle();

  const themeLabelFor = (m: ThemeMode): string => {
    if (m === 'light') return t('settings.theme.light');
    if (m === 'dark') return t('settings.theme.dark');
    return t('settings.theme.system');
  };

  const themeValue =
    themeMode === 'system'
      ? `${t('settings.theme.system')} (${scheme === 'dark' ? t('settings.theme.dark') : t('settings.theme.light')})`
      : themeLabelFor(themeMode);

  const languageLabelFor = (m: LanguageMode): string => {
    if (m === 'system') return t('language.system');
    if (m === 'id') return t('language.id');
    return t('language.en');
  };

  const languageValue =
    languageMode === 'system'
      ? `${t('language.system')} (${language === 'id' ? t('language.id') : t('language.en')})`
      : languageLabelFor(languageMode);

  const handlePickLanguage = () => {
    showAlert(t('language.title'), t('language.pickerMessage'), [
      ...SELECTABLE_LANGUAGE_MODES.map((m) => ({
        text: m === languageMode ? `${languageLabelFor(m)} ✓` : languageLabelFor(m),
        emphasized: m === languageMode,
        onPress: () => setLanguageMode(m),
      })),
      { text: t('common.cancel'), style: 'cancel' as const },
    ]);
  };

  const handlePickTheme = () => {
    showAlert(t('settings.theme.pickerTitle'), t('settings.theme.pickerMessage'), [
      ...SELECTABLE_THEME_MODES.map((m) => ({
        text: m === themeMode ? `${themeLabelFor(m)} ✓` : themeLabelFor(m),
        emphasized: m === themeMode,
        onPress: () => setThemeMode(m),
      })),
      { text: t('common.cancel'), style: 'cancel' as const },
    ]);
  };

  return (
    <View style={[styles.container, { paddingTop: insets.top }]}>
      {/* Latar atmosfer halus ala Telegram modern */}
      <ProfileHeroBackdrop height={280} />

      {/* Top bar mengambang: QR/Bagikan di kiri, Edit di kanan */}
      <View style={styles.topBar}>
        <TouchableOpacity style={styles.topIconBtn} onPress={() => navigation.goBack()}
          accessibilityRole="button" accessibilityLabel={t('common.back')}>
          <Icon name="back" size={21} color={colors.textPrimary} />
        </TouchableOpacity>
        <TouchableOpacity
          style={styles.topIconBtn}
          onPress={handleShareMyProfile}
          activeOpacity={0.7}
          disabled={!username}
          accessibilityRole="button"
          accessibilityLabel={t('settings.shareProfileA11y')}
        >
          <Icon name="qr" size={20} color={colors.textPrimary} />
        </TouchableOpacity>
        <View style={styles.topBarSpacer} />
        <TouchableOpacity
          style={styles.topTextBtn}
          onPress={() => openEditProfile('main')}
          activeOpacity={0.7}
          accessibilityRole="button"
          accessibilityLabel={t('settings.editProfileA11y')}
        >
          <Text style={styles.topEditText}>{t('common.edit')}</Text>
        </TouchableOpacity>
      </View>

      <ScrollView
        contentContainerStyle={[
          styles.scrollContent,
          { paddingBottom: Math.max(insets.bottom + 24, 36) },
        ]}
        showsVerticalScrollIndicator={false}
      >
        {/* ── Hero Profil Lega (ketuk untuk membuka Profil Saya) ─────────── */}
        <TouchableOpacity
          style={styles.heroIdentity}
          activeOpacity={0.82}
          onPress={handleOpenMyProfile}
          accessibilityRole="button"
          accessibilityLabel={t('settings.openProfileA11y')}
        >
          <View style={styles.avatarRing}>
            <Avatar
              name={displayName}
              avatarUrl={user?.avatar_url}
              size={88}
              shape="circle"
              isOnline
            />
          </View>

          <View style={styles.heroNameRow}>
            <Text style={styles.heroName} numberOfLines={1}>
              {displayName}
            </Text>
            {user?.is_verified ? <VerifiedBadge size={19} /> : null}
          </View>

          {username ? (
            <Text style={styles.heroSubtitle} numberOfLines={1}>
              @{username}
              {user?.role ? ` · ${user.role}` : ''}
            </Text>
          ) : null}

          <View style={styles.e2eePill}>
            <Icon name="shield" size={13} color={colors.colorOnline} />
            <Text style={styles.e2eePillText}>
              {e2eeStatus === 'ready' ? t('settings.e2eeActive') : `E2EE: ${e2eeStatus}`}
            </Text>
          </View>
        </TouchableOpacity>

        {/* ── Seksi 1: Profil, Star & Koneksi ────────────────────────────── */}
        <GroupedSection style={styles.firstSection}>
          <GroupedRow
            icon="user"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title={t('settings.myProfile')}
            subtitle={t('settings.myProfileSub')}
            onPress={handleOpenMyProfile}
          />
          {starBalance !== null ? (
            <GroupedRow
              icon="star"
              iconColor={colors.colorWarning}
              iconBg={colors.tintWarning10}
              title={t('settings.starBalance')}
              value={formatStars(starBalance)}
              valueColor={colors.accentPrimary}
              onPress={() => navigation.navigate('Stars')}
            />
          ) : null}
          {proOffer && (proOffer.enabled || proOffer.current_plan === 'pro') ? (
            <GroupedRow
              icon="star"
              iconColor="#F59E0B"
              iconBg={colors.tintWarning10}
              title="Paket PRO"
              subtitle={
                proOffer.current_plan === 'pro' && proOffer.valid_until
                  ? `Aktif s/d ${new Date(proOffer.valid_until).toLocaleDateString('id-ID')}`
                  : 'Voice 24 Jam, 5 Forum & 20 AI Memory'
              }
              value={proOffer.current_plan === 'pro' ? 'PRO' : `${proOffer.price_stars} ★`}
              valueColor={colors.accentPrimary}
              onPress={() => setShowProModal(true)}
            />
          ) : null}
          {(() => {
            if (!shouldShowSettingsVerificationRow(verifStatus) || !verifStatus) return null;
            const display = getSettingsVerificationDisplay(verifStatus, t);
            const toneColors = {
              warning: colors.colorWarning,
              success: colors.colorOnline,
              accent: colors.accentPrimary,
              muted: colors.textMuted,
            };
            return (
              <GroupedRow
                icon="checkCircle"
                iconColor={colors.accentPrimary}
                iconBg={colors.tintAccent10}
                title={t('verification.settingsRowTitle')}
                value={display.value}
                valueColor={toneColors[display.tone]}
                onPress={() => navigation.navigate('Verification')}
              />
            );
          })()}
          {liveEnabled ? (
            <GroupedRow
              icon="video"
              iconColor={colors.accentPrimary}
              iconBg={colors.tintAccent10}
              title={t('settings.liveManagement')}
              subtitle={t('settings.liveManagementSub')}
              onPress={() => navigation.navigate('LiveManagement')}
            />
          ) : null}
          <GroupedRow
            icon="users"
            iconColor={colors.colorPurple}
            iconBg={colors.tintPurple10}
            title={followEnabled ? t('follow.requests') : t('settings.friendsAndRequests')}
            badge={!followEnabled && pendingCount > 0 ? pendingCount : undefined}
            value={!followEnabled && pendingCount === 0 ? t('settings.friendsCount', { count: friends.length }) : undefined}
            onPress={() => navigation.navigate('FriendsList', followEnabled ? { initialList: 'incoming' } : undefined)}
            isLast
          />
        </GroupedSection>

        {/* ── Seksi 2: Privasi & Keamanan ────────────────────────────────── */}
        <GroupedSection title={t('settings.sectionPrivacy')}>
          <GroupedRow
            icon="lock"
            iconColor={colors.colorPurple}
            iconBg={colors.tintPurple10}
            title={t('settings.interactionPrivacy')}
            subtitle={followEnabled ? t('follow.privateHint') : undefined}
            value={followEnabled ? undefined : user?.is_private_account ? t('settings.private') : t('settings.public')}
            onPress={() => openEditProfile('privacy')}
          />
          <GroupedRow
            icon="laptop"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title={t('settings.linkedDevices')}
            subtitle={t('settings.linkedDevicesSub')}
            onPress={() => setIsLinkedDevicesVisible(true)}
          />
          <GroupedRow
            icon="key"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title={t('settings.keyTransfer')}
            subtitle={t('settings.keyTransferSub')}
            onPress={() => setIsDeviceTransferVisible(true)}
          />
          <GroupedRow
            icon="shield"
            iconColor={colors.colorOnline}
            iconBg={colors.tintSuccess10}
            title={t('settings.e2eeSecurity')}
            value={e2eeStatus === 'ready' ? t('settings.e2eeSafe') : e2eeStatus}
            valueColor={e2eeStatus === 'ready' ? colors.colorOnline : colors.colorWarning}
            onPress={() => setIsE2EEKeysVisible(true)}
            isLast={!googleAvailable}
          />
          {googleAvailable ? (
            <GroupedRow
              icon="globe"
              iconColor={colors.textSecondary}
              iconBg={colors.bgInput}
              title={t('settings.googleAccount')}
              subtitle={googleSubtitle}
              onPress={handleLinkGoogle}
              isLast
            />
          ) : null}
        </GroupedSection>

        {/* ── Seksi 3: Preferensi ────────────────────────────────────────── */}
        <GroupedSection title={t('settings.sectionPreferences')}>
          <GroupedRow
            icon="contrast"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title={t('settings.appearance')}
            value={themeValue}
            onPress={handlePickTheme}
          />
          <GroupedRow
            icon="globe"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title={t('language.title')}
            value={languageValue}
            onPress={handlePickLanguage}
          />
          <GroupedRow
            icon="bell"
            iconColor={colors.colorWarning}
            iconBg={colors.tintWarning10}
            title={t('settings.notifications')}
            subtitle={t('settings.notificationsSub')}
            onPress={() => setIsNotificationsVisible(true)}
          />
          <GroupedRow
            icon="storage"
            iconColor={colors.colorOnline}
            iconBg={colors.tintSuccess10}
            title={t('settings.storage')}
            subtitle={t('settings.storageSub')}
            onPress={() => setIsStorageVisible(true)}
            isLast
          />
        </GroupedSection>

        {/* ── Seksi 4: Info & Legal ──────────────────────────────────────── */}
        <GroupedSection title={t('settings.sectionInfo')}>
          <GroupedRow
            icon="info"
            iconColor={colors.textSecondary}
            iconBg={colors.bgInput}
            title={t('settings.about')}
            onPress={() => setIsAboutVisible(true)}
          />
          <GroupedRow
            icon="file"
            iconColor={colors.textSecondary}
            iconBg={colors.bgInput}
            title={t('settings.privacyPolicy')}
            onPress={() => void safeOpenUrl(legalUrls.privacy)}
          />
          <GroupedRow
            icon="file"
            iconColor={colors.textSecondary}
            iconBg={colors.bgInput}
            title={t('settings.termsOfService')}
            onPress={() => void safeOpenUrl(legalUrls.terms)}
            isLast
          />
        </GroupedSection>

        {/* ── Seksi 5: Akun ──────────────────────────────────────────────── */}
        <GroupedSection title={t('settings.sectionAccount')}>
          <GroupedRow
            icon="exit"
            title={isLoggingOut ? t('settings.loggingOut') : t('settings.logout')}
            onPress={handleLogout}
            isLoading={isLoggingOut}
            showChevron={false}
            destructive
          />
          <GroupedRow
            icon="trash"
            title={t('settings.deleteAccount')}
            subtitle={t('settings.deleteAccountSub')}
            onPress={() => setIsDeleteAccountVisible(true)}
            showChevron={false}
            destructive
            isLast
          />
        </GroupedSection>

        {/* Footer */}
        <View style={styles.footer}>
          <Text style={styles.footerBrand}>WuzzChat</Text>
          <Text style={styles.footerTagline}>{t('settings.footerTagline')}</Text>
          <Text style={styles.footerVersion}>
            v{appVersion.version} (Build {appVersion.buildNumber}) · Aurora Build
          </Text>
          <TouchableOpacity onPress={handleCheckUpdate} disabled={isCheckingUpdate} hitSlop={8}>
            <Text style={styles.footerUpdateLink}>
              {isCheckingUpdate ? t('settings.checkingUpdate') : t('settings.checkUpdate')}
            </Text>
          </TouchableOpacity>
        </View>
      </ScrollView>

      {/* ── Modals ──────────────────────────────────────────────────────── */}
      <ProPlanModal
        visible={showProModal}
        onClose={() => setShowProModal(false)}
        onUpgraded={() => {
          void proApi.getOffer().then(setProOffer).catch(() => {});
        }}
      />

      <DeleteAccountModal
        visible={isDeleteAccountVisible}
        onClose={() => setIsDeleteAccountVisible(false)}
        onConfirm={deleteAccount}
        hasPassword={user?.has_password !== false}
        googleLinked={user?.google_linked === true}
      />

      {isLinkedDevicesVisible && user && token && deviceId && (
        <LinkedDevicesModal
          key={`${user.id}:${token}:${deviceId}`}
          userId={user.id}
          token={token}
          deviceId={deviceId}
          onClose={() => setIsLinkedDevicesVisible(false)}
          canTransfer={e2eeStatus === 'ready'}
          onTransfer={() => {
            setIsLinkedDevicesVisible(false);
            setIsDeviceTransferVisible(true);
          }}
        />
      )}

      <DeviceTransferModal
        role="sender"
        visible={isDeviceTransferVisible}
        onClose={() => setIsDeviceTransferVisible(false)}
      />

      <NotificationSettingsModal
        visible={isNotificationsVisible}
        onClose={() => setIsNotificationsVisible(false)}
      />

      <E2EEKeyModal
        visible={isE2EEKeysVisible}
        onClose={() => setIsE2EEKeysVisible(false)}
        userId={user?.id || ''}
        username={username}
        displayName={displayName}
        e2eeStatus={e2eeStatus}
        onRetryInit={initE2EEKeys}
      />

      <StorageSettingsModal
        visible={isStorageVisible}
        onClose={() => setIsStorageVisible(false)}
        userId={user?.id || ''}
      />

      <EditProfileModal
        visible={isEditProfileVisible}
        onClose={() => setIsEditProfileVisible(false)}
        initialSection={editInitialSection}
        currentDisplayName={displayName}
        currentUsername={username}
        currentAvatarUrl={user?.avatar_url}
        currentBio={user?.bio}
        currentRole={user?.role}
        currentIsPrivateAccount={user?.is_private_account}
        currentMetadata={user?.metadata}
        onProfileUpdated={(updated) => updateCurrentUser(updated)}
      />

      <AboutWuzzChatModal
        visible={isAboutVisible}
        onClose={() => setIsAboutVisible(false)}
      />
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    container: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    topBar: {
      height: 48,
      paddingHorizontal: spacing.sm,
      flexDirection: 'row',
      alignItems: 'center',
      backgroundColor: 'transparent',
    },
    topIconBtn: {
      width: 44,
      height: 44,
      borderRadius: 22,
      alignItems: 'center',
      justifyContent: 'center',
    },
    topBarSpacer: {
      flex: 1,
    },
    topTextBtn: {
      minWidth: 52,
      height: 44,
      paddingHorizontal: spacing.sm,
      alignItems: 'center',
      justifyContent: 'center',
    },
    topEditText: {
      fontSize: 15.5,
      fontWeight: '700',
      color: colors.accentPrimary,
    },
    scrollContent: {
      paddingTop: 2,
    },
    heroIdentity: {
      alignItems: 'center',
      paddingHorizontal: spacing.xl,
      paddingTop: spacing.xs,
      paddingBottom: spacing.md,
    },
    avatarRing: {
      padding: 3,
      borderRadius: radius.full,
      backgroundColor: colors.bgSurface,
      marginBottom: 12,
    },
    heroNameRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'center',
      gap: 6,
      maxWidth: '90%',
    },
    heroName: {
      fontSize: 22,
      fontWeight: '700',
      color: colors.textPrimary,
      letterSpacing: -0.3,
    },
    heroSubtitle: {
      fontSize: 13.5,
      color: colors.textSecondary,
      marginTop: 3,
      maxWidth: '90%',
    },
    e2eePill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 5,
      marginTop: 9,
      paddingHorizontal: 10,
      paddingVertical: 4,
      borderRadius: radius.full,
      backgroundColor: colors.tintSuccess10,
    },
    e2eePillText: {
      fontSize: 12,
      fontWeight: '600',
      color: colors.colorOnline,
    },
    firstSection: {
      marginTop: spacing.sm,
    },
    footer: {
      alignItems: 'center',
      paddingTop: spacing.xxl,
      paddingBottom: spacing.md,
      gap: 4,
    },
    footerBrand: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textSecondary,
      letterSpacing: 0.3,
    },
    footerTagline: {
      fontSize: 12,
      color: colors.textMuted,
    },
    footerVersion: {
      fontSize: 11.5,
      color: colors.textMuted,
      marginTop: 2,
    },
    footerUpdateLink: {
      fontSize: 12.5,
      fontWeight: '600',
      color: colors.accentPrimary,
      marginTop: 6,
    },
  });
