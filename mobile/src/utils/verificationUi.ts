/**
 * Pure UI helpers for Account Verification (MOB-1)
 * Kept free of React Native native imports so all logic can be unit-tested in Node.
 */

import type { VerificationMeResponse } from '../api/verification';
import type { TranslateFn } from '../i18n/translate';

/**
 * Menentukan apakah baris "Verifikasi Akun" harus tampil di SettingsScreen.
 * Selalu hormati flag server `should_show_settings_row`, dengan fallback aman bila
 * user sudah memiliki status aktif/pending.
 */
export function shouldShowSettingsVerificationRow(
  data: Pick<VerificationMeResponse, 'ui_flags' | 'verification' | 'active_application'> | null | undefined,
): boolean {
  if (!data) return false;
  const hasActiveOrPending =
    data.verification?.status === 'active' ||
    data.verification?.status === 'pending_rereview' ||
    data.active_application?.status === 'pending_review';
  // Pengaman escrow/lencana aktif: selalu tampil agar user bisa memantau status / batal escrow.
  if (hasActiveOrPending) return true;
  if (data.ui_flags?.should_show_settings_row) return true;
  return Boolean(
    data.ui_flags?.show_entry_in_settings &&
      (data.ui_flags?.paid_registration_enabled || data.ui_flags?.show_free_coming_soon),
  );
}

export type VerificationStatusTone = 'warning' | 'success' | 'accent' | 'muted';

/**
 * Menghasilkan label & warna semantik status verifikasi untuk baris di SettingsScreen (tanpa nested ternary).
 */
export function getSettingsVerificationDisplay(
  data: Pick<VerificationMeResponse, 'verification' | 'active_application'>,
  t: TranslateFn,
): { value: string; tone: VerificationStatusTone } {
  if (
    data.active_application?.status === 'pending_review' &&
    data.active_application?.kind !== 'profile_rereview'
  ) {
    return { value: t('verification.settingsValPending'), tone: 'warning' };
  }
  if (data.verification.status === 'pending_rereview') {
    return { value: t('verification.settingsValReReview'), tone: 'warning' };
  }
  if (data.verification.status === 'active') {
    if (data.verification.is_permanent) {
      return { value: t('verification.settingsValPermanent'), tone: 'success' };
    }
    if (data.verification.is_expiring_soon) {
      return { value: t('verification.settingsValExpiringSoon'), tone: 'warning' };
    }
    return {
      value: t('verification.settingsValActiveDays', { days: data.verification.days_remaining }),
      tone: 'accent',
    };
  }
  return { value: t('verification.settingsValNone'), tone: 'muted' };
}

/**
 * Menghasilkan judul, subjudul & warna semantik baris kontekstual di UserProfileScreen (khusus isSelf).
 */
export function getProfileVerificationDisplay(
  data: Pick<VerificationMeResponse, 'verification' | 'active_application'>,
  t: TranslateFn,
): { title: string; subtitle: string; tone: 'warning' | 'accent' } {
  if (
    data.active_application?.status === 'pending_review' &&
    data.active_application?.kind !== 'profile_rereview'
  ) {
    return {
      title: t('verification.profileRowPending'),
      subtitle: t('verification.profileRowPendingSub', {
        stars: data.active_application.stars_amount,
      }),
      tone: 'warning',
    };
  }
  if (data.verification.status === 'pending_rereview') {
    return {
      title: t('verification.profileRowReReview'),
      subtitle: t('verification.profileRowReReviewSub'),
      tone: 'warning',
    };
  }
  if (data.verification.is_expiring_soon) {
    return {
      title: t('verification.profileRowExpiring'),
      subtitle: t('verification.profileRowExpiringSub', {
        days: data.verification.days_remaining,
      }),
      tone: 'warning',
    };
  }
  return {
    title: t('verification.profileRowGet'),
    subtitle: t('verification.profileRowGetSub'),
    tone: 'accent',
  };
}

interface RawVerificationConfig {
  paid_registration_enabled?: boolean;
  show_free_coming_soon?: boolean;
  show_entry_in_settings?: boolean;
  show_entry_in_profile?: boolean;
}

function readRawVerificationConfig(raw: Record<string, unknown> | undefined): RawVerificationConfig | null {
  const v = raw?.verification;
  if (!v || typeof v !== 'object' || Array.isArray(v)) return null;
  return v as RawVerificationConfig;
}

/**
 * Menentukan apakah SettingsScreen perlu menembak GET /api/me/verification.
 * Jika /api/config menyatakan fitur mati & user belum verified & sudah pernah cek 1x di sesi ini
 * (memastikan tidak ada escrow pending), hindari polling berulang di VPS lambat.
 */
export function shouldPrefetchVerificationOnSettings(
  rawConfig: Record<string, unknown> | undefined,
  isVerified: boolean,
  hasCheckedOnce: boolean,
  hasCachedActiveOrPending: boolean,
): boolean {
  if (isVerified || hasCachedActiveOrPending || !hasCheckedOnce) return true;
  const cfg = readRawVerificationConfig(rawConfig);
  if (!cfg) return true;
  return Boolean(cfg.paid_registration_enabled || cfg.show_free_coming_soon);
}

