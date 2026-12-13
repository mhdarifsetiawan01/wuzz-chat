/**
 * WuzzChat Call Context & Provider
 * Global state machine and lifecycle manager for 1-on-1 WebRTC audio calls in Mobile.
 * Reference: docs/plans/active/DECISION_LOG.md DEC-M28, DEC-M29, DEC-M30, DEC-M31
 */

import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from 'react';
import { useAuth } from './AuthContext';
import {
  CallSession,
  CallStatus,
  ConnectionState,
  WebRTCAudioSession,
  callAudioManager,
  callForegroundService,
  websocketClient,
  notificationService,
  LocalCallRecord,
  saveCallRecord,
  getCallHistory,
  clearCallHistory as clearCallHistoryStorage,
  deleteCallRecord as deleteCallRecordStorage,
} from '../services';
import { startDirectChat } from '../api/users';
import { fetchIceServers } from '../services/webrtcService';
import { OutgoingIceBuffer } from '../utils/iceCandidateBuffer';
import { MediaStateTracker } from '../utils/mediaStateTracker';
import {
  buildForegroundCallSyncKey,
  computeElapsedCallSeconds,
  formatOngoingCallStatus,
  shouldRejoinCallRoomOnWsReconnect,
  shouldRunForegroundCallService,
} from '../utils/callLifecycle';
import { logBreadcrumb, recordNonFatal, setCrashAttributes } from '../services/crashReporting';
import { showAlert } from '../services/dialog';

interface CallContextType {
  activeCall: CallSession | null;
  callDuration: number;
  isMuted: boolean;
  isSpeaker: boolean;
  callHistory: LocalCallRecord[];
  isLoadingHistory: boolean;
  refreshCallHistory: () => Promise<void>;
  deleteCallRecord: (recordId: string) => Promise<void>;
  clearAllCallHistory: () => Promise<void>;
  startCall: (
    roomId: string,
    peerId: string,
    peerNickname: string,
    peerAvatar?: string
  ) => Promise<boolean>;
  triggerIncomingCall: (callInfo: {
    room: string;
    peerId: string;
    peerNickname: string;
    peerAvatar?: string;
    sdp?: string | null;
  }) => void;
  acceptCall: () => Promise<void>;
  rejectCall: () => void;
  endCall: () => void;
  toggleMute: () => void;
  toggleSpeaker: () => void;
}

const CallContext = createContext<CallContextType | undefined>(undefined);

