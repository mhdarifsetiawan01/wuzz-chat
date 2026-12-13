'use strict';
// Unit test untuk helper Edit Profil (dirty state, ringkasan info tambahan & privasi, payload update).
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { profileDraft: pd } = loadFresh(['utils/profileDraft.ts']);

const baseSource = {
  currentDisplayName: 'Budi Santoso',
  currentAvatarUrl: 'https://cdn.wuzzhub.id/u/budi.webp',
  currentBio: 'Membangun aplikasi chat.',
  currentRole: 'Product Designer',
  currentIsPrivateAccount: false,
  currentMetadata: {
    location: 'Jakarta',
    website: 'https://wuzzhub.id/budi',
    social_links: { instagram: '@budi', linkedin: 'in/budi' },
    privacy: { allow_direct_messages: 'everyone', allow_calls: 'friends' },
    custom_flag: true,
  },
};

const initial = pd.createProfileDraft(baseSource);
const clone = pd.createProfileDraft(baseSource);

// 1. Dirty detection: spasi tepi bukan perubahan, ubah field nyata terdeteksi
assert.strictEqual(pd.isProfileDraftDirty(initial, clone), false);
assert.strictEqual(pd.isProfileDraftDirty(initial, { ...clone, displayName: '  Budi Santoso  ' }), false);
assert.strictEqual(pd.isProfileDraftDirty(initial, { ...clone, displayName: 'Budi S.' }), true);
assert.strictEqual(pd.isProfileDraftDirty(initial, { ...clone, isPrivateAccount: true }), true);
assert.strictEqual(pd.isProfileDraftDirty(initial, { ...clone, tiktok: '@budi.tt' }), true);
assert.strictEqual(pd.isProfileDraftDirty(initial, { ...clone, allowDM: 'friends' }), true);

// 2. Social link counting
assert.strictEqual(pd.countConnectedSocialLinks(initial), 2);
assert.strictEqual(
  pd.countConnectedSocialLinks({ ...initial, instagram: '   ', linkedin: '' }),
  0
);

// 3. Extra info summary
assert.strictEqual(pd.formatExtraInfoSummary(initial), 'Product Designer · Jakarta · 2 sosmed');
const emptyExtra = pd.createProfileDraft({ currentDisplayName: 'Ayu' });
assert.strictEqual(pd.formatExtraInfoSummary(emptyExtra), 'Pekerjaan, lokasi, website, & sosmed');

// 4. Privacy summary
assert.strictEqual(pd.formatPrivacySummary(initial), 'Publik · DM: Semua · Telp: Teman');
assert.strictEqual(
  pd.formatPrivacySummary({ ...initial, isPrivateAccount: true, allowDM: 'friends', allowCalls: 'friends' }),
  'Akun Privat · DM & Telepon: Teman'
);

// 5. Payload builder preserves unknown metadata keys & trims strings
const payload = pd.buildProfileUpdatePayload(
  { ...initial, displayName: '  Budi Baru  ', instagram: ' @budi2 ' },
  baseSource.currentMetadata
);
assert.strictEqual(payload.display_name, 'Budi Baru');
assert.strictEqual(payload.metadata.social_links.instagram, '@budi2');
assert.strictEqual(payload.metadata.custom_flag, true);
assert.strictEqual(payload.metadata.privacy.allow_calls, 'friends');

console.log('profile-draft: dirty check, social count, summaries, dan payload preserve metadata lulus');