/**
 * Menentukan apakah UserProfileScreen (isSelf) perlu menembak GET /api/me/verification.
 * Bila /api/config menyatakan pintu profil dimatikan atau pendaftaran mati dan user tidak verified,
 * lewati panggilan jaringan yang tidak perlu.
 */
export function shouldPrefetchVerificationOnProfile(
  rawConfig: Record<string, unknown> | undefined,
  isVerified: boolean,
): boolean {
  const cfg = readRawVerificationConfig(rawConfig);
  if (!cfg) return true;
  if (cfg.show_entry_in_profile === false) return false;
  if (cfg.paid_registration_enabled === false && !isVerified) return false;
  return true;
}

/**
 * Menentukan apakah kartu kontekstual verifikasi harus tampil di UserProfileScreen (khusus isSelf).
 * Saat user sudah terverifikasi normal (>3 hari) atau permanen, kartu disembunyikan agar profil bersih.
 */
export function shouldShowProfileVerificationRow(
  data: Pick<VerificationMeResponse, 'ui_flags' | 'verification' | 'active_application'> | null | undefined,
  isSelf: boolean,
): boolean {
  if (!isSelf || !data) return false;
  if (typeof data.ui_flags?.should_show_profile_row === 'boolean') {
    if (!data.ui_flags.should_show_profile_row) return false;
    // Sembunyikan jika sudah active permanen atau active > 3 hari (tidak expiring soon)
    if (
      data.verification?.status === 'active' &&
      (data.verification.is_permanent || !data.verification.is_expiring_soon)
    ) {
      return false;
    }
    return true;
  }
  return false;
}

/**
 * Validasi tautan referensi opsional di klien sebelum dikirim ke backend.
 * Mengizinkan string kosong (karena opsional) atau URL http/https dengan host publik.
 */
export function validateReferenceUrl(raw: string): { valid: boolean; normalized: string; reason?: 'protocol' | 'host' } {
  const trimmed = raw.trim();
  if (!trimmed) return { valid: true, normalized: '' };
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return { valid: false, normalized: trimmed, reason: 'protocol' };
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return { valid: false, normalized: trimmed, reason: 'protocol' };
  }
  const host = parsed.hostname.toLowerCase();
  if (!host || host === 'localhost' || host.endsWith('.local') || !host.includes('.')) {
    return { valid: false, normalized: trimmed, reason: 'host' };
  }
  // Tolak literal IPv4 privat / loopback / CGNAT / link-local
  const ipv4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (ipv4) {
    const [a, b] = [Number(ipv4[1]), Number(ipv4[2])];
    if (
      a === 10 ||
      a === 127 ||
      a === 0 ||
      (a === 169 && b === 254) ||
      (a === 172 && b >= 16 && b <= 31) ||
      (a === 192 && b === 168) ||
      (a === 100 && b >= 64 && b <= 127)
    ) {
      return { valid: false, normalized: trimmed, reason: 'host' };
    }
  }
  return { valid: true, normalized: parsed.toString() };
}

/**
 * Memformat sisa waktu cooldown penolakan menjadi teks ringkas (mis. "22 jam 15 menit" / "22h 15m").
 * Mengembalikan null bila cooldown sudah berakhir atau tidak valid.
 */
export function formatRemainingCooldown(
  cooldownUntilIso: string | null | undefined,
  t: TranslateFn,
  nowMs = Date.now(),
): string | null {
  if (!cooldownUntilIso) return null;
  const targetMs = Date.parse(cooldownUntilIso);
  if (!Number.isFinite(targetMs)) return null;
  const diffMs = targetMs - nowMs;
  if (diffMs <= 0) return null;
  const totalMinutes = Math.ceil(diffMs / 60000);
  const hours = Math.floor(totalMinutes / 60);
  const minutes = totalMinutes % 60;
  if (hours > 0 && minutes > 0) {
    return t('verification.cooldownHoursMinutes', { hours, minutes });
  }
  if (hours > 0) {
    return t('verification.cooldownHoursOnly', { hours });
  }
  return t('verification.cooldownMinutesOnly', { minutes: Math.max(1, minutes) });
}

/**
 * Memetakan kode error API verifikasi ke pesan ramah pengguna.
 */
export function verificationErrorMessage(err: unknown, t: TranslateFn): string {
  const code = (err as { code?: string } | null)?.code;
  switch (code) {
    case 'insufficient_stars':
      return t('verification.errInsufficientStars');
    case 'stars_debt':
      return t('verification.errStarsDebt');
    case 'registration_closed':
      return t('verification.errRegistrationClosed');
    case 'not_eligible':
      return t('verification.errNotEligible');
    case 'cooldown_active':
      return t('verification.errCooldownActive');
    case 'account_suspended':
      return t('verification.errAccountSuspended');
    case 'already_verified':
      return t('verification.errAlreadyVerified');
    case 'application_already_pending':
      return t('verification.errAlreadyPending');
    case 'invalid_reference_link':
      return t('verification.errInvalidLink');
    case 'note_too_long':
      return t('verification.errNoteTooLong');
    case 'renewal_not_allowed':
      return t('verification.errRenewalNotAllowed');
    default: {
      const detail = (err as { detail?: string; message?: string; error?: string } | null);
      return detail?.detail || detail?.error || detail?.message || t('verification.errGeneric');
    }
  }
}
