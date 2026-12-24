import { idMessages, type TranslationDict, type TranslationKey } from './locales/id';
import { enMessages } from './locales/en';
import type { ResolvedLanguage, TranslationParams } from './types';

export type { TranslationKey, TranslationDict };
export type TranslateFn = (key: TranslationKey, params?: TranslationParams) => string;

const DICTIONARIES: Record<ResolvedLanguage, TranslationDict> = {
  id: idMessages,
  en: enMessages,
};

/**
 * PENTING: Default modul awal WAJIB 'id' sampai <LanguageProvider> aktif di runtime aplikasi.
 * Ini menjaga 12+ unit test lama yang berjalan di Node (en-US) tetap 100% kompatibel.
 */
let currentLanguage: ResolvedLanguage = 'id';

export function getCurrentLanguage(): ResolvedLanguage {
  return currentLanguage;
}

export function setCurrentLanguage(lang: ResolvedLanguage): void {
  currentLanguage = lang;
}

export function formatTemplate(template: string, params?: TranslationParams): string {
  if (!params) return template;
  return template.replace(/\{\{\s*([a-zA-Z0-9_]+)\s*\}\}/g, (match, token: string) => {
    if (Object.prototype.hasOwnProperty.call(params, token)) {
      const value = params[token];
      return value === undefined || value === null ? '' : String(value);
    }
    return match;
  });
}

export function translate(
  lang: ResolvedLanguage,
  key: TranslationKey,
  params?: TranslationParams
): string {
  const dict = DICTIONARIES[lang] || idMessages;
  const template = dict[key] ?? idMessages[key] ?? key;
  return formatTemplate(template, params);
}

export function createTranslator(lang: ResolvedLanguage): TranslateFn {
  return (key: TranslationKey, params?: TranslationParams) => translate(lang, key, params);
}

export function tStatic(key: TranslationKey, params?: TranslationParams): string {
  return translate(currentLanguage, key, params);
}
