// Run only against the disposable QA sources from FOLLOW_P6_EVIDENCE/prepare-qa.py.
// Requires loopback QA backend :18086, frontend :3048 and Chrome CDP :9228.
// Credentials and sessions remain in memory and disposable browser storage.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { writeFile, mkdir } from 'node:fs/promises'
const origin = 'http://127.0.0.1:3048'
const evidence = process.env.P6_EVIDENCE_DIR || '/tmp/wuzz-p6-browser-evidence'
await mkdir(evidence, {recursive:true})
for (let attempt=0;attempt<50;attempt++) { try { if ((await fetch(origin+'/login')).ok) break } catch {} await new Promise(r=>setTimeout(r,100)) }
const version = await (await fetch('http://127.0.0.1:9228/json/version')).json()
const ws = new WebSocket(version.webSocketDebuggerUrl)
await new Promise((resolve,reject)=>{ ws.addEventListener('open',resolve,{once:true});ws.addEventListener('error',reject,{once:true}) })
let nextId=0
const pending=new Map(), events=[]
ws.addEventListener('message',event=>{const m=JSON.parse(event.data);if(m.id){const p=pending.get(m.id);pending.delete(m.id);m.error?p.reject(new Error(m.error.message)):p.resolve(m.result)}else events.push(m)})
const cdp=(method,params={},sessionId)=>new Promise((resolve,reject)=>{const id=++nextId;pending.set(id,{resolve,reject});ws.send(JSON.stringify({id,method,params,...(sessionId?{sessionId}:{})}))})
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms))
async function tab(width=1280,height=900){
 const {browserContextId}=await cdp('Target.createBrowserContext')
 const {targetId}=await cdp('Target.createTarget',{url:origin+'/login',browserContextId})
 const {sessionId}=await cdp('Target.attachToTarget',{targetId,flatten:true})
 const send=(method,params={})=>cdp(method,params,sessionId)
 await send('Page.enable');await send('Runtime.enable');await send('Network.enable')
 await send('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile:width<600})
 await send('Emulation.setFocusEmulationEnabled',{enabled:true})
 const evaluate=async expression=>{const r=await send('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true,userGesture:true});if(r.exceptionDetails)throw new Error(r.exceptionDetails.exception?.description?.split('\n')[0]||r.exceptionDetails.text);return r.result.value}
 const wait=async(expression,label=expression)=>{for(let n=0;n<100;n++){try{if(await evaluate(expression))return}catch{}if(n%10===9)await evaluate("(()=>{if(document.body.innerText.includes('Tidak dapat memverifikasi kontak. Coba lagi.'))Array.from(document.querySelectorAll('button')).findLast(e=>e.textContent.trim()==='Muat ulang')?.click()})()").catch(()=>{});await pause(100)}throw new Error('Timeout: '+label)}
 const front=async()=>{await send('Page.bringToFront');await evaluate("window.dispatchEvent(new Event('focus'))")}
 const click=async(label,exact=true)=>{await front();await wait(`Array.from(document.querySelectorAll('button,[role=button]')).some(e=>${exact?`e.textContent.trim()===${JSON.stringify(label)}`:`e.textContent.includes(${JSON.stringify(label)})`} && !e.disabled)`, 'button '+label);await evaluate(`(()=>{const all=Array.from(document.querySelectorAll('button,[role=button]')).filter(e=>${exact?`e.textContent.trim()===${JSON.stringify(label)}`:`e.textContent.includes(${JSON.stringify(label)})`} && !e.disabled);all.at(-1).click()})()`)}
 const api=async(path,method='GET',body)=>evaluate(`(async()=>{const res=await fetch(${JSON.stringify(path)},{method:${JSON.stringify(method)},headers:{'Content-Type':'application/json',Authorization:'Bearer '+localStorage.getItem('wuzz_auth_token')},${body===undefined?'':`body:JSON.stringify(${JSON.stringify(body)}),`}});return {status:res.status,body:res.status===204?null:await res.json()}})()`)
 return {send,evaluate,wait,front,click,api,targetId,browserContextId}
}
const results=[]
const pass=label=>{results.push(label);console.log('PASS',label)}
let a,b
try {
 a=await tab();b=await tab(390,844)
 const suffix = Date.now().toString(36)
 const nameA = 'p6_alpha_'+suffix, nameB = 'p6_beta_'+suffix
 for(const [page,name] of [[a,nameA],[b,nameB]]){
  await page.wait("document.readyState === 'complete'")
  await page.evaluate(`(async()=>{const password=crypto.randomUUID()+'Aa9!';const device='p6-'+crypto.randomUUID();const res=await fetch('/api/auth/register',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:${JSON.stringify(name)},display_name:${JSON.stringify(name)},password,device_id:device,platform:'web'})});const data=await res.json();if(!res.ok)throw Error('register '+res.status);localStorage.setItem('wuzz_auth_token',data.token);localStorage.setItem('wuzz_user_profile',JSON.stringify(data.user));localStorage.setItem('wuzz_device_id',device);localStorage.setItem('wuzz_sound_muted','true');location.href='/chat'})()`)
  await page.wait("location.pathname==='/chat' && !!document.querySelector('.chat-sidebar')", 'chat mounted '+name)
 }
 await a.front(); await a.wait("document.body.innerText.includes('Wuzz')")
 const meA=await a.api('/api/auth/me'),meB=await b.api('/api/auth/me')
 assert.equal(meA.status,200);assert.equal(meB.status,200)
 const A=meA.body.id,B=meB.body.id
 pass('two isolated accounts on actual /chat (desktop + mobile viewport)')
 const searchProfile=async(page,name)=>{
  await page.front()
  await page.evaluate(`(()=>{const e=document.querySelector('input[placeholder*="Cari"]');if(!e)throw Error('search input missing');Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(e,${JSON.stringify(name)});e.dispatchEvent(new Event('input',{bubbles:true}))})()`)
  await page.wait(`Array.from(document.querySelectorAll('.conversation-item')).some(e=>e.innerText.includes(${JSON.stringify(name)}))`,'search result')
  await page.evaluate(`Array.from(document.querySelectorAll('.conversation-item')).find(e=>e.innerText.includes(${JSON.stringify(name)})).click()`)
  await page.wait("!!document.querySelector('.follow-dialog')", 'contact dialog')
  await page.wait("!!document.querySelector('[aria-label=\"Jumlah follower\"]')", 'follower count')
  await page.wait("Array.from(document.querySelectorAll('.follow-dialog button')).some(e=>e.textContent.trim()==='Pesan')", 'relationship loaded')
 }
 await b.api('/api/auth/me/contact-privacy','PATCH',{is_private_account:true,dm_privacy:'friends',call_privacy:'everyone'})
 await searchProfile(a,nameB)
 assert.equal(await a.evaluate("document.querySelector('.follow-dialog').innerText.includes('Following')"),false)
 assert.equal(await a.evaluate("Array.from(document.querySelectorAll('.follow-dialog button')).find(e=>e.textContent.trim()==='Pesan').disabled"),true)
 assert.equal(await a.evaluate("Array.from(document.querySelectorAll('.follow-dialog button')).find(e=>e.textContent.trim()==='Telepon').disabled"),false)
 pass('search opens profile; visitor sees follower count only; DM denied and call allowed independently')
 const bounds=await a.evaluate("(()=>{const r=document.querySelector('.follow-dialog').getBoundingClientRect();return {left:r.left,right:r.right,top:r.top,bottom:r.bottom,w:innerWidth,h:innerHeight}})()")
 assert(bounds.left>=0 && bounds.right<=bounds.w && bounds.top>=0 && bounds.bottom<=bounds.h)
 for(let i=0;i<18;i++){await a.send('Input.dispatchKeyEvent',{type:'keyDown',key:'Tab',code:'Tab'});await a.send('Input.dispatchKeyEvent',{type:'keyUp',key:'Tab',code:'Tab'})}
 assert.equal(await a.evaluate("!!document.activeElement.closest('.follow-dialog')"),true)
 let profileShot=await a.send('Page.captureScreenshot',{format:'png'});await writeFile(`${evidence}/profile-desktop.png`,Buffer.from(profileShot.data,'base64'))
 pass('dialog stays inside desktop viewport and traps keyboard focus')
 await a.click('Ikuti');await a.wait("document.querySelector('.follow-dialog').innerText.includes('Diminta')")
 let status=await a.api('/api/follows/status/'+B);assert.equal(status.body.outgoing_status,'pending');assert.equal(status.body.can_send_dm,false)
 pass('private follow stays pending and grants no DM')
 await b.front();await b.evaluate("document.querySelector('.sidebar-profile-btn').click()")
 await b.click('Privasi')
 await b.wait("document.body.innerText.includes('Privasi kontak')")
 const setPrivacy = async (field,value) => {
  await b.front()
  await b.wait("document.querySelectorAll('[aria-label=\"Privasi kontak\"] select:not(:disabled)').length===2")
  await b.evaluate(`(()=>{const selects=document.querySelectorAll('[aria-label="Privasi kontak"] select');const e=selects[${field==='dm_privacy'?0:1}];if(e.disabled)throw Error('privacy busy');Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'value').set.call(e,${JSON.stringify(value)});e.dispatchEvent(new Event('change',{bubbles:true}))})()`)
  await b.wait(`(async()=>{const res=await fetch('/api/auth/me/contact-privacy',{headers:{Authorization:'Bearer '+localStorage.getItem('wuzz_auth_token')}});return (await res.json())[${JSON.stringify(field)}]===${JSON.stringify(value)}})()`,'saved '+field)
 }
 await setPrivacy('dm_privacy','followers')
 let privacy = await b.api('/api/auth/me/contact-privacy');assert.equal(privacy.body.call_privacy,'everyone')
 await setPrivacy('call_privacy','nobody')
 privacy = await b.api('/api/auth/me/contact-privacy');assert.equal(privacy.body.dm_privacy,'followers');assert.equal(privacy.body.is_private_account,true)
 let shot=await b.send('Page.captureScreenshot',{format:'png'});await writeFile(`${evidence}/privacy-mobile.png`,Buffer.from(shot.data,'base64'))
 await setPrivacy('dm_privacy','friends');await setPrivacy('call_privacy','everyone')
 await b.wait("!!document.querySelector('[aria-label=\"Privasi kontak\"] input[type=checkbox]:not(:disabled)')")
 await b.evaluate("document.querySelector('[aria-label=\"Privasi kontak\"] input[type=checkbox]').click()")
 await b.wait("(async()=>{const r=await fetch('/api/auth/me/contact-privacy',{headers:{Authorization:'Bearer '+localStorage.getItem('wuzz_auth_token')}});return !(await r.json()).is_private_account})()")
 status=await a.api('/api/follows/status/'+B);assert.equal(status.body.outgoing_status,'pending','visibility toggle cannot approve pending')
 pass('privacy controls persist independently; visibility switch preserves pending request')
 // Inject a transient PATCH failure and verify optimistic selection rolls back.
 await b.wait("document.querySelectorAll('[aria-label=\"Privasi kontak\"] select:not(:disabled)').length===2")
 await b.evaluate("(()=>{const real=window.fetch;window.fetch=(...args)=>{if(String(args[0]).includes('/api/auth/me/contact-privacy')&&args[1]?.method==='PATCH'){window.fetch=real;return Promise.resolve(new Response(JSON.stringify({code:'CONTACT_POLICY_UNAVAILABLE'}),{status:503,headers:{'Content-Type':'application/json'}}))}return real(...args)};const e=document.querySelector('[aria-label=\"Privasi kontak\"] select');Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype,'value').set.call(e,'followers');e.dispatchEvent(new Event('change',{bubbles:true}))})()")
 await b.wait("document.querySelector('[aria-label=\"Privasi kontak\"] select')?.value==='friends' && document.body.innerText.includes('Tidak dapat memverifikasi kontak')",'privacy rollback')
 assert.equal((await b.api('/api/auth/me/contact-privacy')).body.dm_privacy,'friends')
 pass('failed privacy mutation rolls optimistic selection back to server value')
 await b.send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape'})
 await b.send('Input.dispatchKeyEvent',{type:'keyUp',key:'Escape',code:'Escape'})
 await b.click('Permintaan follow');await b.wait(`document.body.innerText.includes(${JSON.stringify(nameA+" · @"+nameA)})`)
 await b.click('Terima');await b.wait("document.body.innerText.includes('Belum ada permintaan masuk')")
 status=await a.api('/api/follows/status/'+B);assert.equal(status.body.outgoing_status,'accepted');assert.equal(status.body.is_mutual,false);assert.equal(status.body.can_send_dm,false)
 pass('owner incoming list approves exactly one direction')
 await b.click('Following');await b.wait("document.body.innerText.includes('Belum ada following')")
 await b.send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape'});await b.send('Input.dispatchKeyEvent',{type:'keyUp',key:'Escape',code:'Escape'})
 await b.evaluate("Array.from(document.querySelectorAll('.profile-modal-card button')).find(e=>e.textContent.trim()==='✕')?.click()")
 await searchProfile(b,nameA);await b.click('Ikuti balik')
 await a.front();await a.wait("document.querySelector('.follow-dialog').innerText.includes('Teman')")
 await a.wait("Array.from(document.querySelectorAll('.follow-dialog button')).find(e=>e.textContent.trim()==='Pesan')?.disabled===false")
 pass('follow back forms mutual; focused profile reconciles server permissions')
 await a.click('Pesan');await a.wait("location.search.includes('room=')")
 await a.wait("document.querySelector('textarea') && !document.querySelector('textarea').disabled",'DM composer')
 const room=(await a.evaluate("new URL(location.href).searchParams.get('room')"))
 const sendText=async(page,text,failStatus=false)=>{await page.front();await page.wait("document.querySelector('textarea') && !document.querySelector('textarea').disabled",'send enabled');await page.evaluate(`(()=>{const e=document.querySelector('textarea');e.focus();Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(e,${JSON.stringify(text)});e.dispatchEvent(new Event('input',{bubbles:true}))})()`);await pause(100);if(failStatus)await page.evaluate("(()=>{const real=window.fetch;window.fetch=(...args)=>{if(String(args[0]).includes('/api/follows/status/')){window.fetch=real;return Promise.resolve(new Response(JSON.stringify({code:'CONTACT_POLICY_UNAVAILABLE'}),{status:503,headers:{'Content-Type':'application/json'}}))}return real(...args)}})()");await page.send('Input.dispatchKeyEvent',{type:'keyDown',key:'Enter',code:'Enter',windowsVirtualKeyCode:13});await page.send('Input.dispatchKeyEvent',{type:'keyUp',key:'Enter',code:'Enter',windowsVirtualKeyCode:13})}
 await sendText(a,'p6-draft-kept',true)
 await a.wait("document.body.innerText.includes('Tidak dapat memverifikasi izin pesan')")
 assert.equal(await a.evaluate("document.querySelector('textarea').value"),'p6-draft-kept')
 assert.equal((await a.api('/api/messages?room_id='+encodeURIComponent(room))).body.length,0)
 pass('failed fresh permission check preserves draft and sends no message')
 await sendText(a,'p6-before-clear')
 await a.wait("document.body.innerText.includes('p6-before-clear')")
 await a.wait(`(async()=>{const r=await fetch('/api/messages?room_id=${encodeURIComponent(room)}',{headers:{Authorization:'Bearer '+localStorage.getItem('wuzz_auth_token')}});return (await r.json()).length>0})()`,'message persisted')
 await b.evaluate(`location.href='/chat?room='+${JSON.stringify(room)}`)
 await b.wait("document.body.innerText.includes('p6-before-clear')",'peer decrypts message')
 pass('actual web DM sends, persists and decrypts between browser accounts')
 await a.click('Hapus chat untuk saya');await a.click('Lanjutkan')
 await a.wait("!document.body.innerText.includes('p6-before-clear')")
 status=await b.api('/api/follows/status/'+A);assert.equal(status.body.can_send_dm,true)
 await sendText(b,'p6-after-clear')
 await a.front();await a.wait("document.body.innerText.includes('p6-after-clear')")
 assert.equal(await a.evaluate("document.body.innerText.includes('p6-before-clear')"),false)
 await a.send('Page.reload');await a.wait("document.body.innerText.includes('p6-after-clear')")
 assert.equal(await a.evaluate("document.body.innerText.includes('p6-before-clear')"),false)
 assert.equal(await b.evaluate("document.body.innerText.includes('p6-before-clear')"),true)
 pass('clear preserves peer history and reply permission; new arrival and reload never resurrect cleared history')
 await a.click('Akhiri izin membalas');await a.click('Lanjutkan')
 for(let n=0;n<5;n++){const r=await a.api('/api/follows/'+B,'DELETE');if(r.status===204)break;assert.equal(r.status,503);await pause(150)}
 await a.wait("(async()=>{const r=await fetch('/api/follows/status/"+B+"',{headers:{Authorization:'Bearer '+localStorage.getItem('wuzz_auth_token')}});return (await r.json()).outgoing_status==='none'})()")
 status=await b.api('/api/follows/status/'+A)
 // A defaults to DM everyone, so make A restrictive to exercise the revoked direction.
 await a.api('/api/auth/me/contact-privacy','PATCH',{dm_privacy:'friends'})
 status=await b.api('/api/follows/status/'+A);assert.equal(status.body.can_send_dm,false)
 await b.front();await b.wait("document.querySelector('textarea')?.disabled===true",'revoked composer')
 assert.equal(await b.evaluate("document.body.innerText.includes('p6-before-clear')"),true)
 pass('revoke is separate from clear and reconciles peer composer without deleting history')
 const ownList=await a.api('/api/follows/following')
 const attemptedVisitor=await a.api('/api/follows/following?owner_id='+B+'&user_id='+B)
 assert([200,400].includes(attemptedVisitor.status))
 if(attemptedVisitor.status===200)assert.deepEqual(attemptedVisitor.body,ownList.body)
 const visitorProfile=await a.api('/api/users/profile?id='+B);assert.equal('following_count' in visitorProfile.body,false)
 pass('server ignores/rejects visitor owner selection and omits visitor following count')
 // Calls from profile must prepare a room without opening a denied DM.
 await a.api('/api/auth/me/contact-privacy','PATCH',{dm_privacy:'friends',call_privacy:'everyone'})
 await b.evaluate("location.href='/chat'");await b.wait("!!document.querySelector('.chat-sidebar')")
 await searchProfile(b,nameA)
 await b.click('Telepon')
 await a.front();await a.wait("document.body.innerText.includes('Panggilan Suara Masuk') || document.body.innerText.includes('Panggilan masuk') || document.body.innerText.includes('Terima Panggilan')", 'incoming prepared call')
 status=await b.api('/api/follows/status/'+A);assert.equal(status.body.can_send_dm,false)
 pass('profile call uses prepare while DM stays denied')
 await a.evaluate("Array.from(document.querySelectorAll('button')).find(e=>(e.getAttribute('aria-label')||'').includes('Tolak') || (e.getAttribute('title')||'').includes('Tolak') || e.innerText.includes('Tolak'))?.click()")
 await pause(1600)
 // Pause a successful prepare response; change receiver privacy before the offer.
 await b.front();await b.send('Fetch.enable',{patterns:[{urlPattern:'*/api/calls/prepare',requestStage:'Response'}]})
 const startEvents=events.length
 await b.click('Telepon')
 let paused
 for(let n=0;n<100;n++){paused=events.slice(startEvents).find(e=>e.method==='Fetch.requestPaused');if(paused)break;await pause(100)}
 assert(paused,'prepare response interception')
 const denied=await a.api('/api/auth/me/contact-privacy','PATCH',{call_privacy:'nobody'});assert.equal(denied.status,200)
 await b.send('Fetch.continueResponse',{requestId:paused.params.requestId});await b.send('Fetch.disable')
 await b.wait("document.body.innerText.includes('Panggilan tidak tersedia')",'offer rejected after prepare')
 const newOffers=events.slice(startEvents).filter(e=>e.method==='Network.webSocketFrameReceived').flatMap(e=>{try{return [JSON.parse(e.params.response.payloadData).type]}catch{return []}}).filter(type=>type==='call_offer')
 assert.equal(newOffers.length,0,'rejected offer never reaches recipient browser')
 pass('privacy change after prepare rejects offer with no incoming invitation; error visible from profile without room')
 execFileSync('python3',[fileURLToPath(new URL('../../../docs/plans/active/FOLLOW_P6_EVIDENCE/seed-pages.py',import.meta.url)),A],{stdio:'pipe'})
 await a.front();await a.evaluate("document.querySelector('.sidebar-profile-btn').click()")
 await a.wait("Array.from(document.querySelectorAll('[aria-label=\"Jumlah follow pemilik\"] button')).some(e=>e.innerText.replace(/\\s+/g,' ').includes('4 Follower'))")
 await a.evaluate("document.querySelector('[aria-label=\"Jumlah follow pemilik\"] button').click()")
 await a.wait("document.querySelectorAll('.follow-list li').length===2",'first owner page')
 await a.click('Muat lebih banyak');await a.wait("document.querySelectorAll('.follow-list li').length===4",'second owner page')
 assert.equal(await a.evaluate("new Set(Array.from(document.querySelectorAll('.follow-list li')).map(e=>e.innerText)).size"),4)
 await a.send('Input.dispatchKeyEvent',{type:'keyDown',key:'Escape',code:'Escape'})
 await a.wait("!document.querySelector('.follow-dialog')")
 assert.equal(await a.evaluate("!!document.querySelector('.profile-modal-card')"),true,'Escape closes only nested list')
 pass('owner cursor pagination loads and deduplicates two pages; Escape returns to own profile')
 await a.evaluate("document.querySelector('.profile-modal-card button[title=\"Tutup (Esc)\"]').click()")
 await b.api('/api/auth/me/contact-privacy','PATCH',{is_private_account:true})
 await a.evaluate(`location.href='/u/'+${JSON.stringify(nameB)}`)
 await a.wait("location.pathname==='/chat' && location.search.includes('profile=')",'public profile link routes to web contact')
 await a.wait("Array.from(document.querySelectorAll('.follow-dialog button')).some(e=>e.textContent.trim()==='Ikuti balik')")
 await a.click('Ikuti balik');await a.wait("document.querySelector('.follow-dialog').innerText.includes('Diminta')")
 await a.click('Diminta');await a.click('Batalkan permintaan');await a.wait("document.querySelector('.follow-dialog').innerText.includes('Ikuti balik')")
 assert.equal((await a.api('/api/follows/status/'+B)).body.outgoing_status,'none')
 pass('/u link resolves actual contact route; visitor can cancel private outgoing request')
 for(const [name,page] of [['desktop',a],['mobile',b]]){
  await page.front()
  const image=await page.send('Page.captureScreenshot',{format:'png'})
  await writeFile(`${evidence}/${name}.png`,Buffer.from(image.data,'base64'))
 }
 const paths=events.filter(e=>e.method==='Network.requestWillBeSent').map(e=>e.params.request.url).filter(url=>url.includes('/api/follows/'))
 assert(paths.some(url=>url.includes('/followers?')) || paths.some(url=>url.includes('/requests?direction=incoming')))
 const probeURL=origin+'/api/follows/following?owner_id='+B+'&user_id='+B
 assert.equal(paths.filter(url=>url===probeURL).length,1,'exactly one intentional server isolation probe')
 assert(paths.filter(url=>url!==probeURL).every(url=>!/[?&](owner_id|user_id|target_id)=/.test(url)))
 pass('web list requests never select another owner; screenshots captured')
 await writeFile(`${evidence}/results.json`,JSON.stringify({results},null,2))
} catch(error) {
 if(a){const text=await a.evaluate("JSON.stringify({text:document.body.innerText, input:document.querySelector('textarea')?.value, disabled:document.querySelector('textarea')?.disabled,focus:document.hasFocus(),active:document.activeElement?.tagName})").catch(()=> 'unavailable');await writeFile(`${evidence}/failure-a.txt`,text)}
 const frames=events.filter(e=>e.method==='Network.webSocketFrameSent'||e.method==='Network.webSocketFrameReceived').flatMap(e=>{try{const x=JSON.parse(e.params.response.payloadData);return [{event:e.method,type:x.type,code:x.code,status:x.status,room:x.room}]}catch{return []}});await writeFile(`${evidence}/frame-types.json`,JSON.stringify(frames,null,2))
 if(b){const text=await b.evaluate('document.body.innerText').catch(()=> 'unavailable');await writeFile(`${evidence}/failure-b.txt`,text)}
 throw error
} finally {
 for(const page of [a,b])if(page)await cdp('Target.disposeBrowserContext',{browserContextId:page.browserContextId}).catch(()=>{})
 ws.close()
}
