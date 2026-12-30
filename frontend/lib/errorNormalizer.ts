/**
 * WuzzChat Web — Centralized User-Friendly Error Normalizer
 * Mencegah pesan teknis browser ("Failed to fetch", "Load failed", "NetworkError"),
 * kode status HTTP ("status 502"), HTML proxy, kode internal UPPER_SNAKE_CASE,
 * atau error WebRTC/DOMException/ZXing/PushManager/Crypto/SQL tampil langsung ke pengguna.
 */

const HTML_OR_XML_RE = /(<!doctype|<html|<head|<body|<\/[a-z]+>)/i
const JS_NETWORK_OR_RUNTIME_RE =
  /(network request failed|failed to fetch|load failed|networkerror|typeerror|syntaxerror|referenceerror|rangeerror|aborterror|timeouterror|signal timed out|json parse|unexpected token|cannot read propert|undefined is not|null is not|domexception|failed to execute|formatexception|notfoundexception|operationerror|quotaexceedederror|invalidstateerror|qr code parse error|error scanning file)/i
// Linear regex (tanpa adjacent \s* quantifiers)
const HTTP_STATUS_LEAK_RE =
  /(\bstatus\s+(?:code\s*)?[:=]?\s*(0|[45]\d\d)\b|\bstatus[:=](0|[45]\d\d)\b|\bhttp\s*[45]\d\d\b|unexpected status|bad gateway|gateway timeout|service unavailable|internal server error|request gagal dengan status|permintaan gagal \(\d{3}\))/i
const TECHNICAL_LEAK_RE =
  /(econnrefused|etimedout|enotfound|econnreset|connection refused|connection reset|broken pipe|dial tcp|i\/o timeout|no such host|tls:|x509:|json: cannot unmarshal|invalid character|\bwebsocket\b|\brtcpeer|\bsdp\b|\bwebrtc\b|pq:|pgx:|sql:|sqlite|database is locked|constraint failed|context deadline exceeded|err_internet_disconnected|x-amz-signature|r2\.cloudflarestorage|supabase\.co|notfounderror|notreadableerror|overconstrainederror|device busy|registration failed)/i
const UPPER_SNAKE_CODE_RE = /^[A-Z][A-Z0-9_]{2,}$/
const RAW_HTTP_PHRASE_RE =
  /^(unauthorized|forbidden|not found|method not allowed|bad request|request error|request timeout|internal error|device busy|aborted|cancelled|canceled|timeout|messageid required)$/i

// Hanya cocokkan frasa kegagalan jaringan eksplisit (hindari false positive pada "Pengguna sedang offline")
const NETWORK_MSG_RE =
  /(failed to fetch|load failed|networkerror|network request failed|econnrefused|enotfound|econnreset|connection refused|connection reset|broken pipe|no such host|err_internet_disconnected|internet connection appears to be offline|you are offline|^offline$)/i
// Hanya cocokkan frasa timeout teknis eksplisit (hindari false positive pada "Sesi transfer timeout")
const TIMEOUT_MSG_RE =
  /(^(request\s+)?timeout$|timed out|aborterror|timeouterror|etimedout|context deadline exceeded|deadline exceeded|i\/o timeout|gateway timeout)/i

export const WEB_ERROR_OFFLINE = 'Tidak ada koneksi internet. Periksa jaringan Anda lalu coba lagi.'
export const WEB_ERROR_TIMEOUT = 'Koneksi ke server terlalu lambat. Periksa jaringan Anda lalu coba lagi.'
export const WEB_ERROR_SERVER = 'Layanan sedang mengalami gangguan sementara. Silakan coba lagi beberapa saat lagi.'
export const WEB_ERROR_RATE_LIMIT = 'Terlalu banyak permintaan. Tunggu sebentar lalu coba lagi.'
export const WEB_ERROR_UNAUTHORIZED = 'Sesi Anda telah berakhir. Silakan masuk kembali.'
export const WEB_ERROR_FORBIDDEN = 'Anda tidak memiliki izin untuk melakukan tindakan ini.'
export const WEB_ERROR_NOT_FOUND = 'Data yang diminta tidak ditemukan.'
export const WEB_ERROR_UNKNOWN = 'Terjadi kesalahan. Silakan coba lagi.'

