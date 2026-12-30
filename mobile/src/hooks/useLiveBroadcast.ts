import { useEffect, useRef, useState } from 'react';
import { AppState, Platform } from 'react-native';
import { tStatic } from '../i18n/translate';
import { getUserErrorMessage } from '../utils/errorNormalizer';
import { liveForegroundService } from '../services/liveForegroundService';
import {
  requireLiveMediaPermissions,
  showLivePermissionFailure,
  verifyLiveMediaPermissions,
} from '../services/liveMediaPermissions';

/** Server permission controls eligibility. Media stays off until local permission and native startup both succeed. */
export function useLiveBroadcast(sessionId: string | undefined, title: string, isHost: boolean) {
  const [ready, setReady] = useState<string>();
  const [failure, setFailure] = useState<{ sessionId: string; message: string }>();
  const [retryCount, setRetryCount] = useState(0);
  const currentSession = useRef(sessionId);
  currentSession.current = sessionId;

  useEffect(() => {
    if (!sessionId) {
      setReady(undefined);
      setFailure(undefined);
      return;
    }

    let cancelled = false;
    let checking = false;
    let serviceStarted = false;
    setReady(undefined);
    setFailure(undefined);

    const prepare = async () => {
      if (checking || AppState.currentState !== 'active') return;
      checking = true;
      setReady(undefined);
      try {
        await verifyLiveMediaPermissions();
        if (cancelled || AppState.currentState !== 'active') return;
        if (Platform.OS === 'android' && !serviceStarted) {
          serviceStarted = await liveForegroundService.startLiveBroadcast(title, isHost);
          if (!serviceStarted) throw new Error(tStatic('live.broadcast.unavailable'));
        }
        if (!cancelled) {
          setFailure(undefined);
          setReady(sessionId);
        }
      } catch (error) {
        if (cancelled) return;
        if (serviceStarted) {
          liveForegroundService.stopLiveBroadcast();
          serviceStarted = false;
        }
        setFailure({
          sessionId,
          message: getUserErrorMessage(error, tStatic('live.broadcast.unavailable')),
        });
      } finally {
        checking = false;
      }
    };

    void prepare();
    const listener = AppState.addEventListener('change', state => {
      if (state === 'active') void prepare();
    });
    return () => {
      cancelled = true;
      listener.remove();
      if (Platform.OS === 'android') liveForegroundService.stopLiveBroadcast();
    };
  }, [sessionId, title, isHost, retryCount]);

  const retry = async () => {
    try {
      await requireLiveMediaPermissions();
      if (sessionId === currentSession.current) setRetryCount(count => count + 1);
    } catch (error) {
      if (sessionId === currentSession.current) showLivePermissionFailure(error);
    }
  };

  return {
    canPublish: Boolean(sessionId && ready === sessionId),
    broadcastError: failure?.sessionId === sessionId ? failure?.message : undefined,
    retry,
  };
}
