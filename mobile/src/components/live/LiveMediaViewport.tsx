/**
 * LiveMediaViewport — Adapter Pluggable untuk Media Plane (LiveKit SFU).
 * Menampilkan tata letak adaptif 1 Host + 0..3 tamu panggung.
 * Saat Fase 0 (@livekit/react-native) dipasang, komponen <LiveKitRoom> + <VideoTrack>
 * cukup disambungkan di berkas ini tanpa merombak LiveRoomScreen.
 */

import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { LiveStageParticipant, LiveVideoProfile } from '../../api/live';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { Icon } from '../Icon';

export interface LiveMediaViewportProps {
  wsUrl: string;
  accessToken: string;
  provider: string;
  videoProfile: LiveVideoProfile;
  hostTitle: string;
  isHost: boolean;
  canPublish: boolean;
  isMicMuted: boolean;
  isCameraOff: boolean;
  stageParticipants: LiveStageParticipant[];
}

export const LiveMediaViewport: React.FC<LiveMediaViewportProps> = ({
  provider,
  videoProfile,
  hostTitle,
  isHost,
  canPublish,
  isMicMuted,
  isCameraOff,
  stageParticipants,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const onStageGuests = stageParticipants.filter((p) => p.state === 'on_stage');

  return (
    <View style={styles.stageRoot}>
      <View style={styles.hostPane}>
        <View style={styles.hostAvatarRing}>
          <Icon name={isCameraOff && isHost ? 'mic' : 'video'} size={34} color={colors.textOnAccent} />
        </View>
        <Text style={styles.hostLabel} numberOfLines={2}>
          {hostTitle}
        </Text>
        <View style={styles.streamMetaPill}>
          <Text style={styles.streamMetaText}>
            {provider.toUpperCase()} · {videoProfile.max_resolution} · {videoProfile.max_fps}fps
            {canPublish ? (isMicMuted ? ' · Mic Mati' : ' · Siaran Aktif') : ' · Menonton'}
          </Text>
        </View>
      </View>

      {onStageGuests.length > 0 && (
        <View style={styles.guestGrid}>
          {onStageGuests.map((guest) => (
            <View key={guest.user_id} style={styles.guestTile}>
              <View style={styles.guestAvatar}>
                <Icon
                  name={guest.is_muted_by_host ? 'mute' : 'mic'}
                  size={18}
                  color={colors.textOnAccent}
                />
              </View>
              <Text style={styles.guestName} numberOfLines={1}>
                {guest.display_name || guest.user_id}
              </Text>
            </View>
          ))}
        </View>
      )}
    </View>
  );
};

const makeStyles = (colors: ColorTokens) =>
  StyleSheet.create({
    stageRoot: {
      position: 'absolute',
      top: 0,
      right: 0,
      bottom: 0,
      left: 0,
      backgroundColor: 'rgba(0,0,0,0.94)',
      justifyContent: 'center',
      alignItems: 'center',
      paddingHorizontal: spacing.lg,
    },
    hostPane: {
      alignItems: 'center',
      gap: spacing.md,
    },
    hostAvatarRing: {
      width: 84,
      height: 84,
      borderRadius: 42,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    hostLabel: {
      fontSize: 18,
      fontWeight: '700',
      color: colors.textOnAccent,
      textAlign: 'center',
    },
    streamMetaPill: {
      backgroundColor: 'rgba(255,255,255,0.12)',
      borderRadius: radius.full,
      paddingHorizontal: spacing.md,
      paddingVertical: 6,
    },
    streamMetaText: {
      fontSize: 12,
      fontWeight: '600',
      color: 'rgba(255,255,255,0.88)',
    },
    guestGrid: {
      position: 'absolute',
      right: spacing.md,
      top: 108,
      gap: spacing.sm,
      width: 112,
    },
    guestTile: {
      backgroundColor: 'rgba(15, 23, 42, 0.85)',
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.18)',
      borderRadius: radius.md,
      padding: spacing.sm,
      alignItems: 'center',
      gap: 4,
    },
    guestAvatar: {
      width: 34,
      height: 34,
      borderRadius: 17,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    guestName: {
      fontSize: 11.5,
      fontWeight: '600',
      color: colors.textOnAccent,
    },
  });
