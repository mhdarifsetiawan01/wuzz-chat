import * as Crypto from 'expo-crypto';
import { apiClient } from './client';
import type { VoiceCardMetadata, VoiceMode } from '../utils/voiceSession';

export type { VoiceCardMetadata, VoiceMode };

export interface VoicePublicConfig {
  voice_enabled: boolean;
  paid_voice_enabled: boolean;
  voice_default_member_start_voice_room?: boolean;
  voice_default_admin_start_voice_room?: boolean;
  voice_extend_enabled: boolean;
  voice_extend_allow_participants: boolean;
  voice_free_base_duration_minutes: number;
  voice_pro_base_duration_minutes: number;
  voice_free_daily_quota_minutes?: number;
  voice_free_group_daily_limit_enabled?: boolean;
  voice_free_max_participants: number;
  voice_pro_max_participants: number;
  voice_free_meeting_max_participants?: number;
  voice_pro_meeting_max_participants?: number;
  voice_free_podcast_max_participants?: number;
  voice_pro_podcast_max_participants?: number;
  voice_free_podcast_max_speakers?: number;
  voice_pro_podcast_max_speakers?: number;
  voice_pro_empty_persistent?: boolean;
  voice_empty_room_grace_seconds?: number;
  voice_paid_empty_grace_seconds?: number;
  voice_standby_sleep_grace_seconds?: number;
  voice_anti_zombie_silence_minutes?: number;
  voice_member_start_cooldown_seconds?: number;
  voice_extend_step_minutes: number;
  voice_extend_price_stars: number;
  voice_max_total_duration_minutes: number;
  ticket_price_min: number;
  ticket_price_max: number;
  free_daily_remaining_seconds?: number;
  user_plan?: 'free' | 'pro';
  voice_provider_mode?: string;
}

export interface VoiceRoom {
  id: string;
  tenant_id: string;
  group_id: string;
  creator_id: string;
  host_user_id: string;
  title: string;
  mode: VoiceMode;
  status: 'active' | 'paused' | 'ended';
  is_paid: boolean;
  ticket_price_stars: number;
  plan_tier: 'free' | 'pro';
  base_duration_minutes: number;
  extended_minutes: number;
  max_participants: number;
  current_participants: number;
  peak_participants: number;
  livekit_room_name: string;
  card_message_id?: string;
  started_at: string;
  scheduled_end_at: string;
  ended_at?: string;
  end_reason?: string;
  media_state?: 'standby' | 'live';
  media_sleep_at?: string;
  last_audio_activity_at?: string;
}

export interface VoiceParticipant {
  room_id: string;
  user_id: string;
  display_name?: string;
  username?: string;
  avatar_url?: string;
  role: 'host' | 'co_host' | 'speaker' | 'listener';
  can_speak: boolean;
  is_muted_by_host: boolean;
  hand_raised: boolean;
  hand_raised_at?: string;
  is_kicked: boolean;
  is_connected: boolean;
  joined_at: string;
}

export interface VoiceTokenResult {
  provider: string;
  ws_url: string;
  access_token: string;
  expires_at: string;
}

export interface StartVoiceResponse {
  room: VoiceRoom;
  media_state?: 'standby' | 'live';
  token: VoiceTokenResult | null;
  can_publish: boolean;
}

export interface JoinVoiceResponse {
  room: VoiceRoom;
  media_state?: 'standby' | 'live';
  token: VoiceTokenResult | null;
  can_publish: boolean;
  participants: VoiceParticipant[];
}

export interface ActiveVoiceInfo {
  active: boolean;
  room: VoiceRoom;
  has_ticket: boolean;
  can_manage: boolean;
  participants?: VoiceParticipant[];
}

export interface VoiceTicketPurchaseResult {
  ticket_id: string;
  room_id: string;
  price_stars: number;
  balance: number;
  already_paid: boolean;
}

export interface VoiceExtendResult {
  extension_id: string;
  room_id: string;
  added_minutes: number;
  stars_spent: number;
  extended_minutes: number;
  scheduled_end_at: string;
  balance: number;
  already_processed: boolean;
}

