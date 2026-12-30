import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { AppState, AppStateStatus } from 'react-native';
import { Room, RoomEvent } from 'livekit-client';
import {
  ActiveVoiceInfo,
  voiceApi,
  VoiceExtendResult,
  VoiceMode,
  VoiceParticipant,
  VoicePublicConfig,
  VoiceRoom,
  VoiceTicketPurchaseResult,
} from '../api/voice';
import { tStatic } from '../i18n/translate';
import { getNativeSdkErrorMessage } from '../utils/errorNormalizer';
import { callForegroundService } from '../services/callForegroundService';
import { voicePlaybackService } from '../services/voicePlaybackService';
import { showAlert } from '../services/dialog';
import {
  requireVoiceMicPermission,
  showVoicePermissionFailure,
  verifyVoiceMicPermission,
} from '../services/voiceMediaPermissions';
import { websocketClient } from '../services/websocket';
import { mediaSessionGuard } from '../services/mediaSessionGuard';
import { voiceAudioSession } from '../services/voiceAudioSession';
import { acquireMediaLock, releaseMediaLock } from '../utils/activeMediaLock';
import {
  needsAudioRoleUpgradeToSpeaker,
  resolveInitialVoiceAudioRole,
  resolveVoiceCaptureOptions,
  resolveVoicePublishOptions,
  VOICE_REMOTE_DEFAULT_VOLUME,
  type VoiceAudioRole,
  type VoiceMicProfile,
} from '../utils/voiceAudioProfile';
import {
  createVoiceActivityThrottle,
  nextIdleCountdownSecond,
  VOICE_IDLE_WARNING_DEFAULT_SECONDS,
} from '../utils/voiceIdleGuard';
import {
  shouldStartVoiceMicrophoneFgs,
  shouldStartVoicePlaybackFgs,
} from '../utils/voiceSession';
import { useAuth } from './AuthContext';

export type VoiceConnectionState = 'disconnected' | 'connecting' | 'connected' | 'reconnecting';

interface VoiceRoomContextValue {
  config: VoicePublicConfig | null;
  voiceEnabled: boolean;
  activeByGroup: Record<string, ActiveVoiceInfo | null>;
  currentRoom: VoiceRoom | null;
  participants: VoiceParticipant[];
  activeSpeakerIds: string[];
  isMinimized: boolean;
  isMuted: boolean;
  isSpeaker: boolean;
  isAudioMuted: boolean;
  isSwitchingAudioRole: boolean;
  liveMicEnabledByUserId: Record<string, boolean>;
  micProfile: VoiceMicProfile;
  micPermissionGranted: boolean;
  remainingSeconds: number;
  isExtending: boolean;
  connectionState: VoiceConnectionState;
  mediaState: 'standby' | 'live';
  idleWarningSecondsLeft: number | null;
  refreshConfig: (groupId?: string) => Promise<VoicePublicConfig | null>;
  refreshGroupVoice: (groupId: string) => Promise<ActiveVoiceInfo | null>;
  startVoiceRoom: (
    groupId: string,
    input: { title: string; mode: VoiceMode; is_paid?: boolean; ticket_price_stars?: number }
  ) => Promise<void>;
  joinVoiceRoom: (groupId: string, roomId: string) => Promise<void>;
  leaveVoiceRoom: () => Promise<void>;
  endVoiceRoom: () => Promise<void>;
  confirmStillHere: () => Promise<void>;
  refreshVoiceAfterProUpgrade: () => Promise<void>;
  minimizeRoom: () => void;
  maximizeRoom: () => void;
  toggleMute: () => Promise<void>;
  toggleSpeaker: () => void;
  toggleAudioMute: () => void;
  toggleMicProfile: () => Promise<void>;
  buyTicket: (roomId: string) => Promise<VoiceTicketPurchaseResult>;
  extendDuration: () => Promise<VoiceExtendResult | null>;
  toggleRaiseHand: (raised: boolean) => Promise<void>;
  grantSpeak: (userId: string) => Promise<void>;
  revokeSpeak: (userId: string) => Promise<void>;
  muteParticipant: (userId: string) => Promise<void>;
  muteAll: () => Promise<void>;
  unmuteAll: () => Promise<void>;
  kickParticipant: (userId: string, allowRejoin?: boolean) => Promise<void>;
}

const VoiceRoomContext = createContext<VoiceRoomContextValue | null>(null);

function parseVoicePayload(raw: unknown): Record<string, any> | null {
  if (!raw) return null;
  if (typeof raw === 'object') return raw as Record<string, any>;
  if (typeof raw === 'string') {
    try {
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === 'object' ? parsed : null;
    } catch {
      return null;
    }
  }
  return null;
}

