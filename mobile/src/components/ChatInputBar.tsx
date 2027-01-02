/**
 * WuzzChat ChatInputBar Component
 * Auto-expanding chat text input bar with send button, staged media banner,
 * attachment picker modal (Camera & Gallery), and safe area insets.
 * Conforms to frontend/DESIGN.md & WhatsApp Aurora theme.
 */

import React, { useState, useEffect, useRef } from 'react';
import { getNativeSdkErrorMessage } from '../utils/errorNormalizer';
import {
  View,
  TextInput,
  TouchableOpacity,
  Text,
  StyleSheet,
  Platform,
  Image,
  Modal,
  Pressable,
  ScrollView,
  ActivityIndicator,
  Keyboard,
  KeyboardAvoidingView,
  Animated,
  Easing,
  BackHandler,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import {
  useAudioRecorder,
  RecordingPresets,
  requestRecordingPermissionsAsync,
} from 'expo-audio';
import { GroupMember, Message } from '../api/types';
import { Avatar } from './Avatar';
import {
  collectMentionIds,
  detectMentionTrigger,
  filterMentionMembers,
  insertMention,
  MENTION_ALL_TOKEN,
  MentionTrigger,
  shouldShowMentionAllOption,
} from '../utils/mentionUtils';
import { EmojiPicker } from './EmojiPicker';
import { StickerPickerPanel } from './stickers';
import type { StickerItem, StickerPack } from '../api/stickers';
import { audioManager } from '../services';
import { useTheme, useThemedStyles, ColorTokens, ResolvedScheme } from '../theme';
import { useI18n } from '../i18n';
import { IconText } from './IconText';
import { Icon } from './Icon';
import { spacing } from '../theme/spacing';
import { useReduceMotion } from '../hooks/useReduceMotion';
import { SEND_BUTTON_ANIMATION } from '../utils/chatBubbleAnimation';
import { storedQuotePreviewText } from '../utils/quotePreview';
import { showAlert } from '../services/dialog';

export interface StagedMedia {
  uri: string;
  fileName?: string;
  fileSize?: number;
  mimeType?: string;
  width?: number;
  height?: number;
  base64?: string;
  /** Jenis lampiran; kosong = gambar (perilaku lama). */
  mediaType?: 'image' | 'video';
  /** Hanya video: pratinjau (JPEG lokal), ukurannya dikirim saat meminta tiket unggah. */
  thumbUri?: string;
  thumbSize?: number;
  durationMs?: number;
}

export interface ChatInputBarProps {
  onSend: (text: string, media?: StagedMedia | null, mentions?: string[]) => void;
  onSendAudio?: (uri: string, durationSeconds: number, fileSize?: number) => void;
  disabled?: boolean;
  /** Memblokir aksi kirim/lampiran/rekam/typing tanpa mengubah TextInput editable=false (mencegah keyboard terminimize saat verifikasi sementara). */
  sendDisabled?: boolean;
  stagedMedia?: StagedMedia | null;
  isUploading?: boolean;
  /** Video sedang dikompres/divalidasi sebelum bisa dikirim. */
  isPreparingMedia?: boolean;
  /** Progres 0..1 untuk tahap menyiapkan (kompresi) atau mengunggah video. */
  mediaProgress?: number | null;
  onPickCamera?: () => void;
  onPickVideo?: () => void;
  onPickGallery?: () => void;
  onCancelStagedMedia?: () => void;
  replyTo?: Message | null;
  /** Dipanggil saat picker emoji dibuka/ditutup (induk menyembunyikan tombol melayang). */
  onEmojiPickerChange?: (open: boolean) => void;
  /** Dipanggil (dibatasi tiap 2 dtk) saat pengguna mengetik; induk meneruskannya sebagai event typing. */
  onTyping?: () => void;
  replySenderName?: string;
  onCancelReply?: () => void;
  editingMessage?: Message | null;
  onSaveEdit?: (messageId: string, newContent: string) => void;
  onCancelEdit?: () => void;
  /** Anggota room (grup/topik) untuk autocomplete @mention; kosong/undefined = fitur mati (DM) */
  mentionMembers?: GroupMember[];
  /** Dipanggil saat pengguna mengetik "@" di grup tetapi daftar anggota belum ada (pemuatan malas oleh induk) */
  onRequestMentionMembers?: () => void;
  /** True untuk grup reguler (grp_*): tampilkan opsi @all di urutan teratas autocomplete. */
  allowMentionAll?: boolean;
  /** Jumlah anggota grup untuk ditampilkan pada subtitle opsi @all. */
  mentionAllMemberCount?: number;
  currentUserId?: string;
  onSendSticker?: (sticker: StickerItem, pack: StickerPack) => void;
  onLockedProStickerPress?: (sticker: StickerItem, pack: StickerPack) => void;
  onLongPressPickerSticker?: (sticker: StickerItem, pack: StickerPack, isFavorite: boolean) => void;
  onOpenStickerCatalog?: () => void;
  stickerDisabled?: boolean;
  focusStickerPackId?: string | null;
  focusStickerNonce?: number;
  closePickerNonce?: number;
}

// Sama dengan web (MessageInput.tsx): satu event typing per 2 dtk
const TYPING_THROTTLE_MS = 2000;

function formatFileSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function formatRecordingTimer(seconds: number): string {
  const mins = Math.floor(seconds / 60);
  const secs = Math.floor(seconds % 60);
  return `${mins < 10 ? '0' : ''}${mins}:${secs < 10 ? '0' : ''}${secs}`;
}

export const ChatInputBar: React.FC<ChatInputBarProps> = ({
  onSend,
  onSendAudio,
  disabled,
  sendDisabled = false,
  stagedMedia,
  isUploading,
  isPreparingMedia,
  mediaProgress,
  onPickCamera,
  onPickVideo,
  onPickGallery,
  onCancelStagedMedia,
  replyTo,
  onEmojiPickerChange,
  onTyping,
  replySenderName,
  onCancelReply,
  editingMessage,
  onSaveEdit,
  onCancelEdit,
  mentionMembers,
  onRequestMentionMembers,
  allowMentionAll = false,
  mentionAllMemberCount,
  currentUserId = '',
  onSendSticker,
  onLockedProStickerPress,
  onLongPressPickerSticker,
  onOpenStickerCatalog,
  stickerDisabled = false,
  focusStickerPackId = null,
  focusStickerNonce = 0,
  closePickerNonce = 0,
}) => {
  const { colors } = useTheme();
  const { language, t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const reduceMotion = useReduceMotion();
  const sendPressScale = useRef(new Animated.Value(1)).current;
  const sendRevealAnim = useRef(new Animated.Value(1)).current;
  const sendCombinedScale = useRef(
    Animated.multiply(sendPressScale, sendRevealAnim)
  ).current;
  const prevSendActiveRef = useRef<boolean>(false);
  const [text, setText] = useState('');
  const [mentionTrigger, setMentionTrigger] = useState<MentionTrigger | null>(null);
  const selectionRef = useRef({ start: 0, end: 0 });
  // username (lowercase) -> user_id, hanya untuk anggota yang dipilih dari daftar (DEC-013)
  const trackedMentionsRef = useRef<Map<string, string>>(new Map());
  const mentionMatches = mentionTrigger
    ? filterMentionMembers(mentionMembers, mentionTrigger.query, currentUserId)
    : [];
  const showMentionAllRow = Boolean(
    mentionTrigger && shouldShowMentionAllOption(mentionTrigger.query, allowMentionAll)
  );
  const lastTypingSentRef = useRef(0);
  const isActionDisabled = Boolean(disabled || sendDisabled || isUploading);

  // Anggota tiba setelah "@" sudah diketik (dimuat malas): tampilkan dropdown tanpa menunggu ketikan berikutnya
  const hasMentionMembers = Boolean(mentionMembers && mentionMembers.length > 0);
  useEffect(() => {
    if (!hasMentionMembers || editingMessage) return;
    const cursor = Math.max(0, Math.min(text.length, selectionRef.current.end || text.length));
    setMentionTrigger(detectMentionTrigger(text, cursor));
    // hanya saat anggota baru tersedia; teks berikutnya ditangani handleChangeText
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hasMentionMembers]);

  const handleChangeText = (value: string) => {
    if (onRequestMentionMembers && !editingMessage && (!mentionMembers || mentionMembers.length === 0)) {
      const cursor = Math.max(0, Math.min(value.length, selectionRef.current.end + (value.length - text.length)));
      // Anggota belum ada: minta induk memuatnya (sekali, ber-cache), dropdown muncul setelah props terisi
      if (detectMentionTrigger(value, cursor)) onRequestMentionMembers();
    }
    if ((allowMentionAll || (mentionMembers && mentionMembers.length > 0)) && !editingMessage) {
      const cursor = Math.max(0, Math.min(value.length, selectionRef.current.end + (value.length - text.length)));
      setMentionTrigger(detectMentionTrigger(value, cursor));
    } else if (mentionTrigger) {
      setMentionTrigger(null);
    }
    setText(value);
    // Tidak mengirim saat mengedit pesan lama, aksi kirim dibatasi, atau teks kosong; server membatasi 3 event/2 dtk
    if (!onTyping || isActionDisabled || editingMessage || value.trim().length === 0) return;
    const now = Date.now();
    if (now - lastTypingSentRef.current >= TYPING_THROTTLE_MS) {
      lastTypingSentRef.current = now;
      onTyping();
    }
  };
  const [showAttachModal, setShowAttachModal] = useState(false);
  const [showEmojiPicker, setShowEmojiPicker] = useState(false);

  useEffect(() => {
    onEmojiPickerChange?.(showEmojiPicker);
  }, [showEmojiPicker, onEmojiPickerChange]);

  useEffect(() => {
    if (focusStickerPackId && focusStickerNonce > 0) {
      Keyboard.dismiss();
      setShowEmojiPicker(true);
    }
  }, [focusStickerPackId, focusStickerNonce]);

  useEffect(() => {
    if (closePickerNonce > 0) {
      setShowEmojiPicker(false);
    }
  }, [closePickerNonce]);

  // Tombol Back Android menutup panel Emoji/Stiker dulu sebelum keluar dari chat.
  useEffect(() => {
    if (!showEmojiPicker) return;
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      setShowEmojiPicker(false);
      return true;
    });
    return () => sub.remove();
  }, [showEmojiPicker]);
  const recorder = useAudioRecorder(RecordingPresets.HIGH_QUALITY);
  const [isRecording, setIsRecording] = useState(false);
  const [recordingDuration, setRecordingDuration] = useState(0);

  const inputRef = useRef<TextInput>(null);
  const insets = useSafeAreaInsets();
  const recordTimerRef = useRef<any>(null);
  const pulseAnim = useRef(new Animated.Value(1)).current;

  const [isKeyboardVisible, setIsKeyboardVisible] = useState(false);

  useEffect(() => {
    const showSub = Keyboard.addListener(
      Platform.OS === 'ios' ? 'keyboardWillShow' : 'keyboardDidShow',
      () => setIsKeyboardVisible(true)
    );
    const hideSub = Keyboard.addListener(
      Platform.OS === 'ios' ? 'keyboardWillHide' : 'keyboardDidHide',
      () => setIsKeyboardVisible(false)
    );
    return () => {
      showSub.remove();
      hideSub.remove();
    };
  }, []);

  // Set text and focus when editing a message
  useEffect(() => {
    if (editingMessage) {
      setText(editingMessage.content || '');
      setShowEmojiPicker(false);
      setTimeout(() => {
        inputRef.current?.focus();
      }, 50);
    }
  }, [editingMessage]);

  // Pulsing animation for red recording indicator
  useEffect(() => {
    let loop: Animated.CompositeAnimation | null = null;
    if (isRecording) {
      loop = Animated.loop(
        Animated.sequence([
          Animated.timing(pulseAnim, {
            toValue: 0.25,
            duration: 600,
            useNativeDriver: true,
          }),
          Animated.timing(pulseAnim, {
            toValue: 1,
            duration: 600,
            useNativeDriver: true,
          }),
        ])
      );
      loop.start();
    } else {
      pulseAnim.setValue(1);
    }
    return () => {
      if (loop) loop.stop();
    };
  }, [isRecording, pulseAnim]);

  // Clean up recording timer on unmount
  useEffect(() => {
    return () => {
      if (recordTimerRef.current) {
        clearInterval(recordTimerRef.current);
      }
    };
  }, []);

  // Focus text input immediately when a reply is initiated.
  // Keyed on the id: ChatScreen passes a fresh replyTo object every render, and
  // re-running this on each render closed the emoji picker while replying.
  const replyToId = replyTo?.id;
  useEffect(() => {
    if (replyToId) {
      setShowEmojiPicker(false);
      inputRef.current?.focus();
    }
  }, [replyToId]);

  const handleSelectMention = (member: GroupMember) => {
    if (!mentionTrigger) return;
    const cursor = mentionTrigger.startIdx + 1 + mentionTrigger.query.length;
    const next = insertMention(text, mentionTrigger.startIdx, cursor, member.username);
    trackedMentionsRef.current.set(member.username.toLowerCase(), member.user_id);
    setText(next.text);
    setMentionTrigger(null);
    selectionRef.current = { start: next.cursor, end: next.cursor };
    inputRef.current?.focus();
  };

  const handleSelectMentionAll = () => {
    if (!mentionTrigger) return;
    const cursor = mentionTrigger.startIdx + 1 + mentionTrigger.query.length;
    const next = insertMention(text, mentionTrigger.startIdx, cursor, MENTION_ALL_TOKEN);
    setText(next.text);
    setMentionTrigger(null);
    selectionRef.current = { start: next.cursor, end: next.cursor };
    inputRef.current?.focus();
  };

  const handleSend = () => {
    if (isActionDisabled) return;
    const trimmed = text.trim();

    if (editingMessage && onSaveEdit) {
      if (!trimmed) return;
      onSaveEdit(editingMessage.id, trimmed);
      setText('');
      setShowEmojiPicker(false);
      return;
    }

    if (!trimmed && !stagedMedia) return;

    const mentionIds = collectMentionIds(trimmed, trackedMentionsRef.current, {
      allowAll: allowMentionAll,
    });
    onSend(trimmed, stagedMedia, mentionIds.length > 0 ? mentionIds : undefined);
    trackedMentionsRef.current.clear();
    setMentionTrigger(null);
    setText('');
    setShowEmojiPicker(false);
  };

  const handleToggleEmoji = () => {
    if (showEmojiPicker) {
      setShowEmojiPicker(false);
      inputRef.current?.focus();
    } else {
      Keyboard.dismiss();
      setShowEmojiPicker(true);
    }
  };

  const handleSelectEmoji = (emoji: string) => {
    setText((prev) => prev + emoji);
  };

  const handleBackspace = () => {
    setText((prev) => {
      const chars = Array.from(prev);
      if (chars.length === 0) return '';
      chars.pop();
      return chars.join('');
    });
  };

  const handleSelectCamera = () => {
    setShowAttachModal(false);
    onPickCamera?.();
  };

  const handleSelectVideo = () => {
    setShowAttachModal(false);
    onPickVideo?.();
  };

  const handleSelectGallery = () => {
    setShowAttachModal(false);
    onPickGallery?.();
  };

  const startRecording = async () => {
    if (isActionDisabled) return;
    try {
      const perm = await requestRecordingPermissionsAsync();
      if (!perm.granted) {
        showAlert(
          t('chat.input.micPermissionTitle'),
          t('chat.input.micPermissionBody')
        );
        return;
      }

      await audioManager.configureAudioMode(true);
      // Stop any background playback before starting recording
      audioManager.stopActivePlayer();

      await recorder.prepareToRecordAsync();
      recorder.record();

      setIsRecording(true);
      setRecordingDuration(0);

      recordTimerRef.current = setInterval(() => {
        setRecordingDuration((prev) => prev + 1);
      }, 1000);
    } catch (err: any) {
      console.error('[ChatInputBar] Error starting recording:', err);
      showAlert(t('chat.input.recordStartFailedTitle'), getNativeSdkErrorMessage(err, t('chat.input.recordStartFailedBody')));
    }
  };

  const cancelRecording = async () => {
    if (recordTimerRef.current) {
      clearInterval(recordTimerRef.current);
      recordTimerRef.current = null;
    }
    setIsRecording(false);
    setRecordingDuration(0);

    try {
      if (recorder.isRecording) {
        await recorder.stop();
      }
    } catch (err) {
      console.warn('[ChatInputBar] Error stopping recording on cancel:', err);
    }
    await audioManager.configureAudioMode(false);
  };

  const stopAndSendRecording = async () => {
    if (recordTimerRef.current) {
      clearInterval(recordTimerRef.current);
      recordTimerRef.current = null;
    }
    const finalDuration = recordingDuration;
    setIsRecording(false);
    setRecordingDuration(0);

    try {
      if (recorder.isRecording) {
        await recorder.stop();
      }
      const uri = recorder.uri;
      await audioManager.configureAudioMode(false);

      if (!uri) {
        showAlert(t('chat.input.recordMissingTitle'), t('chat.input.recordMissingBody'));
        return;
      }

      // Ignore recordings under 1 second to prevent accidental mic tap sends
      if (finalDuration < 1) {
        return;
      }

      onSendAudio?.(uri, finalDuration);
    } catch (err: any) {
      console.error('[ChatInputBar] Error stopping and sending recording:', err);
      showAlert(t('chat.input.recordSendFailedTitle'), getNativeSdkErrorMessage(err, t('chat.input.recordSendFailedBody')));
    }
  };

  const hasDraft = text.trim().length > 0 || Boolean(stagedMedia);
  const isSendActive = hasDraft && !isActionDisabled;

  useEffect(() => {
    const wasActive = prevSendActiveRef.current;
    prevSendActiveRef.current = isSendActive;
    if (!isSendActive) {
      // Pastikan skala tombol kirim kembali ke 1 saat tombol unmount setelah onPress/handleSend
      sendPressScale.setValue(1);
      sendRevealAnim.setValue(1);
      return;
    }
    if (wasActive) return;
    if (reduceMotion) {
      sendRevealAnim.setValue(1);
      return;
    }
    sendRevealAnim.setValue(SEND_BUTTON_ANIMATION.revealInitialScale);
    const anim = Animated.timing(sendRevealAnim, {
      toValue: 1,
      duration: SEND_BUTTON_ANIMATION.revealDurationMs,
      easing: Easing.out(Easing.cubic),
      useNativeDriver: true,
    });
    anim.start();
    return () => anim.stop();
  }, [isSendActive, reduceMotion, sendPressScale, sendRevealAnim]);

  const handleSendPressIn = () => {
    if (reduceMotion || isActionDisabled) return;
    Animated.spring(sendPressScale, {
      toValue: SEND_BUTTON_ANIMATION.pressedScale,
      friction: SEND_BUTTON_ANIMATION.springFriction,
      tension: SEND_BUTTON_ANIMATION.springTension,
      useNativeDriver: true,
    }).start();
  };

  const handleSendPressOut = () => {
    if (reduceMotion) {
      sendPressScale.setValue(1);
      return;
    }
    Animated.spring(sendPressScale, {
      toValue: 1,
      friction: SEND_BUTTON_ANIMATION.springFriction,
      tension: SEND_BUTTON_ANIMATION.springTension,
      useNativeDriver: true,
    }).start();
  };

  return (
    <View
      style={[
        styles.wrapper,
        // Minimal 16 dp saat keyboard tertutup: sebagian HP dengan navigasi gestur melaporkan inset bawah ±1 dp,
        // sehingga garis gestur menimpa tepi bawah kolom ketik (sama dengan tab bar di MainTabNavigator).
        { paddingBottom: (showEmojiPicker || isKeyboardVisible) ? 8 : Math.max(insets.bottom, 16) },
      ]}
    >
      {/* Edit Mode Preview Banner */}
      {editingMessage ? (
        <View style={styles.editBanner}>
          <View style={styles.editAccentBar} />
          <View style={styles.editInfo}>
            <IconText style={styles.editSender} numberOfLines={1}>
              {t('chat.input.editBannerTitle')}
            </IconText>
            <Text style={styles.editSnippet} numberOfLines={1}>
              {editingMessage.content}
            </Text>
          </View>
          <TouchableOpacity
            style={styles.replyCancelBtn}
            onPress={() => {
              setText('');
              onCancelEdit?.();
            }}
            hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
            activeOpacity={0.7}
          >
            <Icon name="close" size={14} color={colors.textMuted} />
          </TouchableOpacity>
        </View>
      ) : null}

      {/* Mention autocomplete (@) - @all di urutan teratas (khusus grup) + anggota room aktif */}
      {showMentionAllRow || mentionMatches.length > 0 ? (
        <ScrollView style={styles.mentionList} keyboardShouldPersistTaps="always">
          {showMentionAllRow ? (
            <TouchableOpacity
              key="__mention_all__"
              style={[styles.mentionRow, styles.mentionAllRow]}
              onPress={handleSelectMentionAll}
              activeOpacity={0.7}
            >
              <View style={styles.mentionAllIconBadge}>
                <Icon name="users" size={16} color={colors.textOnAccent} />
              </View>
              <View style={styles.mentionInfo}>
                <Text style={styles.mentionName} numberOfLines={1}>
                  @all
                </Text>
                <Text style={styles.mentionUsername} numberOfLines={1}>
                  {mentionAllMemberCount && mentionAllMemberCount > 0
                    ? t('chats.mention.allSubtitle', { count: String(mentionAllMemberCount) })
                    : t('chats.mention.allSubtitleGeneric')}
                </Text>
              </View>
            </TouchableOpacity>
          ) : null}
          {mentionMatches.map((m) => (
            <TouchableOpacity
              key={m.user_id}
              style={styles.mentionRow}
              onPress={() => handleSelectMention(m)}
              activeOpacity={0.7}
            >
              <Avatar name={m.display_name || m.username} avatarUrl={m.avatar_url} size={32} />
              <View style={styles.mentionInfo}>
                <Text style={styles.mentionName} numberOfLines={1}>
                  {m.display_name || m.username}
                </Text>
                <Text style={styles.mentionUsername} numberOfLines={1}>
                  @{m.username}
                </Text>
              </View>
            </TouchableOpacity>
          ))}
        </ScrollView>
      ) : null}

      {/* Quoted Reply Preview Banner (WhatsApp Style) */}
      {replyTo ? (
        <View style={styles.replyBanner}>
          <View style={styles.replyAccentBar} />
          <View style={styles.replyInfo}>
            <Text style={styles.replySender} numberOfLines={1}>
              {t('chat.input.replyingTo', {
                name:
                  replySenderName ||
                  (replyTo.nickname &&
                  !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(
                    replyTo.nickname
                  )
                    ? replyTo.nickname
                    : t('chat.input.defaultUser')),
              })}
            </Text>
            <IconText style={styles.replySnippet} numberOfLines={1}>
              {storedQuotePreviewText(replyTo, language)}
            </IconText>
          </View>
          <TouchableOpacity
            style={styles.replyCancelBtn}
            onPress={onCancelReply}
            hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
            activeOpacity={0.7}
          >
            <Icon name="close" size={14} color={colors.textMuted} />
          </TouchableOpacity>
        </View>
      ) : null}

      {/* Video sedang disiapkan (kompresi) */}
      {isPreparingMedia ? (
        <View style={styles.stagedBanner}>
          <View style={[styles.stagedThumbnail, styles.stagedThumbPlaceholder]}>
            <ActivityIndicator size="small" color={colors.accentPrimary} />
          </View>
          <View style={styles.stagedInfo}>
            <Text style={styles.stagedFileName} numberOfLines={1}>{t('chat.input.preparingVideo')}</Text>
            <Text style={styles.stagedFileSize}>
              {typeof mediaProgress === 'number' ? `${Math.round(mediaProgress * 100)}%` : t('chat.input.compressingHint')}
            </Text>
          </View>
        </View>
      ) : null}

      {/* Staged Media Preview Banner */}
      {stagedMedia ? (
        <View style={styles.stagedBanner}>
          <View>
            <Image
              source={{ uri: stagedMedia.mediaType === 'video' && stagedMedia.thumbUri ? stagedMedia.thumbUri : stagedMedia.uri }}
              style={styles.stagedThumbnail}
              resizeMode="cover"
            />
            {stagedMedia.mediaType === 'video' ? (
              <View style={styles.stagedPlayBadge} pointerEvents="none">
                <Icon name="play" size={18} color="#ffffff" />
              </View>
            ) : null}
          </View>
          <View style={styles.stagedInfo}>
            <Text style={styles.stagedFileName} numberOfLines={1}>
              {stagedMedia.fileName || (stagedMedia.mediaType === 'video' ? t('chat.input.attachedVideo') : t('chat.input.attachedPhoto'))}
            </Text>
            <Text style={styles.stagedFileSize}>
              {formatFileSize(stagedMedia.fileSize) || (stagedMedia.mediaType === 'video' ? t('chat.input.mediaVideo') : t('chat.input.mediaImage'))}
              {stagedMedia.mediaType === 'video' && stagedMedia.durationMs
                ? ` · ${formatRecordingTimer(Math.round(stagedMedia.durationMs / 1000))}`
                : ''}
            </Text>
          </View>
          {isUploading ? (
            <View style={styles.uploadingBadge}>
              <ActivityIndicator size="small" color={colors.accentPrimary} />
              <Text style={styles.uploadingText}>
                {stagedMedia.mediaType === 'video' && typeof mediaProgress === 'number'
                  ? t('chat.input.uploadingPct', { pct: Math.round(mediaProgress * 100) })
                  : t('chat.input.uploading')}
              </Text>
            </View>
          ) : (
            <TouchableOpacity
              style={styles.cancelButton}
              onPress={onCancelStagedMedia}
              hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
              activeOpacity={0.7}
            >
              <Icon name="close" size={16} color={colors.textSecondary} />
            </TouchableOpacity>
          )}
        </View>
      ) : null}

      {isRecording ? (
        /* WhatsApp-Style Recording Bar with Pulsing Indicator & Timer */
        <View style={styles.recordingRow}>
          <TouchableOpacity
            style={styles.cancelRecordButton}
            onPress={cancelRecording}
            activeOpacity={0.7}
            hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
          >
            <IconText style={styles.cancelRecordIcon}>🗑️</IconText>
            <Text style={styles.cancelRecordText}>{t('common.cancel')}</Text>
          </TouchableOpacity>

          <View style={styles.recordingCenter}>
            <Animated.View style={[styles.redDot, { opacity: pulseAnim }]} />
            <Text style={styles.recordingTimerText}>{formatRecordingTimer(recordingDuration)}</Text>
          </View>

          <TouchableOpacity
            style={styles.sendRecordButton}
            onPress={stopAndSendRecording}
            activeOpacity={0.7}
          >
            <Icon name="send" size={20} color="#ffffff" />
          </TouchableOpacity>
        </View>
      ) : (
        /* Standard Message Input Bar */
        <View style={styles.container}>
          {/* Emoji Picker Toggle Button */}
          <TouchableOpacity
            style={styles.emojiToggleBtn}
            onPress={handleToggleEmoji}
            disabled={disabled || isUploading}
            activeOpacity={0.7}
          >
            <IconText style={styles.emojiToggleIcon}>{showEmojiPicker ? '⌨️' : '😊'}</IconText>
          </TouchableOpacity>

          {/* Attachment Picker Trigger Button */}
          <TouchableOpacity
            style={styles.attachButton}
            onPress={() => {
              if (showEmojiPicker) setShowEmojiPicker(false);
              setShowAttachModal(true);
            }}
            disabled={isActionDisabled}
            activeOpacity={0.7}
          >
            <Icon name="attach" size={22} color={colors.textSecondary} />
          </TouchableOpacity>

          {/* Text Input / Caption */}
          <TextInput
            ref={inputRef}
            style={styles.input}
            placeholder={
              editingMessage
                ? t('chat.input.placeholderEdit')
                : stagedMedia
                ? t('chat.input.placeholderCaption')
                : t('chat.input.placeholderMessage')
            }
            placeholderTextColor={colors.textMuted}
            value={text}
            onChangeText={handleChangeText}
            onSelectionChange={(e) => {
              selectionRef.current = e.nativeEvent.selection;
            }}
            onFocus={() => setShowEmojiPicker(false)}
            multiline
            maxLength={4000}
            editable={!disabled && !isUploading}
          />

          {/* Send Button or Microphone Button (WhatsApp Dynamic Switch) */}
          {hasDraft ? (
            <Animated.View
              style={{
                transform: [{ scale: sendCombinedScale }],
              }}
            >
              <TouchableOpacity
                style={[
                  styles.sendButton,
                  isUploading || !isActionDisabled ? styles.sendButtonActive : styles.sendButtonDisabled,
                ]}
                onPress={handleSend}
                onPressIn={handleSendPressIn}
                onPressOut={handleSendPressOut}
                disabled={isActionDisabled}
                activeOpacity={0.85}
              >
                {isUploading ? (
                  <ActivityIndicator size="small" color="#ffffff" />
                ) : (
                  <Icon
                    name={editingMessage ? 'check' : 'send'}
                    size={20}
                    color={isActionDisabled ? colors.textMuted : '#ffffff'}
                  />
                )}
              </TouchableOpacity>
            </Animated.View>
          ) : (
            <TouchableOpacity
              style={[styles.micButton, isActionDisabled ? styles.micButtonDisabled : null]}
              onPress={startRecording}
              disabled={isActionDisabled}
              activeOpacity={0.7}
              accessibilityLabel={t('chat.input.recordVoiceA11y')}
            >
              <Icon name="mic" size={22} color={colors.textOnAccent} />
            </TouchableOpacity>
          )}
        </View>
      )}

      {/* Docked Emoji / Sticker Picker Tray (Replacing soft keyboard at ~280-296dp) */}
      {showEmojiPicker ? (
        onSendSticker ? (
          <StickerPickerPanel
            height={296}
            onSelectEmoji={handleSelectEmoji}
            onBackspace={handleBackspace}
            onSelectSticker={onSendSticker}
            onLockedProStickerPress={onLockedProStickerPress ?? (() => {})}
            onLongPressSticker={onLongPressPickerSticker}
            onOpenCatalog={onOpenStickerCatalog ?? (() => {})}
            onClose={() => setShowEmojiPicker(false)}
            stickerDisabled={stickerDisabled || sendDisabled}
            focusPackId={focusStickerPackId}
            focusPackNonce={focusStickerNonce}
          />
        ) : (
          <EmojiPicker
            onSelectEmoji={handleSelectEmoji}
            onBackspace={handleBackspace}
            height={280}
          />
        )
      ) : null}

      {/* Attachment Options Modal */}
      <Modal
        visible={showAttachModal}
        transparent
        statusBarTranslucent
        animationType="fade"
        onRequestClose={() => setShowAttachModal(false)}
      >
        <KeyboardAvoidingView
          behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
          style={styles.modalBackdrop}
        >
          <Pressable style={StyleSheet.absoluteFill} onPress={() => setShowAttachModal(false)} />
          <Pressable
            style={[styles.modalSheet, { paddingBottom: Math.max(insets.bottom, spacing.lg) }]}
            onPress={(e) => e.stopPropagation()}
          >
            <View style={styles.modalHeader}>
              <Text style={styles.modalTitle}>{t('chat.input.attachModalTitle')}</Text>
              <TouchableOpacity
                onPress={() => setShowAttachModal(false)}
                hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}
              >
                <Icon name="close" size={20} color={colors.textMuted} />
              </TouchableOpacity>
            </View>

            <View style={styles.optionsRow}>
              <TouchableOpacity
                style={styles.optionCard}
                onPress={handleSelectCamera}
                activeOpacity={0.7}
              >
                <View style={[styles.optionIconCircle, styles.cameraCircle]}>
                  <Icon name="camera" size={28} color={colors.accentHover} />
                </View>
                <Text style={styles.optionLabel}>{t('chat.input.attachCamera')}</Text>
              </TouchableOpacity>

              <TouchableOpacity
                style={styles.optionCard}
                onPress={handleSelectVideo}
                activeOpacity={0.7}
              >
                <View style={[styles.optionIconCircle, styles.cameraCircle]}>
                  <Icon name="video" size={28} color={colors.accentHover} />
                </View>
                <Text style={styles.optionLabel}>{t('chat.input.attachVideo')}</Text>
              </TouchableOpacity>

              <TouchableOpacity
                style={styles.optionCard}
                onPress={handleSelectGallery}
                activeOpacity={0.7}
              >
                <View style={[styles.optionIconCircle, styles.galleryCircle]}>
                  <Icon name="image" size={28} color={colors.accentHover} />
                </View>
                <Text style={styles.optionLabel}>{t('chat.input.attachGallery')}</Text>
              </TouchableOpacity>
            </View>
          </Pressable>
        </KeyboardAvoidingView>
      </Modal>
    </View>
  );
};

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
  wrapper: {
    backgroundColor: 'transparent',
    paddingTop: 6,
  },
  mentionList: {
    maxHeight: 220,
    backgroundColor: colors.glassSurfaceStrong,
    borderRadius: 18,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    marginHorizontal: 10,
    marginBottom: 8,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 3 },
    shadowOpacity: isDark ? 0.24 : 0.06,
    shadowRadius: 10,
    elevation: 3,
  },
  mentionRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 8,
    paddingHorizontal: 12,
  },
  mentionAllRow: {
    backgroundColor: colors.tintAccent10,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.borderSubtle,
  },
  mentionAllIconBadge: {
    width: 32,
    height: 32,
    borderRadius: 16,
    backgroundColor: colors.accentFill,
    alignItems: 'center',
    justifyContent: 'center',
  },
  mentionInfo: {
    flex: 1,
    marginLeft: 10,
  },
  mentionName: {
    color: colors.textPrimary,
    fontSize: 14,
    fontWeight: '600',
  },
  mentionUsername: {
    color: colors.textMuted,
    fontSize: 12,
  },
  stagedBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.glassSurfaceStrong,
    borderRadius: 18,
    padding: 10,
    marginHorizontal: 10,
    marginBottom: 8,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 3 },
    shadowOpacity: isDark ? 0.24 : 0.06,
    shadowRadius: 10,
    elevation: 3,
  },
  editBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.glassSurfaceStrong,
    borderRadius: 18,
    paddingVertical: 8,
    paddingHorizontal: 12,
    marginHorizontal: 10,
    marginBottom: 8,
    borderWidth: 1,
    borderColor: colors.colorCyanNeon,
    overflow: 'hidden',
    position: 'relative',
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 3 },
    shadowOpacity: isDark ? 0.24 : 0.06,
    shadowRadius: 10,
    elevation: 3,
  },
  editAccentBar: {
    position: 'absolute',
    left: 0,
    top: 0,
    bottom: 0,
    width: 4,
    backgroundColor: colors.colorCyanNeon,
    borderTopLeftRadius: 18,
    borderBottomLeftRadius: 18,
  },
  editInfo: {
    flex: 1,
    marginLeft: 6,
    justifyContent: 'center',
  },
  editSender: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.colorCyanNeon,
    marginBottom: 2,
  },
  editSnippet: {
    fontSize: 12,
    color: colors.textSecondary,
  },
  replyBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.glassSurfaceStrong,
    borderRadius: 18,
    paddingVertical: 8,
    paddingHorizontal: 12,
    marginHorizontal: 10,
    marginBottom: 8,
    borderWidth: 1,
    borderColor: colors.glassBorder,
    overflow: 'hidden',
    position: 'relative',
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 3 },
    shadowOpacity: isDark ? 0.24 : 0.06,
    shadowRadius: 10,
    elevation: 3,
  },
  replyAccentBar: {
    position: 'absolute',
    left: 0,
    top: 0,
    bottom: 0,
    width: 4,
    backgroundColor: colors.accentFill,
    borderTopLeftRadius: 18,
    borderBottomLeftRadius: 18,
  },
  replyInfo: {
    flex: 1,
    marginLeft: 6,
    justifyContent: 'center',
  },
  replySender: {
    fontSize: 12,
    fontWeight: '700',
    color: colors.accentPrimary,
    marginBottom: 2,
  },
  replySnippet: {
    fontSize: 12,
    color: colors.textSecondary,
  },
  replyCancelBtn: {
    width: 24,
    height: 24,
    borderRadius: 12,
    backgroundColor: 'rgba(255, 255, 255, 0.08)',
    justifyContent: 'center',
    alignItems: 'center',
    marginLeft: 8,
  },
  stagedThumbnail: {
    width: 48,
    height: 48,
    borderRadius: 8,
    backgroundColor: colors.bgInput,
  },
  stagedThumbPlaceholder: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  stagedPlayBadge: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    bottom: 0,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: 'rgba(0,0,0,0.25)',
    borderRadius: 8,
  },
  stagedInfo: {
    flex: 1,
    marginLeft: 10,
    justifyContent: 'center',
  },
  stagedFileName: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  stagedFileSize: {
    fontSize: 11,
    color: colors.textMuted,
    marginTop: 2,
  },
  uploadingBadge: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: 8,
  },
  uploadingText: {
    fontSize: 11,
    color: colors.accentPrimary,
    fontWeight: '500',
  },
  cancelButton: {
    width: 28,
    height: 28,
    borderRadius: 14,
    backgroundColor: 'rgba(255, 255, 255, 0.08)',
    justifyContent: 'center',
    alignItems: 'center',
    marginLeft: 8,
  },
  container: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    marginHorizontal: 10,
    borderRadius: 26,
    backgroundColor: colors.glassSurfaceStrong,
    borderWidth: 1,
    borderColor: colors.cardBorderSoft,
    paddingHorizontal: 6,
    paddingVertical: 5,
    gap: spacing.xs,
    elevation: 1,
  },
  emojiToggleBtn: {
    width: 38,
    height: 38,
    borderRadius: 19,
    backgroundColor: colors.bgInput,
    justifyContent: 'center',
    alignItems: 'center',
    marginBottom: 1,
  },
  emojiToggleIcon: {
    fontSize: 18,
  },
  attachButton: {
    width: 38,
    height: 38,
    borderRadius: 19,
    backgroundColor: colors.bgInput,
    justifyContent: 'center',
    alignItems: 'center',
    marginBottom: 1,
  },
  input: {
    flex: 1,
    minHeight: 38,
    maxHeight: 120,
    backgroundColor: 'transparent',
    borderRadius: 18,
    paddingHorizontal: 10,
    paddingTop: Platform.OS === 'ios' ? 9 : 7,
    paddingBottom: Platform.OS === 'ios' ? 9 : 7,
    fontSize: 15,
    color: colors.textPrimary,
  },
  sendButton: {
    width: 40,
    height: 40,
    borderRadius: 20,
    justifyContent: 'center',
    alignItems: 'center',
    marginBottom: 1,
  },
  sendButtonActive: {
    backgroundColor: isDark ? colors.accentFill : '#147ae6',
    elevation: 1,
  },
  sendButtonDisabled: {
    backgroundColor: colors.bgCardSolid,
  },
  sendIconDisabled: {
    color: colors.textMuted,
  },
  modalBackdrop: {
    flex: 1,
    backgroundColor: colors.bgOverlay,
    justifyContent: 'flex-end',
  },
  modalSheet: {
    backgroundColor: colors.glassSurfaceStrong,
    borderTopLeftRadius: 24,
    borderTopRightRadius: 24,
    paddingTop: spacing.md,
    paddingHorizontal: spacing.lg,
    borderWidth: 1,
    borderBottomWidth: 0,
    borderColor: colors.glassBorder,
  },
  modalHeader: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    marginBottom: spacing.md,
  },
  modalTitle: {
    fontSize: 16,
    fontWeight: '700',
    color: colors.textPrimary,
  },
  optionsRow: {
    flexDirection: 'row',
    justifyContent: 'space-around',
    paddingVertical: spacing.sm,
  },
  optionCard: {
    alignItems: 'center',
    gap: 8,
  },
  optionIconCircle: {
    width: 60,
    height: 60,
    borderRadius: 30,
    justifyContent: 'center',
    alignItems: 'center',
  },
  cameraCircle: {
    backgroundColor: 'rgba(236, 72, 153, 0.15)',
    borderWidth: 1,
    borderColor: 'rgba(236, 72, 153, 0.4)',
  },
  galleryCircle: {
    backgroundColor: colors.tintAccent20,
    borderWidth: 1,
    borderColor: colors.tintAccent30,
  },
  optionLabel: {
    fontSize: 13,
    fontWeight: '600',
    color: colors.textPrimary,
  },
  micButton: {
    width: 40,
    height: 40,
    borderRadius: 20,
    backgroundColor: isDark ? colors.accentFill : '#147ae6',
    justifyContent: 'center',
    alignItems: 'center',
    marginBottom: 1,
    elevation: 1,
  },
  micButtonDisabled: {
    opacity: 0.5,
  },
  recordingRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginHorizontal: 10,
    backgroundColor: colors.glassSurfaceStrong,
    borderRadius: 26,
    borderWidth: 1,
    borderColor: colors.cardBorderSoft,
    paddingHorizontal: 12,
    height: 50,
    elevation: 1,
  },
  cancelRecordButton: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 6,
    paddingHorizontal: 10,
    borderRadius: 16,
    backgroundColor: colors.tintError10,
  },
  cancelRecordIcon: {
    fontSize: 13,
    marginRight: 4,
  },
  cancelRecordText: {
    fontSize: 13,
    color: colors.colorDanger,
    fontWeight: '600',
  },
  recordingCenter: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  redDot: {
    width: 10,
    height: 10,
    borderRadius: 5,
    backgroundColor: colors.dangerFill,
  },
  recordingTimerText: {
    fontSize: 15,
    fontWeight: '700',
    color: colors.textPrimary,
    fontVariant: ['tabular-nums'],
  },
  sendRecordButton: {
    width: 36,
    height: 36,
    borderRadius: 18,
    backgroundColor: colors.accentFill,
    justifyContent: 'center',
    alignItems: 'center',
  },
});
};
