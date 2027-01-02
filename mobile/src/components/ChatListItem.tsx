/**
 * WuzzChat Mobile UI - ChatListItem Component
 * WhatsApp-grade conversation list row item with unread badge and preview.
 */

import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { Conversation, Message } from '../api/types';
import type { ActiveVoiceInfo } from '../api/voice';
import { UNDECRYPTABLE_PREVIEW, isUndecryptablePlaceholder } from '../utils/undecryptable';
import { spacing, useTheme, useThemedStyles, ColorTokens, ResolvedScheme } from '../theme';
import { Icon } from './Icon';
import { IconText } from './IconText';
import { Avatar } from './Avatar';
import { VerifiedBadge } from './VerifiedBadge';
import { useAuth } from '../context';
import {
  useI18n, localizeConversationPreview, localizeGroupSystemMessage, localizeServerMessage,
  type ResolvedLanguage, type TranslateFn,
} from '../i18n';
import { parseSharedPost } from '../utils/feedShare';
import { formatChatListTime } from '../utils/dayLabel';
import { formatVoiceCardPreviewText } from '../utils/voiceSession';

interface ChatListItemProps {
  conversation: Conversation;
  onPress: (conversation: Conversation) => void;
  onLongPress?: (conversation: Conversation) => void;
  /** Cache lokal sedang didekripsi: snippet e2ee: tampil "Memuat pesan…" (bukan gembok, yang berarti gagal). */
  decrypting?: boolean;
  /** Info sesi Meeting/Podcast aktif di grup (jika ada) untuk tampilan status bergaya WhatsApp. */
  activeVoice?: ActiveVoiceInfo | null;
}

function getConversationName(conv: Conversation, t: TranslateFn): string {
  return conv.title || conv.peer_nickname || conv.name || conv.id || t('chats.item.defaultName');
}

function getMessagePreview(
  conversation: Conversation,
  t: TranslateFn,
  language: ResolvedLanguage,
  currentUserId?: string,
  decrypting = false
): string {
  const noMsgText = t('chats.item.noMessages');
  if (!conversation.last_message) {
    return noMsgText;
  }

  const isMsgObj = typeof conversation.last_message === 'object' && conversation.last_message !== null;
  const lastMsg = isMsgObj ? (conversation.last_message as Message) : null;
  const mediaUrl = lastMsg?.media_url;
  const mediaType = lastMsg?.media_type;

  const raw: string = isMsgObj
    ? lastMsg?.content || ''
    : typeof conversation.last_message === 'string'
    ? conversation.last_message
    : '';

  const senderId = lastMsg?.sender_id || conversation.last_sender_id;
  const isServerMsg = lastMsg?.type === 'system' || (senderId || lastMsg?.from) === 'server';
  if (raw && (mediaType === 'voice_room_card' || isServerMsg)) {
    const voicePreview = formatVoiceCardPreviewText(raw, {
      meeting: t('chats.item.activeMeeting'),
      podcast: t('chats.item.activePodcast'),
    });
    if (voicePreview) {
      return voicePreview.formatted;
    }
    if (mediaType === 'voice_room_card') {
      return `🎙️ ${raw}`;
    }
  }
  if (raw && isServerMsg) {
    return `${t('chat.system.sender')}: ${localizeGroupSystemMessage(raw, language)}`;
  }

  let body = '';
  if (
    mediaType === 'sticker' ||
    raw === '[Stiker]' ||
    raw === '🎭 Stiker' ||
    raw === '🎭 Sticker'
  ) {
    body = t('stickers.snippetLabel');
  } else if (
    mediaType !== 'video' &&
    (mediaType === 'audio' ||
    (mediaUrl && /\.(m4a|aac|mp3|wav|ogg|webm)$/i.test(mediaUrl)) ||
    (lastMsg?.file_name && /\.(m4a|aac|mp3|wav|ogg|webm)$/i.test(lastMsg.file_name)))
  ) {
    body = t('chats.item.voiceMessage');
  } else if (mediaType === 'video') {
    body = raw && !raw.startsWith('e2ee:') ? t('chats.item.videoCaption', { caption: raw }) : t('chats.item.video');
  } else if (mediaUrl || mediaType === 'image') {
    body = raw && !raw.startsWith('e2ee:') ? t('chats.item.photoCaption', { caption: raw }) : t('chats.item.photo');
  } else if (!raw) {
    body = noMsgText;
  } else if (raw.startsWith('e2ee:')) {
    body = decrypting ? t('chats.item.loadingMessages') : t('chats.item.encryptedMessage');
  } else if (isUndecryptablePlaceholder(raw)) {
    body = t('chats.item.undecryptable');
  } else if (parseSharedPost(raw)) {
    body = t('chats.item.communityPost');
  } else {
    body = isMsgObj ? localizeServerMessage(raw, language) : localizeConversationPreview(raw, language);
  }

  const isGroup =
    conversation.is_group === true ||
    conversation.type === 'group' ||
    conversation.type === 'subgroup' ||
    (typeof conversation.id === 'string' && (conversation.id.startsWith('grp_') || conversation.id.startsWith('sub_')));

  if (isGroup && body !== noMsgText) {
    const isSelf = Boolean(senderId && currentUserId && senderId === currentUserId);
    let senderName = '';
    if (isSelf) {
      senderName = t('common.you');
    } else {
      senderName =
        lastMsg?.nickname ||
        lastMsg?.from ||
        conversation.last_sender ||
        '';
    }
    if (senderName) {
      return `${senderName}: ${body}`;
    }
  }

  return body;
}

