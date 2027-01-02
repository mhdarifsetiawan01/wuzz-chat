/**
 * WuzzChat Auth Context
 * Coordinates user authentication state, session lifecycle, and WebSocket bridge.
 * Adheres to docs/MOBILE_INTEGRATION_GUIDE.md Section 2B.
 */

import React, { createContext, useContext, useEffect, useRef, useState, useCallback } from 'react';
import { AppState } from 'react-native';
import { authApi } from '../api/auth';
import {
  ApiError,
  AuthTokenResponse,
  GoogleNotLinkedResponse,
  LoginRequest,
  OwnershipProof,
  RegisterRequest,
  User,
} from '../api/types';
import { updatePublicKey, resetPublicKey } from '../api/users';
import { E2EEKeyPair, generateE2EEKeyPair, clearCryptoMemoryCaches } from '../services/crypto';
import { deviceIdService } from '../services/deviceIdService';
import { signInWithGoogle, signOutGoogleLocal } from '../services/googleAuth';
import { isGoogleLinkRequiredError, onGoogleLinkRequired } from '../utils/linkFrozen';
import { isAccountSuspendedError, onAccountSuspended } from '../utils/accountSuspended';
import { gameReminder } from '../services/gameReminder';
import { mediaCache } from '../services/mediaCache';
import { maintenanceStore } from '../services/maintenanceStore';
import { stickerStore } from '../services/stickerStore';
import { resetMediaReceipts } from '../services/mediaReceipt';
import { notificationService } from '../services/notificationService';
import { secureStorage } from '../services/secureStorage';
import { clearFeedPosts, clearUserCache } from '../services/sqliteStorage';
import { websocketClient } from '../services/websocket';
import { withGoogleIdToken } from '../utils/googleErrors';
import { shouldRefreshToken } from '../utils/jwt';
import { useDevice } from './DeviceContext';
import { consumeAndDecryptTransfer } from '../services/keyTransfer';
import { createTransferImporter, TransferState } from '../services/keyTransferPolicy';
import {
  createE2EEInitController,
  createE2EEResetRunner,
  E2EEStatus,
} from '../services/e2eeLifecyclePolicy';

export type { E2EEStatus };

/** Hasil login Google: sesi terbentuk, atau akun Google belum tertaut sehingga pengguna harus memilih daftar/tautkan. */
export type GoogleSignInOutcome =
  | { status: 'signed_in' }
  | { status: 'not_linked'; linkToken: string; email?: string; expiresInSec: number };

/** Opsi perangkat untuk login Google (konfirmasi mengganti perangkat lama saat batas 2 perangkat tercapai). */
export interface GoogleLoginOptions {
  confirm_override?: boolean;
  kick_device_id?: string;
}

/** Bukti kepemilikan: string dianggap password (kompatibel dengan pemanggil lama). */
export type ProofInput = string | OwnershipProof;

export function normalizeProof(input: ProofInput): OwnershipProof {
  return typeof input === 'string' ? { password: input } : input;
}

export function isGoogleNotLinked(res: unknown): res is GoogleNotLinkedResponse {
  return (res as GoogleNotLinkedResponse | null)?.code === 'GOOGLE_NOT_LINKED' && !!(res as GoogleNotLinkedResponse).link_token;
}

interface AuthContextType {
  user: User | null;
  token: string | null;
  isAuthenticated: boolean;
  /** Akun masuk tetapi dibekukan: belum menautkan Google setelah batas waktu. isAuthenticated bernilai false selama ini. */
  isGoogleLinkFrozen: boolean;
  /** Akun masuk tetapi ditangguhkan moderator. isAuthenticated bernilai false selama ini; hanya keluar, hubungi support, dan hapus akun yang diizinkan server. */
  isAccountSuspended: boolean;
  isLoading: boolean;
  sessionReplacedMessage: string | null;
  e2eeKeyPair: E2EEKeyPair | null;
  e2eeStatus: E2EEStatus;
  initE2EEKeys: () => Promise<void>;
  resetE2EEKeys: (proof?: ProofInput) => Promise<void>;
  importTransferredKeyPair: (code: string, signal?: AbortSignal) => Promise<void>;
  login: (credentials: Omit<LoginRequest, 'device_id'>) => Promise<void>;
  register: (payload: RegisterRequest) => Promise<void>;
  /** Menampilkan pemilih akun Google lalu login. Mengembalikan ID token agar percobaan ulang (konflik perangkat) tak perlu pemilih lagi. */
  loginWithGoogle: (options?: GoogleLoginOptions & { idToken?: string }) => Promise<(GoogleSignInOutcome & { idToken: string }) | null>;
  /** Membuat akun baru (tanpa password) dari link_token hasil loginWithGoogle. */
  registerWithGoogle: (payload: { linkToken: string; username: string; displayName?: string }) => Promise<void>;
  /** Menautkan akun Google (link_token) ke akun lama dengan username + password, lalu login. */
  linkGoogleToExistingAccount: (payload: { linkToken: string; username: string; password: string } & GoogleLoginOptions) => Promise<void>;
  /** Menautkan Google ke akun yang sedang login (Pengaturan). false = pengguna membatalkan pemilih akun. */
  linkGoogleToCurrentAccount: () => Promise<boolean>;
  /** Mengganti akun Google tertaut (Pengaturan): pilih akun lama sebagai bukti, lalu akun baru. false = dibatalkan pengguna. */
  replaceGoogleOnCurrentAccount: () => Promise<boolean>;
  /** Memeriksa ulang status akun ke server (untuk layar akun ditangguhkan). true bila penangguhan sudah dicabut; melempar bila tidak dapat dijangkau. */
  recheckAccountStatus: () => Promise<boolean>;
  logout: () => Promise<void>;
  deleteAccount: (proof: ProofInput) => Promise<void>;
  dismissSessionAlert: () => void | Promise<void>;
  cancelKeyConflict: () => void | Promise<void>;
  updateCurrentUser: (updatedUser: User) => Promise<void>;
}

