'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const ts = require('typescript');

// Exercise the actual list and dialog callbacks without mounting native widgets.
const alerts = [];
const calls = [];
let current = true, refreshes = 0, reject = false;
const resource = { data: { items: [] }, options: { skipAuth: true }, isCurrent: () => current };
const element = (type, props) => ({ type, props });
const mocks = {
  'react/jsx-runtime': { jsx: element, jsxs: element },
  react: { useState: value => [value, () => {}], useEffect() {}, useRef: current => ({ current }) },
  'react-native': { FlatList: 'FlatList', Pressable: 'Pressable' },
  '../theme': { useTheme: () => ({ colors: {} }), useThemedStyles: () => ({}) },
  '../i18n': { useI18n: () => ({ t: (key, args) => args ? args.username : key }) },
  '../hooks/useFollowResource': { useFollowResource: () => resource },
  '../utils/followState': { invalidateContacts: () => { refreshes++; } },
  '../services/dialog': { showAlert: (...args) => alerts.push(args) },
  '../components/follow/FollowFeedback': { contactError: () => 'failed' },
  '../api/follows': { followsApi: { removeFollower: async (...args) => {
    calls.push(args);
    if (reject) throw new Error('stale');
  } } },
};
const fileName = require.resolve('../../src/screens/FollowListScreen.tsx');
const { outputText } = ts.transpileModule(fs.readFileSync(fileName, 'utf8'), {
  fileName, compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020, jsx: ts.JsxEmit.ReactJSX },
});
const screen = {};
new Function('require', 'exports', outputText)(key => mocks[key] || {}, screen);
const item = { follow_id: 'relation', status: 'accepted', user: { id: 'peer', username: 'alice' } };
function removal(kind, row = item) {
  const root = screen.FollowListScreen({ initialList: kind });
  const list = root.props.children.find(child => child.type === 'FlatList');
  const rendered = list.props.renderItem({ item: row });
  return rendered.props.children.find(child => child?.props?.accessibilityLabel === 'follow.remove @alice');
}
(async () => {
  for (const kind of ['following', 'outgoing', 'incoming']) assert.equal(removal(kind), undefined);
  assert.equal(removal('followers', { ...item, follow_id: undefined }), undefined);
  assert.equal(removal('followers', { ...item, status: 'pending' }), undefined);
  const open = removal('followers').props.onPress;
  open();
  const [title, username, buttons] = alerts.pop();
  assert.equal(title, 'follow.removeTitle');
  assert.equal(username, 'alice');
  buttons.find(button => button.style === 'cancel').onPress?.();
  assert.equal(calls.length, 0);
  const confirm = () => {
    open();
    return alerts.pop()[2].find(button => button.style === 'destructive').onPress;
  };
  const stale = confirm();
  current = false;
  await stale();
  assert.equal(calls.length, 0);
  current = true;
  const remove = confirm();
  await Promise.all([remove(), remove()]);
  assert.deepEqual(calls, [['peer', 'relation', resource.options]]);
  assert.equal(refreshes, 1);
  reject = true;
  await confirm()();
  assert.equal(alerts.pop()[0], 'follow.removeFailed');
  assert.equal(refreshes, 2);
  console.log('PASS remove follower confirmation, session, duplicate, failure and legacy guards');
})().catch(err => { console.error(err); process.exitCode = 1; });
