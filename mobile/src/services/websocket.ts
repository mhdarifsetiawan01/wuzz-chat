/**
 * WuzzChat WebSocket Client Singleton
 * Connects to Go Backend WebSocket Hub (RFC 6455).
 * Implements Exponential Backoff Reconnect & Close Code 4001 Terminal Guard.
 * Reference: docs/MOBILE_INTEGRATION_GUIDE.md Section 2B & 2C.
 */

import { AppState, AppStateStatus, Platform } from 'react-native';
import {
  BACKGROUND_IDLE_DISCONNECT_MS,
  getCurrentMediaActivitySnapshot,
  shouldDisconnectInBackground,
  shouldLeaveRoomNow,
} from '../utils/wsBackgroundPolicy';
import { getBaseWsUrl } from '../api/config';
import { APP_CHANNEL, getAppVersionInfo, notifyForceUpdateRequired } from '../utils/appVersion';
import { isLinkRequiredClose, notifyGoogleLinkRequired } from '../utils/linkFrozen';
import { isSuspendedClose, notifyAccountSuspended } from '../utils/accountSuspended';
import { appConfigStore } from './appConfigStore';
import { maintenanceStore } from './maintenanceStore';

export type ConnectionState = 'disconnected' | 'connecting' | 'connected' | 'reconnecting' | 'terminated';

export type WebSocketEventListener = (data: any) => void;
export type SessionReplacedCallback = (reason: string) => void;

export interface SendMediaOptions {
  media_url?: string;
  media_type?: string;
  file_name?: string;
  file_size?: number;
}

export interface SendReplyOptions {
  id: string;
  nickname?: string;
  content?: string;
  media_url?: string;
  media_type?: string;
}

class WebSocketClient {
  private ws: WebSocket | null = null;
  private token: string | null = null;
  private deviceId: string | null = null;

  private state: ConnectionState = 'disconnected';
  private reconnectAttempt = 0;
  private reconnectTimer: any = null;
  private isExplicitlyClosed = false;
  private isBackgroundIdle = false;
  private currentRoomId: string | null = null;
  private bgIdleTimer: ReturnType<typeof setTimeout> | null = null;
  public destroyed = false;
  private isTerminated = false;

  private listeners: Map<string, Set<WebSocketEventListener>> = new Map();
  private stateChangeListeners: Set<(state: ConnectionState) => void> = new Set();
  private sessionReplacedHandler: SessionReplacedCallback | null = null;
  private appStateSub: { remove: () => void } | null = null;
  private maintenanceSub: (() => void) | null = null;

  private readonly INITIAL_RECONNECT_DELAY_MS = 1000;
  private readonly MAX_RECONNECT_DELAY_MS = 30000;

  private clearBackgroundIdleTimer(): void {
    if (this.bgIdleTimer) {
      clearTimeout(this.bgIdleTimer);
      this.bgIdleTimer = null;
    }
  }

