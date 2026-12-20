/**
 * WuzzChat Call Audio Manager Singleton
 * Manages call audio lifecycle, microphone permissions, audio routing (Speaker vs Earpiece),
 * and audible incoming/outgoing ringtones via Expo SDK 57 expo-audio.
 * Reference: docs/plans/active/DECISION_LOG.md DEC-M29 & DEC-M31
 */

import {
  setAudioModeAsync,
  requestRecordingPermissionsAsync,
  getRecordingPermissionsAsync,
  createAudioPlayer,
  AudioPlayer,
} from 'expo-audio';
import * as FileSystem from 'expo-file-system/legacy';
import { Vibration } from 'react-native';
import { fromByteArray } from 'base64-js';
import { callForegroundService } from './callForegroundService';

function createToneWavBase64(durationSec: number, freq1: number, freq2: number, onDuration: number): string {
  const sampleRate = 8000;
  const numSamples = Math.floor(sampleRate * durationSec);
  const dataSize = numSamples * 2;
  const buffer = new ArrayBuffer(44 + dataSize);
  const view = new DataView(buffer);

  function writeString(offset: number, str: string) {
    for (let i = 0; i < str.length; i++) {
      view.setUint8(offset + i, str.charCodeAt(i));
    }
  }

  writeString(0, 'RIFF');
  view.setUint32(4, 36 + dataSize, true);
  writeString(8, 'WAVE');

  writeString(12, 'fmt ');
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true); // PCM
  view.setUint16(22, 1, true); // Mono
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);

  writeString(36, 'data');
  view.setUint32(40, dataSize, true);

  for (let i = 0; i < numSamples; i++) {
    const t = i / sampleRate;
    const isPlaying = t < onDuration;
    const amp = isPlaying ? 0.35 : 0;
    const val = 0.5 * Math.sin(2 * Math.PI * freq1 * t) + 0.5 * Math.sin(2 * Math.PI * freq2 * t);
    const sample = Math.floor(amp * val * 32767);
    view.setInt16(44 + i * 2, sample, true);
  }

  return fromByteArray(new Uint8Array(buffer));
}

class CallAudioManager {
  private isSpeakerphoneOn: boolean = false;
  private isMuted: boolean = false;
  private activePlayer: AudioPlayer | null = null;
  private toneGeneration: number = 0;
  private audioSessionGen: number = 0;

  /**
   * Menyiapkan WAV nada dering / nada sambung di cache. Keberadaan berkas SELALU diperiksa ulang:
   * cacheDirectory boleh terhapus kapan saja (tombol Bersihkan Cache, pembersihan Android), jadi jalur
   * yang diingat di memori bisa menunjuk berkas yang sudah hilang dan nada dering diam sampai app dimulai ulang.
   */
  private async ensureTonesGenerated(): Promise<{ ringtoneUri: string; ringbackUri: string }> {
    const cacheDir = FileSystem.cacheDirectory || FileSystem.documentDirectory || '';
    const ringtonePath = `${cacheDir}wuzz_incoming_ring.wav`;
    const ringbackPath = `${cacheDir}wuzz_outgoing_ringback.wav`;

    // Melodic ringtone (C5 + G5, 1.2s cadence)
    await this.ensureToneFile(ringtonePath, () => createToneWavBase64(1.5, 523.25, 783.99, 1.0), 'incoming ringtone');
    // Classic telephone ringback (440Hz + 480Hz, 1.5s on, 1.5s cadence)
    await this.ensureToneFile(ringbackPath, () => createToneWavBase64(2.0, 440, 480, 1.0), 'ringback tone');

    return { ringtoneUri: ringtonePath, ringbackUri: ringbackPath };
  }

  private async ensureToneFile(path: string, makeBase64: () => string, label: string): Promise<void> {
    try {
      const info = await FileSystem.getInfoAsync(path);
      if (!info.exists) {
        await FileSystem.writeAsStringAsync(path, makeBase64(), {
          encoding: FileSystem.EncodingType.Base64,
        });
      }
    } catch (err) {
      console.warn(`[CallAudioManager] Failed to generate ${label} wav:`, err);
    }
  }

