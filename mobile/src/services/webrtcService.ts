/**
 * WuzzChat WebRTC 1-on-1 Audio Calling Service
 * Peer-to-peer audio calling with STUN / TURN relays and state machine management.
 * Reference: docs/plans/active/DECISION_LOG.md DEC-M28
 */

export type CallStatus =
  | 'idle'
  | 'outgoing_calling'
  | 'incoming_ringing'
  | 'connecting'
  | 'connected'
  | 'ended';

export type MediaState = 'connecting' | 'connected' | 'disconnected' | 'failed';

/** Memetakan RTCPeerConnection.connectionState ke MediaState (state 'new'/'closed' diabaikan). */
export function mapPeerConnectionState(state: string): MediaState | null {
  switch (state) {
    case 'connecting':
      return 'connecting';
    case 'connected':
      return 'connected';
    case 'disconnected':
      return 'disconnected';
    case 'failed':
      return 'failed';
    default:
      return null;
  }
}

export interface CallSession {
  offerId?: string;
  room: string;
  peerId: string;
  peerNickname: string;
  peerAvatar?: string;
  mediaType: 'audio';
  isCaller: boolean;
  status: CallStatus;
  /** Status jalur media WebRTC (terpisah dari status sinyal `status`): timer hanya jalan bila 'connected'. */
  mediaState?: MediaState;
  /** Waktu media benar-benar tersambung (dasar timer & durasi bicara). */
  mediaConnectedAt?: number;
  startTime?: number;
  isMuted?: boolean;
  isSpeaker?: boolean;
  endReason?: string;
}

export interface IceServerConfig {
  urls: string | string[];
  username?: string;
  credential?: string;
}

// Cadangan bila backend tak terjangkau: hanya STUN. TURN dengan kredensial sementara diambil dari
// GET /api/calls/ice-servers (lihat fetchIceServers); TURN publik gratis `openrelayproject` dihapus karena tidak
// menghasilkan kandidat relay (diuji 5 Okt 2026).
export const DEFAULT_ICE_SERVERS: { iceServers: IceServerConfig[] } = {
  iceServers: [
    { urls: 'stun:stun.l.google.com:19302' },
    { urls: 'stun:stun1.l.google.com:19302' },
    { urls: 'stun:stun2.l.google.com:19302' },
  ],
};

/**
 * Mengambil STUN/TURN dari backend (timeout singkat agar panggilan tidak tertunda); gagal = pakai DEFAULT_ICE_SERVERS.
 */
export async function fetchIceServers(): Promise<{ iceServers: IceServerConfig[] }> {
  try {
    // Impor ditunda: menjaga modul ini ringan dan menghindari impor melingkar services <-> api.
    // eslint-disable-next-line @typescript-eslint/no-var-requires
    const { callsApi } = require('../api/calls') as typeof import('../api/calls');
    const res = await callsApi.getIceServers(4000);
    if (Array.isArray(res?.ice_servers) && res.ice_servers.length > 0) {
      return { iceServers: res.ice_servers };
    }
  } catch (err) {
    console.warn('[WebRTC] Gagal mengambil ICE servers dari backend, memakai STUN bawaan:', err);
  }
  return DEFAULT_ICE_SERVERS;
}

export function countCandidateType(counts: Record<string, number>, candidate: unknown): void {
  if (typeof candidate !== 'string') return;
  const match = /\btyp (host|srflx|prflx|relay)\b/.exec(candidate);
  if (match) counts[match[1]] = (counts[match[1]] || 0) + 1;
}

export function formatCandidateCounts(counts: Record<string, number>): string {
  const parts = Object.keys(counts)
    .sort()
    .map((k) => `${k}:${counts[k]}`);
  return parts.length ? parts.join(',') : 'none';
}

export function extractRawSDP(sdpInput: string): string {
  if (!sdpInput) return '';
  let raw = sdpInput;
  const trimmed = sdpInput.trim();
  if (trimmed.startsWith('{')) {
    try {
      const parsed = JSON.parse(trimmed);
      if (parsed.sdp && typeof parsed.sdp === 'string') {
        raw = parsed.sdp;
      }
    } catch {}
  }
  if (!raw.trim()) return '';
  // RFC 4566: setiap baris SDP (termasuk baris terakhir) wajib berakhiran CRLF (\r\n).
  const normalized = raw.replace(/\r\n|\r|\n/g, '\r\n');
  return normalized.endsWith('\r\n') ? normalized : `${normalized}\r\n`;
}

