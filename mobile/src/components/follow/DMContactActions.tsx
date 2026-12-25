import React, { useRef, useState } from 'react';
import { followsApi } from '../../api/follows';
import { useFollowResource } from '../../hooks/useFollowResource';
import { invalidateContacts } from '../../utils/followState';
import { useI18n } from '../../i18n';
import { showAlert } from '../../services/dialog';
import { GroupedRow, GroupedSection } from '../ui/GroupedList';
import { FollowFeedback } from './FollowFeedback';

export function DMContactActions({ room, clear, onCleared }: { room: string; clear: () => Promise<void>; onCleared: () => void }) {
  const { t } = useI18n();
  const session = useFollowResource(`dm-actions:${room}`, async () => true);
  const [busy, setBusy] = useState(false);
  const lock = useRef(false);
  const [error, setError] = useState<unknown>(null);
  const act = async (revoke: boolean) => {
    if (lock.current || !session.isCurrent()) return;
    lock.current = true; setBusy(true); setError(null);
    try {
      if (revoke) await followsApi.revokeReply(room, session.options);
      else await clear();
      if (session.isCurrent() && !revoke) onCleared();
    } catch (failure) { if (session.isCurrent()) setError(failure); }
    finally { lock.current = false; if (session.isCurrent()) { setBusy(false); invalidateContacts(); } }
  };
  const confirm = (revoke: boolean) => showAlert(t(revoke ? 'follow.revoke' : 'follow.deleteChat'), t(revoke ? 'follow.revokeHint' : 'follow.deleteHint'), [
    { text: t('follow.cancelAction'), style: 'cancel' },
    { text: t('follow.confirm'), style: 'destructive', onPress: () => act(revoke) },
  ]);
  return <>
    <GroupedSection>
      <GroupedRow icon="close" title={t('follow.deleteChat')} onPress={() => confirm(false)} disabled={busy} destructive />
      <GroupedRow icon="lock" title={t('follow.revoke')} onPress={() => confirm(true)} disabled={busy} isLoading={busy} isLast />
    </GroupedSection>
    <FollowFeedback error={error} retry={() => { setError(null); void session.refresh(); }} />
  </>;
}
