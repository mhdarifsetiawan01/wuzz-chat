/**
 * WuzzChat MessageActionSheet Component
 * WhatsApp-Style Contextual Bottom Action Sheet for long-pressed messages.
 * Includes Quick Emoji Reactions Bar, Quoted Reply, Copy to Clipboard, and Deletion options.
 * Conforms to frontend/DESIGN.md & WhatsApp Aurora theme.
 */

import React, { useState } from 'react';
import {
  View,
  Text,
  Modal,
  Pressable,
  TouchableOpacity,
  StyleSheet,
} from 'react-native';
import * as Clipboard from 'expo-clipboard';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Message } from '../api/types';
import { QUICK_REACTIONS } from '../constants/emojis';
import { useThemedStyles, ColorTokens } from '../theme';
import { useI18n } from '../i18n';
import { IconText } from './IconText';
import { spacing } from '../theme/spacing';
import { showAlert } from '../services/dialog';

export interface MessageActionSheetProps {
  visible: boolean;
  message: Message | null;
  isSelf: boolean;
  currentUserId?: string;
  onClose: () => void;
  onReact: (messageId: string, emoji: string) => void;
  onReply: (message: Message) => void;
  onEdit?: (message: Message) => void;
  onForward?: (message: Message) => void;
  onTogglePin?: (message: Message) => void;
  /** Dilaporkan ke moderator (hanya muncul pada pesan orang lain). */
  onReport?: (message: Message) => void;
  /** True bila Creator/Admin grup berhak menghapus pesan anggota lain untuk semua orang. */
  canModerateDelete?: boolean;
  onDelete: (messageId: string, type: 'for_me' | 'for_everyone') => void;
  isStickerFavorite?: boolean;
  stickerPackName?: string | null;
  onToggleFavoriteSticker?: (message: Message) => void;
  onViewStickerPack?: (message: Message) => void;
}

