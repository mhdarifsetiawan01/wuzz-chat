/**
 * WuzzChat Account Verification API Client (is_verified)
 * Conforms to docs/BACKEND_API.md & backend/internal/api/verification_handler.go
 *
 * UI netral terhadap Google Play Billing (tidak menyebut metode bayar di luar Google Play).
 * Timeout 15s dikelola oleh apiClient; mutasi menggunakan header Idempotency-Key unik.
 */

import * as Crypto from 'expo-crypto';
import { apiClient } from './client';

export type VerificationCategory = 'individual' | 'business' | 'community' | 'public_figure';

export type VerificationStatus = 'none' | 'active' | 'pending_rereview' | 'expired' | 'revoked';

export type VerificationSource = 'paid_star' | 'free_manual' | 'free_application' | 'paid_play_sub' | '';

export type VerificationAppStatus = 'pending_review' | 'approved' | 'rejected' | 'cancelled' | 'expired';

export interface VerificationEvidence {
  type: string;
  url: string;
  label?: string;
}

export interface VerificationUiFlags {
  paid_registration_enabled: boolean;
  show_free_coming_soon: boolean;
  show_entry_in_settings: boolean;
  show_entry_in_profile: boolean;
  should_show_settings_row: boolean;
  should_show_profile_row: boolean;
}

export interface VerificationPlan {
  price_stars: number;
  duration_days: number;
  require_admin_review: boolean;
  renewal_instant_if_unchanged: boolean;
  review_expiry_days: number;
  play_product_id: string;
  play_product_stars: number;
}

export interface VerificationWalletSummary {
  balance: number;
  held_stars: number;
  debt: number;
}

export interface VerificationStateSummary {
  is_verified: boolean;
  status: VerificationStatus;
  source: VerificationSource;
  category?: VerificationCategory | '';
  is_permanent: boolean;
  verified_at?: string | null;
  verified_until?: string | null;
  days_remaining: number;
  is_expiring_soon: boolean;
  can_instant_renew: boolean;
  revoke_reason?: string;
  cooldown_until?: string | null;
}

export interface VerificationEligibility {
  eligible: boolean;
  google_linked: boolean;
  account_age_days: number;
  min_account_age_days: number;
  profile_complete: boolean;
  missing_profile_fields?: string[];
  not_suspended: boolean;
  no_star_debt: boolean;
  not_in_cooldown: boolean;
}

