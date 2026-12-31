const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const Module = require('node:module')
const ts = require('typescript')
const cache = new Map()
function load(file) {
  const filename = path.resolve(__dirname, '../../lib', file)
  if (cache.has(filename)) return cache.get(filename)
  const output = ts.transpileModule(fs.readFileSync(filename, 'utf8'), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 } }).outputText
  const m = new Module(filename, module)
  m.filename = filename
  m.paths = module.paths
  const origRequire = m.require.bind(m)
  m.require = (req) => {
    if (req.startsWith('./') || req.startsWith('../')) {
      const siblingTs = path.resolve(path.dirname(filename), `${req}.ts`)
      if (fs.existsSync(siblingTs)) return load(path.relative(path.resolve(__dirname, '../../lib'), siblingTs))
    }
    return origRequire(req)
  }
  m._compile(output, filename)
  cache.set(filename, m.exports)
  return m.exports
}
const api = load('follows.ts')
const { FollowSnapshot } = load('followSnapshot.ts')
const storage = new Map()
global.localStorage = { getItem: k => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, v) }
global.window = { location: { origin: 'http://localhost:3048' } }
const deferred = () => { let resolve; const promise = new Promise(r => { resolve = r }); return { promise, resolve } }
async function main() {
  assert.match(api.contactErrorText(new api.ContactError('FOLLOW_REQUEST_STALE',409)), /Permintaan sudah berubah/)
  assert.equal(api.contactErrorText('Error from failed mutation'),'Error from failed mutation')
  assert.match(api.contactErrorText(new DOMException('cancelled','AbortError')), /Koneksi berubah/)
  assert.equal(api.FOLLOW_CONTACT_ENABLED, false, 'checkout gate stays closed')
  for (const kind of ['followers', 'following', 'incoming', 'outgoing']) {
    const url = new URL(api.followListPath(kind, 'opaque+/='), window.location.origin)
    assert.equal(url.searchParams.get('cursor'), 'opaque+/=')
    assert.equal(url.searchParams.has('owner_id'), false)
    assert.equal(url.searchParams.has('user_id'), false)
    if (['incoming','outgoing'].includes(kind)) assert.equal(url.searchParams.get('direction'), kind)
  }
  assert.throws(() => api.followListPath('visitor'))
  assert.equal(api.followLabel({ outgoing_status: 'pending', incoming_status: 'pending' }), 'Diminta')
  assert.equal(api.followLabel({ outgoing_status: 'none', incoming_status: 'accepted' }), 'Ikuti balik')
  assert.deepEqual(api.mergeFollowItems([{user:{id:'a'},request_id:'stale'}], [{user:{id:'a'},request_id:'new'},{user:{id:'b'}}]).map(x => x.request_id), ['new',undefined])
  const pageCalls = []
  const paged = await api.loadFollowPages(async cursor => {
    pageCalls.push(cursor)
    return cursor === null ? {items:[{user:{id:'a'}}],has_more:true,next_cursor:'current'} : {items:[{user:{id:'a'}},{user:{id:'b'}}],has_more:false,next_cursor:null}
  }, 2)
  assert.deepEqual(pageCalls,[null,'current']);assert.equal(paged.items.length,2)
  const refreshedCalls=[]
  await api.loadFollowPages(async cursor=>{refreshedCalls.push(cursor);return cursor===null?{items:[],has_more:true,next_cursor:'replacement'}:{items:[],has_more:false,next_cursor:null}},2)
  assert.deepEqual(refreshedCalls,[null,'replacement'],'refresh uses current cursor chain after membership changes')
  await assert.rejects(api.loadFollowPages(async()=>({items:[],has_more:true,next_cursor:'loop'}),3),e=>e.status===503)
  const snapshot = new FollowSnapshot(() => {})
  const first = deferred(), second = deferred()
  const old = snapshot.refresh(() => first.promise)
  const fresh = snapshot.refresh(() => second.promise)
  second.resolve({ target_id:'B', can_send_dm:false }); await fresh
  first.resolve({ target_id:'A', can_send_dm:true }); await old
  assert.equal(snapshot.data.target_id, 'B', 'late previous profile cannot grant')
  const background = deferred(); const bg = snapshot.refresh(() => background.promise)
  snapshot.cancel(); background.resolve({can_call:true}); await bg
  assert.equal(snapshot.data, null, 'blur/disconnect/cancel discards grant')
  await snapshot.refresh(() => Promise.reject(new Error('offline')))
  assert.equal(snapshot.data, null); assert(snapshot.error)
  localStorage.setItem('wuzz_auth_token', 'account-a')
  let requests = []
  global.fetch = async (url, init) => { requests.push({ url, init }); return new Response(null, {status:204}) }
  const o = { token:'account-a' }
  await api.followsApi.unfollow('u/with slash', o)
  assert.match(requests[0].url, /u%2Fwith%20slash/)
  assert.equal(requests[0].init.method, 'DELETE')
  assert.equal(requests[0].init.cache, 'no-store')
  assert.equal(requests[0].init.headers.Authorization, 'Bearer account-a')
  await api.followsApi.removeFollower('peer', 'edge&1', o)
  assert.equal(new URL(requests.at(-1).url).pathname, '/api/follows/followers/peer')
  assert.equal(new URL(requests.at(-1).url).searchParams.get('follow_id'), 'edge&1')
  assert.equal(requests.at(-1).init.method, 'DELETE')
  assert.equal(requests.at(-1).init.headers.Authorization, 'Bearer account-a')
  await api.followsApi.revokeReply('room', o)
  assert.match(requests.at(-1).url, /\/room\/reply-permission$/)
  global.fetch = async (url, init) => { requests.push({url,init}); return Response.json({room_id:'call-only'}) }
  assert.equal((await api.followsApi.prepareCall('peer', o)).room_id, 'call-only')
  assert.equal(JSON.parse(requests.at(-1).init.body).target_user_id, 'peer')
  global.fetch = async () => new Response(JSON.stringify({code:'FOLLOW_REQUEST_STALE'}), {status:409})
  await assert.rejects(api.followsApi.review('stale','accept',o), e => e.code === 'FOLLOW_REQUEST_STALE')
  global.fetch = async () => new Response(JSON.stringify({code:'FOLLOW_COOLDOWN'}), {status:429,headers:{'Retry-After':'60'}})
  await assert.rejects(api.followsApi.follow('peer',o), e => e.retryAfter === '60')
  const late = deferred()
  global.fetch = () => late.promise
  const oldAccount = api.followsApi.status('peer',o)
  localStorage.setItem('wuzz_auth_token','account-b')
  late.resolve(Response.json({can_send_dm:true}))
  await assert.rejects(oldAccount, {name:'AbortError'})
  await assert.rejects(api.contactRequest('https://elsewhere.invalid/api/follows',o), /Invalid contact endpoint/)
  await assert.rejects(api.contactRequest('//elsewhere.invalid/api/follows',o), /Invalid contact endpoint/)
  const call = {room:'r',offerId:'new',isCaller:true}
  assert.equal(api.matchesCallRejection(call,{code:'CONTACT_RESTRICTED',room:'r',id:'old'}),false)
  assert.equal(api.matchesCallRejection(call,{code:'CONTACT_RESTRICTED',room:'r',id:'new'}),true)
  assert.equal(api.matchesCallRejection({...call,isCaller:false},{code:'CONTACT_RESTRICTED',room:'r',id:'new'}),false)
  assert.equal(api.matchesCallRejection(call,{}),true)
  console.log('follow-contact: PASS (owner-only paths, pagination merge, stale/cancel/error, captured session, HTTP errors, prepare and offer correlation)')
}
main().catch(e => { console.error(e); process.exitCode=1 })
