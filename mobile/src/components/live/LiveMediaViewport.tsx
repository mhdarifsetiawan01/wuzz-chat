/**
 * LiveMediaViewport — Adapter Media Plane LiveKit SFU (@livekit/react-native + livekit-client).
 * Terhubung ke server LiveKit dinamis (Cloud Opsi 1 maupun Self-Hosted VPS Opsi 2) memakai
 * wsUrl, accessToken, dan videoProfile yang dikirim backend tanpa URL/key hardcoded di APK.
 */

import React, { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, StyleSheet, Text, View } from 'react-native';
import {
  AudioSession,
  isTrackReference,
  LiveKitRoom,
  useConnectionState,
  useLocalParticipant,
  useParticipants,
  useTracks,
  VideoTrack,
} from '@livekit/react-native';
import { ConnectionState, RoomOptions, Track } from 'livekit-client';
import { LiveStageParticipant, LiveVideoProfile } from '../../api/live';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../../theme';
import { resolveLiveVideoDimensions } from '../../utils/liveSession';
import { getNativeSdkErrorMessage } from '../../utils/errorNormalizer';
import { tStatic } from '../../i18n/translate';
import { Icon } from '../Icon';

export interface LiveMediaViewportProps {
  wsUrl: string;
  accessToken: string;
  provider: string;
  videoProfile: LiveVideoProfile;
  hostUserId: string;
  hostTitle: string;
  isHost: boolean;
  canPublish: boolean;
  isMicMuted: boolean;
  isCameraOff: boolean;
  stageParticipants: LiveStageParticipant[];
  onViewerCountChange?: (nonHostCount: number, isConnected: boolean) => void;
}

interface StageRendererProps {
  provider: string;
  videoProfile: LiveVideoProfile;
  hostUserId: string;
  hostTitle: string;
  isHost: boolean;
  canPublish: boolean;
  isMicMuted: boolean;
  isCameraOff: boolean;
  stageParticipants: LiveStageParticipant[];
  mediaError: string | null;
  onViewerCountChange?: (nonHostCount: number, isConnected: boolean) => void;
}

const LiveKitStageRenderer: React.FC<StageRendererProps> = ({
  provider,
  videoProfile,
  hostUserId,
  hostTitle,
  isHost,
  canPublish,
  isMicMuted,
  isCameraOff,
  stageParticipants,
  mediaError,
  onViewerCountChange,
}) => {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const connectionState = useConnectionState();
  const { localParticipant } = useLocalParticipant();
  const participants = useParticipants();
  const cameraTracks = useTracks([{ source: Track.Source.Camera, withPlaceholder: false }], {
    onlySubscribed: false,
  });

  // Laporkan jumlah peserta non-Host secara instan ke LiveRoomScreen saat room LiveKit tersambung
  useEffect(() => {
    if (!onViewerCountChange) return;
    const isConnected = connectionState === ConnectionState.Connected;
    const nonHostCount = participants.filter((p) => p.identity !== hostUserId).length;
    onViewerCountChange(nonHostCount, isConnected);
  }, [participants, hostUserId, connectionState, onViewerCountChange]);

  // Sinkronkan toggle mic/kamera lokal secara reaktif ketika user berhak publish (Host / tamu on_stage)
  useEffect(() => {
    if (!localParticipant) return;
    const enableMic = canPublish && !isMicMuted;
    const enableCam = canPublish && !isCameraOff;
    void localParticipant.setMicrophoneEnabled(enableMic).catch(() => {});
    void localParticipant.setCameraEnabled(enableCam).catch(() => {});
  }, [localParticipant, canPublish, isMicMuted, isCameraOff]);

  const validCameraTracks = useMemo(
    () => cameraTracks.filter(isTrackReference),
    [cameraTracks]
  );

  const hostTrack = useMemo(() => {
    return (
      validCameraTracks.find((t) => t.participant.identity === hostUserId) ||
      (isHost ? validCameraTracks.find((t) => t.participant.isLocal) : undefined)
    );
  }, [validCameraTracks, hostUserId, isHost]);

  const onStageGuests = useMemo(
    () => stageParticipants.filter((p) => p.state === 'on_stage'),
    [stageParticipants]
  );

  const isConnecting =
    connectionState === ConnectionState.Connecting ||
    connectionState === ConnectionState.Reconnecting;

  return (
    <View style={styles.stageRoot}>
      {hostTrack ? (
        <VideoTrack
          trackRef={hostTrack}
          style={styles.fullVideo}
          objectFit="cover"
          mirror={hostTrack.participant.isLocal}
          zOrder={0}
        />
      ) : (
        <View style={styles.hostPane}>
          <View style={styles.hostAvatarRing}>
            <Icon
              name={isCameraOff && isHost ? 'mic' : 'video'}
              size={34}
              color={colors.textOnAccent}
            />
          </View>
          <Text style={styles.hostLabel} numberOfLines={2}>
            {hostTitle}
          </Text>
          <View style={styles.streamMetaPill}>
            {isConnecting ? (
              <ActivityIndicator size="small" color={colors.textOnAccent} />
            ) : null}
            <Text style={styles.streamMetaText}>
              {mediaError
                ? mediaError
                : isConnecting
                  ? 'Menyambungkan media Live...'
                  : `${provider.toUpperCase()} · ${videoProfile.max_resolution} · ${videoProfile.max_fps}fps`}
            </Text>
          </View>
        </View>
      )}

      {hostTrack && isConnecting ? (
        <View style={styles.reconnectingBanner}>
          <ActivityIndicator size="small" color={colors.textOnAccent} />
          <Text style={styles.reconnectingText}>Menyambungkan ulang media…</Text>
        </View>
      ) : null}

      {onStageGuests.length > 0 && (
        <View style={styles.guestGrid}>
          {onStageGuests.map((guest) => {
            const guestTrack = validCameraTracks.find(
              (t) => t.participant.identity === guest.user_id
            );
            return (
              <View key={guest.user_id} style={styles.guestTile}>
                {guestTrack ? (
                  <VideoTrack
                    trackRef={guestTrack}
                    style={styles.guestVideo}
                    objectFit="cover"
                    mirror={guestTrack.participant.isLocal}
                    zOrder={1}
                  />
                ) : (
                  <View style={styles.guestAvatar}>
                    <Icon
                      name={guest.is_muted_by_host ? 'mute' : 'mic'}
                      size={18}
                      color={colors.textOnAccent}
                    />
                  </View>
                )}
                <View style={styles.guestNameBar}>
                  <Text style={styles.guestName} numberOfLines={1}>
                    {guest.display_name || guest.user_id}
                  </Text>
                </View>
              </View>
            );
          })}
        </View>
      )}
    </View>
  );
};

