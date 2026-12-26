import { appConfigStore, useFollowContactEnabled } from '../services/appConfigStore';
import { ContactPrivacyEditor } from './follow/ContactPrivacyEditor';
/**
 * WuzzChat Mobile UI - EditProfileModal Component
 * Layar penuh bergaya Telegram modern untuk memperbarui profil:
 *  - Layar Utama: Avatar, Nama Tampilan, Bio (input inline ringan), Username, dan pintu sub-halaman.
 *  - Sub-halaman Info & Tautan Sosial: Pekerjaan, Lokasi, Website, IG, YouTube, LinkedIn, TikTok.
 *  - Sub-halaman Privasi Interaksi: Akun Privat, kebijakan DM, dan kebijakan Panggilan.
 */

import React, { useEffect, useMemo, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import * as Clipboard from 'expo-clipboard';
import * as ImagePicker from 'expo-image-picker';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { authApi } from '../api/auth';
import { mediaApi } from '../api/media';
import { cleanupTempImageUri, prepareImageForUpload } from '../services/imagePrep';
import { User, UserMetadata } from '../api/types';
import { Avatar } from './Avatar';
import { Icon } from './Icon';
import type { IconName } from './icons/registry';
import { GroupedRow, GroupedSection } from './ui/GroupedList';
import {
  ColorTokens,
  radius,
  spacing,
  useTheme,
  useThemedStyles,
} from '../theme';
import { showAlert } from '../services/dialog';
import { useAuth } from '../context/AuthContext';
import { useI18n } from '../i18n';
import {
  buildProfileUpdatePayload,
  createProfileDraft,
  formatExtraInfoSummary,
  formatPrivacySummary,
  isProfileDraftDirty,
  PrivacyScope,
  ProfileDraft,
} from '../utils/profileDraft';

export type EditProfileSection = 'main' | 'extra' | 'privacy';

export interface EditProfileModalProps {
  visible: boolean;
  onClose: () => void;
  currentDisplayName: string;
  currentUsername: string;
  currentAvatarUrl?: string;
  currentBio?: string;
  currentRole?: string;
  currentIsPrivateAccount?: boolean;
  currentMetadata?: UserMetadata;
  /** Bagian awal saat modal dibuka (default 'main'). */
  initialSection?: EditProfileSection;
  onProfileUpdated: (updatedUser: User) => void;
}

interface InlineIconInputRowProps {
  icon: IconName;
  iconColor: string;
  iconBg: string;
  placeholder: string;
  value: string;
  onChangeText: (text: string) => void;
  maxLength?: number;
  autoCapitalize?: 'none' | 'sentences' | 'words' | 'characters';
  keyboardType?: 'default' | 'url';
  isLast?: boolean;
}

const InlineIconInputRow: React.FC<InlineIconInputRowProps> = ({
  icon,
  iconColor,
  iconBg,
  placeholder,
  value,
  onChangeText,
  maxLength,
  autoCapitalize = 'sentences',
  keyboardType = 'default',
  isLast = false,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);

  return (
    <View>
      <View style={styles.inlineIconRow}>
        <View style={[styles.squircleIcon, { backgroundColor: iconBg }]}>
          <Icon name={icon} size={17} color={iconColor} />
        </View>
        <TextInput
          style={styles.inlineRowInput}
          value={value}
          onChangeText={onChangeText}
          placeholder={placeholder}
          placeholderTextColor={colors.textMuted}
          maxLength={maxLength}
          autoCapitalize={autoCapitalize}
          keyboardType={keyboardType}
          autoCorrect={autoCapitalize !== 'none'}
        />
      </View>
      {!isLast ? <View style={styles.hairlineIndented} /> : null}
    </View>
  );
};

interface PrivacySegmentedProps {
  value: PrivacyScope;
  onChange: (next: PrivacyScope) => void;
}

const PrivacySegmented: React.FC<PrivacySegmentedProps> = ({ value, onChange }) => {
  const styles = useThemedStyles(makeStyles);
  return (
    <View style={styles.segmentedTrack}>
      <TouchableOpacity
        style={[styles.segmentedOption, value === 'everyone' && styles.segmentedOptionActive]}
        onPress={() => onChange('everyone')}
        activeOpacity={0.75}
        accessibilityRole="button"
        accessibilityState={{ selected: value === 'everyone' }}
      >
        <Text
          style={[
            styles.segmentedOptionText,
            value === 'everyone' && styles.segmentedOptionTextActive,
          ]}
        >
          Semua Orang
        </Text>
      </TouchableOpacity>
      <TouchableOpacity
        style={[styles.segmentedOption, value === 'friends' && styles.segmentedOptionActive]}
        onPress={() => onChange('friends')}
        activeOpacity={0.75}
        accessibilityRole="button"
        accessibilityState={{ selected: value === 'friends' }}
      >
        <Text
          style={[
            styles.segmentedOptionText,
            value === 'friends' && styles.segmentedOptionTextActive,
          ]}
        >
          Hanya Teman
        </Text>
      </TouchableOpacity>
    </View>
  );
};

export const EditProfileModal: React.FC<EditProfileModalProps> = ({
  visible,
  onClose,
  currentDisplayName,
  currentUsername,
  currentAvatarUrl = '',
  currentBio = '',
  currentRole = '',
  currentIsPrivateAccount = false,
  currentMetadata = {},
  initialSection = 'main',
  onProfileUpdated,
}) => {
  const followEnabled = useFollowContactEnabled();
  const { user } = useAuth();
  const { t } = useI18n();
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();

  const initialDraft = useMemo<ProfileDraft>(
    () =>
      createProfileDraft({
        currentDisplayName,
        currentAvatarUrl,
        currentBio,
        currentRole,
        currentIsPrivateAccount,
        currentMetadata,
      }),
    [
      currentDisplayName,
      currentAvatarUrl,
      currentBio,
      currentRole,
      currentIsPrivateAccount,
      currentMetadata,
    ]
  );

  const [draft, setDraft] = useState<ProfileDraft>(initialDraft);
  const [section, setSection] = useState<EditProfileSection>(initialSection);
  const [isUploadingAvatar, setIsUploadingAvatar] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [errorMessage, setErrorMessage] = useState('');
  const [copiedUsername, setCopiedUsername] = useState(false);

  useEffect(() => {
    if (visible) {
      setDraft(initialDraft);
      setSection(initialSection);
      setErrorMessage('');
      setCopiedUsername(false);
    }
  }, [visible, initialDraft, initialSection]);

  const isDirty = useMemo(() => isProfileDraftDirty(initialDraft, draft), [initialDraft, draft]);

  const patchDraft = <K extends keyof ProfileDraft>(key: K, value: ProfileDraft[K]) => {
    setDraft((prev) => ({ ...prev, [key]: value }));
    if (errorMessage) setErrorMessage('');
  };

  const handleRequestBackOrClose = () => {
    if (isSaving) return;
    if (section !== 'main' && initialSection === 'main') {
      setSection('main');
      return;
    }
    onClose();
  };

  const handleCopyUsername = async () => {
    if (!currentUsername) return;
    try {
      await Clipboard.setStringAsync(`@${currentUsername}`);
      setCopiedUsername(true);
      setTimeout(() => setCopiedUsername(false), 1800);
    } catch {
      // Abaikan bila clipboard gagal
    }
  };

  const handlePickAvatar = () => {
    showAlert('Ganti Foto Profil', 'Pilih sumber foto avatar Anda:', [
      { text: 'Buka Kamera', onPress: handleCameraCapture },
      { text: 'Pilih dari Galeri', onPress: handleGalleryPicker },
      { text: 'Batal', style: 'cancel' },
    ]);
  };

  const handleCameraCapture = async () => {
    try {
      const permission = await ImagePicker.requestCameraPermissionsAsync();
      if (!permission.granted) {
        showAlert('Izin Dibutuhkan', 'Izin kamera dibutuhkan untuk mengambil foto profil.');
        return;
      }

      const result = await ImagePicker.launchCameraAsync({
        mediaTypes: ['images'],
        quality: 0.85,
        allowsEditing: true,
        aspect: [1, 1],
        exif: false,
      });

      if (!result.canceled && result.assets && result.assets.length > 0) {
        await uploadAvatarFile(result.assets[0].uri);
      }
    } catch (err: any) {
      console.warn('[EditProfileModal] Camera capture error:', err);
      showAlert('Kesalahan Kamera', 'Gagal membuka kamera perangkat.');
    }
  };

  const handleGalleryPicker = async () => {
    try {
      const permission = await ImagePicker.requestMediaLibraryPermissionsAsync();
      if (!permission.granted) {
        showAlert('Izin Dibutuhkan', 'Izin galeri dibutuhkan untuk memilih foto profil.');
        return;
      }

      const result = await ImagePicker.launchImageLibraryAsync({
        mediaTypes: ['images'],
        quality: 0.85,
        allowsEditing: true,
        aspect: [1, 1],
        exif: false,
      });

      if (!result.canceled && result.assets && result.assets.length > 0) {
        await uploadAvatarFile(result.assets[0].uri);
      }
    } catch (err: any) {
      console.warn('[EditProfileModal] Gallery picker error:', err);
      showAlert('Kesalahan Galeri', 'Gagal membuka galeri foto.');
    }
  };

  const uploadAvatarFile = async (uri: string) => {
    setIsUploadingAvatar(true);
    setErrorMessage('');
    let preparedUri = uri;
    try {
      const prepared = await prepareImageForUpload(uri, {
        fileName: `avatar_${Date.now()}.jpg`,
        mimeType: 'image/jpeg',
        profile: 'avatar',
      });
      preparedUri = prepared.uri;
      const uploadRes = await mediaApi.uploadMedia(
        prepared.uri,
        prepared.fileName,
        prepared.mimeType
      );
      if (uploadRes && uploadRes.url) {
        patchDraft('avatarUrl', uploadRes.url);
      } else {
        throw new Error('Gagal mendapatkan URL media avatar.');
      }
    } catch (err: any) {
      console.warn('[EditProfileModal] Avatar upload failed:', err);
      showAlert('Upload Avatar Gagal', err?.message || 'Gagal mengunggah foto avatar.');
    } finally {
      await cleanupTempImageUri(uri, preparedUri);
      setIsUploadingAvatar(false);
    }
  };

  const handleSave = async () => {
    const trimmedName = draft.displayName.trim();
    if (!trimmedName) {
      setSection('main');
      setErrorMessage('Nama tampilan tidak boleh kosong');
      return;
    }
    if (trimmedName.length > 50) {
      setSection('main');
      setErrorMessage('Nama tampilan maksimal 50 karakter');
      return;
    }

    if (user?.is_verified && trimmedName !== currentDisplayName.trim()) {
      showAlert(t('verification.lockDialogTitle'), t('verification.lockDialogBody'), [
        { text: t('common.cancel'), style: 'cancel' },
        {
          text: t('verification.lockDialogConfirm'),
          style: 'default',
          onPress: () => {
            void executeSave();
          },
        },
      ]);
      return;
    }

    await executeSave();
  };

  const executeSave = async () => {
    setIsSaving(true);
    setErrorMessage('');

    try {
      const payload = buildProfileUpdatePayload(draft, currentMetadata, !appConfigStore.getFollowEnabled());
      const updated = await authApi.updateProfile(payload);
      onProfileUpdated(updated);
      onClose();
    } catch (err: any) {
      console.warn('[EditProfileModal] Failed to update profile:', err);
      setErrorMessage(err?.message || 'Gagal menyimpan profil. Coba lagi.');
    } finally {
      setIsSaving(false);
    }
  };

  const isStandaloneSubView = section !== 'main' && initialSection === section;
  const isNestedSubView = section !== 'main' && initialSection === 'main';

  const sectionTitles: Record<EditProfileSection, string> = {
    main: 'Edit Profil',
    extra: 'Info & Tautan',
    privacy: 'Privasi Interaksi',
  };
  const headerTitle = sectionTitles[section];

  const canSubmitSave = !isSaving && !isUploadingAvatar && isDirty;

  if (followEnabled && visible && section === 'privacy') {
    return <ContactPrivacyEditor onClose={() => initialSection === 'main' ? setSection('main') : onClose()} />;
  }

  return (
    <Modal
      visible={visible}
      animationType="slide"
      presentationStyle="fullScreen"
      statusBarTranslucent
      onRequestClose={handleRequestBackOrClose}
    >
      <View style={[styles.screen, { paddingTop: insets.top }]}>
        {/* Header di LUAR KeyboardAvoidingView agar tidak terdorong saat keyboard muncul */}
        <View style={styles.topBar}>
          {isNestedSubView ? (
            <TouchableOpacity
              style={styles.topIconBtn}
              onPress={() => setSection('main')}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Kembali ke Edit Profil"
            >
              <Icon name="back" size={23} color={colors.textPrimary} />
            </TouchableOpacity>
          ) : (
            <TouchableOpacity
              style={styles.topTextBtn}
              onPress={onClose}
              disabled={isSaving}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Batal"
            >
              <Text style={styles.cancelText}>Batal</Text>
            </TouchableOpacity>
          )}

          <Text style={styles.topTitle} numberOfLines={1}>
            {headerTitle}
          </Text>

          {isNestedSubView ? (
            <TouchableOpacity
              style={styles.topTextBtn}
              onPress={() => setSection('main')}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Selesai"
            >
              <Text style={styles.saveText}>Selesai</Text>
            </TouchableOpacity>
          ) : (
            <TouchableOpacity
              style={styles.topTextBtn}
              onPress={handleSave}
              disabled={!canSubmitSave}
              activeOpacity={0.7}
              accessibilityRole="button"
              accessibilityLabel="Simpan Perubahan"
            >
              {isSaving ? (
                <ActivityIndicator size="small" color={colors.accentPrimary} />
              ) : (
                <Text
                  style={[
                    styles.saveText,
                    !canSubmitSave && styles.saveTextDisabled,
                  ]}
                >
                  Simpan
                </Text>
              )}
            </TouchableOpacity>
          )}
        </View>

        {/* Konten Scrollable di dalam KeyboardAvoidingView */}
        <KeyboardAvoidingView
          style={styles.kav}
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        >
          <ScrollView
            style={styles.scrollView}
            contentContainerStyle={[
              styles.scrollContent,
              { paddingBottom: Math.max(insets.bottom + 28, 36) },
            ]}
            showsVerticalScrollIndicator={false}
            keyboardShouldPersistTaps="handled"
          >
            {errorMessage ? (
              <View style={styles.errorBanner}>
                <Icon name="alert" size={16} color={colors.colorErrorText} />
                <Text style={styles.errorBannerText}>{errorMessage}</Text>
              </View>
            ) : null}

            {/* ── LAYAR UTAMA: Foto, Nama, Bio + Pintu Sub-halaman ───────── */}
            {section === 'main' ? (
              <>
                <View style={styles.avatarHero}>
                  <TouchableOpacity
                    style={styles.avatarTouchable}
                    onPress={handlePickAvatar}
                    disabled={isUploadingAvatar}
                    activeOpacity={0.82}
                    accessibilityRole="button"
                    accessibilityLabel="Ganti foto profil"
                  >
                    <View style={styles.avatarRing}>
                      <Avatar
                        name={draft.displayName || currentUsername}
                        avatarUrl={draft.avatarUrl}
                        size={92}
                        shape="circle"
                      />
                    </View>
                    {isUploadingAvatar ? (
                      <View style={styles.avatarLoadingOverlay}>
                        <ActivityIndicator size="small" color={colors.textOnAccent} />
                      </View>
                    ) : (
                      <View style={styles.cameraBadge}>
                        <Icon name="camera" size={15} color={colors.textOnAccent} />
                      </View>
                    )}
                  </TouchableOpacity>

                  <TouchableOpacity
                    onPress={handlePickAvatar}
                    disabled={isUploadingAvatar}
                    activeOpacity={0.7}
                    style={styles.changePhotoBtn}
                  >
                    <Text style={styles.changePhotoText}>
                      {isUploadingAvatar ? 'Mengunggah foto...' : 'Ganti Foto Profil'}
                    </Text>
                  </TouchableOpacity>
                </View>

                {/* Identitas Utama (Inline borderless ala Telegram) */}
                <GroupedSection
                  style={styles.firstSection}
                  footer="Kamu bisa menambahkan detail singkat seperti minat atau kesibukan."
                >
                  <View style={styles.inlineField}>
                    <Text style={styles.inlineLabel}>Nama Tampilan</Text>
                    <TextInput
                      style={styles.inlineInput}
                      value={draft.displayName}
                      onChangeText={(text) => patchDraft('displayName', text)}
                      placeholder="Masukkan nama tampilan"
                      placeholderTextColor={colors.textMuted}
                      maxLength={50}
                      returnKeyType="next"
                    />
                    {user?.is_verified ? (
                      <Text style={styles.verifEditHint}>{t('verification.editHint')}</Text>
                    ) : null}
                  </View>
                  <View style={styles.hairlineFlush} />
                  <View style={styles.inlineField}>
                    <View style={styles.inlineLabelRow}>
                      <Text style={styles.inlineLabel}>Bio</Text>
                      <Text style={styles.charCounter}>{draft.bio.length}/255</Text>
                    </View>
                    <TextInput
                      style={[styles.inlineInput, styles.bioInput]}
                      value={draft.bio}
                      onChangeText={(text) => patchDraft('bio', text)}
                      placeholder="Tulis sedikit tentang dirimu..."
                      placeholderTextColor={colors.textMuted}
                      multiline
                      maxLength={255}
                      textAlignVertical="top"
                    />
                  </View>
                </GroupedSection>

                {/* Identitas & Sub-halaman Ringkas */}
                <GroupedSection>
                  {currentUsername ? (
                    <GroupedRow
                      icon="link"
                      iconColor={colors.accentPrimary}
                      iconBg={colors.tintAccent10}
                      title="Username"
                      value={copiedUsername ? 'Disalin' : `@${currentUsername}`}
                      valueColor={copiedUsername ? colors.accentPrimary : colors.textSecondary}
                      rightElement={
                        !copiedUsername ? (
                          <Icon name="copy" size={16} color={colors.textMuted} />
                        ) : undefined
                      }
                      showChevron={false}
                      onPress={handleCopyUsername}
                    />
                  ) : null}

                  <GroupedRow
                    icon="globe"
                    iconColor={colors.colorOnline}
                    iconBg={colors.tintSuccess10}
                    title="Info & Tautan Sosial"
                    subtitle={formatExtraInfoSummary(draft)}
                    onPress={() => setSection('extra')}
                  />

                  <GroupedRow
                    icon="lock"
                    iconColor={colors.colorPurple}
                    iconBg={colors.tintPurple10}
                    title="Privasi Interaksi"
                    subtitle={formatPrivacySummary(draft)}
                    onPress={() => setSection('privacy')}
                    isLast
                  />
                </GroupedSection>
              </>
            ) : null}

            {/* ── SUB-HALAMAN: INFO TAMBAHAN & TAUTAN SOSIAL ─────────────── */}
            {section === 'extra' ? (
              <>
                <GroupedSection
                  title="Info Tambahan"
                  footer="Opsional — hanya tampil di halaman profil jika diisi."
                >
                  <InlineIconInputRow
                    icon="briefcase"
                    iconColor={colors.accentPrimary}
                    iconBg={colors.tintAccent10}
                    placeholder="Pekerjaan / Headline"
                    value={draft.role}
                    onChangeText={(v) => patchDraft('role', v)}
                    maxLength={64}
                  />
                  <InlineIconInputRow
                    icon="mapPin"
                    iconColor={colors.colorOnline}
                    iconBg={colors.tintSuccess10}
                    placeholder="Lokasi (misal: Jakarta, Indonesia)"
                    value={draft.location}
                    onChangeText={(v) => patchDraft('location', v)}
                    maxLength={64}
                  />
                  <InlineIconInputRow
                    icon="globe"
                    iconColor={colors.colorPurple}
                    iconBg={colors.tintPurple10}
                    placeholder="Website / Portofolio (https://...)"
                    value={draft.website}
                    onChangeText={(v) => patchDraft('website', v)}
                    maxLength={128}
                    autoCapitalize="none"
                    keyboardType="url"
                    isLast
                  />
                </GroupedSection>

                <GroupedSection
                  title="Tautan Media Sosial"
                  footer="Tautan yang terisi tampil sebagai chip ringkas yang bisa langsung diketuk di profilmu."
                >
                  <InlineIconInputRow
                    icon="instagram"
                    iconColor={colors.colorPurple}
                    iconBg={colors.tintPurple10}
                    placeholder="Instagram (@username)"
                    value={draft.instagram}
                    onChangeText={(v) => patchDraft('instagram', v)}
                    autoCapitalize="none"
                  />
                  <InlineIconInputRow
                    icon="youtube"
                    iconColor={colors.colorErrorText}
                    iconBg={colors.tintError10}
                    placeholder="YouTube (@channel)"
                    value={draft.youtube}
                    onChangeText={(v) => patchDraft('youtube', v)}
                    autoCapitalize="none"
                  />
                  <InlineIconInputRow
                    icon="linkedin"
                    iconColor={colors.accentPrimary}
                    iconBg={colors.tintAccent10}
                    placeholder="LinkedIn (in/username atau URL)"
                    value={draft.linkedin}
                    onChangeText={(v) => patchDraft('linkedin', v)}
                    autoCapitalize="none"
                  />
                  <InlineIconInputRow
                    icon="tiktok"
                    iconColor={colors.textPrimary}
                    iconBg={colors.bgInput}
                    placeholder="TikTok (@username)"
                    value={draft.tiktok}
                    onChangeText={(v) => patchDraft('tiktok', v)}
                    autoCapitalize="none"
                    isLast
                  />
                </GroupedSection>
              </>
            ) : null}

            {/* ── SUB-HALAMAN: PRIVASI INTERAKSI ─────────────────────────── */}
            {section === 'privacy' ? (
              <>
                <GroupedSection
                  footer={
                    isStandaloneSubView
                      ? 'Perubahan akan berlaku setelah mengetuk Simpan di kanan atas.'
                      : 'Profil tetap dapat ditemukan lewat username, namun DM dan panggilan hanya terbuka untuk teman terhubung saat aktif.'
                  }
                >
                  <View style={styles.switchRow}>
                    <View style={[styles.squircleIcon, { backgroundColor: colors.tintPurple10 }]}>
                      <Icon name="lock" size={17} color={colors.colorPurple} />
                    </View>
                    <View style={styles.switchBody}>
                      <Text style={styles.switchTitle}>Akun Privat</Text>
                      <Text style={styles.switchSubtitle}>
                        Hanya teman terhubung yang bisa mengirim pesan dan menelepon.
                      </Text>
                    </View>
                    <Switch
                      value={draft.isPrivateAccount}
                      onValueChange={(v) => patchDraft('isPrivateAccount', v)}
                      trackColor={{ false: colors.borderStrong, true: colors.accentFill }}
                      thumbColor={colors.textOnAccent}
                    />
                  </View>
                </GroupedSection>

                <GroupedSection title="Siapa yang Boleh Mengirim Pesan (DM)?">
                  <View style={styles.segmentedWrap}>
                    <PrivacySegmented
                      value={draft.allowDM}
                      onChange={(next) => patchDraft('allowDM', next)}
                    />
                  </View>
                </GroupedSection>

                <GroupedSection title="Siapa yang Boleh Menelepon Saya?">
                  <View style={styles.segmentedWrap}>
                    <PrivacySegmented
                      value={draft.allowCalls}
                      onChange={(next) => patchDraft('allowCalls', next)}
                    />
                  </View>
                </GroupedSection>
              </>
            ) : null}
          </ScrollView>
        </KeyboardAvoidingView>
      </View>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    screen: {
      flex: 1,
      backgroundColor: colors.bgBase,
    },
    topBar: {
      height: 52,
      paddingHorizontal: spacing.md,
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      backgroundColor: colors.bgBase,
      borderBottomWidth: StyleSheet.hairlineWidth,
      borderBottomColor: colors.borderSubtle,
    },
    topIconBtn: {
      minWidth: 44,
      height: 44,
      alignItems: 'flex-start',
      justifyContent: 'center',
      paddingLeft: 4,
    },
    topTextBtn: {
      minWidth: 64,
      height: 44,
      justifyContent: 'center',
      paddingHorizontal: 6,
    },
    topTitle: {
      flex: 1,
      textAlign: 'center',
      fontSize: 16.5,
      fontWeight: '700',
      color: colors.textPrimary,
      letterSpacing: -0.2,
    },
    cancelText: {
      fontSize: 15.5,
      fontWeight: '500',
      color: colors.textSecondary,
    },
    saveText: {
      fontSize: 15.5,
      fontWeight: '700',
      color: colors.accentPrimary,
      textAlign: 'right',
    },
    saveTextDisabled: {
      opacity: 0.4,
    },
    kav: {
      flex: 1,
    },
    scrollView: {
      flex: 1,
    },
    scrollContent: {
      flexGrow: 1,
    },
    errorBanner: {
      marginHorizontal: spacing.lg,
      marginTop: spacing.md,
      paddingHorizontal: spacing.md,
      paddingVertical: 10,
      borderRadius: radius.md,
      backgroundColor: colors.tintError10,
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
    },
    errorBannerText: {
      flex: 1,
      fontSize: 13,
      fontWeight: '500',
      color: colors.colorErrorText,
      lineHeight: 18,
    },
    avatarHero: {
      alignItems: 'center',
      paddingTop: spacing.xl,
      paddingBottom: spacing.sm,
    },
    avatarTouchable: {
      position: 'relative',
    },
    avatarRing: {
      padding: 3,
      borderRadius: radius.full,
      backgroundColor: colors.bgSurface,
    },
    avatarLoadingOverlay: {
      position: 'absolute',
      top: 0,
      right: 0,
      bottom: 0,
      left: 0,
      borderRadius: radius.full,
      backgroundColor: colors.bgOverlay,
      alignItems: 'center',
      justifyContent: 'center',
    },
    cameraBadge: {
      position: 'absolute',
      right: 2,
      bottom: 2,
      width: 30,
      height: 30,
      borderRadius: 15,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
      borderWidth: 2.5,
      borderColor: colors.bgBase,
    },
    changePhotoBtn: {
      marginTop: spacing.sm,
      paddingHorizontal: spacing.md,
      paddingVertical: 6,
      borderRadius: radius.sm,
    },
    changePhotoText: {
      fontSize: 14,
      fontWeight: '600',
      color: colors.accentPrimary,
    },
    firstSection: {
      marginTop: spacing.md,
    },
    inlineField: {
      paddingHorizontal: spacing.lg,
      paddingVertical: 12,
    },
    inlineLabelRow: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      marginBottom: 2,
    },
    inlineLabel: {
      fontSize: 12,
      fontWeight: '600',
      color: colors.textMuted,
      marginBottom: 2,
    },
    charCounter: {
      fontSize: 11.5,
      color: colors.textMuted,
    },
    inlineInput: {
      fontSize: 15.5,
      color: colors.textPrimary,
      paddingVertical: 2,
      lineHeight: 21,
    },
    bioInput: {
      minHeight: 54,
    },
    hairlineFlush: {
      height: StyleSheet.hairlineWidth,
      backgroundColor: colors.borderSubtle,
      marginLeft: spacing.lg,
    },
    hairlineIndented: {
      height: StyleSheet.hairlineWidth,
      backgroundColor: colors.borderSubtle,
      marginLeft: 62,
    },
    inlineIconRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 12,
      paddingHorizontal: spacing.md,
      paddingVertical: 11,
      minHeight: 52,
    },
    squircleIcon: {
      width: 34,
      height: 34,
      borderRadius: 10,
      alignItems: 'center',
      justifyContent: 'center',
      flexShrink: 0,
    },
    inlineRowInput: {
      flex: 1,
      fontSize: 15,
      color: colors.textPrimary,
      paddingVertical: 4,
    },
    switchRow: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 12,
      paddingHorizontal: spacing.md,
      paddingVertical: 14,
    },
    switchBody: {
      flex: 1,
    },
    switchTitle: {
      fontSize: 15,
      fontWeight: '600',
      color: colors.textPrimary,
      marginBottom: 2,
    },
    switchSubtitle: {
      fontSize: 12.5,
      color: colors.textSecondary,
      lineHeight: 17,
    },
    segmentedWrap: {
      padding: spacing.md,
    },
    segmentedTrack: {
      flexDirection: 'row',
      backgroundColor: colors.bgInput,
      padding: 4,
      borderRadius: radius.md,
      gap: 4,
    },
    segmentedOption: {
      flex: 1,
      paddingVertical: 9,
      paddingHorizontal: spacing.sm,
      borderRadius: 9,
      alignItems: 'center',
      justifyContent: 'center',
    },
    segmentedOptionActive: {
      backgroundColor: colors.bgSurface,
    },
    segmentedOptionText: {
      fontSize: 13.5,
      fontWeight: '600',
      color: colors.textSecondary,
    },
    segmentedOptionTextActive: {
      color: colors.accentPrimary,
      fontWeight: '700',
    },
    verifEditHint: {
      fontSize: 12,
      color: colors.colorWarning,
      marginTop: 6,
      lineHeight: 17,
    },
  });