export function generateFallbackSDP(type: 'offer' | 'answer'): string {
  const sessionId = `${Math.floor(Date.now() / 1000)}`;
  const ufrag = `wuzz_${Math.random().toString(36).slice(2, 8)}`;
  const pwd = `wuzzpassword_${Math.random().toString(36).slice(2, 12)}_${Math.random().toString(36).slice(2, 10)}`;
  const setup = type === 'offer' ? 'actpass' : 'active';

  return [
    'v=0',
    `o=- ${sessionId} 2 IN IP4 127.0.0.1`,
    's=-',
    't=0 0',
    'a=group:BUNDLE 0',
    'm=audio 9 UDP/TLS/RTP/SAVPF 111',
    'c=IN IP4 0.0.0.0',
    'a=rtcp:9 IN IP4 0.0.0.0',
    `a=ice-ufrag:${ufrag}`,
    `a=ice-pwd:${pwd}`,
    'a=fingerprint:sha-256 37:FB:B5:5E:48:CD:EC:C4:DC:18:E3:C3:A8:57:CF:B9:41:D6:57:0A:E8:C4:95:3F:4C:7A:CA:1E:98:9F:9E:E5',
    `a=setup:${setup}`,
    'a=mid:0',
    'a=sendrecv',
    'a=rtcp-mux',
    'a=rtpmap:111 opus/48000/2',
    'a=fmtp:111 minptime=10;useinbandfec=1',
    '',
  ].join('\r\n');
}

// Safely resolve native WebRTC modules (@livekit/react-native-webrtc drop-in fork, fallback globalThis)
let NativeRTCPeerConnection: any = null;
let nativeMediaDevices: any = null;
let NativeRTCSessionDescription: any = null;
let NativeRTCIceCandidate: any = null;

function resolveNativeWebRTC(): any {
  try {
    // eslint-disable-next-line @typescript-eslint/no-var-requires
    return require('@livekit/react-native-webrtc');
  } catch {
    // Fallback untuk environment lama atau unit test
    try {
      // eslint-disable-next-line @typescript-eslint/no-var-requires
      return require('react-native-webrtc');
    } catch {
      return null;
    }
  }
}

const resolvedWebRTC = resolveNativeWebRTC();
if (resolvedWebRTC) {
  NativeRTCPeerConnection = resolvedWebRTC.RTCPeerConnection;
  nativeMediaDevices = resolvedWebRTC.mediaDevices;
  NativeRTCSessionDescription = resolvedWebRTC.RTCSessionDescription;
  NativeRTCIceCandidate = resolvedWebRTC.RTCIceCandidate;
}

export class WebRTCAudioSession {
  private pc: any = null;
  private localStream: any = null;
  private remoteStream: any = null;
  private pendingCandidates: any[] = [];
  private onConnectionStateChangeCallback: ((state: string) => void) | null = null;
  private onRemoteStreamCallback: ((stream: any) => void) | null = null;
  private isMuted: boolean = false;
  // Diagnostik (tanpa data pribadi): hanya status dan jumlah kandidat per jenis (host/srflx/relay), TANPA alamat IP.
  private localCandidateTypes: Record<string, number> = {};
  private remoteCandidateTypes: Record<string, number> = {};
  private iceState = 'new';
  private gatheringState = 'new';

  private iceConfig: { iceServers: IceServerConfig[] };

  constructor(
    onConnectionStateChange?: (state: string) => void,
    onRemoteStream?: (stream: any) => void,
    iceConfig?: { iceServers: IceServerConfig[] }
  ) {
    this.onConnectionStateChangeCallback = onConnectionStateChange || null;
    this.onRemoteStreamCallback = onRemoteStream || null;
    this.iceConfig = iceConfig || DEFAULT_ICE_SERVERS;
  }

  /**
   * Inisialisasi PeerConnection jika WebRTC native tersedia di environment
   */
  private getPeerConnection(onIceCandidate: (candidateJson: string) => void): any {
    if (this.pc) return this.pc;

    // Cek ketersediaan RTCPeerConnection (react-native-webrtc / globalThis / window)
    const PeerConnectionClass =
      NativeRTCPeerConnection ||
      (typeof globalThis !== 'undefined' && (globalThis as any).RTCPeerConnection) ||
      (typeof window !== 'undefined' && (window as any).RTCPeerConnection);

    if (PeerConnectionClass) {
      try {
        const pc = new PeerConnectionClass(this.iceConfig);
        pc.oniceconnectionstatechange = () => {
          this.iceState = pc.iceConnectionState || this.iceState;
        };
        pc.onicegatheringstatechange = () => {
          this.gatheringState = pc.iceGatheringState || this.gatheringState;
        };
        pc.onicecandidate = (event: any) => {
          if (event && event.candidate) {
            countCandidateType(this.localCandidateTypes, event.candidate.candidate);
            const candidateStr = typeof event.candidate.toJSON === 'function'
              ? JSON.stringify(event.candidate.toJSON())
              : JSON.stringify(event.candidate);
            onIceCandidate(candidateStr);
          }
        };

        pc.onconnectionstatechange = () => {
          if (this.onConnectionStateChangeCallback) {
            this.onConnectionStateChangeCallback(pc.connectionState);
          }
        };

        pc.ontrack = (event: any) => {
          if (event && event.streams && event.streams[0]) {
            this.remoteStream = event.streams[0];
            if (this.onRemoteStreamCallback) {
              this.onRemoteStreamCallback(event.streams[0]);
            }
          }
        };

        this.pc = pc;
        return pc;
      } catch (err) {
        console.warn('[WebRTC] Failed to instantiate native RTCPeerConnection:', err);
      }
    }

    return null;
  }

