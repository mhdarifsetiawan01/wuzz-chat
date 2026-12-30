import React, { useEffect, useRef } from 'react';
import { Animated, StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { VoiceParticipant } from '../../api/voice';
import { useReduceMotion } from '../../hooks/useReduceMotion';
import { radius, spacing } from '../../theme';
import { shouldShowRaiseHandBadge } from '../../utils/voiceSession';
import { Avatar } from '../Avatar';
import { Icon } from '../Icon';

export interface VoiceParticipantTileProps {
  participant: VoiceParticipant;
  displayName: string;
  isSpeaking: boolean;
  isMicMuted?: boolean;
  compact?: boolean;
  canModerate: boolean;
  onPressModerate?: (p: VoiceParticipant) => void;
}

export const VoiceParticipantTile: React.FC<VoiceParticipantTileProps> = ({
  participant,
  displayName,
  isSpeaking,
  isMicMuted,
  compact = false,
  canModerate,
  onPressModerate,
}) => {
  const reduceMotion = useReduceMotion();
  const pulse = useRef(new Animated.Value(1)).current;

  useEffect(() => {
    if (!isSpeaking || reduceMotion) {
      pulse.stopAnimation(() => {
        pulse.setValue(1);
      });
      return;
    }
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(pulse, { toValue: 1.08, duration: 450, useNativeDriver: false }),
        Animated.timing(pulse, { toValue: 1, duration: 450, useNativeDriver: false }),
      ])
    );
    loop.start();
    return () => {
      loop.stop();
      pulse.setValue(1);
    };
  }, [isSpeaking, reduceMotion, pulse]);

  const isHost = participant.role === 'host' || participant.role === 'co_host';
  const ringColor = isHost ? '#10B981' : '#30AFFF';
  const micMuted =
    typeof isMicMuted === 'boolean'
      ? isMicMuted
      : participant.is_muted_by_host || !participant.can_speak;
  const showHandBadge = shouldShowRaiseHandBadge({
    handRaised: Boolean(participant.hand_raised),
    role: participant.role,
    canSpeak: Boolean(participant.can_speak),
    isMutedByHost: Boolean(participant.is_muted_by_host),
  });

  if (compact) {
    return (
      <TouchableOpacity
        style={styles.compactWrap}
        disabled={!canModerate}
        onPress={() => onPressModerate?.(participant)}
        activeOpacity={0.8}
      >
        <View
          style={[
            styles.compactAvatar,
            isSpeaking && { borderColor: ringColor, borderWidth: 2 },
          ]}
        >
          <Avatar
            name={displayName || participant.user_id || '?'}
            avatarUrl={participant.avatar_url}
            size={40}
            shape="circle"
          />
          {showHandBadge ? (
            <View style={styles.handBadge}>
              <Text style={styles.handBadgeText}>✋</Text>
            </View>
          ) : null}
        </View>
        <Text style={styles.compactName} numberOfLines={1}>
          {displayName}
        </Text>
      </TouchableOpacity>
    );
  }

  return (
    <TouchableOpacity
      style={[styles.card, isSpeaking && { borderColor: ringColor, borderWidth: 1.5 }]}
      disabled={!canModerate}
      onPress={() => onPressModerate?.(participant)}
      activeOpacity={0.85}
    >
      <Animated.View
        style={[
          styles.avatar,
          {
            borderColor: isSpeaking ? ringColor : 'rgba(148, 163, 184, 0.25)',
            transform: [{ scale: pulse }],
          },
        ]}
      >
        <Avatar
          name={displayName || participant.user_id || '?'}
          avatarUrl={participant.avatar_url}
          size={50}
          shape="circle"
        />
        {showHandBadge ? (
          <View style={styles.handBadge}>
            <Text style={styles.handBadgeText}>✋</Text>
          </View>
        ) : null}
      </Animated.View>

      <Text style={styles.name} numberOfLines={1}>
        {displayName}
      </Text>

      <View style={styles.metaRow}>
        {isHost ? (
          <View style={styles.hostPill}>
            <Text style={styles.hostPillText}>HOST</Text>
          </View>
        ) : null}
        <Icon
          name={micMuted ? 'mute' : 'mic'}
          size={13}
          color={micMuted ? '#EF4444' : '#10B981'}
        />
      </View>
    </TouchableOpacity>
  );
};

const styles = StyleSheet.create({
  card: {
    flex: 1,
    minHeight: 118,
    backgroundColor: '#151F32',
    borderRadius: radius.lg,
    padding: spacing.md,
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 1,
    borderColor: 'rgba(148, 163, 184, 0.14)',
    gap: 6,
  },
  avatar: {
    width: 56,
    height: 56,
    borderRadius: 28,
    backgroundColor: '#1E293B',
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
  },
  name: {
    color: '#F8FAFC',
    fontSize: 13,
    fontWeight: '700',
    maxWidth: '100%',
  },
  metaRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
  hostPill: {
    backgroundColor: 'rgba(16, 185, 129, 0.2)',
    paddingHorizontal: 6,
    paddingVertical: 2,
    borderRadius: 6,
  },
  hostPillText: {
    color: '#34D399',
    fontSize: 9,
    fontWeight: '800',
  },
  handBadge: {
    position: 'absolute',
    top: -4,
    right: -4,
    width: 20,
    height: 20,
    borderRadius: 10,
    backgroundColor: '#F59E0B',
    alignItems: 'center',
    justifyContent: 'center',
  },
  handBadgeText: {
    fontSize: 11,
  },
  compactWrap: {
    width: '25%',
    alignItems: 'center',
    marginBottom: spacing.md,
    paddingHorizontal: 4,
  },
  compactAvatar: {
    width: 48,
    height: 48,
    borderRadius: 24,
    backgroundColor: '#151F32',
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: 1,
    borderColor: 'rgba(148, 163, 184, 0.2)',
  },
  compactName: {
    color: '#CBD5E1',
    fontSize: 11,
    fontWeight: '600',
    marginTop: 4,
  },
});
