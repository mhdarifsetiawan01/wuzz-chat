export type LanguageMode = 'system' | 'id' | 'en';
export type ResolvedLanguage = 'id' | 'en';

export const DEFAULT_LANGUAGE_MODE: LanguageMode = 'system';
export const SELECTABLE_LANGUAGE_MODES: readonly LanguageMode[] = ['system', 'id', 'en'] as const;

export type TranslationParams = Record<string, string | number>;
