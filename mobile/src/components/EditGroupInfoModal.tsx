/**
 * EditGroupInfoModal
 * Edit nama, deskripsi, visibilitas (publik/privat) dan @username grup.
 * Hanya dibuka untuk admin / creator. Request memakai timeout 15 detik dari apiClient;
 * tombol dikunci selama proses simpan (anti double-action).
 */

import React, { useCallback, useRef, useState } from 'react';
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
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { groupsApi } from '../api/groups';
import { GroupDetails, UpdateGroupInfoRequest } from '../api/types';
import { useTheme, useThemedStyles, ColorTokens } from '../theme';
import { useI18n } from '../i18n';
import { radius, shadows, spacing } from '../theme/spacing';
import { uploadGroupAvatarImage } from '../services/groupAvatarUpload';
import { hasGroupAvatar } from '../utils/groupAvatar';
import { Avatar } from './Avatar';
import { GroupAvatarPickerSheet } from './group';
import { Icon } from './Icon';

const GROUP_USERNAME_REGEX = /^[a-zA-Z0-9_]{3,32}$/;

export interface EditGroupInfoModalProps {
  visible: boolean;
  group: GroupDetails;
  onClose: () => void;
  /** Dipanggil setelah berhasil disimpan agar layar induk memuat ulang data. */
  onSaved: () => void;
}

interface EditGroupInfoSheetProps {
  group: GroupDetails;
  onClose: () => void;
  onSaved: () => void;
  /** Diisi true selama menyimpan agar tombol back perangkat tidak menutup modal. */
  savingRef: React.MutableRefObject<boolean>;
  /** Menutup inline avatar sheet terlebih dahulu saat tombol back perangkat ditekan. */
  closeOverlayRef: React.MutableRefObject<(() => boolean) | null>;
}

