import { lightColors as colors } from './colors';
import { darkColors } from './darkColors';
import type { ResolvedScheme } from './themeMode';

/**
 * Palet bubble chat. Kanvas chat terang (`bgBase`), jadi bubble lawan putih bertepi tipis (pola WhatsApp mode terang)
 * dan bubble Anda biru yang cukup dalam agar teks putih lolos WCAG AA. Sebelumnya bubble lawan slate gelap `#334155`
 * (blok pekat di kanvas terang, kontras 9,6:1) dan bubble Anda `#30AFFF` dengan teks putih (2,4:1), keduanya dikeluhkan
 * "menyakitkan mata".
 *
 * Semua warna teks/ikon wajib >= 4.5:1 terhadap latar bubble-nya; dijaga `scripts/test/bubble-palette-contrast.test.js`.
 * Latar bubble dan teks harus hex opak supaya kontras terukur. Overlay kartu (rgba) hanya untuk lapisan di atas bubble.
 */
interface BubbleSide {
  background: string;
  text: string;
  textSecondary: string;
  link: string;
  accent: string;
  quoteBox: string;
  card: string;
  cardBorder: string;
  border: string;
}

export interface BubblePalette {
  self: BubbleSide;
  other: BubbleSide;
  highlight: { self: string; other: string; border: string };
  senderNames: readonly string[];
}

const lightBubblePalette: BubblePalette = {
  self: {
    background: '#126ee3',
    text: '#ffffff',
    textSecondary: '#f0f9ff', // jam, "diedit", diteruskan, ikon (>= 4.51:1 terhadap #126ee3)
    link: '#ffffff',
    accent: '#ffffff', // bar aksen kutipan, nama pengirim kutipan
    quoteBox: 'rgba(255, 255, 255, 0.20)',
    card: 'rgba(255, 255, 255, 0.16)',
    cardBorder: 'rgba(255, 255, 255, 0.30)',
    border: '#126ee3',
  },
  other: {
    background: colors.bgCardSolid,
    text: colors.textPrimary,
    textSecondary: '#475569',
    link: '#0369a1',
    accent: '#0369a1',
    quoteBox: '#f1f5f9',
    card: colors.bgBase,
    cardBorder: colors.borderDefault,
    border: colors.borderDefault,
  },
  // Bubble yang sedang disorot (hasil pencarian / lompat ke kutipan): tint terang, bukan navy pekat.
  highlight: {
    self: '#0c54b8', // teks putih tetap terbaca
    other: '#dbeafe', // teks gelap tetap terbaca
    border: colors.accentPrimary,
  },
  // Nama pengirim di grup, dipilih per nama. Varian gelap karena bubble lawan kini putih (>= 4.5:1 di atas putih).
  senderNames: ['#0369a1', '#0f766e', '#4338ca', '#a16207', '#be185d', '#6d28d9', '#15803d'],
} as const;

/**
 * Varian gelap. Bubble Anda tetap biru dalam (teks putih), bubble lawan slate gelap dengan teks terang.
 * Semua teks >= 4.5:1 terhadap latar bubble-nya; dijaga `scripts/test/bubble-palette-contrast.test.js`.
 */
const darkBubblePalette: BubblePalette = {
  self: {
    background: '#126ee3',
    text: '#ffffff',
    textSecondary: '#f0f9ff',
    link: '#ffffff',
    accent: '#ffffff',
    quoteBox: 'rgba(255, 255, 255, 0.20)',
    card: 'rgba(255, 255, 255, 0.16)',
    cardBorder: 'rgba(255, 255, 255, 0.30)',
    border: '#126ee3',
  },
  other: {
    background: '#1b2740',
    text: darkColors.textPrimary,
    textSecondary: '#a3b1c6',
    link: '#7cc7ff',
    accent: '#7cc7ff',
    quoteBox: '#131d31',
    card: darkColors.bgBase,
    cardBorder: darkColors.borderDefault,
    border: darkColors.borderDefault,
  },
  highlight: {
    self: '#0c54b8',
    other: '#244266',
    border: darkColors.accentPrimary,
  },
  senderNames: ['#7cc7ff', '#5eead4', '#a5b4fc', '#fcd34d', '#f9a8d4', '#c4b5fd', '#86efac'],
};

/** Palet terang statis (kompatibilitas/tes). Di komponen pakai `getBubblePalette(scheme)`. */
export const bubblePalette: BubblePalette = lightBubblePalette;
export const bubblePaletteDark: BubblePalette = darkBubblePalette;

export function getBubblePalette(scheme: ResolvedScheme): BubblePalette {
  return scheme === 'dark' ? darkBubblePalette : lightBubblePalette;
}
