/**
 * WuzzChat Mobile - Background Notification Decryption Task
 * WhatsApp/Signal-style client-side E2EE background decryption.
 * 
 * Flow:
 * 1. Backend sends data-only silent FCM push containing encrypted ciphertext & sender metadata.
 * 2. Android wakes up this background task handler.
 * 3. Handler reads local user E2EE Private Key from SecureStore.
 * 4. Derives AES key with sender's public key and decrypts ciphertext locally in background.
 * 5. Schedules/Presents local notification to Android notification bar with decrypted plaintext.
 */

import { Platform } from 'react-native';
import { secureStorage } from './secureStorage';
import { tStatic } from '../i18n/translate';
import { isIncomingCallPushStale } from '../utils/callLifecycle';
import { formatVoiceNotificationBody } from '../utils/voiceSession';
import {
  decryptText,
  isEncryptedMessage,
} from './crypto';
import { ensureRoomAESKey } from './roomKeyStore';
import {
  DEFAULT_NOTIFICATION_CHANNEL_ID,
  MENTION_NOTIFICATION_CHANNEL_ID,
  CALL_NOTIFICATION_CHANNEL_ID,
} from './notificationService';

export const BACKGROUND_NOTIFICATION_TASK = 'WUZZ_BACKGROUND_NOTIFICATION_DECRYPT';

/**
 * Safely loads TaskManager and Notifications modules to guard against Expo Go runtime restrictions.
 */
function getExpoModules() {
  try {
    const TaskManager = require('expo-task-manager');
    const Notifications = require('expo-notifications');
    return { TaskManager, Notifications };
  } catch (err) {
    console.warn('[notificationBackgroundTask] Native background modules unavailable:', err);
    return null;
  }
}

/**
 * Decrypts notification data payload and formats user-friendly title and body.
 */
export async function decryptNotificationPayload(data: Record<string, any>): Promise<{
  title: string;
  body: string;
  channelId: string;
  isDecrypted: boolean;
}> {
  const senderNickname = data.sender_nickname || data.title || 'WuzzChat';
  const isMention =
    data.is_mention === 'true' ||
    data.is_mention === true ||
    (typeof data.tag === 'string' && data.tag.includes('mention'));
  const isMentionAll =
    isMention &&
    typeof data.mention_kind === 'string' &&
    data.mention_kind.toLowerCase() === 'all';

  let title = senderNickname;
  if (isMentionAll) {
    title = `🔔 ${senderNickname} menyebut semua orang`;
  } else if (isMention) {
    title = `🔔 ${senderNickname} menyebut Anda`;
  }
  const channelId = isMention
    ? MENTION_NOTIFICATION_CHANNEL_ID
    : DEFAULT_NOTIFICATION_CHANNEL_ID;

  // notif_text: teks notifikasi sistem dari backend (permohonan bergabung, status permohonan, memori). Backend hanya
  // mengisinya untuk push tanpa encrypted_content, jadi tidak pernah berisi pesan chat.
  const rawContent = data.encrypted_content || data.body || data.notif_text || '';
  const senderPubKey = data.sender_public_key;
  const roomId = data.room_id;
  const mediaType = data.media_type;

  // 1. Fallback untuk pesan non-terenkripsi (misal notifikasi sistem/pengumuman/kartu voice room)
  if (!isEncryptedMessage(rawContent)) {
    if (mediaType === 'voice_room_card' || data.event_type === 'voice_room_started') {
      return {
        title,
        body: formatVoiceNotificationBody(rawContent),
        channelId,
        isDecrypted: true,
      };
    }
    let body = rawContent || 'Pesan baru diterima';
    if (mediaType) {
      body = formatMediaSnippet(mediaType);
    }
    return { title, body, channelId, isDecrypted: true };
  }

  // 2. Dekripsi pesan E2EE jika private key dan public key pengirim tersedia
  try {
    const currentUserId = await secureStorage.getCurrentUserId();
    if (!currentUserId) {
      console.warn('[notificationBackgroundTask] No logged in user found in SecureStorage');
      return {
        title,
        body: formatEncryptedFallback(mediaType),
        channelId,
        isDecrypted: false,
      };
    }

    const keyPair = await secureStorage.getE2EEKeyPair(currentUserId);
    if (!keyPair || !keyPair.privateKeyHex) {
      console.warn('[notificationBackgroundTask] E2EE keypair not found for user', currentUserId);
      return {
        title,
        body: formatEncryptedFallback(mediaType),
        channelId,
        isDecrypted: false,
      };
    }

    if (!senderPubKey || !roomId) {
      console.warn('[notificationBackgroundTask] Missing sender_public_key or room_id in push payload');
      return {
        title,
        body: formatEncryptedFallback(mediaType),
        channelId,
        isDecrypted: false,
      };
    }

    // Derive symmetric AES key & decrypt
    const aesKey = await ensureRoomAESKey(currentUserId, keyPair.privateKeyHex, senderPubKey, roomId);
    const decryptedText = decryptText(aesKey, rawContent);

    let displayBody = decryptedText;
    if (mediaType && (!displayBody || displayBody === rawContent)) {
      displayBody = formatMediaSnippet(mediaType);
    }

    return {
      title,
      body: displayBody || 'Pesan baru',
      channelId,
      isDecrypted: true,
    };
  } catch (err) {
    console.warn('[notificationBackgroundTask] Decryption error in background task:', err);
    return {
      title,
      body: formatEncryptedFallback(mediaType),
      channelId,
      isDecrypted: false,
    };
  }
}

