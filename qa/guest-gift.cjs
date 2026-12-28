// Explicit, read-only smoke test of the shipped profile in a separate EXE.
// Only counters and timings are printed. Never capture live viewer data.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const path=require('node:path');
const {spawn}=require('node:child_process');
const wait=n=>new Promise(r=>setTimeout(r,n));
const profile=['@Xo1ostyak','xo1ostyak','xo1ostyak'];
const exe=path.resolve(process.argv[2]||'HolostyakChat.exe');
const site='http://127.0.0.1:17845';
const options={executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']};
async function api(){
 try{
  const r=await fetch(site+'/api/status',{signal:AbortSignal.timeout(1000)});
  if(r.ok)return await r.json();
 }catch{}
 return null;
}
async function until(fn,ttl=10000){
 const end=Date.now()+ttl;
 while(Date.now()<end){if(await fn())return;await wait(100)}
 throw Error('timeout '+fn.toString())
}
(async()=>{
 if(process.env.HC_TEST_LIVE!=='yes'||process.env.HC_GIFT_PROFILE!=='yes')throw Error('Explicit opt-in required');
 assert.equal(await api(),null);
 let browser,session;
 const child=spawn(exe,['-headless','-port','17845'],{windowsHide:true,stdio:'ignore',shell:false});
 child.on('error',e=>console.log(e.message));
 let issues=0;
 try{
  await until(async()=>!!await api());
  const s=await api();session=s.session;assert.equal(s.version,'1.0.1');assert.ok(s.channels.every(x=>x.phase==='off'));assert.ok(!s.demo);
  browser=await chromium.launch(options);
  const c=await browser.newContext({locale:'ru-RU',viewport:{width:1100,height:740}});
  await c.route('**/*',r=>{if(r.request().url().startsWith(site+'/'))return r.continue();issues++;return r.abort()});
  c.setDefaultTimeout(7500);
  c.on('page',p=>p.on('pageerror',()=>issues++));
  const open=async(route,ready)=>{const p=await c.newPage();await p.goto(site+route);await p.waitForSelector(ready,{state:'attached'});return p};
  let page=await open('/','#connect:enabled');
  assert.equal(await page.innerText('#connect'),'Подключить мои каналы');
  assert.equal(await page.isChecked('#remember'),true);
  assert.deepEqual(await page.locator('.editor input').evaluateAll(nodes=>nodes.map(n=>n.value)),profile);
  const all=await open('/obs?only=all','#list'),tw=await open('/obs','#list');
  assert.ok((await api()).channels.every(x=>x.phase==='off'));
  const start=Date.now();await page.click('#connect');
  let good=false,seen=[false,false,false], maxOverlay=0,allDelivered=false;
  const first=[null,null,null],reply=[false,false,false],prev=[0,0,0],seenUI=[false,false,false];
  const duration=Math.min(1200,Math.max(90,Number(process.env.HC_GIFT_SECONDS||540)));
  let rr=0,closed=false,reopened=false,printed=-1,forward=false;
  const keys=['youtube','twitch','vk'];
  while(Date.now()-start<duration*1000){
   const elapsed=(Date.now()-start)/1000;
   const a=await api();assert.ok(a&&a.session===session);
   assert.deepEqual(a.channels.map(x=>x.target),profile);
   a.channels.forEach((v,i)=>{
    if(v.phase==='online'&&v.exchange&&first[i]==null)first[i]=+elapsed.toFixed(2);
    if(i===0&&v.phase==='online')assert.match(v.video,/^[a-zA-Z0-9_-]{11}$/);
    if(prev[i]&&v.exchange>prev[i])reply[i]=true;
    prev[i]=v.exchange;
    if(v.count)seen[i]=true;
   });
   good=good||a.channels.every(x=>x.phase==='online');
   if(elapsed>15&&rr===0){await page.reload();await page.waitForSelector('#connect:enabled');rr++}
   if(elapsed>26&&rr===1){await all.reload();await all.waitForSelector('#list',{state:'attached'});rr++}
   if(elapsed>35&&!closed){
    await page.close();closed=true;
    const before=(await api()).channels.map(x=>x.exchange);
    await wait(18000);
    const after=await api();assert.equal(after.session,session);
    forward=after.channels.some((x,i)=>x.exchange>before[i]);
    console.log('collector responded during 18s without dashboard',forward);
    page=await open('/','#connect:enabled');reopened=true;
    assert.equal(await page.isChecked('#remember'),true);
    assert.deepEqual(await page.evaluate(()=>JSON.parse(localStorage.getItem('hc1:channels'))),
      {youtube:profile[0],twitch:profile[1],vk:profile[2]});
   }
   const ui=await page.evaluate(()=>{
    const rows=[...document.querySelectorAll('#lines .line')],ids=rows.map(e=>Number(e.dataset.n));
    const valid=ids.length<=300&&ids.every((n,i)=>i===0||n>ids[i-1]);
    return {valid,count:rows.length,last:ids.at(-1),unsafe:document.querySelectorAll('#lines img,#lines a,#lines script,#lines iframe').length,
     labels:['youtube','twitch','vk'].map(key=>rows.some(x=>x.classList.contains(key)))}
   });
   assert.ok(ui.valid&&!ui.unsafe);
   ui.labels.forEach((ok,i)=>{if(ok)seenUI[i]=true});
   if(ui.last&&ui.last===a.head)allDelivered=true;
   for(const p of [all,tw])assert.equal(await p.locator('dialog,button,#giftButton,.postcard,.gap,aside,.stateBtn,.ol a,.ol img').count(),0);
   assert.equal(await tw.locator('.ol:not(.twitch)').count(),0);
   maxOverlay=Math.max(maxOverlay,await all.locator('.ol').count());
   if(Math.floor(elapsed/15)!==printed){
    printed=Math.floor(elapsed/15);
    console.log('t=',elapsed.toFixed(1),a.channels.map(x=>x.phase).join('/'),'counts',a.channels.map(x=>x.count).join('/'),'UI',ui.count,'latest exchanges',a.channels.map(x=>x.exchange?Math.round((Date.now()-x.exchange)/1000):'-').join('/'));
   }
   if(elapsed>110&&seenUI.every(Boolean)&&seen.every(Boolean)&&reply.every(Boolean)&&maxOverlay>0)break;
   await wait(elapsed<12?250:1800);
  }
  console.log('online after(s)',first,'exchanges refreshed',reply,'message observed by collector',seen,'by UI',seenUI,'overlay lines peak',maxOverlay);
  assert.ok(good&&reopened&&forward&&rr===2&&reply.every(Boolean));
  assert.equal(issues,0);
  if(seen.some(Boolean))assert.ok(maxOverlay&&allDelivered);
  assert.deepEqual(seen,seenUI);
  assert.equal(await page.getAttribute('#connect','data-stop'),'1');
  await page.click('#connect');
  await until(async()=>(await api()).channels.every(x=>x.phase==='off'));
  await until(async()=>await all.locator('.ol').count()===0);
  console.log('PASS profile, live subscriptions, reload, closing, broadcaster filters and clean stop. Quiet sources are reported above.');
 } finally{
  if(browser)await browser.close();
  if(session&&child.exitCode===null&&(await api())?.session===session){
   await fetch(site+'/api/command',{method:'POST',headers:{Origin:site,'Content-Type':'application/json','X-Holostyak':'local'},body:'{"action":"quit"}'});
   await until(async()=>child.exitCode===0);
  }
 }
})().catch(err=>{console.error(err.name,err.message.slice(0,200));process.exitCode=1});