  /**
   * Check if microphone permission is currently granted.
   */
  public async checkMicrophonePermission(): Promise<boolean> {
    try {
      const res = await getRecordingPermissionsAsync();
      console.log(`[CallAudioManager] Current mic permission status: ${res.status}, granted=${res.granted}`);
      return !!res.granted;
    } catch (err) {
      console.warn('[CallAudioManager] Failed to check microphone permission:', err);
      return false;
    }
  }

  /**
   * Request microphone permission from user.
   */
  public async requestMicrophonePermission(): Promise<boolean> {
    try {
      const current = await getRecordingPermissionsAsync();
      if (current.granted) {
        console.log('[CallAudioManager] Microphone permission is already granted');
        return true;
      }

      console.log('[CallAudioManager] Requesting microphone permission from user...');
      const res = await requestRecordingPermissionsAsync();
      console.log(`[CallAudioManager] Permission prompt response: ${res.status}, granted=${res.granted}`);
      return !!res.granted;
    } catch (err) {
      console.warn('[CallAudioManager] Failed to request microphone permission:', err);
      return false;
    }
  }

  /**
   * Initialize audio session for active voice call.
   * Enables microphone recording, silent mode playback, and initial routing.
   */
  public async startCallAudioSession(speakerphone: boolean = false): Promise<void> {
    this.audioSessionGen += 1;
    const gen = this.audioSessionGen;
    this.stopAllCallTones();
    this.isSpeakerphoneOn = speakerphone;
    this.isMuted = false;
    try {
      await setAudioModeAsync({
        allowsRecording: true,
        playsInSilentMode: true,
        shouldPlayInBackground: true,
        shouldRouteThroughEarpiece: !speakerphone,
      });
      if (gen !== this.audioSessionGen) return;
      // Sinkronkan routing MODE_IN_COMMUNICATION di native Android (mengatasi expo-audio yang
      // mengembalikan MODE_NORMAL saat speaker aktif) + kelola proximity wake lock.
      callForegroundService.setNativeSpeakerphone(speakerphone);
      console.log(`[CallAudioManager] Call audio session initialized (speaker=${speakerphone})`);
    } catch (err) {
      console.warn('[CallAudioManager] Error starting call audio session:', err);
    }
  }

  /**
   * Toggle or set speakerphone / earpiece audio routing.
   */
  public async setSpeakerphone(enabled: boolean): Promise<void> {
    this.isSpeakerphoneOn = enabled;
    try {
      await setAudioModeAsync({
        allowsRecording: true,
        playsInSilentMode: true,
        shouldPlayInBackground: true,
        shouldRouteThroughEarpiece: !enabled,
      });
      callForegroundService.setNativeSpeakerphone(enabled);
      console.log(`[CallAudioManager] Audio routing updated: speakerphone=${enabled}`);
    } catch (err) {
      console.warn('[CallAudioManager] Failed to set speakerphone mode:', err);
    }
  }

  /**
   * Get current speakerphone status.
   */
  public getSpeakerphone(): boolean {
    return this.isSpeakerphoneOn;
  }

  /**
   * End call audio session and reset audio mode to default state.
   * Guarded by audioSessionGen so a slow cleanup NEVER kills a newly started call's OngoingCallService.
   */
  public async endCallAudioSession(options?: { skipStopFgs?: boolean }): Promise<void> {
    this.audioSessionGen += 1;
    const gen = this.audioSessionGen;
    this.stopAllCallTones();
    this.isSpeakerphoneOn = false;
    this.isMuted = false;
    try {
      await setAudioModeAsync({
        allowsRecording: false,
        playsInSilentMode: true,
        shouldPlayInBackground: false,
        shouldRouteThroughEarpiece: false,
      });
      console.log('[CallAudioManager] Call audio session ended & reset to default');
    } catch (err) {
      console.warn('[CallAudioManager] Error resetting audio mode after call:', err);
    } finally {
      // Hanya hentikan OngoingCallService bila tidak ada sesi panggilan baru yang dimulai selama await
      if (!options?.skipStopFgs && gen === this.audioSessionGen) {
        callForegroundService.stopOngoingCall();
      }
    }
  }

