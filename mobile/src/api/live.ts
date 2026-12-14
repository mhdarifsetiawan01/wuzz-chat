/**
 * WuzzChat Exclusive Group Live Streaming API Client (V1)
 * Conforms to docs/openapi.yaml (Live Streaming) & backend/internal/api/live_handler.go
 * Menggunakan apiClient (AbortController 15 detik) & Idempotency-Key untuk transaksi Star.
 */

import * as Crypto from 'expo-crypto';
import { apiClient } from './client';
import type { LiveGiftTier, LiveSessionStatus, LiveStageState } from '../utils/liveSession';

export interface LiveVideoProfile {
  max_resolution: string;
  max_bitrate_kbps: number;
  max_fps: number;
}

export interface LiveGift {
  id: string;
  code: string;
  name: string;
  icon_key: string;
  asset_url?: string;
  animation_tier: LiveGiftTier;
  price_stars: number;
  sort_order: number;
  is_active: boolean;
  rules_json: string;
}

export interface LivePublicConfig {
  live_enabled: boolean;
  paid_live_enabled: boolean;
  live_gifts_enabled: boolean;
  stage_guest_enabled: boolean;
  paused_slot_purchase_enabled: boolean;
  max_duration_minutes: number;
  max_viewers_per_live: number;
  max_stage_guests: number;
  free_paused_slot_limit: number;
  extra_paused_slot_price_stars: number;
  ticket_price_min: number;
  ticket_price_max: number;
  video_profile: LiveVideoProfile;
  gifts: LiveGift[];
}

export interface LiveSession {
  id: string;
  tenant_id: string;
  group_id: string;
  creator_id: string;
  host_user_id: string;
  title: string;
  status: LiveSessionStatus;
  is_paid: boolean;
  ticket_price_stars: number;
  max_stage_guests: number;
  max_duration_seconds: number;
  max_viewers: number;
  media_provider: string;
  media_room_name: string;
  started_at: string;
  resumed_at?: string;
  paused_at?: string;
  ended_at?: string;
  end_reason?: string;
  active_duration_seconds: number;
  peak_viewers: number;
  current_viewers: number;
  total_tickets_sold: number;
  total_ticket_stars: number;
  total_gift_stars: number;
}

export interface LiveTokenResult {
  provider: string;
  ws_url: string;
  access_token: string;
  expires_at: string;
}

export interface StartLiveResponse {
  session: LiveSession;
  token: LiveTokenResult;
  video_profile: LiveVideoProfile;
  can_publish: boolean;
}

export interface ActiveLiveInfo {
  session: LiveSession;
  has_ticket: boolean;
  can_manage: boolean;
  video_profile: LiveVideoProfile;
}

export interface LiveTicketPurchaseResult {
  ticket_id: string;
  live_id: string;
  price_stars: number;
  balance: number;
  already_paid: boolean;
}

export interface LiveGiftSendResult {
  send_id: string;
  live_id: string;
  sender_user_id: string;
  gift: LiveGift;
  quantity: number;
  total_stars: number;
  balance: number;
  already_processed: boolean;
}

export interface LiveSlotPurchaseResult {
  creator_id: string;
  quantity: number;
  total_stars: number;
  free_slot_limit: number;
  extra_paused_slots: number;
  total_slot_limit: number;
  balance: number;
  already_processed: boolean;
}

export interface LiveStageParticipant {
  live_id: string;
  user_id: string;
  display_name?: string;
  state: LiveStageState;
  is_muted_by_host: boolean;
  updated_at: string;
}

export interface LivePausedSlotQuota {
  used_paused_slots: number;
  free_slot_limit: number;
  extra_slots: number;
  total_slot_limit: number;
  remaining_slots: number;
  extra_slot_price_stars: number;
  purchase_enabled: boolean;
}

export interface LiveDashboardSummary {
  active_count: number;
  paused_count: number;
  ended_count: number;
  total_sessions: number;
  total_active_duration_seconds: number;
  total_tickets_sold: number;
  total_ticket_stars: number;
  total_gift_stars: number;
  total_stars: number;
}

export interface LiveDashboardSession extends LiveSession {
  group_title: string;
  host_username: string;
  host_display_name: string;
}

export interface LiveHostBreakdownItem {
  host_user_id: string;
  host_username: string;
  host_display_name: string;
  session_count: number;
  live_count: number;
  paused_count: number;
  ended_count: number;
  total_duration_seconds: number;
  peak_viewers: number;
  total_tickets_sold: number;
  total_ticket_stars: number;
  total_gift_stars: number;
  total_stars: number;
}

export interface LiveDashboardData {
  slot_quota: LivePausedSlotQuota;
  summary: LiveDashboardSummary;
  sessions: LiveDashboardSession[];
  host_breakdown: LiveHostBreakdownItem[];
}

export type LiveStageAction = 'invite' | 'approve' | 'reject' | 'remove' | 'mute' | 'unmute' | 'accept';
export type LiveModerationAction = 'mute_chat' | 'unmute_chat' | 'kick';

