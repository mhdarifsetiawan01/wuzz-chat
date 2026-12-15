'use strict';
/** Unit test utilitas & klien API Exclusive Group Live Streaming V1. */
const assert = require('assert/strict');
const Module = require('module');
const { loadFresh } = require('./_harness');

const originalLoad = Module._load;
const apiCalls = [];
let nextApiResponse = {};

Module._load = function (request, ...rest) {
  if (request === './client') {
    return {
      apiClient: async (path, options) => {
        apiCalls.push({ path, ...options });
        return nextApiResponse;
      },
    };
  }
  if (request === 'expo-crypto') {
    return { randomUUID: () => 'uuid-test-fixed-1' };
  }
  return originalLoad.call(this, request, ...rest);
};

const { liveSession, live } = loadFresh(['utils/liveSession.ts', 'api/live.ts']);

(async () => {
  // 1. Durasi & effective ticking
  assert.equal(liveSession.formatLiveDuration(0), '00:00');
  assert.equal(liveSession.formatLiveDuration(125), '02:05');
  assert.equal(liveSession.formatLiveDuration(3661), '1:01:01');

  const nowMs = Date.parse('2026-12-14T10:10:00Z');
  assert.equal(
    liveSession.computeEffectiveDuration(
      {
        status: 'live',
        started_at: '2026-12-14T10:00:00Z',
        resumed_at: '2026-12-14T10:08:00Z',
        active_duration_seconds: 300,
      },
      nowMs
    ),
    420
  );
  assert.equal(
    liveSession.computeEffectiveDuration(
      { status: 'paused', started_at: '2026-12-14T10:00:00Z', active_duration_seconds: 300 },
      nowMs
    ),
    300
  );

  // 2. Validasi judul & harga tiket
  assert.ok(liveSession.validateLiveTitle('   '));
  assert.equal(liveSession.validateLiveTitle('Sesi Tanya Jawab'), null);
  assert.ok(liveSession.validateTicketPrice('5', 10, 1000).error);
  assert.equal(liveSession.validateTicketPrice('50', 10, 1000).price, 50);

  // 3. Gift combo aggregator
  const ev1 = {
    send_id: 's1',
    live_id: 'live_1',
    group_id: 'grp_1',
    sender_user_id: 'u1',
    sender_name: 'Andi',
    gift_id: 'gift_rose',
    gift_code: 'rose',
    gift_name: 'Mawar',
    icon_key: 'rose',
    animation_tier: 'banner',
    price_stars: 10,
    quantity: 1,
    total_stars: 10,
    rules_json: '{"combo_window_sec":5}',
    receivedAtMs: 1000,
  };
  let combos = liveSession.mergeGiftCombo([], ev1, 1000);
  assert.equal(combos.length, 1);
  assert.equal(combos[0].comboCount, 1);
  combos = liveSession.mergeGiftCombo(combos, { ...ev1, send_id: 's2', quantity: 2, total_stars: 20 }, 3000);
  assert.equal(combos.length, 1);
  assert.equal(combos[0].comboCount, 3);
  assert.equal(combos[0].totalStarsAccum, 30);
  // Setelah window habis -> mulai combo baru
  combos = liveSession.mergeGiftCombo(combos, { ...ev1, send_id: 's3', quantity: 1, total_stars: 10 }, 15000);
  assert.equal(combos.length, 1);
  assert.equal(combos[0].comboCount, 1);

  // 4. Stage list reducer
  let stage = liveSession.upsertStageParticipantList([], { live_id: 'live_1', user_id: 'u1', state: 'requested', is_muted_by_host: false });
  assert.equal(stage.length, 1);
  stage = liveSession.upsertStageParticipantList(stage, { live_id: 'live_1', user_id: 'u1', state: 'on_stage', is_muted_by_host: false });
  assert.equal(stage[0].state, 'on_stage');
  stage = liveSession.upsertStageParticipantList(stage, { live_id: 'live_1', user_id: 'u1', state: 'removed', is_muted_by_host: false });
  assert.equal(stage.length, 0);

  // 5. Recap card parser & transparansi tiket
  assert.match(liveSession.LIVE_TICKET_TRANSPARENCY_NOTICE, /kebijakan Host/);
  const recap = liveSession.parseLiveRecapCard('🎥 Live selesai: Kelas Go · Durasi 12:30 · Puncak 18 penonton · 120 ⭐');
  assert.deepEqual(recap, {
    title: 'Kelas Go',
    durationText: 'Durasi 12:30',
    peakViewersText: 'Puncak 18 penonton',
    starsText: '120 ⭐',
  });
  assert.equal(liveSession.parseLiveRecapCard('Pesan biasa'), null);

  // 5b. Pemetaan dimensi resolusi video potret untuk LiveKit
  assert.deepEqual(liveSession.resolveLiveVideoDimensions('360p'), { width: 360, height: 640 });
  assert.deepEqual(liveSession.resolveLiveVideoDimensions('480p'), { width: 480, height: 854 });
  assert.deepEqual(liveSession.resolveLiveVideoDimensions('720p'), { width: 720, height: 1280 });
  assert.deepEqual(liveSession.resolveLiveVideoDimensions('1080p'), { width: 1080, height: 1920 });
  assert.deepEqual(liveSession.resolveLiveVideoDimensions('unknown'), { width: 480, height: 854 });

  // 5c. Sinkronisasi jumlah penonton (prioritas SDK real-time saat tersambung, fallback server WS)
  assert.equal(liveSession.computeLiveViewerDisplayCount(0, 2, true), 2);
  assert.equal(liveSession.computeLiveViewerDisplayCount(3, 1, true), 1);
  assert.equal(liveSession.computeLiveViewerDisplayCount(5, 0, false), 5);
  assert.equal(liveSession.computeLiveViewerDisplayCount(-1, -2, true), 0);

  // 6. Klien API: Idempotency-Key, encoding, abort signal, normalisasi array
  const ctrl = new AbortController();
  nextApiResponse = { live_enabled: true, gifts: null };
  const cfg = await live.liveApi.getConfig(ctrl.signal);
  assert.deepEqual(cfg.gifts, []);
  assert.equal(apiCalls[0].path, '/api/live/config');
  assert.equal(apiCalls[0].signal, ctrl.signal);

  nextApiResponse = { ticket_id: 't1', live_id: 'live_a', price_stars: 25, balance: 75, already_paid: false };
  const tk = await live.liveApi.buyTicket('live_a', 'idem-1', ctrl.signal);
  assert.equal(tk.balance, 75);
  assert.equal(apiCalls[1].path, '/api/lives/live_a/ticket');
  assert.equal(apiCalls[1].headers['Idempotency-Key'], 'idem-1');

  nextApiResponse = { send_id: 'g1', total_stars: 20 };
  await live.liveApi.sendGift('live_a', 'rose', 2, 'idem-gift-1');
  assert.equal(apiCalls[2].path, '/api/lives/live_a/gifts');
  assert.equal(apiCalls[2].headers['Idempotency-Key'], 'idem-gift-1');
  assert.deepEqual(JSON.parse(apiCalls[2].body), { gift_code: 'rose', quantity: 2 });

  nextApiResponse = { extra_paused_slots: 1, total_slot_limit: 4 };
  await live.liveApi.purchasePausedSlot(1, 'idem-slot-1');
  assert.equal(apiCalls[3].path, '/api/lives/slots/purchase');
  assert.equal(apiCalls[3].headers['Idempotency-Key'], 'idem-slot-1');

  nextApiResponse = { sessions: null, host_breakdown: null };
  const dash = await live.liveApi.getDashboard({ status: 'paused', group_id: 'grp_1' });
  assert.deepEqual(dash.sessions, []);
  assert.deepEqual(dash.host_breakdown, []);
  assert.equal(apiCalls[4].path, '/api/lives/dashboard?status=paused&group_id=grp_1');

  console.log('live-session: OK');
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
