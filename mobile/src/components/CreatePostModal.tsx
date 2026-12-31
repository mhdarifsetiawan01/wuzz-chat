/**
 * WuzzChat Mobile UI — CreatePostModal
 * Milestone M-Mobile-9.3
 * 
 * Features:
 * - 1,000 character limit with live color-coded counter (normal, warning, error)
 * - Media attachment from Camera or Gallery (up to 4 photos)
 * - Seamless integration with mediaApi.uploadMedia
 * - Admin controls for wuzz_admin: Sticky Pinning & Post Type (Announcement, Article, Sponsored)
 * - Strict Double-Submit prevention & error resilient feedback
 */

import * as ImagePicker from 'expo-image-picker';
import React, { useState } from 'react';
import {
  ActivityIndicator,
  Image,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { mediaApi } from '../api/media';
import { cleanupTempImageUri, prepareImageForUpload } from '../services/imagePrep';
import { CreateFeedPostRequest, FeedPostType } from '../api/types';
import { useAuth, useFeed } from '../context';
import { radius, spacing, useTheme, useThemedStyles, ColorTokens } from '../theme';
import { IconText } from './IconText';
import { Icon } from './Icon';
import { Avatar } from './Avatar';
import { showAlert } from '../services/dialog';
import { useI18n, type TranslationKey } from '../i18n';

export interface CreatePostModalProps {
  visible: boolean;
  onClose: () => void;
  onPostCreated?: () => void;
}

interface LocalMediaItem {
  uri: string;
  fileName?: string;
  mimeType?: string;
}

const MAX_CHARS = 1000;
const MAX_MEDIA = 4;

const POST_TYPES: { type: FeedPostType; labelKey: TranslationKey; icon: string }[] = [
  { type: 'standard', labelKey: 'feed.create.typeStandard', icon: '📝' },
  { type: 'announcement', labelKey: 'feed.create.typeAnnouncement', icon: '📢' },
  { type: 'article', labelKey: 'feed.create.typeArticle', icon: '📰' },
  { type: 'sponsored', labelKey: 'feed.create.typeSponsored', icon: '⭐' },
];

export const CreatePostModal: React.FC<CreatePostModalProps> = ({
  visible,
  onClose,
  onPostCreated,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { user } = useAuth();
  const { createPost } = useFeed();

  const [content, setContent] = useState('');
  const [mediaList, setMediaList] = useState<LocalMediaItem[]>([]);
  const [postType, setPostType] = useState<FeedPostType>('standard');
  const [isPinned, setIsPinned] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const isAdmin = user?.system_role === 'wuzz_admin';

  const resetForm = () => {
    setContent('');
    setMediaList([]);
    setPostType('standard');
    setIsPinned(false);
    setIsSubmitting(false);
  };

  const handleClose = () => {
    if (isSubmitting) return;
    resetForm();
    onClose();
  };

  const handlePickGallery = async () => {
    if (mediaList.length >= MAX_MEDIA) {
      showAlert(t('feed.create.mediaLimitTitle'), t('feed.create.mediaLimitBody', { max: MAX_MEDIA }));
      return;
    }

    try {
      const permission = await ImagePicker.requestMediaLibraryPermissionsAsync();
      if (!permission.granted) {
        showAlert(t('feed.create.permDeniedTitle'), t('feed.create.permGalleryBody'));
        return;
      }

      const result = await ImagePicker.launchImageLibraryAsync({
        mediaTypes: ['images'],
        allowsMultipleSelection: true,
        selectionLimit: MAX_MEDIA - mediaList.length,
        quality: 0.8,
        exif: false,
      });

      if (!result.canceled && result.assets && result.assets.length > 0) {
        const newItems: LocalMediaItem[] = result.assets.map((asset) => ({
          uri: asset.uri,
          fileName: asset.fileName || `feed_${Date.now()}.jpg`,
          mimeType: asset.mimeType || 'image/jpeg',
        }));
        setMediaList((prev) => [...prev, ...newItems].slice(0, MAX_MEDIA));
      }
    } catch (err) {
      console.warn('[CreatePostModal] Error picking image:', err);
      showAlert(t('chats.recent.pinFailedTitle'), t('feed.create.galleryErrorBody'));
    }
  };

  const handleLaunchCamera = async () => {
    if (mediaList.length >= MAX_MEDIA) {
      showAlert(t('feed.create.mediaLimitTitle'), t('feed.create.mediaLimitBody', { max: MAX_MEDIA }));
      return;
    }

    try {
      const permission = await ImagePicker.requestCameraPermissionsAsync();
      if (!permission.granted) {
        showAlert(t('feed.create.permDeniedTitle'), t('feed.create.permCameraBody'));
        return;
      }

      const result = await ImagePicker.launchCameraAsync({
        mediaTypes: ['images'],
        quality: 0.8,
        exif: false,
      });

      if (!result.canceled && result.assets && result.assets.length > 0) {
        const asset = result.assets[0];
        setMediaList((prev) => [
          ...prev,
          {
            uri: asset.uri,
            fileName: asset.fileName || `feed_${Date.now()}.jpg`,
            mimeType: asset.mimeType || 'image/jpeg',
          },
        ]);
      }
    } catch (err) {
      console.warn('[CreatePostModal] Error launching camera:', err);
      showAlert(t('chats.recent.pinFailedTitle'), t('feed.create.cameraErrorBody'));
    }
  };

  const handleRemoveMedia = (index: number) => {
    setMediaList((prev) => prev.filter((_, idx) => idx !== index));
  };

  const handleSubmit = async () => {
    const trimmed = content.trim();
    if (!trimmed) {
      showAlert(t('feed.create.emptyTitle'), t('feed.create.emptyBody'));
      return;
    }

    if (trimmed.length > MAX_CHARS) {
      showAlert(t('feed.create.tooLongTitle'), t('feed.create.tooLongBody', { max: MAX_CHARS }));
      return;
    }

    setIsSubmitting(true);
    let publishing = false;

    try {
      // 1. Kompres, hapus EXIF/GPS & upload media files if any
      const uploadedUrls: string[] = [];
      for (const item of mediaList) {
        const prepared = await prepareImageForUpload(item.uri, {
          fileName: item.fileName,
          mimeType: item.mimeType,
          profile: 'feed',
        });
        try {
          const uploadRes = await mediaApi.uploadMedia(
            prepared.uri,
            prepared.fileName,
            prepared.mimeType,
            undefined,
            isAdmin && postType === 'announcement' ? 'official' : 'feed'
          );
          if (uploadRes?.url) {
            uploadedUrls.push(uploadRes.url);
          }
        } finally {
          await cleanupTempImageUri(item.uri, prepared.uri);
        }
      }

      // 2. Prepare payload
      const payload: CreateFeedPostRequest = {
        content: trimmed,
        media_urls: uploadedUrls,
        post_type: isAdmin ? postType : 'standard',
        is_pinned: isAdmin ? isPinned : false,
      };

      publishing = true;
      const created = await createPost(payload);
      if (!created) return;

      resetForm();
      onClose();
      onPostCreated?.();
    } catch (err: any) {
      if (publishing && (err?.status === 0 || err?.status === 408 || err?.status >= 500)) {
        showAlert(t('feed.create.unconfirmedTitle'), t('feed.create.unconfirmedBody'));
        return;
      }
      showAlert(
        t('feed.create.publishFailedTitle'),
        err?.message || t('feed.create.publishFailedBody')
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  const remainingChars = MAX_CHARS - content.length;
  const isCharWarning = remainingChars <= 100 && remainingChars > 0;
  const isCharLimitReached = remainingChars <= 0;

  if (!visible) return null;
  return (
    <Modal
      statusBarTranslucent
      visible={visible}
      animationType="slide"
      transparent={true}
      onRequestClose={handleClose}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
        style={styles.overlay}
      >
        <Pressable style={styles.backdrop} onPress={handleClose} />

        <View style={[styles.modalCard, { paddingBottom: Math.max(insets.bottom, 16) }]}>
          {/* Header */}
          <View style={styles.header}>
            <TouchableOpacity onPress={handleClose} disabled={isSubmitting} style={styles.closeBtn}>
              <Text style={styles.closeText}>{t('common.cancel')}</Text>
            </TouchableOpacity>

            <Text style={styles.headerTitle}>{t('feed.create.title')}</Text>

            <TouchableOpacity
              onPress={handleSubmit}
              disabled={isSubmitting || !content.trim()}
              style={[
                styles.submitBtn,
                (!content.trim() || isSubmitting) && styles.submitBtnDisabled,
              ]}
            >
              {isSubmitting ? (
                <ActivityIndicator size="small" color="#ffffff" />
              ) : (
                <Text style={styles.submitText}>{t('common.send')}</Text>
              )}
            </TouchableOpacity>
          </View>

          <ScrollView
            style={styles.scrollContent}
            keyboardShouldPersistTaps="handled"
            showsVerticalScrollIndicator={false}
          >
            {/* Author Row */}
            <View style={styles.authorRow}>
              <Avatar
                name={user?.display_name || user?.username || 'User'}
                avatarUrl={user?.avatar_url}
                size={44}
                shape="circle"
              />
              <View style={styles.authorMeta}>
                <Text style={styles.authorName}>
                  {user?.display_name || user?.username || 'Pengguna'}
                </Text>
                {isAdmin && (
                  <View style={styles.adminBadge}>
                    <IconText style={styles.adminBadgeText}>🛡️ Wuzz Admin</IconText>
                  </View>
                )}
              </View>
            </View>

            {/* Admin Controls */}
            {isAdmin && (
              <View style={styles.adminControlCard}>
                <View style={styles.adminControlHeader}>
                  <IconText style={styles.adminControlTitle}>{t('feed.create.adminSettings')}</IconText>
                </View>

                {/* Sticky Pin Toggle */}
                <View style={styles.settingRow}>
                  <View style={styles.settingLabelCol}>
                    <Text style={styles.settingLabel}>{t('feed.create.stickyPinTitle')}</Text>
                    <Text style={styles.settingSubLabel}>
                      {t('feed.create.stickyPinSub')}
                    </Text>
                  </View>
                  <Switch
                    value={isPinned}
                    onValueChange={setIsPinned}
                    trackColor={{ false: colors.borderDefault, true: colors.accentPrimary }}
                    thumbColor="#ffffff"
                  />
                </View>

                {/* Post Type Selector */}
                <Text style={styles.typeSelectorLabel}>{t('feed.create.postTypeLabel')}</Text>
                <View style={styles.typeSelectorRow}>
                  {POST_TYPES.map((pt) => {
                    const isSelected = postType === pt.type;
                    return (
                      <TouchableOpacity
                        key={pt.type}
                        onPress={() => setPostType(pt.type)}
                        style={[
                          styles.typeChip,
                          isSelected && styles.typeChipSelected,
                        ]}
                      >
                        <IconText style={styles.typeChipIcon}>{pt.icon}</IconText>
                        <Text
                          style={[
                            styles.typeChipText,
                            isSelected && styles.typeChipTextSelected,
                          ]}
                        >
                          {t(pt.labelKey)}
                        </Text>
                      </TouchableOpacity>
                    );
                  })}
                </View>
              </View>
            )}

            {/* Content Input */}
            <TextInput
              style={styles.textInput}
              placeholder={t('feed.create.placeholder')}
              placeholderTextColor={colors.textMuted}
              multiline
              maxLength={MAX_CHARS}
              value={content}
              onChangeText={setContent}
              textAlignVertical="top"
              autoFocus
            />

            {/* Attached Media Thumbnails */}
            {mediaList.length > 0 && (
              <View style={styles.mediaContainer}>
                {mediaList.map((item, index) => (
                  <View key={index} style={styles.mediaThumbnailWrapper}>
                    <Image source={{ uri: item.uri }} style={styles.mediaThumbnail} />
                    <TouchableOpacity
                      style={styles.removeMediaBtn}
                      onPress={() => handleRemoveMedia(index)}
                      activeOpacity={0.8}
                    >
                      <Icon name="close" size={12} color="#ffffff" />
                    </TouchableOpacity>
                  </View>
                ))}
              </View>
            )}
          </ScrollView>

          {/* Bottom Toolbar & Character Counter */}
          <View style={styles.bottomBar}>
            <View style={styles.mediaButtonsRow}>
              <TouchableOpacity
                style={styles.iconBtn}
                onPress={handlePickGallery}
                disabled={mediaList.length >= MAX_MEDIA || isSubmitting}
              >
                <IconText style={styles.iconBtnText}>🖼️</IconText>
                <Text style={styles.iconBtnLabel}>Galeri</Text>
              </TouchableOpacity>

              <TouchableOpacity
                style={styles.iconBtn}
                onPress={handleLaunchCamera}
                disabled={mediaList.length >= MAX_MEDIA || isSubmitting}
              >
                <IconText style={styles.iconBtnText}>📷</IconText>
                <Text style={styles.iconBtnLabel}>Kamera</Text>
              </TouchableOpacity>

              {mediaList.length > 0 && (
                <Text style={styles.mediaCountBadge}>
                  {mediaList.length}/{MAX_MEDIA} foto
                </Text>
              )}
            </View>

            <View style={styles.counterWrapper}>
              <Text
                style={[
                  styles.charCounter,
                  isCharWarning && styles.charCounterWarning,
                  isCharLimitReached && styles.charCounterError,
                ]}
              >
                {content.length}/{MAX_CHARS}
              </Text>
            </View>
          </View>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  overlay: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  backdrop: {
    ...StyleSheet.absoluteFill,
    backgroundColor: 'rgba(15, 23, 42, 0.55)',
  },
  modalCard: {
    backgroundColor: colors.bgSurface,
    borderTopLeftRadius: 28,
    borderTopRightRadius: 28,
    maxHeight: '90%',
    paddingTop: 16,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: -4 },
    shadowOpacity: 0.15,
    shadowRadius: 16,
    elevation: 20,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 20,
    paddingBottom: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderDefault,
  },
  closeBtn: {
    paddingVertical: 6,
    paddingHorizontal: 8,
  },
  closeText: {
    fontSize: 15,
    color: colors.textSecondary,
    fontWeight: '600',
  },
  headerTitle: {
    fontSize: 17,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  submitBtn: {
    backgroundColor: colors.accentFill,
    paddingHorizontal: 16,
    paddingVertical: 7,
    borderRadius: 20,
    minWidth: 64,
    alignItems: 'center',
  },
  submitBtnDisabled: {
    opacity: 0.45,
  },
  submitText: {
    color: '#ffffff',
    fontSize: 14,
    fontWeight: '700',
  },
  scrollContent: {
    paddingHorizontal: 20,
    paddingTop: 16,
  },
  authorRow: {
    flexDirection: 'row',
    alignItems: 'center',
    marginBottom: 16,
  },
  authorMeta: {
    marginLeft: 12,
  },
  authorName: {
    fontSize: 15,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  adminBadge: {
    backgroundColor: colors.tintAccent10,
    paddingHorizontal: 8,
    paddingVertical: 2,
    borderRadius: 12,
    alignSelf: 'flex-start',
    marginTop: 3,
    borderWidth: 1,
    borderColor: colors.tintAccent30,
  },
  adminBadgeText: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.colorInfoText,
  },
  adminControlCard: {
    backgroundColor: colors.bgBase,
    borderRadius: 16,
    padding: 12,
    marginBottom: 16,
    borderWidth: 1,
    borderColor: colors.borderDefault,
  },
  adminControlHeader: {
    marginBottom: 8,
  },
  adminControlTitle: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.textSecondary,
    textTransform: 'uppercase',
    letterSpacing: 0.5,
  },
  settingRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingVertical: 6,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderDefault,
    marginBottom: 8,
  },
  settingLabelCol: {
    flex: 1,
    paddingRight: 12,
  },
  settingLabel: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  settingSubLabel: {
    fontSize: 11,
    color: colors.textSecondary,
    marginTop: 2,
  },
  typeSelectorLabel: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.textPrimary,
    marginBottom: 6,
  },
  typeSelectorRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  typeChip: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bgSurface,
    borderWidth: 1,
    borderColor: colors.borderStrong,
    borderRadius: 12,
    paddingHorizontal: 10,
    paddingVertical: 6,
    gap: 4,
  },
  typeChipSelected: {
    backgroundColor: colors.tintAccent10,
    borderColor: colors.accentPrimary,
  },
  typeChipIcon: {
    fontSize: 12,
  },
  typeChipText: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  typeChipTextSelected: {
    color: colors.accentPrimary,
    fontWeight: '700',
  },
  textInput: {
    fontSize: 16,
    lineHeight: 24,
    color: colors.textPrimary,
    minHeight: 130,
    paddingTop: 4,
  },
  mediaContainer: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 10,
    marginVertical: 12,
  },
  mediaThumbnailWrapper: {
    position: 'relative',
    width: 76,
    height: 76,
    borderRadius: 14,
    overflow: 'hidden',
  },
  mediaThumbnail: {
    width: '100%',
    height: '100%',
    borderRadius: 14,
  },
  removeMediaBtn: {
    position: 'absolute',
    top: 4,
    right: 4,
    backgroundColor: 'rgba(15, 23, 42, 0.75)',
    width: 20,
    height: 20,
    borderRadius: 10,
    alignItems: 'center',
    justifyContent: 'center',
  },
  bottomBar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 20,
    paddingTop: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.borderDefault,
  },
  mediaButtonsRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 16,
  },
  iconBtn: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    paddingVertical: 6,
  },
  iconBtnText: {
    fontSize: 18,
  },
  iconBtnLabel: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textSecondary,
  },
  mediaCountBadge: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.accentPrimary,
    marginLeft: 4,
  },
  counterWrapper: {},
  charCounter: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.textMuted,
  },
  charCounterWarning: {
    color: colors.colorWarning,
    fontWeight: '700',
  },
  charCounterError: {
    color: colors.colorError,
    fontWeight: '700',
  },
});
