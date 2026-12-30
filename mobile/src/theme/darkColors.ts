/**
 * WuzzChat Mobile Theme - Palet gelap.
 * Kunci wajib identik dengan `lightColors` (dijaga tipe `ColorTokens` dan `scripts/test/theme-palettes.test.js`).
 * Latar memakai slate biru-kehitaman, bukan hitam murni, supaya kontras dengan teks tidak menyilaukan di layar OLED.
 */

import type { ColorTokens } from './colors';

export const darkColors: ColorTokens = {
  // Background & Surface
  bgBase: '#0b1220',
  bgSurface: '#111a2b',
  bgSurfaceHover: '#18243a',
  bgElevated: '#162033',
  bgOverlay: 'rgba(0, 0, 0, 0.6)',
  bgCard: '#111a2b',
  bgCardSolid: '#111a2b',
  bgInput: '#18243a',
  bgInputFocused: '#1f2d47',

  // Border & Dividers
  borderSubtle: '#1a2538',
  borderDefault: '#243049',
  borderStrong: '#35445f',
  borderFocus: '#30AFFF',

  // Text Hierarchy
  textPrimary: '#e8eef7',
  textSecondary: '#9aa8bd',
  textMuted: '#74829a',
  textInverse: '#0b1220',
  textOnAccent: '#ffffff',

  // Accent & Tints
  accentPrimary: '#30AFFF',
  accentHover: '#5bc0ff',
  tintAccent10: 'rgba(48, 175, 255, 0.12)',
  tintAccent20: 'rgba(48, 175, 255, 0.22)',
  tintAccent30: 'rgba(48, 175, 255, 0.32)',
  tintError10: 'rgba(248, 113, 113, 0.14)',
  tintError20: 'rgba(248, 113, 113, 0.24)',
  tintSuccess10: 'rgba(52, 211, 153, 0.14)',
  tintWarning10: 'rgba(251, 191, 36, 0.14)',
  tintPurple10: 'rgba(192, 132, 252, 0.16)',

  // Isian dengan teks putih: lebih dalam dari warna aksen/status supaya kontras >= 4.5:1.
  accentFill: '#1479cc',
  dangerFill: '#dc2626',
  successFill: '#047857',
  warningFill: '#b45309',

  // Status & Semantic
  colorOnline: '#34d399',
  colorError: '#f87171',
  colorErrorText: '#f87171',
  colorWarning: '#fbbf24',
  colorSuccess: '#34d399',
  colorDanger: '#f87171',
  colorVerified: '#30AFFF',
  colorCyanNeon: '#38bdf8',
  colorPurple: '#c084fc',
  colorInfoText: '#7cc7ff',
  colorWarningText: '#fbbf24',

  // Compatibility & Key Accents
  monoAmber: '#fbbf24',
  monoAmberDark: '#f59e0b',
  monoIceCyan: '#38bdf8',
  monoSteelBlue: '#243049',

  // Unread badge on avatar
  unreadBadgeBg: '#1479cc',
  unreadBadgeText: '#ffffff',
  mutedUnreadBadgeBg: '#334155',
  mutedUnreadBadgeText: '#e2e8f0',
  mentionBadgeBg: '#0369a1',
  mentionBadgeText: '#ffffff',
  mentionSelfPillBg: '#451a03',
  mentionSelfPillText: '#fcd34d',
  mentionSelfBubbleBg: '#292114',
  mentionSelfBubbleBorder: '#d97706',
  mentionAllPillBg: '#172554',
  mentionAllPillText: '#93c5fd',
  mentionAllBubbleBg: '#132338',
  mentionAllBubbleBorder: '#38bdf8',

  // Tinted Glass & Soft Depth (DESIGN.md Bagian 10)
  glassSurface: 'rgba(17, 26, 43, 0.84)',
  glassSurfaceStrong: 'rgba(22, 32, 51, 0.92)',
  glassBorder: 'rgba(255, 255, 255, 0.09)',
  glassPillBg: 'rgba(24, 36, 58, 0.88)',
  glassOverlayBtnBg: 'rgba(15, 23, 42, 0.64)',
  glassOverlayBtnBorder: 'rgba(255, 255, 255, 0.20)',
  heroGlassBtnBg: 'rgba(255, 255, 255, 0.16)',
  heroGlassBtnBorder: 'rgba(255, 255, 255, 0.26)',
  chatCanvasBg: '#09101d',
  cardBorderSoft: 'rgba(148, 163, 184, 0.18)',
  heroMeshStart: '#0c4a6e',
  heroMeshMid: '#0a6cb8',
  heroMeshEnd: '#172554',
  bentoAmberBg: 'rgba(245, 158, 11, 0.16)',
  bentoAmberBorder: 'rgba(251, 191, 36, 0.30)',
  bentoAmberGradStart: 'rgba(245, 158, 11, 0.20)',
  bentoAmberGradEnd: 'rgba(180, 83, 9, 0.30)',
  bentoAmberAccent: '#fbbf24',
  bentoVioletBg: 'rgba(167, 139, 250, 0.16)',
  bentoVioletBorder: 'rgba(192, 132, 252, 0.30)',
  bentoVioletGradStart: 'rgba(56, 189, 248, 0.16)',
  bentoVioletGradEnd: 'rgba(124, 58, 237, 0.30)',
  bentoVioletAccent: '#c4b5fd',
  bentoAzureBg: 'rgba(48, 175, 255, 0.16)',
  bentoAzureBorder: 'rgba(56, 189, 248, 0.28)',
  bentoAzureGradStart: 'rgba(48, 175, 255, 0.18)',
  bentoAzureGradEnd: 'rgba(37, 99, 235, 0.26)',
};