const ChatListItemComponent: React.FC<ChatListItemProps> = ({
  conversation,
  onPress,
  onLongPress,
  decrypting = false,
  activeVoice = null,
}) => {
  const { colors, isDark } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const { language, t } = useI18n();
  const { user } = useAuth();
  const unreadCount = conversation.unread_count || 0;
  const hasUnread = unreadCount > 0;
  const unreadMentionCount = conversation.unread_mention_count || 0;
  const hasUnreadMentions = unreadMentionCount > 0;
  const isNotifyMuted = Boolean(conversation.is_notify_muted);
  const isVoiceActive = Boolean(activeVoice && activeVoice.room?.status === 'active');
  const isVoicePodcast = activeVoice?.room?.mode === 'podcast';
  const voiceAccentColor = isVoicePodcast
    ? (isDark ? '#A78BFA' : '#7C3AED')
    : (isDark ? '#10B981' : '#059669');
  const voicePillBg = isVoicePodcast
    ? (isDark ? 'rgba(167, 139, 250, 0.18)' : 'rgba(124, 58, 237, 0.12)')
    : (isDark ? 'rgba(52, 211, 153, 0.18)' : 'rgba(16, 185, 129, 0.14)');
  const voicePillTextColor = isVoicePodcast
    ? (isDark ? '#c4b5fd' : '#6d28d9')
    : (isDark ? '#34d399' : '#047857');
  const voiceJoinedCount = Math.max(1, activeVoice?.room?.current_participants ?? 1);
  const timeFormatted = formatChatListTime(
    typeof conversation.last_message === 'object'
      ? conversation.last_message.created_at
      : conversation.updated_at,
    new Date(),
    language
  );
  const previewText = getMessagePreview(conversation, t, language, user?.id, decrypting);
  const displayName = getConversationName(conversation, t);
  const avatarUrl = conversation.avatar_url || conversation.peer_avatar_url;
  const isGroup =
    conversation.is_group === true ||
    conversation.type === 'group' ||
    conversation.type === 'subgroup' ||
    (typeof conversation.id === 'string' && (conversation.id.startsWith('grp_') || conversation.id.startsWith('sub_')));

  const isPinned = Boolean(conversation.is_pinned || conversation.pinned);

  return (
    <TouchableOpacity
      activeOpacity={0.7}
      style={styles.rowContainer}
      onPress={() => onPress(conversation)}
      onLongPress={onLongPress ? () => onLongPress(conversation) : undefined}
      delayLongPress={300}
    >
      <View style={isVoiceActive ? [styles.voiceAvatarRing, { borderColor: voiceAccentColor }] : undefined}>
        <Avatar
          name={displayName}
          avatarUrl={avatarUrl}
          size={54}
          isGroup={isGroup}
          isOnline={!isGroup && Boolean(conversation.peer_online)}
          shape="circle"
          unreadCount={0}
        />
      </View>

      <View style={styles.content}>
        <View style={styles.topRow}>
          <View style={styles.nameContainer}>
            <Text
              numberOfLines={1}
              style={[styles.name, hasUnread && styles.nameUnread]}
            >
              {displayName}
            </Text>
            {conversation.peer_is_verified && <VerifiedBadge size={14} />}
          </View>
          <Text style={[styles.time, hasUnread && styles.timeUnread]}>
            {timeFormatted}
          </Text>
        </View>

        <View style={styles.bottomRow}>
          {isVoiceActive ? (
            <View style={styles.voicePreviewRow}>
              <Icon
                name={isVoicePodcast ? 'headphones' : 'mic'}
                size={14}
                color={voiceAccentColor}
              />
              <Text style={styles.voicePreviewText} numberOfLines={1}>
                <Text style={[styles.voicePreviewMode, { color: voiceAccentColor }]}>
                  {isVoicePodcast ? t('chats.item.activePodcast') : t('chats.item.activeMeeting')}
                </Text>
                {' · '}
                {t('chats.item.voiceJoined', { count: String(voiceJoinedCount) })}
              </Text>
            </View>
          ) : (
            <IconText
              numberOfLines={1}
              style={[styles.preview, hasUnread && styles.previewUnread]}
            >
              {previewText}
            </IconText>
          )}

          <View style={styles.rightMeta}>
            {isPinned && <IconText style={styles.pinIcon}>📌</IconText>}
            {isNotifyMuted && (
              <Icon
                name="bellOff"
                size={14}
                color={colors.textMuted}
              />
            )}
            {isVoiceActive && (
              <View style={[styles.voiceCountPill, { backgroundColor: voicePillBg }]}>
                <Icon
                  name={isVoicePodcast ? 'headphones' : 'mic'}
                  size={11}
                  color={voicePillTextColor}
                />
                <Text style={[styles.voiceCountPillText, { color: voicePillTextColor }]}>
                  {voiceJoinedCount}
                </Text>
              </View>
            )}
            {hasUnreadMentions && (
              <View style={styles.mentionBadge}>
                <Text style={styles.mentionBadgeText}>
                  {unreadMentionCount > 99 ? '@99+' : `@${unreadMentionCount}`}
                </Text>
              </View>
            )}
            {hasUnread && (
              <View style={[styles.unreadBadge, isNotifyMuted && styles.unreadBadgeMuted]}>
                <Text style={[styles.unreadBadgeText, isNotifyMuted && styles.unreadBadgeTextMuted]}>
                  {unreadCount > 99 ? '99+' : String(unreadCount)}
                </Text>
              </View>
            )}
          </View>
        </View>
      </View>

      <View pointerEvents="none" style={styles.indentedDivider} />
    </TouchableOpacity>
  );
};

