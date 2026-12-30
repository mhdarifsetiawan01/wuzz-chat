/**
 * Helper murni untuk siklus hidup kepemilikan grup (pending_deletion, validasi konfirmasi nama,
 * dan pemetaan pesan galat Star/Live).
 */

export function isGroupPendingDeletion(status?: string | null): boolean {
  return status === 'pending_deletion';
}

export function doesConfirmTitleMatch(input: string, groupTitle: string): boolean {
  const a = input.trim().toLowerCase();
  const b = groupTitle.trim().toLowerCase();
  return b.length > 0 && a === b;
}

export function formatOwnershipDate(iso: string | null | undefined, locale: 'id' | 'en' = 'id'): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  try {
    return d.toLocaleString(locale === 'en' ? 'en-US' : 'id-ID', {
      day: 'numeric',
      month: 'short',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    });
  } catch {
    return d.toISOString().slice(0, 16).replace('T', ' ');
  }
}

export function extractOwnershipErrorCode(err: any): {
  code: string;
  earliestClearAt?: string;
  message: string;
} {
  const code = String(err?.code || err?.data?.code || '').trim();
  const earliestClearAt =
    typeof err?.data?.earliest_clear_at === 'string'
      ? err.data.earliest_clear_at
      : typeof err?.earliest_clear_at === 'string'
      ? err.earliest_clear_at
      : undefined;
  const message = String(err?.detail || err?.message || '').trim();
  return { code, earliestClearAt, message };
}
