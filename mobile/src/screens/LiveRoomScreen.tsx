/**
 * LiveRoomScreen — Ruang Siaran Exclusive Group Live Streaming (Vertical ala TikTok Live).
 * Mematuhi isolasi header di luar KeyboardAvoidingView (Android 11-16+), safe-area insets,
 * 0 emoji mentah di UI chrome, dan integrasi Foreground Service kamera/mikrofon saat publish.
 */

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ActivityIndicator,
  BackHandler,
  FlatList,
  KeyboardAvoidingView,
  Platform,
  StyleSheet,
  Text,
  TextInput,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { LiveGift, LiveSession } from '../api/live';
import { BottomSheetModal } from '../components/BottomSheetModal';
import { Icon } from '../components/Icon';
import { GiftAnimationOverlay } from '../components/live/GiftAnimationOverlay';
import { GiftDrawer } from '../components/live/GiftDrawer';
import { LiveMediaViewport } from '../components/live/LiveMediaViewport';
import { StageControlSheet } from '../components/live/StageControlSheet';
import { useAuth } from '../context/AuthContext';
import { LiveChatEntry, useLive } from '../context/LiveContext';
import { useLiveBroadcast } from '../hooks/useLiveBroadcast';
import { useI18n } from '../i18n';
import { showAlert } from '../services/dialog';
import { liveForegroundService } from '../services/liveForegroundService';
import { websocketClient } from '../services/websocket';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../theme';
import {
  computeEffectiveDuration,
  computeLiveViewerDisplayCount,
  formatLiveDuration,
} from '../utils/liveSession';

export interface LiveRoomScreenProps {
  onClose: () => void;
  onOpenStarsWallet?: () => void;
}

// Komponen timer mandiri agar interval 1 detik tidak memicu re-render seluruh subtree LiveRoomScreen
const LiveDurationTimer: React.FC<{ session: LiveSession; style: any }> = React.memo(
  ({ session, style }) => {
    const [elapsedSec, setElapsedSec] = useState(() => computeEffectiveDuration(session, Date.now()));
    useEffect(() => {
      setElapsedSec(computeEffectiveDuration(session, Date.now()));
      const timer = setInterval(() => {
        setElapsedSec(computeEffectiveDuration(session, Date.now()));
      }, 1000);
      return () => clearInterval(timer);
    }, [session.id, session.status, session.resumed_at, session.active_duration_seconds]);

    return (
      <Text style={style}>
        {formatLiveDuration(elapsedSec)} · {session.total_gift_stars} Star
      </Text>
    );
  }
);

