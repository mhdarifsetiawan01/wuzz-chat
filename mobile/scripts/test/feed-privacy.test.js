'use strict';
const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');
const { feedImage, feedShare } = loadFresh(['utils/feedShare.ts', 'utils/feedImage.ts']);
const post = { id: 'same-id', author: { username: 'owner' }, content: 'secret', media_urls: ['secret.jpg'] };
const marker = feedShare.buildSharedPostMessage(post);
assert.equal(marker, 'wuzzchat://post/same-id');
assert.deepEqual(feedShare.parseSharedPost('secret\n' + marker), {postId: post.id});
assert.equal(feedShare.parseSharedPost(marker).postId, post.id);
assert.throws(() => feedShare.buildSharedPostMessage({id: 'id\nsecret'}));
const path = '/api/feed/same-id/media/0';
const base = 'https://api.example';
for (const raw of ['https://other.example'+path, '//other.example'+path, path+'?x', path+'/thumb', path+'#x', '/api/feed/../media/0']) {
  assert.equal(feedImage.feedImageSource(raw, base, 'token'), undefined);
}
assert.equal(feedImage.feedImageSource(path, base, null), undefined);
assert.deepEqual(feedImage.feedImageSource(path, base, 'b'), {uri: base+path, headers:{Authorization:'Bearer b', 'X-Feed-Privacy': '1'}});
console.log('feed-privacy: PASS');
