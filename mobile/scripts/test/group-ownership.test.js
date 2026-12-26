const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

function loadTs(relPath) {
  const full = path.resolve(__dirname, '..', '..', relPath);
  const src = fs.readFileSync(full, 'utf8');
  const { outputText } = ts.transpileModule(src, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  });
  const mod = { exports: {} };
  new Function('exports', 'require', 'module', outputText)(mod.exports, require, mod);
  return mod.exports;
}

const {
  isGroupPendingDeletion,
  doesConfirmTitleMatch,
  formatOwnershipDate,
  extractOwnershipErrorCode,
} = loadTs('src/utils/groupOwnership.ts');

test('isGroupPendingDeletion detects pending_deletion only', () => {
  assert.equal(isGroupPendingDeletion('pending_deletion'), true);
  assert.equal(isGroupPendingDeletion('active'), false);
  assert.equal(isGroupPendingDeletion('expired'), false);
  assert.equal(isGroupPendingDeletion(undefined), false);
});

test('doesConfirmTitleMatch trims and compares case-insensitively', () => {
  assert.equal(doesConfirmTitleMatch('  komunitas dev ', 'Komunitas Dev'), true);
  assert.equal(doesConfirmTitleMatch('Salah', 'Komunitas Dev'), false);
  assert.equal(doesConfirmTitleMatch('', ''), false);
});

test('formatOwnershipDate formats ISO timestamps and handles invalid values', () => {
  assert.equal(formatOwnershipDate(null), '—');
  assert.equal(formatOwnershipDate('not-a-date'), '—');
  const formatted = formatOwnershipDate('2027-01-02T05:00:00Z', 'id');
  assert.ok(formatted.length > 4 && formatted !== '—');
});

test('extractOwnershipErrorCode reads structured error codes and earliest_clear_at', () => {
  const parsed = extractOwnershipErrorCode({
    message: 'Pendapatan tertahan',
    data: { code: 'pending_creator_earnings', earliest_clear_at: '2027-01-10T00:00:00Z' },
  });
  assert.equal(parsed.code, 'pending_creator_earnings');
  assert.equal(parsed.earliestClearAt, '2027-01-10T00:00:00Z');
  assert.equal(parsed.message, 'Pendapatan tertahan');
});
