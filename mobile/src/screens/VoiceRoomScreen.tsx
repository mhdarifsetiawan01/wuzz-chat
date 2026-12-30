import React, { useState } from 'react';
import {
  ActivityIndicator,
  FlatList,
  Modal,
  ScrollView,
  StyleSheet,
  Text,
  TouchableOpacity,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { VoiceParticipant } from '../api/voice';
import { Icon } from '../components/Icon';
import { ProPlanModal } from '../components/pro/ProPlanModal';
import { VoiceKickConfirmModal } from '../components/voice/VoiceKickConfirmModal';
import { VoiceParticipantTile } from '../components/voice/VoiceParticipantTile';
import { VoiceRaiseHandSheet } from '../components/voice/VoiceRaiseHandSheet';
import { useAuth } from '../context/AuthContext';
import { useVoiceRoom } from '../context/VoiceRoomContext';
import { useI18n } from '../i18n';
import { showAlert } from '../services/dialog';
import { radius, spacing } from '../theme';
import {
  formatVoiceCountdown,
  isParticipantMicLiveMuted,
  isVoiceExtendWarning,
  resolveHostMuteAllAction,
  resolveVoiceLeftDockControl,
  resolveVoiceRoomDockMode,
} from '../utils/voiceSession';

export interface VoiceRoomScreenProps {
  resolveUserName?: (userId: string) => string;
}

export const VoiceRoomScreen: React.FC<VoiceRoomScreenProps> = ({ resolveUserName }) => {
  const insets = useSafeAreaInsets();
  const { user } = useAuth();
  const { t } = useI18n();
  const {
    config,
    currentRoom,
    participants,
    activeSpeakerIds,
    isMuted,
    isSpeaker,
    isAudioMuted,
    isSwitchingAudioRole,
    liveMicEnabledByUserId,
    micProfile,
    remainingSeconds,
    isExtending,
    mediaState,
    idleWarningSecondsLeft,
    minimizeRoom,
    leaveVoiceRoom,
    endVoiceRoom,
    confirmStillHere,
    toggleMute,
    toggleSpeaker,
    toggleAudioMute,
    toggleMicProfile,
    extendDuration,
    toggleRaiseHand,
    grantSpeak,
    revokeSpeak,
    muteParticipant,
    muteAll,
    unmuteAll,
    kickParticipant,
  } = useVoiceRoom();

  const [showQueue, setShowQueue] = useState(false);
  const [showProModal, setShowProModal] = useState(false);
  const [kickTarget, setKickTarget] = useState<VoiceParticipant | null>(null);

  if (!currentRoom) return null;

  const isHost = currentRoom.host_user_id === user?.id || currentRoom.creator_id === user?.id;
  const me = participants.find((p) => p.user_id === user?.id);
  const dockMode = resolveVoiceRoomDockMode({
    isHost,
    mode: currentRoom.mode,
    canSpeak: Boolean(me?.can_speak),
    isMutedByHost: Boolean(me?.is_muted_by_host),
  });
  const leftDockControl = resolveVoiceLeftDockControl({
    mode: currentRoom.mode,
    dockMode,
  });
  const isPodcast = currentRoom.mode === 'podcast';
  const raisedCount = participants.filter((p) => p.hand_raised).length;
  const hostMuteAction = resolveHostMuteAllAction({
    mode: currentRoom.mode,
    participants,
    hostUserId: currentRoom.host_user_id,
  });
  const isUnmuteAllMode = hostMuteAction === 'unmute_all';
  const resolveName = (uid: string) => {
    const p = participants.find((item) => item.user_id === uid);
    if (p?.display_name?.trim()) return p.display_name.trim();
    if (p?.username?.trim()) return `@${p.username.trim()}`;
    return resolveUserName ? resolveUserName(uid) : uid.slice(0, 10);
  };

  const showFreeUpgradeStrip =
    isHost &&
    currentRoom.plan_tier === 'free' &&
    isVoiceExtendWarning(remainingSeconds);

  const showExtendStrip =
    !showFreeUpgradeStrip &&
    isHost &&
    Boolean(config?.voice_extend_enabled) &&
    isVoiceExtendWarning(remainingSeconds);

  const handleConfirmEnd = () => {
    showAlert(t('voice.room.hostEndConfirmTitle'), t('voice.room.hostEndConfirmMsg'), [
      { text: t('voice.room.cancel'), style: 'cancel' },
      { text: t('voice.room.confirmEnd'), style: 'destructive', onPress: () => void endVoiceRoom() },
    ]);
  };

  const handleModerateParticipant = (p: VoiceParticipant) => {
    if (!isHost || p.user_id === user?.id) return;
    const buttons: Array<{ text: string; style?: 'default' | 'cancel' | 'destructive'; onPress?: () => void }> = [];
    if (isPodcast) {
      if (p.can_speak && p.role === 'speaker' && !p.is_muted_by_host) {
        buttons.push({ text: t('voice.raiseHand.revoke'), onPress: () => void revokeSpeak(p.user_id) });
      } else {
        buttons.push({ text: t('voice.raiseHand.allow'), onPress: () => void grantSpeak(p.user_id) });
      }
    } else if (p.is_muted_by_host) {
      buttons.push({ text: t('voice.raiseHand.allow'), onPress: () => void grantSpeak(p.user_id) });
    }
    if (!p.is_muted_by_host) {
      buttons.push({ text: t('voice.raiseHand.mute'), onPress: () => void muteParticipant(p.user_id) });
    }
    buttons.push({ text: t('voice.raiseHand.kick'), style: 'destructive', onPress: () => setKickTarget(p) });
    buttons.push({ text: t('voice.room.cancel'), style: 'cancel' });
    showAlert(resolveName(p.user_id), undefined, buttons);
  };

  const speakers = participants.filter(
    (p) => p.role === 'host' || p.role === 'co_host' || (p.role === 'speaker' && p.can_speak)
  );
  const listeners = participants.filter(
    (p) => !(p.role === 'host' || p.role === 'co_host' || (p.role === 'speaker' && p.can_speak))
  );

  return (
    <View style={[styles.root, { paddingTop: insets.top + spacing.xs }]}>
      {/* Top Bar */}
      <View style={styles.topBar}>
        <TouchableOpacity style={styles.minBtn} onPress={minimizeRoom} activeOpacity={0.8}>
          <Icon name="chevronDown" size={22} color="#F8FAFC" />
        </TouchableOpacity>

        <View style={styles.titleWrap}>
          <Text style={styles.title} numberOfLines={1}>
            {currentRoom.title}
          </Text>
          <View style={styles.subRow}>
            <View style={[styles.modeBadge, { backgroundColor: isPodcast ? '#7C3AED' : '#30AFFF' }]}>
              <Text style={styles.modeBadgeText}>
                {isPodcast ? t('voice.room.podcast') : t('voice.room.meeting')}
              </Text>
            </View>
            <Text style={styles.metaText}>
              {participants.length}/{currentRoom.max_participants} · {formatVoiceCountdown(remainingSeconds)}
            </Text>
          </View>
        </View>

        {dockMode !== 'listener' ? (
          <TouchableOpacity
            style={[
              styles.micProfilePill,
              micProfile === 'soft' && styles.micProfilePillActive,
            ]}
            onPress={() => void toggleMicProfile()}
            activeOpacity={0.8}
            accessibilityRole="button"
            accessibilityLabel={t('voice.room.micProfileA11y')}
          >
            <Text
              style={[
                styles.micProfilePillText,
                micProfile === 'soft' && styles.micProfilePillTextActive,
              ]}
              numberOfLines={1}
            >
              {micProfile === 'soft' ? t('voice.room.micSoft') : t('voice.room.micBalanced')}
            </Text>
          </TouchableOpacity>
        ) : null}
      </View>

      {/* Standby Eco Mode Banner */}
      {mediaState === 'standby' ? (
        <View style={[styles.extendStrip, { backgroundColor: '#1E293B' }]}>
          <Text style={[styles.extendText, { color: '#94A3B8' }]}>
            {t('voice.standby.waiting')}
          </Text>
        </View>
      ) : null}

      {/* Free 5-Minute Warning -> Upgrade PRO (24 Jam) */}
      {showFreeUpgradeStrip ? (
        <View style={styles.extendStrip}>
          <Text style={styles.extendText}>
            {t('voice.room.freeEndingSoon', { time: formatVoiceCountdown(remainingSeconds) })}
          </Text>
          <TouchableOpacity style={styles.extendBtn} onPress={() => setShowProModal(true)}>
            <Text style={styles.extendBtnText}>{t('voice.create.upgradePro')}</Text>
          </TouchableOpacity>
        </View>
      ) : null}

      {/* Host Extend Duration Amber Strip */}
      {showExtendStrip && config ? (
        <View style={styles.extendStrip}>
          <Text style={styles.extendText}>
            {t('voice.room.extendStrip', { time: formatVoiceCountdown(remainingSeconds) })}
          </Text>
          <TouchableOpacity
            style={styles.extendBtn}
            disabled={isExtending}
            onPress={() => void extendDuration().catch((e: any) => showAlert('Info', e?.message || 'Gagal menambah durasi'))}
          >
            {isExtending ? (
              <ActivityIndicator size="small" color="#0F172A" />
            ) : (
              <Text style={styles.extendBtnText}>
                {t('voice.room.extendBtn', {
                  minutes: String(config.voice_extend_step_minutes),
                  price: String(config.voice_extend_price_stars),
                })}
              </Text>
            )}
          </TouchableOpacity>
        </View>
      ) : null}

      {/* Main Content */}
      {!isPodcast ? (
        <FlatList
          data={participants}
          keyExtractor={(item) => item.user_id}
          numColumns={2}
          contentContainerStyle={styles.gridContent}
          columnWrapperStyle={styles.gridRow}
          ListHeaderComponent={
            isHost && raisedCount > 0 ? (
              <TouchableOpacity style={styles.meetingQueueBanner} onPress={() => setShowQueue(true)}>
                <Text style={styles.queueBannerText}>
                  ✋ {t('voice.room.raiseHandQueue', { count: String(raisedCount) })}
                </Text>
                <Text style={styles.queueManageText}>{t('voice.room.manage')}</Text>
              </TouchableOpacity>
            ) : null
          }
          renderItem={({ item }) => (
            <VoiceParticipantTile
              participant={item}
              displayName={resolveName(item.user_id)}
              isSpeaking={activeSpeakerIds.includes(item.user_id)}
              isMicMuted={isParticipantMicLiveMuted({
                userId: item.user_id,
                canSpeak: Boolean(item.can_speak),
                isMutedByHost: Boolean(item.is_muted_by_host),
                localUserId: user?.id,
                isLocalMuted: isMuted,
                liveMicEnabledByUserId,
              })}
              canModerate={isHost && item.user_id !== user?.id}
              onPressModerate={handleModerateParticipant}
            />
          )}
        />
      ) : (
        <ScrollView contentContainerStyle={styles.podcastScroll}>
          <Text style={styles.sectionLabel}>{t('voice.room.speakers')} ({speakers.length})</Text>
          <View style={styles.speakerGrid}>
            {speakers.map((p) => (
              <View key={p.user_id} style={styles.speakerCell}>
                <VoiceParticipantTile
                  participant={p}
                  displayName={resolveName(p.user_id)}
                  isSpeaking={activeSpeakerIds.includes(p.user_id)}
                  isMicMuted={isParticipantMicLiveMuted({
                    userId: p.user_id,
                    canSpeak: Boolean(p.can_speak),
                    isMutedByHost: Boolean(p.is_muted_by_host),
                    localUserId: user?.id,
                    isLocalMuted: isMuted,
                    liveMicEnabledByUserId,
                  })}
                  canModerate={isHost && p.user_id !== user?.id}
                  onPressModerate={handleModerateParticipant}
                />
              </View>
            ))}
          </View>

          {isHost && raisedCount > 0 ? (
            <TouchableOpacity style={styles.queueBanner} onPress={() => setShowQueue(true)}>
              <Text style={styles.queueBannerText}>
                ✋ {t('voice.room.raiseHandQueue', { count: String(raisedCount) })}
              </Text>
              <Text style={styles.queueManageText}>{t('voice.room.manage')}</Text>
            </TouchableOpacity>
          ) : null}

          <Text style={[styles.sectionLabel, { marginTop: spacing.md }]}>
            {t('voice.room.listeners')} ({listeners.length})
          </Text>
          <View style={styles.listenerGrid}>
            {listeners.map((p) => (
              <VoiceParticipantTile
                key={p.user_id}
                participant={p}
                displayName={resolveName(p.user_id)}
                isSpeaking={false}
                compact
                canModerate={isHost && p.user_id !== user?.id}
                onPressModerate={handleModerateParticipant}
              />
            ))}
          </View>
        </ScrollView>
      )}

      {/* Bottom Dock */}
      <View style={[styles.dock, { paddingBottom: Math.max(insets.bottom, spacing.md) }]}>
        {leftDockControl === 'audio_mute' ? (
          <TouchableOpacity
            style={[styles.dockBtn, isAudioMuted && styles.dockBtnAudioMuted]}
            onPress={toggleAudioMute}
            activeOpacity={0.8}
          >
            <Icon
              name={isAudioMuted ? 'volumeOff' : 'volume'}
              size={20}
              color={isAudioMuted ? '#FCA5A5' : '#F8FAFC'}
            />
            <Text
              style={[styles.dockLabel, isAudioMuted && styles.dockLabelMuted]}
              numberOfLines={1}
              adjustsFontSizeToFit
              minimumFontScale={0.8}
            >
              {isAudioMuted ? t('voice.room.audioMuted') : t('voice.room.audioOn')}
            </Text>
          </TouchableOpacity>
        ) : (
          <TouchableOpacity
            style={[styles.dockBtn, isSpeaker && styles.dockBtnActive]}
            onPress={toggleSpeaker}
          >
            <Icon name={isSpeaker ? 'volume' : 'volumeLow'} size={20} color="#F8FAFC" />
            <Text style={styles.dockLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.8}>
              {t('voice.room.speaker')}
            </Text>
          </TouchableOpacity>
        )}

        {dockMode === 'listener' ? (
          <TouchableOpacity
            style={[styles.dockBtnMain, styles.dockBtnListener, me?.hand_raised ? styles.dockBtnWarn : styles.dockBtnPrimary]}
            onPress={() => void toggleRaiseHand(!me?.hand_raised)}
          >
            <Text style={styles.dockMainLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.8}>
              {me?.hand_raised ? t('voice.room.lowerHand') : t('voice.room.raiseHand')}
            </Text>
          </TouchableOpacity>
        ) : (
          <TouchableOpacity
            style={[styles.dockBtnMain, isMuted ? styles.dockBtnMuted : styles.dockBtnLiveMic]}
            disabled={isSwitchingAudioRole}
            onPress={() => void toggleMute()}
          >
            {isSwitchingAudioRole ? (
              <ActivityIndicator size="small" color="#FFFFFF" />
            ) : (
              <Icon name={isMuted ? 'mute' : 'mic'} size={20} color="#FFFFFF" />
            )}
            <Text style={styles.dockMainLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.8}>
              {isSwitchingAudioRole ? t('voice.room.preparingMic') : t('voice.room.mic')}
            </Text>
          </TouchableOpacity>
        )}

        {isHost ? (
          <>
            <TouchableOpacity
              style={[styles.dockBtn, isUnmuteAllMode && styles.dockBtnUnmuteAll]}
              onPress={() => void (isUnmuteAllMode ? unmuteAll() : muteAll())}
            >
              <Icon name={isUnmuteAllMode ? 'mic' : 'mute'} size={19} color="#F8FAFC" />
              <Text style={styles.dockLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.75}>
                {isUnmuteAllMode ? t('voice.room.unmuteAll') : t('voice.room.muteAll')}
              </Text>
            </TouchableOpacity>
            {isPodcast ? (
              <TouchableOpacity style={styles.dockBtn} onPress={() => setShowQueue(true)}>
                <Text style={styles.dockQueueNum}>{raisedCount}</Text>
                <Text style={styles.dockLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.8}>
                  {t('voice.room.queue')}
                </Text>
              </TouchableOpacity>
            ) : null}
            <TouchableOpacity style={[styles.dockBtn, styles.dockBtnDanger]} onPress={handleConfirmEnd}>
              <Icon name="phoneOff" size={19} color="#FFFFFF" />
              <Text style={styles.dockLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.8}>
                {t('voice.room.end')}
              </Text>
            </TouchableOpacity>
          </>
        ) : (
          <>
            <TouchableOpacity style={styles.dockBtn} onPress={minimizeRoom}>
              <Icon name="chat" size={19} color="#F8FAFC" />
              <Text style={styles.dockLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.8}>
                {t('voice.room.chat')}
              </Text>
            </TouchableOpacity>
            <TouchableOpacity style={[styles.dockBtn, styles.dockBtnDanger]} onPress={() => void leaveVoiceRoom()}>
              <Icon name="phoneOff" size={19} color="#FFFFFF" />
              <Text style={styles.dockLabel} numberOfLines={1} adjustsFontSizeToFit minimumFontScale={0.8}>
                {t('voice.room.leave')}
              </Text>
            </TouchableOpacity>
          </>
        )}
      </View>

      {kickTarget ? (
        <VoiceKickConfirmModal
          visible
          participant={kickTarget}
          displayName={resolveName(kickTarget.user_id)}
          onClose={() => setKickTarget(null)}
          onConfirmKick={async (uid, allowRejoin) => {
            await kickParticipant(uid, allowRejoin);
          }}
        />
      ) : null}

      <VoiceRaiseHandSheet
        visible={showQueue}
        participants={participants}
        resolveName={resolveName}
        onClose={() => setShowQueue(false)}
        onGrantSpeak={grantSpeak}
        onRevokeSpeak={revokeSpeak}
      />

      <ProPlanModal
        visible={showProModal}
        onClose={() => setShowProModal(false)}
      />

      <Modal
        visible={idleWarningSecondsLeft !== null}
        transparent
        statusBarTranslucent
        animationType="fade"
        onRequestClose={() => void confirmStillHere()}
      >
        <View style={{ flex: 1, backgroundColor: 'rgba(2,6,23,0.65)', justifyContent: 'center', alignItems: 'center', padding: 24 }}>
          <View style={{ width: '100%', maxWidth: 360, backgroundColor: '#151F32', borderRadius: radius.lg, padding: spacing.lg, gap: 12 }}>
            <Text style={{ color: '#F8FAFC', fontSize: 17, fontWeight: '800' }}>{t('voice.idle.title')}</Text>
            <Text style={{ color: '#CBD5E1', fontSize: 13, lineHeight: 19 }}>
              {t('voice.idle.subtitle', { seconds: String(idleWarningSecondsLeft ?? 60) })}
            </Text>
            <View style={{ flexDirection: 'row', gap: 10, marginTop: 4 }}>
              <TouchableOpacity
                style={{ flex: 1, paddingVertical: 11, borderRadius: radius.md, backgroundColor: '#1E293B', alignItems: 'center' }}
                onPress={() => void leaveVoiceRoom()}
              >
                <Text style={{ color: '#F8FAFC', fontWeight: '700', fontSize: 13 }}>{t('voice.room.leave')}</Text>
              </TouchableOpacity>
              <TouchableOpacity
                style={{ flex: 1, paddingVertical: 11, borderRadius: radius.md, backgroundColor: '#10B981', alignItems: 'center' }}
                onPress={() => void confirmStillHere()}
              >
                <Text style={{ color: '#0F172A', fontWeight: '800', fontSize: 13 }}>{t('voice.idle.confirm')}</Text>
              </TouchableOpacity>
            </View>
          </View>
        </View>
      </Modal>
    </View>
  );
};

const styles = StyleSheet.create({
  root: {
    flex: 1,
    backgroundColor: '#0B1120',
  },
  topBar: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: spacing.md,
    paddingBottom: spacing.sm,
    gap: spacing.sm,
  },
  minBtn: {
    width: 36,
    height: 36,
    borderRadius: 18,
    backgroundColor: '#151F32',
    alignItems: 'center',
    justifyContent: 'center',
  },
  titleWrap: {
    flex: 1,
    minWidth: 0,
  },
  title: {
    color: '#F8FAFC',
    fontSize: 16,
    fontWeight: '800',
  },
  subRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    marginTop: 2,
  },
  modeBadge: {
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 4,
  },
  modeBadgeText: {
    color: '#FFFFFF',
    fontSize: 10,
    fontWeight: '800',
  },
  metaText: {
    color: '#94A3B8',
    fontSize: 12,
    fontWeight: '600',
  },
  micProfilePill: {
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: 999,
    backgroundColor: '#151F32',
    borderWidth: 1,
    borderColor: '#334155',
    alignItems: 'center',
    justifyContent: 'center',
  },
  micProfilePillActive: {
    backgroundColor: '#10B981',
    borderColor: '#10B981',
  },
  micProfilePillText: {
    color: '#E2E8F0',
    fontSize: 11,
    fontWeight: '700',
  },
  micProfilePillTextActive: {
    color: '#0F172A',
  },
  extendStrip: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    marginHorizontal: spacing.md,
    marginBottom: spacing.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    backgroundColor: 'rgba(245, 158, 11, 0.16)',
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: '#F59E0B',
  },
  extendText: {
    color: '#FCD34D',
    fontSize: 12,
    fontWeight: '700',
  },
  extendBtn: {
    backgroundColor: '#F59E0B',
    paddingHorizontal: 10,
    paddingVertical: 6,
    borderRadius: radius.sm,
  },
  extendBtnText: {
    color: '#0F172A',
    fontSize: 12,
    fontWeight: '800',
  },
  gridContent: {
    padding: spacing.md,
    gap: spacing.sm,
  },
  gridRow: {
    gap: spacing.sm,
  },
  podcastScroll: {
    padding: spacing.md,
  },
  sectionLabel: {
    color: '#94A3B8',
    fontSize: 12,
    fontWeight: '700',
    marginBottom: spacing.sm,
  },
  speakerGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: spacing.sm,
  },
  speakerCell: {
    width: '48%',
  },
  queueBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    backgroundColor: 'rgba(245, 158, 11, 0.18)',
    borderRadius: radius.md,
    padding: spacing.md,
    marginTop: spacing.md,
  },
  queueBannerText: {
    color: '#FCD34D',
    fontSize: 13,
    fontWeight: '700',
  },
  meetingQueueBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    backgroundColor: 'rgba(245, 158, 11, 0.16)',
    borderColor: 'rgba(245, 158, 11, 0.45)',
    borderWidth: 1,
    borderRadius: radius.md,
    padding: spacing.md,
    marginBottom: spacing.sm,
  },
  queueManageText: {
    color: '#FFFFFF',
    fontSize: 12,
    fontWeight: '800',
  },
  listenerGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
  },
  dock: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-around',
    paddingTop: spacing.md,
    paddingHorizontal: spacing.sm,
    backgroundColor: '#0F172A',
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: 'rgba(148, 163, 184, 0.2)',
    gap: 6,
  },
  dockBtn: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 4,
    paddingVertical: 8,
    minHeight: 56,
    borderRadius: radius.md,
    backgroundColor: '#1E293B',
  },
  dockBtnActive: {
    backgroundColor: '#30AFFF',
  },
  dockBtnAudioMuted: {
    backgroundColor: '#7F1D1D',
    borderWidth: 1,
    borderColor: '#EF4444',
  },
  dockBtnUnmuteAll: {
    backgroundColor: '#065F46',
    borderWidth: 1,
    borderColor: '#10B981',
  },
  dockBtnDanger: {
    backgroundColor: '#EF4444',
  },
  dockBtnMain: {
    flex: 1.15,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 6,
    paddingVertical: 8,
    minHeight: 56,
    borderRadius: radius.md,
  },
  dockBtnListener: {
    flex: 1.45,
  },
  dockBtnLiveMic: {
    backgroundColor: '#10B981',
  },
  dockBtnMuted: {
    backgroundColor: '#334155',
  },
  dockBtnPrimary: {
    backgroundColor: '#30AFFF',
  },
  dockBtnWarn: {
    backgroundColor: '#F59E0B',
  },
  dockLabel: {
    color: '#F8FAFC',
    fontSize: 10,
    fontWeight: '700',
    marginTop: 3,
    textAlign: 'center',
  },
  dockLabelMuted: {
    color: '#FECACA',
  },
  dockMainLabel: {
    color: '#FFFFFF',
    fontSize: 10.5,
    fontWeight: '800',
    marginTop: 3,
    textAlign: 'center',
  },
  dockQueueNum: {
    color: '#FCD34D',
    fontSize: 14,
    fontWeight: '800',
  },
});
