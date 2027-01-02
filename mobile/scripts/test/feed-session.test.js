'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { mock } = require('node:test');
const { loadFresh, SRC_ROOT } = require('./_harness');

const { feedSession: { createFeedSession } } = loadFresh([
  'utils/officialAnnouncement.ts',
  'services/feedSession.ts',
]);

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((ok, fail) => { resolve = ok; reject = fail; });
  return { promise, resolve, reject };
}

const flush = () => new Promise(setImmediate);
const post = (id, post_type = 'standard') => ({
  id, post_type, created_at: '2026-12-31T00:00:00Z', is_liked: false, likes_count: 0,
});
const official = post('official', 'announcement');
const page = (posts, options = {}) => ({ posts, has_more: false, ...options });

function fixture(account) {
  const reads = [];
  const requests = [];
  const writes = [];
  const access = deferred();
  const creation = deferred();
  const deletion = deferred();
  const seen = deferred();
  const writtenSeen = [];
  const session = createFeedSession({
    access(ids, signal) { access.ids = ids; access.signal = signal; return access.promise; },
    read(tab) {
      const task = deferred();
      reads.push({ tab, ...task });
      return task.promise;
    },
    async write(tab, posts, replace) { writes.push({ tab, posts, replace }); },
    timeline(query, signal) {
      const task = deferred();
      requests.push({ query, signal, ...task });
      return task.promise;
    },
    readSeen: () => seen.promise,
    async writeSeen(value) { writtenSeen.push(value); },
    create: (_, signal) => { creation.signal = signal; return creation.promise; },
    delete: (_, signal) => { deletion.signal = signal; return deletion.promise; },
    async deleteStored() {},
    async like() { return { liked: true, likes_count: 1 }; },
    async writeLike() {},
    async writeCommentsCount() {},
  });
  const updates = [];
  function capture() {
    const view = session.getSnapshot();
    updates.push(view);
    for (const tab of Object.values(view.tabViews)) {
      for (const item of tab.posts) {
        assert.equal(item.post_type === 'announcement', tab.key === 'official');
        assert.ok(item.id === official.id || item.id.startsWith(account), item.id);
      }
    }
  }
  session.subscribe(capture);
  capture();
  return { session, reads, requests, writes, access, creation, deletion, seen, writtenSeen, updates };
}

async function raceAcrossTabs() {
  const { session, reads, requests, writes, seen, writtenSeen } = fixture('a-');
  seen.resolve(null);
  session.start();
  session.start();
  assert.equal(requests.length, 1);
  requests[0].resolve(page([post('a-latest')], { latest_official_at: official.created_at }));
  await flush();
  assert.equal(session.getSnapshot().hasUnreadOfficial, true);

  session.saveScroll(0, 125);
  session.setActiveTab('official');
  assert.equal(session.getSnapshot().isLoading, true);
  assert.deepEqual(session.getSnapshot().posts, []);
  session.setActiveTab('explore');
  session.setActiveTab('official');
  assert.deepEqual(requests.map(({ query }) => query.tab), ['latest', 'official', 'explore', 'official']);
  assert.ok(requests[1].signal.aborted && requests[2].signal.aborted);

  requests[3].resolve(page([official, post('a-invalid')], { latest_official_at: official.created_at }));
  reads[3].resolve([post('a-invalid-cache')]);
  requests[2].resolve(page([post('a-stale-explore')]));
  requests[1].resolve(page([post('stale-official', 'announcement')]));
  reads[2].resolve([official]);
  reads[1].resolve([post('stale-official', 'announcement')]);
  reads[0].resolve([post('a-stale-latest')]);
  await flush();
  assert.deepEqual(session.getSnapshot().posts, [official]);
  assert.equal(session.getSnapshot().hasUnreadOfficial, false);
  assert.deepEqual(writtenSeen, [official.created_at]);
  assert.deepEqual(writes.map(w => w.tab), ['official']);

  const refresh = session.refreshFeed(3);
  session.setActiveTab('latest');
  assert.equal(requests[4].signal.aborted, true);
  assert.equal(session.getSnapshot().scrollY, 125);
  session.saveScroll(3, 999); // Delivered by the old native list.
  requests[4].resolve(page([official]));
  await refresh;
  assert.deepEqual(session.getSnapshot().posts.map(({ id }) => id), ['a-latest']);
  assert.equal(session.getSnapshot().isRefreshing, false);

  session.setActiveTab('official');
  const secondRefresh = session.refreshFeed(5);
  session.setActiveTab('explore');
  requests[5].resolve(page([official]));
  requests[6].reject(new Error('offline'));
  reads[4].resolve([official, post('a-offline', 'article'), post('a-sponsored', 'sponsored')]);
  await secondRefresh;
  await flush();
  assert.deepEqual(session.getSnapshot().posts.map(({ id }) => id), []);

  const retry = session.refreshFeed(6);
  requests[7].resolve(page([]));
  await retry;
  assert.deepEqual(session.getSnapshot().posts, []);
  assert.ok(writes.every(w => w.tab === 'official'));
  session.setActiveTab('latest');
  assert.equal(session.getSnapshot().scrollY, 125);
}

