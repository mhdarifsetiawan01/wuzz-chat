/**
 * WuzzChat Mobile Context - LiveContext
 * Mengelola konfigurasi dinamis Live Streaming, status Live aktif per grup,
 * serta state ruang Live berjalan (chat ephemeral, Gift combo, panggung, moderasi WS).
 */

import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { AppState, AppStateStatus } from 'react-native';
import {
  ActiveLiveInfo,
  generateLiveIdempotencyKey,
  liveApi,
  LiveGiftSendResult,
  LiveModerationAction,
  LivePublicConfig,
  LiveSession,
  LiveStageAction,
  LiveStageParticipant,
  LiveTokenResult,
  LiveVideoProfile,
  StartLiveResponse,
} from '../api/live';
import { websocketClient } from '../services/websocket';
import { mediaSessionGuard } from '../services/mediaSessionGuard';
import { requireLiveMediaPermissions } from '../services/liveMediaPermissions';
import {
  LiveGiftBroadcastEvent,
  LiveGiftComboItem,
  mergeGiftCombo,
  upsertStageParticipantList,
} from '../utils/liveSession';
import { useAuth } from './AuthContext';

export interface LiveChatEntry {
  id: string;
  liveId: string;
  senderId: string;
  senderName: string;
  content: string;
  timestampMs: number;
}

export interface ActiveLiveRoomState {
  session: LiveSession;
  token: LiveTokenResult;
  videoProfile: LiveVideoProfile;
  canPublish: boolean;
  isHost: boolean;
  chatMessages: LiveChatEntry[];
  giftCombos: LiveGiftComboItem[];
  stageParticipants: LiveStageParticipant[];
  isKicked: boolean;
  endedReason: string | null;
}

interface LiveContextValue {
  config: LivePublicConfig | null;
  liveEnabled: boolean;
  activeByGroup: Record<string, ActiveLiveInfo | null>;
  activeRoom: ActiveLiveRoomState | null;
  refreshConfig: () => Promise<LivePublicConfig | null>;
  refreshGroupLive: (groupId: string) => Promise<ActiveLiveInfo | null>;
  startGroupLive: (
    groupId: string,
    input: { title: string; is_paid?: boolean; ticket_price_stars?: number }
  ) => Promise<StartLiveResponse>;
  joinLiveSession: (liveId: string) => Promise<StartLiveResponse>;
  resumeLiveSession: (liveId: string) => Promise<StartLiveResponse>;
  pauseActiveLive: () => Promise<LiveSession | null>;
  endActiveLive: () => Promise<LiveSession | null>;
  leaveRoomLocal: () => void;
  sendLiveChat: (content: string) => boolean;
  sendLiveGift: (giftCode: string, quantity?: number) => Promise<LiveGiftSendResult | null>;
  requestStage: () => Promise<LiveStageParticipant | null>;
  manageStage: (userId: string, action: LiveStageAction) => Promise<LiveStageParticipant | null>;
  moderateViewer: (userId: string, action: LiveModerationAction) => Promise<boolean>;
}

const LiveContext = createContext<LiveContextValue | null>(null);

const MAX_LIVE_CHAT_ITEMS = 120;

