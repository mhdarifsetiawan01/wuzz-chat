'use strict';

/**
 * Regression guard untuk mencegah crash React Native Fabric Android:
 *   Fatal Exception: com.facebook.react.bridge.JSApplicationIllegalArgumentException
 *   connectAnimatedNodes: Animated node with tag (child) [N] does not exist
 *
 * Penyebab utama di RN New Architecture (Fabric):
 * 1. Menukar Animated.Value secara kondisional dengan angka primitif di style/transform
 *    (mis. `scale: isSpeaking ? pulse : 1`) pada <Animated.View> yang sama.
 * 2. Memanggil `.interpolate(...)` langsung di body render / `.map()` tanpa `useRef`/`useMemo`,
 *    sehingga membuat & menghapus native AnimatedInterpolation node berulang di tiap re-render.
 */

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const MOBILE_SRC = path.resolve(__dirname, '../../src');

function readSrc(relPath) {
  return fs.readFileSync(path.join(MOBILE_SRC, relPath), 'utf8');
}

// 1. VoiceParticipantTile: wajib selalu mengikat `scale: pulse` tanpa ternary & tanpa useNativeDriver: true
const voiceTile = readSrc('components/voice/VoiceParticipantTile.tsx');
assert.doesNotMatch(
  voiceTile,
  /scale\s*:\s*isSpeaking\s*\?\s*pulse\s*:\s*1/,
  'VoiceParticipantTile.tsx dilarang menukar Animated.Value `pulse` secara kondisional dengan angka `1`.'
);
assert.match(
  voiceTile,
  /transform\s*:\s*\[\s*\{\s*scale\s*:\s*pulse\s*\}\s*\]/,
  'VoiceParticipantTile.tsx wajib selalu mengikat `transform: [{ scale: pulse }]` secara permanen.'
);
assert.doesNotMatch(
  voiceTile,
  /useNativeDriver\s*:\s*true/,
  'VoiceParticipantTile.tsx (di dalam Modal + FlatList) harus memakai useNativeDriver: false agar tidak memicu race NativeAnimatedNodesManager.'
);

// 2. GroupHeaderFanMenu: dilarang memanggil anim.interpolate() inline di dalam render .map()
const fanMenu = readSrc('components/voice/GroupHeaderFanMenu.tsx');
assert.doesNotMatch(
  fanMenu,
  /items\.map\([\s\S]*?anim\.interpolate\(/,
  'GroupHeaderFanMenu.tsx dilarang memanggil anim.interpolate() inline di dalam items.map() saat render.'
);
assert.match(
  fanMenu,
  /useMemo\(/,
  'GroupHeaderFanMenu.tsx harus me-memoize node animasi interpolasi dengan useMemo.'
);

// 3. MessageBubble: replyIconOpacity & replyIconScale wajib stabil di useRef/useMemo
const messageBubble = readSrc('components/MessageBubble.tsx');
assert.match(
  messageBubble,
  /replyIconOpacity\s*=\s*use(?:Ref|Memo)\(/,
  'MessageBubble.tsx wajib menyimpan replyIconOpacity (panX.interpolate) dalam useRef/useMemo.'
);
assert.match(
  messageBubble,
  /replyIconScale\s*=\s*use(?:Ref|Memo)\(/,
  'MessageBubble.tsx wajib menyimpan replyIconScale (panX.interpolate) dalam useRef/useMemo.'
);

// 4. MainTabNavigator: interpolasi tab button & slider wajib stabil di useRef/useMemo
const mainTabs = readSrc('navigation/MainTabNavigator.tsx');
assert.match(
  mainTabs,
  /iconScale\s*=\s*use(?:Ref|Memo)\(/,
  'MainTabNavigator.tsx wajib menyimpan iconScale dalam useRef/useMemo.'
);
assert.match(
  mainTabs,
  /iconLift\s*=\s*use(?:Ref|Memo)\(/,
  'MainTabNavigator.tsx wajib menyimpan iconLift dalam useRef/useMemo.'
);
assert.match(
  mainTabs,
  /iconOpacity\s*=\s*use(?:Ref|Memo)\(/,
  'MainTabNavigator.tsx wajib menyimpan iconOpacity dalam useRef/useMemo.'
);
assert.match(
  mainTabs,
  /translateX\s*=\s*use(?:Ref|Memo)\(/,
  'MainTabNavigator.tsx wajib menyimpan translateX (slide.interpolate) dalam useRef/useMemo.'
);

// 5. CameraQRScannerModal: laserTranslateY wajib stabil di useRef/useMemo
const qrScanner = readSrc('components/CameraQRScannerModal.tsx');
assert.match(
  qrScanner,
  /laserTranslateY\s*=\s*use(?:Ref|Memo)\(/,
  'CameraQRScannerModal.tsx wajib menyimpan laserTranslateY (scanAnim.interpolate) dalam useRef/useMemo.'
);

console.log('OK: animated-fabric-safety');
