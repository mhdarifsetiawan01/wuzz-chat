import React from 'react';
import { ActivityIndicator, Text, View } from 'react-native';
import { useI18n } from '../../i18n';
import { useTheme, spacing } from '../../theme';
import { Button } from '../Button';
import type { TranslateFn } from '../../i18n/translate';

export function contactError(error: any, t: TranslateFn) {
  switch (error?.code) {
    case 'CONTACT_RESTRICTED': case 'NOT_FOUND': return t('follow.restricted');
    case 'CONTACT_POLICY_UNAVAILABLE': return t('follow.unavailable');
    case 'FOLLOW_REQUEST_STALE': return t('follow.stale');
    case 'RATE_LIMITED': case 'RATE_LIMIT_EXCEEDED': case 'DAILY_LIMIT_EXCEEDED': case 'DECLINE_COOLDOWN': case 'FOLLOW_COOLDOWN': return t('follow.rate');
    default: return t('follow.error');
  }
}
export function FollowFeedback({ loading, error, retry }: { loading?: boolean; error?: unknown; retry: () => void }) {
  const { colors } = useTheme();
  const { t } = useI18n();
  if (!loading && !error) return null;
  return <View style={{ padding: spacing.md, gap: spacing.sm }}>
    {loading ? <><ActivityIndicator color={colors.accentPrimary} /><Text style={{ color: colors.textSecondary }}>{t('follow.loading')}</Text></> : null}
    {error ? <><Text accessibilityRole="alert" style={{ color: colors.colorErrorText }}>{contactError(error, t)}</Text>
      <Button title={t('follow.retry')} variant="secondary" onPress={retry} /></> : null}
  </View>;
}
