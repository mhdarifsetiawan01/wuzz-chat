import React, { useRef, useState } from 'react';
import { Modal, ScrollView, Switch, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { ContactPrivacy, followsApi } from '../../api/follows';
import { useFollowResource } from '../../hooks/useFollowResource';
import { invalidateContacts } from '../../utils/followState';
import { useI18n } from '../../i18n';
import { useTheme } from '../../theme';
import { GroupedRow, GroupedSection } from '../ui/GroupedList';
import { Button } from '../Button';
import { FollowFeedback } from './FollowFeedback';

export function ContactPrivacyEditor({ onClose }: { onClose: () => void }) {
  const { colors } = useTheme();
  const { t } = useI18n();
  const optionLabel = (value: ContactPrivacy['call_privacy']) => t(value === 'friends' ? 'follow.friendsOption' : value === 'followers' ? 'follow.followersOption' : `follow.${value}`);
  const resource = useFollowResource('privacy', options => followsApi.privacy(options));
  const [edit, setEdit] = useState<{ base: ContactPrivacy; patch: Partial<ContactPrivacy> } | null>(null);
  const patch = edit?.base === resource.data ? edit?.patch || {} : {};
  const current = resource.data ? { ...resource.data, ...patch } : null;
  const lock = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const change = (value: Partial<ContactPrivacy>) => { if (resource.data) setEdit({ base: resource.data, patch: { ...patch, ...value } }); };
  const save = async () => {
    if (lock.current || !resource.isCurrent() || !current || !resource.data) return;
    const changed = Object.fromEntries(Object.entries(patch).filter(([key, value]) => value !== resource.data![key as keyof ContactPrivacy]));
    lock.current = true; setBusy(true); setError(null);
    try {
      await followsApi.patchPrivacy(changed, resource.options);
      if (resource.isCurrent()) { invalidateContacts(); onClose(); }
    } catch (failure) {
      if (resource.isCurrent()) { setError(failure); invalidateContacts(); }
    } finally { lock.current = false; if (resource.isCurrent()) setBusy(false); }
  };
  return <Modal visible presentationStyle="fullScreen" onRequestClose={onClose}>
    <SafeAreaView style={{ flex: 1, backgroundColor: colors.bgBase }}>
      <View style={{ flexDirection: 'row', justifyContent: 'space-between' }}>
        <Button title={t('follow.back')} variant="ghost" disabled={busy} onPress={onClose} />
        <Button title={t('follow.save')} variant="ghost" disabled={busy || !current || !Object.keys(patch).length} isLoading={busy} onPress={save} />
      </View>
      <ScrollView>
        <FollowFeedback loading={resource.loading} error={error || resource.error} retry={() => { setError(null); void resource.refresh(); }} />
        {current ? <>
          <GroupedSection title={t('follow.privacy')} footer={t('follow.privateHint')}>
            <GroupedRow icon="lock" title={t('follow.private')} rightElement={<Switch disabled={busy} accessibilityLabel={t('follow.private')}
              value={current.is_private_account} onValueChange={value => change({ is_private_account: value })}
              trackColor={{ false: colors.borderStrong, true: colors.accentFill }} thumbColor={colors.textOnAccent} />} isLast />
          </GroupedSection>
          {(['dm_privacy', 'call_privacy'] as const).map(field => <GroupedSection key={field} title={t(field === 'dm_privacy' ? 'follow.dm' : 'follow.call')} footer={field === 'dm_privacy' ? t('follow.privacyHint') : undefined}>
            {(['everyone', 'friends', 'followers', ...(field === 'call_privacy' ? ['nobody'] as const : [])] as const).map((value, index, values) =>
              <GroupedRow key={value} icon={current[field] === value ? 'check' : 'user'} title={optionLabel(value)}
                accessibilityLabel={`${t(field === 'dm_privacy' ? 'follow.dm' : 'follow.call')}: ${optionLabel(value)}`}
                disabled={busy} onPress={() => change(field === 'dm_privacy' ? { dm_privacy: value as ContactPrivacy['dm_privacy'] } : { call_privacy: value })} isLast={index === values.length - 1} />)}
          </GroupedSection>)}
        </> : null}
      </ScrollView>
    </SafeAreaView>
  </Modal>;
}