export const MessageActionSheet: React.FC<MessageActionSheetProps> = ({
  visible,
  message,
  isSelf,
  currentUserId,
  onClose,
  onReact,
  onReply,
  onEdit,
  onForward,
  onTogglePin,
  onReport,
  canModerateDelete = false,
  onDelete,
  isStickerFavorite = false,
  stickerPackName = null,
  onToggleFavoriteSticker,
  onViewStickerPack,
}) => {
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  const insets = useSafeAreaInsets();
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);

  if (!message) return null;

  // UUID-First Identity Rule
  const isSender = isSelf || (Boolean(currentUserId) && message.from === currentUserId);

  const handleSelectReaction = (emoji: string) => {
    onReact(message.id, emoji);
    onClose();
  };

  const handleReply = () => {
    onReply(message);
    onClose();
  };

  const handleCopy = async () => {
    if (message.content) {
      await Clipboard.setStringAsync(message.content);
      showAlert(t('chat.action.copiedTitle'), t('chat.action.copiedBody'));
    }
    onClose();
  };

  // Check 60 seconds window for "Delete for Everyone"
  const getRemainingDeleteSeconds = () => {
    if (!isSender) return 0;
    const msgTime = new Date(message.timestamp || message.created_at || 0).getTime();
    if (isNaN(msgTime) || msgTime === 0) return 60;
    const diffSec = Math.floor((Date.now() - msgTime) / 1000);
    return Math.max(0, 60 - diffSec);
  };

  const remainingDeleteSeconds = getRemainingDeleteSeconds();
  const canDeleteForEveryone = isSender && remainingDeleteSeconds > 0;

  // Check 15 minutes window for "Edit Message"
  const isWithinEditWindow = () => {
    if (!isSender) return false;
    const msgTime = new Date(message.timestamp || message.created_at || 0).getTime();
    if (isNaN(msgTime) || msgTime === 0) return true;
    const diffMs = Date.now() - msgTime;
    return diffMs <= 15 * 60 * 1000;
  };

  const isStickerMsg = message.media_type === 'sticker' && !message.is_deleted;
  const canEdit =
    isSender &&
    !message.is_deleted &&
    !isStickerMsg &&
    isWithinEditWindow() &&
    !message.media_url &&
    message.type !== 'audio';

  const handleTriggerDelete = (type: 'for_me' | 'for_everyone') => {
    setShowDeleteConfirm(false);
    onDelete(message.id, type);
    onClose();
  };

  const handleModalClose = () => {
    setShowDeleteConfirm(false);
    onClose();
  };

  return (
    <Modal
      visible={visible}
      transparent
      animationType="fade"
      statusBarTranslucent={true}
      onRequestClose={handleModalClose}
    >
      <Pressable style={styles.backdrop} onPress={handleModalClose}>
        <Pressable
          style={[styles.sheet, { paddingBottom: Math.max(insets.bottom, spacing.md) }]}
          onPress={(e) => e.stopPropagation()}
        >
          {showDeleteConfirm ? (
            /* WhatsApp-Style Delete Confirmation View */
            <View style={styles.deleteConfirmBox}>
              <Text style={styles.deleteConfirmTitle}>{t('chat.action.deleteTitle')}</Text>
              <Text style={styles.deleteConfirmSubtitle}>
                {isSender
                  ? t('chat.action.deleteSubSender')
                  : canModerateDelete
                  ? t('chat.action.deleteSubAdmin')
                  : t('chat.action.deleteSubSelfOnly')}
              </Text>

              {/* 1. Hapus untuk Semua Orang (Khusus Pengirim atau Moderator Grup) */}
              {isSender ? (
                <TouchableOpacity
                  style={[
                    styles.deleteOptionBtn,
                    styles.deleteForEveryoneBtn,
                    !canDeleteForEveryone && styles.deleteOptionBtnDisabled,
                  ]}
                  onPress={() => canDeleteForEveryone && handleTriggerDelete('for_everyone')}
                  disabled={!canDeleteForEveryone}
                  activeOpacity={0.7}
                >
                  <View style={styles.deleteOptionContent}>
                    <IconText style={styles.deleteOptionIcon}>📢</IconText>
                    <View style={styles.deleteOptionTextWrap}>
                      <Text
                        style={[
                          styles.deleteForEveryoneText,
                          !canDeleteForEveryone && styles.deleteTextDisabled,
                        ]}
                      >
                        {t('chat.action.deleteForEveryone')}
                      </Text>
                      {canDeleteForEveryone ? (
                        <Text style={styles.deleteCountdownText}>
                          {t('chat.action.deleteCountdown', { seconds: remainingDeleteSeconds })}
                        </Text>
                      ) : (
                        <Text style={styles.deleteExpiredText}>
                          {t('chat.action.deleteExpired')}
                        </Text>
                      )}
                    </View>
                  </View>
                </TouchableOpacity>
              ) : canModerateDelete ? (
                <TouchableOpacity
                  style={[styles.deleteOptionBtn, styles.deleteForEveryoneBtn]}
                  onPress={() => handleTriggerDelete('for_everyone')}
                  activeOpacity={0.7}
                >
                  <View style={styles.deleteOptionContent}>
                    <IconText style={styles.deleteOptionIcon}>🗑️</IconText>
                    <View style={styles.deleteOptionTextWrap}>
                      <Text style={styles.deleteForEveryoneText}>
                        {t('chat.action.deleteForEveryoneAdmin')}
                      </Text>
                      <Text style={styles.deleteCountdownText}>
                        {t('chat.action.deleteForEveryoneAdminSub')}
                      </Text>
                    </View>
                  </View>
                </TouchableOpacity>
              ) : null}

              {/* 2. Hapus untuk Saya */}
              <TouchableOpacity
                style={styles.deleteOptionBtn}
                onPress={() => handleTriggerDelete('for_me')}
                activeOpacity={0.7}
              >
                <View style={styles.deleteOptionContent}>
                  <IconText style={styles.deleteOptionIcon}>👤</IconText>
                  <View style={styles.deleteOptionTextWrap}>
                    <Text style={styles.deleteForMeText}>{t('chat.action.deleteForMe')}</Text>
                    <Text style={styles.deleteOptionSubtext}>
                      {t('chat.action.deleteForMeSub')}
                    </Text>
                  </View>
                </View>
              </TouchableOpacity>

              {/* 3. Tombol Batal */}
              <TouchableOpacity
                style={styles.cancelOptionBtn}
                onPress={() => setShowDeleteConfirm(false)}
                activeOpacity={0.7}
              >
                <Text style={styles.cancelOptionText}>{t('common.cancel')}</Text>
              </TouchableOpacity>
            </View>
          ) : (
            /* Standard Action Menu */
            <>
              {/* Top Quick Emoji Reactions Bar */}
              <View style={styles.quickReactionsRow}>
                {QUICK_REACTIONS.map((emoji) => (
                  <TouchableOpacity
                    key={emoji}
                    style={styles.quickReactionBtn}
                    onPress={() => handleSelectReaction(emoji)}
                    activeOpacity={0.6}
                  >
                    <Text style={styles.quickReactionEmoji}>{emoji}</Text>
                  </TouchableOpacity>
                ))}
              </View>

              <View style={styles.divider} />

              {/* Action Menu List */}
              <View style={styles.actionMenuList}>
                {/* 0. Sticker Favorite & View Pack */}
                {isStickerMsg && onToggleFavoriteSticker ? (
                  <TouchableOpacity
                    style={styles.actionMenuItem}
                    onPress={() => {
                      onToggleFavoriteSticker(message);
                      onClose();
                    }}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>⭐</IconText>
                    <Text style={styles.actionMenuLabel}>
                      {isStickerFavorite
                        ? t('stickers.removeFromFavorites')
                        : t('stickers.addToFavorites')}
                    </Text>
                  </TouchableOpacity>
                ) : null}

                {isStickerMsg && stickerPackName && onViewStickerPack ? (
                  <TouchableOpacity
                    style={styles.actionMenuItem}
                    onPress={() => {
                      onViewStickerPack(message);
                      onClose();
                    }}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>📦</IconText>
                    <Text style={styles.actionMenuLabel}>
                      {t('stickers.viewPack').replace('{name}', stickerPackName)}
                    </Text>
                  </TouchableOpacity>
                ) : null}

                {/* 1. Quoted Reply */}
                <TouchableOpacity
                  style={styles.actionMenuItem}
                  onPress={handleReply}
                  activeOpacity={0.7}
                >
                  <IconText style={styles.actionMenuIcon}>↩️</IconText>
                  <Text style={styles.actionMenuLabel}>{t('chat.action.reply')}</Text>
                </TouchableOpacity>

                {/* 2. Edit Message (15-min window, own text message) */}
                {canEdit && onEdit ? (
                  <TouchableOpacity
                    style={styles.actionMenuItem}
                    onPress={() => {
                      onEdit(message);
                      onClose();
                    }}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>✏️</IconText>
                    <Text style={styles.actionMenuLabel}>{t('chat.action.edit')}</Text>
                  </TouchableOpacity>
                ) : null}

                {/* 3. Forward Message */}
                {!message.is_deleted && onForward ? (
                  <TouchableOpacity
                    style={styles.actionMenuItem}
                    onPress={() => {
                      onForward(message);
                      onClose();
                    }}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>↪️</IconText>
                    <Text style={styles.actionMenuLabel}>{t('chat.action.forward')}</Text>
                  </TouchableOpacity>
                ) : null}

                {/* 4. Pin / Unpin Message */}
                {!message.is_deleted && onTogglePin ? (
                  <TouchableOpacity
                    style={styles.actionMenuItem}
                    onPress={() => {
                      onTogglePin(message);
                      onClose();
                    }}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>📌</IconText>
                    <Text style={styles.actionMenuLabel}>
                      {message.is_pinned ? t('chat.action.unpin') : t('chat.action.pin')}
                    </Text>
                  </TouchableOpacity>
                ) : null}

                {/* 5. Copy Text */}
                {message.content && !message.is_deleted && !isStickerMsg ? (
                  <TouchableOpacity
                    style={styles.actionMenuItem}
                    onPress={handleCopy}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>📋</IconText>
                    <Text style={styles.actionMenuLabel}>{t('chat.action.copy')}</Text>
                  </TouchableOpacity>
                ) : null}

                {/* 6. Report Message (pesan orang lain) */}
                {!isSender && !message.is_deleted && onReport ? (
                  <TouchableOpacity
                    style={styles.actionMenuItem}
                    onPress={() => {
                      onReport(message);
                      onClose();
                    }}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>🚩</IconText>
                    <Text style={styles.actionMenuLabel}>{t('chat.action.report')}</Text>
                  </TouchableOpacity>
                ) : null}

                {/* 7. Delete Message */}
                {!message.is_deleted ? (
                  <TouchableOpacity
                    style={[styles.actionMenuItem, styles.deleteMenuItem]}
                    onPress={() => setShowDeleteConfirm(true)}
                    activeOpacity={0.7}
                  >
                    <IconText style={styles.actionMenuIcon}>🗑️</IconText>
                    <Text style={[styles.actionMenuLabel, styles.deleteMenuLabel]}>
                      {t('chat.action.delete')}
                    </Text>
                  </TouchableOpacity>
                ) : null}
              </View>
            </>
          )}
        </Pressable>
      </Pressable>

    </Modal>
  );
};

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0, 0, 0, 0.65)',
    justifyContent: 'flex-end',
  },
  sheet: {
    backgroundColor: colors.bgCardSolid,
    borderTopLeftRadius: 20,
    borderTopRightRadius: 20,
    paddingHorizontal: spacing.md,
    paddingTop: spacing.md,
    borderTopWidth: 1,
    borderTopColor: colors.borderSubtle,
  },
  quickReactionsRow: {
    flexDirection: 'row',
    justifyContent: 'space-around',
    alignItems: 'center',
    backgroundColor: colors.bgBase,
    borderRadius: 24,
    paddingVertical: 8,
    paddingHorizontal: 6,
    marginBottom: spacing.sm,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
  },
  quickReactionBtn: {
    padding: 6,
    alignItems: 'center',
    justifyContent: 'center',
  },
  quickReactionEmoji: {
    fontSize: 26,
  },
  divider: {
    height: 1,
    backgroundColor: colors.borderSubtle,
    marginVertical: spacing.xs,
  },
  actionMenuList: {
    paddingVertical: spacing.xs,
  },
  actionMenuItem: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 12,
    paddingHorizontal: spacing.sm,
    borderRadius: 10,
    gap: 12,
  },
  actionMenuIcon: {
    fontSize: 18,
    width: 24,
    textAlign: 'center',
  },
  actionMenuLabel: {
    fontSize: 15,
    fontWeight: '500',
    color: colors.textPrimary,
  },
  deleteMenuItem: {
    marginTop: 2,
  },
  deleteMenuLabel: {
    color: colors.colorError, // Danger Red
  },
  deleteConfirmBox: {
    paddingVertical: spacing.sm,
    alignItems: 'center',
    width: '100%',
  },
  deleteConfirmTitle: {
    fontSize: 16,
    fontWeight: '700',
    color: colors.textPrimary,
    marginBottom: 6,
  },
  deleteConfirmSubtitle: {
    fontSize: 13,
    color: colors.textMuted,
    textAlign: 'center',
    marginBottom: spacing.md,
    lineHeight: 18,
    paddingHorizontal: spacing.md,
  },
  deleteOptionBtn: {
    width: '100%',
    paddingVertical: 12,
    paddingHorizontal: spacing.md,
    borderRadius: 12,
    backgroundColor: colors.bgBase,
    marginBottom: 10,
    borderWidth: 1,
    borderColor: colors.borderSubtle,
  },
  deleteOptionBtnDisabled: {
    opacity: 0.55,
    backgroundColor: colors.bgCardSolid,
  },
  deleteForEveryoneBtn: {
    borderColor: 'rgba(239, 68, 68, 0.4)',
    backgroundColor: 'rgba(239, 68, 68, 0.08)',
  },
  deleteOptionContent: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
  },
  deleteOptionIcon: {
    fontSize: 20,
    width: 28,
    textAlign: 'center',
  },
  deleteOptionTextWrap: {
    flex: 1,
  },
  deleteForEveryoneText: {
    fontSize: 14,
    fontWeight: '700',
    color: colors.colorError,
  },
  deleteForMeText: {
    fontSize: 14,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  deleteTextDisabled: {
    color: colors.textMuted,
  },
  deleteOptionSubtext: {
    fontSize: 12,
    color: colors.textMuted,
    marginTop: 2,
  },
  deleteCountdownText: {
    fontSize: 12,
    fontWeight: '600',
    color: colors.colorError,
    marginTop: 2,
  },
  deleteExpiredText: {
    fontSize: 11,
    color: colors.textMuted,
    marginTop: 2,
  },
  cancelOptionBtn: {
    width: '100%',
    paddingVertical: 12,
    alignItems: 'center',
    marginTop: 4,
  },
  cancelOptionText: {
    fontSize: 14,
    fontWeight: '600',
    color: colors.textMuted,
  },
});
