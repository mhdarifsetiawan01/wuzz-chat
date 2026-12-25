import React, { useEffect, useRef, useState } from 'react';
import { FlatList, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { followsApi, FollowList, FollowItem, FollowPage } from '../api/follows';
import { useFollowResource } from '../hooks/useFollowResource';
import { invalidateContacts, mergeFollowItems } from '../utils/followState';
import { useI18n } from '../i18n';
import { useTheme, spacing } from '../theme';
import { Button } from '../components/Button';
import { Avatar } from '../components/Avatar';
import { GroupedRow, GroupedSection } from '../components/ui/GroupedList';
import { FollowFeedback } from '../components/follow/FollowFeedback';

export function FollowListScreen({ initialList = 'followers', onBack, onOpenUserProfile }: {
  initialList?: FollowList; onBack: () => void; onOpenUserProfile: (id: string) => void;
}) {
  const { t } = useI18n();
  const { colors } = useTheme();
  const [kind, setKind] = useState<FollowList>(initialList);
  useEffect(() => { setKind(initialList); }, [initialList]);
  const resource = useFollowResource(`list:${kind}`, options => followsApi.list(kind, null, options));
  const [extra, setExtra] = useState<{ base: FollowPage; page: FollowPage } | null>(null);
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const [error, setError] = useState<{ base: FollowPage | null; value: unknown } | null>(null);
  const baseRef = useRef(resource.data);
  baseRef.current = resource.data;
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const page = extra?.base === resource.data ? extra?.page : resource.data;
  const action = async (operation: () => Promise<unknown>, paginate = false) => {
    if (lock.current || !resource.isCurrent()) return;
    const base = resource.data;
    lock.current = true; setBusy(true); setError(null);
    try { await operation(); }
    catch (failure) { if (mounted.current && resource.isCurrent() && baseRef.current === base) setError({ base, value: failure }); }
    finally {
      lock.current = false;
      if (mounted.current) setBusy(false);
      if (!paginate && resource.isCurrent()) invalidateContacts();
    }
  };
  const more = () => action(async () => {
    if (!page?.has_more || !page.next_cursor) return;
    const base = resource.data!;
    const next = await followsApi.list(kind, page.next_cursor, resource.options);
    if (mounted.current && resource.isCurrent() && baseRef.current === base) setExtra({ base, page: { ...next, items: mergeFollowItems(page.items, next.items) } });
  }, true);
  const render = ({ item }: { item: FollowItem }) => <GroupedSection>
    <GroupedRow title={item.user.display_name || item.user.username} subtitle={`@${item.user.username}`}
      value={item.status === 'accepted' ? t(kind === 'followers' ? 'follow.followers' : 'follow.following') : t('follow.requested')}
      rightElement={<Avatar name={item.user.display_name} avatarUrl={item.user.avatar_url} size={40} shape="circle" />}
      onPress={() => onOpenUserProfile(item.user.id)} isLast={kind === 'followers'} />
    {kind === 'incoming' && item.request_id ? <>
      <GroupedRow icon="check" title={t('follow.accept')} disabled={busy} onPress={() => action(() => followsApi.review(item.request_id!, 'accept', resource.options))} />
      <GroupedRow icon="close" title={t('follow.decline')} disabled={busy} onPress={() => action(() => followsApi.review(item.request_id!, 'decline', resource.options))} isLast />
    </> : kind === 'outgoing' || kind === 'following' ? <GroupedRow icon="close" title={t(kind === 'outgoing' ? 'follow.cancel' : 'follow.unfollow')}
      disabled={busy} onPress={() => action(() => followsApi.unfollow(item.user.id, resource.options))} isLast /> : null}
  </GroupedSection>;
  return <SafeAreaView style={{ flex: 1, backgroundColor: colors.bgBase }}>
    <Button title={t('follow.back')} variant="ghost" onPress={onBack} />
    <View style={{ flexDirection: 'row', flexWrap: 'wrap', padding: spacing.sm }}>
      {(['followers', 'following', 'incoming', 'outgoing'] as FollowList[]).map(tab => <Button key={tab} title={t(`follow.${tab}`)}
        variant={tab === kind ? 'primary' : 'secondary'} onPress={() => { setKind(tab); setExtra(null); setError(null); }} />)}
    </View>
    <FollowFeedback loading={resource.loading || busy} error={resource.error || (error?.base === resource.data ? error?.value : null)} retry={() => { setError(null); void resource.refresh(); }} />
    <FlatList data={page?.items || []} renderItem={render} keyExtractor={item => item.user.id}
      contentContainerStyle={{ padding: spacing.md, flexGrow: 1 }} refreshing={resource.loading} onRefresh={resource.refresh}
      ListEmptyComponent={!resource.loading && !resource.error ? <Text style={{ color: colors.textSecondary }}>{t('follow.empty')}</Text> : null}
      ListFooterComponent={page?.has_more ? <Button title={t('follow.loadMore')} variant="secondary" disabled={busy} onPress={more} /> : null} />
  </SafeAreaView>;
}
