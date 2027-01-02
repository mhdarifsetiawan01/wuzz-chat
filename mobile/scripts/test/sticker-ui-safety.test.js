'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const SRC = path.resolve(__dirname, '..', '..', 'src');
const read = (rel) => fs.readFileSync(path.join(SRC, rel), 'utf8');

// 1. StickerCatalogSheet.tsx wajib statusBarTranslucent & behavior height
const catalogSrc = read('components/stickers/StickerCatalogSheet.tsx');
assert.ok(
  catalogSrc.includes('statusBarTranslucent'),
  'StickerCatalogSheet harus menyertakan statusBarTranslucent pada Modal',
);

// 2. StickerPickerPanel.tsx: static numColumns={4}, tanpa AsyncStorage
const pickerSrc = read('components/stickers/StickerPickerPanel.tsx');
assert.ok(
  !pickerSrc.includes('numColumns={') || pickerSrc.includes('numColumns={NUM_COLUMNS}'),
  'StickerPickerPanel harus memakai numColumns statis',
);
assert.ok(
  !pickerSrc.includes('AsyncStorage'),
  'StickerPickerPanel tidak boleh memakai AsyncStorage',
);

// 3. MessageBubble.tsx: isSticker diperiksa sebelum isImage
const bubbleSrc = read('components/MessageBubble.tsx');
const idxSticker = bubbleSrc.indexOf('const isSticker');
const idxImage = bubbleSrc.indexOf('const isImage');
assert.ok(idxSticker !== -1 && idxImage !== -1 && idxSticker < idxImage, 'isSticker harus didefinisikan sebelum isImage');
assert.ok(bubbleSrc.includes('!isSticker'), 'isImage/isAudio/isDocument harus mengecualikan !isSticker');

// 4. ChatScreen.tsx: StickerCatalogSheet kondisional & ProPlanModal tidak terkunci di isParentGroup
const chatSrc = read('screens/ChatScreen.tsx');
assert.ok(
  chatSrc.includes('{showStickerCatalog ? (') || chatSrc.includes('{showStickerCatalog ? <StickerCatalogSheet'),
  'StickerCatalogSheet harus dirender secara kondisional',
);
assert.ok(
  !chatSrc.includes('isParentGroup && (\n        <ProPlanModal'),
  'ProPlanModal tidak boleh terkunci hanya di isParentGroup (stiker berjalan di DM & Grup)',
);

// 5. Security & Logout Isolation: userPlan tidak disimpan di katalog global & AuthContext panggil clearForLogout
const storeSrc = read('services/stickerStore.ts');
assert.ok(
  !storeSrc.includes('writeJsonFile(getCatalogUri(), {\n            packs: nextPacks,\n            userPlan:'),
  'userPlan tidak boleh ditulis ke cache katalog global (cegah kebocoran status PRO antar akun)',
);
const authSrc = read('context/AuthContext.tsx');
assert.ok(
  authSrc.includes('stickerStore.clearForLogout()'),
  'AuthContext harus memanggil stickerStore.clearForLogout() saat logout/hapus akun',
);

// 6. MessageActionSheet menyertakan statusBarTranslucent & ChatInputBar membuka picker saat focusStickerNonce berubah
const actionSheetSrc = read('components/MessageActionSheet.tsx');
assert.ok(
  actionSheetSrc.includes('statusBarTranslucent'),
  'MessageActionSheet harus menyertakan statusBarTranslucent pada Modal',
);
const inputBarSrc = read('components/ChatInputBar.tsx');
assert.ok(
  inputBarSrc.includes('focusStickerNonce'),
  'ChatInputBar harus menerima focusStickerNonce agar pemilihan pack dari katalog membuka picker',
);

// 7. ChatMediaGalleryModal mengecualikan stiker & MessageBubble skip mediaCache untuk stiker
const gallerySrc = read('components/ChatMediaGalleryModal.tsx');
assert.ok(
  gallerySrc.includes("msg.media_type === 'sticker'"),
  'ChatMediaGalleryModal harus mengecualikan pesan stiker agar tidak masuk galeri foto/video',
);
assert.ok(
  bubbleSrc.includes("message.media_type !== 'sticker'"),
  'MessageBubble harus melewatkan lookup mediaCache untuk pesan stiker',
);

// 8. Live-device QA guards: BackHandler close picker, safe-area bottom insets di picker, & quotePreview sticker
assert.ok(
  inputBarSrc.includes('BackHandler.addEventListener') && inputBarSrc.includes('closePickerNonce'),
  'ChatInputBar harus menutup picker lewat BackHandler Android dan closePickerNonce',
);
assert.ok(
  pickerSrc.includes('useSafeAreaInsets') && pickerSrc.includes('onClose'),
  'StickerPickerPanel harus menyertakan safe-area bottom insets dan tombol tutup onClose',
);
const quoteSrc = read('utils/quotePreview.ts');
assert.ok(
  quoteSrc.includes("source.media_type === 'sticker'") &&
    quoteSrc.indexOf("source.media_type === 'sticker'") < quoteSrc.indexOf('source.media_url'),
  'quotePreview.ts harus mengenali media_type sticker sebelum media_url agar tidak tampil sebagai Foto',
);

// 9. FCM / Push Notification guard: background task & Web SW wajib menangani case 'sticker'
const bgNotifSrc = read('services/notificationBackgroundTask.ts');
assert.ok(
  bgNotifSrc.includes("case 'sticker':"),
  'notificationBackgroundTask.ts wajib menangani case sticker agar FCM tidak jatuh ke Mengirim lampiran',
);

console.log('✅ sticker-ui-safety.test.js PASS');