function formatMediaSnippet(mediaType?: string): string {
  switch (mediaType) {
    case 'image':
      return '📷 Mengirim foto';
    case 'audio':
      return '🎤 Mengirim pesan suara';
    case 'document':
      return '📄 Mengirim dokumen';
    case 'video':
      return '🎥 Mengirim video';
    case 'sticker':
      return tStatic('stickers.pushSent');
    case 'voice_room_card':
      return '🎙️ Obrolan suara';
    default:
      return '📎 Mengirim lampiran';
  }
}

function formatEncryptedFallback(mediaType?: string): string {
  if (mediaType) {
    return formatMediaSnippet(mediaType);
  }
  return '🔒 Pesan Baru (Terenkripsi)';
}

// Inisialisasi background task definition di level module
const modules = getExpoModules();
if (modules && modules.TaskManager && typeof modules.TaskManager.defineTask === 'function') {
  try {
    modules.TaskManager.defineTask(
      BACKGROUND_NOTIFICATION_TASK,
      async ({ data, error, executionInfo }: any) => {
        if (error) {
          console.warn('[notificationBackgroundTask] Background task error:', error);
          return;
        }

        try {
          const notificationData =
            data?.notification?.data ||
            data?.notification?.request?.content?.data ||
            data?.data ||
            data ||
            {};

          const notifType = notificationData.type;

          // 1. Tangani pembatalan panggilan masuk (call_cancelled)
          if (notifType === 'call_cancelled') {
            const roomId = notificationData.room_id || '';
            const callId = notificationData.call_id || '';
            if (modules.Notifications && typeof modules.Notifications.dismissNotificationAsync === 'function') {
              if (roomId) await modules.Notifications.dismissNotificationAsync('call_' + roomId).catch(() => {});
              if (callId) await modules.Notifications.dismissNotificationAsync('call_' + callId).catch(() => {});
              if (roomId && callId) await modules.Notifications.dismissNotificationAsync(`call_${roomId}_${callId}`).catch(() => {});
              if (callId) await modules.Notifications.dismissNotificationAsync(callId).catch(() => {});
              console.log('[notificationBackgroundTask] Dismissed call notification for room:', roomId, 'callId:', callId);
            }
            return;
          }

          // 2. Tangani panggilan suara masuk (call_incoming)
          if (notifType === 'call_incoming') {
            // Tolak push panggilan yang sudah usang (> 65 dtk) agar HP tidak berdering terlambat
            if (isIncomingCallPushStale(notificationData.timestamp)) {
              console.log('[notificationBackgroundTask] Mengabaikan notifikasi panggilan usang');
              return;
            }
            const currentUserId = await secureStorage.getCurrentUserId();
            const userData = await secureStorage.getUserData<{ id?: string; username?: string }>();
            const callerId = String(notificationData.caller_id || '');
            if (
              (currentUserId && callerId === currentUserId) ||
              (userData?.id && callerId === userData.id) ||
              (userData?.username && callerId === userData.username)
            ) {
              console.log('[notificationBackgroundTask] Mengabaikan notifikasi panggilan masuk dari akun sendiri:', callerId);
              return;
            }

            const callerName = notificationData.caller_nickname || 'Pengguna WuzzChat';
            const roomId = notificationData.room_id || '';
            const callId = notificationData.call_id || '';
            // Gunakan identifier unik per call_id agar panggilan kedua dari kontak sama tetap bisa diketuk
            const callIdentifier = callId
              ? (roomId ? `call_${roomId}_${callId}` : `call_${callId}`)
              : `call_${roomId || 'unknown'}_${Date.now()}`;

            if (modules.Notifications && typeof modules.Notifications.scheduleNotificationAsync === 'function') {
              await modules.Notifications.scheduleNotificationAsync({
                identifier: callIdentifier,
                content: {
                  title: '📞 Panggilan Suara Masuk',
                  body: `${callerName} memanggil Anda...`,
                  data: {
                    ...notificationData,
                    is_call: true,
                    is_locally_decrypted: true,
                    // FIX: Pastikan SDP offer selalu diteruskan ke notifikasi lokal agar
                    // pendingOfferSdpRef.current tidak null saat user membuka app dari notifikasi.
                    // Tanpa ini, acceptCall() akan menggunakan fallback SDP dummy → audio tidak nyambung.
                    sdp: notificationData.sdp || '',
                  },
                  sound: 'default',
                  badge: 1,
                  priority: 'max',
                  ...(Platform.OS === 'android'
                    ? {
                        channelId: CALL_NOTIFICATION_CHANNEL_ID,
                        color: '#10B981',
                      }
                    : {}),
                },
                trigger: null, // tampilkan seketika (0ms)
              });
              console.log('[notificationBackgroundTask] Incoming call notification posted:', callerName);
            }
            return;
          }

          // 3. Tangani pesan teks biasa / media E2EE
          const { title, body, channelId } = await decryptNotificationPayload(notificationData);

          // Tampilkan notifikasi lokal di status bar Android
          if (modules.Notifications && typeof modules.Notifications.scheduleNotificationAsync === 'function') {
            await modules.Notifications.scheduleNotificationAsync({
              content: {
                title,
                body,
                data: { ...notificationData, is_locally_decrypted: true },
                sound: 'default',
                badge: 1,
                ...(Platform.OS === 'android' ? { channelId, color: '#0462E8' } : {}),
              },
              trigger: null, // tampilkan seketika (0ms)
            });
            console.log('[notificationBackgroundTask] Local notification successfully posted to status bar:', title);
          }
        } catch (taskExecErr) {
          console.warn('[notificationBackgroundTask] Execution failed:', taskExecErr);
        }
      }
    );
    console.log('[notificationBackgroundTask] Registered TaskManager definition:', BACKGROUND_NOTIFICATION_TASK);
  } catch (regErr) {
    console.warn('[notificationBackgroundTask] Failed to define background task:', regErr);
  }
}
