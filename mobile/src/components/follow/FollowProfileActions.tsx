import React, { useEffect, useRef, useState } from 'react';
import { Text } from 'react-native';
import { User, ConversationItem } from '../../api/types';
import { followsApi } from '../../api/follows';
import { getUserProfile, startDirectChat } from '../../api/users';
import { connectionsApi } from '../../api/connections';
import { useAuth } from '../../context/AuthContext';
import { useCall } from '../../context/CallContext';
import { useContactStatus, useFollowResource } from '../../hooks/useFollowResource';
import { useI18n } from '../../i18n';
import { useTheme } from '../../theme';
import { followLabel, invalidateContacts } from '../../utils/followState';
import { showAlert } from '../../services/dialog';
import { GroupedRow, GroupedSection, QuickActionBar, QuickActionTile } from '../ui/GroupedList';
import { contactError, FollowFeedback } from './FollowFeedback';
import type { FollowList } from '../../api/follows';

export function FollowProfileActions({ profile, onStartChat, onOpenList }: {
  profile: User; onStartChat: (conversation: ConversationItem) => void; onOpenList: (kind: FollowList) => void;
}) {
  const { user } = useAuth();
  const self = user?.id === profile.id;
  const { t } = useI18n();
  const { colors } = useTheme();
  const { startCall } = useCall();
  const status = useContactStatus(self ? undefined : profile.id);
  const counts = useFollowResource(`counts:${profile.id}`, options => getUserProfile(profile.id, options));
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const [error, setError] = useState<unknown>(null);
  const act = async (operation: () => Promise<unknown>) => {
    if (lock.current || !(self ? counts.isCurrent() : status.isCurrent())) return;
    lock.current = true; setBusy(true); setError(null);
    try { await operation(); }
    catch (failure) { if (status.isCurrent() || (self && counts.isCurrent())) setError(failure); }
    finally {
      lock.current = false;
      // Navigation can blur this mounted profile before the operation finishes.
      // Always release its spinner so returning to the profile remains usable.
      if (mounted.current) setBusy(false);
      if (status.isCurrent() || (self && counts.isCurrent())) invalidateContacts();
    }
  };
  const relationship = status.data;
  const label = relationship ? followLabel(relationship) : 'follow';
  const follow = () => act(() => relationship?.outgoing_status === 'none'
    ? followsApi.follow(profile.id, status.options) : followsApi.unfollow(profile.id, status.options));
  const confirmFollow = () => {
    if (relationship?.outgoing_status === 'accepted') showAlert(t('follow.unfollow'), profile.display_name, [
      { text: t('follow.cancelAction'), style: 'cancel' }, { text: t('follow.unfollow'), style: 'destructive', onPress: follow },
    ]); else void follow();
  };
  const startChat = () => act(async () => {
    const fresh = await followsApi.status(profile.id, status.options);
    if (!status.isCurrent()) return;
    if (!fresh.can_start_dm && !fresh.can_send_dm) throw { code: 'CONTACT_RESTRICTED' };
    const result = await startDirectChat(profile.id, status.options);
    if (status.isCurrent()) onStartChat({ id: result.room_id, room_id: result.room_id, type: 'direct', peer_id: profile.id,
      title: profile.display_name, peer_nickname: profile.display_name, peer_avatar_url: profile.avatar_url } as ConversationItem);
  });
  return <>
    <GroupedSection>
      <GroupedRow icon="users" title={t('follow.followers')} value={counts.data?.follower_count === undefined ? '—' : String(counts.data.follower_count)}
        onPress={self ? () => onOpenList('followers') : undefined} showChevron={self} isLast={!self} />
      {self ? <><GroupedRow icon="users" title={t('follow.following')} value={counts.data?.following_count === undefined ? '—' : String(counts.data.following_count)} onPress={() => onOpenList('following')} />
        <GroupedRow icon="user" title={t('follow.requests')} onPress={() => onOpenList('incoming')} isLast /></> : null}
    </GroupedSection>
    <FollowFeedback loading={counts.loading || (!self && status.loading)} error={error || counts.error || status.error} retry={() => { setError(null); void counts.refresh(); void status.refresh(); }} />
    {!self ? <>
      {relationship?.is_mutual ? <Text style={{ color: colors.textSecondary, textAlign: 'center' }}>{t('follow.friends')} · {t('follow.mutualHint')}</Text> : null}
      <QuickActionBar>
        <QuickActionTile icon="user" label={t(`follow.${label}`)} isLoading={busy} disabled={busy || !relationship || relationship.blocked_by_me} onPress={confirmFollow} />
        <QuickActionTile icon="chat" label={t('follow.message')} disabled={busy || !relationship || !(relationship.can_start_dm || relationship.can_send_dm)} onPress={startChat} />
        <QuickActionTile icon="call" label={t('follow.phone')} disabled={busy || !relationship?.can_call}
          onPress={() => act(() => startCall('', profile.id, profile.display_name, profile.avatar_url))} />
      </QuickActionBar>
      {relationship?.incoming_status === 'pending' && relationship.incoming_request_id ? <GroupedSection title={t('follow.incoming')}>
        <GroupedRow icon="check" title={t('follow.accept')} disabled={busy} onPress={() => act(() => followsApi.review(relationship.incoming_request_id!, 'accept', status.options))} />
        <GroupedRow icon="close" title={t('follow.decline')} disabled={busy} onPress={() => act(() => followsApi.review(relationship.incoming_request_id!, 'decline', status.options))} isLast />
      </GroupedSection> : null}
      <GroupedSection><GroupedRow icon="ban" title={t(relationship?.blocked_by_me ? 'follow.unblock' : 'follow.block')} destructive={!relationship?.blocked_by_me}
        disabled={busy || !relationship} onPress={() => showAlert(t(relationship?.blocked_by_me ? 'follow.unblock' : 'follow.block'), profile.display_name, [
          { text: t('follow.cancelAction'), style: 'cancel' }, { text: t('follow.confirm'), style: 'destructive', onPress: () => act(() =>
            relationship?.blocked_by_me ? connectionsApi.unblockUser(profile.id, status.options) : connectionsApi.blockUser(profile.id, status.options)) },
        ])} isLast /></GroupedSection>
    </> : null}
  </>;
}
