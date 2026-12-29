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

export function FollowProfileActions({ profile, status, onStartChat, onOpenList, onPrivacy, menuVisible, onCloseMenu,
  onCopyUsername, usernameCopied, onReport }: {
  profile: User;
  status: ReturnType<typeof useContactStatus>;
  onStartChat: (conversation: ConversationItem) => void;
  onOpenList?: (kind: FollowList) => void;
  onPrivacy: () => void;
  menuVisible: boolean;
  onCloseMenu: () => void;
  onCopyUsername: () => void;
  usernameCopied: boolean;
  onReport: () => void;
}) {
  const { user } = useAuth();
  const self = user?.id === profile.id;
  const { t } = useI18n();
  const styles = useThemedStyles(makeStyles);
  const { startCall } = useCall();
  const pending = useFollowResource('profile-incoming', options => followsApi.list('incoming', null, options, 1), self);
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
  const countLabel = (value: number | undefined) => value === undefined ? '—' : value.toLocaleString();
  if (self) {
    const hasRequests = Boolean(pending.data?.items.length);
    return <View style={styles.content}>
      <View style={styles.ownerCounts}>
        {([
          ['followers', t('follow.followers'), followerCount],
          ['following', t('follow.followingCount'), profile.following_count],
        ] as const).map(([kind, title, count]) => (
          <TouchableOpacity key={kind} style={[styles.ownerCount, kind === 'following' && styles.countDivider]}
            accessibilityRole="button" accessibilityLabel={`${countLabel(count)} ${title}`}
            disabled={!onOpenList} onPress={() => onOpenList?.(kind)}>
            <Text style={styles.countValue}>{countLabel(count)}</Text>
            <Text style={styles.countLabel}>{title}</Text>
          </TouchableOpacity>
        ))}
      </View>
      <QuickActionBar style={styles.actionBar}>
        <QuickActionTile compact icon="lock" label={t('follow.profilePrivacy')} onPress={onPrivacy} />
        <QuickActionTile compact icon="userPlus" label={t('follow.profileRequests')} indicator={hasRequests}
          accessibilityLabel={t(hasRequests ? 'follow.newRequests' : 'follow.requests')}
          onPress={onOpenList ? () => onOpenList('incoming') : undefined} />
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
    <View style={styles.contactCounts}>
      <Text style={styles.countLabel}><Text style={styles.countValue}>{countLabel(followerCount)}</Text> {t('follow.followers')}</Text>
      {relationship?.is_mutual && !blocked ? <Text style={styles.mutual}>· {t('follow.friends')}</Text> : null}
    </View>
    <QuickActionBar style={styles.actionBar}>
      <QuickActionTile compact icon="user" label={relationshipLabel} isLoading={busy || checkingContact}
        variant={emphasis && !blocked ? 'primary' : 'default'} disabled={busy || !relationship || blocked}
        onPress={reviewFirst ? () => setShowRequest(true) : confirmFollow} />
      <QuickActionTile compact icon="chat" label={t('follow.message')} variant={!emphasis && canMessage ? 'primary' : 'default'}
        disabled={busy || !canMessage} onPress={startChat} />
      <QuickActionTile compact icon="call" label={t('follow.phone')} disabled={busy || !canCall}
        onPress={() => act(() => startCall('', profile.id, profile.display_name, profile.avatar_url))} />
    </QuickActionBar>
    {hint ? <Text style={styles.hint}>{t(hint)}</Text> : null}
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

const makeStyles = (colors: ColorTokens, scheme: ResolvedScheme) => {
  const isDark = scheme === 'dark';
  return StyleSheet.create({
    content: { marginBottom: spacing.md, gap: spacing.sm },
    contactCounts: {
      alignSelf: 'center',
      flexDirection: 'row',
      flexWrap: 'wrap',
      alignItems: 'baseline',
      justifyContent: 'center',
      gap: spacing.xs,
      paddingHorizontal: spacing.lg,
      paddingVertical: 8,
      minHeight: 38,
      borderRadius: 999,
      backgroundColor: colors.glassPillBg,
      borderWidth: 1,
      borderColor: colors.glassBorder,
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 2 },
      shadowOpacity: isDark ? 0.22 : 0.06,
      shadowRadius: 8,
      elevation: 2,
    },
    ownerCounts: {
      alignSelf: 'center',
      flexDirection: 'row',
      justifyContent: 'center',
      paddingHorizontal: spacing.sm,
      paddingVertical: 4,
      marginHorizontal: spacing.lg,
      borderRadius: 999,
      backgroundColor: colors.glassPillBg,
      borderWidth: 1,
      borderColor: colors.glassBorder,
      shadowColor: '#000',
      shadowOffset: { width: 0, height: 2 },
      shadowOpacity: isDark ? 0.22 : 0.06,
      shadowRadius: 8,
      elevation: 2,
    },
    ownerCount: {
      minWidth: 108,
      minHeight: 40,
      paddingVertical: spacing.xs,
      paddingHorizontal: spacing.md,
      alignItems: 'center',
      justifyContent: 'center',
    },
    countDivider: { borderStartWidth: StyleSheet.hairlineWidth, borderStartColor: colors.borderDefault },
    countValue: { color: colors.textPrimary, fontSize: 16, fontWeight: '700' },
    countLabel: { color: colors.textSecondary, fontSize: 13, textAlign: 'center' },
    mutual: { color: colors.colorInfoText, fontSize: 13, fontWeight: '600' },
    actionBar: { gap: spacing.sm, flexWrap: 'wrap' },
    hint: { color: colors.textSecondary, fontSize: 12, textAlign: 'center', paddingHorizontal: spacing.lg, marginTop: spacing.xs },
  });
};
