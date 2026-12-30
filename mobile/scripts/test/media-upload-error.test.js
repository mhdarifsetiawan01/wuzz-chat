'use strict';
const assert = require('assert/strict');
const Module = require('module');
const { loadFresh } = require('./_harness');

// Ensure _harness installs its default stubs first, then layer our test stubs on top.
loadFresh([]);

let apiClientImpl = async () => ({ signed_url: 'https://r2.test/put', public_url: 'https://r2.test/pub' });
let uploadAsyncImpl = async () => ({ status: 200 });
let apiCalls = 0;

const original = Module._load;
Module._load = function (request, ...rest) {
  if (request === 'expo-file-system') {
    return { File: class { async bytes() { throw new Error('should not read bytes on network failure'); } } };
  }
  if (request === 'expo-file-system/legacy') {
    return {
      FileSystemUploadType: { BINARY_CONTENT: 0 },
      getInfoAsync: async () => ({ exists: true, isDirectory: false, size: 1024 }),
      readAsStringAsync: async () => { throw new Error('should not read base64 on network failure'); },
      createUploadTask: () => ({
        uploadAsync: () => uploadAsyncImpl(),
        cancelAsync: async () => {},
      }),
    };
  }
  if (request === './client') {
    return {
      apiClient: async (...args) => {
        apiCalls++;
        return apiClientImpl(...args);
      },
    };
  }
  if (request === '../utils/imagePrepUtils') {
    return { normalizeImageFileName: (n) => n || 'img.jpg' };
  }
  return original.call(this, request, ...rest);
};

const { media, errorNormalizer } = loadFresh(['api/media.ts', 'utils/errorNormalizer.ts']);
const { mediaApi } = media;
const { isTechnicalErrorText } = errorNormalizer;

(async () => {
  // 1. Offline during ticket fetch on file:// must NOT fallback to bytes read or double-call apiClient
  apiCalls = 0;
  apiClientImpl = async () => {
    throw { status: 0, title: 'Terjadi kesalahan', detail: 'Tidak ada koneksi internet. Periksa jaringan Anda lalu coba lagi.' };
  };
  await assert.rejects(
    mediaApi.uploadMedia('file:///tmp/photo.jpg', 'photo.jpg', 'image/jpeg'),
    (err) => {
      assert.equal(apiCalls, 1, 'Expected single ticket request without double-call');
      assert.equal(err.status, 0);
      assert.equal(isTechnicalErrorText(err.detail), false);
      return true;
    }
  );

  // 2. Storage PUT returns HTTP 502 -> must NOT leak "(status 502)"
  apiCalls = 0;
  apiClientImpl = async () => ({ signed_url: 'https://r2.test/put', public_url: 'https://r2.test/pub' });
  uploadAsyncImpl = async () => ({ status: 502 });
  await assert.rejects(
    mediaApi.uploadMedia('file:///tmp/photo.jpg', 'photo.jpg', 'image/jpeg'),
    (err) => {
      assert.equal(isTechnicalErrorText(err.message), false, `Leaked status in message: ${err.message}`);
      assert.equal(err.message.includes('502'), false);
      return true;
    }
  );

  // 3. Storage PUT throws raw Java OkHttp exception -> must NOT leak Java text
  uploadAsyncImpl = async () => {
    throw new Error('java.net.UnknownHostException: Unable to resolve host "r2.test"');
  };
  await assert.rejects(
    mediaApi.uploadMedia('file:///tmp/photo.jpg', 'photo.jpg', 'image/jpeg'),
    (err) => {
      assert.equal(isTechnicalErrorText(err.message), false, `Leaked Java error: ${err.message}`);
      return true;
    }
  );

  // 4. Video upload throws raw native error -> must NOT leak
  apiClientImpl = async () => ({
    signed_url: 'https://r2.test/vid',
    public_url: 'https://r2.test/vid.mp4',
    thumb_signed_url: 'https://r2.test/thumb',
  });
  uploadAsyncImpl = async () => {
    throw new Error('Software caused connection abort');
  };
  await assert.rejects(
    mediaApi.uploadVideo({ uri: 'file:///tmp/v.mp4', fileName: 'v.mp4', fileSize: 2048, thumbUri: 'file:///tmp/t.jpg', thumbSize: 512 }),
    (err) => {
      assert.equal(isTechnicalErrorText(err.message), false, `Leaked video upload error: ${err.message}`);
      return true;
    }
  );

  console.log('media-upload-error: PASS (no double-call offline, no status 502 leak, no Java/native leak)');
})().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
