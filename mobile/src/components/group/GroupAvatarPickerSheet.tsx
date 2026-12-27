import React, { useMemo, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import * as ImagePicker from 'expo-image-picker';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { radius, spacing, useTheme } from '../../theme';
import { useI18n } from '../../i18n';
import { showAlert } from '../../services/dialog';
import { Icon } from '../Icon';
import type { IconName } from '../icons/registry';

export interface GroupAvatarPickerSheetProps {
  visible: boolean;
  /** True jika avatar saat ini adalah foto remote/lokal (bukan emoji/kosong) untuk menampilkan "Lihat Foto". */
  hasPhoto: boolean;
  /** True jika avatar saat ini ada (foto ATAU emoji:) untuk menampilkan "Hapus Foto Grup". */
  hasAnyAvatar: boolean;
  /** True jika user berhak mengubah/menghapus foto. */
  canEdit: boolean;
  busy?: boolean;
  /**
   * Jika true, dirender sebagai overlay absolut di dalam Modal induk (menghindari nested <Modal>
   * yang rawan bermasalah di iOS & sebagian ROM Android). Default false (memakai <Modal>).
   */
  inlineOverlay?: boolean;
  onClose: () => void;
  onViewPhoto?: () => void;
  onPickedUri: (uri: string) => void;
  onRemovePhoto: () => void;
}

export const GroupAvatarPickerSheet: React.FC<GroupAvatarPickerSheetProps> = ({
  visible,
  hasPhoto,
  hasAnyAvatar,
  canEdit,
  busy = false,
  inlineOverlay = false,
  onClose,
  onViewPhoto,
  onPickedUri,
  onRemovePhoto,
}) => {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const { t } = useI18n();
  const [activeAction, setActiveAction] = useState<'camera' | 'gallery' | null>(null);

  const isBusy = busy || activeAction !== null;

  const styles = useMemo(
    () =>
      StyleSheet.create({
        inlineOverlayRoot: {
          position: 'absolute',
          top: 0,
          left: 0,
          right: 0,
          bottom: 0,
          zIndex: 50,
          elevation: 50,
        },
        kav: {
          flex: 1,
          justifyContent: 'flex-end',
        },
        backdrop: {
          backgroundColor: colors.bgOverlay,
        },
        card: {
          backgroundColor: colors.bgElevated,
          borderTopLeftRadius: radius.xl,
          borderTopRightRadius: radius.xl,
          paddingTop: spacing.sm,
          paddingHorizontal: spacing.lg,
          borderTopWidth: StyleSheet.hairlineWidth,
          borderTopColor: colors.borderSubtle,
        },
        handle: {
          width: 40,
          height: 4,
          borderRadius: 2,
          backgroundColor: colors.borderStrong,
          alignSelf: 'center',
          marginBottom: spacing.md,
        },
        headerRow: {
          flexDirection: 'row',
          alignItems: 'center',
          justifyContent: 'space-between',
          marginBottom: spacing.sm,
        },
        title: {
          fontSize: 17,
          fontWeight: '700',
          color: colors.textPrimary,
        },
        closeBtn: {
          width: 32,
          height: 32,
          borderRadius: 16,
          alignItems: 'center',
          justifyContent: 'center',
          backgroundColor: colors.bgSurface,
        },
        actionRow: {
          flexDirection: 'row',
          alignItems: 'center',
          paddingVertical: 14,
          gap: spacing.md,
          borderBottomWidth: StyleSheet.hairlineWidth,
          borderBottomColor: colors.borderSubtle,
        },
        actionIconWrap: {
          width: 36,
          height: 36,
          borderRadius: 18,
          alignItems: 'center',
          justifyContent: 'center',
          backgroundColor: colors.tintAccent10,
        },
        dangerIconWrap: {
          backgroundColor: colors.tintError10,
        },
        actionLabel: {
          flex: 1,
          fontSize: 15,
          fontWeight: '600',
          color: colors.textPrimary,
        },
        dangerLabel: {
          color: colors.colorDanger,
        },
        cancelBtn: {
          marginTop: spacing.md,
          height: 46,
          borderRadius: radius.md,
          backgroundColor: colors.bgSurface,
          borderWidth: StyleSheet.hairlineWidth,
          borderColor: colors.borderSubtle,
          alignItems: 'center',
          justifyContent: 'center',
        },
        cancelText: {
          fontSize: 15,
          fontWeight: '600',
          color: colors.textPrimary,
        },
      }),
    [colors]
  );

  const handleLaunchCamera = async () => {
    if (isBusy) return;
    setActiveAction('camera');
    try {
      const perm = await ImagePicker.requestCameraPermissionsAsync();
      if (!perm.granted) {
        showAlert(t('groups.avatar.cameraPermissionTitle'), t('groups.avatar.cameraPermissionBody'));
        return;
      }
      const res = await ImagePicker.launchCameraAsync({
        mediaTypes: ['images'],
        quality: 0.85,
        allowsEditing: true,
        aspect: [1, 1],
        exif: false,
      });
      if (!res.canceled && res.assets?.[0]?.uri) {
        onClose();
        onPickedUri(res.assets[0].uri);
      }
    } catch {
      showAlert(t('groups.avatar.sheetTitle'), t('groups.avatar.cameraError'));
    } finally {
      setActiveAction(null);
    }
  };

  const handleLaunchGallery = async () => {
    if (isBusy) return;
    setActiveAction('gallery');
    try {
      const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
      if (!perm.granted) {
        showAlert(t('groups.avatar.galleryPermissionTitle'), t('groups.avatar.galleryPermissionBody'));
        return;
      }
      const res = await ImagePicker.launchImageLibraryAsync({
        mediaTypes: ['images'],
        quality: 0.85,
        allowsEditing: true,
        aspect: [1, 1],
        exif: false,
      });
      if (!res.canceled && res.assets?.[0]?.uri) {
        onClose();
        onPickedUri(res.assets[0].uri);
      }
    } catch {
      showAlert(t('groups.avatar.sheetTitle'), t('groups.avatar.galleryError'));
    } finally {
      setActiveAction(null);
    }
  };

  const renderAction = (
    icon: IconName,
    label: string,
    onPress: () => void,
    options?: { danger?: boolean; showSpinner?: boolean }
  ) => {
    const danger = Boolean(options?.danger);
    const showSpinner = Boolean(options?.showSpinner);
    return (
      <TouchableOpacity
        style={styles.actionRow}
        activeOpacity={0.75}
        disabled={isBusy}
        onPress={onPress}
      >
        <View style={[styles.actionIconWrap, danger && styles.dangerIconWrap]}>
          <Icon
            name={icon}
            size={18}
            color={danger ? colors.colorDanger : colors.accentPrimary}
          />
        </View>
        <Text style={[styles.actionLabel, danger && styles.dangerLabel]}>{label}</Text>
        {showSpinner ? <ActivityIndicator size="small" color={colors.accentPrimary} /> : null}
      </TouchableOpacity>
    );
  };

  const sheetContent = (
    <KeyboardAvoidingView
      style={styles.kav}
      behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
    >
      <Pressable
        style={[StyleSheet.absoluteFill, styles.backdrop]}
        onPress={() => {
          if (!isBusy) onClose();
        }}
      />
      <View style={[styles.card, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}>
        <View style={styles.handle} />
        <View style={styles.headerRow}>
          <Text style={styles.title}>{t('groups.avatar.sheetTitle')}</Text>
          <TouchableOpacity
            style={styles.closeBtn}
            disabled={isBusy}
            onPress={onClose}
            accessibilityLabel={t('common.cancel')}
          >
            <Icon name="close" size={18} color={colors.textSecondary} />
          </TouchableOpacity>
        </View>

        {hasPhoto && onViewPhoto
          ? renderAction('image', t('groups.avatar.viewPhoto'), () => {
              onClose();
              onViewPhoto();
            })
          : null}

        {canEdit
          ? renderAction(
              'camera',
              t('groups.avatar.takePhoto'),
              () => {
                void handleLaunchCamera();
              },
              { showSpinner: activeAction === 'camera' }
            )
          : null}

        {canEdit
          ? renderAction(
              'image',
              t('groups.avatar.chooseGallery'),
              () => {
                void handleLaunchGallery();
              },
              { showSpinner: activeAction === 'gallery' }
            )
          : null}

        {canEdit && hasAnyAvatar
          ? renderAction(
              'trash',
              t('groups.avatar.removePhoto'),
              () => {
                onClose();
                onRemovePhoto();
              },
              { danger: true }
            )
          : null}

        <TouchableOpacity
          style={styles.cancelBtn}
          activeOpacity={0.8}
          disabled={isBusy}
          onPress={onClose}
        >
          <Text style={styles.cancelText}>{t('common.cancel')}</Text>
        </TouchableOpacity>
      </View>
    </KeyboardAvoidingView>
  );

  if (inlineOverlay) {
    if (!visible) return null;
    return <View style={styles.inlineOverlayRoot}>{sheetContent}</View>;
  }

  return (
    <Modal
      visible={visible}
      transparent
      animationType="slide"
      statusBarTranslucent={true}
      onRequestClose={() => {
        if (!isBusy) onClose();
      }}
    >
      {sheetContent}
    </Modal>
  );
};
