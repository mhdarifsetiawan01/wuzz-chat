'use strict';
/**
 * Regression guard: memastikan pola kebocoran pesan error teknis / kode HTTP / HTML / SDK
 * tidak pernah kembali ke file kritis mobile.
 */
const assert = require('assert/strict');
const fs = require('fs');
const path = require('path');

const MOBILE_ROOT = path.resolve(__dirname, '../..');
const read = (rel) => fs.readFileSync(path.join(MOBILE_ROOT, rel), 'utf8');

// 1. api/client.ts tidak boleh meneruskan raw err.message / responseText HTML / "Server merespons dengan status"
const clientSrc = read('src/api/client.ts');
assert.equal(clientSrc.includes('data = { message: responseText }'), false, 'client.ts must not put raw HTML responseText into data.message');
assert.equal(clientSrc.includes('Server merespons dengan status'), false, 'client.ts must not leak HTTP status text');
assert.equal(clientSrc.includes('detail: err.message'), false, 'client.ts must not leak raw fetch err.message on offline');

// 2. api/media.ts tidak boleh membocorkan "(status ${...})"
const mediaSrc = read('src/api/media.ts');
assert.equal(/\(status \$\{/.test(mediaSrc), false, 'media.ts must not leak raw HTTP status in upload errors');

// 3. VideoPlayerModal.tsx tidak boleh menginterpolasi error.message ExoPlayer/AVPlayer
const videoModalSrc = read('src/components/VideoPlayerModal.tsx');
assert.equal(videoModalSrc.includes('error?.message'), false, 'VideoPlayerModal must not display raw ExoPlayer/AVPlayer error.message');

// 4. LiveMediaViewport.tsx tidak boleh langsung mempassing err?.message ke setMediaError
const liveViewportSrc = read('src/components/live/LiveMediaViewport.tsx');
assert.equal(liveViewportSrc.includes('setMediaError(err?.message'), false, 'LiveMediaViewport must sanitize LiveKit onError via getUserErrorMessage');

// 5. CallContext.tsx & webrtcService.ts tidak boleh membocorkan jargon WebSocket/SDP/WebRTC ke user
const callCtxSrc = read('src/context/CallContext.tsx');
assert.equal(callCtxSrc.includes('WebSocket gagal tersambung'), false, 'CallContext must not expose WebSocket jargon to users');
const webrtcSrc = read('src/services/webrtcService.ts');
assert.equal(webrtcSrc.includes('SDP panggilan masuk'), false, 'webrtcService must not expose SDP jargon to users');
assert.equal(webrtcSrc.includes('Modul audio WebRTC'), false, 'webrtcService must not expose WebRTC jargon to users');

// 6. OfficialMediaPlayer.tsx wajib memiliki renderError & onError untuk WebView offline
const officialMediaSrc = read('src/components/feed/OfficialMediaPlayer.tsx');
assert.equal(officialMediaSrc.includes('renderError={renderWebViewError}'), true, 'OfficialMediaPlayer WebView must define renderError');
assert.equal(officialMediaSrc.includes('onError={() => setWebViewFailed(true)}'), true, 'OfficialMediaPlayer WebView must handle onError');

// 7. GroupInfoScreen.tsx & GroupSettingsScreen.tsx wajib memiliki retry offline state
const groupInfoSrc = read('src/screens/GroupInfoScreen.tsx');
assert.equal(groupInfoSrc.includes('showInitialLoadError'), true, 'GroupInfoScreen must render dedicated offline error state with retry');
const groupSettingsSrc = read('src/screens/GroupSettingsScreen.tsx');
assert.equal(groupSettingsSrc.includes("detRes.status === 'rejected'"), true, 'GroupSettingsScreen must detect and display load failure with retry');

console.log('error-leak-guard: PASS (client, media, video player, LiveKit, WebRTC, WebView, GroupInfo/Settings guards)');