// Memoized: baris hanya re-render bila conversation/callback berubah
export const ChatListItem = React.memo(ChatListItemComponent);

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
  rowContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 13,
    paddingHorizontal: 18,
    backgroundColor: colors.bgSurface,
    position: 'relative',
  },
  indentedDivider: {
    position: 'absolute',
    left: 86,
    right: 0,
    bottom: 0,
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.borderSubtle,
  },
  content: {
    flex: 1,
    marginLeft: 14,
    justifyContent: 'center',
  },
  topRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: 4,
  },
  nameContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    flex: 1,
    marginRight: spacing.sm,
    gap: 4,
  },
  name: {
    fontSize: 16,
    fontWeight: '600',
    color: colors.textPrimary,
    flexShrink: 1,
    letterSpacing: -0.2,
  },
  nameUnread: {
    fontWeight: '700',
    color: colors.textPrimary,
  },
  voiceAvatarRing: {
    borderWidth: 2,
    borderColor: '#10B981',
    borderRadius: 30,
    padding: 1,
  },
  voicePreviewRow: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    marginRight: spacing.sm,
    minWidth: 0,
  },
  voicePreviewText: {
    fontSize: 14,
    lineHeight: 20,
    color: colors.textSecondary,
    flexShrink: 1,
  },
  voicePreviewMode: {
    fontWeight: '600',
  },
  time: {
    fontSize: 12,
    fontWeight: '400',
    color: colors.textMuted,
  },
  timeUnread: {
    color: isDark ? colors.accentPrimary : '#126ee3',
    fontWeight: '600',
  },
  bottomRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
  },
  rightMeta: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    flexShrink: 0,
  },
  voiceCountPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 3,
    paddingHorizontal: 7,
    paddingVertical: 2.5,
    borderRadius: 999,
  },
  voiceCountPillText: {
    fontSize: 11,
    fontWeight: '700',
  },
  mentionBadge: {
    minWidth: 24,
    height: 20,
    borderRadius: 10,
    paddingHorizontal: 6,
    backgroundColor: colors.mentionBadgeBg,
    alignItems: 'center',
    justifyContent: 'center',
  },
  mentionBadgeText: {
    fontSize: 11,
    fontWeight: '700',
    color: colors.mentionBadgeText,
    lineHeight: 14,
  },
  unreadBadge: {
    minWidth: 20,
    height: 20,
    borderRadius: 10,
    paddingHorizontal: 6,
    backgroundColor: isDark ? colors.unreadBadgeBg : '#126ee3',
    alignItems: 'center',
    justifyContent: 'center',
  },
  unreadBadgeMuted: {
    backgroundColor: colors.mutedUnreadBadgeBg,
  },
  unreadBadgeText: {
    fontSize: 11,
    fontWeight: '700',
    color: '#ffffff',
    lineHeight: 14,
  },
  unreadBadgeTextMuted: {
    color: colors.mutedUnreadBadgeText,
  },
  preview: {
    fontSize: 14,
    lineHeight: 20,
    color: colors.textSecondary,
    flex: 1,
    marginRight: spacing.sm,
  },
  previewUnread: {
    color: colors.textPrimary,
    fontWeight: '500',
  },
  pinIcon: {
    fontSize: 12,
  },
  });
};
