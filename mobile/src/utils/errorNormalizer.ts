/**
 * WuzzChat Mobile — Centralized User-Friendly Error Normalizer
 *
 * Mencegah pesan teknis, error jaringan mentah ("Network request failed"),
 * halaman HTML proxy (502/503/504), kode status HTTP ("status 502"),
 * jargon protokol (WebSocket/SDP/WebRTC/ExoPlayer/Play Billing/OkHttp/IP),
 * atau error SQL/Go ("pq:", "sql:") tampil langsung ke pengguna.
 */

import { tStatic } from '../i18n/translate';
import { MAINTENANCE_MODE } from '../services/maintenanceStore';

export type NormalizedErrorKind =
  | 'offline'
  | 'timeout'
  | 'cancelled'
  | 'rate_limit'
  | 'server'
  | 'auth'
  | 'forbidden'
  | 'not_found'
  | 'maintenance'
  | 'validation'
  | 'unknown';

export interface NormalizedError {
  kind: NormalizedErrorKind;
  message: string;
}

export const REQUEST_ABORTED_CODE = 'REQUEST_ABORTED';

const HTML_OR_XML_RE = /(<!doctype|<html|<head|<body|<\/[a-z]+>)/i;
const JS_NETWORK_OR_RUNTIME_RE =
  /(network request failed|failed to fetch|load failed|networkerror|typeerror|syntaxerror|referenceerror|rangeerror|aborterror|timeouterror|signal timed out|json parse|unexpected token|cannot read propert|undefined is not|null is not)/i;
// Linear regex (tanpa adjacent \s* quantifiers) untuk memblokir kebocoran status HTTP mentah
const HTTP_STATUS_LEAK_RE =
  /(\bstatus\s+(?:code\s*)?[:=]?\s*(0|[45]\d\d)\b|\bstatus[:=](0|[45]\d\d)\b|\bhttp\s*[45]\d\d\b|unexpected status|bad gateway|gateway timeout|service unavailable|internal server error|server merespons dengan status)/i;
const NATIVE_SDK_OR_DB_LEAK_RE =
  /(java\.|javax\.|com\.android\.|androidx\.|io\.livekit\.|kotlin\.|okhttp|sslhandshakeexception|sslexception|sockettimeoutexception|connectexception|unknownhostexception|eofexception|protocolexception|unable to resolve host|failed to connect to|econnrefused|etimedout|enotfound|econnreset|connection refused|connection reset|broken pipe|network is unreachable|no route to host|software caused connection abort|\bwebsocket\b|\brtcpeer|\bsdp\b|\bwebrtc\b|could not establish|signal connection|could not connect to room|ice connection failed|engine error|exoplayer|datasourceexception|source error|billing is unavailable|billing client|play store service|error response code|e_service_error|service_unavailable|e_unknown|e_network_error|prepare failed|start failed|pq:|pgx:|sql:|sqlite|database is locked|no such table|constraint failed|dial tcp|panic:|runtime error:|context deadline exceeded|err_(internet_disconnected|name_not_resolved|connection_|timed_out|ssl_|network_changed|address_unreachable)|x-amz-signature|r2\.cloudflarestorage|supabase\.co|bearer\s+eyj|\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b|\bat\s+\S+\s*\([^)]+:\d+:\d+\))/i;
const UPPER_SNAKE_CODE_RE = /^[A-Z][A-Z0-9_]{2,}$/;
const RAW_HTTP_PHRASE_RE =
  /^(unauthorized|forbidden|not found|method not allowed|bad request|request error|request timeout|internal error|device busy|aborted|cancelled|canceled|timeout)$/i;

// Hanya cocokkan frasa kegagalan jaringan eksplisit (hindari false positive pada "Pengguna sedang offline")
const NETWORK_MESSAGE_RE =
  /(network request failed|failed to fetch|load failed|networkerror|unable to resolve host|failed to connect to|econnrefused|enotfound|econnreset|connection refused|connection reset|broken pipe|network is unreachable|no route to host|err_(internet_disconnected|name_not_resolved|connection_|network_changed)|software caused connection abort|internet connection appears to be offline|could not connect to the server|hostname could not be found|no internet connection)/i;
