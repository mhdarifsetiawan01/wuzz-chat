'use strict';
const assert = require('assert');
const { loadFresh, state } = require('./_harness');

// Stub react-native-compressor sebelum memuat services/imagePrep
const Module = require('module');
const origLoad = Module._load;
Module._load = function (request, ...rest) {
  if (request === 'react-native-compressor') {
    return { Image: { compress: async (uri) => uri } };
  }
  return origLoad.call(this, request, ...rest);
};

const { imagePrepUtils, imagePrep } = loadFresh(['utils/imagePrepUtils.ts', 'services/imagePrep.ts']);
const {
  normalizeImageFileName,
  replaceExtensionWithJpg,
  resolveImageCompressionOptions,
  shouldSkipImageCompression,
} = imagePrepUtils;
const { prepareImageForUpload, cleanupTempImageUri } = imagePrep;

async function run() {
  // 1. normalizeImageFileName: tanpa ekstensi + MIME berbeda
  assert.strictEqual(normalizeImageFileName('foto_liburan', 'image/jpeg'), 'foto_liburan.jpg');
  assert.strictEqual(normalizeImageFileName('diagram', 'image/png'), 'diagram.png');
  assert.strictEqual(normalizeImageFileName('anim', 'image/gif'), 'anim.gif');
  assert.strictEqual(normalizeImageFileName('banner', 'image/webp'), 'banner.webp');
  assert.strictEqual(normalizeImageFileName('ios_shot', 'image/heic'), 'ios_shot.heic');
  assert.strictEqual(normalizeImageFileName('tanpa_mime', ''), 'tanpa_mime.jpg');

  // 2. normalizeImageFileName: ekstensi valid tetap & karakter berbahaya dibersihkan
  assert.strictEqual(normalizeImageFileName('photo.PNG', 'image/png'), 'photo.PNG');
  assert.strictEqual(normalizeImageFileName('a/b\\c..d?e.jpg', 'image/jpeg'), 'a_b_c.d_e.jpg');
  const emptyRes = normalizeImageFileName('', 'image/webp', 'feed');
  assert.match(emptyRes, /^feed_\d+\.webp$/);

  // 3. replaceExtensionWithJpg
  assert.strictEqual(replaceExtensionWithJpg('IMG_001.HEIC'), 'IMG_001.jpg');
  assert.strictEqual(replaceExtensionWithJpg('noext'), 'noext.jpg');

  // 4. shouldSkipImageCompression
  assert.strictEqual(shouldSkipImageCompression('lucu.gif', 'image/jpeg'), true);
  assert.strictEqual(shouldSkipImageCompression('lucu', 'image/gif'), true);
  assert.strictEqual(shouldSkipImageCompression('foto.jpg', 'image/jpeg'), false);
  assert.strictEqual(shouldSkipImageCompression('foto.heic', 'image/heic'), false);

  // 5. resolveImageCompressionOptions
  assert.deepStrictEqual(resolveImageCompressionOptions('avatar'), {
    compressionMethod: 'manual',
    maxWidth: 640,
    maxHeight: 640,
    quality: 0.82,
    output: 'jpg',
  });
  assert.deepStrictEqual(resolveImageCompressionOptions('feed'), {
    compressionMethod: 'manual',
    maxWidth: 1600,
    maxHeight: 1600,
    quality: 0.8,
    output: 'jpg',
  });

  // 6. prepareImageForUpload: kompresi sukses -> ekstensi .jpg & image/jpeg
  let seenOpts = null;
  const compressedRes = await prepareImageForUpload('file:///cache/raw.heic', {
    fileName: 'IMG_1024.HEIC',
    mimeType: 'image/heic',
    profile: 'feed',
    compressor: async (uri, opts) => {
      seenOpts = opts;
      return 'file:///cache/compressed.jpg';
    },
  });
  assert.strictEqual(seenOpts.maxWidth, 1600);
  assert.strictEqual(compressedRes.uri, 'file:///cache/compressed.jpg');
  assert.strictEqual(compressedRes.fileName, 'IMG_1024.jpg');
  assert.strictEqual(compressedRes.mimeType, 'image/jpeg');
  assert.strictEqual(compressedRes.compressed, true);

  // 7. prepareImageForUpload: GIF dilewati tanpa memanggil compressor
  let called = false;
  const gifRes = await prepareImageForUpload('file:///cache/anim.gif', {
    fileName: 'anim',
    mimeType: 'image/gif',
    profile: 'chat',
    compressor: async () => {
      called = true;
      return 'file:///cache/should-not.jpg';
    },
  });
  assert.strictEqual(called, false);
  assert.strictEqual(gifRes.compressed, false);
  assert.strictEqual(gifRes.fileName, 'anim.gif');
  assert.strictEqual(gifRes.mimeType, 'image/gif');

  // 8. prepareImageForUpload: fallback aman saat kompresor gagal
  const warnOrig = console.warn;
  console.warn = () => {};
  const fallbackRes = await prepareImageForUpload('file:///cache/bad.png', {
    fileName: 'bad.png',
    mimeType: 'image/png',
    profile: 'avatar',
    compressor: async () => {
      throw new Error('corrupt image');
    },
  });
  console.warn = warnOrig;
  assert.strictEqual(fallbackRes.uri, 'file:///cache/bad.png');
  assert.strictEqual(fallbackRes.fileName, 'bad.png');
  assert.strictEqual(fallbackRes.mimeType, 'image/png');
  assert.strictEqual(fallbackRes.compressed, false);

  // 9. cleanupTempImageUri: hanya hapus file temp berbeda dari sumber
  state.fs.files.set('file:///cache/orig.jpg', { size: 100 });
  state.fs.files.set('file:///cache/temp.jpg', { size: 50 });
  await cleanupTempImageUri('file:///cache/orig.jpg', 'file:///cache/orig.jpg');
  assert.strictEqual(state.fs.files.has('file:///cache/orig.jpg'), true);
  await cleanupTempImageUri('file:///cache/orig.jpg', 'file:///cache/temp.jpg');
  assert.strictEqual(state.fs.files.has('file:///cache/temp.jpg'), false);

  console.log('image-prep.test.js PASS');
}

run().catch((err) => {
  console.error(err);
  process.exit(1);
});