  /**
   * Start Call: Create local SDP offer (Returns raw SDP string)
   * Captures microphone stream via mediaDevices.getUserMedia
   */
  public async createOffer(onIceCandidate: (candidateJson: string) => void): Promise<string> {
    const pc = this.getPeerConnection(onIceCandidate);
    if (pc && typeof pc.createOffer === 'function') {
      try {
        const mediaDevicesObj =
          nativeMediaDevices ||
          (typeof navigator !== 'undefined' && navigator.mediaDevices);

        if (mediaDevicesObj && typeof mediaDevicesObj.getUserMedia === 'function') {
          try {
            const stream = await mediaDevicesObj.getUserMedia({
              audio: {
                echoCancellation: true,
                noiseSuppression: true,
                autoGainControl: true,
              },
              video: false,
            });
            this.localStream = stream;
            stream.getTracks().forEach((track: any) => {
              pc.addTrack(track, stream);
            });
          } catch (micErr) {
            console.warn('[WebRTC] Failed to capture local microphone:', micErr);
            throw new Error('Gagal mengakses mikrofon perangkat untuk panggilan suara');
          }
        }

        const offer = await pc.createOffer({
          offerToReceiveAudio: true,
          offerToReceiveVideo: false,
        });
        await pc.setLocalDescription(offer);
        return offer.sdp || (typeof offer === 'string' ? offer : JSON.stringify(offer));
      } catch (err) {
        console.warn('[WebRTC] createOffer error:', err);
        throw new Error('Tidak dapat menyiapkan panggilan suara. Periksa koneksi internet Anda lalu coba lagi.');
      }
    }

    throw new Error('Layanan panggilan suara belum tersedia di perangkat ini.');
  }

  /**
   * Accept Call: Process remote SDP offer and create local SDP answer
   * Captures microphone stream and connects remote media
   */
  public async createAnswer(
    offerSdpInput: string,
    onIceCandidate: (candidateJson: string) => void
  ): Promise<string> {
    const pc = this.getPeerConnection(onIceCandidate);
    const cleanOfferSDP = extractRawSDP(offerSdpInput);

    if (!cleanOfferSDP) {
      throw new Error('Panggilan masuk tidak dapat disambungkan. Coba hubungi kembali.');
    }

    if (pc && typeof pc.setRemoteDescription === 'function') {
      try {
        const mediaDevicesObj =
          nativeMediaDevices ||
          (typeof navigator !== 'undefined' && navigator.mediaDevices);

        if (mediaDevicesObj && typeof mediaDevicesObj.getUserMedia === 'function') {
          try {
            const stream = await mediaDevicesObj.getUserMedia({
              audio: {
                echoCancellation: true,
                noiseSuppression: true,
                autoGainControl: true,
              },
              video: false,
            });
            this.localStream = stream;
            stream.getTracks().forEach((track: any) => {
              pc.addTrack(track, stream);
            });
          } catch (micErr) {
            console.warn('[WebRTC] Failed to capture local microphone for answer:', micErr);
            throw new Error('Gagal mengakses mikrofon perangkat untuk menjawab panggilan');
          }
        }

        const SessionDescClass = NativeRTCSessionDescription || (typeof RTCSessionDescription !== 'undefined' ? RTCSessionDescription : null);
        const offerDesc = SessionDescClass
          ? new SessionDescClass({ type: 'offer', sdp: cleanOfferSDP })
          : { type: 'offer', sdp: cleanOfferSDP };

        await pc.setRemoteDescription(offerDesc);

        // Process buffered ICE candidates
        while (this.pendingCandidates.length > 0) {
          const cand = this.pendingCandidates.shift();
          try {
            const IceCandidateClass = NativeRTCIceCandidate || (typeof RTCIceCandidate !== 'undefined' ? RTCIceCandidate : null);
            await pc.addIceCandidate(IceCandidateClass ? new IceCandidateClass(cand) : cand);
          } catch {}
        }

        const answer = await pc.createAnswer();
        await pc.setLocalDescription(answer);
        return answer.sdp || (typeof answer === 'string' ? answer : JSON.stringify(answer));
      } catch (err) {
        console.warn('[WebRTC] createAnswer error:', err);
        throw new Error('Tidak dapat menyambungkan panggilan suara. Periksa koneksi internet Anda lalu coba lagi.');
      }
    }

    throw new Error('Layanan panggilan suara belum tersedia di perangkat ini.');
  }

