/**
 * WuzzChat Mobile UI — SettingsScreen
 * Tab Pengaturan & Profil bergaya Telegram modern:
 *  - Hero profil atmosfer lega (tanpa kartu kotak kaku & tanpa menu dobel)
 *  - Daftar menu GroupedSection/GroupedRow dengan ikon squircle vektor (0 emoji mentah)
 *  - Akses langsung ke Profil Saya, Edit Profil, Privasi Interaksi, Star, Perangkat & Keamanan
 */

import React, { useCallback, useState } from 'react';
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
import { APP_LINK_CONFIG, LEGAL_URLS } from '../api/config';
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
import { useLive } from '../context/LiveContext';

const THEME_MODE_LABEL: Record<ThemeMode, string> = {
  light: 'Terang',
  dark: 'Gelap',
  system: 'Ikuti sistem',
};

export const SettingsScreen: React.FC = () => {
  const { colors, mode: themeMode, scheme, setMode: setThemeMode } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { user, token, logout, deleteAccount, e2eeStatus, updateCurrentUser } = useAuth();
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
      return () => controller.abort();
    }, [])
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
        'Akun Google Terhubung',
        user.google_email
          ? `Akun ini tertaut ke ${user.google_email}. Anda dapat masuk dengan Google dari layar login menggunakan akun tersebut.`
          : 'Akun ini sudah terhubung ke Google. Anda dapat masuk dengan Google dari layar login.',
        [
          { text: 'Tutup', style: 'cancel' },
          {
            text: 'Ganti Akun Google',
            onPress: () =>
              showAlert(
                'Ganti Akun Google',
                'Pilih akun Google yang saat ini tertaut sebagai bukti, lalu pilih akun Google yang baru. Setelah itu Anda masuk dengan akun yang baru.',
                [
                  { text: 'Batal', style: 'cancel' },
                  { text: 'Lanjut', onPress: () => void replaceGoogle() },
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
      'Keluar Akun',
      'Apakah kamu yakin ingin keluar? Sesi aktif di perangkat ini akan diakhiri.',
      [
        { text: 'Batal', style: 'cancel' },
        {
          text: 'Keluar',
          style: 'destructive',
          onPress: async () => {
            setIsLoggingOut(true);
            try {
              await logout();
            } catch (err) {
              console.error('[SettingsScreen] Logout failed:', err);
              showAlert('Gagal', 'Terjadi kesalahan saat keluar. Coba lagi.');
            } finally {
              setIsLoggingOut(false);
            }
          },
        },
      ]
    );
  }, [logout]);

  const displayName = user?.display_name ?? 'Pengguna';
  const username = user?.username ?? '';
  const appVersion = getAppVersionInfo();

  const [isCheckingUpdate, setIsCheckingUpdate] = useState(false);
  const handleCheckUpdate = useCallback(async () => {
    setIsCheckingUpdate(true);
    const info = await fetchAppUpdateInfo(true);
    setIsCheckingUpdate(false);
    if (!info) {
      showAlert('Gagal Memeriksa', 'Tidak dapat memeriksa pembaruan. Periksa koneksi lalu coba lagi.');
      return;
    }
    if (!isUpdateAvailable(info)) {
      showAlert('Sudah Terbaru', 'Anda sudah memakai versi WuzzChat terbaru.');
      return;
    }
    const url = info.download_url;
    const versionLabel = getLatestVersionLabel(info);
    showAlert(
      'Pembaruan Tersedia',
      versionLabel ? `${versionLabel} sudah tersedia.` : 'Versi terbaru sudah tersedia.',
      url
        ? [
            { text: 'Nanti', style: 'cancel' },
            { text: 'Perbarui', onPress: () => void safeOpenOfficialUpdateUrl(url) },
          ]
        : [{ text: 'OK' }]
    );
  }, []);

  const handleShareMyProfile = useCallback(async () => {
    if (!username) return;
    try {
      const shareUrl = APP_LINK_CONFIG.getProfileShareUrl(username);
      await Share.share({
        message: `Kontak WuzzChat: ${displayName} (@${username})\n${shareUrl}`,
        title: `Bagikan Profil WuzzChat: ${displayName}`,
      });
    } catch (err) {
      console.warn('[SettingsScreen] Failed to share profile:', err);
    }
  }, [displayName, username]);

  const getGoogleSubtitle = (): string => {
    if (isLinkingGoogle) return 'Menghubungkan…';
    if (isReplacingGoogle) return 'Mengganti…';
    if (user?.google_linked) {
      return user.google_email ?? 'Terhubung · bisa masuk dengan Google';
    }
    if (linkDeadline.urgency !== 'none' && user?.google_link_required_by) {
      return `Hubungkan paling lambat ${formatDeadlineDate(new Date(user.google_link_required_by))}`;
    }
    return 'Hubungkan untuk masuk dengan Google';
  };
  const googleSubtitle = getGoogleSubtitle();

  const themeValue =
    themeMode === 'system'
      ? `Sistem (${scheme === 'dark' ? 'Gelap' : 'Terang'})`
      : THEME_MODE_LABEL[themeMode];

  const handlePickTheme = () => {
    showAlert('Tema Tampilan', 'Pilih tema aplikasi.', [
      ...SELECTABLE_THEME_MODES.map((m) => ({
        text: m === themeMode ? `${THEME_MODE_LABEL[m]} ✓` : THEME_MODE_LABEL[m],
        emphasized: m === themeMode,
        onPress: () => setThemeMode(m),
      })),
      { text: 'Batal', style: 'cancel' as const },
    ]);
  };

  return (
    <View style={[styles.container, { paddingTop: insets.top }]}>
      {/* Latar atmosfer halus ala Telegram modern */}
      <ProfileHeroBackdrop height={280} />

      {/* Top bar mengambang: QR/Bagikan di kiri, Edit di kanan */}
      <View style={styles.topBar}>
        <TouchableOpacity
          style={styles.topIconBtn}
          onPress={handleShareMyProfile}
          activeOpacity={0.7}
          disabled={!username}
          accessibilityRole="button"
          accessibilityLabel="Bagikan Profil Saya"
        >
          <Icon name="qr" size={20} color={colors.textPrimary} />
        </TouchableOpacity>
        <View style={styles.topBarSpacer} />
        <TouchableOpacity
          style={styles.topTextBtn}
          onPress={() => openEditProfile('main')}
          activeOpacity={0.7}
          accessibilityRole="button"
          accessibilityLabel="Edit Profil"
        >
          <Text style={styles.topEditText}>Edit</Text>
        </TouchableOpacity>
      </View>

      <ScrollView
        contentContainerStyle={[
          styles.scrollContent,
          { paddingBottom: Math.max(insets.bottom + 88, 100) },
        ]}
        showsVerticalScrollIndicator={false}
      >
        {/* ── Hero Profil Lega (ketuk untuk membuka Profil Saya) ─────────── */}
        <TouchableOpacity
          style={styles.heroIdentity}
          activeOpacity={0.82}
          onPress={handleOpenMyProfile}
          accessibilityRole="button"
          accessibilityLabel="Buka halaman profil saya"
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
              {e2eeStatus === 'ready' ? 'E2EE Aktif' : `E2EE: ${e2eeStatus}`}
            </Text>
          </View>
        </TouchableOpacity>

        {/* ── Seksi 1: Profil, Star & Koneksi ────────────────────────────── */}
        <GroupedSection style={styles.firstSection}>
          <GroupedRow
            icon="user"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title="Profil Saya"
            subtitle="Lihat tampilan profil & tautan kontak"
            onPress={handleOpenMyProfile}
          />
          {starBalance !== null ? (
            <GroupedRow
              icon="star"
              iconColor={colors.colorWarning}
              iconBg={colors.tintWarning10}
              title="Saldo Star"
              value={formatStars(starBalance)}
              valueColor={colors.accentPrimary}
              onPress={() => navigation.navigate('Stars')}
            />
          ) : null}
          {liveEnabled ? (
            <GroupedRow
              icon="video"
              iconColor={colors.accentPrimary}
              iconBg={colors.tintAccent10}
              title="Manajemen Live Streaming"
              subtitle="Sesi aktif, jeda, slot & laporan per Host"
              onPress={() => navigation.navigate('LiveManagement')}
            />
          ) : null}
          <GroupedRow
            icon="users"
            iconColor={colors.colorPurple}
            iconBg={colors.tintPurple10}
            title="Teman & Permintaan"
            badge={pendingCount > 0 ? pendingCount : undefined}
            value={pendingCount === 0 ? `${friends.length} teman` : undefined}
            onPress={() => navigation.navigate('FriendsList')}
            isLast
          />
        </GroupedSection>

        {/* ── Seksi 2: Privasi & Keamanan ────────────────────────────────── */}
        <GroupedSection title="Privasi & Keamanan">
          <GroupedRow
            icon="lock"
            iconColor={colors.colorPurple}
            iconBg={colors.tintPurple10}
            title="Privasi Interaksi"
            value={user?.is_private_account ? 'Privat' : 'Publik'}
            onPress={() => openEditProfile('privacy')}
          />
          <GroupedRow
            icon="laptop"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title="Perangkat Tertaut"
            subtitle="Kelola perangkat yang mengakses akun"
            onPress={() => setIsLinkedDevicesVisible(true)}
          />
          <GroupedRow
            icon="key"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title="Transfer Kunci"
            subtitle="Bagikan kunci enkripsi lewat QR atau kode"
            onPress={() => setIsDeviceTransferVisible(true)}
          />
          <GroupedRow
            icon="shield"
            iconColor={colors.colorOnline}
            iconBg={colors.tintSuccess10}
            title="Kunci & Keamanan E2EE"
            value={e2eeStatus === 'ready' ? 'Aman' : e2eeStatus}
            valueColor={e2eeStatus === 'ready' ? colors.colorOnline : colors.colorWarning}
            onPress={() => setIsE2EEKeysVisible(true)}
            isLast={!googleAvailable}
          />
          {googleAvailable ? (
            <GroupedRow
              icon="globe"
              iconColor={colors.textSecondary}
              iconBg={colors.bgInput}
              title="Akun Google"
              subtitle={googleSubtitle}
              onPress={handleLinkGoogle}
              isLast
            />
          ) : null}
        </GroupedSection>

        {/* ── Seksi 3: Preferensi ────────────────────────────────────────── */}
        <GroupedSection title="Preferensi">
          <GroupedRow
            icon="contrast"
            iconColor={colors.accentPrimary}
            iconBg={colors.tintAccent10}
            title="Tampilan"
            value={themeValue}
            onPress={handlePickTheme}
          />
          <GroupedRow
            icon="bell"
            iconColor={colors.colorWarning}
            iconBg={colors.tintWarning10}
            title="Notifikasi & Suara"
            subtitle="FCM v1, nada dering & hening"
            onPress={() => setIsNotificationsVisible(true)}
          />
          <GroupedRow
            icon="storage"
            iconColor={colors.colorOnline}
            iconBg={colors.tintSuccess10}
            title="Penyimpanan & Data"
            subtitle="Database lokal & cache media"
            onPress={() => setIsStorageVisible(true)}
            isLast
          />
        </GroupedSection>

        {/* ── Seksi 4: Info & Legal ──────────────────────────────────────── */}
        <GroupedSection title="Info & Legal">
          <GroupedRow
            icon="info"
            iconColor={colors.textSecondary}
            iconBg={colors.bgInput}
            title="Tentang WuzzChat"
            onPress={() => setIsAboutVisible(true)}
          />
          <GroupedRow
            icon="file"
            iconColor={colors.textSecondary}
            iconBg={colors.bgInput}
            title="Kebijakan Privasi"
            onPress={() => void safeOpenUrl(LEGAL_URLS.privacy)}
          />
          <GroupedRow
            icon="file"
            iconColor={colors.textSecondary}
            iconBg={colors.bgInput}
            title="Syarat Layanan"
            onPress={() => void safeOpenUrl(LEGAL_URLS.terms)}
            isLast
          />
        </GroupedSection>

        {/* ── Seksi 5: Akun ──────────────────────────────────────────────── */}
        <GroupedSection title="Akun">
          <GroupedRow
            icon="exit"
            title={isLoggingOut ? 'Sedang keluar…' : 'Keluar Akun'}
            onPress={handleLogout}
            isLoading={isLoggingOut}
            showChevron={false}
            destructive
          />
          <GroupedRow
            icon="trash"
            title="Hapus Akun"
            subtitle="Hapus akun dan semua data secara permanen"
            onPress={() => setIsDeleteAccountVisible(true)}
            showChevron={false}
            destructive
            isLast
          />
        </GroupedSection>

        {/* Footer */}
        <View style={styles.footer}>
          <Text style={styles.footerBrand}>WuzzChat</Text>
          <Text style={styles.footerTagline}>Chat, grup, dan panggilan suara</Text>
          <Text style={styles.footerVersion}>
            v{appVersion.version} (Build {appVersion.buildNumber}) · Aurora Build
          </Text>
          <TouchableOpacity onPress={handleCheckUpdate} disabled={isCheckingUpdate} hitSlop={8}>
            <Text style={styles.footerUpdateLink}>
              {isCheckingUpdate ? 'Memeriksa...' : 'Cek pembaruan'}
            </Text>
          </TouchableOpacity>
        </View>
      </ScrollView>

      {/* ── Modals ──────────────────────────────────────────────────────── */}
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
