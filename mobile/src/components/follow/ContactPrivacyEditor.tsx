import React, { useRef, useState } from 'react';
import { ActivityIndicator, Modal, Pressable, ScrollView, StyleSheet, Switch, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { followsApi, type CallPrivacy, type ContactPrivacy, type DMPrivacy } from '../../api/follows';
import { useFollowResource } from '../../hooks/useFollowResource';
import { invalidateContacts } from '../../utils/followState';
import { useI18n } from '../../i18n';
import { ColorTokens, spacing, useTheme, useThemedStyles } from '../../theme';
import { GroupedRow, GroupedSection } from '../ui/GroupedList';
import { BottomSheetModal } from '../BottomSheetModal';
import { Icon } from '../Icon';
import { FollowFeedback } from './FollowFeedback';

const DM_OPTIONS: readonly DMPrivacy[] = ['everyone', 'friends', 'followers'];
const CALL_OPTIONS: readonly CallPrivacy[] = [...DM_OPTIONS, 'nobody'];
type Picker = 'dm_privacy' | 'call_privacy';

export function ContactPrivacyEditor({ onClose }: { onClose: () => void }) {
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const { t } = useI18n();
  const optionLabel = (value: ContactPrivacy['call_privacy']) => t(value === 'friends' ? 'follow.friendsOption' : value === 'followers' ? 'follow.followersOption' : `follow.${value}`);
  const resource = useFollowResource('privacy', options => followsApi.privacy(options));
  const [edit, setEdit] = useState<{ base: ContactPrivacy; patch: Partial<ContactPrivacy> } | null>(null);
  const [picker, setPicker] = useState<Picker | null>(null);
  const patch = edit?.base === resource.data ? edit?.patch || {} : {};
  const current = resource.data ? { ...resource.data, ...patch } : null;
  const lock = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const change = (value: Partial<ContactPrivacy>) => { if (resource.data) setEdit({ base: resource.data, patch: { ...patch, ...value } }); };
  const dirty = Boolean(current && resource.data && (
    current.is_private_account !== resource.data.is_private_account ||
    current.dm_privacy !== resource.data.dm_privacy ||
    current.call_privacy !== resource.data.call_privacy
  ));
  const save = async () => {
    if (lock.current || !resource.isCurrent() || !dirty || !resource.data) return;
    const changed = Object.fromEntries(Object.entries(patch).filter(([key, value]) => value !== resource.data![key as keyof ContactPrivacy]));
    lock.current = true; setBusy(true); setError(null);
    try {
      await followsApi.patchPrivacy(changed, resource.options);
      if (resource.isCurrent()) { invalidateContacts(); onClose(); }
    } catch (failure) {
      if (resource.isCurrent()) { setError(failure); invalidateContacts(); }
    } finally { lock.current = false; if (resource.isCurrent()) setBusy(false); }
  };
  const closePicker = () => setPicker(null);
  const select = (value: CallPrivacy) => {
    if (picker === 'call_privacy') change({ call_privacy: value });
    if (picker === 'dm_privacy' && value !== 'nobody') change({ dm_privacy: value });
    closePicker();
  };
  return <Modal visible presentationStyle="fullScreen" onRequestClose={() => {
    if (picker) closePicker();
    else if (!busy) onClose();
  }}>
    <SafeAreaView style={styles.screen}>
      <View style={styles.header}>
        <Pressable style={styles.back} accessibilityRole="button" accessibilityLabel={t('follow.back')}
          disabled={busy} onPress={onClose}>
          <Icon name="back" size={24} color={colors.textPrimary} />
        </Pressable>
        <Text accessibilityRole="header" style={styles.title}>{t('follow.profilePrivacy')}</Text>
        <Pressable style={styles.save} accessibilityRole="button" accessibilityLabel={t('follow.save')}
          accessibilityState={{ disabled: busy || !dirty, busy }} disabled={busy || !dirty} onPress={save}>
          {busy ? <ActivityIndicator color={colors.accentPrimary} /> :
            <Text style={[styles.saveLabel, !dirty && styles.saveDisabled]}>{t('follow.save')}</Text>}
        </Pressable>
      </View>
      <ScrollView contentContainerStyle={styles.content}>
        <FollowFeedback loading={resource.loading} error={error || resource.error} retry={() => { setError(null); void resource.refresh(); }} />
        {current ? <GroupedSection footer={t('follow.privateShortHint')}>
            <GroupedRow icon="lock" title={t('follow.private')} rightElement={<Switch disabled={busy} accessibilityLabel={t('follow.private')}
              value={current.is_private_account} onValueChange={value => change({ is_private_account: value })}
              trackColor={{ false: colors.borderStrong, true: colors.accentFill }} thumbColor={colors.textOnAccent} />} />
            <GroupedRow icon="chat" title={t('follow.message')} value={optionLabel(current.dm_privacy)}
              accessibilityLabel={`${t('follow.message')}, ${optionLabel(current.dm_privacy)}`}
              disabled={busy} onPress={() => setPicker('dm_privacy')} />
            <GroupedRow icon="call" title={t('follow.phone')} value={optionLabel(current.call_privacy)}
              accessibilityLabel={`${t('follow.phone')}, ${optionLabel(current.call_privacy)}`}
              disabled={busy} onPress={() => setPicker('call_privacy')} isLast />
          </GroupedSection> : null}
      </ScrollView>
      <BottomSheetModal visible={Boolean(picker && current)} onClose={closePicker}
        title={t(picker === 'dm_privacy' ? 'follow.dm' : 'follow.call')}>
        {picker && current && <ScrollView>
          <GroupedSection footer={picker === 'dm_privacy' ? t('follow.privacyHint') : undefined}>
            {(picker === 'dm_privacy' ? DM_OPTIONS : CALL_OPTIONS).map((value, index, values) => {
              const selected = current[picker] === value;
              const label = optionLabel(value);
              return <GroupedRow key={value} title={label} showChevron={false}
                accessibilityLabel={selected ? `${label}, ${t('follow.selectedOption')}` : label}
                rightElement={selected ? <Icon name="check" size={20} color={colors.accentPrimary} /> : undefined}
                onPress={() => select(value)} isLast={index === values.length - 1} />;
            })}
          </GroupedSection>
        </ScrollView>}
      </BottomSheetModal>
    </SafeAreaView>
  </Modal>;
}

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.bgBase },
  header: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: spacing.xs, paddingHorizontal: spacing.sm },
  back: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  title: { flex: 1, color: colors.textPrimary, fontSize: 19, fontWeight: '700', paddingVertical: spacing.xs },
  save: { minWidth: 44, minHeight: 44, justifyContent: 'center', alignItems: 'center', paddingHorizontal: spacing.sm },
  saveLabel: { color: colors.accentPrimary, fontSize: 15, fontWeight: '600' },
  saveDisabled: { color: colors.textMuted },
  content: { paddingTop: spacing.sm },
});