export const LiveMediaViewport: React.FC<LiveMediaViewportProps> = React.memo((props) => {
  const { wsUrl, accessToken, videoProfile, canPublish, isMicMuted, isCameraOff } = props;
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const [mediaError, setMediaError] = useState<string | null>(null);

  // Mulai & hentikan AudioSession native LiveKit sesuai siklus hidup LiveRoomScreen
  useEffect(() => {
    let active = true;
    const startAudio = async () => {
      try {
        await AudioSession.startAudioSession();
      } catch {
        // Aman no-op jika modul audio native tidak tersedia
      }
    };
    if (active) void startAudio();
    return () => {
      active = false;
      void AudioSession.stopAudioSession().catch(() => {});
    };
  }, []);

  const roomOptions = useMemo<RoomOptions>(() => {
    const dims = resolveLiveVideoDimensions(videoProfile.max_resolution);
    const fps = Math.max(10, Math.min(60, videoProfile.max_fps || 24));
    const maxBitrateBps = Math.max(200, videoProfile.max_bitrate_kbps || 800) * 1000;
    return {
      adaptiveStream: true,
      dynacast: true,
      videoCaptureDefaults: {
        facingMode: 'user',
        resolution: {
          width: dims.width,
          height: dims.height,
          frameRate: fps,
        },
      },
      publishDefaults: {
        videoEncoding: {
          maxBitrate: maxBitrateBps,
          maxFramerate: fps,
        },
      },
    };
  }, [videoProfile.max_resolution, videoProfile.max_fps, videoProfile.max_bitrate_kbps]);

  // Bila token atau URL server LiveKit kosong (mis. belum dikonfigurasi), tampilkan fallback aman tanpa crash
  if (!wsUrl || !accessToken) {
    return (
      <View style={styles.stageRoot}>
        <View style={styles.hostPane}>
          <View style={styles.hostAvatarRing}>
            <Icon name="video" size={34} color={colors.textOnAccent} />
          </View>
          <Text style={styles.hostLabel} numberOfLines={2}>
            {props.hostTitle}
          </Text>
          <View style={styles.streamMetaPill}>
            <Text style={styles.streamMetaText}>Server media Live belum dikonfigurasi</Text>
          </View>
        </View>
      </View>
    );
  }

  return (
    <LiveKitRoom
      serverUrl={wsUrl}
      token={accessToken}
      connect={true}
      audio={canPublish && !isMicMuted}
      video={canPublish && !isCameraOff}
      options={roomOptions}
      onConnected={() => setMediaError(null)}
      onError={(err) => setMediaError(getNativeSdkErrorMessage(err, tStatic('common.error.liveConnect')))}
    >
      <LiveKitStageRenderer {...props} mediaError={mediaError} />
    </LiveKitRoom>
  );
});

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
    },
    fullVideo: {
      position: 'absolute',
      top: 0,
      right: 0,
      bottom: 0,
      left: 0,
    },
    hostPane: {
      alignItems: 'center',
      gap: spacing.md,
      paddingHorizontal: spacing.lg,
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
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.xs,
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
    reconnectingBanner: {
      position: 'absolute',
      top: 96,
      flexDirection: 'row',
      alignItems: 'center',
      gap: spacing.xs,
      backgroundColor: 'rgba(0,0,0,0.65)',
      paddingHorizontal: spacing.md,
      paddingVertical: 6,
      borderRadius: radius.full,
    },
    reconnectingText: {
      fontSize: 12,
      fontWeight: '600',
      color: colors.textOnAccent,
    },
    guestGrid: {
      position: 'absolute',
      right: spacing.md,
      top: 108,
      gap: spacing.sm,
      width: 108,
    },
    guestTile: {
      height: 144,
      backgroundColor: 'rgba(15, 23, 42, 0.85)',
      borderWidth: 1,
      borderColor: 'rgba(255,255,255,0.2)',
      borderRadius: radius.md,
      overflow: 'hidden',
      alignItems: 'center',
      justifyContent: 'center',
    },
    guestVideo: {
      position: 'absolute',
      top: 0,
      right: 0,
      bottom: 0,
      left: 0,
    },
    guestAvatar: {
      width: 36,
      height: 36,
      borderRadius: 18,
      backgroundColor: colors.accentFill,
      alignItems: 'center',
      justifyContent: 'center',
    },
    guestNameBar: {
      position: 'absolute',
      left: 0,
      right: 0,
      bottom: 0,
      backgroundColor: 'rgba(0,0,0,0.55)',
      paddingHorizontal: 6,
      paddingVertical: 3,
    },
    guestName: {
      fontSize: 11,
      fontWeight: '600',
      color: colors.textOnAccent,
      textAlign: 'center',
    },
  });
