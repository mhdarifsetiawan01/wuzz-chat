import type { ResolvedScheme } from './themeMode';
import { getBubblePalette, type BubblePalette } from './bubblePalette';

/**
 * ID preset gelembung chat.
 * Saat ini seluruh pengguna memakai `'default'` (WuzzChat Brand Free).
 * Arsitektur ini siap menambahkan preset eksklusif User PRO di masa depan
 * (mis. `'pro_aurora'`, `'pro_midnight'`, `'pro_sunset'`) tanpa refactor `MessageBubble.tsx`.
 */
export type BubblePresetId = 'default';
export type BubblePresetTier = 'free' | 'pro';

export interface BubblePreset {
  readonly id: BubblePresetId;
  readonly tier: BubblePresetTier;
  readonly selfGradient: readonly [string, string];
  readonly selfSolidFallback: string;
  readonly selfText: string;
  readonly selfTextSecondary: string;
  readonly selfQuoteBg: string;
  readonly selfQuoteAccent: string;
  readonly otherBg: string;
  readonly otherBorder: string;
  readonly reactionPillBg: string;
  readonly reactionPillBorder: string;
  readonly reactionPillActiveBg: string;
  readonly reactionPillActiveBorder: string;
  readonly palette: BubblePalette;
}

const DEFAULT_LIGHT_PRESET: BubblePreset = {
  id: 'default',
  tier: 'free',
  selfGradient: ['#1d86f2', '#1263da'],
  selfSolidFallback: '#126ee3',
  selfText: '#ffffff',
  selfTextSecondary: '#f0f9ff',
  selfQuoteBg: 'rgba(255, 255, 255, 0.20)',
  selfQuoteAccent: '#ffffff',
  otherBg: '#ffffff',
  otherBorder: 'rgba(148, 163, 184, 0.22)',
  reactionPillBg: '#ffffff',
  reactionPillBorder: '#e2e8f0',
  reactionPillActiveBg: '#eff6ff',
  reactionPillActiveBorder: '#30afff',
  palette: getBubblePalette('light'),
} as const;

const DEFAULT_DARK_PRESET: BubblePreset = {
  id: 'default',
  tier: 'free',
  selfGradient: ['#1778e5', '#1057c4'],
  selfSolidFallback: '#126ee3',
  selfText: '#ffffff',
  selfTextSecondary: '#f0f9ff',
  selfQuoteBg: 'rgba(255, 255, 255, 0.20)',
  selfQuoteAccent: '#ffffff',
  otherBg: '#1b2740',
  otherBorder: '#263552',
  reactionPillBg: '#162033',
  reactionPillBorder: '#2a3954',
  reactionPillActiveBg: 'rgba(48, 175, 255, 0.20)',
  reactionPillActiveBorder: '#30afff',
  palette: getBubblePalette('dark'),
} as const;

/**
 * Mengembalikan konfigurasi tampilan gelembung chat sesuai skema tema dan ID preset.
 * ID yang tidak dikenal / kosong selalu fallback aman ke `'default'`.
 */
export function resolveBubblePreset(
  scheme: ResolvedScheme,
  _presetId?: string | null
): BubblePreset {
  return scheme === 'dark' ? DEFAULT_DARK_PRESET : DEFAULT_LIGHT_PRESET;
}