async function paginationAndAccountSwitch() {
  const a = fixture('a-');
  a.session.start();
  a.session.setActiveTab('explore');
  a.requests[1].resolve(page([post('a-first')], { has_more: true }));
  await flush();
  a.session.saveScroll(1, 310);

  const latePage = a.session.loadMore(1);
  await a.session.loadMore(1);
  assert.equal(a.requests[2].query.offset, 20);
  a.session.setActiveTab('latest');
  a.session.setActiveTab('explore');
  assert.equal(a.session.getSnapshot().scrollY, 310);
  assert.equal(a.session.getSnapshot().isLoadingMore, false);
  await a.session.loadMore(1); // A callback from an earlier visit is ignored.
  const currentPage = a.session.loadMore(3);
  assert.equal(a.requests[4].query.offset, 20);
  assert.equal(a.requests[4].query.seed, a.requests[2].query.seed);
  a.requests[2].resolve(page([post('a-old-page')]));
  await latePage;
  assert.equal(a.session.getSnapshot().isLoadingMore, true);
  a.requests[4].resolve(page([post('a-first'), post('a-second'), official]));
  await currentPage;
  assert.deepEqual(a.session.getSnapshot().posts.map(({ id }) => id), ['a-first', 'a-second']);

  const lateRefresh = a.session.refreshFeed(3);
  assert.notEqual(a.requests[5].query.seed, a.requests[2].query.seed);
  a.session.stop();
  assert.equal(a.requests[5].signal.aborted, true);
  const updateCount = a.updates.length;
  const guest = createFeedSession(null);
  assert.deepEqual(guest.getSnapshot().posts, []);

  const b = fixture('b-');
  b.session.start();
  b.reads[0].resolve([post('b-cache')]);
  a.reads[2].resolve([post('a-cache')]);
  a.requests[3].resolve(page([post('a-latest')]));
  a.requests[5].resolve(page([post('a-late-refresh')]));
  a.seen.resolve(official.created_at);
  await lateRefresh;
  await flush();
  assert.equal(a.updates.length, updateCount);
  assert.deepEqual(b.session.getSnapshot().posts.map(({ id }) => id), []);
  assert.equal(b.session.getSnapshot().scrollY, 0);
}

async function mutationsStayScoped() {
  const f = fixture('a-');
  f.session.start();
  f.requests[0].resolve(page([post('a-latest')]));
  await flush();
  const creating = f.session.createPost({ content: 'fixture' });
  f.session.setActiveTab('official');
  f.requests[1].resolve(page([official]));
  await flush();
  f.creation.resolve(post('a-created'));
  await creating;
  assert.deepEqual(f.session.getSnapshot().posts, [official]);

  const deleting = f.session.deletePost(official.id);
  assert.deepEqual(f.session.getSnapshot().posts, []);
  f.session.setActiveTab('latest');
  f.deletion.reject(new Error('offline'));
  await assert.rejects(deleting, /offline/);
  assert.deepEqual(f.session.getSnapshot().posts.map(({ id }) => id), ['a-created', 'a-latest']);
  f.session.setActiveTab('official');
  assert.deepEqual(f.session.getSnapshot().posts, [official]);
}

