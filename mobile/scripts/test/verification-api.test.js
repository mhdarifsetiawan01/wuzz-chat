'use strict';
/** Unit test MOB-1: verificationApi paths/headers + verificationUi pure helpers + i18n coverage. */
const assert = require('assert/strict');
const fs = require('fs');
const path = require('path');
const Module = require('module');
const ts = require('typescript');
const { loadFresh, SRC_ROOT } = require('./_harness');

const OUT_ROOT = path.resolve(__dirname, '../../node_modules/.cache/wuzz-unit-tests');

function compileDir(relDir) {
  const absDir = path.join(SRC_ROOT, relDir);
  for (const entry of fs.readdirSync(absDir, { withFileTypes: true })) {
    const relPath = path.join(relDir, entry.name);
    if (entry.isDirectory()) {
      compileDir(relPath);
    } else if (entry.name.endsWith('.ts') && !entry.name.endsWith('.d.ts')) {
      const src = fs.readFileSync(path.join(SRC_ROOT, relPath), 'utf8');
      const js = ts.transpileModule(src, {
        compilerOptions: { module: 'commonjs', target: 'es2020', esModuleInterop: true },
      }).outputText;
      const out = path.join(OUT_ROOT, relPath.replace(/\.ts$/, '.js'));
      fs.mkdirSync(path.dirname(out), { recursive: true });
      fs.writeFileSync(out, js);
      delete require.cache[out];
    }
  }
}

const originalLoad = Module._load;
const calls = [];
let nextResponse = null;

Module._load = function (request, ...rest) {
  if (request === './client') {
    return {
      apiClient: async (reqPath, options) => {
        calls.push({ path: reqPath, ...options });
        return nextResponse;
      },
    };
  }
  return originalLoad.call(this, request, ...rest);
};

compileDir('i18n');
const verifMod = loadFresh(['api/verification.ts', 'utils/verificationUi.ts']);
const { verificationApi, newVerificationIdempotencyKey } = verifMod.verification;
const {
  shouldShowSettingsVerificationRow,
  shouldShowProfileVerificationRow,
  getSettingsVerificationDisplay,
  getProfileVerificationDisplay,
  shouldPrefetchVerificationOnSettings,
  shouldPrefetchVerificationOnProfile,
  validateReferenceUrl,
  formatRemainingCooldown,
  verificationErrorMessage,
} = verifMod.verificationUi;
const { createTranslator } = require(path.join(OUT_ROOT, 'i18n/translate.js'));