export function generateVoiceIdempotencyKey(): string {
  try {
    if (typeof Crypto?.randomUUID === 'function') {
      return Crypto.randomUUID();
    }
  } catch {
    // fallback for unit test environment
  }
  return `vr_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
}

export const voiceApi = {
  async getConfig(groupIdOrSignal?: string | AbortSignal, signalArg?: AbortSignal): Promise<VoicePublicConfig> {
    const groupId = typeof groupIdOrSignal === 'string' ? groupIdOrSignal : undefined;
    const signal = typeof groupIdOrSignal === 'string' ? signalArg : groupIdOrSignal;
    const qs = groupId ? `?group_id=${encodeURIComponent(groupId)}` : '';
    return apiClient<VoicePublicConfig>(`/api/voice/config${qs}`, { method: 'GET', signal });
  },

  async startRoom(
    groupId: string,
    input: { title: string; mode: VoiceMode; is_paid?: boolean; ticket_price_stars?: number },
    signal?: AbortSignal
  ): Promise<StartVoiceResponse> {
    return apiClient<StartVoiceResponse>(`/api/groups/${encodeURIComponent(groupId)}/voice-rooms`, {
      method: 'POST',
      body: JSON.stringify({ ...input, supports_standby: true }),
      signal,
    });
  },

  async getActiveRoom(groupId: string, signal?: AbortSignal): Promise<ActiveVoiceInfo | null> {
    const res = await apiClient<{ active: boolean; room?: VoiceRoom; has_ticket?: boolean; can_manage?: boolean; participants?: VoiceParticipant[] }>(
      `/api/groups/${encodeURIComponent(groupId)}/voice-rooms/active`,
      { method: 'GET', signal }
    );
    if (!res?.active || !res.room) return null;
    return {
      active: true,
      room: res.room,
      has_ticket: Boolean(res.has_ticket),
      can_manage: Boolean(res.can_manage),
      participants: Array.isArray(res.participants) ? res.participants : [],
    };
  },

  async joinRoom(roomId: string, signal?: AbortSignal): Promise<JoinVoiceResponse> {
    return apiClient<JoinVoiceResponse>(`/api/voice-rooms/${encodeURIComponent(roomId)}/join`, {
      method: 'POST',
      body: JSON.stringify({ supports_standby: true }),
      signal,
    });
  },

  async leaveRoom(roomId: string, signal?: AbortSignal): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/leave`, {
      method: 'POST',
      body: JSON.stringify({}),
      signal,
    });
  },

  async reportActivity(roomId: string, signal?: AbortSignal): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/activity`, {
      method: 'POST',
      body: JSON.stringify({}),
      signal,
    });
  },

  async endRoom(roomId: string, signal?: AbortSignal): Promise<{ room: VoiceRoom }> {
    return apiClient<{ room: VoiceRoom }>(`/api/voice-rooms/${encodeURIComponent(roomId)}/end`, {
      method: 'POST',
      body: JSON.stringify({}),
      signal,
    });
  },

  async buyTicket(roomId: string, idemKey?: string, signal?: AbortSignal): Promise<VoiceTicketPurchaseResult> {
    return apiClient<VoiceTicketPurchaseResult>(`/api/voice-rooms/${encodeURIComponent(roomId)}/tickets`, {
      method: 'POST',
      headers: { 'Idempotency-Key': idemKey || generateVoiceIdempotencyKey() },
      body: JSON.stringify({}),
      signal,
    });
  },

  async extendDuration(roomId: string, idemKey?: string, signal?: AbortSignal): Promise<VoiceExtendResult> {
    return apiClient<VoiceExtendResult>(`/api/voice-rooms/${encodeURIComponent(roomId)}/extend`, {
      method: 'POST',
      headers: { 'Idempotency-Key': idemKey || generateVoiceIdempotencyKey() },
      body: JSON.stringify({}),
      signal,
    });
  },

  async raiseHand(roomId: string, raised: boolean, signal?: AbortSignal): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/raise-hand`, {
      method: 'POST',
      body: JSON.stringify({ raised }),
      signal,
    });
  },

  async setParticipantSpeak(roomId: string, userId: string, allow: boolean, signal?: AbortSignal): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/participants/${encodeURIComponent(userId)}/speak`, {
      method: 'POST',
      body: JSON.stringify({ allow }),
      signal,
    });
  },

  async muteParticipant(roomId: string, userId: string, signal?: AbortSignal): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/participants/${encodeURIComponent(userId)}/mute`, {
      method: 'POST',
      body: JSON.stringify({}),
      signal,
    });
  },

  async kickParticipant(
    roomId: string,
    userId: string,
    allowRejoin = false,
    signal?: AbortSignal
  ): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/participants/${encodeURIComponent(userId)}/kick`, {
      method: 'POST',
      body: JSON.stringify({ allow_rejoin: Boolean(allowRejoin) }),
      signal,
    });
  },

  async muteAll(roomId: string, signal?: AbortSignal): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/mute-all`, {
      method: 'POST',
      body: JSON.stringify({}),
      signal,
    });
  },

  async unmuteAll(roomId: string, signal?: AbortSignal): Promise<void> {
    await apiClient(`/api/voice-rooms/${encodeURIComponent(roomId)}/unmute-all`, {
      method: 'POST',
      body: JSON.stringify({}),
      signal,
    });
  },

  async listParticipants(roomId: string, signal?: AbortSignal): Promise<VoiceParticipant[]> {
    const res = await apiClient<{ participants: VoiceParticipant[] }>(
      `/api/voice-rooms/${encodeURIComponent(roomId)}/participants`,
      { method: 'GET', signal }
    );
    return Array.isArray(res?.participants) ? res.participants : [];
  },
};