export function generateLiveIdempotencyKey(): string {
  try {
    if (typeof Crypto?.randomUUID === 'function') {
      return Crypto.randomUUID();
    }
  } catch {
    // fallback non-native test env
  }
  return `lv_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
}

export const liveApi = {
  async getConfig(signal?: AbortSignal): Promise<LivePublicConfig> {
    const res = await apiClient<LivePublicConfig>('/api/live/config', { method: 'GET', signal });
    return {
      ...res,
      gifts: Array.isArray(res?.gifts) ? res.gifts : [],
    };
  },

  async startLive(
    groupId: string,
    input: { title: string; is_paid?: boolean; ticket_price_stars?: number },
    signal?: AbortSignal
  ): Promise<StartLiveResponse> {
    return apiClient<StartLiveResponse>(`/api/groups/${encodeURIComponent(groupId)}/lives`, {
      method: 'POST',
      body: JSON.stringify(input),
      signal,
    });
  },

  async getActiveLive(groupId: string, signal?: AbortSignal): Promise<ActiveLiveInfo | null> {
    const res = await apiClient<{ active: ActiveLiveInfo | null }>(
      `/api/groups/${encodeURIComponent(groupId)}/lives/active`,
      { method: 'GET', signal }
    );
    return res?.active ?? null;
  },

  async joinLive(liveId: string, signal?: AbortSignal): Promise<StartLiveResponse> {
    return apiClient<StartLiveResponse>(`/api/lives/${encodeURIComponent(liveId)}/join`, {
      method: 'POST',
      signal,
    });
  },

  async pauseLive(liveId: string): Promise<LiveSession> {
    const res = await apiClient<{ session: LiveSession }>(
      `/api/lives/${encodeURIComponent(liveId)}/pause`,
      { method: 'POST' }
    );
    return res.session;
  },

  async resumeLive(liveId: string): Promise<StartLiveResponse> {
    return apiClient<StartLiveResponse>(`/api/lives/${encodeURIComponent(liveId)}/resume`, {
      method: 'POST',
    });
  },

  async endLive(liveId: string): Promise<LiveSession> {
    const res = await apiClient<{ session: LiveSession }>(
      `/api/lives/${encodeURIComponent(liveId)}/end`,
      { method: 'POST' }
    );
    return res.session;
  },

  async buyTicket(
    liveId: string,
    idempotencyKey: string,
    signal?: AbortSignal
  ): Promise<LiveTicketPurchaseResult> {
    return apiClient<LiveTicketPurchaseResult>(`/api/lives/${encodeURIComponent(liveId)}/ticket`, {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      signal,
    });
  },

  async sendGift(
    liveId: string,
    giftCode: string,
    quantity: number,
    idempotencyKey: string,
    signal?: AbortSignal
  ): Promise<LiveGiftSendResult> {
    return apiClient<LiveGiftSendResult>(`/api/lives/${encodeURIComponent(liveId)}/gifts`, {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: JSON.stringify({ gift_code: giftCode, quantity }),
      signal,
    });
  },

  async purchasePausedSlot(
    quantity: number,
    idempotencyKey: string,
    signal?: AbortSignal
  ): Promise<LiveSlotPurchaseResult> {
    return apiClient<LiveSlotPurchaseResult>('/api/lives/slots/purchase', {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: JSON.stringify({ quantity }),
      signal,
    });
  },

  async listStage(liveId: string, signal?: AbortSignal): Promise<LiveStageParticipant[]> {
    const res = await apiClient<{ participants: LiveStageParticipant[] }>(
      `/api/lives/${encodeURIComponent(liveId)}/stage`,
      { method: 'GET', signal }
    );
    return Array.isArray(res?.participants) ? res.participants : [];
  },

  async requestStage(liveId: string): Promise<LiveStageParticipant> {
    const res = await apiClient<{ participant: LiveStageParticipant }>(
      `/api/lives/${encodeURIComponent(liveId)}/stage/request`,
      { method: 'POST' }
    );
    return res.participant;
  },

  async manageStage(
    liveId: string,
    userId: string,
    action: LiveStageAction
  ): Promise<LiveStageParticipant> {
    const res = await apiClient<{ participant: LiveStageParticipant }>(
      `/api/lives/${encodeURIComponent(liveId)}/stage/${encodeURIComponent(userId)}`,
      { method: 'POST', body: JSON.stringify({ action }) }
    );
    return res.participant;
  },

  async moderateViewer(
    liveId: string,
    userId: string,
    action: LiveModerationAction
  ): Promise<{ ok: boolean }> {
    return apiClient<{ ok: boolean }>(
      `/api/lives/${encodeURIComponent(liveId)}/moderate/${encodeURIComponent(userId)}`,
      { method: 'POST', body: JSON.stringify({ action }) }
    );
  },

  async getDashboard(
    params?: { status?: LiveSessionStatus; group_id?: string; host_user_id?: string; limit?: number },
    signal?: AbortSignal
  ): Promise<LiveDashboardData> {
    const qs = new URLSearchParams();
    if (params?.status) qs.set('status', params.status);
    if (params?.group_id) qs.set('group_id', params.group_id);
    if (params?.host_user_id) qs.set('host_user_id', params.host_user_id);
    if (params?.limit) qs.set('limit', String(params.limit));
    const q = qs.toString();
    const res = await apiClient<LiveDashboardData>(`/api/lives/dashboard${q ? `?${q}` : ''}`, {
      method: 'GET',
      signal,
    });
    return {
      ...res,
      sessions: Array.isArray(res?.sessions) ? res.sessions : [],
      host_breakdown: Array.isArray(res?.host_breakdown) ? res.host_breakdown : [],
    };
  },
};