  /**
   * Caller receives remote answer SDP
   */
  public async handleAnswer(answerSdpInput: string): Promise<void> {
    const cleanAnswerSDP = extractRawSDP(answerSdpInput);
    if (this.pc && typeof this.pc.setRemoteDescription === 'function') {
      try {
        const SessionDescClass = NativeRTCSessionDescription || (typeof RTCSessionDescription !== 'undefined' ? RTCSessionDescription : null);
        const answerDesc = SessionDescClass
          ? new SessionDescClass({ type: 'answer', sdp: cleanAnswerSDP })
          : { type: 'answer', sdp: cleanAnswerSDP };

        await this.pc.setRemoteDescription(answerDesc);

        // Process buffered ICE candidates
        while (this.pendingCandidates.length > 0) {
          const cand = this.pendingCandidates.shift();
          try {
            const IceCandidateClass = NativeRTCIceCandidate || (typeof RTCIceCandidate !== 'undefined' ? RTCIceCandidate : null);
            await this.pc.addIceCandidate(IceCandidateClass ? new IceCandidateClass(cand) : cand);
          } catch {}
        }
      } catch (err) {
        console.warn('[WebRTC] handleAnswer error:', err);
      }
    }
  }

  /**
   * Process incoming ICE Candidate
   */
  public async addIceCandidate(candidateJson: string): Promise<void> {
    try {
      const candidateInit = typeof candidateJson === 'string' ? JSON.parse(candidateJson) : candidateJson;
      countCandidateType(this.remoteCandidateTypes, candidateInit?.candidate);
      if (this.pc && this.pc.remoteDescription && typeof this.pc.addIceCandidate === 'function') {
        await this.pc.addIceCandidate(candidateInit);
      } else {
        this.pendingCandidates.push(candidateInit);
      }
    } catch (err) {
      console.warn('[WebRTC] addIceCandidate error:', err);
    }
  }

  /**
   * Ringkasan diagnostik koneksi untuk Crashlytics. Aman privasi: status, jumlah kandidat per jenis, dan jenis pasangan
   * kandidat terpilih (mis. "relay-srflx"); tidak memuat alamat IP.
   */
  public async collectDiagnostics(): Promise<Record<string, string>> {
    const pc = this.pc;
    const d: Record<string, string> = {
      call_ice: this.iceState,
      call_gather: this.gatheringState,
      call_sig: pc?.signalingState ?? 'none',
      call_local: formatCandidateCounts(this.localCandidateTypes),
      call_remote: formatCandidateCounts(this.remoteCandidateTypes),
    };
    if (pc && typeof pc.getStats === 'function') {
      try {
        const stats: any = await Promise.race([
          pc.getStats(),
          new Promise((resolve) => setTimeout(() => resolve(null), 1500)),
        ]);
        if (stats && typeof stats.forEach === 'function') {
          const byId = new Map<string, any>();
          stats.forEach((r: any) => byId.set(r.id, r));
          stats.forEach((r: any) => {
            if (r.type === 'candidate-pair' && (r.selected || r.nominated) && r.state === 'succeeded') {
              const local = byId.get(r.localCandidateId);
              const remote = byId.get(r.remoteCandidateId);
              d.call_pair = `${local?.candidateType ?? '?'}-${remote?.candidateType ?? '?'}`;
            }
          });
        }
      } catch {
        // Diagnostik opsional
      }
    }
    return d;
  }

  /**
   * Set local microphone mute state
   */
  public setMute(muted: boolean): void {
    this.isMuted = muted;
    if (this.localStream && typeof this.localStream.getAudioTracks === 'function') {
      const audioTracks = this.localStream.getAudioTracks();
      audioTracks.forEach((track: any) => {
        track.enabled = !muted;
      });
    }
    console.log(`[WebRTC] Microphone mute: ${muted}`);
  }

  public getIsMuted(): boolean {
    return this.isMuted;
  }

  /**
   * Clean up all PeerConnection and media stream resources
   */
  public cleanup(): void {
    if (this.localStream && typeof this.localStream.getTracks === 'function') {
      this.localStream.getTracks().forEach((track: any) => {
        try {
          track.stop();
        } catch {}
      });
      this.localStream = null;
    }

    if (this.pc) {
      try {
        this.pc.close();
      } catch {}
      this.pc = null;
    }

    this.pendingCandidates = [];
    this.onConnectionStateChangeCallback = null;
    console.log('[WebRTC] Session cleaned up');
  }
}
