import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { AppState, AppStateStatus } from 'react-native';
import { AudioSession } from '@livekit/react-native';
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
import { callForegroundService } from '../services/callForegroundService';
import { showAlert } from '../services/dialog';
import {
  requireVoiceMicPermission,
  showVoicePermissionFailure,
  verifyVoiceMicPermission,
} from '../services/voiceMediaPermissions';
import { websocketClient } from '../services/websocket';
import { mediaSessionGuard } from '../services/mediaSessionGuard';
import { acquireMediaLock, releaseMediaLock } from '../utils/activeMediaLock';
import { shouldStartVoiceMicrophoneFgs } from '../utils/voiceSession';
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
  micPermissionGranted: boolean;
  remainingSeconds: number;
  isExtending: boolean;
  connectionState: VoiceConnectionState;
  refreshConfig: () => Promise<VoicePublicConfig | null>;
  refreshGroupVoice: (groupId: string) => Promise<ActiveVoiceInfo | null>;
  startVoiceRoom: (
    groupId: string,
    input: { title: string; mode: VoiceMode; is_paid?: boolean; ticket_price_stars?: number }
  ) => Promise<void>;
  joinVoiceRoom: (groupId: string, roomId: string) => Promise<void>;
  leaveVoiceRoom: () => Promise<void>;
  endVoiceRoom: () => Promise<void>;
  minimizeRoom: () => void;
  maximizeRoom: () => void;
  toggleMute: () => Promise<void>;
  toggleSpeaker: () => void;
  buyTicket: (roomId: string) => Promise<VoiceTicketPurchaseResult>;
  extendDuration: () => Promise<VoiceExtendResult | null>;
  toggleRaiseHand: (raised: boolean) => Promise<void>;
  grantSpeak: (userId: string) => Promise<void>;
  revokeSpeak: (userId: string) => Promise<void>;
  muteParticipant: (userId: string) => Promise<void>;
  muteAll: () => Promise<void>;
  unmuteAll: () => Promise<void>;
  kickParticipant: (userId: string) => Promise<void>;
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
  const [micPermissionGranted, setMicPermissionGranted] = useState(false);
  const [remainingSeconds, setRemainingSeconds] = useState(0);
  const [isExtending, setIsExtending] = useState(false);
  const [connectionState, setConnectionState] = useState<VoiceConnectionState>('disconnected');

  const lkRoomRef = useRef<Room | null>(null);
  const currentRoomRef = useRef<VoiceRoom | null>(null);
  currentRoomRef.current = currentRoom;
  const isMutedRef = useRef(true);
  isMutedRef.current = isMuted;
  const intentionalDisconnectRef = useRef(false);

  const stopVoiceFgsSafely = useCallback(() => {
    try {
      callForegroundService.stopOngoingCall();
    } catch {
      // non-fatal
    }
  }, []);

  const startVoiceFgsSafely = useCallback((roomTitle: string, speakerOn: boolean) => {
    try {
      callForegroundService.startOngoingCall({
        peerName: roomTitle || 'Obrolan Suara',
        statusText: 'Obrolan suara berlangsung',
        isSpeaker: speakerOn,
        connectedAtMs: Date.now(),
      });
    } catch {
      // non-fatal guard
    }
  }, []);

  const disconnectMedia = useCallback(async () => {
    intentionalDisconnectRef.current = true;
    const rm = lkRoomRef.current;
    lkRoomRef.current = null;
    if (rm) {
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
    try {
      await AudioSession.stopAudioSession();
    } catch {
      // ignore
    }
    stopVoiceFgsSafely();
    mediaSessionGuard.setVoiceActive(false);
    releaseMediaLock('voice');
    setActiveSpeakerIds([]);
    setConnectionState('disconnected');
    setIsMuted(true);
    setIsMinimized(false);
    setCurrentRoom(null);
    setParticipants([]);
  }, [stopVoiceFgsSafely]);

  const connectLiveKitAudio = useCallback(
    async (room: VoiceRoom, wsUrl: string, token: string, enableMicNow: boolean, micGranted: boolean) => {
      intentionalDisconnectRef.current = false;
      setConnectionState('connecting');
      try {
        await AudioSession.startAudioSession();
      } catch {
        // ignore if already started
      }
      const lkRoom = new Room({
        adaptiveStream: false,
        dynacast: false,
      });
      lkRoomRef.current = lkRoom;

      lkRoom.on(RoomEvent.ActiveSpeakersChanged, (speakers) => {
        setActiveSpeakerIds(speakers.map((s) => s.identity).filter(Boolean));
      });
      lkRoom.on(RoomEvent.Reconnecting, () => setConnectionState('reconnecting'));
      lkRoom.on(RoomEvent.Reconnected, () => setConnectionState('connected'));
      lkRoom.on(RoomEvent.Disconnected, () => {
        if (!intentionalDisconnectRef.current && lkRoomRef.current === lkRoom) {
          void disconnectMedia();
        } else {
          setConnectionState('disconnected');
        }
      });

      await lkRoom.connect(wsUrl, token);
      setConnectionState('connected');

      const allowFgs = shouldStartVoiceMicrophoneFgs({
        isConnected: true,
        micPermissionGranted: micGranted,
        wantsMicOrCanSpeak: enableMicNow,
      });

      if (allowFgs) {
        startVoiceFgsSafely(room.title, isSpeaker);
        try {
          await lkRoom.localParticipant.setMicrophoneEnabled(true);
          setIsMuted(false);
        } catch {
          setIsMuted(true);
        }
      } else {
        setIsMuted(true);
      }
    },
    [isSpeaker, startVoiceFgsSafely, disconnectMedia]
  );

  const refreshConfig = useCallback(async (): Promise<VoicePublicConfig | null> => {
    if (!isAuthenticated) return null;
    try {
      const cfg = await voiceApi.getConfig();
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
          stopVoiceFgsSafely();
          const rm = lkRoomRef.current;
          if (rm) {
            void rm.localParticipant.setMicrophoneEnabled(false).catch(() => {});
          }
          showAlert(tStatic('voice.permission.title'), tStatic('voice.room.micRevoked'));
        }
      });
    });
    return () => sub.remove();
  }, [stopVoiceFgsSafely]);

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
          void disconnectMedia();
          showAlert(tStatic('voice.room.kicked'));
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

      if (room && currentRoomRef.current && currentRoomRef.current.id === room.id) {
        setCurrentRoom(room);
      }
      if (Array.isArray(payload.participants)) {
        const list = payload.participants as VoiceParticipant[];
        if (currentRoomRef.current && room && currentRoomRef.current.id === room.id) {
          setParticipants(list);
          const me = list.find((p) => p.user_id === user?.id);
          if (me && (!me.can_speak || me.is_muted_by_host) && !isMutedRef.current) {
            setIsMuted(true);
            stopVoiceFgsSafely();
            void lkRoomRef.current?.localParticipant.setMicrophoneEnabled(false).catch(() => {});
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
    ] as const;
    const unsubs = eventTypes.map((et) => websocketClient.on(et, handleEvent(et)));
    return () => {
      unsubs.forEach((u) => u());
    };
  }, [isAuthenticated, user?.id, disconnectMedia, stopVoiceFgsSafely]);

  const startVoiceRoom = useCallback(
    async (groupId: string, input: { title: string; mode: VoiceMode; is_paid?: boolean; ticket_price_stars?: number }) => {
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isLiveActive() || !acquireMediaLock('voice')) {
        throw new Error('Ada panggilan atau sesi live yang sedang aktif.');
      }
      mediaSessionGuard.setVoiceActive(true);
      try {
        // WAJIB preflight izin mikrofon SEBELUM membuat sesi di server (cegah sesi hantu & crash Android 14+)
        await requireVoiceMicPermission();
        setMicPermissionGranted(true);
        const res = await voiceApi.startRoom(groupId, input);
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
        await connectLiveKitAudio(res.room, res.token.ws_url, res.token.access_token, true, true);
      } catch (err) {
        showVoicePermissionFailure(err);
        await disconnectMedia();
        throw err;
      }
    },
    [connectLiveKitAudio, disconnectMedia, user?.display_name, user?.username, user?.avatar_url]
  );

  const joinVoiceRoom = useCallback(
    async (groupId: string, roomId: string) => {
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isLiveActive() || !acquireMediaLock('voice')) {
        throw new Error('Ada panggilan atau sesi live yang sedang aktif.');
      }
      mediaSessionGuard.setVoiceActive(true);
      try {
        // Peserta boleh masuk listen-only tanpa izin mikrofon (0 force close di Android 14+)
        const micGranted = await verifyVoiceMicPermission();
        setMicPermissionGranted(micGranted);
        const res = await voiceApi.joinRoom(roomId);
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
        await connectLiveKitAudio(res.room, res.token.ws_url, res.token.access_token, false, micGranted);
      } catch (err) {
        await disconnectMedia();
        throw err;
      }
    },
    [connectLiveKitAudio, disconnectMedia, user?.id]
  );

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
      stopVoiceFgsSafely();
      return;
    }

    try {
      await requireVoiceMicPermission();
      setMicPermissionGranted(true);
    } catch (err) {
      showVoicePermissionFailure(err);
      return;
    }

    if (shouldStartVoiceMicrophoneFgs({ isConnected: true, micPermissionGranted: true, wantsMicOrCanSpeak: true })) {
      startVoiceFgsSafely(rm.title, isSpeaker);
    }
    try {
      await lk.localParticipant.setMicrophoneEnabled(true);
      setIsMuted(false);
    } catch {
      setIsMuted(true);
    }
  }, [isSpeaker, startVoiceFgsSafely, stopVoiceFgsSafely]);

  const toggleSpeaker = useCallback(() => {
    setIsSpeaker((prev) => {
      const next = !prev;
      try {
        callForegroundService.setNativeSpeakerphone(next);
      } catch {
        // ignore
      }
      return next;
    });
  }, []);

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

  const kickParticipant = useCallback(async (userId: string) => {
    const rm = currentRoomRef.current;
    if (!rm) return;
    await voiceApi.kickParticipant(rm.id, userId);
  }, []);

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
      micPermissionGranted,
      remainingSeconds,
      isExtending,
      connectionState,
      refreshConfig,
      refreshGroupVoice,
      startVoiceRoom,
      joinVoiceRoom,
      leaveVoiceRoom,
      endVoiceRoom,
      minimizeRoom: () => setIsMinimized(true),
      maximizeRoom: () => setIsMinimized(false),
      toggleMute,
      toggleSpeaker,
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
      micPermissionGranted,
      remainingSeconds,
      isExtending,
      connectionState,
      refreshConfig,
      refreshGroupVoice,
      startVoiceRoom,
      joinVoiceRoom,
      leaveVoiceRoom,
      endVoiceRoom,
      toggleMute,
      toggleSpeaker,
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
