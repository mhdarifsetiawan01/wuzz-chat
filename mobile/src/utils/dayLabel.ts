/**
 * Label hari untuk pemisah tanggal di linimasa chat ("Hari ini", "Kemarin", nama hari, tanggal).
 * Semua perbandingan memakai zona waktu lokal perangkat, sama seperti jam yang tampil di bubble.
 */

const MONTHS_ID = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
const MONTHS_EN = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const WEEKDAYS_ID = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];
const WEEKDAYS_EN = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const DAY_MS = 24 * 60 * 60 * 1000;

function toDate(ts?: string | number | Date | null): Date | null {
  if (ts === undefined || ts === null || ts === '') return null;
  const d = ts instanceof Date ? ts : new Date(ts);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** Kunci hari lokal; dua waktu di hari yang sama menghasilkan kunci sama. Null bila tanggal tidak valid. */
export function dayKey(ts?: string | number | Date | null): string | null {
  const d = toDate(ts);
  return d ? `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}` : null;
}

/** Waktu pesan terakhir di daftar obrolan: jam bila hari ini, selain itu label hari (Kemarin/nama hari/tanggal). */
export function formatChatListTime(
  ts?: string | number | Date | null,
  now: Date = new Date(),
  lang: 'id' | 'en' = 'id'
): string {
  const d = toDate(ts);
  if (!d) return '';
  if (dayKey(d) === dayKey(now)) {
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }
  return formatDayLabel(d, now, lang);
}

export function formatDayLabel(
  ts: string | number | Date,
  now: Date = new Date(),
  lang: 'id' | 'en' = 'id'
): string {
  const d = toDate(ts);
  if (!d) return '';
  const startOf = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  // Math.round menyerap selisih 23/25 jam pada pergantian jam musim panas
  const diffDays = Math.round((startOf(now) - startOf(d)) / DAY_MS);

  const isEn = lang === 'en';
  if (diffDays === 0) return isEn ? 'Today' : 'Hari ini';
  if (diffDays === 1) return isEn ? 'Yesterday' : 'Kemarin';
  if (diffDays > 1 && diffDays < 7) return (isEn ? WEEKDAYS_EN : WEEKDAYS_ID)[d.getDay()];
  const months = isEn ? MONTHS_EN : MONTHS_ID;
  const base = `${d.getDate()} ${months[d.getMonth()]}`;
  return d.getFullYear() === now.getFullYear() ? base : `${base} ${d.getFullYear()}`;
}
