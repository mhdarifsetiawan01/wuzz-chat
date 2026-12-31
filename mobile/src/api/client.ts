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
import { tStatic } from '../i18n/translate';
import {
  mapHttpResponseError,
  REQUEST_ABORTED_CODE,
} from '../utils/errorNormalizer';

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
    const maintenanceMsg = tStatic('global.maintenance.body');
    throw {
      status: 503,
      title: tStatic('global.maintenance.title'),
      detail: maintenanceMsg,
      message: maintenanceMsg,
      code: MAINTENANCE_MODE,
    } satisfies ApiError;
  }
  const { timeoutMs = API_CONFIG.TIMEOUT_MS, skipAuth = false, headers = {}, signal, ...restOptions } = options;

  if (signal?.aborted) {
    const abortedMsg = tStatic('common.error.cancelled');
    throw {
      status: 0,
      title: tStatic('common.notice'),
      detail: abortedMsg,
      message: abortedMsg,
      code: REQUEST_ABORTED_CODE,
    } satisfies ApiError;
  }

  const request = maintenanceStore.beginRequest();

  const controller = new AbortController();
  let timedOut = false;
  let callerAborted = false;
  let timer: ReturnType<typeof setTimeout> | null = null;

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
    ...(/^\/api\/feed(?:[/?]|$)/.test(cleanEndpoint) || cleanEndpoint === '/api/media/signed-upload-url?purpose=feed' ? { 'X-Feed-Privacy': '1' } : {}),
    ...(headers as Record<string, string>),
  };

  // Set Content-Type: application/json by default unless body is FormData (to allow boundary creation)
  const isFormData =
    (typeof FormData !== 'undefined' && restOptions.body instanceof FormData) ||
    (Boolean(restOptions.body) && typeof (restOptions.body as any).append === 'function');

  if (!requestHeaders['Content-Type'] && !isFormData) {
    requestHeaders['Content-Type'] = 'application/json';
  }

  try {
    if (!skipAuth) {
      const token = await secureStorage.getAuthToken();
      if (token) {
        requestHeaders['Authorization'] = `Bearer ${token}`;
      }
    }

    // Re-check caller abort setelah async getAuthToken() agar tidak salah diklasifikasi sebagai timeout 408
    if (signal?.aborted) {
      callerAborted = true;
      const abortedMsg = tStatic('common.error.cancelled');
      throw {
        status: 0,
        title: tStatic('common.notice'),
        detail: abortedMsg,
        message: abortedMsg,
        code: REQUEST_ABORTED_CODE,
      } satisfies ApiError;
    }

    signal?.addEventListener('abort', abortRequest);
    timer = setTimeout(() => {
      timedOut = true;
      controller.abort();
    }, timeoutMs);

    const response = await fetch(fullUrl, {
      ...restOptions,
      headers: requestHeaders,
      signal: controller.signal,
    });

    if (timer) {
      clearTimeout(timer);
      timer = null;
    }

    // Parse JSON safely — jangan pernah masukkan HTML/plain-text mentah ke data.message
    const responseText = await response.text();
    let data: any = null;
    if (responseText) {
      try {
        data = JSON.parse(responseText);
      } catch {
        data = null;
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

      const safeDetail = mapHttpResponseError(response.status, data);
      const inferredCode =
        data?.code ||
        (typeof data?.error === 'string' && /^[A-Z][A-Z0-9_]{2,}$/.test(data.error) ? data.error : undefined);
      const error: ApiError = {
        status: response.status,
        title: tStatic('common.error'),
        detail: safeDetail,
        message: safeDetail,
        code: inferredCode,
        data,
        active_devices: data?.active_devices,
      };
      throw error;
    }

    return data as T;
  } catch (err: any) {
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }

    // Jika error sudah berupa ApiError terstruktur (termasuk HTTP 4xx/5xx atau pre-abort),
    // teruskan langsung agar race timedOut tidak pernah menimpa respons HTTP server yang sah.
    if (typeof err?.status === 'number' && typeof err?.detail === 'string') {
      throw err;
    }

    if (err?.name === 'AbortError' || callerAborted || timedOut) {
      if (callerAborted && !timedOut) {
        const abortedMsg = tStatic('common.error.cancelled');
        const abortedError: ApiError = {
          status: 0,
          title: tStatic('common.notice'),
          detail: abortedMsg,
          message: abortedMsg,
          code: REQUEST_ABORTED_CODE,
        };
        throw abortedError;
      }
      const timeoutMsg = tStatic('common.error.timeout');
      const timeoutError: ApiError = {
        status: 408,
        title: tStatic('common.error'),
        detail: timeoutMsg,
        message: timeoutMsg,
      };
      throw timeoutError;
    }

    const offlineMsg = tStatic('common.error.offline');
    const networkError: ApiError = {
      status: 0,
      title: tStatic('common.error'),
      detail: offlineMsg,
      message: offlineMsg,
    };
    throw networkError;
  } finally {
    if (timer) clearTimeout(timer);
    signal?.removeEventListener('abort', abortRequest);
  }

  function abortRequest() {
    callerAborted = true;
    controller.abort();
  }
}
