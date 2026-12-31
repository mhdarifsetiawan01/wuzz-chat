import React, { useEffect, useRef, useState } from 'react';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { followsApi, FollowList, FollowItem, FollowPage } from '../api/follows';
import { useFollowResource } from '../hooks/useFollowResource';
import { invalidateContacts, mergeFollowItems } from '../utils/followState';
import { useI18n } from '../i18n';
import { ColorTokens, radius, spacing, useTheme, useThemedStyles } from '../theme';
import { Button } from '../components/Button';
import { Avatar } from '../components/Avatar';
import { Icon } from '../components/Icon';
import { GroupedRow, GroupedSection } from '../components/ui/GroupedList';
import { contactError, FollowFeedback } from '../components/follow/FollowFeedback';
import { showAlert } from '../services/dialog';

const REQUEST_TABS = [
  { kind: 'incoming', label: 'follow.incomingTab' },
  { kind: 'outgoing', label: 'follow.outgoingTab' },
] as const;

const CONNECTION_TABS = [
  { kind: 'followers', label: 'follow.followers' },
  { kind: 'following', label: 'follow.followingCount' },
] as const;

export function FollowListScreen({ initialList = 'followers', onBack, onOpenUserProfile }: {
  initialList?: FollowList; onBack: () => void; onOpenUserProfile: (id: string) => void;
}) {
  const { t } = useI18n();
  const { colors } = useTheme();
  const styles = useThemedStyles(makeStyles);
  const [kind, setKind] = useState<FollowList>(initialList);
  useEffect(() => { setKind(initialList); }, [initialList]);
  const isRequests = kind === 'incoming' || kind === 'outgoing';
  const tabs = isRequests ? REQUEST_TABS : CONNECTION_TABS;
  const resource = useFollowResource(`list:${kind}`, options => followsApi.list(kind, null, options));
  const [extra, setExtra] = useState<{ base: FollowPage; page: FollowPage } | null>(null);
  const [busy, setBusy] = useState(false);
  const [removing, setRemoving] = useState<string | null>(null);
  const lock = useRef(false);
  const [error, setError] = useState<{ base: FollowPage | null; value: unknown } | null>(null);
  const baseRef = useRef(resource.data);
  baseRef.current = resource.data;
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const page = extra?.base === resource.data ? extra?.page : resource.data;
  const items = Array.isArray(page?.items) ? page.items : [];
  const action = async (operation: () => Promise<unknown>, paginate = false) => {
    if (!mounted.current || lock.current || !resource.isCurrent()) return;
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
  const render = ({ item }: { item: FollowItem }) => {
    const { id, username, display_name, avatar_url } = item.user;
    const name = display_name || username;
    const openProfile = () => onOpenUserProfile(id);
    const unfollow = () => action(() => followsApi.unfollow(id, resource.options));
    // Older servers omit follow_id. Never substitute unfollow (the opposite direction).
    const followId = kind === 'followers' && item.status === 'accepted' ? item.follow_id : undefined;
    const confirmRemoval = () => {
      if (!followId || lock.current || !resource.isCurrent()) return;
      showAlert(t('follow.removeTitle'), t('follow.removeConfirm', { username }), [
        { text: t('follow.cancelAction'), style: 'cancel' },
        { text: t('follow.remove'), style: 'destructive', onPress: () => action(async () => {
          setRemoving(followId);
          try {
            await followsApi.removeFollower(id, followId, resource.options);
          } catch (failure) {
            if (mounted.current && resource.isCurrent()) showAlert(t('follow.removeFailed'), contactError(failure, t));
          } finally {
            if (mounted.current) setRemoving(null);
          }
        }) },
      ]);
    };
    if (!isRequests) return <View style={styles.connectionRow}>
      <Pressable style={styles.account} onPress={openProfile} accessibilityRole="button"
        accessibilityLabel={`${name}, @${username}`}>
        <Avatar name={name} avatarUrl={avatar_url} size={36} shape="circle" />
        <View style={styles.accountText}>
          <Text numberOfLines={1} style={styles.accountName}>{name}</Text>
          <Text numberOfLines={1} style={styles.username}>@{username}</Text>
        </View>
      </Pressable>
      {!!followId && <Pressable style={styles.followingButton}
        accessibilityRole="button" accessibilityLabel={`${t('follow.remove')} @${username}`}
        accessibilityState={{ disabled: busy }} disabled={busy} onPress={confirmRemoval}>
        <Text style={[styles.followingLabel, busy && styles.followingDisabled]}>{t('follow.remove')}</Text>
      </Pressable>}
      {kind === 'following' && <Pressable style={styles.followingButton}
        accessibilityRole="button" accessibilityLabel={`${t('follow.following')}, @${username}`}
        accessibilityState={{ disabled: busy }} disabled={busy}
        onPress={() => showAlert(t('follow.unfollow'), `@${username}`, [
          { text: t('follow.cancelAction'), style: 'cancel' },
          { text: t('follow.unfollow'), style: 'destructive', onPress: unfollow },
        ])}>
        <Text style={[styles.followingLabel, busy && styles.followingDisabled]}>{t('follow.following')}</Text>
      </Pressable>}
    </View>;

    const requestId = item.request_id;
    return <GroupedSection>
      <GroupedRow title={name} subtitle={`@${username}`}
        rightElement={<Avatar name={name} avatarUrl={avatar_url} size={40} shape="circle" />}
        onPress={openProfile} isLast={kind === 'incoming' && !requestId} />
      {kind === 'incoming' && requestId ? <View style={styles.requestActions}>
        <Button title={t('follow.decline')} variant="secondary" style={styles.requestButton} disabled={busy}
          onPress={() => action(() => followsApi.review(requestId, 'decline', resource.options))} />
        <Button title={t('follow.accept')} style={styles.requestButton} disabled={busy}
          onPress={() => action(() => followsApi.review(requestId, 'accept', resource.options))} />
      </View> : kind === 'outgoing' ? <GroupedRow icon="close" title={t('follow.cancel')}
        disabled={busy} onPress={unfollow} isLast /> : null}
    </GroupedSection>;
  };
  return <SafeAreaView style={styles.screen}>
    <View style={styles.header}>
      <Pressable style={styles.back} onPress={onBack} accessibilityRole="button" accessibilityLabel={t('follow.back')}>
        <Icon name="back" size={24} color={colors.textPrimary} />
      </Pressable>
      <Text accessibilityRole="header" style={styles.title}>{t(isRequests ? 'follow.requests' : 'follow.connectionsTitle')}</Text>
    </View>
    <View style={isRequests ? styles.tabs : styles.connectionTabs} accessibilityRole="tablist">
      {tabs.map(tab => <Pressable key={tab.kind} accessibilityRole="tab" accessibilityState={{ selected: tab.kind === kind }}
        style={isRequests
          ? [styles.tab, tab.kind === kind && styles.selectedTab]
          : [styles.connectionTab, tab.kind === kind && styles.selectedConnectionTab]}
        onPress={() => {
          if (tab.kind === kind) return;
          setKind(tab.kind);
          setExtra(null);
          setError(null);
        }}>
        <Text style={[styles.tabLabel, tab.kind === kind && styles.selectedLabel]}>{t(tab.label)}</Text>
      </Pressable>)}
    </View>
    <FollowFeedback loading={resource.loading || busy} error={resource.error || (error?.base === resource.data ? error?.value : null)} retry={() => { setError(null); void resource.refresh(); }} />
    <FlatList data={removing ? items.filter(item => item.follow_id !== removing) : items} renderItem={render} keyExtractor={item => item.user.id}
      contentContainerStyle={isRequests ? styles.list : styles.connectionList} refreshing={resource.loading} onRefresh={resource.refresh}
      ListEmptyComponent={!busy && !resource.loading && !resource.error ? <View style={styles.empty}>
        <View style={styles.emptyIcon}><Icon name={isRequests ? 'userPlus' : 'user'} size={23} color={colors.accentPrimary} /></View>
        <Text style={styles.emptyLabel}>{t(kind === 'incoming' ? 'follow.emptyIncoming' : kind === 'outgoing' ? 'follow.emptyOutgoing' : 'follow.empty')}</Text>
      </View> : null}
      ListFooterComponent={page?.has_more ? <Button title={t('follow.loadMore')} variant="secondary" disabled={busy} onPress={more} /> : null} />
  </SafeAreaView>;
}

const makeStyles = (colors: ColorTokens) => StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.bgBase },
  header: { minHeight: 52, flexDirection: 'row', alignItems: 'center', paddingHorizontal: spacing.sm, gap: spacing.xs },
  back: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  title: { flex: 1, color: colors.textPrimary, fontSize: 19, fontWeight: '700', paddingVertical: spacing.xs },
  tabs: { flexDirection: 'row', gap: spacing.xs, padding: spacing.xs, marginHorizontal: spacing.md, backgroundColor: colors.bgSurface, borderRadius: radius.md },
  tab: { flex: 1, minHeight: 44, padding: spacing.xs, alignItems: 'center', justifyContent: 'center', borderRadius: radius.sm },
  selectedTab: { backgroundColor: colors.tintAccent10 },
  tabLabel: { color: colors.textSecondary, textAlign: 'center', fontWeight: '600', fontSize: 14 },
  selectedLabel: { color: colors.accentPrimary, fontWeight: '700' },
  connectionTabs: { flexDirection: 'row', borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: colors.borderDefault },
  connectionTab: { flex: 1, minHeight: 44, padding: spacing.xs, alignItems: 'center', justifyContent: 'center', borderBottomWidth: 2, borderBottomColor: 'transparent' },
  selectedConnectionTab: { borderBottomColor: colors.accentPrimary },
  list: { flexGrow: 1, padding: spacing.md },
  connectionList: { flexGrow: 1, paddingHorizontal: spacing.md, paddingVertical: spacing.xs },
  connectionRow: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  account: { flex: 1, minWidth: 0, minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: spacing.sm, paddingVertical: spacing.xs },
  accountText: { flex: 1, minWidth: 0 },
  accountName: { color: colors.textPrimary, fontWeight: '600', fontSize: 14 },
  username: { color: colors.textSecondary, fontSize: 12 },
  followingButton: { minHeight: 44, maxWidth: '44%', justifyContent: 'center' },
  followingLabel: { color: colors.textPrimary, textAlign: 'center', fontSize: 12, fontWeight: '600', paddingHorizontal: spacing.sm, paddingVertical: spacing.xs, backgroundColor: colors.bgSurface, borderRadius: radius.sm, overflow: 'hidden' },
  followingDisabled: { color: colors.textMuted },
  empty: { alignItems: 'center', paddingHorizontal: spacing.lg, paddingVertical: spacing.xl, gap: spacing.sm },
  emptyIcon: { width: 44, height: 44, borderRadius: radius.md, backgroundColor: colors.tintAccent10, alignItems: 'center', justifyContent: 'center' },
  emptyLabel: { color: colors.textSecondary, textAlign: 'center', fontSize: 14 },
  requestActions: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'flex-end', gap: spacing.sm, padding: spacing.sm },
  requestButton: { minHeight: 44, paddingVertical: spacing.xs },
});