export function isTechnicalErrorText(text: string): boolean {
  const trimmed = text.trim()
  if (!trimmed) return true
  if (trimmed.length > 280) return true
  if (HTML_OR_XML_RE.test(trimmed)) return true
  if (JS_NETWORK_OR_RUNTIME_RE.test(trimmed)) return true
  if (HTTP_STATUS_LEAK_RE.test(trimmed)) return true
  if (TECHNICAL_LEAK_RE.test(trimmed)) return true
  if (UPPER_SNAKE_CODE_RE.test(trimmed)) return true
  if (RAW_HTTP_PHRASE_RE.test(trimmed)) return true
  return false
}

export function sanitizeWebErrorMessage(raw: unknown): string | null {
  if (typeof raw !== 'string') return null
  const cleaned = raw.replace(/\s+/g, ' ').trim()
  if (!cleaned) return null
  if (isTechnicalErrorText(cleaned)) return null
  return cleaned
}

export function mapHttpErrorMessage(
  status: number,
  body?: { detail?: unknown; message?: unknown; error?: unknown } | null,
  fallback?: string
): string {
  if (status === 408) return WEB_ERROR_TIMEOUT
  if (status >= 500) return WEB_ERROR_SERVER

  // Prioritaskan pesan ramah (termasuk pada HTTP 429 agar kuota/cooldown spesifik backend tetap tampil)
  const candidate =
    sanitizeWebErrorMessage(body?.detail) ||
    sanitizeWebErrorMessage(body?.message) ||
    sanitizeWebErrorMessage(body?.error)

  if (candidate) return candidate

  if (status === 429) return WEB_ERROR_RATE_LIMIT
  if (status === 401) return WEB_ERROR_UNAUTHORIZED
  if (status === 403) return WEB_ERROR_FORBIDDEN
  if (status === 404) return WEB_ERROR_NOT_FOUND
  return fallback || WEB_ERROR_UNKNOWN
}

export function getWebErrorMessage(err: unknown, fallback = WEB_ERROR_UNKNOWN): string {
  if (!err) return fallback

  if (typeof err === 'string') {
    if (NETWORK_MSG_RE.test(err)) return WEB_ERROR_OFFLINE
    if (TIMEOUT_MSG_RE.test(err)) return WEB_ERROR_TIMEOUT
    return sanitizeWebErrorMessage(err) || fallback
  }

  if (typeof err === 'object') {
    const e = err as { status?: unknown; name?: unknown; detail?: unknown; message?: unknown; error?: unknown }
    const status = typeof e.status === 'number' ? e.status : undefined

    if (status === 0) return WEB_ERROR_OFFLINE
    if (status === 408 || e.name === 'AbortError' || e.name === 'TimeoutError') return WEB_ERROR_TIMEOUT
    if (status !== undefined && status >= 500) return WEB_ERROR_SERVER

    const raw = [e.detail, e.message, e.error].find((v) => typeof v === 'string' && v.trim().length > 0) as
      | string
      | undefined

    if (status === undefined && raw) {
      if (NETWORK_MSG_RE.test(raw)) return WEB_ERROR_OFFLINE
      if (TIMEOUT_MSG_RE.test(raw)) return WEB_ERROR_TIMEOUT
    }

    const safe =
      sanitizeWebErrorMessage(e.detail) ||
      sanitizeWebErrorMessage(e.message) ||
      sanitizeWebErrorMessage(e.error)
    if (safe) return safe

    if (status === 429) return WEB_ERROR_RATE_LIMIT
    if (status === 401) return WEB_ERROR_UNAUTHORIZED
    if (status === 403) return WEB_ERROR_FORBIDDEN
    if (status === 404) return WEB_ERROR_NOT_FOUND
  }

  return fallback
}
