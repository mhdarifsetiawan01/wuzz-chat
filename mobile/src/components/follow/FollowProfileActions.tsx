import React, { useEffect, useRef, useState } from 'react';
import { StyleSheet, Text, TouchableOpacity, View } from 'react-native';
import { User, ConversationItem } from '../../api/types';
import { followsApi } from '../../api/follows';
import { startDirectChat } from '../../api/users';
import { connectionsApi } from '../../api/connections';
import { useAuth } from '../../context/AuthContext';
import { useCall } from '../../context/CallContext';
import { useFollowResource, type useContactStatus } from '../../hooks/useFollowResource';
import { useI18n } from '../../i18n';
import { ColorTokens, ResolvedScheme, spacing, useThemedStyles } from '../../theme';
import { followLabel, invalidateContacts } from '../../utils/followState';
import { showAlert } from '../../services/dialog';
import { GroupedRow, GroupedSection, QuickActionBar, QuickActionTile } from '../ui/GroupedList';
import { BottomSheetModal } from '../BottomSheetModal';
import { contactError, FollowFeedback } from './FollowFeedback';
import type { FollowList } from '../../api/follows';

export function FollowProfileActions({ profile, status, onStartChat, onOpenList, onPrivacy, onEditProfile, menuVisible, onCloseMenu,
  onCopyUsername, usernameCopied, onReport, postCount, onShareProfile, restricted, unavailable, hideCounts }: {
  profile: User;
  status: ReturnType<typeof useContactStatus>;
  onStartChat: (conversation: ConversationItem) => void;
  onOpenList?: (kind: FollowList) => void;
  onPrivacy: () => void;
  onEditProfile?: () => void;
  menuVisible: boolean;
  onCloseMenu: () => void;
  onCopyUsername: () => void;
  usernameCopied: boolean;
  onReport: () => void;
  postCount?: number | null;
  onShareProfile?: () => void;
  restricted?: boolean;
  unavailable?: boolean;
  hideCounts?: boolean;
}) {
  const { user } = useAuth();
  const self = user?.id === profile.id;
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const { startCall } = useCall();
  const pending = useFollowResource('profile-incoming', options => followsApi.list('incoming', null, options, 1), self && !onShareProfile);
  const [showRequest, setShowRequest] = useState(false);
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const [error, setError] = useState<unknown>(null);
  const act = async (operation: () => Promise<unknown>) => {
    if (lock.current || !status.isCurrent()) return;
    lock.current = true; setBusy(true); setError(null);
    try { await operation(); }
    catch (failure) { if (status.isCurrent()) setError(failure); }
    finally {
      lock.current = false;
      // Navigation can blur this mounted profile before the operation finishes.
      // Always release its spinner so returning to the profile remains usable.
      if (mounted.current) setBusy(false);
      if (status.isCurrent()) invalidateContacts();
    }
  };
  const relationship = status.data;
  const checkingContact = !relationship && !status.error;
  const follow = () => act(() => relationship?.outgoing_status === 'none'
    ? followsApi.follow(profile.id, status.options) : followsApi.unfollow(profile.id, status.options));
  const confirmFollow = () => {
    if (!relationship) return;
    const action = relationship.outgoing_status;
    if (action === 'none') { void follow(); return; }
    const title = t(action === 'accepted' ? 'follow.unfollow' : 'follow.cancel');
    showAlert(title, profile.display_name, [
      { text: t('follow.cancelAction'), style: 'cancel' }, { text: title, style: 'destructive', onPress: follow },
    ]);
  };
  const startChat = () => act(async () => {
    const fresh = await followsApi.status(profile.id, status.options);
    if (!status.isCurrent()) return;
    if (!fresh.can_start_dm && !fresh.can_send_dm) throw { code: 'CONTACT_RESTRICTED' };
    const result = await startDirectChat(profile.id, status.options);
    if (status.isCurrent()) onStartChat({ id: result.room_id, room_id: result.room_id, type: 'direct', peer_id: profile.id,
      title: profile.display_name, peer_nickname: profile.display_name, peer_avatar_url: profile.avatar_url } as ConversationItem);
  });
  const retry = () => { setError(null); void status.refresh(); };
  const followerCount = profile.follower_count;
  const countLabel = (value: number | null | undefined) => value == null ? '—' : value.toLocaleString();
  const postStat = postCount === undefined ? null : <View style={styles.ownerCount}>
    <Text style={styles.countValue}>{countLabel(postCount)}</Text>
    <Text style={styles.countLabel}>{t('feed.social.posts')}</Text>
  </View>;
  if (self) {
    const hasRequests = Boolean(pending.data?.items.length);
    return <View style={styles.content}>
      <View style={styles.ownerCounts}>
        {postStat}
        {([
          ['followers', t('feed.social.followers'), followerCount],
          ['following', t('feed.social.following'), profile.following_count],
        ] as const).map(([kind, title, count]) => (
          <TouchableOpacity key={kind} style={[styles.ownerCount, (kind === 'following' || postStat) && styles.countDivider]}
            accessibilityRole="button" accessibilityLabel={`${countLabel(count)} ${title}`}
            disabled={!onOpenList} onPress={() => onOpenList?.(kind)}>
            <Text style={styles.countValue}>{countLabel(count)}</Text>
            <Text style={styles.countLabel}>{title}</Text>
          </TouchableOpacity>
        ))}
      </View>
      <QuickActionBar style={styles.actionBar}>
        {onEditProfile ? (
          <QuickActionTile compact style={styles.actionTile} variant="tinted" icon="edit" label={t('feed.social.editProfile')} onPress={onEditProfile} />
        ) : null}
        {onShareProfile ? <QuickActionTile compact style={styles.actionTile} icon="share" label={t('common.share')}
          accessibilityLabel={t('settings.shareProfileA11y')} onPress={onShareProfile} />
          : <>
            <QuickActionTile compact style={styles.actionTile} icon="lock" label={t('follow.profilePrivacy')} onPress={onPrivacy} />
            <QuickActionTile compact style={styles.actionTile} icon="userPlus" label={t('follow.profileRequests')} indicator={hasRequests}
              accessibilityLabel={t(hasRequests ? 'follow.newRequests' : 'follow.requests')}
              onPress={onOpenList ? () => onOpenList('incoming') : undefined} />
          </>}
      </QuickActionBar>
    </View>;
  }

  const canMessage = Boolean(relationship?.can_start_dm || relationship?.can_send_dm);
  const canCall = Boolean(relationship?.can_call);
  const blocked = Boolean(relationship?.blocked_by_me);
  const incomingRequest = relationship?.incoming_status === 'pending' ? relationship.incoming_request_id : undefined;
  const emphasis = relationship?.outgoing_status === 'none';
  const reviewFirst = Boolean(incomingRequest && emphasis);
  const relationshipLabel = relationship
    ? t(reviewFirst ? 'follow.review' : `follow.${followLabel(relationship)}`)
    : checkingContact ? t('follow.loading') : '—';
  const hint = !relationship ? null : blocked ? 'follow.profileBlocked'
    : !canMessage && !canCall ? 'follow.profileContactRestricted'
    : !canMessage ? 'follow.profileMessageRestricted' : !canCall ? 'follow.profileCallRestricted' : null;
  const closeMenu = () => { setShowRequest(false); onCloseMenu(); };
  const review = (decision: 'accept' | 'decline') => {
    if (!incomingRequest) return;
    closeMenu();
    void act(() => followsApi.review(incomingRequest, decision, status.options));
  };
  const confirmBlock = () => {
    closeMenu();
    const title = t(blocked ? 'follow.unblock' : 'follow.block');
    showAlert(title, profile.display_name, [
      { text: t('follow.cancelAction'), style: 'cancel' },
      { text: title, style: blocked ? 'default' : 'destructive', onPress: () => act(() => blocked
        ? connectionsApi.unblockUser(profile.id, status.options) : connectionsApi.blockUser(profile.id, status.options)) },
    ]);
  };
  return <View style={styles.content}>
    {!hideCounts && !unavailable && !blocked ? <View style={styles.ownerCounts}>
      {postStat}
      <View style={[styles.ownerCount, postStat && styles.countDivider]}>
        <Text style={styles.countValue}>{countLabel(followerCount)}</Text>
        <Text style={styles.countLabel}>{t('feed.social.followers')}</Text>
      </View>
      {profile.following_count !== undefined ? <View style={[styles.ownerCount, styles.countDivider]}>
        <Text style={styles.countValue}>{countLabel(profile.following_count)}</Text>
        <Text style={styles.countLabel}>{t('feed.social.following')}</Text>
      </View> : null}
    </View> : null}
    {relationship?.is_mutual && !blocked && !unavailable && !hideCounts ? (
      <Text style={styles.hint}>{t('follow.friends')}</Text>
    ) : null}
    {!unavailable && !blocked ? <QuickActionBar style={styles.actionBar}>
      <QuickActionTile compact style={styles.actionTile} icon="user" label={relationshipLabel} isLoading={busy || checkingContact}
        variant={emphasis ? 'tinted' : 'default'} disabled={busy || !relationship}
        onPress={reviewFirst ? () => setShowRequest(true) : confirmFollow} />
      {(!restricted || canMessage) ? <QuickActionTile compact style={styles.actionTile} icon="chat" label={t('follow.message')} variant={!emphasis && canMessage ? 'tinted' : 'default'}
        disabled={busy || !canMessage} onPress={startChat} /> : null}
      {(!restricted || canCall) ? <QuickActionTile compact style={styles.actionTile} icon="call" label={t('follow.phone')} disabled={busy || !canCall}
        onPress={() => act(() => startCall('', profile.id, profile.display_name, profile.avatar_url))} /> : null}
    </QuickActionBar> : null}
    {hint && !restricted ? <Text style={styles.hint}>{t(hint)}</Text> : null}
    <FollowFeedback error={error || status.error} retry={retry} />
    <BottomSheetModal visible={menuVisible || showRequest} onClose={closeMenu}
      title={t(showRequest ? 'follow.incoming' : 'follow.profileActions')}>
      {showRequest ? <GroupedSection>
        <GroupedRow icon="check" title={t('follow.accept')} disabled={busy || !incomingRequest} onPress={() => review('accept')} />
        <GroupedRow icon="close" title={t('follow.decline')} disabled={busy || !incomingRequest} onPress={() => review('decline')} isLast />
      </GroupedSection> : <GroupedSection>
        {profile.username ? <GroupedRow icon="copy" title={t('follow.copyUsername')} value={usernameCopied ? t('follow.copied') : undefined}
          showChevron={false} onPress={onCopyUsername} /> : null}
        {incomingRequest && !blocked ? <GroupedRow icon="userPlus" title={t('follow.incoming')}
          disabled={busy} onPress={() => setShowRequest(true)} /> : null}
        <GroupedRow icon="ban" title={t(blocked ? 'follow.unblock' : 'follow.block')} destructive={!blocked}
          disabled={busy || !relationship} onPress={confirmBlock} />
        <GroupedRow icon="alert" title={t('feed.profile.reportUser')} destructive
          onPress={() => { closeMenu(); onReport(); }} isLast />
      </GroupedSection>}
    </BottomSheetModal>
  </View>;
}

const makeStyles = (colors: ColorTokens, _scheme: ResolvedScheme) => {
  return StyleSheet.create({
    content: { marginBottom: spacing.sm, gap: 10 },
    ownerCounts: {
      alignSelf: 'stretch',
      flexDirection: 'row',
      alignItems: 'center',
      justifyContent: 'center',
      marginHorizontal: spacing.lg,
    },
    ownerCount: {
      flex: 1,
      alignItems: 'center',
      justifyContent: 'center',
      gap: spacing.xs,
      minHeight: 44,
      paddingVertical: spacing.xs,
      paddingHorizontal: spacing.xs,
    },
    countDivider: { borderStartWidth: 1, borderStartColor: colors.borderDefault },
    countValue: { color: colors.textPrimary, fontSize: 17, fontWeight: '800' },
    countLabel: { color: colors.textSecondary, fontSize: 12.5, fontWeight: '500', textAlign: 'center' },
    actionBar: { gap: 8 },
    actionTile: { minHeight: 44, minWidth: 0, paddingHorizontal: spacing.sm },
    hint: { color: colors.textSecondary, fontSize: 12, textAlign: 'center', paddingHorizontal: spacing.lg, marginTop: 2 },
  });
};
