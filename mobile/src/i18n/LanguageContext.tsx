import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { secureStorage } from '../services/secureStorage';
import { DEFAULT_LANGUAGE_MODE, type LanguageMode, type ResolvedLanguage } from './types';
import { detectSystemLocale, parseLanguageMode, resolveLanguage } from './locale';
import {
  createTranslator,
  setCurrentLanguage,
  translate,
  type TranslateFn,
} from './translate';

/** Preferensi bahasa berlaku per perangkat (bukan per akun), sejajar dengan ThemeContext. */
const LANGUAGE_MODE_STORAGE_KEY = 'wuzz_language_mode';

export interface LanguageContextValue {
  /** Pilihan pengguna ('system' | 'id' | 'en'). */
  mode: LanguageMode;
  /** Bahasa aktif hasil resolusi ('id' | 'en'). */
  language: ResolvedLanguage;
  setMode: (mode: LanguageMode) => void;
  t: TranslateFn;
}

const FALLBACK_CONTEXT: LanguageContextValue = {
  mode: 'id',
  language: 'id',
  setMode: () => {},
  t: (key, params) => translate('id', key, params),
};

const LanguageContext = createContext<LanguageContextValue | null>(null);

export function LanguageProvider({ children }: { children: React.ReactNode }) {
  const [mode, setModeState] = useState<LanguageMode>(DEFAULT_LANGUAGE_MODE);
  const [systemLocale] = useState<string>(() => detectSystemLocale());

  useEffect(() => {
    let cancelled = false;
    secureStorage
      .getItem(LANGUAGE_MODE_STORAGE_KEY)
      .then((raw) => {
        if (!cancelled && raw) {
          setModeState(parseLanguageMode(raw));
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  const language = resolveLanguage(mode, systemLocale);

  // Sinkronkan bahasa modul global untuk helper non-React (tStatic / formatters).
  useEffect(() => {
    setCurrentLanguage(language);
  }, [language]);

  const setMode = useCallback((next: LanguageMode) => {
    setModeState(next);
    secureStorage.setItem(LANGUAGE_MODE_STORAGE_KEY, next).catch(() => {});
  }, []);

  const value = useMemo<LanguageContextValue>(() => {
    return {
      mode,
      language,
      setMode,
      t: createTranslator(language),
    };
  }, [mode, language, setMode]);

  return <LanguageContext.Provider value={value}>{children}</LanguageContext.Provider>;
}

export function useLanguage(): LanguageContextValue {
  const ctx = useContext(LanguageContext);
  return ctx ?? FALLBACK_CONTEXT;
}

export function useI18n(): LanguageContextValue {
  return useLanguage();
}
