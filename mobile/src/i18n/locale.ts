import * as ReactNative from 'react-native';
import { DEFAULT_LANGUAGE_MODE, LanguageMode, ResolvedLanguage } from './types';

export function parseLanguageMode(raw: string | null | undefined): LanguageMode {
  if (raw === 'system' || raw === 'id' || raw === 'en') {
    return raw;
  }
  return DEFAULT_LANGUAGE_MODE;
}

export function detectSystemLocale(): string {
  try {
    const intlLocale = Intl?.DateTimeFormat?.()?.resolvedOptions?.()?.locale;
    if (typeof intlLocale === 'string' && intlLocale.trim().length > 0) {
      return intlLocale.trim();
    }
  } catch {
    // Fallback to native locale below
  }

  try {
    const rn = ReactNative as {
      NativeModules?: {
        I18nManager?: { localeIdentifier?: string };
        SettingsManager?: { settings?: { AppleLocale?: string; AppleLanguages?: string[] } };
      };
    };
    const androidLocale = rn.NativeModules?.I18nManager?.localeIdentifier;
    if (typeof androidLocale === 'string' && androidLocale.trim().length > 0) {
      return androidLocale.trim();
    }
    const iosLocale =
      rn.NativeModules?.SettingsManager?.settings?.AppleLocale ||
      rn.NativeModules?.SettingsManager?.settings?.AppleLanguages?.[0];
    if (typeof iosLocale === 'string' && iosLocale.trim().length > 0) {
      return iosLocale.trim();
    }
  } catch {
    // Ignore when NativeModules is unavailable (e.g., Node unit tests)
  }

  return '';
}

export function resolveLanguage(
  mode: LanguageMode,
  systemLocale?: string
): ResolvedLanguage {
  if (mode === 'id') return 'id';
  if (mode === 'en') return 'en';
  const locale = (systemLocale !== undefined ? systemLocale : detectSystemLocale()).trim();
  if (/^(id|in)([-_]|$)/i.test(locale)) {
    return 'id';
  }
  return 'en';
}
