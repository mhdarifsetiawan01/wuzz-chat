'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { SRC_ROOT } = require('./_harness');

function source(file) {
  return fs.readFileSync(path.join(SRC_ROOT, file), 'utf8');
}

const screen = source('screens/UserProfileScreen.tsx');
const tabs = source('components/feed/ProfilePostRow.tsx');
const headerStyle = screen.match(/^  topBar: \{([\s\S]*?)^  \},/m)?.[1] || '';
const modesStyle = tabs.match(/^  tabs: \{([^\n]+)\},/m)?.[1] || '';

assert.match(headerStyle, /backgroundColor:\s*colors\.bgBase/);
assert.doesNotMatch(headerStyle, /position:\s*['"]absolute['"]/);
assert.match(screen, /style=\{\[styles.topBar, \{ paddingTop: insets.top,/);
const listStart = screen.search(/<FlatList\s+ref=\{list\}/);
assert.ok(listStart > screen.indexOf('styles.topBar, { paddingTop:'));

assert.match(screen, /const stickyProfileTabs = \[1\]/);
assert.match(screen, /stickyHeaderIndices=\{showProfileModes \? stickyProfileTabs : undefined\}/);
assert.match(screen, /ListHeaderComponent=\{<View/);
assert.match(screen, /showProfileModes \? \[\{ kind: 'tabs' \}\]/);
assert.match(modesStyle, /backgroundColor:\s*colors\.bgBase/);

// The same post must have distinct cell identities in these two layouts.
assert.match(screen, /kind: mode, posts: profilePosts\.posts\.slice/);
assert.match(screen, /keyExtractor=\{row => .*`\$\{row\.kind\}-\$\{row\.posts\[0\]\.id\}`/);
assert.match(screen, /<ProfilePostRow posts=\{item\.posts\} grid=\{item\.kind === 'grid'\}/);
assert.match(tabs, /tileWidth: \{ width: '[\d.]+%', flexShrink: 0 \}/);
assert.match(tabs, /feedThumbnailSource\(preview_image_url/);
assert.doesNotMatch(tabs, /feedImageSource\(|media_urls/);

const heroStart = screen.indexOf('ListHeaderComponent=');
const infoStart = screen.indexOf("ListFooterComponent={mode === 'info' && showProfileModes");
assert.ok(heroStart >= 0 && infoStart > heroStart);
const hero = screen.slice(heroStart, infoStart);
const info = screen.slice(infoStart);
assert.doesNotMatch(hero, /\{role\}|walletAndPlan/);
assert.match(info, /title=\{t\('feed\.social\.occupation'\)\}\s+subtitle=\{role\}/);
assert.match(info, /\{walletAndPlan\}/);
assert.match(screen, /const showStarWallet = isSelf &&/);
assert.match(screen, /const showProPlan = isSelf &&/);

console.log('profile-scroll-safety: PASS (fixed opaque header, sticky tabs, and owner-only wallet rows)');
