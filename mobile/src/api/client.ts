/**
 * WuzzChat REST API Client
 * Wraps fetch with AbortController 15-second timeout and canonical headers.
 * Strictly adheres to Mandatory Slow & Flaky Server Resilience Rule.
 */

import { Platform } from 'react-native';
import { secureStorage } from '../services/secureStorage';
import { API_CONFIG, getBaseApiUrl } from './config';
import { ApiError } from './types';
import { APP_CHANNEL, getAppVersionInfo, notifyForceUpdateRequired } from '../utils/appVersion';
import { GOOGLE_LINK_REQUIRED, notifyGoogleLinkRequired } from '../utils/linkFrozen';
import { ACCOUNT_SUSPENDED, notifyAccountSuspended } from '../utils/accountSuspended';
import { maintenanceStore, MAINTENANCE_MODE } from '../services/maintenanceStore';
import { appConfigStore } from '../services/appConfigStore';

export interface RequestOptions extends RequestInit {
  timeoutMs?: number;
  skipAuth?: boolean;
}

export async function apiClient<T>(
  endpoint: string,
  options: RequestOptions = {}
): Promise<T> {
  const cleanEndpoint = endpoint.startsWith('/') ? endpoint : `/${endpoint}`;
  const maintenance = maintenanceStore.getSnapshot();
  const authDuringFeature = maintenance?.mode === 'feature' && (
    cleanEndpoint === '/api/auth/login' || cleanEndpoint === '/api/auth/google' || cleanEndpoint === '/api/auth/logout'
  );
  if (maintenance && !authDuringFeature) {
    throw { status: 503, title: MAINTENANCE_MODE, detail: 'Wuzz Chat sedang dalam pemeliharaan.', code: MAINTENANCE_MODE } satisfies ApiError;
  }
  const { timeoutMs = API_CONFIG.TIMEOUT_MS, skipAuth = false, headers = {}, signal, ...restOptions } = options;
  const request = maintenanceStore.beginRequest();

  const controller = new AbortController();
  const timer = setTimeout(() => {
    controller.abort();
  }, timeoutMs);

  const baseUrl = getBaseApiUrl();
  const fullUrl = `${baseUrl}${cleanEndpoint}`;

  const appInfo = getAppVersionInfo();

  const requestHeaders: Record<string, string> = {
    'Accept': 'application/json',
    'User-Agent': `WuzzChat-Mobile/${appInfo.version} (${Platform.OS === 'ios' ? 'iOS' : 'Android'}; Mobile; React-Native)`,
    'X-Device-Platform': API_CONFIG.PLATFORM,
    'X-Tenant-ID': API_CONFIG.TENANT_ID,
    'X-App-Version': appInfo.version,
    'X-App-Build': String(appInfo.buildNumber),
    'X-App-Channel': APP_CHANNEL,
    'X-Client-ID': appInfo.clientId,
    ...(headers as Record<string, string>),
  };

  // Set Content-Type: application/json by default unless body is FormData (to allow boundary creation)
  const isFormData =
    (typeof FormData !== 'undefined' && restOptions.body instanceof FormData) ||
    (Boolean(restOptions.body) && typeof (restOptions.body as any).append === 'function');

  if (!requestHeaders['Content-Type'] && !isFormData) {
    requestHeaders['Content-Type'] = 'application/json';
  }

  if (!skipAuth) {
    const token = await secureStorage.getAuthToken();
    if (token) {
      requestHeaders['Authorization'] = `Bearer ${token}`;
    }
  }

  try {
    // Keep the timeout while also allowing a closed screen/session to cancel its request.
    if (signal?.aborted) controller.abort();
    signal?.addEventListener('abort', abortRequest);
    const response = await fetch(fullUrl, {
      ...restOptions,
      headers: requestHeaders,
      signal: controller.signal,
    });

    clearTimeout(timer);

    // Parse JSON safely
    const responseText = await response.text();
    let data: any = null;
    if (responseText) {
      try {
        data = JSON.parse(responseText);
      } catch {
        data = { message: responseText };
      }
    }

    if (!response.ok) {
      maintenanceStore.observe(request, response.status, data, response.headers?.get('Retry-After') ?? null);

      if (response.status === 426 && data?.code === 'UPGRADE_REQUIRED') {
        // Operasi pertemanan lama ditutup saat cutover. Segarkan mode tanpa memaksa update aplikasi.
        void appConfigStore.refresh(true);
      } else if (response.status === 426) {
        notifyForceUpdateRequired({
          error: data?.error || 'APP_UPDATE_REQUIRED',
          message: data?.message || 'Versi aplikasi Anda sudah tidak didukung. Silakan perbarui aplikasi untuk melanjutkan.',
          min_build: data?.min_build,
          update_url: data?.update_url,
        });
      }

      // Akun dibekukan (belum menautkan Google setelah batas waktu): beri tahu seluruh aplikasi agar menampilkan layar penautan.
      if (response.status === 403 && data?.code === GOOGLE_LINK_REQUIRED) {
        notifyGoogleLinkRequired();
      }

      // Akun ditangguhkan moderator: seluruh aplikasi menampilkan layar khusus (hanya keluar, hubungi support, hapus akun).
      if (response.status === 403 && data?.code === ACCOUNT_SUSPENDED) {
        notifyAccountSuspended();
      }

      const error: ApiError = {
        status: response.status,
        title: data?.title || data?.error || 'Request Error',
        detail: data?.detail || data?.message || data?.error || `Server merespons dengan status ${response.status}`,
        code: data?.code,
        data,
        active_devices: data?.active_devices,
      };
      throw error;
    }

    return data as T;
  } catch (err: any) {
    clearTimeout(timer);

    if (err.name === 'AbortError') {
      const timeoutError: ApiError = {
        status: 408,
        title: 'Request Timeout',
        detail: `Koneksi ke server terputus karena batas waktu (${timeoutMs / 1000} detik) terlampaui. Periksa jaringan Anda.`,
      };
      throw timeoutError;
    }

    if (err.status && err.detail) {
      throw err;
    }

    const networkError: ApiError = {
      status: 0,
      title: 'Koneksi Gagal',
      detail: err.message || 'Tidak dapat terhubung ke server WuzzChat.',
    };
    throw networkError;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abortRequest);
  }

  function abortRequest() { controller.abort(); }
}
