import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useAuth } from '../../context/AuthContext';
import { useVoiceRoom } from '../../context/VoiceRoomContext';
import { useI18n } from '../../i18n';
import { showAlert } from '../../services/dialog';
import { formatVoiceCountdown, resolveVoiceRoomDockMode } from '../../utils/voiceSession';
import { Icon } from '../Icon';

export const GlobalVoiceMiniBar: React.FC = () => {
  const insets = useSafeAreaInsets();
  const { user } = useAuth();
  const { t } = useI18n();
  const {
    currentRoom,
    participants,
    isMinimized,
    isMuted,
    remainingSeconds,
    maximizeRoom,
    toggleMute,
    toggleRaiseHand,
    leaveVoiceRoom,
    endVoiceRoom,
  } = useVoiceRoom();

  if (!currentRoom || !isMinimized) return null;

  const isHost = currentRoom.host_user_id === user?.id || currentRoom.creator_id === user?.id;
  const me = participants.find((p) => p.user_id === user?.id);
  const dockMode = resolveVoiceRoomDockMode({
    isHost,
    mode: currentRoom.mode,
    canSpeak: Boolean(me?.can_speak),
    isMutedByHost: Boolean(me?.is_muted_by_host),
  });

  const handleLeaveOrEnd = () => {
    if (isHost) {
      showAlert(t('voice.room.hostEndConfirmTitle'), t('voice.room.hostEndConfirmMsg'), [
        { text: t('voice.room.cancel'), style: 'cancel' },
        { text: t('voice.room.confirmEnd'), style: 'destructive', onPress: () => void endVoiceRoom() },
      ]);
      return;
    }
    void leaveVoiceRoom();
  };

  return (
    <View style={[styles.container, { paddingTop: insets.top + 6 }]}>
      <TouchableOpacity style={styles.body} onPress={maximizeRoom} activeOpacity={0.85}>
        <View style={[styles.dot, { backgroundColor: currentRoom.mode === 'podcast' ? '#7C3AED' : '#10B981' }]} />
        <View style={styles.textWrap}>
          <Text style={styles.title} numberOfLines={1}>
            {currentRoom.title}
          </Text>
          <Text style={styles.meta} numberOfLines={1}>
            {participants.length} peserta · {formatVoiceCountdown(remainingSeconds)}
          </Text>
        </View>
      </TouchableOpacity>

      <View style={styles.actions}>
        {dockMode === 'listener' ? (
          <TouchableOpacity
            style={[styles.iconBtn, { backgroundColor: me?.hand_raised ? '#F59E0B' : '#1E293B' }]}
            onPress={() => void toggleRaiseHand(!me?.hand_raised)}
          >
            <Text style={styles.handText}>✋</Text>
          </TouchableOpacity>
        ) : (
          <TouchableOpacity
            style={[styles.iconBtn, { backgroundColor: isMuted ? '#334155' : '#10B981' }]}
            onPress={() => void toggleMute()}
          >
            <Icon name={isMuted ? 'mute' : 'mic'} size={16} color="#FFFFFF" />
          </TouchableOpacity>
        )}

        <TouchableOpacity style={[styles.iconBtn, styles.leaveBtn]} onPress={handleLeaveOrEnd}>
          <Icon name="phoneOff" size={16} color="#FFFFFF" />
        </TouchableOpacity>
      </View>
    </View>
  );
};

const styles = StyleSheet.create({
  container: {
    backgroundColor: '#0F172A',
    paddingBottom: 8,
    paddingHorizontal: 14,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderBottomWidth: 1,
    borderBottomColor: 'rgba(148, 163, 184, 0.2)',
    gap: 10,
  },
  body: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    minWidth: 0,
  },
  dot: {
    width: 10,
    height: 10,
    borderRadius: 5,
  },
  textWrap: {
    flex: 1,
    minWidth: 0,
  },
  title: {
    color: '#F8FAFC',
    fontSize: 13,
    fontWeight: '700',
  },
  meta: {
    color: '#94A3B8',
    fontSize: 11,
    fontWeight: '600',
  },
  actions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  iconBtn: {
    width: 34,
    height: 34,
    borderRadius: 17,
    alignItems: 'center',
    justifyContent: 'center',
  },
  leaveBtn: {
    backgroundColor: '#EF4444',
  },
  handText: {
    fontSize: 14,
  },
});
