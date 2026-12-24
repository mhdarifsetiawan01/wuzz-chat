import { getCurrentLanguage } from './translate';
import type { ResolvedLanguage } from './types';

const MONTHS_SHORT_ID = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
const MONTHS_SHORT_EN = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

function pad2(n: number): string {
  return n < 10 ? `0${n}` : String(n);
}

/**
 * Format tanggal + jam singkat:
 * - ID: "14 Nov 2026, 09.30"
 * - EN: "14 Nov 2026, 09:30"
 */
export function formatShortDateTime(
  iso: string | Date,
  lang: ResolvedLanguage = getCurrentLanguage()
): string {
  const d = typeof iso === 'string' ? new Date(iso) : iso;
  if (Number.isNaN(d.getTime())) return typeof iso === 'string' ? iso : '';
  const months = lang === 'en' ? MONTHS_SHORT_EN : MONTHS_SHORT_ID;
  const datePart = `${d.getDate()} ${months[d.getMonth()]} ${d.getFullYear()}`;
  const sep = lang === 'en' ? ':' : '.';
  const timePart = `${pad2(d.getHours())}${sep}${pad2(d.getMinutes())}`;
  return `${datePart}, ${timePart}`;
}

/**
 * Format tanggal kalender:
 * - ID: "23 Des 2026"
 * - EN: "23 Dec 2026"
 */
export function formatCalendarDate(
  date: Date | string,
  lang: ResolvedLanguage = getCurrentLanguage()
): string {
  const d = typeof date === 'string' ? new Date(date) : date;
  if (Number.isNaN(d.getTime())) return typeof date === 'string' ? date : '';
  const months = lang === 'en' ? MONTHS_SHORT_EN : MONTHS_SHORT_ID;
  return `${d.getDate()} ${months[d.getMonth()]} ${d.getFullYear()}`;
}

/**
 * Format angka ribuan deterministik (tanpa ketergantungan ICU locale Node/Hermes):
 * - ID: "1.000"
 * - EN: "1,000"
 */
export function formatThousandsLocalized(
  n: number,
  lang: ResolvedLanguage = getCurrentLanguage()
): string {
  if (!Number.isFinite(n)) return '0';
  const rounded = Math.trunc(n);
  const sign = rounded < 0 ? '-' : '';
  const digits = String(Math.abs(rounded));
  const sep = lang === 'en' ? ',' : '.';
  const formatted = digits.replace(/\B(?=(\d{3})+(?!\d))/g, sep);
  return `${sign}${formatted}`;
}
