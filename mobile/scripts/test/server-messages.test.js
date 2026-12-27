'use strict';

const assert = require('assert');
const fs = require('fs');
const path = require('path');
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

async function run() {
  loadFresh(['i18n/types.ts', 'utils/liveSession.ts']);
  compileDir('i18n');
  const { localizeConversationPreview, localizeGroupSystemMessage, localizeServerMessage, localizeModerationError } = require(
    path.join(OUT_ROOT, 'i18n/serverMessages.js')
  );
  const { quotePreview } = loadFresh(['utils/feedShare.ts', 'utils/quotePreview.ts']);

  // 1. Tombstones (ID & EN)
  assert.strictEqual(
    localizeServerMessage('🚫 Pesan ini telah dihapus', 'id'),
    '🚫 Pesan ini telah dihapus'
  );
  assert.strictEqual(
    localizeServerMessage('🚫 Pesan ini telah dihapus', 'en'),
    '🚫 This message was deleted'
  );
  assert.strictEqual(
    localizeServerMessage('🚫 Pesan ini dihapus oleh Admin', 'id'),
    '🚫 Pesan ini dihapus oleh Admin'
  );
  assert.strictEqual(
    localizeServerMessage('🚫 Pesan ini dihapus oleh Admin', 'en'),
    '🚫 This message was deleted by an Admin'
  );
  assert.strictEqual(localizeServerMessage('Hello world', 'en'), 'Hello world');
  assert.strictEqual(localizeServerMessage('', 'en'), '');

  // Legacy media snippets in conversation lists use exact backend labels.
  for (const [id, en] of [
    ['📷 Foto', '📷 Photo'],
    ['🎙️ Pesan Suara', '🎙️ Voice Message'],
    ['🎥 Video', '🎥 Video'],
    ['📎 Berkas', '📎 File'],
  ]) {
    assert.strictEqual(localizeConversationPreview(id, 'id'), id);
    assert.strictEqual(localizeConversationPreview(id, 'en'), en);
  }
  for (const text of ['📷 Foto: caption pengguna', '📎 Berkas.pdf', 'Foto liburan']) {
    assert.strictEqual(localizeConversationPreview(text, 'en'), text);
  }
  assert.strictEqual(localizeServerMessage('📷 Foto', 'en'), '📷 Foto');
  assert.strictEqual(
    localizeConversationPreview('🚫 Pesan ini telah dihapus', 'en'),
    '🚫 This message was deleted'
  );

  for (const [id, en] of [
    ['15 menit', '15 minutes'], ['1 jam', '1 hour'], ['24 jam', '24 hours'],
    ['7 hari', '7 days'], ['permanen', 'permanent'],
  ]) {
    const content = `Ayu membisukan Budi (Admin) (${id}).`;
    assert.strictEqual(localizeGroupSystemMessage(content, 'id'), content);
    assert.strictEqual(localizeGroupSystemMessage(content, 'en'), `Ayu muted Budi (Admin) (${en}).`);
  }
  for (const [id, en] of [
    ['Ayu melepas bisukan Budi.', 'Ayu unmuted Budi.'],
    ['Budi bergabung ke grup.', 'Budi joined the group.'],
    ['Budi bergabung ke topik forum.', 'Budi joined the forum topic.'],
    ['Budi bergabung lewat tautan undangan.', 'Budi joined via an invite link.'],
    ['Ayu menambahkan Budi, Cici ke grup.', 'Ayu added Budi, Cici to the group.'],
    ['Budi keluar dari grup.', 'Budi left the group.'],
    ['Ayu mengeluarkan Budi dari grup.', 'Ayu removed Budi from the group.'],
    ['Ayu mengubah role Budi menjadi admin.', 'Ayu changed Budi’s role to admin.'],
    ['Ayu memperbarui info grup.', 'Ayu updated the group info.'],
    ['Ayu membuat topik baru: Belajar Go', 'Ayu created a new forum topic: Belajar Go'],
    ['Ayu memperpanjang topik Belajar Go selama 1 hari.', 'Ayu extended the topic Belajar Go by 1 day.'],
    ['Ayu memperpanjang topik Belajar Go selama 3 hari.', 'Ayu extended the topic Belajar Go by 3 days.'],
    ['Topik forum telah berakhir.', 'The forum topic has ended.'],
    ['🎥 Live selesai: Kelas Go · Sesi 1 · Durasi 12:30 · Puncak 18 penonton · 120 ⭐',
      '🎥 Live ended: Kelas Go · Sesi 1 · Duration 12:30 · Peak viewers: 18 · 120 ⭐'],
    ['Ayu membisukan Budi (2 tahun).', 'Ayu membisukan Budi (2 tahun).'],
    ['Pesan sistem lain.', 'Pesan sistem lain.'],
  ]) {
    assert.strictEqual(localizeGroupSystemMessage(id, 'en'), en);
  }

  const { quotePreviewText, storedQuotePreviewText, storedQuoteSenderName } = quotePreview;
  assert.strictEqual(quotePreviewText({ media_type: 'image' }), '📷 Foto');
  assert.strictEqual(quotePreviewText({ media_type: 'image' }, 'en'), '📷 Photo');
  assert.strictEqual(quotePreviewText({ media_type: 'audio' }, 'en'), '🎙️ Voice Message');
  assert.strictEqual(quotePreviewText({ media_type: 'video' }, 'en'), '🎥 Video');
  assert.strictEqual(quotePreviewText({ media_type: 'file' }, 'en'), '📎 File');
  assert.strictEqual(quotePreviewText({ content: 'wuzzchat://post/demo' }, 'en'), '📢 Community Post');
  assert.strictEqual(quotePreviewText({}, 'en', 'chat.pinned.defaultSnippet'), 'Pinned Message');
  assert.strictEqual(quotePreviewText({ content: '📷 Foto' }, 'en'), '📷 Foto');
  assert.strictEqual(storedQuotePreviewText({ content: '📷 Foto' }, 'en'), '📷 Photo');
  assert.strictEqual(storedQuotePreviewText({ content: '📢 Postingan Komunitas' }, 'en'), '📢 Community Post');
  assert.strictEqual(storedQuotePreviewText({ content: '🔒 Pesan terenkripsi' }, 'en'), '🔒 Encrypted message');
  assert.strictEqual(storedQuotePreviewText({ content: '📷 Foto: caption' }, 'en'), '📷 Foto: caption');
  assert.strictEqual(storedQuoteSenderName('Anda', true, undefined, 'en'), 'You');
  assert.strictEqual(storedQuoteSenderName('Anda', true, undefined, 'id'), 'Anda');
  assert.strictEqual(storedQuoteSenderName('Anda', false, 'Semantic', 'en'), 'Semantic');
  assert.strictEqual(storedQuoteSenderName('Ayu', true, 'Semantic', 'en'), 'Ayu');
  assert.strictEqual(storedQuoteSenderName('Pengguna', false, undefined, 'en'), 'User');
  assert.strictEqual(storedQuoteSenderName('Anda', false, '00000000-0000-0000-0000-000000000001', 'en'), 'User');

  // 2. Moderation Error Codes (ID & EN)
  assert.ok(localizeModerationError('GROUP_MEMBER_MUTED', null, 0, 'id').includes('dibisukan'));
  assert.ok(localizeModerationError('GROUP_MEMBER_MUTED', null, 0, 'en').toLowerCase().includes('muted'));

  assert.ok(localizeModerationError('GROUP_SEND_DISABLED', null, 0, 'id').includes('Admin'));
  assert.ok(localizeModerationError('GROUP_SEND_DISABLED', null, 0, 'en').includes('Admins'));

  assert.ok(localizeModerationError('GROUP_MEDIA_DISABLED', null, 0, 'id').toLowerCase().includes('media'));
  assert.ok(localizeModerationError('GROUP_MEDIA_DISABLED', null, 0, 'en').toLowerCase().includes('media'));

  assert.ok(localizeModerationError('GROUP_LINKS_DISABLED', null, 0, 'id').toLowerCase().includes('tautan'));
  assert.ok(localizeModerationError('GROUP_LINKS_DISABLED', null, 0, 'en').toLowerCase().includes('links'));

  assert.ok(localizeModerationError('GROUP_SLOW_MODE_ACTIVE', null, 12, 'id').includes('12'));
  assert.ok(localizeModerationError('GROUP_SLOW_MODE_ACTIVE', null, 12, 'en').includes('12'));

  assert.strictEqual(
    localizeModerationError('UNKNOWN_CODE', 'Custom fallback', 0, 'en'),
    'Custom fallback'
  );

  // 3. Group Avatar System Messages (ID & EN)
  assert.strictEqual(
    localizeGroupSystemMessage('Budi mengubah foto grup.', 'id'),
    'Budi mengubah foto grup.'
  );
  assert.strictEqual(
    localizeGroupSystemMessage('Budi mengubah foto grup.', 'en'),
    'Budi changed the group photo.'
  );
  assert.strictEqual(
    localizeGroupSystemMessage('Budi menghapus foto grup.', 'id'),
    'Budi menghapus foto grup.'
  );
  assert.strictEqual(
    localizeGroupSystemMessage('Budi menghapus foto grup.', 'en'),
    'Budi removed the group photo.'
  );

  console.log('PASS server-messages.test.js');
}

run().catch((err) => {
  console.error('FAIL server-messages.test.js:', err);
  process.exit(1);
});