function parseEventJSON(raw: unknown): Record<string, any> | null {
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

export const LiveProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { isAuthenticated, user } = useAuth();
  const [config, setConfig] = useState<LivePublicConfig | null>(null);
  const [activeByGroup, setActiveByGroup] = useState<Record<string, ActiveLiveInfo | null>>({});
  const [activeRoom, setActiveRoom] = useState<ActiveLiveRoomState | null>(null);
  const activeRoomRef = useRef<ActiveLiveRoomState | null>(null);
  activeRoomRef.current = activeRoom;
  const lastConfigFetchMsRef = useRef(0);

  const refreshConfig = useCallback(async (): Promise<LivePublicConfig | null> => {
    if (!isAuthenticated) {
      setConfig(null);
      return null;
    }
    try {
      const cfg = await liveApi.getConfig();
      lastConfigFetchMsRef.current = Date.now();
      setConfig(cfg);
      return cfg;
    } catch {
      return null;
    }
  }, [isAuthenticated]);

  useEffect(() => {
    if (!isAuthenticated) {
      setConfig(null);
      setActiveByGroup({});
      setActiveRoom(null);
      return;
    }
    void refreshConfig();
  }, [isAuthenticated, refreshConfig]);

  // Sinkronkan perubahan sakelar /admin/live saat aplikasi kembali ke foreground (throttle 15 dtk)
  useEffect(() => {
    if (!isAuthenticated) return;
    let prevState: AppStateStatus = AppState.currentState;
    const sub = AppState.addEventListener('change', (nextState) => {
      if (prevState !== 'active' && nextState === 'active') {
        if (Date.now() - lastConfigFetchMsRef.current >= 15000) {
          void refreshConfig();
        }
      }
      prevState = nextState;
    });
    return () => {
      sub.remove();
    };
  }, [isAuthenticated, refreshConfig]);

  const refreshGroupLive = useCallback(async (groupId: string): Promise<ActiveLiveInfo | null> => {
    if (!groupId || !groupId.startsWith('grp_')) return null;
    try {
      const info = await liveApi.getActiveLive(groupId);
      setActiveByGroup((prev) => ({ ...prev, [groupId]: info }));
      return info;
    } catch {
      return null;
    }
  }, []);

  const enterRoomFromResponse = useCallback(
    async (res: StartLiveResponse) => {
      const isHost = Boolean(user?.id && res.session.host_user_id === user.id);
      let participants: LiveStageParticipant[] = [];
      try {
        participants = await liveApi.listStage(res.session.id);
      } catch {
        participants = [];
      }
      setActiveRoom({
        session: res.session,
        token: res.token,
        videoProfile: res.video_profile,
        canPublish: res.can_publish,
        isHost,
        chatMessages: [],
        giftCombos: [],
        stageParticipants: participants,
        isKicked: false,
        endedReason: null,
      });
      setActiveByGroup((prev) => ({
        ...prev,
        [res.session.group_id]: {
          session: res.session,
          has_ticket: true,
          can_manage: Boolean(
            user?.id && (res.session.host_user_id === user.id || res.session.creator_id === user.id)
          ),
          video_profile: res.video_profile,
        },
      }));
    },
    [user?.id]
  );

  const startGroupLive = useCallback(
    async (groupId: string, input: { title: string; is_paid?: boolean; ticket_price_stars?: number }) => {
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isVoiceActive?.()) {
        throw new Error('Akhiri panggilan suara atau obrolan suara aktif terlebih dahulu sebelum memulai Siaran Langsung.');
      }
      await requireLiveMediaPermissions();
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isVoiceActive?.()) {
        throw new Error('Akhiri panggilan suara atau obrolan suara aktif terlebih dahulu sebelum memulai Siaran Langsung.');
      }
      const res = await liveApi.startLive(groupId, input);
      await enterRoomFromResponse(res);
      return res;
    },
    [enterRoomFromResponse]
  );

  const joinLiveSession = useCallback(
    async (liveId: string) => {
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isVoiceActive?.()) {
        throw new Error('Akhiri panggilan suara atau obrolan suara aktif terlebih dahulu sebelum bergabung ke Siaran Langsung.');
      }
      const res = await liveApi.joinLive(liveId);
      await enterRoomFromResponse(res);
      return res;
    },
    [enterRoomFromResponse]
  );

  const resumeLiveSession = useCallback(
    async (liveId: string) => {
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isVoiceActive?.()) {
        throw new Error('Akhiri panggilan suara atau obrolan suara aktif terlebih dahulu sebelum melanjutkan Siaran Langsung.');
      }
      await requireLiveMediaPermissions();
      if (mediaSessionGuard.isCallActive() || mediaSessionGuard.isVoiceActive?.()) {
        throw new Error('Akhiri panggilan suara atau obrolan suara aktif terlebih dahulu sebelum melanjutkan Siaran Langsung.');
      }
      const res = await liveApi.resumeLive(liveId);
      await enterRoomFromResponse(res);
      return res;
    },
    [enterRoomFromResponse]
  );

  // Sinkronkan status mutual exclusion Siaran Langsung dengan panggilan suara 1-on-1 & Voice Room
  useEffect(() => {
    const busy = Boolean(activeRoom && !activeRoom.endedReason);
    mediaSessionGuard.setLiveActive(busy);
    return () => {
      if (busy) {
        mediaSessionGuard.setLiveActive(false);
      }
    };
  }, [activeRoom]);

  const pauseActiveLive = useCallback(async () => {
    const room = activeRoomRef.current;
    if (!room) return null;
    const sess = await liveApi.pauseLive(room.session.id);
    setActiveByGroup((prev) => ({
      ...prev,
      [sess.group_id]: prev[sess.group_id]
        ? { ...prev[sess.group_id]!, session: sess }
        : { session: sess, has_ticket: true, can_manage: true, video_profile: room.videoProfile },
    }));
    setActiveRoom(null);
    return sess;
  }, []);

  const endActiveLive = useCallback(async () => {
    const room = activeRoomRef.current;
    if (!room) return null;
    const sess = await liveApi.endLive(room.session.id);
    setActiveByGroup((prev) => ({ ...prev, [sess.group_id]: null }));
    setActiveRoom(null);
    return sess;
  }, []);

  const leaveRoomLocal = useCallback(() => {
    setActiveRoom(null);
  }, []);

  const sendLiveChat = useCallback((content: string): boolean => {
    const room = activeRoomRef.current;
    const clean = content.trim();
    if (!room || !clean) return false;
    return websocketClient.sendLiveChatMessage(room.session.id, clean);
  }, []);

  const sendLiveGift = useCallback(
    async (giftCode: string, quantity = 1): Promise<LiveGiftSendResult | null> => {
      const room = activeRoomRef.current;
      if (!room) return null;
      return liveApi.sendGift(room.session.id, giftCode, quantity, generateLiveIdempotencyKey());
    },
    []
  );

  const requestStage = useCallback(async () => {
    const room = activeRoomRef.current;
    if (!room) return null;
    await requireLiveMediaPermissions();
    if (activeRoomRef.current?.session.id !== room.session.id || activeRoomRef.current.isKicked || activeRoomRef.current.endedReason) return null;
    return liveApi.requestStage(room.session.id);
  }, []);

  const manageStage = useCallback(async (userId: string, action: LiveStageAction) => {
    const room = activeRoomRef.current;
    if (!room) return null;
    if (action === 'accept') {
      await requireLiveMediaPermissions();
      if (activeRoomRef.current?.session.id !== room.session.id || activeRoomRef.current.isKicked || activeRoomRef.current.endedReason) return null;
    }
    return liveApi.manageStage(room.session.id, userId, action);
  }, []);

  const moderateViewer = useCallback(async (userId: string, action: LiveModerationAction) => {
    const room = activeRoomRef.current;
    if (!room) return false;
    const res = await liveApi.moderateViewer(room.session.id, userId, action);
    return Boolean(res?.ok);
  }, []);

  // Bersihkan gift combo kedaluwarsa secara berkala saat berada di LiveRoomScreen
  useEffect(() => {
    if (!activeRoom) return;
    const timer = setInterval(() => {
      const now = Date.now();
      setActiveRoom((prev) => {
        if (!prev || prev.giftCombos.length === 0) return prev;
        const kept = prev.giftCombos.filter((item) => item.expiresAtMs > now);
        return kept.length === prev.giftCombos.length ? prev : { ...prev, giftCombos: kept };
      });
    }, 1000);
    return () => clearInterval(timer);
  }, [Boolean(activeRoom)]);

  // Dengarkan seluruh event WebSocket Live Streaming
  useEffect(() => {
    if (!isAuthenticated) return;

    const unsubs: Array<() => void> = [];

    unsubs.push(
      websocketClient.on('live_started', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.group_id) return;
        void refreshGroupLive(String(p.group_id));
      })
    );

    unsubs.push(
      websocketClient.on('live_resumed', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.group_id) return;
        void refreshGroupLive(String(p.group_id));
      })
    );

    unsubs.push(
      websocketClient.on('live_paused', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.group_id) return;
        void refreshGroupLive(String(p.group_id));
        setActiveRoom((prev) => {
          if (!prev || prev.session.id !== p.live_id) return prev;
          return {
            ...prev,
            session: { ...prev.session, status: 'paused', current_viewers: 0 },
            endedReason: 'paused',
          };
        });
      })
    );

    unsubs.push(
      websocketClient.on('live_ended', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.group_id) return;
        setActiveByGroup((prev) => ({ ...prev, [String(p.group_id)]: null }));
        setActiveRoom((prev) => {
          if (!prev || prev.session.id !== p.live_id) return prev;
          return {
            ...prev,
            session: { ...prev.session, status: 'ended', current_viewers: 0 },
            endedReason: String(p.reason || 'host_ended'),
          };
        });
      })
    );

    unsubs.push(
      websocketClient.on('live_viewer_count', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.live_id) return;
        const viewers = Number(p.current_viewers || 0);
        const peak = Number(p.peak_viewers || viewers);
        setActiveByGroup((prev) => {
          const cur = prev[String(p.group_id)];
          if (!cur || cur.session.id !== p.live_id) return prev;
          return {
            ...prev,
            [String(p.group_id)]: {
              ...cur,
              session: { ...cur.session, current_viewers: viewers, peak_viewers: peak },
            },
          };
        });
        setActiveRoom((prev) => {
          if (!prev || prev.session.id !== p.live_id) return prev;
          return {
            ...prev,
            session: { ...prev.session, current_viewers: viewers, peak_viewers: peak },
          };
        });
      })
    );

    unsubs.push(
      websocketClient.on('live_chat_message', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.live_id || !p?.content) return;
        setActiveRoom((prev) => {
          if (!prev || prev.session.id !== p.live_id) return prev;
          const entry: LiveChatEntry = {
            id: String(msg?.id || `lc_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`),
            liveId: String(p.live_id),
            senderId: String(p.sender_id || ''),
            senderName: String(p.sender_name || 'Anggota'),
            content: String(p.content),
            timestampMs: Date.now(),
          };
          const next = [...prev.chatMessages, entry];
          return {
            ...prev,
            chatMessages: next.length > MAX_LIVE_CHAT_ITEMS ? next.slice(-MAX_LIVE_CHAT_ITEMS) : next,
          };
        });
      })
    );

    unsubs.push(
      websocketClient.on('live_gift_sent', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.live_id) return;
        const nowMs = Date.now();
        const ev: LiveGiftBroadcastEvent = {
          send_id: String(p.send_id || `gf_${nowMs}`),
          live_id: String(p.live_id),
          group_id: String(p.group_id || ''),
          sender_user_id: String(p.sender_user_id || ''),
          sender_name: String(p.sender_name || 'Anggota'),
          gift_id: String(p.gift_id || ''),
          gift_code: String(p.gift_code || ''),
          gift_name: String(p.gift_name || 'Gift'),
          icon_key: String(p.icon_key || 'star'),
          asset_url: p.asset_url ? String(p.asset_url) : undefined,
          animation_tier: (p.animation_tier || 'mini') as LiveGiftBroadcastEvent['animation_tier'],
          price_stars: Number(p.price_stars || 0),
          quantity: Number(p.quantity || 1),
          total_stars: Number(p.total_stars || 0),
          rules_json: p.rules_json ? String(p.rules_json) : undefined,
          receivedAtMs: nowMs,
        };
        setActiveRoom((prev) => {
          if (!prev || prev.session.id !== ev.live_id) return prev;
          return {
            ...prev,
            session: {
              ...prev.session,
              total_gift_stars: prev.session.total_gift_stars + ev.total_stars,
            },
            giftCombos: mergeGiftCombo(prev.giftCombos, ev, nowMs),
          };
        });
      })
    );

    unsubs.push(
      websocketClient.on('live_stage_updated', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.live_id || !p?.user_id) return;
        setActiveRoom((prev) => {
          if (!prev || prev.session.id !== p.live_id) return prev;
          const updated = upsertStageParticipantList(prev.stageParticipants, {
            live_id: String(p.live_id),
            user_id: String(p.user_id),
            display_name: p.display_name ? String(p.display_name) : undefined,
            state: p.state,
            is_muted_by_host: Boolean(p.is_muted_by_host),
            updated_at: new Date().toISOString(),
          });
          let nextCanPublish = prev.canPublish;
          if (user?.id && String(p.user_id) === user.id && !prev.isHost) {
            nextCanPublish = p.state === 'on_stage' && !p.is_muted_by_host;
          }
          return { ...prev, stageParticipants: updated, canPublish: nextCanPublish };
        });
      })
    );

    unsubs.push(
      websocketClient.on('live_kicked', (msg) => {
        const p = parseEventJSON(msg?.content);
        if (!p?.live_id || !p?.target_user_id) return;
        setActiveRoom((prev) => {
          if (!prev || prev.session.id !== p.live_id) return prev;
          if (user?.id && String(p.target_user_id) === user.id) {
            return { ...prev, isKicked: true, canPublish: false };
          }
          return {
            ...prev,
            stageParticipants: prev.stageParticipants.filter((s) => s.user_id !== String(p.target_user_id)),
          };
        });
      })
    );

    return () => {
      unsubs.forEach((fn) => fn());
    };
  }, [isAuthenticated, refreshGroupLive, user?.id]);

  const value = useMemo<LiveContextValue>(
    () => ({
      config,
      liveEnabled: Boolean(config?.live_enabled),
      activeByGroup,
      activeRoom,
      refreshConfig,
      refreshGroupLive,
      startGroupLive,
      joinLiveSession,
      resumeLiveSession,
      pauseActiveLive,
      endActiveLive,
      leaveRoomLocal,
      sendLiveChat,
      sendLiveGift,
      requestStage,
      manageStage,
      moderateViewer,
    }),
    [
      activeByGroup,
      activeRoom,
      config,
      endActiveLive,
      joinLiveSession,
      leaveRoomLocal,
      manageStage,
      moderateViewer,
      pauseActiveLive,
      refreshConfig,
      refreshGroupLive,
      requestStage,
      resumeLiveSession,
      sendLiveChat,
      sendLiveGift,
      startGroupLive,
    ]
  );

  return <LiveContext.Provider value={value}>{children}</LiveContext.Provider>;
};

export function useLive(): LiveContextValue {
  const ctx = useContext(LiveContext);
  if (!ctx) {
    throw new Error('useLive harus dipakai di dalam LiveProvider');
  }
  return ctx;
}
