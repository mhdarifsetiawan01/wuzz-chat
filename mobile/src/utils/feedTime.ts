/**
 * Waktu relatif untuk postingan feed dan komentar ("5 mnt lalu", "3 jam lalu", "4 hari lalu");
 * setelah 7 hari beralih ke tanggal absolut. Kata penuh (bukan "m/j/h") agar tidak ambigu:
 * "4h" terbaca sebagai 4 jam padahal 4 hari. Gaya sama dengan DeviceLimitModal.
 */
export function formatPostTime(
  dateString: string,
  nowMs: number = Date.now(),
  lang: 'id' | 'en' = 'id'
): string {
  const ts = new Date(dateString).getTime();
  if (Number.isNaN(ts)) return '';
  const diff = Math.max(0, (nowMs - ts) / 1000);
  const isEn = lang === 'en';
  if (diff < 60) return isEn ? 'Just now' : 'Baru saja';
  if (diff < 3600) {
    const mins = Math.floor(diff / 60);
    return isEn ? `${mins}m ago` : `${mins} mnt lalu`;
  }
  if (diff < 86400) {
    const hrs = Math.floor(diff / 3600);
    return isEn ? `${hrs}h ago` : `${hrs} jam lalu`;
  }
  if (diff < 7 * 86400) {
    const days = Math.floor(diff / 86400);
    return isEn ? `${days}d ago` : `${days} hari lalu`;
  }
  return new Date(ts).toLocaleDateString(isEn ? 'en-US' : 'id-ID', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  });
}