// Formulir dipasang segar setiap modal dibuka (lihat `key` di EditGroupInfoModal) dan state
// awalnya langsung berisi data grup. Dengan begitu kotak deskripsi sudah berisi teks saat pertama
// dipasang dan Android menampilkan baris pertama, bukan menggulir ke ujung teks.
const EditGroupInfoSheet: React.FC<EditGroupInfoSheetProps> = ({
  group,
  onClose,
  onSaved,
  savingRef,
  closeOverlayRef,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const [title, setTitle] = useState(group.title || '');
  const [description, setDescription] = useState(group.description || '');
  const [isPublic, setIsPublic] = useState(!!group.is_public);
  const [requireApproval, setRequireApproval] = useState(
    group.require_approval !== undefined ? Boolean(group.require_approval) : !group.is_public
  );
  const [username, setUsername] = useState(group.group_username || '');
  const [avatarMode, setAvatarMode] = useState<'keep' | 'replace' | 'remove'>('keep');
  const [pendingAvatarUri, setPendingAvatarUri] = useState<string | null>(null);
  const [showAvatarSheet, setShowAvatarSheet] = useState(false);
  const [isSaving, setIsSaving] = useState(false);

  closeOverlayRef.current = () => {
    if (showAvatarSheet) {
      if (!isSaving) setShowAvatarSheet(false);
      return true;
    }
    return false;
  };
  // Kursor awal di posisi 0; dilepas saat kotak difokuskan supaya kursor bebas dipindah.
  const [descSelection, setDescSelection] = useState<{ start: number; end: number } | undefined>({
    start: 0,
    end: 0,
  });
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  const handleClose = useCallback(() => {
    if (!isSaving) onClose();
  }, [isSaving, onClose]);

  const handleSave = useCallback(async () => {
    if (isSaving) return;
    const trimmedTitle = title.trim();
    if (!trimmedTitle) {
      setErrorMessage(t('groups.new.errorNameRequired'));
      return;
    }
    const cleanUsername = isPublic ? username.trim().replace(/^@/, '') : '';
    if (cleanUsername && !GROUP_USERNAME_REGEX.test(cleanUsername)) {
      setErrorMessage(t('groups.new.errorUsernameInvalid'));
      return;
    }

    setIsSaving(true);
    savingRef.current = true;
    setErrorMessage(null);
    try {
      let uploadedAvatarUrl: string | undefined;
      if (avatarMode === 'replace' && pendingAvatarUri) {
        uploadedAvatarUrl = await uploadGroupAvatarImage(pendingAvatarUri);
      }

      const payload: UpdateGroupInfoRequest = {
        title: trimmedTitle,
        description: description.trim(),
        is_public: isPublic,
        group_username: cleanUsername,
        require_approval: requireApproval,
      };
      if (avatarMode === 'replace' && uploadedAvatarUrl) {
        payload.avatar_url = uploadedAvatarUrl;
      } else if (avatarMode === 'remove') {
        payload.remove_avatar = true;
      }

      await groupsApi.updateGroupInfo(group.id, payload);
      onSaved();
      onClose();
    } catch (err: any) {
      console.warn('[EditGroupInfoModal] Update failed:', err);
      setErrorMessage(err?.message || t('groups.edit.saveFailed'));
    } finally {
      savingRef.current = false;
      setIsSaving(false);
    }
  }, [isSaving, title, description, isPublic, requireApproval, username, avatarMode, pendingAvatarUri, group.id, onSaved, onClose, savingRef, t]);

  const previewAvatarUrl =
    avatarMode === 'replace'
      ? pendingAvatarUri || undefined
      : avatarMode === 'remove'
        ? undefined
        : group.avatar_url || undefined;
  const previewHasAvatar = hasGroupAvatar(previewAvatarUrl);

  const canSave = !!title.trim() && !isSaving;

  return (
    <KeyboardAvoidingView
      style={styles.keyboardAvoider}
      behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
    >
      <View style={styles.backdrop}>
        <View style={[styles.sheet, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
          <View style={styles.header}>
            <Text style={styles.headerTitle}>{t('groups.edit.title')}</Text>
            <TouchableOpacity
              style={styles.closeBtn}
              onPress={handleClose}
              disabled={isSaving}
              hitSlop={{ top: 12, bottom: 12, left: 12, right: 12 }}
            >
              <Icon name="close" size={16} color={colors.textSecondary} />
            </TouchableOpacity>
          </View>

          <ScrollView
            keyboardShouldPersistTaps="handled"
            showsVerticalScrollIndicator={false}
            contentContainerStyle={styles.scrollContent}
          >
            {errorMessage ? (
              <View style={styles.errorBox}>
                <Text style={styles.errorText}>{errorMessage}</Text>
              </View>
            ) : null}

            <View style={styles.avatarSection}>
              <TouchableOpacity
                activeOpacity={0.8}
                disabled={isSaving}
                onPress={() => setShowAvatarSheet(true)}
                style={styles.avatarWrapper}
              >
                <Avatar
                  name={title.trim() || group.title || 'Grup'}
                  avatarUrl={previewAvatarUrl}
                  size={76}
                  isGroup={true}
                />
                <View style={styles.avatarCameraBadge}>
                  <Icon name="camera" size={14} color={colors.textOnAccent} />
                </View>
              </TouchableOpacity>
              <View style={styles.avatarActions}>
                <TouchableOpacity
                  style={styles.avatarActionBtn}
                  activeOpacity={0.8}
                  disabled={isSaving}
                  onPress={() => setShowAvatarSheet(true)}
                >
                  <Text style={styles.avatarActionText}>
                    {previewHasAvatar ? t('groups.avatar.changePhoto') : t('groups.avatar.addPhoto')}
                  </Text>
                </TouchableOpacity>
                {previewHasAvatar ? (
                  <TouchableOpacity
                    style={styles.avatarRemoveBtn}
                    activeOpacity={0.8}
                    disabled={isSaving}
                    onPress={() => {
                      setPendingAvatarUri(null);
                      setAvatarMode('remove');
                    }}
                  >
                    <Text style={styles.avatarRemoveText}>{t('groups.avatar.removeConfirmAction')}</Text>
                  </TouchableOpacity>
                ) : null}
              </View>
            </View>

            <View style={styles.labelRow}>
              <Text style={styles.fieldLabelInline}>{t('groups.edit.nameLabel')}</Text>
              <Text style={styles.counterText}>{title.length}/128</Text>
            </View>
            <TextInput
              style={styles.textInput}
              value={title}
              onChangeText={setTitle}
              placeholder={t('groups.edit.namePlaceholder')}
              placeholderTextColor={colors.textMuted}
              maxLength={128}
              editable={!isSaving}
            />

            <View style={[styles.labelRow, styles.fieldGap]}>
              <Text style={styles.fieldLabelInline}>{t('groups.edit.descLabel')}</Text>
              <Text style={styles.counterText}>{description.length}/500</Text>
            </View>
            <TextInput
              style={[styles.textInput, styles.textArea]}
              value={description}
              onChangeText={setDescription}
              selection={descSelection}
              onFocus={() => setDescSelection(undefined)}
              textAlignVertical="top"
              placeholder={t('groups.new.descPlaceholder')}
              placeholderTextColor={colors.textMuted}
              maxLength={500}
              multiline
              editable={!isSaving}
            />

            <View style={[styles.toggleRow, styles.fieldGap]}>
              <View style={styles.toggleInfo}>
                <Text style={styles.toggleTitle}>{isPublic ? t('groups.new.publicTitle') : t('groups.new.privateTitle')}</Text>
                <Text style={styles.toggleHint}>
                  {isPublic ? t('groups.edit.publicHint') : t('groups.edit.privateHint')}
                </Text>
              </View>
              <Switch
                value={isPublic}
                onValueChange={setIsPublic}
                disabled={isSaving}
                trackColor={{ false: colors.borderSubtle, true: colors.accentPrimary }}
                thumbColor="#ffffff"
              />
            </View>

            <View style={[styles.toggleRow, styles.fieldGap]}>
              <View style={styles.toggleInfo}>
                <Text style={styles.toggleTitle}>{t('groups.settings.requireApproval')}</Text>
                <Text style={styles.toggleHint}>
                  {requireApproval ? t('groups.edit.approvalOnHint') : t('groups.edit.approvalOffHint')}
                </Text>
              </View>
              <Switch
                value={requireApproval}
                onValueChange={setRequireApproval}
                disabled={isSaving}
                trackColor={{ false: colors.borderSubtle, true: colors.accentPrimary }}
                thumbColor="#ffffff"
              />
            </View>

            {isPublic && (
              <View style={[styles.usernameRow, styles.fieldGap]}>
                <Text style={styles.usernamePrefix}>@</Text>
                <TextInput
                  style={styles.usernameInput}
                  value={username}
                  onChangeText={(t) => setUsername(t.replace(/[^a-zA-Z0-9_@]/g, ''))}
                  placeholder={t('groups.new.usernamePlaceholder')}
                  placeholderTextColor={colors.textMuted}
                  autoCapitalize="none"
                  autoCorrect={false}
                  maxLength={33}
                  editable={!isSaving}
                />
              </View>
            )}

            <TouchableOpacity
              style={[styles.saveButton, !canSave && styles.saveButtonDisabled]}
              onPress={handleSave}
              disabled={!canSave}
              activeOpacity={0.8}
            >
              {isSaving ? (
                <ActivityIndicator size="small" color="#ffffff" />
              ) : (
                <Text style={styles.saveButtonText}>{t('common.save')}</Text>
              )}
            </TouchableOpacity>
          </ScrollView>
        </View>
      </View>

      <GroupAvatarPickerSheet
        visible={showAvatarSheet}
        inlineOverlay={true}
        hasPhoto={!!previewAvatarUrl && !previewAvatarUrl.startsWith('emoji:')}
        hasAnyAvatar={previewHasAvatar}
        canEdit={true}
        busy={isSaving}
        onClose={() => setShowAvatarSheet(false)}
        onPickedUri={(uri) => {
          setPendingAvatarUri(uri);
          setAvatarMode('replace');
        }}
        onRemovePhoto={() => {
          setPendingAvatarUri(null);
          setAvatarMode('remove');
        }}
      />
    </KeyboardAvoidingView>
  );
};

export const EditGroupInfoModal: React.FC<EditGroupInfoModalProps> = ({
  visible,
  group,
  onClose,
  onSaved,
}) => {
  const savingRef = useRef(false);
  const closeOverlayRef = useRef<(() => boolean) | null>(null);
  // Naik setiap kali modal dibuka, sehingga formulir dipasang ulang dengan data terbaru.
  const openCount = useRef(0);
  const wasVisible = useRef(false);
  if (visible && !wasVisible.current) openCount.current += 1;
  wasVisible.current = visible;

  const handleRequestClose = useCallback(() => {
    if (closeOverlayRef.current?.()) return;
    if (!savingRef.current) onClose();
  }, [onClose]);

  return (
    <Modal
      visible={visible}
      animationType="slide"
      transparent
      statusBarTranslucent
      onRequestClose={handleRequestClose}
    >
      <EditGroupInfoSheet
        key={openCount.current}
        group={group}
        onClose={onClose}
        onSaved={onSaved}
        savingRef={savingRef}
        closeOverlayRef={closeOverlayRef}
      />
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  keyboardAvoider: { flex: 1 },
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(9, 13, 22, 0.80)',
    justifyContent: 'flex-end',
  },
  sheet: {
    backgroundColor: colors.bgCardSolid,
    borderTopLeftRadius: radius.xl,
    borderTopRightRadius: radius.xl,
    maxHeight: '90%',
    ...shadows.modal,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.xl,
    paddingBottom: spacing.lg,
    borderBottomWidth: 1,
    borderBottomColor: colors.borderSubtle,
  },
  headerTitle: {
    fontSize: 17,
    fontWeight: '700',
    color: colors.textPrimary,
    letterSpacing: 0.2,
  },
  avatarSection: {
    alignItems: 'center',
    marginBottom: spacing.md,
  },
  avatarWrapper: {
    position: 'relative',
    marginBottom: spacing.sm,
  },
  avatarCameraBadge: {
    position: 'absolute',
    right: -2,
    bottom: -2,
    width: 26,
    height: 26,
    borderRadius: 13,
    backgroundColor: colors.accentPrimary,
    borderWidth: 2,
    borderColor: colors.bgCardSolid,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
  },
  avatarActionBtn: {
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    backgroundColor: colors.bgSurface,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.borderSubtle,
  },
  avatarActionText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  avatarRemoveBtn: {
    paddingHorizontal: spacing.md,
    paddingVertical: 6,
    borderRadius: radius.full,
    backgroundColor: colors.tintError10,
  },
  avatarRemoveText: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.colorDanger,
  },
  closeBtn: {
    width: 32,
    height: 32,
    borderRadius: radius.full,
    backgroundColor: colors.bgElevated,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    alignItems: 'center',
    justifyContent: 'center',
  },
  scrollContent: {
    padding: spacing.xl,
  },
  errorBox: {
    backgroundColor: colors.tintError10,
    borderWidth: 1,
    borderColor: colors.colorError,
    borderRadius: radius.md,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    marginBottom: spacing.lg,
  },
  errorText: {
    fontSize: 13,
    color: colors.colorError,
  },
  fieldLabel: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textSecondary,
    marginBottom: spacing.sm,
    letterSpacing: 0.5,
    textTransform: 'uppercase',
  },
  labelRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginBottom: spacing.sm,
  },
  fieldLabelInline: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textSecondary,
    letterSpacing: 0.5,
    textTransform: 'uppercase',
  },
  counterText: {
    fontSize: 11,
    color: colors.textMuted,
  },
  fieldGap: {
    marginTop: spacing.lg,
  },
  textInput: {
    backgroundColor: colors.bgInput,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    borderRadius: radius.md,
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
    fontSize: 15,
    color: colors.textPrimary,
  },
  textArea: {
    height: 120,
    textAlignVertical: 'top',
  },
  toggleRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  toggleInfo: {
    flex: 1,
    marginRight: spacing.md,
  },
  toggleTitle: {
    fontSize: 15,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  toggleHint: {
    fontSize: 12,
    color: colors.textSecondary,
    marginTop: 2,
  },
  usernameRow: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bgInput,
    borderWidth: 1,
    borderColor: colors.borderDefault,
    borderRadius: radius.md,
    paddingHorizontal: spacing.lg,
    height: 46,
  },
  usernamePrefix: {
    fontSize: 15,
    color: colors.accentPrimary,
    marginRight: 2,
  },
  usernameInput: {
    flex: 1,
    fontSize: 15,
    color: colors.textPrimary,
  },
  saveButton: {
    backgroundColor: colors.accentFill,
    borderRadius: radius.md,
    height: 46,
    alignItems: 'center',
    justifyContent: 'center',
    marginTop: spacing.xl,
  },
  saveButtonDisabled: {
    opacity: 0.4,
  },
  saveButtonText: {
    fontSize: 15,
    fontWeight: '700',
    color: '#ffffff',
  },
});