export const VoiceRoomProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { isAuthenticated, user } = useAuth();
  const [config, setConfig] = useState<VoicePublicConfig | null>(null);
  const [activeByGroup, setActiveByGroup] = useState<Record<string, ActiveVoiceInfo | null>>({});
  const [currentRoom, setCurrentRoom] = useState<VoiceRoom | null>(null);
  const [participants, setParticipants] = useState<VoiceParticipant[]>([]);
  const [activeSpeakerIds, setActiveSpeakerIds] = useState<string[]>([]);
  const [isMinimized, setIsMinimized] = useState(false);
  const [isMuted, setIsMuted] = useState(true);
  const [isSpeaker, setIsSpeaker] = useState(true);
  const [isAudioMuted, setIsAudioMuted] = useState(false);
  const [isSwitchingAudioRole, setIsSwitchingAudioRole] = useState(false);
  const [liveMicEnabledByUserId, setLiveMicEnabledByUserId] = useState<Record<string, boolean>>({});
  const [micProfile, setMicProfile] = useState<VoiceMicProfile>('balanced');
  const [micPermissionGranted, setMicPermissionGranted] = useState(false);
  const [remainingSeconds, setRemainingSeconds] = useState(0);
  const [isExtending, setIsExtending] = useState(false);
  const [connectionState, setConnectionState] = useState<VoiceConnectionState>('disconnected');
  const [mediaState, setMediaState] = useState<'standby' | 'live'>('standby');
  const [idleWarningSecondsLeft, setIdleWarningSecondsLeft] = useState<number | null>(null);

  const lkRoomRef = useRef<Room | null>(null);
  const currentRoomRef = useRef<VoiceRoom | null>(null);
  currentRoomRef.current = currentRoom;
  const mediaStateRef = useRef<'standby' | 'live'>('standby');
  mediaStateRef.current = mediaState;
  const isMutedRef = useRef(true);
  isMutedRef.current = isMuted;
  const isSpeakerRef = useRef(true);
  isSpeakerRef.current = isSpeaker;
  const isAudioMutedRef = useRef(false);
  isAudioMutedRef.current = isAudioMuted;
  const micProfileRef = useRef<VoiceMicProfile>('balanced');
  micProfileRef.current = micProfile;
  const intentionalDisconnectRef = useRef(false);
  const recoveringWakeRef = useRef(false);
  const upgradingAudioRoleRef = useRef(false);
  const activeFgsKindRef = useRef<'none' | 'playback' | 'microphone'>('none');
  const sessionJoinedAtRef = useRef<number>(0);
  const activityThrottleRef = useRef(createVoiceActivityThrottle());

  const stopVoiceFgsSafely = useCallback(() => {
    try {
      callForegroundService.stopOngoingCall();
    } catch {
      // non-fatal
    }
  }, []);

  const ensurePlaybackFgs = useCallback(
    async (room: VoiceRoom) => {
      const statusText = tStatic(
        room.mode === 'podcast' ? 'voice.playback.podcastStatus' : 'voice.playback.meetingStatus'
      );
      if (sessionJoinedAtRef.current <= 0) {
        sessionJoinedAtRef.current = Date.now();
      }
      const payload = {
        roomTitle: room.title || 'Obrolan Suara',
        statusText,
        startedAtMs: sessionJoinedAtRef.current,
      };
      if (activeFgsKindRef.current === 'playback') {
        voicePlaybackService.updateVoicePlayback(payload);
        return;
      }
      const started = await voicePlaybackService.startVoicePlayback(payload);
      activeFgsKindRef.current = started ? 'playback' : 'none';
      stopVoiceFgsSafely();
    },
    [stopVoiceFgsSafely]
  );

  const ensureMicrophoneFgs = useCallback(
    async (room: VoiceRoom, speakerOn: boolean) => {
      if (sessionJoinedAtRef.current <= 0) {
        sessionJoinedAtRef.current = Date.now();
      }
      let ok = false;
      try {
        ok = await callForegroundService.startOngoingCall({
          peerName: room.title || 'Obrolan Suara',
          statusText: tStatic('voice.playback.meetingStatus'),
          isSpeaker: speakerOn,
          connectedAtMs: sessionJoinedAtRef.current,
          manageAudioRouting: false,
        });
      } catch {
        ok = false;
      }
      if (ok) {
        activeFgsKindRef.current = 'microphone';
        voicePlaybackService.stopVoicePlayback();
      } else {
        await ensurePlaybackFgs(room);
      }
    },
    [ensurePlaybackFgs]
  );

  const stopAllVoiceFgs = useCallback(() => {
    activeFgsKindRef.current = 'none';
    try {
      voicePlaybackService.stopVoicePlayback();
    } catch {
      // non-fatal
    }
    stopVoiceFgsSafely();
  }, [stopVoiceFgsSafely]);

  const syncLiveMicStates = useCallback((lkRoom: Room | null) => {
    const next: Record<string, boolean> = {};
    if (lkRoom) {
      if (lkRoom.localParticipant?.identity) {
        next[lkRoom.localParticipant.identity] = Boolean(lkRoom.localParticipant.isMicrophoneEnabled);
      }
      lkRoom.remoteParticipants.forEach((rp) => {
        if (rp.identity) {
          next[rp.identity] = Boolean(rp.isMicrophoneEnabled);
        }
      });
    }
    setLiveMicEnabledByUserId((prev) => {
      const prevKeys = Object.keys(prev);
      const nextKeys = Object.keys(next);
      if (prevKeys.length === nextKeys.length && nextKeys.every((k) => prev[k] === next[k])) {
        return prev;
      }
      return next;
    });
  }, []);

  const applyRemoteAudioVolume = useCallback((lkRoom: Room | null, muted: boolean) => {
    if (!lkRoom) return;
    const targetVol = muted ? 0 : VOICE_REMOTE_DEFAULT_VOLUME;
    lkRoom.remoteParticipants.forEach((rp) => {
      try {
        rp.setVolume(targetVol);
      } catch {
        // safe no-op
      }
    });
  }, []);

  const disconnectLiveKitOnly = useCallback(
    async (opts?: { preserveFgs?: boolean }) => {
      intentionalDisconnectRef.current = true;
      const rm = lkRoomRef.current;
      lkRoomRef.current = null;
      if (rm) {
        try {
          rm.removeAllListeners();
        } catch {
          // ignore
        }
        try {
          await rm.localParticipant.setMicrophoneEnabled(false);
        } catch {
          // ignore
        }
        try {
          await rm.disconnect();
        } catch {
          // ignore
        }
      }
      await voiceAudioSession.resetSession();
      if (!opts?.preserveFgs) {
        stopAllVoiceFgs();
      }
      isAudioMutedRef.current = false;
      setIsAudioMuted(false);
      setActiveSpeakerIds([]);
      setLiveMicEnabledByUserId({});
      setConnectionState('disconnected');
      setIsMuted(true);
    },
    [stopAllVoiceFgs]
  );

  const disconnectMedia = useCallback(async () => {
    await disconnectLiveKitOnly();
    upgradingAudioRoleRef.current = false;
    sessionJoinedAtRef.current = 0;
    setIsSwitchingAudioRole(false);
    activityThrottleRef.current.reset();
    mediaSessionGuard.setVoiceActive(false);
    releaseMediaLock('voice');
    setMediaState('standby');
    setIdleWarningSecondsLeft(null);
    setIsMinimized(false);
    setCurrentRoom(null);
    setParticipants([]);
  }, [disconnectLiveKitOnly]);

  const connectLiveKitAudio = useCallback(
    async (
      room: VoiceRoom,
      wsUrl: string,
      token: string,
      enableMicNow: boolean,
      micGranted: boolean,
      audioRoleOverride?: VoiceAudioRole,
      canSpeakNow?: boolean
    ) => {
      if (lkRoomRef.current) {
        await disconnectLiveKitOnly({
          preserveFgs: Boolean(audioRoleOverride === 'speaker' && activeFgsKindRef.current !== 'none'),
        });
      }
      intentionalDisconnectRef.current = false;
      setConnectionState('connecting');
      setMediaState('live');

      const allowFgs = shouldStartVoiceMicrophoneFgs({
        isConnected: true,
        micPermissionGranted: micGranted,
        wantsMicOrCanSpeak: enableMicNow,
        mediaState: 'live',
      });
      const publishOpts = resolveVoicePublishOptions(room.mode);
      const captureOpts = resolveVoiceCaptureOptions(room.mode, micProfileRef.current);

      const isHostNow = room.host_user_id === user?.id || room.creator_id === user?.id;
      const initialAudioRole: VoiceAudioRole =
        audioRoleOverride ??
        resolveInitialVoiceAudioRole({
          mode: room.mode,
          isHost: isHostNow,
          canSpeak: Boolean(canSpeakNow || enableMicNow),
          isMutedByHost: false,
        });

      await voiceAudioSession.applyRole(initialAudioRole, isSpeakerRef.current);

      const lkRoom = new Room({
        adaptiveStream: false,
        dynacast: false,
        audioCaptureDefaults: captureOpts,
        publishDefaults: {
          audioPreset: { maxBitrate: publishOpts.audioBitrate },
          dtx: publishOpts.dtx,
          red: publishOpts.red,
        },
      });
      lkRoomRef.current = lkRoom;

      const handleLiveMicUpdate = () => {
        if (lkRoomRef.current === lkRoom) {
          syncLiveMicStates(lkRoom);
        }
      };

      lkRoom.on(RoomEvent.ActiveSpeakersChanged, (speakers) => {
        const ids = speakers.map((s) => s.identity).filter(Boolean);
        setActiveSpeakerIds(ids);
        if (user?.id && ids.includes(user.id) && activityThrottleRef.current.canReport()) {
          activityThrottleRef.current.markReported();
          void voiceApi.reportActivity(room.id).catch(() => {});
        }
      });
      lkRoom.on(RoomEvent.ParticipantConnected, () => {
        handleLiveMicUpdate();
        if (lkRoomRef.current === lkRoom && isAudioMutedRef.current) {
          applyRemoteAudioVolume(lkRoom, true);
        }
      });
      lkRoom.on(RoomEvent.ParticipantDisconnected, handleLiveMicUpdate);
      lkRoom.on(RoomEvent.TrackPublished, handleLiveMicUpdate);
      lkRoom.on(RoomEvent.TrackUnpublished, handleLiveMicUpdate);
      lkRoom.on(RoomEvent.TrackMuted, handleLiveMicUpdate);
      lkRoom.on(RoomEvent.TrackUnmuted, handleLiveMicUpdate);
      lkRoom.on(RoomEvent.LocalTrackPublished, handleLiveMicUpdate);
      lkRoom.on(RoomEvent.LocalTrackUnpublished, handleLiveMicUpdate);
      lkRoom.on(RoomEvent.TrackSubscribed, () => {
        if (lkRoomRef.current === lkRoom && isAudioMutedRef.current) {
          applyRemoteAudioVolume(lkRoom, true);
        }
      });
      lkRoom.on(RoomEvent.Reconnecting, () => setConnectionState('reconnecting'));
      lkRoom.on(RoomEvent.Reconnected, () => {
        setConnectionState('connected');
        handleLiveMicUpdate();
      });
      lkRoom.on(RoomEvent.Disconnected, () => {
        if (!intentionalDisconnectRef.current && lkRoomRef.current === lkRoom) {
          // Jangan langsung mengeluarkan user dari room: LiveKit DeleteRoom bisa tiba lebih dulu
          // sebelum WS voice_media_sleep di jaringan lambat. Putus LiveKit dulu lalu cek status server.
          void disconnectLiveKitOnly().then(async () => {
            const active = currentRoomRef.current;
            if (!active || active.id !== room.id) return;
            try {
              const info = await voiceApi.getActiveRoom(active.group_id);
              if (info?.active && info.room && info.room.id === active.id && info.room.status !== 'ended') {
                setCurrentRoom(info.room);
                setParticipants(info.participants || []);
                if (info.room.media_state === 'standby') {
                  setMediaState('standby');
                  return;
                }
              }
            } catch {
              // fallback di bawah jika server tak terjangkau
            }
            await disconnectMedia();
          });
        } else {
          setConnectionState('disconnected');
        }
      });

      try {
        await lkRoom.connect(wsUrl, token);
      } catch (connectErr) {
        if (lkRoomRef.current === lkRoom) {
          lkRoomRef.current = null;
        }
        try {
          lkRoom.removeAllListeners();
          await lkRoom.disconnect();
        } catch {
          // ignore
        }
        setConnectionState('disconnected');
        throw new Error(getNativeSdkErrorMessage(connectErr, tStatic('common.error.voiceConnect')));
      }
      if (lkRoomRef.current !== lkRoom) return;
      setConnectionState('connected');
      syncLiveMicStates(lkRoom);
      applyRemoteAudioVolume(lkRoom, isAudioMutedRef.current);

      if (allowFgs) {
        try {
          await lkRoom.localParticipant.setMicrophoneEnabled(true, captureOpts);
          await ensureMicrophoneFgs(room, isSpeakerRef.current);
          setIsMuted(false);
          syncLiveMicStates(lkRoom);
        } catch {
          setIsMuted(true);
          await ensurePlaybackFgs(room);
        }
      } else {
        setIsMuted(true);
        if (
          shouldStartVoicePlaybackFgs({
            isConnected: true,
            mediaState: 'live',
            isMicFgsActive: false,
          })
        ) {
          await ensurePlaybackFgs(room);
        }
      }
    },
    [
      applyRemoteAudioVolume,
      disconnectLiveKitOnly,
      disconnectMedia,
      ensureMicrophoneFgs,
      ensurePlaybackFgs,
      syncLiveMicStates,
      user?.id,
    ]
  );

  const upgradeAudioSessionToSpeaker = useCallback(
    async (enableMicAfter: boolean): Promise<boolean> => {
      if (upgradingAudioRoleRef.current) return false;
      const room = currentRoomRef.current;
      if (!room) return false;
      if (voiceAudioSession.getState().activeRole === 'speaker') {
        return true;
      }

      upgradingAudioRoleRef.current = true;
      setIsSwitchingAudioRole(true);
      isAudioMutedRef.current = false;
      setIsAudioMuted(false);
      try {
        // WAJIB ambil JWT LiveKit BARU dari backend (canPublish: true) sebelum reconnect.
        // Memakai ulang JWT lama milik listener (canPublish: false) akan menyebabkan LiveKit SFU
        // menolak publish mikrofon setelah disconnect menghapus permission dinamis UpdateParticipant.
        const res = await voiceApi.joinRoom(room.id);
        if (
          res.media_state !== 'live' ||
          !res.token ||
          !res.can_publish ||
          currentRoomRef.current?.id !== room.id
        ) {
          return false;
        }
        const micGranted = await verifyVoiceMicPermission();
        setMicPermissionGranted(micGranted);
        await connectLiveKitAudio(
          res.room,
          res.token.ws_url,
          res.token.access_token,
          enableMicAfter,
          micGranted,
          'speaker',
          Boolean(res.can_publish)
        );
        return true;
      } catch (err) {
        if (!lkRoomRef.current) {
          stopAllVoiceFgs();
          setConnectionState('disconnected');
          showAlert('Info', getNativeSdkErrorMessage(err, tStatic('common.error.voiceConnect')));
        } else if (enableMicAfter) {
          showAlert('Info', getNativeSdkErrorMessage(err, tStatic('common.error.voiceConnect')));
        }
        return false;
      } finally {
        upgradingAudioRoleRef.current = false;
        setIsSwitchingAudioRole(false);
      }
    },
    [connectLiveKitAudio, stopAllVoiceFgs]
  );

  const refreshConfig = useCallback(async (groupId?: string): Promise<VoicePublicConfig | null> => {
    if (!isAuthenticated) return null;
    try {
      const cfg = await voiceApi.getConfig(groupId);
      setConfig(cfg);
      return cfg;
    } catch {
      return null;
    }
  }, [isAuthenticated]);

  const refreshGroupVoice = useCallback(async (groupId: string): Promise<ActiveVoiceInfo | null> => {
    if (!isAuthenticated || !groupId.startsWith('grp_')) return null;
    try {
      const info = await voiceApi.getActiveRoom(groupId);
      setActiveByGroup((prev) => ({ ...prev, [groupId]: info }));
      return info;
    } catch {
      return null;
    }
  }, [isAuthenticated]);

  useEffect(() => {
    if (!isAuthenticated) {
      setConfig(null);
      setActiveByGroup({});
      void disconnectMedia();
      return;
    }
    void refreshConfig();
  }, [isAuthenticated, refreshConfig, disconnectMedia]);

  // Countdown timer
  useEffect(() => {
    if (!currentRoom) {
      setRemainingSeconds(0);
      return;
    }
    const updateRem = () => {
      const endMs = new Date(currentRoom.scheduled_end_at).getTime();
      const diff = Math.max(0, Math.floor((endMs - Date.now()) / 1000));
      setRemainingSeconds(diff);
    };
    updateRem();
    const id = setInterval(updateRem, 1000);
    return () => clearInterval(id);
  }, [currentRoom]);

  // Mid-session microphone permission revocation guard (Android 11-16+)
  useEffect(() => {
    const sub = AppState.addEventListener('change', (nextState: AppStateStatus) => {
      if (nextState !== 'active' || !currentRoomRef.current) return;
      void verifyVoiceMicPermission().then((granted) => {
        setMicPermissionGranted(granted);
        if (!granted && !isMutedRef.current) {
          setIsMuted(true);
          const rm = lkRoomRef.current;
          if (rm) {
            void rm.localParticipant.setMicrophoneEnabled(false).catch(() => {});
          }
          if (currentRoomRef.current) {
            void ensurePlaybackFgs(currentRoomRef.current);
          } else {
            stopAllVoiceFgs();
          }
          showAlert(tStatic('voice.permission.title'), tStatic('voice.room.micRevoked'));
        }
      });
    });
    return () => sub.remove();
  }, [ensurePlaybackFgs, stopAllVoiceFgs]);

  // WebSocket event listener
  useEffect(() => {
    if (!isAuthenticated) return;
    const handleEvent = (type: string) => (msg: any) => {
      const payload = parseVoicePayload(msg?.content);
      if (!payload) return;
      const groupId = String(payload.group_id || msg?.room || '');
      const room: VoiceRoom | undefined = payload.room;

      if (type === 'voice_room_started' && room) {
        setActiveByGroup((prev) => ({
          ...prev,
          [groupId]: { active: true, room, has_ticket: !room.is_paid, can_manage: room.host_user_id === user?.id },
        }));
        return;
      }

      if (type === 'voice_room_ended') {
        setActiveByGroup((prev) => ({ ...prev, [groupId]: null }));
        if (currentRoomRef.current && room && currentRoomRef.current.id === room.id) {
          void disconnectMedia();
          showAlert(tStatic('voice.room.ended'));
        }
        return;
      }

      if (type === 'voice_room_kicked') {
        const targetId = String(payload.target_user_id || '');
        if (
          targetId &&
          targetId === user?.id &&
          currentRoomRef.current &&
          (!room || currentRoomRef.current.id === room.id)
        ) {
          const canRejoin = Boolean(payload.allow_rejoin);
          void disconnectMedia();
          showAlert(tStatic(canRejoin ? 'voice.room.kickedTemp' : 'voice.room.kickedPerm'));
        }
        return;
      }

      if (room && groupId) {
        setActiveByGroup((prev) => {
          const existing = prev[groupId];
          return {
            ...prev,
            [groupId]: {
              active: room.status !== 'ended',
              room,
              has_ticket: existing?.has_ticket ?? (!room.is_paid || room.host_user_id === user?.id || room.creator_id === user?.id),
              can_manage: existing?.can_manage ?? (room.host_user_id === user?.id || room.creator_id === user?.id),
              participants: Array.isArray(payload.participants)
                ? (payload.participants as VoiceParticipant[])
                : existing?.participants,
            },
          };
        });
      }

      if (type === 'voice_media_wake' && room && payload.token) {
        if (currentRoomRef.current && currentRoomRef.current.id === room.id) {
          setCurrentRoom(room);
          void verifyVoiceMicPermission().then((granted) => {
            setMicPermissionGranted(granted);
            void connectLiveKitAudio(
              room,
              payload.token.ws_url,
              payload.token.access_token,
              Boolean(payload.can_publish),
              granted,
              undefined,
              Boolean(payload.can_publish)
            );
          });
        }
        return;
      }

      if (type === 'voice_media_sleep' && room) {
        if (currentRoomRef.current && currentRoomRef.current.id === room.id) {
          setCurrentRoom(room);
          setMediaState('standby');
          void disconnectLiveKitOnly();
        }
        return;
      }

      if (type === 'voice_idle_warning' && room) {
        if (currentRoomRef.current && currentRoomRef.current.id === room.id) {
          const sec = typeof payload.countdown_seconds === 'number'
            ? payload.countdown_seconds
            : VOICE_IDLE_WARNING_DEFAULT_SECONDS;
          setIdleWarningSecondsLeft(sec);
        }
        return;
      }

      if (type === 'voice_room_upgraded_pro' && room) {
        if (currentRoomRef.current && currentRoomRef.current.id === room.id) {
          setCurrentRoom(room);
        }
        if (groupId) {
          setActiveByGroup((prev) => {
            const existing = prev[groupId];
            return existing ? { ...prev, [groupId]: { ...existing, room } } : prev;
          });
        }
        return;
      }

      if (room && currentRoomRef.current && currentRoomRef.current.id === room.id) {
        setCurrentRoom(room);
        // Auto-recovery bila WS voice_media_wake sempat terlewat di jaringan tidak stabil:
        // room sudah 'live' di server namun LiveKit lokal belum tersambung.
        if (
          room.media_state === 'live' &&
          !lkRoomRef.current &&
          !recoveringWakeRef.current &&
          !upgradingAudioRoleRef.current
        ) {
          recoveringWakeRef.current = true;
          void voiceApi
            .joinRoom(room.id)
            .then(async (res) => {
              if (res.media_state === 'live' && res.token && currentRoomRef.current?.id === room.id && !lkRoomRef.current) {
                const granted = await verifyVoiceMicPermission();
                setMicPermissionGranted(granted);
                await connectLiveKitAudio(
                  res.room,
                  res.token.ws_url,
                  res.token.access_token,
                  Boolean(res.can_publish),
                  granted,
                  undefined,
                  Boolean(res.can_publish)
                );
              }
            })
            .catch(() => {})
            .finally(() => {
              recoveringWakeRef.current = false;
            });
        }
      }
      if (Array.isArray(payload.participants)) {
        const list = payload.participants as VoiceParticipant[];
        if (currentRoomRef.current && room && currentRoomRef.current.id === room.id) {
          setParticipants(list);
          const me = list.find((p) => p.user_id === user?.id);
          if (me && (!me.can_speak || me.is_muted_by_host) && !isMutedRef.current) {
            setIsMuted(true);
            void lkRoomRef.current?.localParticipant.setMicrophoneEnabled(false).catch(() => {});
            void ensurePlaybackFgs(room);
          } else if (
            me &&
            lkRoomRef.current &&
            needsAudioRoleUpgradeToSpeaker({
              currentAudioRole: voiceAudioSession.getState().activeRole,
              canSpeakNow: Boolean(me.can_speak),
              isMutedByHost: Boolean(me.is_muted_by_host),
            })
          ) {
            void upgradeAudioSessionToSpeaker(false);
          }
        }
      }
    };

    const eventTypes = [
      'voice_room_started',
      'voice_room_ended',
      'voice_room_extended',
      'voice_room_participants_updated',
      'voice_room_hand_updated',
      'voice_room_kicked',
      'voice_media_wake',
      'voice_media_sleep',
      'voice_idle_warning',
      'voice_room_upgraded_pro',
    ] as const;
    const unsubs = eventTypes.map((et) => websocketClient.on(et, handleEvent(et)));
    const appStateSub = AppState.addEventListener('change', (nextState) => {
      if (nextState !== 'active') return;
      const active = currentRoomRef.current;
      if (!active || lkRoomRef.current || recoveringWakeRef.current || upgradingAudioRoleRef.current) return;
      recoveringWakeRef.current = true;
      void voiceApi
        .getActiveRoom(active.group_id)
        .then(async (info) => {
          if (!info?.active || !info.room || info.room.id !== active.id || info.room.status === 'ended') {
            await disconnectMedia();
            return;
          }
          setCurrentRoom(info.room);
          setParticipants(info.participants || []);
          if (info.room.media_state === 'live' && !lkRoomRef.current) {
            const res = await voiceApi.joinRoom(info.room.id);
            if (res.media_state === 'live' && res.token && currentRoomRef.current?.id === info.room.id && !lkRoomRef.current) {
              const granted = await verifyVoiceMicPermission();
              setMicPermissionGranted(granted);
              await connectLiveKitAudio(
                  res.room,
                  res.token.ws_url,
                  res.token.access_token,
                  Boolean(res.can_publish),
                  granted,
                  undefined,
                  Boolean(res.can_publish)
                );
            }
          }
        })
        .catch(() => {})
        .finally(() => {
          recoveringWakeRef.current = false;
        });
    });
    return () => {
      unsubs.forEach((u) => u());
      appStateSub.remove();
    };
  }, [
    isAuthenticated,
    user?.id,
    disconnectMedia,
    disconnectLiveKitOnly,
    connectLiveKitAudio,
    ensurePlaybackFgs,
    upgradeAudioSessionToSpeaker,
  ]);

  const leaveVoiceRoom = useCallback(async () => {
    const rm = currentRoomRef.current;
    await disconnectMedia();
    if (rm) {
      try {
        await voiceApi.leaveRoom(rm.id);
      } catch {
        // ignore
      }
    }
  }, [disconnectMedia]);

  // Tombol "Keluar" / "Tutup" pada notifikasi Android Foreground Service
  useEffect(() => {
    const unsubPlayback = voicePlaybackService.onLeaveRequested(() => {
      if (currentRoomRef.current) {
        void leaveVoiceRoom();
      }
    });
    const unsubCallFgs = callForegroundService.onHangupFromNotification(() => {
      if (currentRoomRef.current && !mediaSessionGuard.isCallActive()) {
        void leaveVoiceRoom();
      }
    });
    return () => {
      unsubPlayback();
      unsubCallFgs();
    };
  }, [leaveVoiceRoom]);

  const startVoiceRoom = useCallback(
    async (groupId: string, input: { title: string; mode: VoiceMode; is_paid?: boolean; ticket_price_stars?: number }) => {
      if (currentRoomRef.current) {
        await leaveVoiceRoom();
      }
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isLiveActive() || !acquireMediaLock('voice')) {
        throw new Error('Ada panggilan atau sesi live yang sedang aktif.');
      }
      mediaSessionGuard.setVoiceActive(true);
      try {
        // WAJIB preflight izin mikrofon SEBELUM membuat sesi di server (cegah sesi hantu & crash Android 14+)
        await requireVoiceMicPermission();
        setMicPermissionGranted(true);
        const res = await voiceApi.startRoom(groupId, input);
        sessionJoinedAtRef.current = Date.now();
        setCurrentRoom(res.room);
        setParticipants([
          {
            room_id: res.room.id,
            user_id: res.room.host_user_id,
            display_name: user?.display_name,
            username: user?.username,
            avatar_url: user?.avatar_url,
            role: 'host',
            can_speak: true,
            is_muted_by_host: false,
            hand_raised: false,
            is_kicked: false,
            is_connected: true,
            joined_at: res.room.started_at,
          },
        ]);
        setIsMinimized(false);
        setActiveByGroup((prev) => ({
          ...prev,
          [groupId]: { active: true, room: res.room, has_ticket: true, can_manage: true },
        }));
        if (res.media_state === 'standby' || !res.token) {
          setMediaState('standby');
          setConnectionState('disconnected');
        } else {
          await connectLiveKitAudio(res.room, res.token.ws_url, res.token.access_token, true, true);
        }
      } catch (err) {
        showVoicePermissionFailure(err);
        await disconnectMedia();
        throw err;
      }
    },
    [connectLiveKitAudio, disconnectMedia, leaveVoiceRoom, user?.display_name, user?.username, user?.avatar_url]
  );

  const joinVoiceRoom = useCallback(
    async (groupId: string, roomId: string) => {
      if (currentRoomRef.current && currentRoomRef.current.id !== roomId) {
        await leaveVoiceRoom();
      }
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isLiveActive() || !acquireMediaLock('voice')) {
        throw new Error('Ada panggilan atau sesi live yang sedang aktif.');
      }
      mediaSessionGuard.setVoiceActive(true);
      try {
        // Peserta boleh masuk listen-only tanpa izin mikrofon (0 force close di Android 14+)
        const micGranted = await verifyVoiceMicPermission();
        setMicPermissionGranted(micGranted);
        const res = await voiceApi.joinRoom(roomId);
        sessionJoinedAtRef.current = Date.now();
        setCurrentRoom(res.room);
        setParticipants(res.participants || []);
        setIsMinimized(false);
        setActiveByGroup((prev) => ({
          ...prev,
          [groupId]: {
            active: true,
            room: res.room,
            has_ticket: true,
            can_manage: res.room.host_user_id === user?.id || res.room.creator_id === user?.id,
          },
        }));
        if (res.media_state === 'standby' || !res.token) {
          setMediaState('standby');
          setConnectionState('disconnected');
        } else {
          await connectLiveKitAudio(
            res.room,
            res.token.ws_url,
            res.token.access_token,
            false,
            micGranted,
            undefined,
            Boolean(res.can_publish)
          );
        }
      } catch (err) {
        await disconnectMedia();
        throw err;
      }
    },
    [connectLiveKitAudio, disconnectMedia, leaveVoiceRoom, user?.id]
  );

  const endVoiceRoom = useCallback(async () => {
    const rm = currentRoomRef.current;
    if (rm) {
      setActiveByGroup((prev) => ({ ...prev, [rm.group_id]: null }));
    }
    await disconnectMedia();
    if (rm) {
      try {
        await voiceApi.endRoom(rm.id);
      } catch {
        // ignore
      }
    }
  }, [disconnectMedia]);

  const toggleMute = useCallback(async () => {
    const rm = currentRoomRef.current;
    const lk = lkRoomRef.current;
    if (!rm || !lk) return;

    if (!isMutedRef.current) {
      setIsMuted(true);
      try {
        await lk.localParticipant.setMicrophoneEnabled(false);
      } catch {
        // ignore
      }
      await ensurePlaybackFgs(rm);
      syncLiveMicStates(lk);
      return;
    }

    try {
      await requireVoiceMicPermission();
      setMicPermissionGranted(true);
    } catch (err) {
      showVoicePermissionFailure(err);
      return;
    }

    if (voiceAudioSession.getState().activeRole !== 'speaker') {
      await upgradeAudioSessionToSpeaker(true);
      return;
    }

    try {
      const captureOpts = resolveVoiceCaptureOptions(rm.mode, micProfileRef.current);
      await lk.localParticipant.setMicrophoneEnabled(true, captureOpts);
      if (
        shouldStartVoiceMicrophoneFgs({
          isConnected: true,
          micPermissionGranted: true,
          wantsMicOrCanSpeak: true,
          mediaState: mediaStateRef.current,
        })
      ) {
        await ensureMicrophoneFgs(rm, isSpeakerRef.current);
      }
      setIsMuted(false);
      syncLiveMicStates(lk);
    } catch {
      setIsMuted(true);
      await ensurePlaybackFgs(rm);
    }
  }, [ensureMicrophoneFgs, ensurePlaybackFgs, syncLiveMicStates, upgradeAudioSessionToSpeaker]);

  const toggleSpeaker = useCallback(() => {
    setIsSpeaker((prev) => {
      const next = !prev;
      isSpeakerRef.current = next;
      void voiceAudioSession.selectSpeakerOutput(next);
      return next;
    });
  }, []);

  const toggleAudioMute = useCallback(() => {
    setIsAudioMuted((prev) => {
      const next = !prev;
      isAudioMutedRef.current = next;
      applyRemoteAudioVolume(lkRoomRef.current, next);
      return next;
    });
  }, [applyRemoteAudioVolume]);

  const toggleMicProfile = useCallback(async () => {
    const next: VoiceMicProfile = micProfileRef.current === 'soft' ? 'balanced' : 'soft';
    micProfileRef.current = next;
    setMicProfile(next);

    const rm = currentRoomRef.current;
    const lk = lkRoomRef.current;
    if (!rm || !lk || isMutedRef.current) return;

    try {
      const captureOpts = resolveVoiceCaptureOptions(rm.mode, next);
      await lk.localParticipant.setMicrophoneEnabled(false);
      await lk.localParticipant.setMicrophoneEnabled(true, captureOpts);
    } catch {
      setIsMuted(true);
      await ensurePlaybackFgs(rm);
    }
  }, [ensurePlaybackFgs]);

  const buyTicket = useCallback(async (roomId: string) => {
    const res = await voiceApi.buyTicket(roomId);
    setActiveByGroup((prev) => {
      const next = { ...prev };
      for (const gid of Object.keys(next)) {
        const info = next[gid];
        if (info && info.room.id === roomId) {
          next[gid] = { ...info, has_ticket: true };
        }
      }
      return next;
    });
    return res;
  }, []);

  const extendDuration = useCallback(async (): Promise<VoiceExtendResult | null> => {
    const rm = currentRoomRef.current;
    if (!rm || isExtending) return null;
    setIsExtending(true);
    try {
      const res = await voiceApi.extendDuration(rm.id);
      setCurrentRoom((prev) =>
        prev
          ? {
              ...prev,
              extended_minutes: res.extended_minutes,
              scheduled_end_at: res.scheduled_end_at,
            }
          : prev
      );
      return res;
    } finally {
      setIsExtending(false);
    }
  }, [isExtending]);

  const toggleRaiseHand = useCallback(async (raised: boolean) => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.raiseHand(rm.id, raised);
  }, []);

  const grantSpeak = useCallback(async (userId: string) => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.setParticipantSpeak(rm.id, userId, true);
  }, []);

  const revokeSpeak = useCallback(async (userId: string) => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.setParticipantSpeak(rm.id, userId, false);
  }, []);

  const muteParticipant = useCallback(async (userId: string) => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.muteParticipant(rm.id, userId);
  }, []);

  const muteAll = useCallback(async () => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.muteAll(rm.id);
  }, []);

  const unmuteAll = useCallback(async () => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.unmuteAll(rm.id);
  }, []);

  const kickParticipant = useCallback(async (userId: string, allowRejoin = false) => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.kickParticipant(rm.id, userId, allowRejoin);
  }, []);

  const confirmStillHere = useCallback(async () => {
    const rm = currentRoomRef.current;
    setIdleWarningSecondsLeft(null);
    if (!rm) return;
    activityThrottleRef.current.markReported();
    try {
      await voiceApi.reportActivity(rm.id);
    } catch {
      // ignore
    }
  }, []);

  const refreshVoiceAfterProUpgrade = useCallback(async () => {
    const rm = currentRoomRef.current;
    await refreshConfig(rm?.group_id);
    if (rm) {
      const info = await refreshGroupVoice(rm.group_id);
      if (info?.room) {
        setCurrentRoom(info.room);
      }
    }
  }, [refreshConfig, refreshGroupVoice]);

  // Anti-Zombie 60s countdown timer
  useEffect(() => {
    if (idleWarningSecondsLeft === null) return;
    const id = setInterval(() => {
      setIdleWarningSecondsLeft((prev) => {
        const res = nextIdleCountdownSecond(prev);
        if (res.shouldAutoLeave) {
          void leaveVoiceRoom();
          return null;
        }
        return res.nextSeconds;
      });
    }, 1000);
    return () => clearInterval(id);
  }, [idleWarningSecondsLeft !== null, leaveVoiceRoom]);

  const value = useMemo<VoiceRoomContextValue>(
    () => ({
      config,
      voiceEnabled: Boolean(config?.voice_enabled),
      activeByGroup,
      currentRoom,
      participants,
      activeSpeakerIds,
      isMinimized,
      isMuted,
      isSpeaker,
      isAudioMuted,
      isSwitchingAudioRole,
      liveMicEnabledByUserId,
      micProfile,
      micPermissionGranted,
      remainingSeconds,
      isExtending,
      connectionState,
      mediaState,
      idleWarningSecondsLeft,
      refreshConfig,
      refreshGroupVoice,
      startVoiceRoom,
      joinVoiceRoom,
      leaveVoiceRoom,
      endVoiceRoom,
      confirmStillHere,
      refreshVoiceAfterProUpgrade,
      minimizeRoom: () => setIsMinimized(true),
      maximizeRoom: () => setIsMinimized(false),
      toggleMute,
      toggleSpeaker,
      toggleAudioMute,
      toggleMicProfile,
      buyTicket,
      extendDuration,
      toggleRaiseHand,
      grantSpeak,
      revokeSpeak,
      muteParticipant,
      muteAll,
      unmuteAll,
      kickParticipant,
    }),
    [
      config,
      activeByGroup,
      currentRoom,
      participants,
      activeSpeakerIds,
      isMinimized,
      isMuted,
      isSpeaker,
      isAudioMuted,
      isSwitchingAudioRole,
      liveMicEnabledByUserId,
      micProfile,
      micPermissionGranted,
      remainingSeconds,
      isExtending,
      connectionState,
      mediaState,
      idleWarningSecondsLeft,
      refreshConfig,
      refreshGroupVoice,
      startVoiceRoom,
      joinVoiceRoom,
      leaveVoiceRoom,
      endVoiceRoom,
      confirmStillHere,
      refreshVoiceAfterProUpgrade,
      toggleMute,
      toggleSpeaker,
      toggleAudioMute,
      toggleMicProfile,
      buyTicket,
      extendDuration,
      toggleRaiseHand,
      grantSpeak,
      revokeSpeak,
      muteParticipant,
      muteAll,
      unmuteAll,
      kickParticipant,
    ]
  );

  return <VoiceRoomContext.Provider value={value}>{children}</VoiceRoomContext.Provider>;
};

export function useVoiceRoom(): VoiceRoomContextValue {
  const ctx = useContext(VoiceRoomContext);
  if (!ctx) throw new Error('useVoiceRoom must be used within VoiceRoomProvider');
  return ctx;
}