async function profilePostMutationsShareFeedSession() {
  const f = fixture('a-');
  f.session.start();
  f.requests[0].resolve(page([post('a-feed')]));
  await flush();
  const profileId = 'a-profile-only';
  const beforeLike = f.session.getSnapshot();
  await f.session.toggleLike(profileId);
  assert.equal(beforeLike.postChanges.has(profileId), false);
  assert.deepEqual(f.session.getSnapshot().postChanges.get(profileId).patch, { is_liked: true, likes_count: 1 });
  f.session.updatePostCommentsCount(profileId, 3);
  assert.deepEqual(f.session.getSnapshot().postChanges.get(profileId).patch, { is_liked: true, likes_count: 1, comments_count: 3 });
  const deleting = f.session.deletePost(profileId);
  f.deletion.resolve();
  assert.equal(await deleting, true);
  assert.equal(f.session.getSnapshot().postChanges.get(profileId).patch, null);
  f.session.invalidate(false);
  assert.equal(f.session.getSnapshot().postChanges.has(profileId), false);
  f.session.stop();
}

async function creationThroughRefreshAndLogout() {
  const f = fixture('a-');
  f.session.start();
  f.reads[0].resolve([official]);
  await flush();
  assert.deepEqual(f.session.getSnapshot().posts, []);
  assert.equal(f.session.getSnapshot().isLoading, true);

  const creating = f.session.createPost({ content: 'fixture' });
  f.creation.resolve(post('a-created'));
  await creating;
  f.requests[0].resolve(page([]));
  await flush();
  assert.deepEqual(f.session.getSnapshot().posts.map(({ id }) => id), ['a-created']);

  const old = fixture('a-');
  old.session.start();
  const cancelled = old.session.createPost({ content: 'fixture' });
  old.session.stop();
  old.creation.resolve(official);
  assert.equal(await cancelled, undefined);
  assert.deepEqual(old.writes, []);
}

async function revokedWhileOpen() {
  const f = fixture('a-');
  f.session.start();
  f.session.setFocused(true);
  f.requests[0].resolve(page([post('a-secret')], { has_more: true, next_cursor: 'more' }));
  await flush();
  const pending = f.session.loadMore(0);
  const creating = f.session.createPost({content:'sample'});
  const before = f.session.getSnapshot().policy;
  const release = f.session.watchPost('chat');
  const check = f.session.checkAccess();
  assert.deepEqual(f.access.ids.sort(), ['a-secret','chat']);
  f.access.resolve({ids:['chat']});
  await check;
  release();
  assert.notEqual(f.session.getSnapshot().policy, before);
  assert.ok(f.requests[1].signal.aborted);
  f.requests[1].resolve(page([post('a-stale')]));
  f.creation.resolve(post('a-stale-create'));
  await Promise.all([pending,creating]);
  assert.deepEqual(f.session.getSnapshot().posts, []);
  assert.equal(await creating, true);
  assert.equal(f.requests[2].signal.aborted, true);
  f.requests[3].resolve(page([post('a-valid')]));
  await flush();
  f.session.setForeground(false);
  assert.deepEqual(f.session.getSnapshot().posts, []);
  f.session.setForeground(true);
  assert.equal(f.requests.length,5);
  f.session.setActiveTab('official');
  f.reads.at(-1).resolve([post('a-secret'),official]);
  f.requests.at(-1).reject(new Error('offline'));
  await flush();
  assert.deepEqual(f.session.getSnapshot().posts,[official]);
  f.session.invalidate();
  assert.deepEqual(f.session.getSnapshot().posts,[official]);
  f.session.stop();
}

