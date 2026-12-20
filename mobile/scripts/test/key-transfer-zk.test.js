'use strict';
const assert = require('assert');
const Module = require('module');

const originalLoad = Module._load;
let lastUploadedSessionToken = null;
let lastUploadedBundle = null;
let lastConsumedSessionToken = null;

Module._load = function (request, ...rest) {
  if (request === '../api/transfer') {
    return {
      createTransferSession: async (sessionToken, encryptedBundle) => {
        lastUploadedSessionToken = sessionToken;
        lastUploadedBundle = encryptedBundle;
        return { expires_in: 300 };
      },
      consumeTransferSession: async (sessionToken) => {
        lastConsumedSessionToken = sessionToken;
        assert.equal(sessionToken, lastUploadedSessionToken, 'server lookup must match sessionToken');
        return { encrypted_bundle: lastUploadedBundle };
      },
    };
  }
  return originalLoad.call(this, request, ...rest);
};

const { loadFresh } = require('./_harness');
const modules = loadFresh(['services/crypto.ts', 'services/keyTransfer.ts']);

const {
  generateE2EEKeyPair,
  cachePeerPublicKey,
  getCachedPeerPublicKey,
  getOrDeriveRoomAESKey,
  peekRoomAESKey,
  clearCryptoMemoryCaches,
} = modules.crypto;

const {
  splitTransferCode,
  formatTransferCode,
  buildTransferQRUrl,
  parseTransferQRData,
  uploadTransferSession,
  consumeAndDecryptTransfer,
  decryptKeyBundleFromTransfer,
} = modules.keyTransfer;

(async () => {
  // 1. Zero-Knowledge split transfer: server only sees sessionId, NEVER wrappingKey
  const pair = generateE2EEKeyPair();
  const sessionId = '11'.repeat(32);
  const wrappingKey = '22'.repeat(32);

  await uploadTransferSession(pair, sessionId, wrappingKey);
  assert.equal(lastUploadedSessionToken, sessionId);
  assert.notEqual(lastUploadedSessionToken, wrappingKey);

  // Server holding sessionId + encryptedBundle MUST NOT be able to decrypt the bundle
  await assert.rejects(
    decryptKeyBundleFromTransfer(lastUploadedBundle, lastUploadedSessionToken),
    /Gagal mendekripsi/,
    'server must not be able to decrypt bundle with sessionToken alone'
  );

  // QR URL with #k= fragment parses cleanly and preserves both halves
  const qrUrl = buildTransferQRUrl('https://chat.wuzzhub.id', sessionId, wrappingKey);
  assert.equal(qrUrl, `https://chat.wuzzhub.id/transfer?token=${sessionId}#k=${wrappingKey}`);
  const parsedFromUrl = parseTransferQRData(qrUrl);
  assert.equal(parsedFromUrl, `${sessionId}.${wrappingKey}`);

  // Consuming via QR URL sends ONLY sessionId to server, decrypts locally with wrappingKey
  const imported = await consumeAndDecryptTransfer(qrUrl, 'new-device-id');
  assert.equal(lastConsumedSessionToken, sessionId);
  assert.deepEqual(imported, pair);

  // JSON format with k field
  const jsonSplit = splitTransferCode(JSON.stringify({ token: sessionId, k: wrappingKey }));
  assert.deepEqual(jsonSplit, { sessionToken: sessionId, wrappingKey });

  // Legacy single 64-hex token remains backward-compatible
  const legacyToken = 'aa'.repeat(32);
  assert.deepEqual(splitTransferCode(legacyToken), {
    sessionToken: legacyToken,
    wrappingKey: legacyToken,
  });
  assert.equal(formatTransferCode(legacyToken, legacyToken), legacyToken);

  // Invalid codes are rejected cleanly
  assert.equal(splitTransferCode('not-a-valid-token'), null);
  assert.equal(parseTransferQRData('https://chat.wuzzhub.id/transfer?token=short'), null);

  // 2. clearCryptoMemoryCaches zeroes derived AES bytes and clears both RAM maps
  const peer = generateE2EEKeyPair();
  cachePeerPublicKey('peer-1', peer.publicKeyJWK);
  const derived = getOrDeriveRoomAESKey(pair.privateKeyHex, peer.publicKeyJWK, 'dm_u1_u2');
  assert.equal(derived.length, 32);
  assert.equal(getCachedPeerPublicKey('peer-1'), peer.publicKeyJWK);
  assert.ok(peekRoomAESKey(pair.privateKeyHex, peer.publicKeyJWK, 'dm_u1_u2'));

  clearCryptoMemoryCaches();
  assert.equal(getCachedPeerPublicKey('peer-1'), undefined);
  assert.equal(peekRoomAESKey(pair.privateKeyHex, peer.publicKeyJWK, 'dm_u1_u2'), undefined);
  assert.ok(derived.every((b) => b === 0), 'derived AES key bytes must be zeroed in RAM');

  console.log('Zero-Knowledge key transfer + RAM crypto cache wipe: OK');
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