  private ensureAppStateListener(): void {
    if (this.appStateSub) return;
    try {
      this.appStateSub = AppState.addEventListener('change', (nextState: AppStateStatus) => {
        if (nextState === 'background') {
          if (this.isExplicitlyClosed || this.isTerminated || this.destroyed) return;
          const media = getCurrentMediaActivitySnapshot();
          if (shouldLeaveRoomNow(this.currentRoomId, media) && this.currentRoomId) {
            this.leaveRoom(this.currentRoomId);
          }
          this.clearBackgroundIdleTimer();
          this.bgIdleTimer = setTimeout(() => {
            this.bgIdleTimer = null;
            const okToClose = shouldDisconnectInBackground({
              appState: AppState.currentState,
              isExplicitlyClosed: this.isExplicitlyClosed,
              isTerminated: this.isTerminated,
              destroyed: this.destroyed,
              media: getCurrentMediaActivitySnapshot(),
            });
            if (!okToClose) return;
            this.isBackgroundIdle = true;
            this.clearReconnectTimer();
            if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
              const closingWs = this.ws;
              this.ws = null;
              this.setState('disconnected');
              try {
                console.log('[WS] Background idle timeout: closing socket cleanly for FCM push mode');
                closingWs.close(1000, 'BACKGROUND_IDLE');
              } catch {
                // ignore close errors
              }
            }
          }, BACKGROUND_IDLE_DISCONNECT_MS);
          return;
        }

        if (nextState !== 'active') return;
        this.clearBackgroundIdleTimer();
        this.isBackgroundIdle = false;
        if (this.isExplicitlyClosed || this.isTerminated || this.destroyed) return;
        if (!this.token || !this.deviceId) return;
        if (!this.ws || (this.ws.readyState !== WebSocket.OPEN && this.ws.readyState !== WebSocket.CONNECTING)) {
          console.log('[WS] App foreground resume: reconnecting immediately');
          this.reconnectAttempt = 0;
          this.clearReconnectTimer();
          this.initSocket();
        }
      });
    } catch {
      // Abaikan pada lingkungan non-RN / unit test
    }
  }

  /**
   * Register callback when Close Code 4001: SESSION_REPLACED is triggered.
   */
  public onSessionReplaced(handler: SessionReplacedCallback): void {
    this.sessionReplacedHandler = handler;
  }

  /**
   * Subscribe to connection state changes.
   */
  public onStateChange(listener: (state: ConnectionState) => void): () => void {
    this.stateChangeListeners.add(listener);
    listener(this.state);
    return () => {
      this.stateChangeListeners.delete(listener);
    };
  }

  private setState(newState: ConnectionState) {
    this.state = newState;
    this.stateChangeListeners.forEach((listener) => listener(newState));
  }

  public getState(): ConnectionState {
    return this.state;
  }

  /**
   * Terminal Session Replacement Handler (Single Active Device Guard)
   * Idempotently terminates reconnection, notifies UI, and broadcasts event.
   */
  public handleSessionReplaced(reason: string): void {
    if (this.isTerminated || this.destroyed) {
      return;
    }

    console.warn('[WS] Terminal Session Replaced Guard triggered:', reason);
    this.isTerminated = true;
    this.destroyed = true;
    this.clearReconnectTimer();
    this.setState('terminated');

    // Safely close socket if still connecting or open
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      try {
        this.ws.close(4001, reason);
      } catch {
        // Ignore errors on socket close
      }
      this.ws = null;
    }

    // Trigger dedicated sessionReplacedHandler
    if (this.sessionReplacedHandler) {
      this.sessionReplacedHandler(reason);
    }

    // Broadcast to type-specific 'session_replaced' and 'SESSION_REPLACED' listeners
    const payload = {
      type: 'session_replaced',
      reason,
      content: reason,
      timestamp: new Date().toISOString(),
    };

    const sessionListeners = this.listeners.get('session_replaced');
    if (sessionListeners) {
      sessionListeners.forEach((fn) => fn(payload));
    }
    const sessionCapListeners = this.listeners.get('SESSION_REPLACED');
    if (sessionCapListeners) {
      sessionCapListeners.forEach((fn) => fn(payload));
    }
  }

  /**
   * Ganti token untuk reconnect berikutnya (hasil refresh) tanpa memutus koneksi yang sedang berjalan.
   */
  public updateToken(token: string): void {
    this.token = token;
  }

  /**
   * Connect to WebSocket with token & device_id.
   */
  public connect(token: string, deviceId: string): void {
    if (this.isTerminated || this.destroyed) {
      console.warn('[WS] Client has been terminated due to session replacement. Reset before reconnecting.');
      return;
    }

    this.token = token;
    this.deviceId = deviceId;
    this.isExplicitlyClosed = false;
    this.isBackgroundIdle = false;
    this.clearBackgroundIdleTimer();
    this.clearReconnectTimer();
    this.ensureAppStateListener();
    this.maintenanceSub ??= maintenanceStore.subscribe(() => {
      if (maintenanceStore.getSnapshot()) {
        this.clearReconnectTimer();
      } else if (AppState.currentState === 'active') {
        this.reconnectAttempt = 0;
        this.initSocket();
      }
    });

    this.initSocket();
  }

  private initSocket(): void {
    if (!this.token || !this.deviceId || this.isExplicitlyClosed || this.isTerminated || this.destroyed) {
      return;
    }
    if (maintenanceStore.getSnapshot()) return;

    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return;
    }

    this.setState(this.reconnectAttempt > 0 ? 'reconnecting' : 'connecting');

    const baseUrl = getBaseWsUrl();
    const appInfo = getAppVersionInfo();
    const wsUrl = `${baseUrl}?token=${encodeURIComponent(this.token)}&device_id=${encodeURIComponent(this.deviceId)}&platform=${Platform.OS === 'ios' ? 'ios' : 'android'}&name=${encodeURIComponent(Platform.OS === 'ios' ? 'Aplikasi WuzzChat di iOS' : 'Aplikasi WuzzChat di Android')}&app_version=${encodeURIComponent(appInfo.version)}&app_build=${encodeURIComponent(String(appInfo.buildNumber))}&app_channel=${APP_CHANNEL}`;

    const originHeader = baseUrl.includes('localhost') || baseUrl.includes('10.0.2.2')
      ? 'http://localhost:3000'
      : 'https://chat.wuzzhub.id';

    try {
      const ws = new (WebSocket as any)(wsUrl, undefined, {
        headers: {
          Origin: originHeader,
        },
      }) as WebSocket;
      this.ws = ws;

      ws.onopen = () => {
        if (this.ws !== ws) return;
        console.log('[WS] Connected successfully to WuzzChat Hub');
        this.reconnectAttempt = 0;
        this.clearReconnectTimer();
        this.setState('connected');
        void appConfigStore.probe();
      };

      ws.onmessage = (event) => {
        if (this.ws !== ws) return;
        try {
          const parsed = JSON.parse(event.data);
          this.dispatchMessage(parsed);
        } catch {
          console.warn('[WS] Non-JSON payload received:', event.data);
        }
      };

      ws.onerror = (error) => {
        if (this.ws !== ws) return;
        console.log('[WS] Socket error encountered:', error);
      };

      ws.onclose = (event) => {
        if (this.ws !== ws) return;
        this.ws = null;
        console.log(`[WS] Socket closed with code ${event.code}, reason: "${event.reason}"`);

        // Penangguhan moderator (kode 4004, atau 4001 dari server lama dengan alasan ACCOUNT_SUSPENDED). Wajib diperiksa SEBELUM
        // cabang SESSION_REPLACED di bawah: cabang itu menghapus kunci E2EE dan data lokal. Terminal: tidak menyambung ulang.
        if (isSuspendedClose(event.code, event.reason)) {
          console.warn('[WS] Terminal Close Code 4004 (ACCOUNT_SUSPENDED): akun ditangguhkan.');
          this.isTerminated = true;
          this.destroyed = true;
          this.setState('terminated');
          this.clearReconnectTimer();
          notifyAccountSuspended();
          return;
        }

        // Close Code 4001: SESSION_REPLACED (MANDATORY TERMINAL GUARD)
        if (event.code === 4001 || event.reason?.includes('SESSION_REPLACED') || event.reason?.includes('DEVICE_KICKED')) {
          console.warn(`[WS] Terminal Close Code ${event.code} received: Account opened on another device.`);
          const reason = event.reason || 'Sesi Anda telah digantikan oleh login di perangkat baru.';
          this.handleSessionReplaced(reason);
          return;
        }

        // Close Code 4003 + alasan GOOGLE_LINK_REQUIRED: akun dibekukan (belum menautkan Google setelah batas waktu).
        // Dibedakan dari 4003 DEVICE_MISMATCH lewat alasan; keduanya terminal (tidak menyambung ulang).
        if (isLinkRequiredClose(event.code, event.reason)) {
          console.warn('[WS] Terminal Close Code 4003 (GOOGLE_LINK_REQUIRED): akun dibekukan.');
          this.isTerminated = true;
          this.destroyed = true;
          this.setState('terminated');
          this.clearReconnectTimer();
          notifyGoogleLinkRequired();
          return;
        }

        // Close Code 4003: DEVICE_MISMATCH
        if (event.code === 4003) {
          console.warn('[WS] Terminal Close Code 4003 received: Device mismatch.');
          this.isTerminated = true;
          this.destroyed = true;
          this.setState('terminated');
          this.clearReconnectTimer();
          return;
        }

        if (event.code === 4426) {
          console.warn('[WS] Terminal Close Code 4426 received: App update required.');
          this.isTerminated = true;
          this.destroyed = true;
          this.setState('terminated');
          this.clearReconnectTimer();
          notifyForceUpdateRequired({
            error: 'APP_UPDATE_REQUIRED',
            message: event.reason || 'Versi aplikasi Anda sudah tidak didukung. Silakan perbarui aplikasi untuk melanjutkan.',
          });
          return;
        }

        this.setState('disconnected');
        if (event.code === 1013 && event.reason === 'MAINTENANCE_MODE') {
          // Probe immediately to identify the mode and obtain the server retry interval.
          void appConfigStore.refresh(true);
        }

        // Automatically reconnect with exponential backoff if not closed voluntarily or parked for background idle
        if (!this.isExplicitlyClosed && !this.isBackgroundIdle && !this.isTerminated && !this.destroyed) {
          void appConfigStore.probe();
          this.scheduleReconnect();
        }
      };
    } catch (err) {
      console.error('[WS] Failed to instantiate WebSocket:', err);
      void appConfigStore.probe();
      this.scheduleReconnect();
    }
  }

  private scheduleReconnect(): void {
    if (this.isExplicitlyClosed || this.isBackgroundIdle || this.isTerminated || this.destroyed || maintenanceStore.getSnapshot()) return;

    this.clearReconnectTimer();

    // Exponential backoff: 1s, 2s, 4s, 8s, 16s, up to 30s
    const backoff = Math.min(
      this.INITIAL_RECONNECT_DELAY_MS * Math.pow(2, this.reconnectAttempt),
      this.MAX_RECONNECT_DELAY_MS
    );
    this.reconnectAttempt++;

    console.log(`[WS] Scheduling reconnect attempt #${this.reconnectAttempt} in ${backoff}ms`);
    this.setState('reconnecting');

    this.reconnectTimer = setTimeout(() => {
      this.initSocket();
    }, backoff);
  }

  private clearReconnectTimer(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
  }

  /**
   * Send JSON payload through WebSocket
   */
  public send(payload: any): boolean {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      try {
        this.ws.send(typeof payload === 'string' ? payload : JSON.stringify(payload));
        return true;
      } catch (err) {
        console.warn('[WS] Failed to send payload over socket:', err);
        return false;
      }
    }
    console.warn('[WS] Cannot send message, socket not open');
    return false;
  }

  /**
   * Helper to wait until WebSocket is in OPEN state, useful during cold-start, incoming call wake, or rapid actions.
   * Jika socket sedang diparkir oleh background idle, segera bangunkan koneksi tanpa menunggu AppState event.
   */
  public async ensureConnected(timeoutMs = 5000): Promise<boolean> {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) return true;
    if (
      (this.isBackgroundIdle || !this.ws) &&
      !this.isExplicitlyClosed &&
      !this.isTerminated &&
      !this.destroyed &&
      this.token &&
      this.deviceId
    ) {
      this.clearBackgroundIdleTimer();
      this.isBackgroundIdle = false;
      this.reconnectAttempt = 0;
      this.clearReconnectTimer();
      this.initSocket();
    }
    const start = Date.now();
    while (Date.now() - start < timeoutMs) {
      if (this.ws && this.ws.readyState === WebSocket.OPEN) return true;
      await new Promise((r) => setTimeout(r, 100));
    }
    return this.ws ? this.ws.readyState === WebSocket.OPEN : false;
  }

  /**
   * Send 'join' event to subscribe to a room's realtime stream
   */
  public joinRoom(roomId: string, since?: string): boolean {
    if (roomId) {
      this.currentRoomId = roomId;
    }
    const payload: Record<string, any> = {
      type: 'join',
      room: roomId,
    };
    if (since) {
      payload.since = since;
    }
    return this.send(payload);
  }

  /**
   * Send 'leave' event with room id to unsubscribe from a single room without closing global WebSocket.
   */
  public leaveRoom(roomId: string): boolean {
    const cleanRoom = (roomId || '').trim();
    if (!cleanRoom) return false;
    if (this.currentRoomId === cleanRoom) {
      this.currentRoomId = null;
    }
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return false;
    }
    return this.send({
      type: 'leave',
      room: cleanRoom,
    });
  }

  /**
   * Send a chat message to a room with unique request_id, optional media, and optional reply_to payload
   */
  public sendMessage(
    roomId: string,
    content: string,
    requestId?: string,
    media?: SendMediaOptions,
    replyTo?: SendReplyOptions,
    messageId?: string,
    mentions?: string[]
  ): boolean {
    if (maintenanceStore.getSnapshot()) return false;
    const reqId = requestId || messageId || `req_${Date.now()}_${Math.random().toString(36).slice(2, 9)}`;
    const msgId = messageId || requestId;
    const payload: Record<string, any> = {
      type: 'message',
      room: roomId,
      content,
      request_id: reqId,
      ...(msgId ? { id: msgId } : {}),
    };

    if (media?.media_url) {
      payload.media_url = media.media_url;
      payload.media_type = media.media_type || 'image';
      if (media.file_name) payload.file_name = media.file_name;
      if (media.file_size) payload.file_size = media.file_size;
    }

    if (mentions && mentions.length > 0) {
      payload.mentions = mentions;
    }

    if (replyTo && replyTo.id) {
      payload.reply_to = {
        id: replyTo.id,
        nickname: replyTo.nickname || '',
        content: replyTo.content || '',
        media_url: replyTo.media_url,
        media_type: replyTo.media_type,
      };
    }

    return this.send(payload);
  }

  /**
   * Send emoji reaction for a specific message
   */
  public sendReaction(roomId: string, messageId: string, emoji: string): boolean {
    return this.send({
      type: 'reaction',
      room: roomId,
      reaction: {
        message_id: messageId,
        emoji,
      },
    });
  }

  /**
   * Send delivery or read receipt for a room
   */
  public sendReceipt(roomId: string, status: 'delivered' | 'read' = 'read'): boolean {
    return this.send({
      type: 'receipt',
      room: roomId,
      status,
    });
  }

  /**
   * Broadcast typing indicator to room participants
   */
  public sendTyping(roomId: string, isTyping = true): boolean {
    return this.send({
      type: 'typing',
      room: roomId,
      is_typing: isTyping,
    });
  }

  /**
   * WebRTC Signaling: Send SDP Offer to initiate peer call
   */
  public sendCallOffer(roomId: string, sdp: string, targetUserId?: string, offerId?: string): boolean {
    return this.send({
      type: 'call_offer',
      ...(offerId ? { id: offerId } : {}),
      room: roomId,
      sdp,
      ...(targetUserId ? { to: targetUserId } : {}),
    });
  }

  /**
   * WebRTC Signaling: Send SDP Answer to accept incoming call
   */
  public sendCallAnswer(roomId: string, sdp: string): boolean {
    return this.send({
      type: 'call_answer',
      room: roomId,
      sdp,
    });
  }

  /**
   * WebRTC Signaling: Send ICE candidate
   */
  public sendIceCandidate(roomId: string, candidate: string): boolean {
    return this.send({
      type: 'ice_candidate',
      room: roomId,
      candidate,
    });
  }

  /**
   * WebRTC Signaling: Reject incoming call
   */
  public sendCallReject(roomId: string): boolean {
    return this.send({
      type: 'call_reject',
      room: roomId,
    });
  }

  /**
   * WebRTC Signaling: Hang up / End active call or cancel outgoing call
   */
  public sendCallEnd(roomId: string): boolean {
    return this.send({
      type: 'call_end',
      room: roomId,
    });
  }

  /**
   * WebRTC Signaling: Send busy response if already in another call
   */
  public sendCallBusy(roomId: string): boolean {
    return this.send({
      type: 'call_busy',
      room: roomId,
    });
  }

  /**
   * Exclusive Group Live Streaming: Send ephemeral live chat message
   */
  public sendLiveChatMessage(liveId: string, content: string): boolean {
    return this.send({
      type: 'live_chat_message',
      room: `live_room:${liveId}`,
      content,
    });
  }

  /**
   * Subscribe to specific event types (e.g. 'message', 'receipt', 'typing', 'system')
   */
  public on(eventType: string, listener: WebSocketEventListener): () => void {
    if (!this.listeners.has(eventType)) {
      this.listeners.set(eventType, new Set());
    }
    this.listeners.get(eventType)!.add(listener);

    return () => {
      this.listeners.get(eventType)?.delete(listener);
    };
  }

  private dispatchMessage(message: any): void {
    const type = message?.type || 'unknown';

    // Intercept incoming payload SESSION_REPLACED / system eviction
    const isSessionReplacedMsg =
      type === 'SESSION_REPLACED' ||
      type === 'session_replaced' ||
      (type === 'system' && typeof message?.content === 'string' && message.content.includes('SESSION_REPLACED'));

    if (isSessionReplacedMsg) {
      console.warn('[WS] Incoming payload indicates session replacement.');
      const reason = message?.content || message?.reason || 'Akun Anda sedang aktif di perangkat lain.';
      this.handleSessionReplaced(reason);
    }

    // Broadcast to type-specific listeners
    const typeListeners = this.listeners.get(type);
    if (typeListeners) {
      typeListeners.forEach((fn) => fn(message));
    }

    // Broadcast to wildcard '*' listeners
    const wildcardListeners = this.listeners.get('*');
    if (wildcardListeners) {
      wildcardListeners.forEach((fn) => fn(message));
    }
  }

  /**
   * Voluntary disconnect
   */
  public disconnect(): void {
    this.isExplicitlyClosed = true;
    this.isBackgroundIdle = false;
    this.currentRoomId = null;
    this.clearBackgroundIdleTimer();
    this.clearReconnectTimer();
    this.maintenanceSub?.();
    this.maintenanceSub = null;

    if (this.ws) {
      this.ws.close(1000, 'User logged out');
      this.ws = null;
    }
    this.setState('disconnected');
  }

  /**
   * Reset termination flag to allow fresh login
   */
  public reset(): void {
    this.isTerminated = false;
    this.destroyed = false;
    this.isExplicitlyClosed = false;
    this.isBackgroundIdle = false;
    this.currentRoomId = null;
    this.reconnectAttempt = 0;
    this.clearBackgroundIdleTimer();
    this.clearReconnectTimer();
    this.setState('disconnected');
  }
}

export const websocketClient = new WebSocketClient();
