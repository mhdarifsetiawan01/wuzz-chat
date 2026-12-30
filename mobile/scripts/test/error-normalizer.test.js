'use strict';
const assert = require('assert/strict');
const { loadFresh } = require('./_harness');

const { errorNormalizer } = loadFresh(['utils/errorNormalizer.ts']);
const {
  isTechnicalErrorText,
  sanitizeUserMessage,
  getUserErrorMessage,
  normalizeError,
  isNetworkOrServerError,
  isAbortedByCaller,
  REQUEST_ABORTED_CODE,
} = errorNormalizer;

// 1. Technical error strings must be detected & never leaked
const technicalSamples = [
  'Network request failed',
  'TypeError: Network request failed',
  'Failed to fetch',
  'Load failed',
  '<html><head><title>502 Bad Gateway</title></head></html>',
  '<!DOCTYPE html><html><body>503 Service Temporarily Unavailable</body></html>',
  'Server merespons dengan status 502',
  'Unggah ke penyimpanan gagal (status 503). Coba lagi.',
  'could not establish pc connection',
  'could not establish signal connection: Network request failed',
  'WebSocket gagal tersambung saat menjawab panggilan',
  'SDP panggilan masuk tidak tersedia atau tidak valid',
  'Modul audio WebRTC tidak tersedia di perangkat ini',
  'Source error',
  'com.google.android.exoplayer2.upstream.HttpDataSourceException',
  'Billing is unavailable',
  'E_SERVICE_ERROR',
  'KEY_ALREADY_REGISTERED',
  'Unauthorized',
  'Method not allowed',
  'pq: duplicate key value violates unique constraint',
  'sql: no rows in result set',
  'context deadline exceeded',
  'java.net.UnknownHostException: Unable to resolve host "api.wuzzhub.id"',
  'javax.net.ssl.SSLHandshakeException: Handshake failed',
  'Failed to connect to r2.cloudflarestorage.com/104.18.1.2:443',
  'Billing client not ready',
  'Prepare failed',
  'https://r2.cloudflarestorage.com/file?X-Amz-Signature=secret',
];

for (const sample of technicalSamples) {
  assert.equal(isTechnicalErrorText(sample), true, `Expected technical detection for: ${sample}`);
  assert.equal(sanitizeUserMessage(sample), null, `Expected null sanitize for: ${sample}`);
  const msg = getUserErrorMessage(new Error(sample), 'Fallback ramah');
  assert.equal(isTechnicalErrorText(msg), false, `Output still technical for ${sample}: ${msg}`);
}

// 2. Friendly domain validation & 429 messages must pass through without false positives
const friendlySamples = [
  'Username sudah digunakan. Silakan pilih username lain.',
  'Password salah. Periksa kembali lalu coba lagi.',
  'Anda bukan anggota grup ini.',
  'Batas waktu edit pesan sudah lewat.',
  'Pengguna sedang offline saat ini.',
  'Sesi transfer timeout, silakan buat kode QR baru.',
  'Batas unggah harian tercapai (100 file / 24 jam).',
  'Tautan harus diawali https://',
];
for (const sample of friendlySamples) {
  assert.equal(isTechnicalErrorText(sample), false, `False positive technical on: ${sample}`);
  assert.equal(getUserErrorMessage({ status: 400, detail: sample }), sample);
}
// HTTP 429 with specific domain message preserves it; generic/empty 429 falls back to rateLimited
assert.equal(
  getUserErrorMessage({ status: 429, detail: 'Batas unggah harian tercapai (100 file / 24 jam).' }),
  'Batas unggah harian tercapai (100 file / 24 jam).'
);
assert.equal(normalizeError({ status: 429, detail: 'RATE_LIMITED' }).kind, 'rate_limit');

// 2b. getNativeSdkErrorMessage never passes raw SDK strings through
assert.equal(
  errorNormalizer.getNativeSdkErrorMessage(new Error('Random unrecognized native engine fault'), 'Fallback SDK'),
  'Fallback SDK'
);
assert.equal(isNetworkOrServerError({ status: 400, detail: 'Sesi verifikasi timeout' }), false);

// 3. Status-based classification
assert.equal(normalizeError({ status: 0, detail: 'Network request failed' }).kind, 'offline');
assert.equal(normalizeError({ status: 408, detail: 'Request Timeout' }).kind, 'timeout');
assert.equal(normalizeError({ status: 429, detail: 'Too many requests' }).kind, 'rate_limit');
assert.equal(normalizeError({ status: 502, detail: '<html>502</html>' }).kind, 'server');
assert.equal(normalizeError({ status: 0, code: REQUEST_ABORTED_CODE }).kind, 'cancelled');
assert.equal(isAbortedByCaller({ status: 0, code: REQUEST_ABORTED_CODE }), true);
assert.equal(isNetworkOrServerError({ status: 0, code: REQUEST_ABORTED_CODE }), false);
assert.equal(isNetworkOrServerError({ status: 0 }), true);
assert.equal(isNetworkOrServerError({ status: 503 }), true);
assert.equal(isNetworkOrServerError({ status: 404 }), false);

console.log('error-normalizer: PASS (technical leak blocking, friendly passthrough, status classification)');
