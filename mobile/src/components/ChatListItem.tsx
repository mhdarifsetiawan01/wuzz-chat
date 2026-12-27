/**
 * WuzzChat Mobile UI - ChatListItem Component
 * WhatsApp-grade conversation list row item with unread badge and preview.
 */

import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { Conversation, Message } from '../api/types';
import { UNDECRYPTABLE_PREVIEW, isUndecryptablePlaceholder } from '../utils/undecryptable';
import { radius, spacing, useThemedStyles, ColorTokens } from '../theme';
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

interface ChatListItemProps {
  conversation: Conversation;
  onPress: (conversation: Conversation) => void;
  onLongPress?: (conversation: Conversation) => void;
  /** Cache lokal sedang didekripsi: snippet e2ee: tampil "Memuat pesan…" (bukan gembok, yang berarti gagal). */
  decrypting?: boolean;
  hasActiveVoice?: boolean;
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
  if (raw && (lastMsg?.type === 'system' || (senderId || lastMsg?.from) === 'server')) {
    return `${t('chat.system.sender')}: ${localizeGroupSystemMessage(raw, language)}`;
  }

  let body = '';
  if (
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
  hasActiveVoice = false,
}) => {
  const styles = useThemedStyles(makeStyles);
  const { language, t } = useI18n();
  const { user } = useAuth();
  const unreadCount = conversation.unread_count || 0;
  const hasUnread = unreadCount > 0;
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
      style={[styles.rowContainer, hasUnread && styles.rowUnread]}
      onPress={() => onPress(conversation)}
      onLongPress={onLongPress ? () => onLongPress(conversation) : undefined}
      delayLongPress={300}
    >
      <View style={hasActiveVoice ? styles.voiceAvatarRing : undefined}>
        <Avatar
          name={displayName}
          avatarUrl={avatarUrl}
          size={54}
          isGroup={isGroup}
          isOnline={!isGroup && Boolean(conversation.peer_online)}
          shape="circle"
          unreadCount={unreadCount}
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
            {isGroup && (
              <View style={styles.groupTypeTag}>
                <Text style={styles.groupTypeTagText}>{t('chats.item.groupTag')}</Text>
              </View>
            )}
            {hasActiveVoice && (
              <View style={styles.voiceAudioTag}>
                <Text style={styles.voiceAudioTagText}>AUDIO</Text>
              </View>
            )}
          </View>
          <Text style={[styles.time, hasUnread && styles.timeUnread]}>
            {timeFormatted}
          </Text>
        </View>

        <View style={styles.bottomRow}>
          <IconText
            numberOfLines={1}
            style={[styles.preview, hasUnread && styles.previewUnread]}
          >
            {previewText}
          </IconText>

          {isPinned && <IconText style={styles.pinIcon}>📌</IconText>}
        </View>
      </View>
    </TouchableOpacity>
  );
};

// Memoized: baris hanya re-render bila conversation/callback berubah
export const ChatListItem = React.memo(ChatListItemComponent);

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  rowContainer: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 14,
    paddingHorizontal: 20,
    backgroundColor: colors.bgSurface,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderSubtle,
  },
  rowUnread: {
    backgroundColor: colors.bgBase,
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
  groupTypeTag: {
    backgroundColor: colors.tintAccent10,
    paddingHorizontal: 6,
    paddingVertical: 1.5,
    borderRadius: 6,
  },
  groupTypeTagText: {
    fontSize: 10,
    fontWeight: '600',
    color: colors.accentPrimary,
  },
  voiceAvatarRing: {
    borderWidth: 2,
    borderColor: '#30AFFF',
    borderRadius: 30,
    padding: 1,
  },
  voiceAudioTag: {
    backgroundColor: '#30AFFF',
    paddingHorizontal: 6,
    paddingVertical: 1.5,
    borderRadius: radius.sm,
  },
  voiceAudioTagText: {
    fontSize: 9,
    fontWeight: '800',
    color: '#FFFFFF',
    letterSpacing: 0.3,
  },
  time: {
    fontSize: 13,
    fontWeight: '400',
    color: colors.textMuted,
  },
  timeUnread: {
    color: colors.accentPrimary,
    fontWeight: '600',
  },
  bottomRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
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
    marginLeft: 4,
  },
});