export const CallProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user } = useAuth();
  const [activeCall, setActiveCall] = useState<CallSession | null>(null);
  const [callDuration, setCallDuration] = useState<number>(0);
  const [isMuted, setIsMuted] = useState<boolean>(false);
  const [isSpeaker, setIsSpeaker] = useState<boolean>(false);
  const [callHistory, setCallHistory] = useState<LocalCallRecord[]>([]);
  const [isLoadingHistory, setIsLoadingHistory] = useState<boolean>(false);

  const activeCallRef = useRef<CallSession | null>(null);
  activeCallRef.current = activeCall;

  const callDurationRef = useRef<number>(0);
  callDurationRef.current = callDuration;

  const loggedCallIdRef = useRef<string | null>(null);

  const webrtcSessionRef = useRef<WebRTCAudioSession | null>(null);
  const pendingOfferSdpRef = useRef<string | null>(null);
  const earlyIceCandidatesRef = useRef<string[]>([]);
  // Kandidat ICE penelepon ditahan sampai panggilan dijawab (penjawab baru masuk room saat angkat; lihat OutgoingIceBuffer).
  const outgoingIceRef = useRef<OutgoingIceBuffer>(new OutgoingIceBuffer());
  // Kandidat ICE penjawab ditahan sampai WebSocket benar-benar OPEN & joinRoom terkirim (mencegah gagal cold-start).
  const answerIceRef = useRef<OutgoingIceBuffer>(new OutgoingIceBuffer());
  const durationTimerRef = useRef<any>(null);
  const fgsStartedRef = useRef<boolean>(false);
  const fgsSessionGenRef = useRef<number>(0);
  const lastFgsSyncKeyRef = useRef<string | null>(null);
  const prevMediaStateRef = useRef<string | undefined>(undefined);
  const endCallRef = useRef<() => void>(() => {});

  // Load call history from SQLite
  const refreshCallHistory = useCallback(async () => {
    if (!user?.id) {
      setCallHistory([]);
      return;
    }
    setIsLoadingHistory(true);
    try {
      const records = await getCallHistory(user.id);
      setCallHistory(records);
    } catch (err) {
      console.warn('[CallContext] Failed to load call history:', err);
    } finally {
      setIsLoadingHistory(false);
    }
  }, [user?.id]);

  useEffect(() => {
    refreshCallHistory();
  }, [refreshCallHistory]);

  const deleteCallRecord = useCallback(async (recordId: string) => {
    await deleteCallRecordStorage(recordId);
    setCallHistory((prev) => prev.filter((r) => r.id !== recordId));
  }, []);

  const clearAllCallHistory = useCallback(async () => {
    if (!user?.id) return;
    await clearCallHistoryStorage(user.id);
    setCallHistory([]);
  }, [user?.id]);

  // Record call to local SQLite (Single Invocation Guard DEC-M33)
  const recordCallLog = useCallback(
    async (
      session: CallSession | null,
      finalStatus: string,
      durationOverride?: number
    ) => {
      if (!session || !user?.id) return;

      const sessionStartTime = session.startTime || 0;
      const callKey = `${session.room}_${session.isCaller ? 'out' : 'in'}_${sessionStartTime || session.peerId}`;
      if (loggedCallIdRef.current === callKey) {
        return;
      }
      loggedCallIdRef.current = callKey;

      let callType: 'incoming' | 'outgoing' | 'missed';
      if (session.isCaller) {
        callType = 'outgoing';
      } else if (session.status === 'connected' || finalStatus === 'completed') {
        callType = 'incoming';
      } else {
        callType = 'missed';
      }

      let finalDuration = 0;
      if (callType !== 'missed') {
        if (typeof durationOverride === 'number' && durationOverride > 0) {
          finalDuration = durationOverride;
        } else if (sessionStartTime > 0) {
          finalDuration = Math.max(0, Math.floor((Date.now() - sessionStartTime) / 1000));
        } else {
          finalDuration = callDurationRef.current;
        }
      }

      const record: LocalCallRecord = {
        id: `call_${Date.now()}_${Math.random().toString(36).substring(2, 8)}`,
        user_id: user.id,
        room_id: session.room,
        peer_id: session.peerId,
        peer_username: session.peerNickname,
        peer_display_name: session.peerNickname,
        call_type: callType,
        duration_seconds: finalDuration,
        created_at: sessionStartTime || Date.now(),
        status: finalStatus,
      };

      try {
        await saveCallRecord(record);
        setCallHistory((prev) => [record, ...prev.filter((r) => r.id !== record.id)]);
      } catch (e) {
        console.warn('[CallContext] Failed to save call record:', e);
      }
    },
    [user?.id]
  );

  // Clean up timer on unmount or call end
  const clearDurationTimer = useCallback(() => {
    if (durationTimerRef.current) {
      clearInterval(durationTimerRef.current);
      durationTimerRef.current = null;
    }
  }, []);

  // Update timer during connected call based on mediaConnectedAt (anti-reset saat media berkedip disconnected -> connected)
  useEffect(() => {
    if (activeCall?.status === 'connected' && activeCall?.mediaState === 'connected') {
      clearDurationTimer();
      const baseConnectedAt = activeCall.mediaConnectedAt || activeCall.startTime || Date.now();
      setCallDuration(computeElapsedCallSeconds(baseConnectedAt));
      durationTimerRef.current = setInterval(() => {
        setCallDuration(computeElapsedCallSeconds(baseConnectedAt));
      }, 1000);
    } else {
      clearDurationTimer();
      if (!activeCall || activeCall.status === 'idle' || activeCall.status === 'outgoing_calling' || activeCall.status === 'incoming_ringing') {
        setCallDuration(0);
      }
    }
    return () => clearDurationTimer();
  }, [
    activeCall?.status,
    activeCall?.mediaState,
    activeCall?.mediaConnectedAt,
    activeCall?.startTime,
    clearDurationTimer,
  ]);

  /**
   * Internal session cleanup helper
   */
  /**
   * Status jalur media berasal dari RTCPeerConnection.connectionState (MediaStateTracker), BUKAN dari sinyal call_answer:
   * timer dan label "tersambung" baru muncul bila media benar-benar tersambung. Batas 25 dtk setelah dijawab -> 'failed'.
   * Setiap perubahan dicatat sebagai breadcrumb Crashlytics; saat tersambung/gagal dikirim ringkasan diagnostik tanpa data pribadi.
   */
  const mediaTrackerRef = useRef<MediaStateTracker | null>(null);
  if (!mediaTrackerRef.current) {
    mediaTrackerRef.current = new MediaStateTracker((snapshot) => {
      setActiveCall((prev) =>
        prev
          ? { ...prev, mediaState: snapshot.state, mediaConnectedAt: snapshot.connectedAt ?? prev.mediaConnectedAt }
          : prev
      );
      logBreadcrumb(`call:media=${snapshot.state}`);
      if (snapshot.state === 'connected' || snapshot.state === 'failed') {
        const session = webrtcSessionRef.current;
        const msToConnect = mediaTrackerRef.current?.msToConnect;
        if (session) {
          session
            .collectDiagnostics()
            .then((diag) => {
              setCrashAttributes({
                ...diag,
                call_media: snapshot.state,
                call_ms_to_connect: msToConnect === undefined ? 'n/a' : String(msToConnect),
              });
              if (snapshot.state === 'failed') recordNonFatal(new Error('call_media_failed'), 'call_media');
            })
            .catch(() => {});
        }
      }
    });
  }

  const clearMediaTimeout = useCallback(() => {
    mediaTrackerRef.current?.reset();
  }, []);

  const handlePeerConnectionState = useCallback((state: string) => {
    mediaTrackerRef.current?.onPeerState(state);
  }, []);

  /** Dipanggil saat panggilan dijawab: media harus tersambung dalam 25 detik; bila tidak, UI menampilkan gagal. */
  const armMediaTimeout = useCallback(() => {
    mediaTrackerRef.current?.arm();
  }, []);

  const startForegroundCallGuarded = useCallback(
    (payload: { peerName: string; statusText: string; isSpeaker: boolean; connectedAtMs: number }) => {
      const gen = fgsSessionGenRef.current;
      lastFgsSyncKeyRef.current = buildForegroundCallSyncKey(payload);
      callForegroundService.startOngoingCall(payload).then((started) => {
        if (gen !== fgsSessionGenRef.current) {
          if (started) {
            callForegroundService.stopOngoingCall();
          }
          return;
        }
        fgsStartedRef.current = started;
      });
    },
    []
  );

  const cleanupCallSession = useCallback(() => {
    clearMediaTimeout();
    clearDurationTimer();
    fgsSessionGenRef.current += 1;
    fgsStartedRef.current = false;
    lastFgsSyncKeyRef.current = null;
    prevMediaStateRef.current = undefined;
    // endCallAudioSession() akan menjalankan setAudioModeAsync lalu stopOngoingCall() di finally
    // agar restoreAudioState() native menjadi penutup terakhir yang membersihkan routing audio global.
    callAudioManager.endCallAudioSession();
    if (webrtcSessionRef.current) {
      webrtcSessionRef.current.cleanup();
      webrtcSessionRef.current = null;
    }
    pendingOfferSdpRef.current = null;
    earlyIceCandidatesRef.current = [];
    outgoingIceRef.current.reset();
    answerIceRef.current.reset();
    setIsMuted(false);
    setIsSpeaker(false);
  }, [clearDurationTimer, clearMediaTimeout]);

  /**
   * Start an outgoing 1-on-1 voice call
   * DEC-M34: Supports automatic room resolution if roomId is omitted or empty.
   */
  const startCall = useCallback(
    async (
      roomId: string,
      peerId: string,
      peerNickname: string,
      peerAvatar?: string
    ): Promise<boolean> => {
      // 1. Validate permissions
      const hasPermission = await callAudioManager.requestMicrophonePermission();
      if (!hasPermission) {
        showAlert(
          'Izin Mikrofon Diperlukan',
          'WuzzChat membutuhkan izin akses mikrofon untuk melakukan panggilan suara. Silakan izinkan di pengaturan perangkat.'
        );
        return false;
      }

      // 2. Clean previous state if any
      cleanupCallSession();
      loggedCallIdRef.current = null;

      // Auto-resolve room ID if empty, with resilient room vs user ID detection
      let targetRoomId = roomId;
      let effectivePeerId = peerId;

      if (!targetRoomId) {
        if (effectivePeerId && (effectivePeerId.startsWith('conv_') || effectivePeerId.startsWith('dm_'))) {
          // Backward compatibility: If peerId was accidentally stored as roomId in past bugged sessions
          targetRoomId = effectivePeerId;
        } else if (effectivePeerId) {
          try {
            const directRes = await startDirectChat(effectivePeerId);
            if (directRes?.room_id) {
              targetRoomId = directRes.room_id;
            } else {
              throw new Error('No room_id returned from startDirectChat');
            }
          } catch (err: any) {
            console.error('[CallContext] Failed to resolve room for call:', err);
            showAlert('Gagal Memulai Panggilan', 'Tidak dapat membuat sesi percakapan dengan kontak.');
            return false;
          }
        }
      }

      if (!targetRoomId) {
        showAlert('Gagal Memulai Panggilan', 'Identitas percakapan tidak valid.');
        return false;
      }

      // Ensure socket is active before initiating signaling
      try {
        await websocketClient.ensureConnected(4000);
      } catch (wsErr) {
        console.warn('[CallContext] ensureConnected warning before startCall:', wsErr);
      }

      // Register presence in room on Hub so signaling events are properly routed
      websocketClient.joinRoom(targetRoomId);

      const newCall: CallSession = {
        room: targetRoomId,
        peerId: effectivePeerId,
        peerNickname,
        peerAvatar,
        mediaType: 'audio',
        isCaller: true,
        status: 'outgoing_calling',
        isMuted: false,
        isSpeaker: false,
      };

      setActiveCall(newCall);
      // Mulai Android Ongoing Call Foreground Service segera saat masih di foreground dan izin mic sudah granted
      startForegroundCallGuarded({
        peerName: peerNickname,
        statusText: formatOngoingCallStatus('outgoing_calling', undefined),
        isSpeaker: false,
        connectedAtMs: 0,
      });
      callAudioManager.playOutgoingRingback();

      // 3. Initialize WebRTC session
      // FIX-C: Pass onRemoteStream callback agar remote audio track terhubung ke native audio output.
      // Tanpa callback ini, suara dari peer tidak akan terdengar meskipun WebRTC connected.
      const iceConfig = await fetchIceServers();
      const session = new WebRTCAudioSession(
        (state) => {
          console.log('[CallContext] PeerConnection state (caller):', state);
          handlePeerConnectionState(state);
        },
        (stream) => {
          console.log('[CallContext] Remote audio stream received (caller), activating native audio...');
          callAudioManager.activateRemoteAudioStream(stream);
        },
        iceConfig
      );
      webrtcSessionRef.current = session;

      try {
        outgoingIceRef.current.reset();
        mediaTrackerRef.current?.reset();
        const offerSdp = await session.createOffer((candidateJson) => {
          outgoingIceRef.current.submit(candidateJson, (c) => websocketClient.sendIceCandidate(targetRoomId, c));
        });

        // 4. Send SDP Offer via WebSocket signaling
        websocketClient.sendCallOffer(targetRoomId, offerSdp, effectivePeerId);
        return true;
      } catch (err) {
        console.error('[CallContext] Failed to start call:', err);
        recordCallLog(newCall, 'failed', 0);
        cleanupCallSession();
        setActiveCall({ ...newCall, status: 'ended' });
        setTimeout(() => setActiveCall(null), 1500);
        return false;
      }
    },
    [cleanupCallSession, recordCallLog, handlePeerConnectionState]
  );

  /**
   * Trigger incoming call from notification / external event (cold-start / background push)
   */
  const triggerIncomingCall = useCallback(
    (callInfo: {
      room: string;
      peerId: string;
      peerNickname: string;
      peerAvatar?: string;
      sdp?: string | null;
    }) => {
      // Abaikan panggilan masuk jika diinisiasi oleh akun sendiri
      if (
        callInfo.peerId &&
        user?.id &&
        (callInfo.peerId === user.id ||
          callInfo.peerId === user.username ||
          (user.username && callInfo.peerNickname === user.username))
      ) {
        console.log('[CallContext] Mengabaikan triggerIncomingCall dari akun sendiri');
        return;
      }

      const current = activeCallRef.current;
      if (current && current.status !== 'idle' && current.status !== 'ended') {
        return;
      }

      loggedCallIdRef.current = null;
      if (callInfo.sdp) {
        pendingOfferSdpRef.current = callInfo.sdp;
      }
      setActiveCall({
        room: callInfo.room,
        peerId: callInfo.peerId || 'Peer',
        peerNickname: callInfo.peerNickname || 'Pengguna WuzzChat',
        peerAvatar: callInfo.peerAvatar,
        mediaType: 'audio',
        isCaller: false,
        status: 'incoming_ringing',
        isMuted: false,
        isSpeaker: false,
      });

      callAudioManager.playIncomingRingtone();
    },
    []
  );

  /**
   * Accept an incoming voice call
   */
  const acceptCall = useCallback(async () => {
    const current = activeCallRef.current;
    if (!current || current.status !== 'incoming_ringing') return;

    // 1. Validate permissions
    const hasPermission = await callAudioManager.requestMicrophonePermission();
    if (!hasPermission) {
      showAlert(
        'Izin Mikrofon Diperlukan',
        'WuzzChat membutuhkan izin akses mikrofon untuk menjawab panggilan suara.'
      );
      rejectCall();
      return;
    }

    callAudioManager.stopAllCallTones();
    setActiveCall((prev) => (prev ? { ...prev, status: 'connecting' } : null));
    // Mulai Android Ongoing Call Foreground Service saat pengguna menekan Angkat (foreground + izin mic granted)
    startForegroundCallGuarded({
      peerName: current.peerNickname,
      statusText: formatOngoingCallStatus('connecting', undefined),
      isSpeaker,
      connectedAtMs: 0,
    });

    const isAcceptStillValid = () =>
      activeCallRef.current?.room === current.room &&
      activeCallRef.current?.status === 'connecting';

    // FIX-C: Pass onRemoteStream callback agar remote audio track terhubung ke native audio output.
    const iceConfig = await fetchIceServers();
    if (!isAcceptStillValid()) {
      return;
    }

    const session = new WebRTCAudioSession(
      (state) => {
        console.log('[CallContext] PeerConnection state (callee):', state);
        handlePeerConnectionState(state);
      },
      (stream) => {
        console.log('[CallContext] Remote audio stream received (callee), activating native audio...');
        callAudioManager.activateRemoteAudioStream(stream);
      },
      iceConfig
    );
    webrtcSessionRef.current = session;

    try {
      answerIceRef.current.reset();
      const offerSdp = pendingOfferSdpRef.current || '';

      // Jalankan koneksi WebSocket dan pembuatan SDP Answer secara paralel:
      // kandidat ICE penjawab ditahan di answerIceRef sampai WS benar-benar OPEN dan joinRoom terkirim.
      const wsReadyPromise = websocketClient.ensureConnected(6000);
      const answerSdpPromise = session.createAnswer(offerSdp, (candidateJson) => {
        answerIceRef.current.submit(candidateJson, (c) =>
          websocketClient.sendIceCandidate(current.room, c)
        );
      });

      const [wsConnected, answerSdp] = await Promise.all([wsReadyPromise, answerSdpPromise]);

      if (!isAcceptStillValid()) {
        session.cleanup();
        if (webrtcSessionRef.current === session) {
          webrtcSessionRef.current = null;
        }
        return;
      }

      if (!wsConnected) {
        throw new Error('WebSocket gagal tersambung saat menjawab panggilan');
      }

      // Kandidat penelepon yang tiba sebelum sesi ada (mis. saat mengambil ICE servers) harus diberikan ke sesi, bukan dibuang.
      const earlyCandidates = earlyIceCandidatesRef.current;
      earlyIceCandidatesRef.current = [];
      for (const candidate of earlyCandidates) {
        session.addIceCandidate(candidate).catch(() => {});
      }

      // WAJIB setelah WS OPEN: joinRoom diproses sinkron di backend sebelum call_answer,
      // sehingga ketika penelepon melepas OutgoingIceBuffer setelah menerima call_answer,
      // penjawab sudah terdaftar di room dan 100% kandidat ICE penelepon sampai.
      websocketClient.joinRoom(current.room);
      websocketClient.sendCallAnswer(current.room, answerSdp);
      answerIceRef.current.release((c) => websocketClient.sendIceCandidate(current.room, c));

      // Start Audio Session
      await callAudioManager.startCallAudioSession(isSpeaker);
      if (!isAcceptStillValid()) {
        cleanupCallSession();
        return;
      }

      setActiveCall((prev) =>
        prev
          ? {
              ...prev,
              status: 'connected',
              mediaState: prev.mediaState === 'connected' ? 'connected' : 'connecting',
              startTime: Date.now(),
            }
          : null
      );
      armMediaTimeout();
    } catch (err) {
      console.error('[CallContext] Failed to accept call:', err);
      recordCallLog(current, 'failed', 0);
      cleanupCallSession();
      setActiveCall((prev) => (prev ? { ...prev, status: 'ended' } : null));
      setTimeout(() => setActiveCall(null), 1500);
    }
  }, [cleanupCallSession, isSpeaker, recordCallLog, handlePeerConnectionState, armMediaTimeout]);

  /**
   * Reject incoming call
   */
  const rejectCall = useCallback(async () => {
    const current = activeCallRef.current;
    if (current) {
      try {
        await websocketClient.ensureConnected(3000);
      } catch (err) {
        console.warn('[CallContext] ensureConnected before reject failed:', err);
      }
      websocketClient.sendCallReject(current.room);
      recordCallLog(current, 'rejected', 0);
      notificationService.dismissNotification('call_' + current.room);
    }
    cleanupCallSession();
    setActiveCall((prev) => (prev ? { ...prev, status: 'ended' } : null));
    setTimeout(() => setActiveCall(null), 1000);
  }, [cleanupCallSession, recordCallLog]);

  /**
   * Hang up / End active or outgoing call
   */
  const endCall = useCallback(() => {
    const current = activeCallRef.current;
    if (current) {
      websocketClient.sendCallEnd(current.room);
      const finalStatus =
        current.status === 'connected'
          ? 'completed'
          : current.isCaller
          ? 'cancelled'
          : 'missed';
      recordCallLog(current, finalStatus, callDurationRef.current);
    }
    cleanupCallSession();
    setActiveCall((prev) => (prev ? { ...prev, status: 'ended' } : null));
    setTimeout(() => setActiveCall(null), 1000);
  }, [cleanupCallSession, recordCallLog]);
  endCallRef.current = endCall;

  // Sinkronkan status notifikasi Android OngoingCallService hanya saat transisi state bermakna (0 bridge spam)
  useEffect(() => {
    if (!activeCall || !shouldRunForegroundCallService(activeCall.status)) {
      if (fgsStartedRef.current) {
        fgsSessionGenRef.current += 1;
        callForegroundService.stopOngoingCall();
        fgsStartedRef.current = false;
        lastFgsSyncKeyRef.current = null;
      }
      return;
    }

    const payload = {
      peerName: activeCall.peerNickname,
      statusText: formatOngoingCallStatus(activeCall.status, activeCall.mediaState),
      isSpeaker,
      connectedAtMs: activeCall.mediaState === 'connected' ? activeCall.mediaConnectedAt || activeCall.startTime || 0 : 0,
    };
    const nextKey = buildForegroundCallSyncKey(payload);
    if (nextKey === lastFgsSyncKeyRef.current) return;

    if (!fgsStartedRef.current) {
      startForegroundCallGuarded(payload);
    } else {
      lastFgsSyncKeyRef.current = nextKey;
      callForegroundService.updateOngoingCall(payload);
    }
  }, [
    activeCall?.status,
    activeCall?.mediaState,
    activeCall?.peerNickname,
    activeCall?.mediaConnectedAt,
    activeCall?.startTime,
    isSpeaker,
    startForegroundCallGuarded,
  ]);

  // Re-assert AudioManager.MODE_IN_COMMUNICATION tepat 1x saat media WebRTC benar-benar tersambung
  // (mencegah Android 12-16 3-detik watchdog timeout bila negosiasi ICE butuh > 3 detik).
  useEffect(() => {
    const currentMedia = activeCall?.mediaState;
    if (
      activeCall?.status === 'connected' &&
      currentMedia === 'connected' &&
      prevMediaStateRef.current !== 'connected'
    ) {
      callForegroundService.setNativeSpeakerphone(isSpeaker);
    }
    prevMediaStateRef.current = currentMedia;
  }, [activeCall?.status, activeCall?.mediaState, isSpeaker]);

  // Dengarkan tombol "Tutup Panggilan" dari notifikasi Android OngoingCallService
  useEffect(() => {
    const unsubscribe = callForegroundService.onHangupFromNotification(() => {
      if (activeCallRef.current && activeCallRef.current.status !== 'ended') {
        endCallRef.current();
      }
    });
    return () => {
      unsubscribe();
      callForegroundService.stopOngoingCall();
    };
  }, []);

  // Re-join room panggilan bila WebSocket sempat putus lalu menyambung ulang di tengah panggilan
  useEffect(() => {
    let prevWsState: ConnectionState | null = null;
    const unsubscribe = websocketClient.onStateChange((nextState) => {
      const roomToRejoin = shouldRejoinCallRoomOnWsReconnect(
        prevWsState,
        nextState,
        activeCallRef.current
      );
      prevWsState = nextState;
      if (roomToRejoin) {
        console.log('[CallContext] WebSocket reconnected during active call, rejoining room');
        websocketClient.joinRoom(roomToRejoin);
      }
    });
    return () => unsubscribe();
  }, []);

  /**
   * Toggle Microphone Mute
   */
  const toggleMute = useCallback(() => {
    const nextMuted = !isMuted;
    setIsMuted(nextMuted);
    if (webrtcSessionRef.current) {
      webrtcSessionRef.current.setMute(nextMuted);
    }
  }, [isMuted]);

  /**
   * Toggle Speakerphone vs Earpiece
   */
  const toggleSpeaker = useCallback(() => {
    const nextSpeaker = !isSpeaker;
    setIsSpeaker(nextSpeaker);
    callAudioManager.setSpeakerphone(nextSpeaker);
  }, [isSpeaker]);

  /**
   * Subscribe to WebSocket Signaling Events
   */
  useEffect(() => {
    const unsubOffer = websocketClient.on('call_offer', (msg: any) => {
      // Abaikan panggilan masuk jika diinisiasi oleh akun sendiri (misal dari device lain milik user yang sama)
      if (
        msg.from &&
        user?.id &&
        (msg.from === user.id ||
          msg.from === user.username ||
          (user.username && msg.nickname === user.username))
      ) {
        console.log('[CallContext] Mengabaikan call_offer dari akun sendiri:', msg.from);
        return;
      }

      const current = activeCallRef.current;
      if (current && current.status !== 'idle' && current.status !== 'ended') {
        // Already in a call: send busy signal back
        websocketClient.sendCallBusy(msg.room || '');
        return;
      }

      loggedCallIdRef.current = null;
      pendingOfferSdpRef.current = msg.sdp || null;
      setActiveCall({
        room: msg.room || '',
        peerId: msg.from || msg.nickname || 'Peer',
        peerNickname: msg.nickname || 'Pengguna WuzzChat',
        mediaType: 'audio',
        isCaller: false,
        status: 'incoming_ringing',
        isMuted: false,
        isSpeaker: false,
      });

      callAudioManager.playIncomingRingtone();
    });

    const unsubAnswer = websocketClient.on('call_answer', (msg: any) => {
      const current = activeCallRef.current;
      if (current && current.isCaller) {
        callAudioManager.stopAllCallTones();
        if (msg.sdp && webrtcSessionRef.current) {
          webrtcSessionRef.current.handleAnswer(msg.sdp).catch((err) => {
            console.warn('[CallContext] Error handling remote answer SDP:', err);
          });
        }

        // Penjawab sudah masuk room: kirim semua kandidat yang tertahan selama berdering.
        outgoingIceRef.current.release((c) => websocketClient.sendIceCandidate(current.room, c));

        callAudioManager.startCallAudioSession(isSpeaker);
        setActiveCall((prev) =>
          prev
            ? {
                ...prev,
                status: 'connected',
                mediaState: prev.mediaState === 'connected' ? 'connected' : 'connecting',
                startTime: Date.now(),
              }
            : null
        );
        armMediaTimeout();
      } else if (current && !current.isCaller && current.status === 'incoming_ringing') {
        // Panggilan telah dijawab di perangkat lain milik akun yang sama
        callAudioManager.stopAllCallTones();
        cleanupCallSession();
        notificationService.dismissNotification('call_' + current.room);
        setActiveCall(null);
      }
    });

    const unsubCandidate = websocketClient.on('ice_candidate', (msg: any) => {
      if (msg.candidate) {
        if (webrtcSessionRef.current) {
          webrtcSessionRef.current.addIceCandidate(msg.candidate).catch(() => {});
        } else {
          earlyIceCandidatesRef.current.push(msg.candidate);
        }
      }
    });

    const unsubReject = websocketClient.on('call_reject', (msg?: any) => {
      const current = activeCallRef.current;
      const reason = msg?.content || '';
      if (current) {
        // Jika panggilan sudah aktif terhubung, abaikan reject terlambat dari perangkat lain
        if (current.status === 'connected') {
          console.log('[CallContext] Mengabaikan call_reject karena panggilan sudah aktif (connected)');
          return;
        }
        recordCallLog(current, 'rejected', 0);
      }
      cleanupCallSession();
      setActiveCall((prev) => (prev ? {
        ...prev,
        status: 'ended',
        endReason: reason || 'Panggilan Ditolak',
      } : null));
      setTimeout(() => setActiveCall(null), 2500);
    });

    const unsubEnd = websocketClient.on('call_end', () => {
      const current = activeCallRef.current;
      if (current) {
        const finalStatus =
          current.status === 'connected'
            ? 'completed'
            : current.isCaller
            ? 'cancelled'
            : 'missed';
        recordCallLog(current, finalStatus, callDurationRef.current);
      }
      cleanupCallSession();
      setActiveCall((prev) => (prev ? { ...prev, status: 'ended' } : null));
      setTimeout(() => setActiveCall(null), 1200);
    });

    const unsubBusy = websocketClient.on('call_busy', () => {
      const current = activeCallRef.current;
      if (current) {
        recordCallLog(current, 'busy', 0);
      }
      cleanupCallSession();
      setActiveCall((prev) => (prev ? { ...prev, status: 'ended' } : null));
      showAlert('Pengguna Sedang Sibuk', 'Kontak sedang berada dalam panggilan lain.');
      setTimeout(() => setActiveCall(null), 1500);
    });

    return () => {
      unsubOffer();
      unsubAnswer();
      unsubCandidate();
      unsubReject();
      unsubEnd();
      unsubBusy();
    };
  }, [cleanupCallSession, isSpeaker, recordCallLog, armMediaTimeout]);

  return (
    <CallContext.Provider
      value={{
        activeCall,
        callDuration,
        isMuted,
        isSpeaker,
        callHistory,
        isLoadingHistory,
        refreshCallHistory,
        deleteCallRecord,
        clearAllCallHistory,
        startCall,
        triggerIncomingCall,
        acceptCall,
        rejectCall,
        endCall,
        toggleMute,
        toggleSpeaker,
      }}
    >
      {children}
    </CallContext.Provider>
  );
};

export const useCall = (): CallContextType => {
  const context = useContext(CallContext);
  if (!context) {
    throw new Error('useCall must be used within a CallProvider');
  }
  return context;
};