/**
 * Menghapus data lokal akun dari SQLite (pesan plaintext, percakapan, log panggilan, teman, feed). Dipakai di setiap jalur
 * keluar dari sesi agar data tidak tertinggal di HP. TIDAK menyentuh kunci E2EE (diatur masing-masing jalur) maupun berkas
 * media wuzzchat_media (sering satu-satunya salinan karena server menghapus berkas fisik setelah ACK; lokasinya
 * deterministik dari id pesan jadi ditemukan lagi saat login).
 */
async function clearLocalAccountData(userId: string | undefined | null): Promise<void> {
  resetMediaReceipts();
  // Pengingat game melekat pada perangkat, bukan akun: batalkan agar tidak muncul untuk akun lain di perangkat ini.
  await gameReminder.cancelAll();
  await mediaCache.cancelPendingDownloads();
  if (!userId) return;
  try {
    await clearUserCache(userId);
    await clearFeedPosts(userId);
  } catch (err) {
    console.warn('[AuthContext] Failed to clear local data:', err);
  }
}

/**
 * Dipanggil setelah login/register sukses. Bila sesi sebelumnya berakhir karena token kedaluwarsa dan akun yang masuk
 * sekarang berbeda, data lokal akun lama dihapus (isolasi antar akun). Akun yang sama memakai ulang cache-nya.
 */
async function purgeStaleAccountData(newUserId: string): Promise<void> {
  try {
    const expiredUserId = await secureStorage.getExpiredUserId();
    if (!expiredUserId) return;
    if (expiredUserId !== newUserId) {
      await clearLocalAccountData(expiredUserId);
    }
    await secureStorage.deleteExpiredUserId();
  } catch (err) {
    console.warn('[AuthContext] Failed to purge stale account data:', err);
  }
}

const AuthContext = createContext<AuthContextType>({
  user: null,
  token: null,
  isAuthenticated: false,
  isGoogleLinkFrozen: false,
  isAccountSuspended: false,
  isLoading: true,
  sessionReplacedMessage: null,
  e2eeKeyPair: null,
  e2eeStatus: 'uninitialized',
  initE2EEKeys: async () => {},
  resetE2EEKeys: async () => {},
  importTransferredKeyPair: async () => {},
  login: async () => {},
  register: async () => {},
  loginWithGoogle: async () => null,
  registerWithGoogle: async () => {},
  linkGoogleToExistingAccount: async () => {},
  linkGoogleToCurrentAccount: async () => false,
  replaceGoogleOnCurrentAccount: async () => false,
  recheckAccountStatus: async () => false,
  logout: async () => {},
  deleteAccount: async () => {},
  dismissSessionAlert: () => {},
  cancelKeyConflict: () => {},
  updateCurrentUser: async () => {},
});