  /**
   * Activate the remote audio stream received from WebRTC peer.
   * FIX-C: Mengaktifkan audio track dari remote MediaStream ke native audio output.
   * Tanpa ini, koneksi WebRTC P2P berhasil tapi suara peer tidak terdengar ("halo-halo tanpa suara").
   *
   * react-native-webrtc secara otomatis memutar remote stream ke audio output
   * jika audio track-nya dalam keadaan enabled = true dan audio session sudah aktif.
   * Method ini memastikan semua audio track dari remote stream dalam keadaan aktif.
   */
  public activateRemoteAudioStream(remoteStream: any): void {
    if (!remoteStream) return;
    try {
      if (typeof remoteStream.getAudioTracks === 'function') {
        const audioTracks = remoteStream.getAudioTracks();
        audioTracks.forEach((track: any) => {
          if (track && !track.enabled) {
            track.enabled = true;
          }
        });
        console.log(`[CallAudioManager] Remote audio stream activated: ${audioTracks.length} audio track(s) enabled`);
      }
    } catch (err) {
      console.warn('[CallAudioManager] Error activating remote audio stream:', err);
    }
  }

  constructor() {
    this.ensureTonesGenerated().catch(() => {});
  }

  /**
   * Play incoming melodic ringtone loop.
   */
  public async playIncomingRingtone(): Promise<void> {
    this.stopAllCallTones();
    const gen = this.toneGeneration;
    console.log('[CallAudioManager] Playing audible incoming ringtone & vibration...');

    // Trigger rhythmic call vibration pattern: [delay, vibrate, pause, vibrate...]
    try {
      Vibration.vibrate([0, 1000, 1000, 1000], true);
    } catch {}

    try {
      await setAudioModeAsync({
        allowsRecording: false,
        playsInSilentMode: true,
        shouldPlayInBackground: true,
        shouldRouteThroughEarpiece: false,
      });

      const { ringtoneUri } = await this.ensureTonesGenerated();
      // Cegah ghost ringing / AudioTrack leak jika stopAllCallTones() dipanggil saat await masih berjalan
      if (gen !== this.toneGeneration) return;
      const player = createAudioPlayer(ringtoneUri);
      player.loop = true;
      player.volume = 1.0;
      player.play();
      this.activePlayer = player;
    } catch (err) {
      console.warn('[CallAudioManager] Error playing incoming ringtone:', err);
    }
  }

  /**
   * Play outgoing ringback tone loop (beeps while waiting for remote peer to answer).
   */
  public async playOutgoingRingback(): Promise<void> {
    this.stopAllCallTones();
    const gen = this.toneGeneration;
    console.log('[CallAudioManager] Playing audible outgoing ringback tone...');

    try {
      await setAudioModeAsync({
        allowsRecording: true,
        playsInSilentMode: true,
        shouldPlayInBackground: true,
        shouldRouteThroughEarpiece: !this.isSpeakerphoneOn,
      });

      const { ringbackUri } = await this.ensureTonesGenerated();
      // Cegah ghost ringing / AudioTrack leak jika stopAllCallTones() dipanggil saat await masih berjalan
      if (gen !== this.toneGeneration) return;
      const player = createAudioPlayer(ringbackUri);
      player.loop = true;
      player.volume = 1.0;
      player.play();
      this.activePlayer = player;
    } catch (err) {
      console.warn('[CallAudioManager] Error playing outgoing ringback tone:', err);
    }
  }

  /**
   * Stop all active ringtone / ringback tones and vibrations, releasing native AudioTrack resources.
   */
  public stopAllCallTones(): void {
    this.toneGeneration += 1;
    try {
      Vibration.cancel();
    } catch {}

    if (this.activePlayer) {
      const player = this.activePlayer;
      this.activePlayer = null;
      try {
        if (player.playing) {
          player.pause();
        }
      } catch {}
      try {
        if (typeof player.remove === 'function') {
          player.remove();
        }
      } catch {}
    }
  }
}

export const callAudioManager = new CallAudioManager();