// Hanya cocokkan frasa timeout teknis eksplisit (hindari false positive pada pesan bisnis seperti "Sesi verifikasi timeout")
const TIMEOUT_MESSAGE_RE =
  /(^(request\s+)?timeout$|timed out|aborterror|timeouterror|etimedout|sockettimeoutexception|context deadline exceeded|deadline exceeded|i\/o timeout|gateway timeout|err_timed_out)/i;

/**
 * Mengembalikan true jika teks mengandung jargon teknis, kode internal, HTML,
 * status HTTP mentah, IP/signed URL, atau error native/SDK yang tidak boleh dilihat user.
 */
export function isTechnicalErrorText(text: string): boolean {
  const trimmed = text.trim();
  if (!trimmed) return true;
  if (trimmed.length > 280) return true;
  if (HTML_OR_XML_RE.test(trimmed)) return true;
  if (JS_NETWORK_OR_RUNTIME_RE.test(trimmed)) return true;
  if (HTTP_STATUS_LEAK_RE.test(trimmed)) return true;
  if (NATIVE_SDK_OR_DB_LEAK_RE.test(trimmed)) return true;
  if (UPPER_SNAKE_CODE_RE.test(trimmed)) return true;
  if (RAW_HTTP_PHRASE_RE.test(trimmed)) return true;
  return false;
}

/**
 * Menyanitasi string pesan dari server/error. Mengembalikan null bila kosong
 * atau terdeteksi sebagai teks teknis.
 */
export function sanitizeUserMessage(raw: unknown): string | null {
  if (typeof raw !== 'string') return null;
  const cleaned = raw.replace(/\s+/g, ' ').trim();
  if (!cleaned) return null;
  if (isTechnicalErrorText(cleaned)) return null;
  return cleaned;
}

/**
 * True jika error merupakan pembatalan request oleh layar/caller (mis. unmount).
 */
export function isAbortedByCaller(err: unknown): boolean {
  if (!err || typeof err !== 'object') return false;
  const e = err as { code?: unknown };
  return e.code === REQUEST_ABORTED_CODE;
}

/**
 * True jika error disebabkan jaringan offline, timeout, atau server 5xx.
 * Secara eksplisit mengembalikan false untuk 4xx non-408 agar pesan validasi 4xx tidak salah diklasifikasi.
 */
export function isNetworkOrServerError(err: unknown): boolean {
  if (!err || typeof err !== 'object') return false;
  const e = err as { status?: unknown; code?: unknown; name?: unknown; detail?: unknown; message?: unknown };
  if (e.code === REQUEST_ABORTED_CODE) return false;
  if (typeof e.status === 'number') {
    if (e.status === 0 || e.status === 408 || e.status >= 500) return true;
    if (e.status >= 400 && e.status < 500) return false;
  }
  if (e.name === 'AbortError' || e.name === 'TimeoutError') return true;
  const rawMsg = [e.detail, e.message].find((v) => typeof v === 'string' && v.trim().length > 0) as string | undefined;
  if (rawMsg && (NETWORK_MESSAGE_RE.test(rawMsg) || TIMEOUT_MESSAGE_RE.test(rawMsg))) return true;
  return false;
}

/**
 * Memetakan status HTTP + payload JSON mentah menjadi pesan aman untuk pengguna.
 */
export function mapHttpResponseError(
  status: number,
  data?: { detail?: unknown; message?: unknown; error?: unknown; code?: unknown } | null,
  fallback?: string
): string {
  if (data?.code === MAINTENANCE_MODE) {
    return tStatic('global.maintenance.body');
  }
  if (status === 408) return tStatic('common.error.timeout');
  if (status >= 500) return tStatic('common.error.server');

  // Prioritaskan pesan ramah manusia (detail/message dulu, baru error jika bukan kode UPPER_SNAKE_CASE).
  // Berlaku juga untuk HTTP 429 agar pesan kuota/cooldown spesifik dari backend tetap tampil ke user.
  const candidate =
    sanitizeUserMessage(data?.detail) ||
    sanitizeUserMessage(data?.message) ||
    sanitizeUserMessage(data?.error);

  if (candidate) return candidate;

  if (status === 429) return tStatic('common.error.rateLimited');
  if (status === 401) return tStatic('common.error.unauthorized');
  if (status === 403) return tStatic('common.error.forbidden');
  if (status === 404) return tStatic('common.error.notFound');

  return fallback || tStatic('common.error.unknown');
}