async function writesAcrossPolicyRefresh() {
  const f = fixture('a-');
  f.session.start();
  const creating = f.session.createPost({content:'new'});
  const deleting = f.session.deletePost('a-old');
  f.session.invalidate(false);
  assert.equal(f.creation.signal.aborted, false);
  assert.equal(f.deletion.signal.aborted, false);
  assert.equal(await f.session.deletePost('a-old'), false);
  f.creation.resolve(post('a-post'));
  f.deletion.reject(new Error('delete failed'));
  await assert.rejects(deleting, /delete failed/);
  assert.equal(await creating, true);
  assert.deepEqual(f.session.getSnapshot().posts, []);
  const other = fixture('b-');
  other.session.start();
  const pending = other.session.deletePost('b-old');
  other.session.stop();
  assert.equal(other.deletion.signal.aborted, true);
  other.deletion.resolve({});
  assert.equal(await pending, false);
  const success = fixture('c-');
  success.session.start();
  const confirmed = success.session.deletePost('c-old');
  success.session.invalidate(false);
  success.deletion.resolve({});
  assert.equal(await confirmed, true);
  success.session.setFocused(true);
  success.requests.at(-1).resolve(page([post('c-old')]));
  await flush();
  assert.deepEqual(success.session.getSnapshot().posts, []);
}

async function recoverAfterAccessTimeout() {
  const { session, requests, access, reads } = fixture('a-');
  mock.timers.enable({ apis: ['setTimeout'] });
  try {
    session.setFocused(true);
    session.start();
    requests[0].resolve(page([post('a-before')]));
    await flush();
    const checking = session.checkAccess();
    access.reject(new Error('timeout'));
    await checking;
    assert.deepEqual(session.getSnapshot().posts, []);
    assert.equal(session.getSnapshot().loadFailed, true);

    mock.timers.tick(3000);
    assert.equal(requests.length, 2);
    assert.deepEqual(session.getSnapshot().posts, []);
    requests[1].reject(new Error('still offline'));
    await flush();
    mock.timers.tick(6000);
    assert.equal(requests.length, 3);
    requests[2].reject(new Error('still offline'));
    await flush();
    mock.timers.tick(13000);
    assert.equal(requests.length, 4);
    requests[3].reject(new Error('still offline'));
    await flush();
    mock.timers.tick(60000);
    assert.equal(requests.length, 4, 'persistent failure must stop automatic retries');

    const manual = session.refreshFeed(session.getSnapshot().visit);
    assert.equal(requests.length, 5);
    requests[4].resolve(page([post('a-recovered')]));
    await manual;
    assert.equal(session.getSnapshot().loadFailed, false);
    assert.deepEqual(session.getSnapshot().posts, [post('a-recovered')]);

    const rateLimited = session.refreshFeed(session.getSnapshot().visit);
    requests[5].reject({ status: 429 });
    await rateLimited;
    mock.timers.tick(60000);
    assert.equal(requests.length, 6, 'rate limiting must not start an automatic retry');

    const failing = session.refreshFeed(session.getSnapshot().visit);
    reads.at(-1).resolve([]);
    requests[6].reject(new Error('connection dropped'));
    await failing;
    session.stop();
    mock.timers.tick(60000);
    assert.equal(requests.length, 7, 'logout cancels the retry timer');
  } finally {
    session.stop();
    mock.timers.reset();
  }
}

let completed = false;
process.once('beforeExit', () => {
  if (!completed && !process.exitCode) {
    console.error('feed-session: tests exited before all assertions completed');
    process.exitCode = 1;
  }
});

(async () => {
  await recoverAfterAccessTimeout();
  await writesAcrossPolicyRefresh();
  await revokedWhileOpen();
  const screen = fs.readFileSync(path.join(SRC_ROOT, 'screens/FeedScreen.tsx'), 'utf8');
  assert.match(screen, /key=\{tab\.key\}/);
  assert.doesNotMatch(screen, /key=\{visit\}/);
  assert.match(screen, /pointerEvents=\{selected \? 'auto' : 'none'\}/);
  assert.match(screen, /accessibilityElementsHidden=\{!selected\}/);
  await raceAcrossTabs();
  await paginationAndAccountSwitch();
  await mutationsStayScoped();
  await profilePostMutationsShareFeedSession();
  await creationThroughRefreshAndLogout();
  completed = true;
  console.log('feed-session: PASS');
})().catch((error) => { console.error(error); process.exitCode = 1; });
