import React from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { SafeAreaInsetsContext, useSafeAreaInsets } from 'react-native-safe-area-context';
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
    mediaState,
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

  const isPodcast = currentRoom.mode === 'podcast';
  const accentColor = isPodcast ? '#A78BFA' : '#10B981';

  return (
    <View style={[styles.container, { paddingTop: insets.top + 6 }]}>
      <TouchableOpacity
        style={styles.body}
        onPress={maximizeRoom}
        activeOpacity={0.85}
        accessibilityRole="button"
        accessibilityLabel={t('voice.mini.returnA11y')}
      >
        <View style={[styles.modeIconWrap, { backgroundColor: isPodcast ? 'rgba(139, 92, 246, 0.22)' : 'rgba(16, 185, 129, 0.2)' }]}>
          <Icon name={isPodcast ? 'headphones' : 'mic'} size={15} color={accentColor} />
        </View>
        <View style={styles.textWrap}>
          <Text style={styles.title} numberOfLines={1}>
            {currentRoom.title}
          </Text>
          <Text style={styles.meta} numberOfLines={1}>
            {mediaState === 'standby'
              ? `${t('voice.standby.mini')} · ${t('voice.mini.timeLeft', { time: formatVoiceCountdown(remainingSeconds) })}`
              : `${t('voice.mini.participants', { count: String(Math.max(1, participants.length)) })} · ${t('voice.mini.timeLeft', { time: formatVoiceCountdown(remainingSeconds) })}`}
          </Text>
        </View>
        <Icon name="chevronUp" size={16} color="#94A3B8" />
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

export interface GlobalVoiceMiniBarLayoutProps {
  children: React.ReactNode;
}

/**
 * Membungkus pohon konten utama agar saat mini bar voice aktif,
 * bar mengambil alih inset status bar dan layar di bawahnya tidak
 * menerima padding top ganda (pola sama dengan UpdateBannerLayout).
 */
export const GlobalVoiceMiniBarLayout: React.FC<GlobalVoiceMiniBarLayoutProps> = ({ children }) => {
  const insets = useSafeAreaInsets();
  const { currentRoom, isMinimized } = useVoiceRoom();
  const visible = Boolean(currentRoom && isMinimized);

  return (
    <View style={styles.root}>
      {visible ? <GlobalVoiceMiniBar /> : null}
      <SafeAreaInsetsContext.Provider value={visible ? { ...insets, top: 0 } : insets}>
        <View style={styles.root}>{children}</View>
      </SafeAreaInsetsContext.Provider>
    </View>
  );
};

const styles = StyleSheet.create({
  root: {
    flex: 1,
  },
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
  modeIconWrap: {
    width: 30,
    height: 30,
    borderRadius: 15,
    alignItems: 'center',
    justifyContent: 'center',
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