/**
 * Mengubah sembarang error (ApiError, Error, string, native SDK error)
 * menjadi objek NormalizedError yang 100% aman ditampilkan di UI.
 */
export function normalizeError(err: unknown, fallback?: string): NormalizedError {
  const defaultFallback = fallback || tStatic('common.error.unknown');

  if (!err) {
    return { kind: 'unknown', message: defaultFallback };
  }

  if (typeof err === 'string') {
    if (NETWORK_MESSAGE_RE.test(err)) {
      return { kind: 'offline', message: tStatic('common.error.offline') };
    }
    if (TIMEOUT_MESSAGE_RE.test(err)) {
      return { kind: 'timeout', message: tStatic('common.error.timeout') };
    }
    const safe = sanitizeUserMessage(err);
    return { kind: safe ? 'validation' : 'unknown', message: safe || defaultFallback };
  }

  if (typeof err === 'object') {
    const e = err as {
      status?: unknown;
      code?: unknown;
      name?: unknown;
      detail?: unknown;
      message?: unknown;
      error?: unknown;
    };

    if (e.code === MAINTENANCE_MODE) {
      return { kind: 'maintenance', message: tStatic('global.maintenance.body') };
    }

    if (e.code === REQUEST_ABORTED_CODE) {
      return { kind: 'cancelled', message: tStatic('common.error.cancelled') };
    }

    const status = typeof e.status === 'number' ? e.status : undefined;

    if (status === 0) {
      return { kind: 'offline', message: tStatic('common.error.offline') };
    }
    if (status === 408 || e.name === 'AbortError' || e.name === 'TimeoutError') {
      return { kind: 'timeout', message: tStatic('common.error.timeout') };
    }
    if (status !== undefined && status >= 500) {
      return { kind: 'server', message: tStatic('common.error.server') };
    }

    const rawText = [e.detail, e.message, e.error].find((v) => typeof v === 'string' && v.trim().length > 0) as
      | string
      | undefined;

    if (status === undefined && rawText) {
      if (NETWORK_MESSAGE_RE.test(rawText)) {
        return { kind: 'offline', message: tStatic('common.error.offline') };
      }
      if (TIMEOUT_MESSAGE_RE.test(rawText)) {
        return { kind: 'timeout', message: tStatic('common.error.timeout') };
      }
    }

    const safeDetail =
      sanitizeUserMessage(e.detail) ||
      sanitizeUserMessage(e.message) ||
      sanitizeUserMessage(e.error);

    if (safeDetail) {
      const kind: NormalizedErrorKind =
        status === 429
          ? 'rate_limit'
          : status === 401
            ? 'auth'
            : status === 403
              ? 'forbidden'
              : status === 404
                ? 'not_found'
                : 'validation';
      return { kind, message: safeDetail };
    }

    if (status === 429) return { kind: 'rate_limit', message: tStatic('common.error.rateLimited') };
    if (status === 401) return { kind: 'auth', message: tStatic('common.error.unauthorized') };
    if (status === 403) return { kind: 'forbidden', message: tStatic('common.error.forbidden') };
    if (status === 404) return { kind: 'not_found', message: tStatic('common.error.notFound') };
  }

  return { kind: 'unknown', message: defaultFallback };
}

/**
 * Shortcut utama untuk UI (API & error domain): selalu mengembalikan string pesan ramah pengguna.
 */
export function getUserErrorMessage(err: unknown, fallback?: string): string {
  return normalizeError(err, fallback).message;
}

/**
 * Strict allowlist untuk jalur SDK native (LiveKit, R2 PUT, Play Billing, expo-audio, WebRTC)
 * yang TIDAK pernah menghasilkan pesan validasi berbahasa Indonesia dari backend:
 * hanya memetakan offline/timeout/cancelled, dan untuk semua error lainnya selalu memakai fallback ramah.
 */
export function getNativeSdkErrorMessage(err: unknown, fallback: string): string {
  const normalized = normalizeError(err, fallback);
  if (
    normalized.kind === 'offline' ||
    normalized.kind === 'timeout' ||
    normalized.kind === 'cancelled' ||
    normalized.kind === 'maintenance'
  ) {
    return normalized.message;
  }
  return fallback;
}
