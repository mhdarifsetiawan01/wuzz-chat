'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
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
  const creation = deferred();
  const deletion = deferred();
  const seen = deferred();
  const writtenSeen = [];
  const session = createFeedSession({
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
    create: () => creation.promise,
    delete: () => deletion.promise,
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
  return { session, reads, requests, writes, creation, deletion, seen, writtenSeen, updates };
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
  assert.equal(writes.length, 2);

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
  assert.deepEqual(session.getSnapshot().posts.map(({ id }) => id), ['a-offline', 'a-sponsored']);

  const retry = session.refreshFeed(6);
  requests[7].resolve(page([]));
  await retry;
  assert.deepEqual(session.getSnapshot().posts, []);
  assert.deepEqual(writes.at(-1), { tab: 'explore', posts: [], replace: true });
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
  assert.deepEqual(b.session.getSnapshot().posts.map(({ id }) => id), ['b-cache']);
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

(async () => {
  const screen = fs.readFileSync(path.join(SRC_ROOT, 'screens/FeedScreen.tsx'), 'utf8');
  assert.match(screen, /key=\{tab\.key\}/);
  assert.doesNotMatch(screen, /key=\{visit\}/);
  assert.match(screen, /pointerEvents=\{selected \? 'auto' : 'none'\}/);
  assert.match(screen, /accessibilityElementsHidden=\{!selected\}/);
  await raceAcrossTabs();
  await paginationAndAccountSwitch();
  await mutationsStayScoped();
  await creationThroughRefreshAndLogout();
  console.log('feed-session: PASS');
})().catch((error) => { console.error(error); process.exitCode = 1; });
