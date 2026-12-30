/**
 * WuzzChat Mobile Theme - Colors
 * Single Source of Truth: frontend/DESIGN.md & app/globals.css
 */

export const lightColors = {
  // Background & Surface (Cool Daylight — adem, tidak silau, kartu putih pop tegas)
  bgBase: '#eaeff6',          // Cool Ice-Slate canvas (1.15x vs white cards)
  bgSurface: '#ffffff',       // Pure clean white cards & list rows
  bgSurfaceHover: '#e6edf5',  // Pressed row state
  bgElevated: '#ffffff',      // Header, modals, floating tab bar
  bgOverlay: 'rgba(15, 23, 42, 0.45)',
  bgCard: '#ffffff',          // Pure white card surfaces
  bgCardSolid: '#ffffff',
  bgInput: '#e4ebf3',         // Soft pill input background
  bgInputFocused: '#dce5f0',

  // Border & Dividers
  borderSubtle: '#f1f5f9',    // Ultra-subtle hairline dividers
  borderDefault: '#e2e8f0',   // Clean separator line
  borderStrong: '#cbd5e1',
  borderFocus: '#30AFFF',

  // Text Hierarchy
  textPrimary: '#0f172a',     // Deep Slate Black (crisp typography)
  textSecondary: '#64748b',   // Muted Slate (message snippet, timestamps)
  textMuted: '#94a3b8',       // Section labels, placeholders
  textInverse: '#ffffff',
  textOnAccent: '#ffffff',

  // Accent & Tints (Wuzz Soft Azure / Cobalt - #30AFFF)
  accentPrimary: '#30AFFF',   // Vibrant Identity Blue (#30AFFF)
  accentHover: '#169de8',
  tintAccent10: 'rgba(48, 175, 255, 0.08)',
  tintAccent20: 'rgba(48, 175, 255, 0.16)',
  tintAccent30: 'rgba(48, 175, 255, 0.24)',
  tintError10: 'rgba(239, 68, 68, 0.08)',
  tintError20: 'rgba(239, 68, 68, 0.16)',
  tintSuccess10: 'rgba(16, 185, 129, 0.08)',
  tintWarning10: 'rgba(245, 158, 11, 0.08)',
  tintPurple10: 'rgba(168, 85, 247, 0.10)',

  // Isian (permukaan berisi teks putih: tombol, FAB, chip terpilih, badge). Di mode terang sama dengan warna aksennya;
  // di mode gelap lebih dalam supaya teks putih >= 4.5:1 dan tidak menyilaukan.
  accentFill: '#30AFFF',
  dangerFill: '#ef4444',
  successFill: '#10b981',
  warningFill: '#f59e0b',

  // Status & Semantic
  colorOnline: '#10b981',     // Vibrant Emerald green dot
  colorError: '#ef4444',
  colorErrorText: '#b91c1c',  // Small destructive labels on light surfaces (>= 4.5:1).
  colorWarning: '#f59e0b',
  colorSuccess: '#10b981',
  colorDanger: '#ef4444',
  colorVerified: '#30AFFF',
  colorCyanNeon: '#0ea5e9',
  colorPurple: '#7e22ce',     // Badge artikel, teks ungu di atas tint
  colorInfoText: '#1d4ed8',   // Teks biru informasi di atas tint aksen
  colorWarningText: '#b45309', // Teks amber di atas tint peringatan

  // Compatibility & Key Accents
  monoAmber: '#f59e0b',
  monoAmberDark: '#d97706',
  monoIceCyan: '#0ea5e9',
  monoSteelBlue: '#e2e8f0',

  // Unread badge on avatar (Vibrant Soft-Blue / Violet badge)
  unreadBadgeBg: '#30AFFF',
  unreadBadgeText: '#ffffff',
  mutedUnreadBadgeBg: '#cbd5e1',
  mutedUnreadBadgeText: '#1e293b',
  mentionBadgeBg: '#0270c4',
  mentionBadgeText: '#ffffff',
  mentionSelfPillBg: '#fef3c7',
  mentionSelfPillText: '#92400e',
  mentionSelfBubbleBg: '#fffbeb',
  mentionSelfBubbleBorder: '#f59e0b',
  mentionAllPillBg: '#dbeafe',
  mentionAllPillText: '#1d4ed8',
  mentionAllBubbleBg: '#f0f9ff',
  mentionAllBubbleBorder: '#30AFFF',

  // Tinted Glass & Soft Depth (DESIGN.md Bagian 10)
  glassSurface: 'rgba(255, 255, 255, 0.90)',
  glassSurfaceStrong: 'rgba(255, 255, 255, 0.95)',
  glassBorder: 'rgba(255, 255, 255, 0.72)',
  glassPillBg: 'rgba(255, 255, 255, 0.88)',
  glassOverlayBtnBg: 'rgba(15, 23, 42, 0.58)',
  glassOverlayBtnBorder: 'rgba(255, 255, 255, 0.28)',
  heroGlassBtnBg: 'rgba(255, 255, 255, 0.24)',
  heroGlassBtnBorder: 'rgba(255, 255, 255, 0.48)',
  chatCanvasBg: '#dfe9f4',
  cardBorderSoft: 'rgba(100, 116, 139, 0.24)',
  heroMeshStart: '#38bdf8',
  heroMeshMid: '#30AFFF',
  heroMeshEnd: '#1677ff',
  bentoAmberBg: 'rgba(255, 251, 235, 0.96)',
  bentoAmberBorder: 'rgba(245, 158, 11, 0.44)',
  bentoAmberGradStart: '#fef3c7',
  bentoAmberGradEnd: '#fde68a',
  bentoAmberAccent: '#92400e',
  bentoVioletBg: 'rgba(251, 249, 255, 0.96)',
  bentoVioletBorder: 'rgba(124, 58, 237, 0.32)',
  bentoVioletGradStart: '#e0ecff',
  bentoVioletGradEnd: '#ddd6fe',
  bentoVioletAccent: '#6d28d9',
  bentoAzureBg: 'rgba(244, 250, 255, 0.96)',
  bentoAzureBorder: 'rgba(48, 175, 255, 0.36)',
  bentoAzureGradStart: '#e0f2fe',
  bentoAzureGradEnd: '#dbeafe',
} as const;

/** Bentuk token yang wajib dipenuhi setiap palet (terang/gelap); nilainya string biasa, bukan literal. */
export type ColorTokens = { readonly [K in keyof typeof lightColors]: string };

/**
 * Palet terang statis. Dipertahankan untuk kode yang belum dimigrasi ke tema dinamis (`useTheme`/`useThemedStyles`);
 * kode baru memakai `useTheme().colors` agar ikut berganti tema.
 */
export const colors: ColorTokens = lightColors;