export interface VerificationApplication {
  id: string;
  user_id: string;
  kind: string;
  track: string;
  status: VerificationAppStatus;
  category: VerificationCategory;
  evidence: VerificationEvidence[];
  applicant_note: string;
  stars_amount: number;
  duration_days: number;
  escrow_id?: string;
  prev_display_name?: string;
  new_display_name?: string;
  prev_username?: string;
  new_username?: string;
  reviewed_by?: string;
  reviewed_by_username?: string;
  review_note?: string;
  reviewed_at?: string | null;
  expires_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface VerificationMeResponse {
  ui_flags: VerificationUiFlags;
  plan: VerificationPlan;
  wallet: VerificationWalletSummary;
  verification: VerificationStateSummary;
  eligibility: VerificationEligibility;
  active_application?: VerificationApplication | null;
  last_application?: VerificationApplication | null;
}

export interface SubmitVerificationRequest {
  category: VerificationCategory;
  reference_links?: string[];
  note?: string;
}

export interface SubmitVerificationResponse {
  application?: VerificationApplication | null;
  verification?: VerificationStateSummary | null;
  stars_charged: number;
  balance: number;
  instant: boolean;
  already_done?: boolean;
}

export interface CancelApplicationResponse {
  cancelled: boolean;
  refunded_stars: number;
}

export interface RenewVerificationResponse {
  verification: VerificationStateSummary;
}

export const VERIFICATION_NOTE_MAX = 250;
export const VERIFICATION_LINKS_MAX = 2;

export function newVerificationIdempotencyKey(): string {
  if (typeof Crypto.randomUUID === 'function') {
    return Crypto.randomUUID();
  }
  return `verif-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function normalizeResponse(raw: Partial<VerificationMeResponse> | null | undefined): VerificationMeResponse {
  return {
    ui_flags: {
      paid_registration_enabled: Boolean(raw?.ui_flags?.paid_registration_enabled),
      show_free_coming_soon: Boolean(raw?.ui_flags?.show_free_coming_soon),
      show_entry_in_settings: Boolean(raw?.ui_flags?.show_entry_in_settings),
      show_entry_in_profile: Boolean(raw?.ui_flags?.show_entry_in_profile),
      should_show_settings_row: Boolean(raw?.ui_flags?.should_show_settings_row),
      should_show_profile_row: Boolean(raw?.ui_flags?.should_show_profile_row),
    },
    plan: {
      price_stars: Number(raw?.plan?.price_stars ?? 150),
      duration_days: Number(raw?.plan?.duration_days ?? 30),
      require_admin_review: raw?.plan?.require_admin_review ?? true,
      renewal_instant_if_unchanged: raw?.plan?.renewal_instant_if_unchanged ?? true,
      review_expiry_days: Number(raw?.plan?.review_expiry_days ?? 7),
      play_product_id: String(raw?.plan?.play_product_id ?? 'star_verified_30d'),
      play_product_stars: Number(raw?.plan?.play_product_stars ?? 150),
    },
    wallet: {
      balance: Number(raw?.wallet?.balance ?? 0),
      held_stars: Number(raw?.wallet?.held_stars ?? 0),
      debt: Number(raw?.wallet?.debt ?? 0),
    },
    verification: {
      is_verified: Boolean(raw?.verification?.is_verified),
      status: raw?.verification?.status ?? 'none',
      source: raw?.verification?.source ?? '',
      category: raw?.verification?.category ?? '',
      is_permanent: Boolean(raw?.verification?.is_permanent),
      verified_at: raw?.verification?.verified_at ?? null,
      verified_until: raw?.verification?.verified_until ?? null,
      days_remaining: Number(raw?.verification?.days_remaining ?? 0),
      is_expiring_soon: Boolean(raw?.verification?.is_expiring_soon),
      can_instant_renew: Boolean(raw?.verification?.can_instant_renew),
      revoke_reason: raw?.verification?.revoke_reason ?? '',
      cooldown_until: raw?.verification?.cooldown_until ?? null,
    },
    eligibility: {
      eligible: Boolean(raw?.eligibility?.eligible),
      google_linked: Boolean(raw?.eligibility?.google_linked),
      account_age_days: Number(raw?.eligibility?.account_age_days ?? 0),
      min_account_age_days: Number(raw?.eligibility?.min_account_age_days ?? 7),
      profile_complete: Boolean(raw?.eligibility?.profile_complete),
      missing_profile_fields: Array.isArray(raw?.eligibility?.missing_profile_fields)
        ? raw!.eligibility!.missing_profile_fields
        : [],
      not_suspended: raw?.eligibility?.not_suspended ?? true,
      no_star_debt: raw?.eligibility?.no_star_debt ?? true,
      not_in_cooldown: raw?.eligibility?.not_in_cooldown ?? true,
    },
    active_application: raw?.active_application ?? null,
    last_application: raw?.last_application ?? null,
  };
}

export const verificationApi = {
  async getStatus(signal?: AbortSignal): Promise<VerificationMeResponse> {
    const raw = await apiClient<Partial<VerificationMeResponse>>('/api/me/verification', {
      signal,
      timeoutMs: 15000,
    });
    return normalizeResponse(raw);
  },

  async apply(
    payload: SubmitVerificationRequest,
    idempotencyKey = newVerificationIdempotencyKey(),
    signal?: AbortSignal,
  ): Promise<SubmitVerificationResponse> {
    return apiClient<SubmitVerificationResponse>('/api/me/verification/apply', {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: JSON.stringify({
        category: payload.category,
        reference_links: (payload.reference_links ?? []).map((u) => u.trim()).filter(Boolean),
        note: (payload.note ?? '').trim(),
      }),
      signal,
      timeoutMs: 15000,
    });
  },

  async cancelApplication(appId: string, signal?: AbortSignal): Promise<CancelApplicationResponse> {
    return apiClient<CancelApplicationResponse>(
      `/api/me/verification/applications/${encodeURIComponent(appId)}`,
      {
        method: 'DELETE',
        signal,
        timeoutMs: 15000,
      },
    );
  },

  async renew(
    idempotencyKey = newVerificationIdempotencyKey(),
    signal?: AbortSignal,
  ): Promise<RenewVerificationResponse> {
    return apiClient<RenewVerificationResponse>('/api/me/verification/renew', {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: '{}',
      signal,
      timeoutMs: 15000,
    });
  },
};
