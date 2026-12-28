'use strict';
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const { officialAnnouncement: mod } = loadFresh(['utils/officialAnnouncement.ts']);

test('isOfficialPost detects announcement post_type or wuzz_official role', () => {
  assert.equal(mod.isOfficialPost({ post_type: 'announcement' }), true);
  assert.equal(mod.isOfficialPost({ post_type: 'standard', author: { role: 'wuzz_official' } }), true);
  assert.equal(mod.isOfficialPost({ post_type: 'standard', author: { role: 'user' } }), false);
  assert.equal(mod.isOfficialPost(null), false);
});

test('parseOfficialPostMetadata normalizes defaults and rejects unsafe CTA', () => {
  const def = mod.parseOfficialPostMetadata(null);
  assert.equal(def.category, 'info');
  assert.equal(def.commentsEnabled, true);
  assert.equal(def.mediaKind, 'none');
  assert.equal(def.cta, null);

  const unsafe = mod.parseOfficialPostMetadata({
    category: 'release',
    comments_enabled: false,
    cta: { label: 'Klik', url: 'javascript:alert(1)' },
    media_kind: 'youtube',
    youtube_id: 'dQw4w9WgXcQ',
  });
  assert.equal(unsafe.category, 'release');
  assert.equal(unsafe.commentsEnabled, false);
  assert.equal(unsafe.cta, null);
  assert.equal(unsafe.youtubeId, 'dQw4w9WgXcQ');
});

test('parseRichAnnouncementBlocks parses heading, bullet, numbered, bold, italic safely', () => {
  const blocks = mod.parseRichAnnouncementBlocks('## Rilis\nHalo **WuzzChat** *v1.56*\n- Poin 1\n1. Langkah A');
  assert.equal(blocks.length, 4);
  assert.equal(blocks[0].type, 'heading');
  assert.equal(blocks[1].spans.some((s) => s.type === 'bold' && s.text === 'WuzzChat'), true);
  assert.equal(blocks[1].spans.some((s) => s.type === 'italic' && s.text === 'v1.56'), true);
  assert.equal(blocks[2].type, 'bullet');
  assert.equal(blocks[3].type, 'numbered');
});

test('YouTube URL builders and WebView allowlist block external/non-https navigation', () => {
  assert.equal(mod.buildYouTubeThumbnailUrl('dQw4w9WgXcQ'), 'https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg');
  assert.equal(
    mod.buildYouTubeEmbedUrl('dQw4w9WgXcQ'),
    'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?autoplay=1&rel=0&modestbranding=1&playsinline=1&origin=https%3A%2F%2Fchat.wuzzhub.id',
  );
  assert.equal(mod.buildYouTubeEmbedUrl('invalid!'), null);
  assert.equal(
    mod.isAllowedYouTubeWebViewUrl('https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?autoplay=1', 'dQw4w9WgXcQ'),
    true,
  );
  assert.equal(
    mod.isAllowedYouTubeWebViewUrl('https://www.youtube-nocookie.com/embed/dQw4w9WgXcQevil', 'dQw4w9WgXcQ'),
    false,
  );
  assert.equal(
    mod.isAllowedYouTubeWebViewUrl('https://user:pass@www.youtube-nocookie.com/embed/dQw4w9WgXcQ', 'dQw4w9WgXcQ'),
    false,
  );
  assert.equal(mod.isAllowedYouTubeWebViewUrl('https://evil.com/phish', 'dQw4w9WgXcQ'), false);
  assert.equal(mod.isAllowedYouTubeWebViewUrl('http://www.youtube-nocookie.com/embed/dQw4w9WgXcQ', 'dQw4w9WgXcQ'), false);
  assert.equal(mod.isAllowedYouTubeWebViewUrl('javascript:alert(1)', 'dQw4w9WgXcQ'), false);
  assert.equal(mod.isAllowedYouTubeWebViewUrl('file:///etc/passwd', 'dQw4w9WgXcQ'), false);
});

test('hasUnreadOfficialAnnouncement compares timestamps accurately', () => {
  assert.equal(mod.hasUnreadOfficialAnnouncement(undefined, null), false);
  assert.equal(mod.hasUnreadOfficialAnnouncement('2026-12-28T07:00:00Z', null), true);
  assert.equal(mod.hasUnreadOfficialAnnouncement('2026-12-28T07:00:00Z', '2026-12-28T06:00:00Z'), true);
  assert.equal(mod.hasUnreadOfficialAnnouncement('2026-12-28T07:00:00Z', '2026-12-28T07:00:00Z'), false);
  assert.equal(mod.hasUnreadOfficialAnnouncement('2026-12-28T07:00:00Z', '2026-12-28T08:00:00Z'), false);
});
