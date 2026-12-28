import * as Crypto from 'expo-crypto';
import { apiClient } from './client';
import type { VoiceRoom } from './voice';

export interface ProOffer {
  enabled: boolean;
  price_stars: number;
  duration_days: number;
  play_product_id: string;
  play_product_stars: number;
  play_billing_enabled: boolean;
  current_plan: 'free' | 'pro';
  valid_until: string | null;
  star_balance: number;
}

export interface PurchaseProResponse {
  purchase: {
    id: string;
    payment_method: string;
    stars_spent: number;
    duration_days: number;
    status: string;
    valid_from: string;
    valid_until: string;
  };
  new_balance: number;
  valid_until: string;
  already_processed: boolean;
  upgraded_voice_rooms: VoiceRoom[];
}

export function newProIdempotencyKey(): string {
  try {
    if (typeof Crypto?.randomUUID === 'function') {
      return `pro_${Crypto.randomUUID()}`;
    }
  } catch {
    // fallback for test environment
  }
  return `pro_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
}

export const proApi = {
  async getOffer(signal?: AbortSignal): Promise<ProOffer> {
    return apiClient<ProOffer>('/api/me/pro/offer', { method: 'GET', signal });
  },

  async purchaseWithStars(
    idempotencyKey: string,
    paymentMethod: 'star_purchase' | 'play_purchase' = 'star_purchase',
    signal?: AbortSignal
  ): Promise<PurchaseProResponse> {
    return apiClient<PurchaseProResponse>('/api/me/pro/purchase', {
      method: 'POST',
      body: JSON.stringify({
        idempotency_key: idempotencyKey,
        payment_method: paymentMethod,
      }),
      signal,
    });
  },
};