export const LiveRoomScreen: React.FC<LiveRoomScreenProps> = ({
  onClose,
  onOpenStarsWallet,
}) => {
  const { colors } = useTheme();
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const insets = useSafeAreaInsets();
  const { user } = useAuth();
  const {
    config,
    activeRoom,
    pauseActiveLive,
    endActiveLive,
    leaveRoomLocal,
    sendLiveChat,
    sendLiveGift,
    requestStage,
    manageStage,
    moderateViewer,
  } = useLive();

  const [chatText, setChatText] = useState('');
  const [isMicMuted, setIsMicMuted] = useState(false);
  const [isCameraOff, setIsCameraOff] = useState(false);
  const [showGiftDrawer, setShowGiftDrawer] = useState(false);
  const [showStageSheet, setShowStageSheet] = useState(false);
  const [showHostExitSheet, setShowHostExitSheet] = useState(false);
  const [moderationTarget, setModerationTarget] = useState<{ userId: string; name: string } | null>(null);
  const [actionBusy, setActionBusy] = useState(false);
  const [sdkViewerCount, setSdkViewerCount] = useState(0);
  const [sdkMediaConnected, setSdkMediaConnected] = useState(false);

  const handleMediaViewerCountChange = useCallback((count: number, connected: boolean) => {
    setSdkViewerCount(count);
    setSdkMediaConnected(connected);
  }, []);

  const chatListRef = useRef<FlatList<LiveChatEntry>>(null);
  const kickedHandledRef = useRef(false);

  const session = activeRoom?.session ?? null;
  const isHostOrCreator = Boolean(
    session && user?.id && (session.host_user_id === user.id || session.creator_id === user.id)
  );
  const eligibleToPublish = Boolean(activeRoom?.canPublish && !activeRoom.isKicked && !activeRoom.endedReason && session?.status === 'live');
  const { canPublish, broadcastError, retry } = useLiveBroadcast(
    eligibleToPublish ? session?.id : undefined,
    session?.title ?? '',
    Boolean(activeRoom?.isHost)
  );

  // Pastikan WS tergabung ke room grup agar event Live (chat, gift, stage, viewer) tetap diterima
  // walau LiveRoomScreen dibuka dari Dashboard Manajemen Live tanpa lewat ChatScreen.
  useEffect(() => {
    const groupId = session?.group_id;
    if (!groupId) return;
    websocketClient.joinRoom(groupId);
    let first = true;
    const unsub = websocketClient.onStateChange((state) => {
      const wasFirst = first;
      first = false;
      if (state === 'connected' && !wasFirst) {
        websocketClient.joinRoom(groupId);
      }
    });
    return () => {
      unsub();
    };
  }, [session?.group_id]);

  // Jaga layar HP tetap menyala selama sesi Live berjalan (Host, tamu panggung, maupun penonton),
  // lalu lepaskan otomatis saat keluar layar Live atau sesi dijeda/berakhir agar baterai tetap hemat.
  const shouldKeepScreenOn = Boolean(
    session && session.status === 'live' && !activeRoom?.endedReason
  );
  useEffect(() => {
    liveForegroundService.setKeepScreenOn(shouldKeepScreenOn);
    return () => {
      liveForegroundService.setKeepScreenOn(false);
    };
  }, [shouldKeepScreenOn]);

  // Tangani kick dari Host
  useEffect(() => {
    if (activeRoom?.isKicked && !kickedHandledRef.current) {
      kickedHandledRef.current = true;
      liveForegroundService.stopLiveBroadcast();
      showAlert('Dikeluarkan dari Live', 'Host mengeluarkan Anda dari sesi Live ini.');
      leaveRoomLocal();
      onClose();
    }
  }, [activeRoom?.isKicked, leaveRoomLocal, onClose]);

  const pendingStageRequests = useMemo(() => {
    if (!activeRoom) return 0;
    return activeRoom.stageParticipants.filter((p) => p.state === 'requested').length;
  }, [activeRoom]);

  const handlePressExit = useCallback(() => {
    if (!activeRoom) {
      onClose();
      return;
    }
    if (isHostOrCreator && activeRoom.session.status === 'live') {
      setShowHostExitSheet(true);
      return;
    }
    liveForegroundService.stopLiveBroadcast();
    leaveRoomLocal();
    onClose();
  }, [activeRoom, isHostOrCreator, leaveRoomLocal, onClose]);

  // Tangkap tombol Back fisik Android agar Host melihat dialog Jeda/Akhiri, bukan keluar mendadak
  useEffect(() => {
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      if (showHostExitSheet) {
        setShowHostExitSheet(false);
        return true;
      }
      if (showGiftDrawer) {
        setShowGiftDrawer(false);
        return true;
      }
      if (showStageSheet) {
        setShowStageSheet(false);
        return true;
      }
      if (moderationTarget) {
        setModerationTarget(null);
        return true;
      }
      handlePressExit();
      return true;
    });
    return () => sub.remove();
  }, [showHostExitSheet, showGiftDrawer, showStageSheet, moderationTarget, handlePressExit]);

  const handleHostPause = async () => {
    if (actionBusy) return;
    setActionBusy(true);
    try {
      await pauseActiveLive();
      liveForegroundService.stopLiveBroadcast();
      setShowHostExitSheet(false);
      onClose();
    } catch (err: any) {
      showAlert('Gagal Menjeda', err?.message || 'Tidak dapat menjeda sesi Live.');
    } finally {
      setActionBusy(false);
    }
  };

  const handleHostEnd = async () => {
    if (actionBusy) return;
    setActionBusy(true);
    try {
      await endActiveLive();
      liveForegroundService.stopLiveBroadcast();
      setShowHostExitSheet(false);
      onClose();
    } catch (err: any) {
      showAlert('Gagal Mengakhiri', err?.message || 'Tidak dapat mengakhiri sesi Live.');
    } finally {
      setActionBusy(false);
    }
  };

  const handleSendChat = () => {
    const clean = chatText.trim();
    if (!clean) return;
    if (sendLiveChat(clean)) {
      setChatText('');
    }
  };

  const handleSendGift = async (gift: LiveGift, quantity: number): Promise<number | null> => {
    const res = await sendLiveGift(gift.code, quantity);
    return res ? res.balance : null;
  };

  if (!activeRoom || !session) {
    return (
      <View style={[styles.emptyRoot, { paddingTop: insets.top }]}>
        <Text style={styles.emptyTitle}>Sesi Live tidak aktif</Text>
        <TouchableOpacity style={styles.emptyBtn} onPress={onClose}>
          <Text style={styles.emptyBtnText}>Kembali</Text>
        </TouchableOpacity>
      </View>
    );
  }

  return (
    <View style={styles.root}>
      {/* Background Video Stage (Pluggable LiveKit Adapter) */}
      <LiveMediaViewport
        wsUrl={activeRoom.token.ws_url}
        accessToken={activeRoom.token.access_token}
        provider={activeRoom.token.provider}
        videoProfile={activeRoom.videoProfile}
        hostUserId={session.host_user_id}
        hostTitle={session.title}
        isHost={activeRoom.isHost}
        canPublish={canPublish}
        isMicMuted={isMicMuted}
        isCameraOff={isCameraOff}
        stageParticipants={activeRoom.stageParticipants}
        onViewerCountChange={handleMediaViewerCountChange}
      />

      {/* HEADER TERISOLASI DI LUAR KeyboardAvoidingView (Aturan Android 11-16+) */}
      <View style={[styles.topBar, { paddingTop: Math.max(insets.top, spacing.md) }]}>
        <View style={styles.topLeft}>
          <View style={styles.liveBadge}>
            <View style={styles.liveDot} />
            <Text style={styles.liveBadgeText}>
              {session.status === 'paused' ? 'JEDA' : session.status === 'ended' ? 'SELESAI' : 'LIVE'}
            </Text>
          </View>
          <View style={styles.titleWrap}>
            <Text style={styles.sessionTitle} numberOfLines={1}>
              {session.title}
            </Text>
            <LiveDurationTimer session={session} style={styles.timerText} />
          </View>
        </View>

        <View style={styles.topRight}>
          <View style={styles.viewerPill}>
            <Icon name="users" size={14} color={colors.textOnAccent} />
            <Text style={styles.viewerText}>
              {computeLiveViewerDisplayCount(
                session.current_viewers,
                sdkViewerCount,
                sdkMediaConnected
              )}
            </Text>
          </View>
          <TouchableOpacity
            style={styles.closeBtn}
            onPress={handlePressExit}
            activeOpacity={0.85}
            accessibilityRole="button"
            accessibilityLabel={isHostOrCreator ? 'Keluar atau akhiri Live' : 'Tutup Live'}
          >
            <Icon name="close" size={18} color={colors.textOnAccent} />
          </TouchableOpacity>
        </View>
      </View>

      {broadcastError && (
        <View style={styles.endedNotice}>
          <Text accessibilityRole="alert" style={styles.endedNoticeText}>{broadcastError}</Text>
          <TouchableOpacity onPress={retry} style={styles.broadcastRetry} accessibilityRole="button">
            <Text style={styles.endedNoticeText}>{t('live.broadcast.retry')}</Text>
          </TouchableOpacity>
        </View>
      )}

      {/* Banner status saat sesi dijeda atau selesai dari jarak jauh */}
      {activeRoom.endedReason ? (
        <View style={styles.endedNotice}>
          <Text style={styles.endedNoticeText}>
            {activeRoom.endedReason === 'paused'
              ? 'Host menjeda sementara siaran ini. Tiket Anda tetap berlaku saat Host melanjutkan.'
              : 'Siaran Live telah berakhir.'}
          </Text>
          <TouchableOpacity style={styles.endedExitBtn} onPress={handlePressExit}>
            <Text style={styles.endedExitBtnText}>Kembali ke Grup</Text>
          </TouchableOpacity>
        </View>
      ) : null}

      {/* AREA CHAT & KONTROL BAWAH DI DALAM KeyboardAvoidingView */}
      <KeyboardAvoidingView
        style={styles.bottomArea}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
      >
        <GiftAnimationOverlay combos={activeRoom.giftCombos} />

        <View style={styles.chatContainer}>
          <FlatList
            ref={chatListRef}
            data={activeRoom.chatMessages}
            keyExtractor={(item) => item.id}
            showsVerticalScrollIndicator={false}
            onContentSizeChange={() => chatListRef.current?.scrollToEnd({ animated: true })}
            renderItem={({ item }) => (
              <TouchableOpacity
                style={styles.chatBubble}
                disabled={!isHostOrCreator || item.senderId === user?.id}
                onPress={() => setModerationTarget({ userId: item.senderId, name: item.senderName })}
                activeOpacity={0.8}
              >
                <Text style={styles.chatText}>
                  <Text style={styles.chatSender}>{item.senderName}: </Text>
                  {item.content}
                </Text>
              </TouchableOpacity>
            )}
          />
        </View>

        <View style={[styles.controlBar, { paddingBottom: Math.max(insets.bottom, spacing.md) }]}>
          <View style={styles.inputWrap}>
            <TextInput
              style={styles.chatInput}
              placeholder="Tulis komentar..."
              placeholderTextColor="rgba(255,255,255,0.65)"
              value={chatText}
              onChangeText={setChatText}
              maxLength={300}
              returnKeyType="send"
              onSubmitEditing={handleSendChat}
            />
            {chatText.trim().length > 0 && (
              <TouchableOpacity style={styles.sendIconBtn} onPress={handleSendChat}>
                <Icon name="send" size={16} color={colors.textOnAccent} />
              </TouchableOpacity>
            )}
          </View>

          {canPublish && (
            <>
              <TouchableOpacity
                style={[styles.circleAction, isMicMuted && styles.circleActionDanger]}
                onPress={() => setIsMicMuted((v) => !v)}
                accessibilityLabel={isMicMuted ? 'Nyalakan mikrofon' : 'Bisukan mikrofon'}
              >
                <Icon name={isMicMuted ? 'mute' : 'mic'} size={18} color={colors.textOnAccent} />
              </TouchableOpacity>
              <TouchableOpacity
                style={[styles.circleAction, isCameraOff && styles.circleActionDanger]}
                onPress={() => setIsCameraOff((v) => !v)}
                accessibilityLabel={isCameraOff ? 'Nyalakan kamera' : 'Matikan kamera'}
              >
                <Icon name="video" size={18} color={colors.textOnAccent} />
              </TouchableOpacity>
            </>
          )}

          <TouchableOpacity
            style={styles.circleAction}
            onPress={() => setShowStageSheet(true)}
            accessibilityLabel="Kelola panggung"
          >
            <Icon name="userPlus" size={18} color={colors.textOnAccent} />
            {isHostOrCreator && pendingStageRequests > 0 && (
              <View style={styles.badgeDot}>
                <Text style={styles.badgeDotText}>{pendingStageRequests}</Text>
              </View>
            )}
          </TouchableOpacity>

          {config?.live_gifts_enabled && (
            <TouchableOpacity
              style={[styles.circleAction, styles.giftCircle]}
              onPress={() => setShowGiftDrawer(true)}
              accessibilityLabel="Kirim Gift Star"
            >
              <Icon name="star" size={18} color={colors.textOnAccent} />
            </TouchableOpacity>
          )}
        </View>
      </KeyboardAvoidingView>

      {/* Drawer Gift Dinamis */}
      <GiftDrawer
        visible={showGiftDrawer}
        gifts={config?.gifts || []}
        onClose={() => setShowGiftDrawer(false)}
        onSendGift={handleSendGift}
        onOpenStarsWallet={onOpenStarsWallet}
      />

      {/* Kontrol Panggung */}
      <StageControlSheet
        visible={showStageSheet}
        isHostOrCreator={isHostOrCreator}
        currentUserId={user?.id || ''}
        stageEnabled={Boolean(config?.stage_guest_enabled)}
        maxStageGuests={session.max_stage_guests}
        participants={activeRoom.stageParticipants}
        onClose={() => setShowStageSheet(false)}
        onRequestStage={async () => {
          if (await requestStage()) {
            showAlert('Permintaan Terkirim', 'Menunggu persetujuan Host untuk naik ke panggung.');
          }
        }}
        onManageStage={async (uid, action) => {
          await manageStage(uid, action);
        }}
        onModerateViewer={async (uid, action) => {
          await moderateViewer(uid, action);
        }}
      />

      {/* Konfirmasi Host: Jeda vs Akhiri Permanen */}
      <BottomSheetModal
        visible={showHostExitSheet}
        onClose={() => !actionBusy && setShowHostExitSheet(false)}
        title="Kelola Sesi Live Anda"
      >
        <View style={styles.sheetActions}>
          <Text style={styles.sheetHint}>
            Pilih "Jeda Sementara" jika Anda ingin melanjutkan sesi ini nanti tanpa menagih ulang tiket penonton (0% beban server saat jeda).
          </Text>
          <TouchableOpacity
            style={styles.sheetSecondaryBtn}
            disabled={actionBusy}
            onPress={handleHostPause}
          >
            {actionBusy ? (
              <ActivityIndicator size="small" color={colors.accentPrimary} />
            ) : (
              <Text style={styles.sheetSecondaryBtnText}>Keluar Sementara / Jeda</Text>
            )}
          </TouchableOpacity>
          <TouchableOpacity
            style={styles.sheetDangerBtn}
            disabled={actionBusy}
            onPress={handleHostEnd}
          >
            {actionBusy ? (
              <ActivityIndicator size="small" color={colors.textOnAccent} />
            ) : (
              <Text style={styles.sheetDangerBtnText}>Akhiri Streaming Permanen</Text>
            )}
          </TouchableOpacity>
        </View>
      </BottomSheetModal>

      {/* Sheet Moderasi Cepat dari Chat Penonton (Khusus Host/Creator) */}
      <BottomSheetModal
        visible={Boolean(moderationTarget)}
        onClose={() => setModerationTarget(null)}
        title={moderationTarget ? `Moderasi ${moderationTarget.name}` : 'Moderasi'}
      >
        {moderationTarget ? (
          <View style={styles.sheetActions}>
            <TouchableOpacity
              style={styles.sheetSecondaryBtn}
              onPress={async () => {
                const t = moderationTarget;
                setModerationTarget(null);
                try {
                  await manageStage(t.userId, 'invite');
                  showAlert('Undangan Terkirim', `${t.name} diundang naik ke panggung.`);
                } catch (err: any) {
                  showAlert('Gagal', err?.message || 'Tidak dapat mengundang ke panggung.');
                }
              }}
            >
              <Text style={styles.sheetSecondaryBtnText}>Undang Naik Panggung</Text>
            </TouchableOpacity>
            <TouchableOpacity
              style={styles.sheetSecondaryBtn}
              onPress={async () => {
                const t = moderationTarget;
                setModerationTarget(null);
                try {
                  await moderateViewer(t.userId, 'mute_chat');
                  showAlert('Berhasil', `Chat ${t.name} dibisukan pada sesi ini.`);
                } catch (err: any) {
                  showAlert('Gagal', err?.message || 'Gagal membisukan chat.');
                }
              }}
            >
              <Text style={styles.sheetSecondaryBtnText}>Bisukan Chat Penonton</Text>
            </TouchableOpacity>
            <TouchableOpacity
              style={styles.sheetDangerBtn}
              onPress={async () => {
                const t = moderationTarget;
                setModerationTarget(null);
                try {
                  await moderateViewer(t.userId, 'kick');
                  showAlert('Berhasil', `${t.name} dikeluarkan dari sesi Live ini.`);
                } catch (err: any) {
                  showAlert('Gagal', err?.message || 'Gagal mengeluarkan penonton.');
                }
              }}
            >
              <Text style={styles.sheetDangerBtnText}>Keluarkan (Kick) dari Live</Text>
            </TouchableOpacity>
          </View>
        ) : null}
      </BottomSheetModal>
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    root: {
      flex: 1,
      backgroundColor: 'rgba(0,0,0,0.96)',
    },
    emptyRoot: {
      flex: 1,
      backgroundColor: colors.bgBase,
      alignItems: 'center',
      justifyContent: 'center',
      gap: spacing.md,
      padding: spacing.xl,
    },
    emptyTitle: {
      fontSize: 16,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    emptyBtn: {
      paddingHorizontal: spacing.xl,
      paddingVertical: spacing.sm + 2,
      borderRadius: radius.md,
      backgroundColor: colors.accentFill,
    },
    emptyBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    topBar: {
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'space-between',
      paddingHorizontal: spacing.md,
      paddingBottom: spacing.sm,
      gap: spacing.sm,
      zIndex: 10,
    },
    topLeft: {
      flex: 1,
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.sm,
      backgroundColor: 'rgba(0,0,0,0.45)',
      paddingHorizontal: spacing.sm,
      paddingVertical: 6,
      borderRadius: radius.full,
      minWidth: 0,
    },
    liveBadge: {
      flexDirection: 'row',
      alignItems: 'center',
      backgroundColor: colors.dangerFill,
      paddingHorizontal: 8,
      paddingVertical: 3,
      borderRadius: radius.full,
      gap: 4,
    },
    liveDot: {
      width: 6,
      height: 6,
      borderRadius: 3,
      backgroundColor: colors.textOnAccent,
    },
    liveBadgeText: {
      fontSize: 10.5,
      fontWeight: '800',
      color: colors.textOnAccent,
    },
    titleWrap: {
      flex: 1,
      minWidth: 0,
    },
    sessionTitle: {
      fontSize: 13.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    timerText: {
      fontSize: 11,
      color: 'rgba(255,255,255,0.8)',
    },
    topRight: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.xs,
    },
    viewerPill: {
      flexDirection: 'row',
      alignItems: 'center',
      gap: 4,
      backgroundColor: 'rgba(0,0,0,0.45)',
      paddingHorizontal: spacing.sm + 2,
      paddingVertical: 7,
      borderRadius: radius.full,
    },
    viewerText: {
      fontSize: 12.5,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    closeBtn: {
      width: 34,
      height: 34,
      borderRadius: 17,
      backgroundColor: 'rgba(0,0,0,0.55)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    endedNotice: {
      marginHorizontal: spacing.md,
      marginTop: spacing.sm,
      padding: spacing.md,
      borderRadius: radius.lg,
      backgroundColor: 'rgba(0,0,0,0.75)',
      gap: spacing.sm,
      alignItems: 'center',
    },
    broadcastRetry: {
      minHeight: 44,
      alignSelf: 'center',
      justifyContent: 'center',
      paddingHorizontal: spacing.sm,
    },
    endedNoticeText: {
      fontSize: 13.5,
      color: colors.textOnAccent,
      textAlign: 'center',
    },
    endedExitBtn: {
      paddingHorizontal: spacing.lg,
      paddingVertical: spacing.xs + 2,
      borderRadius: radius.full,
      backgroundColor: colors.accentFill,
    },
    endedExitBtnText: {
      fontSize: 13,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
    bottomArea: {
      flex: 1,
      justifyContent: 'flex-end',
    },
    chatContainer: {
      maxHeight: 210,
      paddingHorizontal: spacing.md,
      marginBottom: spacing.xs,
    },
    chatBubble: {
      alignSelf: 'flex-start',
      backgroundColor: 'rgba(0,0,0,0.45)',
      borderRadius: radius.md,
      paddingHorizontal: spacing.sm + 2,
      paddingVertical: 5,
      marginBottom: 5,
      maxWidth: '85%',
    },
    chatSender: {
      fontWeight: '700',
      color: colors.accentPrimary,
    },
    chatText: {
      fontSize: 13,
      color: colors.textOnAccent,
      lineHeight: 18,
    },
    controlBar: {
      flexDirection: 'row',
      alignItems: 'center',
      paddingHorizontal: spacing.md,
      paddingTop: spacing.xs,
      gap: spacing.xs + 2,
    },
    inputWrap: {
      flex: 1,
      flexDirection: 'row',
      alignItems: 'center',
      backgroundColor: 'rgba(0,0,0,0.5)',
      borderRadius: radius.full,
      paddingLeft: spacing.md,
      paddingRight: 6,
      height: 42,
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.2)',
    },
    chatInput: {
      flex: 1,
      fontSize: 14,
      color: colors.textOnAccent,
      paddingVertical: 0,
    },
    sendIconBtn: {
      width: 30,
      height: 30,
      borderRadius: 15,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    circleAction: {
      width: 42,
      height: 42,
      borderRadius: 21,
      backgroundColor: 'rgba(0,0,0,0.52)',
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.2)',
      alignItems: 'center',
      justifyContent: 'center',
    },
    circleActionDanger: {
      backgroundColor: colors.dangerFill,
      borderColor: colors.dangerFill,
    },
    giftCircle: {
      backgroundColor: colors.accentFill,
      borderColor: colors.accentFill,
    },
    badgeDot: {
      position: 'absolute',
      top: -2,
      right: -2,
      minWidth: 18,
      height: 18,
      borderRadius: 9,
      backgroundColor: colors.dangerFill,
      alignItems: 'center',
      justifyContent: 'center',
      paddingHorizontal: 4,
    },
    badgeDotText: {
      fontSize: 10,
      fontWeight: '800',
      color: colors.textOnAccent,
    },
    sheetActions: {
      gap: spacing.sm,
      paddingTop: spacing.xs,
    },
    sheetHint: {
      fontSize: 13,
      color: colors.textSecondary,
      lineHeight: 19,
      marginBottom: spacing.xs,
    },
    sheetSecondaryBtn: {
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.bgSurface,
      borderWidth: 1,
      borderColor: colors.borderDefault,
      alignItems: 'center',
      justifyContent: 'center',
    },
    sheetSecondaryBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textPrimary,
    },
    sheetDangerBtn: {
      height: 46,
      borderRadius: radius.md,
      backgroundColor: colors.dangerFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    sheetDangerBtnText: {
      fontSize: 14,
      fontWeight: '700',
      color: colors.textOnAccent,
    },
  });
