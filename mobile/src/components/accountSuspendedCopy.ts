import { getCurrentLanguage, translate, type ResolvedLanguage } from '../i18n';

export function getAccountSuspendedCopy(lang: ResolvedLanguage = getCurrentLanguage()) {
  const t = (key: Parameters<typeof translate>[1], params?: Parameters<typeof translate>[2]) =>
    translate(lang, key, params);
  return {
    title: t('auth.suspended.title'),
    body: (username?: string) =>
      t('auth.suspended.body', { usernamePart: username ? ` @${username}` : '' }),
    safeData: t('auth.suspended.safeData'),
    appeal: t('auth.suspended.appeal'),
    contactIntro: t('auth.suspended.contactIntro'),
    contactHint: t('auth.suspended.contactHint'),
    checkStatus: t('auth.suspended.checkStatus'),
    stillSuspended: t('auth.suspended.stillSuspended'),
    checkFailed: t('auth.suspended.checkFailed'),
    logout: t('auth.googleLink.logout'),
    deleteAccount: t('auth.googleLink.deleteAccount'),
    appealSubject: (username?: string) =>
      t('auth.suspended.appealSubject', { usernamePart: username ? ` @${username}` : '' }),
  } as const;
}

/** Teks layar "akun ditangguhkan" (default 'id' untuk backward compatibility). */
export const accountSuspendedCopy = getAccountSuspendedCopy('id');
