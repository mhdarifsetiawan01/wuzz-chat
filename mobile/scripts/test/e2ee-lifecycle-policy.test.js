'use strict';
/**
 * Unit & regression tests for E2EE lifecycle state machine & ownership-proof policy:
 * - resetE2EEKeys never unmounts KeyConflictModal (never sets 'loading' or 'error' on failure)
 * - initE2EEForUser single-flight deduplication on cold start & stale-generation isolation
 * - resolveOwnershipProofPolicy aligns mobile UI with backend HIGH-04 (password required when hasPassword=true)
 * - Static regression guards on AuthContext, KeyConflictModal, DeleteAccountModal, E2EEKeyModal, SettingsScreen
 */
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadFresh } = require('./_harness');

const mobileRoot = path.resolve(__dirname, '..', '..');

const {
  resolveOwnershipProofPolicy,
  createE2EEInitController,
  createE2EEResetRunner,
} = loadFresh(['services/e2eeLifecyclePolicy.ts']).e2eeLifecyclePolicy;

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

(async () => {
  // ── 1. Ownership Proof Policy (Backend HIGH-04 parity) ────────────────────
  assert.deepEqual(
    resolveOwnershipProofPolicy(true, true),
    { usePassword: true, canChooseGoogle: false },
    'Akun ber-password + Google tertaut wajib pakai password (HIGH-04)'
  );
  assert.deepEqual(
    resolveOwnershipProofPolicy(true, false),
    { usePassword: true, canChooseGoogle: false },
    'Akun password-only wajib pakai password'
  );
  assert.deepEqual(
    resolveOwnershipProofPolicy(false, true),
    { usePassword: false, canChooseGoogle: false },
    'Akun Google-only memakai verifikasi Google'
  );
  assert.deepEqual(
    resolveOwnershipProofPolicy(undefined, true),
    { usePassword: true, canChooseGoogle: false },
    'Default hasPassword=undefined fail-closed ke password'
  );

  // ── 2. Reset Runner: keeps e2eeStatus='conflict' during flight & on errors ─
  {
    let status = 'conflict';
    let keyPair = null;
    let session = { userId: 'u-1', session: 'tok-1' };
    const statusHistory = [];
    const saved = [];
    const discarded = [];
    let cachesCleared = 0;
    let invalidatedOthers = 0;
    let serverCalls = 0;
    let serverGate = null;
    let nextPairId = 0;

    const runner = createE2EEResetRunner({
      getSession: () => session,
      getDeviceId: async () => 'dev-1',
      generateKeyPair: () => {
        nextPairId++;
        return { privateKeyHex: `priv-${nextPairId}`, publicKeyJWK: `pub-${nextPairId}` };
      },
      onStart: () => { invalidatedOthers++; },
      resetOnServer: async (_pair, _dev, _proof) => {
        serverCalls++;
        if (serverGate) return serverGate.promise;
      },
      saveKeyPair: async (uid, pair, assertCurrent) => {
        assertCurrent();
        saved.push([uid, pair]);
      },
      deleteKeyPair: async (uid, expectedPriv) => {
        discarded.push([uid, expectedPriv]);
      },
      clearCaches: () => { cachesCleared++; },
      activate: (pair) => {
        keyPair = pair;
        status = 'ready';
        statusHistory.push('ready');
      },
    });

    // 2a. Failed reset (HTTP 401): modal MUST stay open (status remains 'conflict'), lock released
    serverGate = deferred();
    const failed401 = runner.run({ password: 'wrong' });
    assert.equal(status, 'conflict', 'Status tidak boleh berubah ke loading saat reset berjalan');
    // Double-tap while in flight must be rejected without second server call
    await assert.rejects(runner.run({ password: 'wrong' }), /sedang diproses/i);
    assert.equal(serverCalls, 1, 'Double-tap tidak boleh memicu request server kedua');

    const err401 = Object.assign(new Error('Password salah'), { status: 401, code: 'INVALID_CREDENTIALS' });
    serverGate.reject(err401);
    await assert.rejects(failed401, (e) => e === err401);
    assert.equal(status, 'conflict', 'Status harus tetap conflict setelah gagal 401 (bukan error)');
    assert.equal(statusHistory.length, 0);
    assert.equal(saved.length, 0);
    assert.equal(keyPair, null);
    assert.equal(cachesCleared, 0);

    // 2b. Retry after failure succeeds: activates 'ready' ONLY after server + storage succeed
    serverGate = deferred();
    const retryOk = runner.run({ password: 'correct' });
    assert.equal(status, 'conflict', 'Status tetap conflict sampai server & storage selesai');
    serverGate.resolve();
    await retryOk;
    assert.equal(status, 'ready');
    assert.deepEqual(statusHistory, ['ready']);
    assert.equal(saved.length, 1);
    assert.equal(saved[0][0], 'u-1');
    assert.equal(keyPair.privateKeyHex, 'priv-2');
    assert.equal(cachesCleared, 1);
    assert.equal(invalidatedOthers, 2);
  }

  // ── 3. Reset Runner: storage failure keeps 'conflict' & allows retry ───────
  {
    let status = 'conflict';
    let failStorage = true;
    const runner = createE2EEResetRunner({
      getSession: () => ({ userId: 'u-1', session: 'tok-1' }),
      getDeviceId: async () => 'dev-1',
      generateKeyPair: () => ({ privateKeyHex: 'p1', publicKeyJWK: 'j1' }),
      onStart: () => {},
      resetOnServer: async () => {},
      saveKeyPair: async () => {
        if (failStorage) throw new Error('Keystore locked');
      },
      deleteKeyPair: async () => {},
      clearCaches: () => {},
      activate: () => { status = 'ready'; },
    });

    await assert.rejects(runner.run({ password: 'ok' }), /Keystore locked/);
    assert.equal(status, 'conflict', 'Gagal simpan SecureStore tidak boleh mengubah status dari conflict');
    failStorage = false;
    await runner.run({ password: 'ok' });
    assert.equal(status, 'ready');
  }

  // ── 4. Reset Runner: invalidated mid-write discards orphaned key ───────────
  {
    let status = 'conflict';
    let session = { userId: 'u-1', session: 'tok-1' };
    const persistGate = deferred();
    const discarded = [];
    let activated = 0;

    const runner = createE2EEResetRunner({
      getSession: () => session,
      getDeviceId: async () => 'dev-1',
      generateKeyPair: () => ({ privateKeyHex: 'orphan-priv', publicKeyJWK: 'orphan-pub' }),
      onStart: () => {},
      resetOnServer: async () => {},
      saveKeyPair: async () => persistGate.promise,
      deleteKeyPair: async (uid, priv) => { discarded.push([uid, priv]); },
      clearCaches: () => {},
      activate: () => { activated++; status = 'ready'; },
    });

    const p = runner.run({ password: 'ok' });
    await Promise.resolve();
    await Promise.resolve();
    session = { userId: null, session: null };
    runner.invalidate();
    persistGate.resolve();
    await assert.rejects(p, /dibatalkan/i);
    assert.deepEqual(discarded, [['u-1', 'orphan-priv']], 'Kunci yatim setelah sesi berubah wajib dihapus');
    assert.equal(activated, 0);
    assert.equal(status, 'conflict');
  }

  // ── 5. Reset Runner: unauthenticated throws immediately ────────────────────
  {
    const runner = createE2EEResetRunner({
      getSession: () => ({ userId: null, session: null }),
      getDeviceId: async () => 'dev-1',
      generateKeyPair: () => ({ privateKeyHex: 'p', publicKeyJWK: 'j' }),
      onStart: () => {},
      resetOnServer: async () => { throw new Error('should not call'); },
      saveKeyPair: async () => {},
      deleteKeyPair: async () => {},
      clearCaches: () => {},
      activate: () => {},
    });
    await assert.rejects(runner.run({ password: 'x' }), /tidak terotentikasi/i);
  }

  // ── 6. Init Controller: single-flight cold start deduplication ─────────────
  {
    let getCalls = 0;
    let genCalls = 0;
    let updateCalls = 0;
    const saved = [];
    const statuses = [];
    const updateGate = deferred();

    const init = createE2EEInitController({
      getSession: () => ({ userId: 'u-fresh', session: 'tok-1' }),
      getKeyPair: async () => { getCalls++; return null; },
      generateKeyPair: () => { genCalls++; return { privateKeyHex: `p-${genCalls}`, publicKeyJWK: `j-${genCalls}` }; },
      updatePublicKey: async () => { updateCalls++; return updateGate.promise; },
      saveKeyPair: async (uid, pair) => { saved.push([uid, pair]); },
      deleteKeyPair: async () => {},
      setKeyPair: () => {},
      setStatus: (s) => { statuses.push(s); },
      onGoogleLinkFrozen: () => {},
      onAccountSuspended: () => {},
      isGoogleLinkRequiredError: () => false,
      isAccountSuspendedError: () => false,
    });

    // Simulate useEffect + checkExistingAuth calling initE2EEForUser simultaneously
    const p1 = init.run('u-fresh', 'dev-1');
    const p2 = init.run('u-fresh', 'dev-1');
    assert.strictEqual(p1, p2, 'Dua panggilan init simultan untuk user yang sama harus berbagi satu promise');
    updateGate.resolve();
    await Promise.all([p1, p2]);

    assert.equal(getCalls, 1, 'getKeyPair hanya boleh dipanggil 1 kali');
    assert.equal(genCalls, 1, 'generateKeyPair hanya boleh dipanggil 1 kali (mencegah self-conflict 409)');
    assert.equal(updateCalls, 1, 'updatePublicKey hanya boleh dipanggil 1 kali');
    assert.equal(saved.length, 1);
    assert.deepEqual(statuses, ['loading', 'ready']);
  }

  // ── 7. Init Controller: invalidated stale 409 NEVER corrupts state/storage ─
  {
    const updateGate = deferred();
    const statuses = [];
    const deletions = [];

    const init = createE2EEInitController({
      getSession: () => ({ userId: 'u-1', session: 'tok-1' }),
      getKeyPair: async () => ({ privateKeyHex: 'saved-p', publicKeyJWK: 'saved-j' }),
      generateKeyPair: () => ({ privateKeyHex: 'new-p', publicKeyJWK: 'new-j' }),
      updatePublicKey: async () => updateGate.promise,
      saveKeyPair: async () => {},
      deleteKeyPair: async (uid) => { deletions.push(uid); },
      setKeyPair: () => {},
      setStatus: (s) => { statuses.push(s); },
      onGoogleLinkFrozen: () => {},
      onAccountSuspended: () => {},
      isGoogleLinkRequiredError: () => false,
      isAccountSuspendedError: () => false,
    });

    const p = init.run('u-1', 'dev-1');
    await Promise.resolve();
    init.invalidate(); // e.g., logout or reset happened while updatePublicKey was in flight
    updateGate.reject({ status: 409, code: 'KEY_ALREADY_REGISTERED' });
    await p;

    assert.deepEqual(statuses, ['loading'], 'Init yang sudah invalidated tidak boleh mengubah status ke conflict');
    assert.equal(deletions.length, 0, 'Init yang sudah invalidated tidak boleh menghapus kunci di SecureStore');
  }

  // ── 8. Init Controller: 409 with & without saved key, frozen, offline ──────
  {
    const statuses = [];
    const deletions = [];
    const saved = [];
    let mode = 'conflict-with-saved';

    const makeInit = () => createE2EEInitController({
      getSession: () => ({ userId: 'u-1', session: 'tok-1' }),
      getKeyPair: async () =>
        mode.includes('with-saved') ? { privateKeyHex: 'old-p', publicKeyJWK: 'old-j' } : null,
      generateKeyPair: () => ({ privateKeyHex: 'gen-p', publicKeyJWK: 'gen-j' }),
      updatePublicKey: async () => {
        if (mode.startsWith('conflict')) throw { status: 409, code: 'KEY_ALREADY_REGISTERED' };
        if (mode === 'frozen-no-saved') throw { status: 403, code: 'GOOGLE_LINK_REQUIRED' };
        if (mode === 'offline-no-saved') throw { status: 0, message: 'offline' };
      },
      saveKeyPair: async (uid, pair) => { saved.push([uid, pair]); },
      deleteKeyPair: async (uid, expectedPriv) => { deletions.push([uid, expectedPriv]); },
      setKeyPair: () => {},
      setStatus: (s) => { statuses.push(s); },
      onGoogleLinkFrozen: () => { statuses.push('FROZEN'); },
      onAccountSuspended: () => { statuses.push('SUSPENDED'); },
      isGoogleLinkRequiredError: (e) => e?.code === 'GOOGLE_LINK_REQUIRED',
      isAccountSuspendedError: (e) => e?.code === 'ACCOUNT_SUSPENDED',
    });

    await makeInit().run('u-1', 'dev-1');
    assert.deepEqual(statuses, ['loading', 'conflict']);
    assert.deepEqual(deletions, [['u-1', 'old-p']]);

    statuses.length = 0; deletions.length = 0; saved.length = 0;
    mode = 'conflict-no-saved';
    await makeInit().run('u-1', 'dev-1');
    assert.deepEqual(statuses, ['loading', 'conflict']);
    assert.equal(saved.length, 0);

    statuses.length = 0; saved.length = 0;
    mode = 'frozen-no-saved';
    await makeInit().run('u-1', 'dev-1');
    assert.deepEqual(statuses, ['loading', 'FROZEN', 'uninitialized']);
    assert.equal(saved.length, 0, 'Kunci baru tidak boleh disimpan lokal saat akun dibekukan');

    statuses.length = 0; saved.length = 0;
    mode = 'offline-no-saved';
    await makeInit().run('u-1', 'dev-1');
    assert.deepEqual(statuses, ['loading', 'ready']);
    assert.equal(saved.length, 1, 'Offline fallback menyimpan kunci baru lokal');
  }

  // ── 9. Static Regression Guards on Mobile Source Files ─────────────────────
  const authCtxSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'context', 'AuthContext.tsx'), 'utf8');
  assert.ok(authCtxSrc.includes('createE2EEInitController'), 'AuthContext wajib memakai createE2EEInitController');
  assert.ok(authCtxSrc.includes('createE2EEResetRunner'), 'AuthContext wajib memakai createE2EEResetRunner');

  const resetFnMatch = authCtxSrc.match(/const resetE2EEKeys = useCallback\([\s\S]*?\}, \[[^\]]*\]\);/);
  assert.ok(resetFnMatch, 'resetE2EEKeys harus ditemukan di AuthContext.tsx');
  assert.ok(
    !resetFnMatch[0].includes("setE2eeStatus('loading')"),
    'resetE2EEKeys DILARANG memanggil setE2eeStatus("loading") agar KeyConflictModal tidak unmount saat submit'
  );
  assert.ok(
    !resetFnMatch[0].includes("setE2eeStatus('error')"),
    'resetE2EEKeys DILARANG memanggil setE2eeStatus("error") agar error tetap tampil di KeyConflictModal'
  );

  const keyModalSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'components', 'KeyConflictModal.tsx'), 'utf8');
  assert.ok(keyModalSrc.includes('resolveOwnershipProofPolicy'), 'KeyConflictModal wajib memakai resolveOwnershipProofPolicy');
  assert.ok(keyModalSrc.includes('statusBarTranslucent'), 'KeyConflictModal wajib menyertakan statusBarTranslucent');
  const firstHookIdx = keyModalSrc.indexOf('useState(');
  const earlyReturnIdx = keyModalSrc.indexOf('if (!visible) return null;');
  assert.ok(
    earlyReturnIdx === -1 || earlyReturnIdx > firstHookIdx,
    'KeyConflictModal DILARANG melakukan early return sebelum hooks (Rules of Hooks)'
  );
  assert.ok(
    !keyModalSrc.includes('Lupa kata sandi? Gunakan Google'),
    'KeyConflictModal tidak boleh menampilkan tombol dead-end Google untuk akun ber-password (HIGH-04)'
  );

  const delModalSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'components', 'DeleteAccountModal.tsx'), 'utf8');
  assert.ok(delModalSrc.includes('resolveOwnershipProofPolicy'), 'DeleteAccountModal wajib memakai resolveOwnershipProofPolicy');
  assert.ok(
    !delModalSrc.includes('Lupa kata sandi? Gunakan Google'),
    'DeleteAccountModal tidak boleh menampilkan tombol dead-end Google untuk akun ber-password (HIGH-04)'
  );

  const e2eeKeyModalSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'components', 'E2EEKeyModal.tsx'), 'utf8');
  assert.ok(e2eeKeyModalSrc.includes('onRetryInit'), 'E2EEKeyModal wajib menyediakan aksi pemulihan onRetryInit saat status error');

  const settingsSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'screens', 'SettingsScreen.tsx'), 'utf8');
  assert.ok(settingsSrc.includes('onRetryInit={initE2EEKeys}'), 'SettingsScreen wajib meneruskan onRetryInit={initE2EEKeys} ke E2EEKeyModal');

  console.log('e2ee-lifecycle-policy.test.js PASS');
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
