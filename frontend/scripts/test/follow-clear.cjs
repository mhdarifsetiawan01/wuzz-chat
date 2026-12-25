require('fake-indexeddb/auto')
const assert = require('node:assert/strict')
const fs = require('node:fs'), path = require('node:path'), Module = require('node:module'), ts = require('typescript')
const filename = path.resolve(__dirname,'../../lib/messageCache.ts')
function load() { const m = new Module(filename,module);m.filename=filename;m.paths=module.paths;m._compile(ts.transpileModule(fs.readFileSync(filename,'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2020}}).outputText,filename);return m.exports }
global.window=globalThis
const storage = new Map()
global.localStorage = {getItem:k=>storage.get(k)??null,setItem:(k,v)=>storage.set(k,v)}
const token = (user,tenant) => 'x.'+Buffer.from(JSON.stringify({user_id:user,tenant_id:tenant})).toString('base64url')+'.x'
async function main() {
  let cache=load()
  localStorage.setItem('wuzz_auth_token',token('A','t1'))
  const scopeA=cache.messageCacheSessionScope()
  const record=(id,time)=>({id,room_id:'dm_ab',content:id,sender_id:'B',created_at:time,status:'sent',type:'text'})
  const old=record('old','2026-12-25T00:00:00Z'), fresh=record('new','2026-12-25T01:00:00Z')
  await cache.cacheMessages([old,fresh])
  cache.rememberRoomClear('dm_ab','2026-12-25T00:30:00Z')
  await cache.clearRoomCache('dm_ab',cache.roomClearCutoff('dm_ab'))
  await cache.cacheMessage(old)
  await cache.cacheMessages([old,fresh])
  assert.deepEqual((await cache.getCachedMessages('dm_ab')).map(x=>x.id),['new'])
  cache=load() // cold module reload; cutoff persists independently from session token renewal
  assert.equal(cache.roomMessageVisible('dm_ab',old.created_at),false)
  cache.rememberRoomClear('dm_ab','2026-12-24T00:00:00Z')
  assert.equal(cache.roomMessageVisible('dm_ab',old.created_at),false,'late event must not regress cutoff')
  localStorage.setItem('wuzz_auth_token',token('A','t2'))
  assert.equal(cache.roomClearCutoff('dm_ab'),null,'tenant scope')
  assert.notEqual(cache.messageCacheSessionScope(),scopeA)
  localStorage.setItem('wuzz_auth_token',token('B','t1'))
  assert.equal(cache.roomClearCutoff('dm_ab'),null,'owner scope')
  assert.equal(cache.roomMessageVisible('dm_ab',old.created_at),true,'peer history unchanged')
  console.log('follow-clear: PASS (cold reload, late history write, batch write, newer arrival, monotonic cutoff, account/tenant isolation)')
}
main().catch(e=>{console.error(e);process.exitCode=1})
