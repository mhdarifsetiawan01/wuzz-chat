/**
 * WuzzChat MessageBubble Component
 * Renders chat messages with image previews, expired media states,
 * caption text, timestamps, sender headers, and delivery receipts.
 * Conforms to frontend/DESIGN.md & WhatsApp Aurora theme.
 */

import React, { useState, useRef, useEffect } from 'react';
import {
  View,
  Text,
  StyleSheet,
  TouchableOpacity,
  Modal,
  Pressable,
  Animated,
  Easing,
  PanResponder,
  ActivityIndicator,
} from 'react-native';
import * as Sharing from 'expo-sharing';
import { CachedChatImage } from './CachedChatImage';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Message } from '../api/types';
import { AudioPlayerBubble } from './AudioPlayerBubble';
import { Avatar, getSenderNameColor } from './Avatar';
import { VerifiedBadge } from './VerifiedBadge';
import {
  getGroupRoleBadge,
  GroupRoleBadgeVariant,
  GroupRoleLabelsMap,
} from '../utils/groupBubble';
import { mediaCache } from '../services/mediaCache';
import { mediaDownloadFeedback } from '../utils/mediaDownloadFeedback';
import { MediaViewerModal } from './MediaViewerModal';
import { StickerMessageContent } from './stickers';
import { VideoMessageCard } from './VideoMessageCard';
import { VideoPlayerModal } from './VideoPlayerModal';
import { isVideoMessage } from '../utils/videoMedia';
import { useTheme, useThemedStyles, ColorTokens, ResolvedScheme } from '../theme';
import { useI18n, localizeServerMessage } from '../i18n';
import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';
import { getBubblePalette } from '../theme/bubblePalette';
import { resolveBubblePreset } from '../theme/bubblePresets';
import { getDeletedBubblePalette } from '../theme/deletedBubble';
import { IconText } from './IconText';
import { Icon } from './Icon';
import { MessageStatusIcon } from './MessageStatusIcon';
import type { ActiveVoiceInfo } from '../api/voice';
import { parseVoiceCardMetadata, type VoiceCardMetadata } from '../utils/voiceSession';
import { VoiceCardBubble } from './voice/VoiceCardBubble';
import { BUBBLE_ENTER_ANIMATION } from '../utils/chatBubbleAnimation';
import { spacing } from '../theme/spacing';
import { LinkPreviewCard } from './LinkPreviewCard';
import { SharedPostCard } from './SharedPostCard';
import { parseSharedPost } from '../utils/feedShare';
import { storedQuotePreviewText, storedQuoteSenderName } from '../utils/quotePreview';
import { classifyMentionSegment, getMessageMentionTier, splitMentions } from '../utils/mentionUtils';
import {
  UNDECRYPTABLE_INFO_BODY,
  UNDECRYPTABLE_INFO_TITLE,
  isUndecryptablePlaceholder,
} from '../utils/undecryptable';
import { tokenizeLinks, safeOpenUrl, extractFirstUrl } from '../utils/linkUtils';
import { showAlert } from '../services/dialog';

export interface MessageBubbleProps {
  message: Message;
  isSelf: boolean;
  isGroupChat?: boolean;
  isFirstInCluster?: boolean;
  isLastInCluster?: boolean;
  showSenderName?: boolean;
  senderName?: string;
  senderAvatarUrl?: string;
  senderIsVerified?: boolean;
  senderRole?: string;
  roleLabelsMap?: GroupRoleLabelsMap;
  currentUserId?: string;
  currentUsername?: string;
  isHighlighted?: boolean;
  onMediaLoaded?: (message: Message) => void;
  onReply?: (message: Message) => void;
  onLongPress?: (message: Message) => void;
  onPressQuote?: (messageId: string) => void;
  onReact?: (messageId: string, emoji: string) => void;
  onPressMedia?: (message: Message, uri: string) => void;
  /** Dipanggil saat foto profil atau nama pengirim di chat grup diketuk untuk membuka profil. */
  onPressSender?: (message: Message) => void;
  /** Dipanggil saat kartu postingan feed yang dibagikan diketuk */
  /** Ketuk @username pada pesan: induk membuka profil (privasi ditegakkan di layar profil). */
  onPressMention?: (username: string) => void;
  onPressPost?: (postId: string) => void;
  /** Dipanggil saat pesan E2EE yang gagal didekripsi diketuk untuk dicoba lagi */
  onRetryDecrypt?: (message: Message) => void;
  /** Dipanggil saat pesan berstatus 'failed' diketuk untuk dikirim ulang */
  onRetry?: (message: Message) => void;
  /** True hanya untuk pesan baru (terkirim atau masuk real-time) yang belum dianimasikan. */
  animateEnter?: boolean;
  /** Kunci stabil pesan untuk melapor selesai ke tracker setelah animasi dimulai. */
  enterAnimationKey?: string;
  /** True bila preferensi aksesibilitas Reduce Motion aktif (diteruskan dari ChatScreen). */
  reduceMotion?: boolean;
  /** Callback stabil (useCallback) untuk menandai kunci pesan telah dikonsumsi. */
  onEnterAnimated?: (key: string) => void;
  activeVoiceInfo?: ActiveVoiceInfo | null;
  activeVoiceRoomId?: string | null;
  onPressVoiceCard?: (card: VoiceCardMetadata) => void;
}