export const AuthProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { deviceId, isReady: isDeviceReady } = useDevice();
  const [user, setUser] = useState<User | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [sessionReplacedMessage, setSessionReplacedMessage] = useState<string | null>(null);
  const [e2eeKeyPair, setE2eeKeyPair] = useState<E2EEKeyPair | null>(null);
  const [e2eeStatus, setE2eeStatus] = useState<E2EEStatus>('uninitialized');
  // Akun dibekukan (belum menautkan Google setelah batas waktu). Selama true, isAuthenticated=false sehingga tidak ada
  // context yang mengambil data (semua akan 403), dan inisialisasi E2EE/push/WebSocket ditunda sampai Google tertaut.
  const [googleLinkFrozen, setGoogleLinkFrozen] = useState<boolean>(false);
  const googleLinkFrozenRef = useRef(false);
  useEffect(() => {
    googleLinkFrozenRef.current = googleLinkFrozen;
  }, [googleLinkFrozen]);

  // Akun ditangguhkan moderator. Perilaku sama dengan pembekuan: isAuthenticated=false, tanpa pengambilan data/E2EE/WebSocket.
  const [accountSuspended, setAccountSuspended] = useState<boolean>(false);

  const transferState = useRef<TransferState>(null!);
  transferState.current = {
    userId: user?.id ?? null, session: token, status: e2eeStatus,
    blocked: isLoading || googleLinkFrozen || accountSuspended, hasKey: !!e2eeKeyPair,
  };
  const transferDeviceId = useRef(deviceId);
  transferDeviceId.current = deviceId;
  const transferImporter = useRef<ReturnType<typeof createTransferImporter<E2EEKeyPair>> | null>(null);
  const e2eeInitController = useRef<ReturnType<typeof createE2EEInitController<E2EEKeyPair>> | null>(null);
  const e2eeResetRunner = useRef<ReturnType<typeof createE2EEResetRunner<E2EEKeyPair, ProofInput>> | null>(null);

  if (!transferImporter.current) {
    transferImporter.current = createTransferImporter<E2EEKeyPair>({
      getState: () => transferState.current,
      consume: async (code) => {
        const id = transferDeviceId.current;
        if (!id) throw new Error('Identitas perangkat belum siap.');
        return consumeAndDecryptTransfer(code, id);
      },
      persist: (id, pair, assertCurrent) => secureStorage.setE2EEKeyPair(id, pair, undefined, assertCurrent),
      discard: (id, pair) => secureStorage.deleteE2EEKeyPair(id, pair.privateKeyHex),
      activate: (pair) => {
        e2eeInitController.current?.invalidate();
        transferState.current = { ...transferState.current, status: 'ready', hasKey: true };
        setE2eeKeyPair(pair);
        setE2eeStatus('ready');
        websocketClient.reset();
        websocketClient.connect(transferState.current.session!, transferDeviceId.current!);
      },
    });
  }

  if (!e2eeInitController.current) {
    e2eeInitController.current = createE2EEInitController<E2EEKeyPair>({
      getSession: () => ({
        userId: transferState.current.userId,
        session: transferState.current.session,
      }),
      getKeyPair: (uid) => secureStorage.getE2EEKeyPair(uid),
      generateKeyPair: generateE2EEKeyPair,
      updatePublicKey,
      saveKeyPair: (uid, pair, assertCurrent) =>
        secureStorage.setE2EEKeyPair(uid, pair, undefined, assertCurrent),
      deleteKeyPair: (uid, expectedPriv) => secureStorage.deleteE2EEKeyPair(uid, expectedPriv),
      setKeyPair: (pair) => {
        transferState.current = { ...transferState.current, hasKey: !!pair };
        setE2eeKeyPair(pair);
      },
      setStatus: (status) => {
        transferState.current = { ...transferState.current, status };
        setE2eeStatus(status);
      },
      onGoogleLinkFrozen: () => setGoogleLinkFrozen(true),
      onAccountSuspended: () => setAccountSuspended(true),
      isGoogleLinkRequiredError,
      isAccountSuspendedError,
    });
  }

  if (!e2eeResetRunner.current) {
    e2eeResetRunner.current = createE2EEResetRunner<E2EEKeyPair, ProofInput>({
      getSession: () => ({
        userId: transferState.current.userId,
        session: transferState.current.session,
      }),
      getDeviceId: async () => transferDeviceId.current || (await deviceIdService.getOrCreateDeviceId()),
      generateKeyPair: generateE2EEKeyPair,
      onStart: () => {
        transferImporter.current?.invalidate();
        e2eeInitController.current?.invalidate();
      },
      resetOnServer: (pair, currentDeviceId, proof) =>
        resetPublicKey(
          pair.publicKeyJWK,
          currentDeviceId,
          proof === undefined ? undefined : normalizeProof(proof)
        ),
      saveKeyPair: (uid, pair, assertCurrent) =>
        secureStorage.setE2EEKeyPair(uid, pair, undefined, assertCurrent),
      deleteKeyPair: (uid, expectedPriv) => secureStorage.deleteE2EEKeyPair(uid, expectedPriv),
      clearCaches: clearCryptoMemoryCaches,
      activate: (pair) => {
        transferState.current = { ...transferState.current, status: 'ready', hasKey: true };
        setE2eeKeyPair(pair);
        setE2eeStatus('ready');
      },
    });
  }

  const invalidateE2EEOperations = useCallback(() => {
    transferImporter.current?.invalidate();
    e2eeInitController.current?.invalidate();
    e2eeResetRunner.current?.invalidate();
  }, []);

  useEffect(() => () => invalidateE2EEOperations(), [invalidateE2EEOperations]);

  // Sinyal global: HTTP 403 ACCOUNT_SUSPENDED dari mana pun, atau penutupan WebSocket 4004.
  useEffect(
    () =>
      onAccountSuspended(() => {
        invalidateE2EEOperations();
        setAccountSuspended(true);
        websocketClient.disconnect();
      }),
    [invalidateE2EEOperations]
  );

  // Sinyal global: HTTP 403 GOOGLE_LINK_REQUIRED dari mana pun, atau penutupan WebSocket 4003.
  useEffect(
    () =>
      onGoogleLinkRequired(() => {
        invalidateE2EEOperations();
        setGoogleLinkFrozen(true);
        websocketClient.disconnect();
      }),
    [invalidateE2EEOperations]
  );

  const initE2EEForUser = useCallback(async (targetUserId: string, targetDeviceId: string) => {
    await e2eeInitController.current!.run(targetUserId, targetDeviceId);
  }, []);

  // Auto-init E2EE keys whenever user is authenticated but e2eeKeyPair is not yet loaded and status is uninitialized
  useEffect(() => {
    if (!user?.id || e2eeKeyPair || e2eeStatus !== 'uninitialized' || googleLinkFrozen || accountSuspended) return;
    const currentDeviceId = deviceId || '';
    if (currentDeviceId) {
      initE2EEForUser(user.id, currentDeviceId);
    }
  }, [user?.id, e2eeKeyPair, e2eeStatus, deviceId, initE2EEForUser, googleLinkFrozen, accountSuspended]);

  const initE2EEKeys = useCallback(async () => {
    if (!user?.id) return;
    const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
    await initE2EEForUser(user.id, currentDeviceId);
  }, [user?.id, deviceId, initE2EEForUser]);

  const resetE2EEKeys = useCallback(async (proof?: ProofInput) => {
    try {
      await e2eeResetRunner.current!.run(proof);
    } catch (err) {
      console.error('[AuthContext] resetE2EEKeys failed:', err);
      throw err;
    }
  }, []);

  const importTransferredKeyPair = useCallback((code: string, signal?: AbortSignal) => {
    return transferImporter.current!.run(code, signal);
  }, []);

  // Sliding renewal: perpanjang token saat sisa umurnya < 50% (saat app dibuka dan tiap kembali ke foreground).
  // Kegagalan apa pun (offline, timeout, 401 sesi) diabaikan: token lama tetap berlaku sampai habis dan logout
  // hanya dipicu oleh respons 401 pada request biasa.
  useEffect(() => {
    if (!token || !user?.id) return;
    let cancelled = false;
    let inFlight = false;

    const run = async () => {
      if (inFlight || !shouldRefreshToken(token)) return;
      inFlight = true;
      try {
        const res = await authApi.refresh();
        if (cancelled || !res.refreshed || !res.token) return;
        await secureStorage.setAuthToken(res.token);
        websocketClient.updateToken(res.token);
        setToken(res.token);
      } catch (err) {
        console.warn('[AuthContext] Token refresh skipped:', err);
      } finally {
        inFlight = false;
      }
    };

    run();
    const sub = AppState.addEventListener('change', (state) => {
      if (state === 'active') run();
    });
    return () => {
      cancelled = true;
      sub.remove();
    };
  }, [token, user?.id]);

  // Setup WebSocket session replaced handler
  useEffect(() => {
    websocketClient.onSessionReplaced((reason) => {
      invalidateE2EEOperations();
      console.warn('[AuthContext] Session replacement triggered:', reason);
      // Unsubscribe push token from backend
      notificationService.unsubscribeDevice().catch(() => {});
      // Purge local credentials and wipe derived E2EE keys from RAM
      clearCryptoMemoryCaches();
      secureStorage.clearSession();
      transferState.current = {
        ...transferState.current,
        userId: null,
        session: null,
        status: 'conflict',
        hasKey: false,
      };
      setUser((prev) => {
        if (prev?.id) {
          secureStorage.deleteE2EEKeyPair(prev.id).catch(() => {});
          clearLocalAccountData(prev.id);
        }
        return null;
      });
      setToken(null);
      setGoogleLinkFrozen(false);
      setAccountSuspended(false);
      setE2eeKeyPair(null);
      setE2eeStatus('conflict');
      setSessionReplacedMessage(reason || 'Akun Anda sedang aktif di perangkat lain. Sesi pada perangkat ini telah dihentikan.');
    });
  }, [invalidateE2EEOperations]);

  // Check saved session once device is ready
  useEffect(() => {
    if (!isDeviceReady) return;

    let mounted = true;

    async function checkExistingAuth() {
      try {
        const savedToken = await secureStorage.getAuthToken();
        const savedUser = await secureStorage.getUserData<User>();

        if (savedToken && savedUser) {
          // Optimistically restore session instantly (0ms splash screen release)
          if (mounted) {
            transferState.current = {
              ...transferState.current,
              userId: savedUser.id,
              session: savedToken,
            };
            setToken(savedToken);
            setUser(savedUser);
            setIsLoading(false);
          }

          await secureStorage.setCurrentUserId(savedUser.id);

          const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
          // Init E2EE asynchronously (single-flight deduplicated terhadap auto-init effect)
          initE2EEForUser(savedUser.id, currentDeviceId);

          // Register Push Notifications asynchronously
          notificationService.subscribeDevice().catch((err) => {
            console.warn('[AuthContext] Push subscribe on restore skipped:', err);
          });

          // Verify with server in background
          try {
            const freshUser = await authApi.getMe();
            if (mounted) {
              setUser(freshUser);
              await secureStorage.setUserData(freshUser);
              await secureStorage.setCurrentUserId(freshUser.id);
              const frozen = freshUser.google_link_frozen === true;
              const suspended = freshUser.account_suspended === true;
              setGoogleLinkFrozen(frozen);
              setAccountSuspended(suspended);
              // Akun beku/ditangguhkan tidak menyambung WebSocket (ditolak server); beku disambung setelah Google tertaut.
              if (!frozen && !suspended) {
                websocketClient.reset();
                websocketClient.connect(savedToken, currentDeviceId);
              }
            }
          } catch (err: any) {
            // If token expired or unauthorized (401), clean up
            if (err?.status === 401) {
              console.warn('[AuthContext] Stored token expired, clearing session.');
              invalidateE2EEOperations();
              clearCryptoMemoryCaches();
              await notificationService.unsubscribeDevice().catch(() => {});
              await secureStorage.clearSession();
              // Token habis bukan logout sukarela: cache lokal dipertahankan agar login ulang tidak mengunduh ulang
              // seluruh riwayat dan pesan yang sudah terhapus di server tidak hilang. Dibersihkan di
              // purgeStaleAccountData() bila yang login berikutnya akun berbeda.
              await secureStorage.setExpiredUserId(savedUser.id);
              if (mounted) {
                transferState.current = {
                  ...transferState.current,
                  userId: null,
                  session: null,
                  status: 'uninitialized',
                  hasKey: false,
                };
                setToken(null);
                setUser(null);
                setE2eeKeyPair(null);
                setE2eeStatus('uninitialized');
              }
            } else {
              // Network error or offline - keep cached session and attempt connect
              websocketClient.reset();
              websocketClient.connect(savedToken, currentDeviceId);
            }
          }
        }
      } catch (err) {
        console.error('[AuthContext] Failed to check saved auth:', err);
      } finally {
        if (mounted) {
          setIsLoading(false);
        }
      }
    }

    checkExistingAuth();

    return () => {
      mounted = false;
    };
  }, [isDeviceReady, deviceId, initE2EEForUser, invalidateE2EEOperations]);

  /**
   * Langkah bersama setelah server menerbitkan sesi (password maupun Google): simpan token, isolasi data akun lama,
   * inisialisasi kunci E2EE, daftar push, dan sambungkan WebSocket.
   */
  const startSession = useCallback(
    async (response: AuthTokenResponse, currentDeviceId: string, source: string) => {
      invalidateE2EEOperations();
      // Metode login dari server (akun Google-only atau berpassword) ikut disimpan di profil lokal.
      const sessionUser: User = {
        ...response.user,
        has_password: response.has_password ?? response.user.has_password,
        google_linked: response.google_linked ?? response.user.google_linked,
        google_email: response.google_email ?? response.user.google_email,
        google_link_required_by: response.google_link_required_by ?? response.user.google_link_required_by,
        google_link_frozen: response.google_link_frozen ?? response.user.google_link_frozen,
      };
      await secureStorage.setAuthToken(response.token);
      maintenanceStore.leaveFeatureNotice();
      await secureStorage.setUserData(sessionUser);
      await secureStorage.setCurrentUserId(sessionUser.id);
      await purgeStaleAccountData(sessionUser.id);

      transferState.current = {
        ...transferState.current,
        userId: sessionUser.id,
        session: response.token,
        status: 'uninitialized',
        hasKey: false,
      };
      setToken(response.token);
      setUser(sessionUser);
      setSessionReplacedMessage(null);

      // Akun beku (belum menautkan Google setelah batas waktu): berhenti di sini. E2EE, push, dan WebSocket ditolak server dan
      // baru dijalankan setelah Google tertaut (linkGoogleToCurrentAccount); layar penautan menggantikan aplikasi.
      const frozen = response.google_link_frozen === true;
      setGoogleLinkFrozen(frozen);
      // Login yang berhasil berarti akun tidak ditangguhkan (server menolak login akun ditangguhkan).
      setAccountSuspended(false);
      if (frozen) return;

      // Initialize E2EE Keys
      await initE2EEForUser(sessionUser.id, currentDeviceId);

      // Subscribe Push Notifications
      notificationService.subscribeDevice().catch((err) => {
        console.warn(`[AuthContext] Push subscribe on ${source} skipped:`, err);
      });

      // Connect WebSocket singleton
      websocketClient.reset();
      websocketClient.connect(response.token, currentDeviceId);
    },
    [initE2EEForUser, invalidateE2EEOperations]
  );

  const login = useCallback(
    async (credentials: Omit<LoginRequest, 'device_id'>) => {
      const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
      const response = await authApi.login({
        ...credentials,
        device_id: currentDeviceId,
      });
      await startSession(response, currentDeviceId, 'login');
    },
    [deviceId, startSession]
  );

  const register = useCallback(
    async (payload: RegisterRequest) => {
      const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
      const response = await authApi.register(payload);
      await startSession(response, currentDeviceId, 'register');
    },
    [deviceId, startSession]
  );

  const loginWithGoogle = useCallback(
    async (options: GoogleLoginOptions & { idToken?: string } = {}) => {
      // Percobaan ulang (mis. konfirmasi ganti perangkat) memakai ID token yang sama: tanpa pemilih akun kedua.
      let idToken = options.idToken;
      if (!idToken) {
        const identity = await signInWithGoogle();
        if (!identity) return null; // pengguna membatalkan
        idToken = identity.idToken;
      }

      const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
      let response;
      try {
        response = await authApi.googleSignIn(idToken, {
          device_id: currentDeviceId,
          confirm_override: options.confirm_override,
          kick_device_id: options.kick_device_id,
        });
      } catch (err) {
        // Konflik perangkat (409) harus bisa diulang dengan token yang sama: tempelkan pada galat.
        throw withGoogleIdToken(err, idToken);
      }

      if (isGoogleNotLinked(response)) {
        return {
          status: 'not_linked' as const,
          linkToken: response.link_token,
          email: response.email,
          expiresInSec: response.expires_in,
          idToken,
        };
      }
      await startSession(response, currentDeviceId, 'google login');
      return { status: 'signed_in' as const, idToken };
    },
    [deviceId, startSession]
  );

  const registerWithGoogle = useCallback(
    async ({ linkToken, username, displayName }: { linkToken: string; username: string; displayName?: string }) => {
      const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
      const response = await authApi.googleRegister({
        link_token: linkToken,
        username,
        display_name: displayName,
        device_id: currentDeviceId,
      });
      await startSession(response, currentDeviceId, 'google register');
    },
    [deviceId, startSession]
  );

  const linkGoogleToExistingAccount = useCallback(
    async ({
      linkToken,
      username,
      password,
      confirm_override,
      kick_device_id,
    }: { linkToken: string; username: string; password: string } & GoogleLoginOptions) => {
      const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
      const response = await authApi.googleLink({
        link_token: linkToken,
        username,
        password,
        device_id: currentDeviceId,
        confirm_override,
        kick_device_id,
      });
      await startSession(response, currentDeviceId, 'google link');
    },
    [deviceId, startSession]
  );

  const linkGoogleToCurrentAccount = useCallback(async () => {
    const identity = await signInWithGoogle();
    if (!identity) return false;
    await authApi.linkGoogleToAccount(identity.idToken);
    // Segarkan profil agar google_linked/has_password terbaru tersimpan.
    try {
      const fresh = await authApi.getMe();
      setUser(fresh);
      await secureStorage.setUserData(fresh);
    } catch (err) {
      console.warn('[AuthContext] Refresh profil setelah menautkan Google gagal:', err);
    }

    // Akun yang tadinya beku kini bebas: mulai seperti login baru. Kunci E2EE di-reset di state (bukan di penyimpanan) dan
    // status dikembalikan ke 'uninitialized' supaya efek inisialisasi memuat kunci tersimpan atau membuat kunci baru TEPAT SEKALI.
    if (googleLinkFrozenRef.current) {
      invalidateE2EEOperations();
      transferState.current = { ...transferState.current, status: 'uninitialized', hasKey: false };
      setE2eeKeyPair(null);
      setE2eeStatus('uninitialized');
      setGoogleLinkFrozen(false);
      try {
        const currentToken = await secureStorage.getAuthToken();
        const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
        notificationService.subscribeDevice().catch((err) => {
          console.warn('[AuthContext] Push subscribe setelah akun dibuka kembali dilewati:', err);
        });
        if (currentToken) {
          websocketClient.reset();
          websocketClient.connect(currentToken, currentDeviceId);
        }
      } catch (err) {
        console.warn('[AuthContext] Gagal memulai ulang koneksi setelah akun dibuka kembali:', err);
      }
    }
    return true;
  }, [deviceId, invalidateE2EEOperations]);

  const replaceGoogleOnCurrentAccount = useCallback(async () => {
    const oldIdentity = await signInWithGoogle();
    if (!oldIdentity) return false;
    const newIdentity = await signInWithGoogle();
    if (!newIdentity) return false;
    await authApi.replaceGoogle(oldIdentity.idToken, newIdentity.idToken);
    try {
      const fresh = await authApi.getMe();
      setUser(fresh);
      await secureStorage.setUserData(fresh);
    } catch (err) {
      console.warn('[AuthContext] Refresh profil setelah mengganti akun Google gagal:', err);
    }
    return true;
  }, []);

  // Akun ditangguhkan lalu dipulihkan moderator: pemilik cukup menekan "Periksa Status Akun", tanpa menutup aplikasi.
  // GET /api/auth/me diizinkan server untuk akun ditangguhkan, dan token tidak pernah dicabut saat penangguhan.
  const recheckAccountStatus = useCallback(async (): Promise<boolean> => {
    const fresh = await authApi.getMe();
    setUser(fresh);
    await secureStorage.setUserData(fresh);
    if (fresh.account_suspended === true) return false;

    // Mulai seperti login baru: kunci E2EE di-reset di state (bukan di penyimpanan) dan status dikembalikan ke
    // 'uninitialized' supaya efek inisialisasi memuat kunci tersimpan TEPAT SEKALI.
    const frozen = fresh.google_link_frozen === true;
    invalidateE2EEOperations();
    transferState.current = { ...transferState.current, status: 'uninitialized', hasKey: false };
    setE2eeKeyPair(null);
    setE2eeStatus('uninitialized');
    setGoogleLinkFrozen(frozen);
    setAccountSuspended(false);
    if (!frozen) {
      try {
        const currentToken = await secureStorage.getAuthToken();
        const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
        notificationService.subscribeDevice().catch((err) => {
          console.warn('[AuthContext] Push subscribe setelah penangguhan dicabut dilewati:', err);
        });
        if (currentToken) {
          websocketClient.reset();
          websocketClient.connect(currentToken, currentDeviceId);
        }
      } catch (err) {
        console.warn('[AuthContext] Gagal memulai ulang koneksi setelah penangguhan dicabut:', err);
      }
    }
    return true;
  }, [deviceId, invalidateE2EEOperations]);

  const logout = useCallback(async () => {
    invalidateE2EEOperations();
    setIsLoading(true);
    try {
      const currentDeviceId = deviceId || (await deviceIdService.getOrCreateDeviceId());
      // Disconnect socket immediately
      websocketClient.disconnect();

      // Unsubscribe Push Notifications
      try {
        await notificationService.unsubscribeDevice();
      } catch (err) {
        console.warn('[AuthContext] Push unsubscribe during logout failed:', err);
      }

      // Notify server (best effort with 30s timeout)
      try {
        await authApi.logout(currentDeviceId);
      } catch {
        // Continue logout locally even if server call fails
      }

      // Trusted Device Pattern (matches Next.js frontend IndexedDB behavior):
      // Do NOT delete the local E2EE keypair on normal logout so that when the user logs back in
      // on this trusted phone, the existing key is retained and past messages decrypt cleanly
      // without needing to re-scan the QR code every time.
      await secureStorage.clearSession();
      clearCryptoMemoryCaches();
      stickerStore.clearForLogout();
      signOutGoogleLocal().catch(() => {});
      const loggedOutUserId = user?.id;
      transferState.current = { ...transferState.current, userId: null, session: null, status: 'uninitialized', hasKey: false };
      setUser(null);
      setToken(null);
      setE2eeKeyPair(null);
      setE2eeStatus('uninitialized');
      setGoogleLinkFrozen(false);
      setAccountSuspended(false);
      setSessionReplacedMessage(null);
      websocketClient.reset();

      // Data lokal akun dihapus; kunci E2EE dan media dipertahankan (lihat clearLocalAccountData). Dijalankan setelah state
      // di-reset: antrean tulis MessageContext sudah dibuang saat user berganti.
      await clearLocalAccountData(loggedOutUserId);
    } finally {
      setIsLoading(false);
    }
  }, [deviceId, user?.id, invalidateE2EEOperations]);

  /**
   * Hapus akun permanen: server menghapus data dulu (error 401 = password salah, dilempar ke pemanggil dan tidak ada
   * yang berubah), baru data lokal dibersihkan termasuk kunci E2EE dan media (tidak ada akun lagi yang bisa memakainya).
   */
  const deleteAccount = useCallback(
    async (proof: ProofInput) => {
      await authApi.deleteAccount(normalizeProof(proof));
      invalidateE2EEOperations();

      const deletedUserId = user?.id;
      stickerStore.clearForLogout();
      websocketClient.disconnect();
      try {
        await notificationService.unsubscribeDevice();
      } catch {
        // Token push sudah dihapus server bersama akun
      }
      if (deletedUserId) {
        try {
          await secureStorage.deleteE2EEKeyPair(deletedUserId);
        } catch {}
      }
      clearCryptoMemoryCaches();
      await secureStorage.clearSession();
      signOutGoogleLocal().catch(() => {});
      transferState.current = { ...transferState.current, userId: null, session: null, status: 'uninitialized', hasKey: false };
      setUser(null);
      setToken(null);
      setE2eeKeyPair(null);
      setE2eeStatus('uninitialized');
      setGoogleLinkFrozen(false);
      setAccountSuspended(false);
      setSessionReplacedMessage(null);
      websocketClient.reset();
      await clearLocalAccountData(deletedUserId);
      await mediaCache.clearAll();
    },
    [user?.id, invalidateE2EEOperations]
  );

  const dismissSessionAlert = useCallback(async () => {
    setSessionReplacedMessage(null);
    try {
      await secureStorage.clearSession();
    } catch {
      // Best-effort cleanup
    }
    websocketClient.reset();
  }, []);

  const cancelKeyConflict = useCallback(async () => {
    invalidateE2EEOperations();
    setIsLoading(true);
    try {
      // Disconnect socket locally
      websocketClient.disconnect();
      websocketClient.reset();

      // Unsubscribe push token locally
      notificationService.unsubscribeDevice().catch(() => {});

      // Clear local storage ONLY (Do NOT call remote authApi.logout to preserve primary device session)
      if (user?.id) {
        try {
          await secureStorage.deleteE2EEKeyPair(user.id);
        } catch {}
      }
      clearCryptoMemoryCaches();
      await secureStorage.clearSession();

      const cancelledUserId = user?.id;
      transferState.current = { ...transferState.current, userId: null, session: null, status: 'uninitialized', hasKey: false };
      setUser(null);
      setToken(null);
      setE2eeKeyPair(null);
      setE2eeStatus('uninitialized');
      setGoogleLinkFrozen(false);
      setAccountSuspended(false);
      setSessionReplacedMessage(null);
      await clearLocalAccountData(cancelledUserId);
    } finally {
      setIsLoading(false);
    }
  }, [user?.id, invalidateE2EEOperations]);

  const updateCurrentUser = useCallback(async (updatedUser: User) => {
    setUser(updatedUser);
    await secureStorage.setUserData(updatedUser);
  }, []);

  return (
    <AuthContext.Provider
      value={{
        user,
        token,
        isAuthenticated: !!token && !!user && !googleLinkFrozen && !accountSuspended,
        // Penangguhan didahulukan dari pembekuan Google bila keduanya berlaku (menautkan Google tidak membuka penangguhan).
        isGoogleLinkFrozen: !!token && !!user && googleLinkFrozen && !accountSuspended,
        isAccountSuspended: !!token && !!user && accountSuspended,
        isLoading,
        sessionReplacedMessage,
        deleteAccount,
        e2eeKeyPair,
        e2eeStatus,
        initE2EEKeys,
        resetE2EEKeys,
        importTransferredKeyPair,
        login,
        register,
        loginWithGoogle,
        registerWithGoogle,
        linkGoogleToExistingAccount,
        linkGoogleToCurrentAccount,
        replaceGoogleOnCurrentAccount,
        recheckAccountStatus,
        logout,
        dismissSessionAlert,
        cancelKeyConflict,
        updateCurrentUser,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
};

export function useAuth(): AuthContextType {
  return useContext(AuthContext);
}