(async () => {
  const controller = new AbortController();

  // 1. GET /api/me/verification normalization
  nextResponse = {
    ui_flags: { should_show_settings_row: true, show_entry_in_settings: true },
    plan: { price_stars: 150, duration_days: 30, play_product_id: 'star_verified_30d' },
    wallet: { balance: 200 },
    verification: { is_verified: false, status: 'none' },
    eligibility: { eligible: true, google_linked: true, profile_complete: true },
  };
  const me = await verificationApi.getStatus(controller.signal);
  assert.equal(calls[0].path, '/api/me/verification');
  assert.equal(calls[0].signal, controller.signal);
  assert.equal(me.plan.price_stars, 150);
  assert.equal(me.wallet.balance, 200);
  assert.equal(me.wallet.debt, 0);

  // 2. POST /api/me/verification/apply
  nextResponse = { instant: false, stars_charged: 150, balance: 50 };
  await verificationApi.apply(
    { category: 'individual', reference_links: ['  https://instagram.com/wuzz  ', ''], note: '  halo  ' },
    'idem-verif-1',
    controller.signal,
  );
  assert.equal(calls[1].path, '/api/me/verification/apply');
  assert.equal(calls[1].method, 'POST');
  assert.equal(calls[1].headers['Idempotency-Key'], 'idem-verif-1');
  assert.deepEqual(JSON.parse(calls[1].body), {
    category: 'individual',
    reference_links: ['https://instagram.com/wuzz'],
    note: 'halo',
  });

  // 3. DELETE /api/me/verification/applications/{id}
  nextResponse = { cancelled: true, refunded_stars: 150 };
  const cancelRes = await verificationApi.cancelApplication('app/1?', controller.signal);
  assert.equal(cancelRes.refunded_stars, 150);
  assert.equal(calls[2].path, '/api/me/verification/applications/app%2F1%3F');
  assert.equal(calls[2].method, 'DELETE');

  // 4. POST /api/me/verification/renew
  nextResponse = { verification: { is_verified: true, status: 'active', days_remaining: 60 } };
  await verificationApi.renew('idem-renew-1', controller.signal);
  assert.equal(calls[3].path, '/api/me/verification/renew');
  assert.equal(calls[3].method, 'POST');
  assert.equal(calls[3].headers['Idempotency-Key'], 'idem-renew-1');

  // 5. Idempotency key uniqueness
  assert.notEqual(newVerificationIdempotencyKey(), newVerificationIdempotencyKey());

  // 6. Visibility flags
  assert.equal(shouldShowSettingsVerificationRow(null), false);
  assert.equal(
    shouldShowSettingsVerificationRow({
      ui_flags: {
        paid_registration_enabled: false,
        show_free_coming_soon: false,
        show_entry_in_settings: true,
        show_entry_in_profile: false,
        should_show_settings_row: false,
        should_show_profile_row: false,
      },
      verification: { is_verified: true, status: 'active', source: 'paid_star', is_permanent: false, days_remaining: 10, is_expiring_soon: false, can_instant_renew: false },
      active_application: null,
    }),
    true,
  );
  assert.equal(
    shouldShowProfileVerificationRow(
      {
        ui_flags: {
          paid_registration_enabled: true,
          show_free_coming_soon: false,
          show_entry_in_settings: true,
          show_entry_in_profile: true,
          should_show_settings_row: true,
          should_show_profile_row: true,
        },
        verification: { is_verified: true, status: 'active', source: 'paid_star', is_permanent: false, days_remaining: 20, is_expiring_soon: false, can_instant_renew: true },
        active_application: null,
      },
      true,
    ),
    false,
    'active > 3 days hidden on profile to keep profile clean',
  );
  assert.equal(
    shouldShowProfileVerificationRow(
      {
        ui_flags: {
          paid_registration_enabled: true,
          show_free_coming_soon: false,
          show_entry_in_settings: true,
          show_entry_in_profile: true,
          should_show_settings_row: true,
          should_show_profile_row: true,
        },
        verification: { is_verified: false, status: 'none', source: '', is_permanent: false, days_remaining: 0, is_expiring_soon: false, can_instant_renew: false },
        active_application: null,
      },
      false,
    ),
    false,
    'never show on other users profile',
  );

  // 7. URL validation (anti-SSRF client guard)
  assert.equal(validateReferenceUrl('').valid, true);
  assert.equal(validateReferenceUrl('https://instagram.com/wuzz').valid, true);
  assert.equal(validateReferenceUrl('ftp://instagram.com/wuzz').valid, false);
  assert.equal(validateReferenceUrl('http://localhost:8080/a').valid, false);
  assert.equal(validateReferenceUrl('http://192.168.1.1/admin').valid, false);
  assert.equal(validateReferenceUrl('http://100.64.0.1/').valid, false);

  // 8. Cooldown formatter & error mapper (ID & EN)
  const tId = createTranslator('id');
  const tEn = createTranslator('en');
  const now = Date.UTC(2026, 11, 26, 12, 0, 0);
  const in2h15m = new Date(now + (2 * 60 + 15) * 60000).toISOString();
  assert.equal(formatRemainingCooldown(in2h15m, tId, now), '2 jam 15 menit');
  assert.equal(formatRemainingCooldown(in2h15m, tEn, now), '2h 15m');
  assert.equal(formatRemainingCooldown(new Date(now - 1000).toISOString(), tId, now), null);

  assert.equal(verificationErrorMessage({ code: 'cooldown_active' }, tId), tId('verification.errCooldownActive'));
  assert.equal(verificationErrorMessage({ code: 'insufficient_stars' }, tEn), tEn('verification.errInsufficientStars'));

  // 9. Escrow safety: user with pending_review/active still sees Settings row even when show_entry_in_settings=false
  assert.equal(
    shouldShowSettingsVerificationRow({
      ui_flags: {
        paid_registration_enabled: false,
        show_free_coming_soon: false,
        show_entry_in_settings: false,
        show_entry_in_profile: false,
        should_show_settings_row: false,
        should_show_profile_row: false,
      },
      verification: { is_verified: false, status: 'none', source: '', is_permanent: false, days_remaining: 0, is_expiring_soon: false, can_instant_renew: false },
      active_application: { id: 'vapp_1', kind: 'paid_initial', status: 'pending_review', category: 'individual', evidence: [], applicant_note: '', stars_amount: 150, duration_days: 30, created_at: '' },
    }),
    true,
    'escrow user must still access Settings row to cancel pending application even when show_entry_in_settings=false',
  );

  // 10. Display helpers (no nested ternary) & prefetch guards
  const sDisp = getSettingsVerificationDisplay(
    {
      verification: { is_verified: true, status: 'active', source: 'paid_star', is_permanent: false, days_remaining: 2, is_expiring_soon: true, can_instant_renew: true },
      active_application: null,
    },
    tId,
  );
  assert.equal(sDisp.tone, 'warning');
  assert.equal(sDisp.value, tId('verification.settingsValExpiringSoon'));

  const pDisp = getProfileVerificationDisplay(
    {
      verification: { is_verified: false, status: 'pending_rereview', source: 'paid_star', is_permanent: false, days_remaining: 15, is_expiring_soon: false, can_instant_renew: false },
      active_application: null,
    },
    tEn,
  );
  assert.equal(pDisp.tone, 'warning');
  assert.equal(pDisp.title, tEn('verification.profileRowReReview'));

  const offRaw = { verification: { paid_registration_enabled: false, show_free_coming_soon: false, show_entry_in_settings: false, show_entry_in_profile: false } };
  assert.equal(shouldPrefetchVerificationOnSettings(offRaw, false, false, false), true, 'check once per session for possible escrow');
  assert.equal(shouldPrefetchVerificationOnSettings(offRaw, false, true, false), false, 'skip repeat polling when off & not verified');
  assert.equal(shouldPrefetchVerificationOnSettings(offRaw, true, true, false), true, 'always refresh when verified');
  assert.equal(shouldPrefetchVerificationOnProfile(offRaw, false), false, 'skip profile prefetch when off');
  assert.equal(shouldPrefetchVerificationOnProfile({ verification: { paid_registration_enabled: true, show_entry_in_profile: true } }, false), true);

  console.log('verification-api.test.js: all assertions passed');
})();