const isLocalMediaUri = (uri?: string | null): boolean => Boolean(uri && /^(file|content):\/\//i.test(uri));

function getGroupBubbleRadii(isSelf: boolean, isFirst: boolean, isLast: boolean) {
  if (isSelf) {
    return {
      borderTopLeftRadius: 19,
      borderBottomLeftRadius: 19,
      borderTopRightRadius: isFirst ? 6 : 8,
      borderBottomRightRadius: isLast ? 19 : 8,
    };
  }
  return {
    borderTopRightRadius: 19,
    borderBottomRightRadius: 19,
    borderTopLeftRadius: isFirst ? 6 : 8,
    borderBottomLeftRadius: isLast ? 19 : 8,
  };
}

function getRoleRingStyleKey(
  variant?: GroupRoleBadgeVariant
):
  | 'groupAvatarRingAmber'
  | 'groupAvatarRingBlue'
  | 'groupAvatarRingPurple'
  | 'groupAvatarRingEmerald'
  | 'groupAvatarRingRose'
  | 'groupAvatarRingSlate'
  | 'groupAvatarRingDefault' {
  switch (variant) {
    case 'amber':
      return 'groupAvatarRingAmber';
    case 'blue':
      return 'groupAvatarRingBlue';
    case 'purple':
      return 'groupAvatarRingPurple';
    case 'emerald':
      return 'groupAvatarRingEmerald';
    case 'rose':
      return 'groupAvatarRingRose';
    case 'slate':
      return 'groupAvatarRingSlate';
    default:
      return 'groupAvatarRingDefault';
  }
}

function getRolePillColors(
  variant: GroupRoleBadgeVariant,
  scheme: ResolvedScheme
): { bg: string; text: string } {
  const dark = scheme === 'dark';
  switch (variant) {
    case 'amber':
      return dark
        ? { bg: 'rgba(251, 191, 36, 0.18)', text: '#fbbf24' }
        : { bg: 'rgba(245, 158, 11, 0.14)', text: '#b45309' };
    case 'blue':
      return dark
        ? { bg: 'rgba(48, 175, 255, 0.20)', text: '#7cc7ff' }
        : { bg: 'rgba(48, 175, 255, 0.14)', text: '#0369a1' };
    case 'emerald':
      return dark
        ? { bg: 'rgba(52, 211, 153, 0.18)', text: '#6ee7b7' }
        : { bg: 'rgba(16, 185, 129, 0.14)', text: '#047857' };
    case 'rose':
      return dark
        ? { bg: 'rgba(251, 113, 133, 0.18)', text: '#fda4af' }
        : { bg: 'rgba(244, 63, 94, 0.13)', text: '#be123c' };
    case 'slate':
      return dark
        ? { bg: 'rgba(148, 163, 184, 0.18)', text: '#cbd5e1' }
        : { bg: 'rgba(100, 116, 139, 0.14)', text: '#334155' };
    case 'none':
      return dark
        ? { bg: 'transparent', text: '#9aa8bd' }
        : { bg: 'transparent', text: '#64748b' };
    default:
      return dark
        ? { bg: 'rgba(192, 132, 252, 0.18)', text: '#d8b4fe' }
        : { bg: 'rgba(126, 34, 206, 0.12)', text: '#7e22ce' };
  }
}

const MessageBubbleComponent: React.FC<MessageBubbleProps> = ({
  message,
  isSelf,
  isGroupChat = false,
  isFirstInCluster = true,
  isLastInCluster = true,
  showSenderName,
  senderName,
  senderAvatarUrl,
  senderIsVerified,
  senderRole,
  roleLabelsMap,
  currentUserId,
  currentUsername,
  isHighlighted,
  onMediaLoaded,
  onReply,
  onLongPress,
  onPressQuote,
  onReact,
  onPressMedia,
  onPressSender,
  onPressPost,
  onPressMention,
  onRetryDecrypt,
  onRetry,
  animateEnter = false,
  enterAnimationKey,
  reduceMotion = false,
  onEnterAnimated,
  activeVoiceInfo,
  activeVoiceRoomId,
  onPressVoiceCard,
}) => {
  const { colors, scheme } = useTheme();
  const { language, t } = useI18n();
  const bubblePreset = resolveBubblePreset(scheme);
  const bubblePalette = bubblePreset.palette;
  const selfGradId = `wuzz-bgrad-${bubblePreset.id}-${scheme}`;
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [isVideoOpen, setIsVideoOpen] = useState(false);
  const [videoProgress, setVideoProgress] = useState<number | null>(null);
  const [documentDownloading, setDocumentDownloading] = useState(false);
  const [cachedMediaUri, setCachedMediaUri] = useState<string | null>(null);

  const mediaEpochRef = useRef(0);
  const videoAbortRef = useRef<AbortController | null>(null);
  const videoOpeningRef = useRef(false);

  // Check persistent local media cache on mount or URL change (DEC-034)
  useEffect(() => {
    let mounted = true;
    mediaEpochRef.current++;
    videoOpeningRef.current = false;
    setCachedMediaUri(null);
    setIsVideoOpen(false);
    setVideoProgress(null);
    if (message.media_url && message.media_type !== 'sticker') {
      mediaCache
        .getCachedMediaUri(message.media_url, message.id, message.file_name, message.file_size)
        .then((uri) => {
          if (mounted && uri) {
            setCachedMediaUri(uri);
          }
        }).catch(() => {});
    }
    return () => {
      mounted = false;
      mediaEpochRef.current++;
      videoAbortRef.current?.abort();
    };
  }, [message.media_url, message.media_type, message.id, message.file_name, message.file_size]);

  const isDeleted = Boolean(
    message.is_deleted ||
      message.content === '🚫 Pesan ini telah dihapus' ||
      (typeof message.content === 'string' && message.content.startsWith('🚫 Pesan ini telah dihapus'))
  );

  const shouldAnimateOnMountRef = useRef<boolean>(Boolean(animateEnter) && !reduceMotion);
  const enterOpacity = useRef(
    new Animated.Value(shouldAnimateOnMountRef.current ? 0 : 1)
  ).current;
  const enterTranslateY = useRef(
    new Animated.Value(
      shouldAnimateOnMountRef.current ? BUBBLE_ENTER_ANIMATION.initialTranslateY : 0
    )
  ).current;
  const enterScale = useRef(
    new Animated.Value(
      shouldAnimateOnMountRef.current ? BUBBLE_ENTER_ANIMATION.initialScale : 1
    )
  ).current;

  useEffect(() => {
    if (!shouldAnimateOnMountRef.current) return;
    if (enterAnimationKey && onEnterAnimated) {
      onEnterAnimated(enterAnimationKey);
    }
    const anim = Animated.parallel([
      Animated.timing(enterOpacity, {
        toValue: 1,
        duration: BUBBLE_ENTER_ANIMATION.opacityDurationMs,
        easing: Easing.out(Easing.quad),
        useNativeDriver: true,
      }),
      Animated.spring(enterTranslateY, {
        toValue: 0,
        damping: BUBBLE_ENTER_ANIMATION.springDamping,
        stiffness: BUBBLE_ENTER_ANIMATION.springStiffness,
        mass: BUBBLE_ENTER_ANIMATION.springMass,
        useNativeDriver: true,
      }),
      Animated.spring(enterScale, {
        toValue: 1,
        damping: BUBBLE_ENTER_ANIMATION.springDamping,
        stiffness: BUBBLE_ENTER_ANIMATION.springStiffness,
        mass: BUBBLE_ENTER_ANIMATION.springMass,
        useNativeDriver: true,
      }),
    ]);
    anim.start();
    return () => anim.stop();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // PanResponder for smooth Swipe-to-Reply
  const panX = useRef(new Animated.Value(0)).current;

  const panResponder = useRef(
    PanResponder.create({
      onMoveShouldSetPanResponder: (_, gestureState) => {
        if (isDeleted) return false;
        // Only capture horizontal swipes to the right
        return gestureState.dx > 15 && Math.abs(gestureState.dx) > Math.abs(gestureState.dy * 1.5);
      },
      onPanResponderMove: (_, gestureState) => {
        if (isDeleted) return;
        if (gestureState.dx > 0) {
          const clamped = Math.min(gestureState.dx, 75);
          panX.setValue(clamped);
        }
      },
      onPanResponderRelease: (_, gestureState) => {
        if (isDeleted) return;
        if (gestureState.dx >= 50) {
          onReply?.(message);
        }
        Animated.spring(panX, {
          toValue: 0,
          tension: 50,
          friction: 7,
          useNativeDriver: true,
        }).start();
      },
      onPanResponderTerminate: () => {
        Animated.spring(panX, {
          toValue: 0,
          tension: 50,
          friction: 7,
          useNativeDriver: true,
        }).start();
      },
    })
  ).current;

  const replyIconOpacity = useRef(
    panX.interpolate({
      inputRange: [0, 35],
      outputRange: [0, 1],
      extrapolate: 'clamp',
    })
  ).current;

  const replyIconScale = useRef(
    panX.interpolate({
      inputRange: [0, 35, 60],
      outputRange: [0.5, 1, 1.15],
      extrapolate: 'clamp',
    })
  ).current;

  // Warna sekunder (jam, ikon, label) mengikuti sisi bubble: putih kebiruan di bubble Anda, slate di bubble lawan
  const subColor = isSelf ? bubblePalette.self.textSecondary : bubblePalette.other.textSecondary;

  const isE2EE = typeof message.content === 'string' && message.content.startsWith('e2ee:v1:');
  // Pesan E2EE yang kuncinya tidak cocok (mis. setelah reset kunci): permanen, bukan "sedang sinkron"
  const isUndecryptable = !isDeleted && Boolean(message.is_encrypted) && isUndecryptablePlaceholder(message.content);
  const isSystem = message.type === 'system';
  const effectiveMediaUrl = cachedMediaUri || message.media_url;

  const isSticker = Boolean(effectiveMediaUrl && !isDeleted && message.media_type === 'sticker');
  const isVideo = Boolean(effectiveMediaUrl && !isSticker && isVideoMessage(message));
  const isImage = Boolean(
    effectiveMediaUrl &&
      !isSticker &&
      !isVideo &&
      (message.media_type === 'image' ||
        message.type === 'image' ||
        /\.(jpg|jpeg|png|webp|gif)$/i.test(effectiveMediaUrl))
  );
  const isAudio = Boolean(
    effectiveMediaUrl &&
      !isSticker &&
      !isVideo &&
      (message.media_type === 'audio' ||
        message.type === 'audio' ||
        /\.(m4a|aac|mp3|wav|ogg|webm)$/i.test(effectiveMediaUrl) ||
        (message.file_name && /\.(m4a|aac|mp3|wav|ogg|webm)$/i.test(message.file_name)))
  );
  const isDocument = Boolean(effectiveMediaUrl && !isSticker && !isVideo && !isImage && !isAudio);

  // DEC-034: Media is only expired if the server marked it as expired AND we do not have a local cached file
  const isExpired = Boolean(message.media_status === 'expired' && !cachedMediaUri);

  // DEC-037 & DEC-038 + Privacy Audit: JANGAN pernah kirim URL dari chat E2EE/DM ke server /api/link-preview
  const isPrivateE2EEContext = Boolean(message.is_encrypted || message.room_id?.startsWith('dm_'));
  const sharedPost = !isDeleted && !isE2EE ? parseSharedPost(message.content) : null;
  const previewUrl =
    !isDeleted && !isE2EE && !isPrivateE2EEContext && !sharedPost && message.content
      ? extractFirstUrl(message.content)
      : null;

  const incomingMentionTier =
    !isSelf && !isDeleted
      ? getMessageMentionTier(message.mentions, currentUserId, message.content, currentUsername)
      : null;

  // Render teks pesan dengan deteksi auto-linking aman (http/https/www)
  const renderMessageTextWithLinks = (
    content: string,
    isSelfBubble: boolean,
    isImageCaption: boolean
  ) => {
    if (!content) return null;

    // Sorot @username / @all hanya bila pesan memang membawa mentions (hindari menyorot email dsb.)
    const hasMentions = Array.isArray(message.mentions) && message.mentions.length > 0;
    const renderPlain = (text: string, keyPrefix: string) =>
      hasMentions
        ? splitMentions(text).map((seg, i) => {
            if (!seg.isMention) {
              return <Text key={`${keyPrefix}${i}`}>{seg.text}</Text>;
            }
            const kind = classifyMentionSegment(seg.text, currentUsername);
            const isAllToken = kind === 'all';
            let pillStyle = styles.mentionTextOther;
            if (isSelfBubble) {
              pillStyle = styles.mentionTextSelf;
            } else if (kind === 'self') {
              pillStyle = styles.mentionPillSelf;
            } else if (kind === 'all') {
              pillStyle = styles.mentionPillAll;
            }
            return (
              <Text
                key={`${keyPrefix}${i}`}
                onPress={
                  !isAllToken && onPressMention
                    ? () => onPressMention(seg.text.slice(1))
                    : undefined
                }
                style={[styles.mentionText, pillStyle]}
              >
                {seg.text}
              </Text>
            );
          })
        : text;

    const tokens = tokenizeLinks(content);
    const hasLink = tokens.some((tok) => Boolean(tok.url));
    if (!hasLink) {
      return (
        <Text style={[styles.messageText, !isSelfBubble && styles.messageTextOther, isImageCaption ? styles.captionText : null]}>
          {renderPlain(content, 'm')}
        </Text>
      );
    }

    return (
      <Text style={[styles.messageText, !isSelfBubble && styles.messageTextOther, isImageCaption ? styles.captionText : null]}>
        {tokens.map((token, index) => {
          if (token.url) {
            return (
              <Text
                key={`lnk-${index}`}
                style={[styles.linkText, isSelfBubble ? styles.linkTextSelf : styles.linkTextOther]}
                onPress={() => safeOpenUrl(token.url!)}
                suppressHighlighting={false}
              >
                {token.text}
              </Text>
            );
          }

          return <Text key={`txt-${index}`}>{renderPlain(token.text, `p${index}-`)}</Text>;
        })}
      </Text>
    );
  };

  // Format timestamp (HH:mm)
  const formatTime = (isoString?: string) => {
    if (!isoString) return '';
    try {
      const date = new Date(isoString);
      return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false });
    } catch {
      return '';
    }
  };

  const timeString = formatTime(message.timestamp || message.created_at);

  // Video: unduh SEKALI ke cache persisten (progres di kartu), lalu putar berkas lokal. Tidak lagi memutar dari jaringan
  // sambil mengunduh lagi (data seluler terpakai dua kali). ACK dikirim setelah berkas tersimpan.
  const handleVideoPress = async (url: string) => {
    if (videoOpeningRef.current) return;
    videoOpeningRef.current = true;
    const epoch = mediaEpochRef.current;
    const current = () => mediaEpochRef.current === epoch;
    const controller = new AbortController();
    videoAbortRef.current = controller;
    setVideoProgress(0);
    try {
      const localUri = await mediaCache.downloadToCache(url, message.id, message.file_name, {
        expectedSize: message.file_size,
        allowLocalSource: isSelf,
        signal: controller.signal,
        onProgress: (progress) => { if (current()) setVideoProgress(progress); },
      });
      if (!current()) return;
      setCachedMediaUri(localUri);
      setIsVideoOpen(true);
      if (!isSelf) onMediaLoaded?.(message);
    } catch (err) {
      if (!current()) return;
      const feedback = mediaDownloadFeedback(err, 'Video');
      if (feedback) showAlert(feedback.title, feedback.message);
    } finally {
      if (current()) {
        videoOpeningRef.current = false;
        setVideoProgress(null);
      }
    }
  };

  const formatFileSize = (bytes?: number): string => {
    if (!bytes || bytes <= 0) return t('chat.bubble.document');
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  };

  const handleDocumentPress = async (url: string) => {
    if (documentDownloading) return;
    setDocumentDownloading(true);
    const epoch = mediaEpochRef.current;
    const current = () => mediaEpochRef.current === epoch;
    const controller = new AbortController();
    videoAbortRef.current = controller;
    try {
      const localUri = await mediaCache.downloadToCache(url, message.id, message.file_name, {
        expectedSize: message.file_size,
        allowLocalSource: isSelf,
        signal: controller.signal,
      });
      if (!current()) return;
      setCachedMediaUri(localUri);
      if (!isSelf) onMediaLoaded?.(message);
      if (await Sharing.isAvailableAsync()) {
        await Sharing.shareAsync(localUri, {
          dialogTitle: message.file_name || t('chat.bubble.openDocument'),
        });
      } else {
        showAlert(
          t('chat.bubble.documentSavedTitle'),
          t('chat.bubble.documentSavedBody', { name: message.file_name || t('chat.bubble.document') })
        );
      }
    } catch (err) {
      if (!current()) return;
      const feedback = mediaDownloadFeedback(err, 'Dokumen');
      if (feedback) showAlert(feedback.title, feedback.message);
    } finally {
      if (current()) setDocumentDownloading(false);
    }
  };

  if (isSystem) {
    return (
      <View style={styles.systemContainer}>
        <View style={styles.systemBubble}>
          <Text style={styles.systemText}>{message.content}</Text>
        </View>
      </View>
    );
  }

  const voiceCard =
    message.media_type === 'voice_room_card'
      ? parseVoiceCardMetadata(message.file_name, message.content)
      : null;
  if (voiceCard) {
    return (
      <View style={styles.systemContainer}>
        <VoiceCardBubble
          card={voiceCard}
          activeVoiceInfo={activeVoiceInfo ?? null}
          isJoinedToThisRoom={Boolean(activeVoiceRoomId && activeVoiceRoomId === voiceCard.rid)}
          onPressJoin={(c) => onPressVoiceCard?.(c)}
        />
      </View>
    );
  }

  // Anak yang bisa diketuk (kutipan, gambar, kartu) menelan tekan-lama; teruskan ke handler yang sama
  const handleBubbleLongPress = () => {
    if (!isDeleted) {
      onLongPress?.(message);
    }
  };

  const hasCaption = Boolean(
    !isSticker &&
      message.content &&
      typeof message.content === 'string' &&
      message.content.trim() !== '' &&
      !isE2EE
  );

  // Jam di atas gambar tanpa keterangan duduk di chip gelap, jadi putih di kedua sisi
  const footerOverImage = (isImage || isVideo) && !isExpired && !hasCaption && !isDeleted;
  const footerColor = footerOverImage ? '#ffffff' : subColor;

  const isGroupIncoming = isGroupChat && !isSelf;
  const roleBadge = isGroupIncoming ? getGroupRoleBadge(senderRole, roleLabelsMap, language) : null;
  const groupSpacingStyle = isGroupChat
    ? {
        marginTop: isFirstInCluster ? 6 : 1,
        marginBottom: isLastInCluster ? 8 : 2,
      }
    : null;
  const groupRadiiStyle = isGroupChat
    ? getGroupBubbleRadii(isSelf, isFirstInCluster, isLastInCluster)
    : null;
  const rolePillPalette = roleBadge ? getRolePillColors(roleBadge.variant, scheme) : null;

  const renderSenderHeader = () => {
    if (!showSenderName || isSelf || !senderName || isDeleted) return null;
    if (isGroupChat) {
      if (!isFirstInCluster) return null;
      return (
        <TouchableOpacity
          onPress={() => onPressSender?.(message)}
          disabled={!onPressSender}
          activeOpacity={0.7}
          accessibilityRole="button"
          accessibilityLabel={t('chat.bubble.viewProfileA11y', { name: senderName })}
          style={[
            styles.senderHeaderRow,
            isImage || isVideo ? styles.senderHeaderRowMedia : null,
          ]}
        >
          <View style={styles.senderIdentityWrap}>
            <Text
              style={[
                styles.senderNameGroup,
                { color: getSenderNameColor(senderName || message.from || 'User', scheme) },
              ]}
              numberOfLines={1}
              ellipsizeMode="tail"
            >
              {senderName}
            </Text>
            {senderIsVerified ? <VerifiedBadge size={13} /> : null}
          </View>
          {roleBadge && rolePillPalette ? (
            <View style={[styles.rolePill, { backgroundColor: rolePillPalette.bg }]}>
              <Text style={[styles.rolePillText, { color: rolePillPalette.text }]} numberOfLines={1}>
                {roleBadge.label}
              </Text>
            </View>
          ) : null}
        </TouchableOpacity>
      );
    }
    return (
      <Text
        style={[
          styles.senderName,
          { color: getSenderNameColor(senderName || message.from || 'User', scheme) },
        ]}
      >
        {senderName}
      </Text>
    );
  };

  const renderGroupAvatar = () => {
    if (!isGroupIncoming) return null;
    if (!isFirstInCluster) {
      return <View style={styles.groupAvatarSpacer} />;
    }
    return (
      <TouchableOpacity
        onPress={() => onPressSender?.(message)}
        disabled={!onPressSender}
        activeOpacity={0.75}
        accessibilityRole="button"
        accessibilityLabel={t('chat.bubble.viewProfileA11y', { name: senderName || t('chat.bubble.senderFallback') })}
        style={[styles.groupAvatarRing, styles[getRoleRingStyleKey(roleBadge?.variant)]]}
      >
        <Avatar
          name={senderName || message.nickname || message.from || '?'}
          avatarUrl={senderAvatarUrl}
          size={30}
          shape="circle"
        />
      </TouchableOpacity>
    );
  };

  return (
    <Animated.View
      style={[
        styles.container,
        isSelf ? styles.selfContainer : styles.otherContainer,
        groupSpacingStyle,
        shouldAnimateOnMountRef.current
          ? {
              opacity: enterOpacity,
              transform: [{ translateY: enterTranslateY }, { scale: enterScale }],
            }
          : null,
      ]}
    >
      {/* Swipe to reply reveal icon */}
      <Animated.View
        style={[
          styles.swipeReplyIconContainer,
          {
            opacity: replyIconOpacity,
            transform: [{ scale: replyIconScale }],
          },
        ]}
      >
        <IconText style={styles.swipeReplyIcon}>↩️</IconText>
      </Animated.View>

      <Animated.View
        style={[
          { transform: [{ translateX: panX }] },
          isGroupIncoming ? styles.groupIncomingRow : styles.defaultBubbleWrap,
        ]}
        {...panResponder.panHandlers}
      >
        {renderGroupAvatar()}

        <View style={isGroupIncoming ? styles.groupBubbleColumn : undefined}>
        <Pressable
          onLongPress={handleBubbleLongPress}
          delayLongPress={280}
          style={[
            styles.bubble,
            isSticker
              ? styles.stickerBubble
              : [
                  isSelf ? styles.selfBubble : styles.otherBubble,
                  !isSelf && !isHighlighted && incomingMentionTier === 'self' ? styles.mentionSelfBubble : null,
                  !isSelf && !isHighlighted && incomingMentionTier === 'all' ? styles.mentionAllBubble : null,
                  groupRadiiStyle,
                  isImage || isVideo ? styles.imageBubblePadding : null,
                  isAudio ? styles.audioBubblePadding : null,
                ],
            isHighlighted ? [styles.highlightedBubble, isSelf ? styles.highlightedSelf : styles.highlightedOther] : null,
            isDeleted ? styles.deletedBubble : null,
          ]}
        >
          {isSelf && !isSticker && !isDeleted && !isHighlighted ? (
            <View pointerEvents="none" style={StyleSheet.absoluteFill}>
              <Svg width="100%" height="100%" preserveAspectRatio="none">
                <Defs>
                  <LinearGradient id={selfGradId} x1="0%" y1="0%" x2="100%" y2="100%">
                    <Stop offset="0%" stopColor={bubblePreset.selfGradient[0]} stopOpacity={1} />
                    <Stop offset="100%" stopColor={bubblePreset.selfGradient[1]} stopOpacity={1} />
                  </LinearGradient>
                </Defs>
                <Rect x="0" y="0" width="100%" height="100%" fill={`url(#${selfGradId})`} />
              </Svg>
            </View>
          ) : null}
          {renderSenderHeader()}

          {/* Forwarded Message Header */}
          {message.is_forwarded && !isDeleted ? (
            <View style={styles.forwardedRow}>
              <IconText style={[styles.forwardedIcon, { color: subColor }]}>↪</IconText>
              <Text style={[styles.forwardedText, { color: subColor }]}>{t('chat.bubble.forwarded')}</Text>
            </View>
          ) : null}

          {/* Deleted Message State */}
          {isDeleted ? (
            <View style={styles.deletedRow}>
              <IconText style={styles.deletedIcon}>🚫</IconText>
              <Text style={styles.deletedText}>
                {typeof message.content === 'string' && message.content.includes('Admin')
                  ? t('chat.bubble.deletedByAdmin')
                  : localizeServerMessage(message.content, language).replace(/^🚫\s*/, '') || t('chat.bubble.deleted')}
              </Text>
            </View>
          ) : (
            <>
              {/* Quoted Message Card */}
              {message.reply_to ? (
                <TouchableOpacity
                  style={[styles.quoteBox, isSelf && styles.quoteBoxSelf]}
                  onPress={() => onPressQuote?.(message.reply_to!.id)}
                  onLongPress={handleBubbleLongPress}
                  delayLongPress={280}
                  activeOpacity={0.7}
                >
                  <View style={[styles.quoteAccentBar, isSelf && styles.quoteAccentBarSelf]} />
                  <View style={styles.quoteContent}>
                    <Text style={[styles.quoteSender, isSelf && styles.quoteSenderSelf]} numberOfLines={1}>
                      {storedQuoteSenderName(message.reply_to.nickname, isSelf, senderName, language)}
                    </Text>
                    <IconText style={[styles.quoteText, isSelf && styles.quoteTextSelf]} numberOfLines={2}>
                      {storedQuotePreviewText(message.reply_to, language)}
                    </IconText>
                  </View>
                </TouchableOpacity>
              ) : null}

              {/* Expired Media Banner (WhatsApp Store-and-Forward Lifecycle) */}
              {message.media_url && isExpired ? (
                <View style={styles.expiredBox}>
                  <IconText style={styles.expiredIcon}>⌛</IconText>
                  <View style={styles.expiredTextCol}>
                    <Text style={styles.expiredTitle}>{t('chat.bubble.mediaExpiredTitle')}</Text>
                    <Text style={styles.expiredSubtitle}>{t('chat.bubble.mediaExpiredSubtitle')}</Text>
                  </View>
                </View>
              ) : null}

              {/* Sticker Attachment (Bubble-less) */}
              {isSticker && effectiveMediaUrl ? (
                <StickerMessageContent
                  imageUrl={effectiveMediaUrl}
                  isSelf={isSelf}
                  timestampText={timeString}
                  receiptStatus={message.status}
                  onRetryFailed={isSelf && message.status === 'failed' && onRetry ? () => onRetry(message) : undefined}
                />
              ) : null}

              {/* Image Attachment Preview */}
              {isImage && !isExpired && effectiveMediaUrl ? (
                <View style={styles.imageContainer}>
                  <View style={styles.imageTouchable}>
                    <CachedChatImage
                      url={message.media_url!}
                      messageId={message.id}
                      fileName={message.file_name}
                      fileSize={message.file_size}
                      allowLocalSource={isSelf}
                      onReady={(uri) => {
                        setCachedMediaUri(uri);
                        if (!isSelf) onMediaLoaded?.(message);
                      }}
                      onPress={(uri) => {
                        if (onPressMedia) onPressMedia(message, uri);
                        else setIsFullscreen(true);
                      }}
                      onLongPress={handleBubbleLongPress}
                    />
                  </View>
                </View>
              ) : null}

              {/* Video Attachment Card (diputar di VideoPlayerModal saat diketuk) */}
              {isVideo && !isExpired && effectiveMediaUrl ? (
                <View style={styles.imageContainer}>
                  <VideoMessageCard
                    videoUrl={effectiveMediaUrl}
                    remoteUrl={message.media_url}
                    localThumbUri={message.local_thumb_uri}
                    fileSize={message.file_size}
                    needsDownload={!isLocalMediaUri(effectiveMediaUrl)}
                    downloadProgress={videoProgress}
                    onPress={() => handleVideoPress(effectiveMediaUrl)}
                    onLongPress={handleBubbleLongPress}
                  />
                </View>
              ) : null}

              {/* Voice Note Audio Player */}
              {isAudio && !isExpired && effectiveMediaUrl ? (
                <AudioPlayerBubble
                  audioUrl={effectiveMediaUrl}
                  messageId={message.id}
                  fileName={message.file_name}
                  fileSize={message.file_size}
                  isSelf={isSelf}
                  onLoaded={() => {
                    if (!isSelf) {
                      onMediaLoaded?.(message);
                    }
                  }}
                />
              ) : null}

              {/* Document / Generic File Attachment Card */}
              {isDocument && !isExpired && effectiveMediaUrl ? (
                <TouchableOpacity
                  style={[
                    styles.documentCard,
                    isSelf ? styles.documentCardSelf : styles.documentCardOther,
                  ]}
                  onPress={() => handleDocumentPress(effectiveMediaUrl)}
                  onLongPress={handleBubbleLongPress}
                  activeOpacity={0.78}
                  disabled={documentDownloading}
                >
                  <View style={styles.documentIconWrap}>
                    {documentDownloading ? (
                      <ActivityIndicator size="small" color={isSelf ? bubblePalette.self.text : colors.accentPrimary} />
                    ) : (
                      <Icon name="file" size={20} color={isSelf ? bubblePalette.self.text : colors.accentPrimary} />
                    )}
                  </View>
                  <View style={styles.documentMeta}>
                    <Text
                      style={[
                        styles.documentName,
                        { color: isSelf ? bubblePalette.self.text : bubblePalette.other.text },
                      ]}
                      numberOfLines={1}
                    >
                      {message.file_name || t('chat.bubble.documentAttachment')}
                    </Text>
                    <Text style={[styles.documentSub, { color: subColor }]} numberOfLines={1}>
                      {documentDownloading
                        ? t('chat.bubble.downloadingFile')
                        : t('chat.bubble.tapToOpen', { size: formatFileSize(message.file_size) })}
                    </Text>
                  </View>
                </TouchableOpacity>
              ) : null}

              {/* Text Content / Caption */}
              {isUndecryptable ? (
                <TouchableOpacity
                  style={styles.e2eeRow}
                  activeOpacity={0.7}
                  onPress={() => showAlert(UNDECRYPTABLE_INFO_TITLE, UNDECRYPTABLE_INFO_BODY)}
                  accessibilityRole="button"
                  accessibilityLabel={t('chat.bubble.undecryptableA11y')}
                >
                  <Icon name="lock" size={14} color={subColor} />
                  <Text style={[styles.undecryptableTitle, { color: isSelf ? bubblePalette.self.text : bubblePalette.other.text }]}>{t('chat.bubble.undecryptableTitle')}</Text>
                  <Icon name="info" size={14} color={subColor} />
                </TouchableOpacity>
              ) : isE2EE && message.decrypt_failed ? (
                <TouchableOpacity
                  style={styles.e2eeRow}
                  activeOpacity={0.7}
                  onPress={() => onRetryDecrypt?.(message)}
                >
                  <Icon name="lock" size={14} color={subColor} />
                  <Text style={[styles.messageText, styles.e2eeText, { color: subColor }]}>
                    {t('chat.bubble.decryptFailed')}
                    <Text style={[styles.e2eeRetryText, { color: isSelf ? bubblePalette.self.link : bubblePalette.other.link }]}>{t('chat.bubble.tapToRetry')}</Text>
                  </Text>
                </TouchableOpacity>
              ) : isE2EE ? (
                <View style={styles.e2eeRow}>
                  <Icon name="lock" size={14} color={subColor} />
                  <Text style={[styles.messageText, styles.e2eeText, { color: subColor }]}>
                    {t('chat.bubble.syncingKey')}
                  </Text>
                </View>
              ) : sharedPost ? (
                <SharedPostCard
                  postId={sharedPost.postId}
                  isSelf={isSelf}
                  onPress={onPressPost}
                  onLongPress={handleBubbleLongPress}
                />
              ) : hasCaption ? (
                renderMessageTextWithLinks(message.content, isSelf, isImage || isVideo)
              ) : null}

              {/* Web Link Preview Card (WhatsApp pattern: 1 card per message) */}
              {previewUrl ? (
                <LinkPreviewCard url={previewUrl} isSelf={isSelf} onLongPress={handleBubbleLongPress} />
              ) : null}
            </>
          )}


          {/* Bubble Footer: Timestamp & Receipt Checkmarks */}
          {!isSticker ? (
            <View style={[styles.footerRow, footerOverImage ? styles.footerOverImage : null]}>
              {message.is_pinned && !isDeleted ? <Icon name="pin" size={12} color={footerColor} /> : null}
              {message.is_edited && !isDeleted ? <Text style={[styles.editedLabel, !isSelf && styles.editedLabelOther, footerOverImage && styles.footerOverImageText]}>(diedit)</Text> : null}
              {message.is_encrypted && !isDeleted ? <Icon name="lock" size={11} color={footerColor} /> : null}
              <Text style={[styles.timeText, !isSelf && styles.timeTextOther, footerOverImage && styles.footerOverImageText, isDeleted && styles.timeTextDeleted]}>{timeString}</Text>
              {isSelf && !isDeleted ? (
                <MessageStatusIcon status={message.status} reduceMotion={reduceMotion} />
              ) : null}
            </View>
          ) : null}
        </Pressable>

        {isSelf && !isSticker && !isDeleted && message.status === 'failed' && onRetry ? (
          <TouchableOpacity
            style={styles.failedRetryButton}
            onPress={() => onRetry(message)}
            activeOpacity={0.75}
          >
            <Icon name="alert" size={12} color={colors.colorErrorText} />
            <Text style={styles.failedRetryText}>Gagal terkirim · Ketuk untuk kirim ulang</Text>
          </TouchableOpacity>
        ) : null}

        {/* Reaction Pills Row */}
        {Array.isArray(message.reactions) && message.reactions.length > 0 && !isDeleted ? (
          <View style={[styles.reactionsRow, isSelf ? styles.selfReactions : styles.otherReactions]}>
            {message.reactions.map((r, i) => {
              const hasUserReacted = Boolean(
                currentUserId && Array.isArray(r?.users) && r.users.includes(currentUserId)
              );
              const emojiStr = typeof r?.emoji === 'string' ? r.emoji : '👍';
              const countNum = typeof r?.count === 'number' ? r.count : 1;

              return (
                <TouchableOpacity
                  key={`${emojiStr}_${i}`}
                  style={[styles.reactionPill, hasUserReacted ? styles.reactionPillActive : null]}
                  onPress={() => onReact?.(message.id, emojiStr)}
                  activeOpacity={0.7}
                >
                  <Text style={styles.reactionEmoji}>{emojiStr}</Text>
                  {countNum > 1 ? <Text style={styles.reactionCount}>{countNum}</Text> : null}
                </TouchableOpacity>
              );
            })}
          </View>
        ) : null}
        </View>
      </Animated.View>

      {/* Pemutar video layar penuh */}
      {isVideo && effectiveMediaUrl ? (
        <VideoPlayerModal
          visible={isVideoOpen}
          videoUrl={effectiveMediaUrl}
          senderName={senderName || message.nickname || message.from}
          onClose={() => setIsVideoOpen(false)}
        />
      ) : null}

      {/* Fullscreen Interactive Pinch-to-Zoom Media Viewer */}
      {isImage && effectiveMediaUrl ? (
        <MediaViewerModal
          visible={isFullscreen}
          mediaUrl={effectiveMediaUrl}
          fileName={message.file_name}
          caption={hasCaption ? message.content : undefined}
          senderName={senderName || message.nickname || message.from}
          timestamp={message.created_at || message.timestamp}
          onClose={() => setIsFullscreen(false)}
        />
      ) : null}
    </Animated.View>
  );
};

// Memoized: bubble hanya re-render bila prop-nya berubah (callback dari ChatScreen harus stabil)
export const MessageBubble = React.memo(MessageBubbleComponent);

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const bubblePreset = resolveBubblePreset(scheme);
  const bubblePalette = bubblePreset.palette;
  const deletedBubblePalette = getDeletedBubblePalette(colors);
  return StyleSheet.create({
  mentionText: {
    fontWeight: '700',
  },
  mentionTextSelf: {
    color: bubblePalette.self.link,
  },
  mentionTextOther: {
    color: bubblePalette.other.link,
  },
  mentionTextSelfTagged: {
    textDecorationLine: 'underline',
  },
  mentionPillSelf: {
    backgroundColor: colors.mentionSelfPillBg,
    color: colors.mentionSelfPillText,
    fontWeight: '700',
    borderRadius: 4,
    overflow: 'hidden',
  },
  mentionPillAll: {
    backgroundColor: colors.mentionAllPillBg,
    color: colors.mentionAllPillText,
    fontWeight: '700',
    borderRadius: 4,
    overflow: 'hidden',
  },
  mentionSelfBubble: {
    backgroundColor: colors.mentionSelfBubbleBg,
    borderLeftWidth: 3,
    borderLeftColor: colors.mentionSelfBubbleBorder,
  },
  mentionAllBubble: {
    backgroundColor: colors.mentionAllBubbleBg,
    borderLeftWidth: 3,
    borderLeftColor: colors.mentionAllBubbleBorder,
  },
  container: {
    marginVertical: 3,
    paddingHorizontal: spacing.sm,
    width: '100%',
    position: 'relative',
  },
  selfContainer: {
    alignItems: 'flex-end',
  },
  otherContainer: {
    alignItems: 'flex-start',
  },
  swipeReplyIconContainer: {
    position: 'absolute',
    left: 8,
    top: '35%',
    width: 30,
    height: 30,
    borderRadius: 15,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    justifyContent: 'center',
    alignItems: 'center',
    zIndex: 10,
  },
  swipeReplyIcon: {
    fontSize: 15,
  },
  bubble: {
    maxWidth: '100%',
    paddingHorizontal: 13,
    paddingTop: 9,
    paddingBottom: 7,
    borderRadius: 19,
  },
  stickerBubble: {
    backgroundColor: 'transparent',
    paddingHorizontal: 0,
    paddingTop: 0,
    paddingBottom: 0,
    borderWidth: 0,
    elevation: 0,
    shadowOpacity: 0,
  },
  // Margin negatif = lebar border, jadi isi bubble tidak bergeser saat disorot (hasil pencarian / lompat ke kutipan)
  // (bubble sudah punya border 1, jadi tebal 2 dengan margin -1)
  highlightedBubble: {
    borderWidth: 2,
    margin: -1,
    borderColor: bubblePalette.highlight.border,
  },
  highlightedSelf: {
    backgroundColor: bubblePalette.highlight.self,
  },
  highlightedOther: {
    backgroundColor: bubblePalette.highlight.other,
  },
  quoteBox: {
    backgroundColor: bubblePalette.other.quoteBox,
    borderRadius: 12,
    paddingVertical: 6,
    paddingHorizontal: 10,
    marginBottom: 6,
    flexDirection: 'row',
    overflow: 'hidden',
    position: 'relative',
  },
  // Bubble Anda biru dalam (#0a6cb8): kotak kutipan sedikit digelapkan, teks putih tetap >= 4,5:1
  quoteBoxSelf: {
    backgroundColor: bubblePalette.self.quoteBox,
  },
  quoteAccentBarSelf: {
    backgroundColor: bubblePalette.self.accent,
  },
  quoteSenderSelf: {
    color: bubblePalette.self.accent,
  },
  quoteTextSelf: {
    color: bubblePalette.self.text,
  },
  quoteAccentBar: {
    position: 'absolute',
    left: 0,
    top: 0,
    bottom: 0,
    width: 3.5,
    backgroundColor: bubblePalette.other.accent,
    borderTopLeftRadius: 12,
    borderBottomLeftRadius: 12,
  },
  // Tanpa flex:1: lebar alami isi kutipan ikut menentukan lebar bubble (maks 85%),
  // sehingga bubble balasan pendek tidak memotong kutipan menjadi "An…".
  quoteContent: {
    flexShrink: 1,
    marginLeft: 6,
  },
  quoteSender: {
    fontSize: 11,
    fontWeight: '700',
    color: bubblePalette.other.accent,
    marginBottom: 1,
  },
  quoteText: {
    fontSize: 12,
    color: bubblePalette.other.text,
    lineHeight: 16,
  },
  deletedBubble: {
    backgroundColor: deletedBubblePalette.background,
    borderWidth: 1,
    borderColor: deletedBubblePalette.border,
  },
  deletedRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 4,
    paddingHorizontal: 2,
    gap: 6,
  },
  deletedIcon: {
    fontSize: 13,
  },
  deletedText: {
    fontSize: 13,
    fontStyle: 'italic',
    color: deletedBubblePalette.text,
  },
  timeTextDeleted: {
    color: deletedBubblePalette.time,
  },
  reactionsRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 5,
    // Chip menimpa tepi bawah bubble (pola WhatsApp); marginBottom menjaga jarak ke bubble berikutnya
    marginTop: -6,
    marginBottom: 6,
  },
  selfReactions: {
    justifyContent: 'flex-end',
    marginRight: 10,
  },
  otherReactions: {
    justifyContent: 'flex-start',
    marginLeft: 10,
  },
  reactionPill: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: bubblePreset.reactionPillBg,
    borderRadius: 999,
    paddingHorizontal: 8,
    paddingVertical: 3,
    borderWidth: 1,
    borderColor: bubblePreset.reactionPillBorder,
    gap: 3,
    elevation: 0,
  },
  reactionPillActive: {
    borderColor: bubblePreset.reactionPillActiveBorder,
    backgroundColor: bubblePreset.reactionPillActiveBg,
  },
  reactionEmoji: {
    fontSize: 13,
  },
  reactionCount: {
    fontSize: 11,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  imageBubblePadding: {
    paddingHorizontal: 5,
    paddingTop: 5,
    paddingBottom: 5,
  },
  audioBubblePadding: {
    paddingHorizontal: 4,
    paddingTop: 4,
    paddingBottom: 4,
  },
  selfBubble: {
    backgroundColor: bubblePreset.selfSolidFallback,
    borderWidth: 0,
    borderBottomRightRadius: 5,
    overflow: 'hidden',
    elevation: 0,
  },
  otherBubble: {
    backgroundColor: bubblePreset.otherBg,
    borderWidth: 1,
    borderColor: bubblePreset.otherBorder,
    borderBottomLeftRadius: 5,
    elevation: 0,
  },
  senderName: {
    fontSize: 12,
    fontWeight: '700',
    color: bubblePalette.other.accent,
    marginBottom: 4,
    marginLeft: 6,
  },
  imageContainer: {
    borderRadius: 10,
    overflow: 'hidden',
    backgroundColor: colors.bgInput,
  },
  documentCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingHorizontal: 10,
    paddingVertical: 10,
    borderRadius: 10,
    marginBottom: 4,
    minWidth: 200,
    maxWidth: 260,
  },
  documentCardSelf: {
    backgroundColor: 'rgba(0, 0, 0, 0.16)',
  },
  documentCardOther: {
    backgroundColor: colors.bgInput,
  },
  documentIconWrap: {
    width: 36,
    height: 36,
    borderRadius: 8,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: 'rgba(148, 163, 184, 0.18)',
  },
  documentMeta: {
    flex: 1,
    gap: 2,
  },
  documentName: {
    fontSize: 13,
    fontWeight: '600',
  },
  documentSub: {
    fontSize: 11,
  },
  imageTouchable: {
    width: 240,
    height: 200,
    position: 'relative',
    justifyContent: 'center',
    alignItems: 'center',
  },
  mediaImage: {
    width: '100%',
    height: '100%',
    borderRadius: 10,
  },
  imageLoadingOverlay: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
    backgroundColor: 'rgba(15, 23, 42, 0.6)',
    justifyContent: 'center',
    alignItems: 'center',
    borderRadius: 10,
  },
  imageErrorOverlay: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
    backgroundColor: 'rgba(15, 23, 42, 0.85)',
    justifyContent: 'center',
    alignItems: 'center',
    borderRadius: 10,
    gap: 4,
  },
  imageErrorIcon: {
    fontSize: 22,
  },
  imageErrorText: {
    fontSize: 11,
    color: colors.textMuted,
  },
  messageText: {
    fontSize: 15,
    lineHeight: 20,
    color: bubblePalette.self.text,
  },
  messageTextOther: {
    color: bubblePalette.other.text,
  },
  linkText: {
    textDecorationLine: 'underline',
    fontWeight: '600',
  },
  linkTextSelf: {
    color: bubblePalette.self.link,
  },
  linkTextOther: {
    color: bubblePalette.other.link,
  },

  captionText: {
    marginTop: 6,
    marginHorizontal: 6,
  },
  expiredBox: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.tintError10,
    borderWidth: 1,
    borderColor: colors.tintError20,
    borderRadius: 8,
    padding: 8,
    gap: 8,
    marginBottom: 4,
    minWidth: 180,
  },
  expiredIcon: {
    fontSize: 18,
    color: colors.colorError,
  },
  expiredTextCol: {
    flex: 1,
  },
  expiredTitle: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.colorError,
  },
  expiredSubtitle: {
    fontSize: 10,
    color: colors.textSecondary,
    marginTop: 1,
  },
  e2eeRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
  },
  e2eeText: {
    fontStyle: 'italic',
  },
  undecryptableTitle: {
    flexShrink: 1,
    fontSize: 14,
    fontWeight: '600',
  },
  e2eeRetryText: {
    fontStyle: 'normal',
    fontWeight: '600',
    textDecorationLine: 'underline',
  },
  footerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    alignSelf: 'flex-end',
    marginTop: 4,
    marginRight: 4,
    gap: 4,
  },
  // Jam + centang menimpa pojok kanan-bawah gambar (pola WhatsApp), bukan baris terpisah di bawahnya.
  // Offset 11 = padding bubble gambar (5) + inset dari tepi gambar (6).
  footerOverImage: {
    position: 'absolute',
    right: 11,
    bottom: 11,
    marginTop: 0,
    marginRight: 0,
    backgroundColor: 'rgba(0, 0, 0, 0.5)',
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 8,
  },
  timeText: {
    fontSize: 10,
    color: bubblePalette.self.textSecondary,
  },
  footerOverImageText: {
    color: '#ffffff',
  },
  timeTextOther: {
    color: bubblePalette.other.textSecondary,
  },
  forwardedRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    marginBottom: 4,
    opacity: 0.85,
  },
  forwardedIcon: {
    fontSize: 11,
    color: bubblePalette.self.textSecondary,
  },
  forwardedText: {
    fontSize: 11,
    fontStyle: 'italic',
    color: bubblePalette.self.textSecondary,
  },
  editedLabel: {
    fontSize: 10,
    fontStyle: 'italic',
    color: bubblePalette.self.textSecondary,
  },
  editedLabelOther: {
    color: bubblePalette.other.textSecondary,
  },
  systemContainer: {
    alignItems: 'center',
    marginVertical: spacing.sm,
  },
  systemBubble: {
    backgroundColor: scheme === 'dark' ? 'rgba(30, 41, 59, 0.84)' : 'rgba(15, 35, 66, 0.09)',
    paddingHorizontal: 14,
    paddingVertical: 5,
    borderRadius: 999,
    borderWidth: 1,
    borderColor: scheme === 'dark' ? 'rgba(148, 163, 184, 0.16)' : 'rgba(15, 35, 66, 0.08)',
    elevation: 0,
  },
  systemText: {
    fontSize: 11.5,
    fontWeight: '500',
    color: colors.textSecondary,
    textAlign: 'center',
  },
  fullscreenBackdrop: {
    flex: 1,
    backgroundColor: '#000000',
  },
  fullscreenHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    backgroundColor: 'rgba(15, 23, 42, 0.85)',
  },
  fullscreenTitle: {
    fontSize: 15,
    fontWeight: '600',
    color: colors.textPrimary,
    flex: 1,
  },
  fullscreenCloseBtn: {
    width: 32,
    height: 32,
    borderRadius: 16,
    backgroundColor: 'rgba(255, 255, 255, 0.1)',
    justifyContent: 'center',
    alignItems: 'center',
    marginLeft: 8,
  },
  fullscreenCloseText: {
    fontSize: 15,
    color: colors.textPrimary,
    fontWeight: '700',
  },
  fullscreenBody: {
    flex: 1,
    justifyContent: 'center',
    alignItems: 'center',
  },
  fullscreenImage: {
    width: '100%',
    height: '100%',
  },
  fullscreenCaptionBox: {
    backgroundColor: 'rgba(15, 23, 42, 0.85)',
    padding: spacing.md,
  },
  fullscreenCaptionText: {
    fontSize: 14,
    color: colors.textPrimary,
    textAlign: 'center',
  },
  failedRetryButton: {
    flexDirection: 'row',
    alignItems: 'center',
    alignSelf: 'flex-end',
    gap: 4,
    marginTop: 4,
    paddingHorizontal: 10,
    paddingVertical: 5,
    borderRadius: 12,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.colorErrorText,
  },
  failedRetryText: {
    fontSize: 11,
    fontWeight: '600',
    color: colors.colorErrorText,
  },
  defaultBubbleWrap: {
    maxWidth: '85%',
  },
  groupIncomingRow: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    maxWidth: '90%',
  },
  groupAvatarRing: {
    width: 34,
    height: 34,
    borderRadius: 17,
    padding: 1,
    alignItems: 'center',
    justifyContent: 'center',
    marginRight: 8,
    marginTop: 1,
    borderWidth: 1.5,
  },
  groupAvatarRingDefault: {
    borderColor: colors.borderDefault,
  },
  groupAvatarRingBlue: {
    borderColor: colors.accentPrimary,
  },
  groupAvatarRingAmber: {
    borderColor: colors.colorWarning,
  },
  groupAvatarRingPurple: {
    borderColor: colors.colorPurple,
  },
  groupAvatarRingEmerald: {
    borderColor: colors.colorSuccess,
  },
  groupAvatarRingRose: {
    borderColor: colors.colorError,
  },
  groupAvatarRingSlate: {
    borderColor: colors.textSecondary,
  },
  groupAvatarSpacer: {
    width: 34,
    marginRight: 8,
  },
  groupBubbleColumn: {
    flexShrink: 1,
  },
  senderHeaderRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
    marginBottom: 4,
  },
  senderHeaderRowMedia: {
    paddingHorizontal: 6,
    paddingTop: 2,
  },
  senderIdentityWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 4,
    flexShrink: 1,
  },
  senderNameGroup: {
    fontSize: 12.5,
    fontWeight: '700',
    flexShrink: 1,
  },
  rolePill: {
    paddingHorizontal: 7,
    paddingVertical: 1.5,
    borderRadius: 999,
    flexShrink: 0,
  },
  rolePillText: {
    fontSize: 10.5,
    fontWeight: '700',
    letterSpacing: 0.15,
  },
});
};
