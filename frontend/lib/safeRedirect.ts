/**
 * Validates that a redirect target stays strictly on the current origin as a relative path.
 * Prevents open redirects via external schemes (https://...), protocol-relative (//...), or backslashes (/\...).
 */
export function getSafeRedirect(raw: string | null | undefined, fallback = ''): string {
  if (!raw || typeof raw !== 'string') return fallback
  const trimmed = raw.trim()
  if (!trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
    return fallback
  }
  const baseOrigin = typeof window !== 'undefined' ? window.location.origin : 'https://localhost'
  try {
    const parsed = new URL(trimmed, baseOrigin)
    if (parsed.origin !== baseOrigin) return fallback
    return `${parsed.pathname}${parsed.search}${parsed.hash}`
  } catch {
    return fallback
  }
}
