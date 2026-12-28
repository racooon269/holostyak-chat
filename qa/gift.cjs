// Isolated first launch. All actions stay on the loopback address, including demo.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const {spawn}=require('node:child_process');
const wait=n=>new Promise(r=>setTimeout(r,n));
const exe=path.resolve(process.argv[2]||'HolostyakChat.exe');
const out=path.resolve(process.argv[3]||'first-launch');
fs.mkdirSync(out,{recursive:true});
const site='http://127.0.0.1:17851';
const opts={executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']};
async function api(){
 try{
  const r=await fetch(site+'/api/status',{signal:AbortSignal.timeout(600)});
  if(r.ok)return await r.json();
 }catch{}
 return null;
}
async function until(fn,ttl=8000){
 const end=Date.now()+ttl;
 while(Date.now()<end){if(await fn())return;await wait(100)}
 throw Error('timeout '+fn.toString())
}
(async()=>{
 assert.equal(await api(),null);
 let browser,session;
 const child=spawn(exe,['-headless','-port','17851'],{windowsHide:true,stdio:'ignore',shell:false});
 child.on('error',e=>console.log(e.message));
 const errors=[];
 try{
  await until(async()=>!!await api());
  const s=await api();session=s.session;assert.equal(s.version,'1.0.1');assert.ok(s.channels.every(x=>x.phase==='off'));assert.ok(!s.demo);
  browser=await chromium.launch(opts);
  console.log('Browser',browser.version());
  const c=await browser.newContext({locale:'ru-RU',viewport:{width:1100,height:740}});
  await c.route('**/*',r=>{if(r.request().url().startsWith(site+'/'))return r.continue();errors.push('non-local request');return r.abort()});
  c.setDefaultTimeout(10000);
  c.on('page',p=>{
    p.on('pageerror',e=>errors.push(String(e)));
    p.on('response',r=>{if(r.status()>=400)errors.push(r.status()+' '+r.url())});
  });
  const page=await c.newPage();
  const shot=async n=>page.screenshot({path:path.join(out,n+'.png')});
  await page.addInitScript(()=>{localStorage.setItem('hc:channels','{"youtube":"not-profile"}');localStorage.setItem('hc:remember','true')});
  await page.goto(site);
  await page.waitForSelector('#giftStage img');
  await page.waitForFunction(()=>document.querySelector('.jumpers').naturalWidth===640);
  const fields=async()=>page.locator('.editor input').evaluateAll(nodes=>nodes.map(n=>n.value));
  const targets=['@Xo1ostyak','xo1ostyak','xo1ostyak'];
  const expected={youtube:targets[0],twitch:targets[1],vk:targets[2]};
  const prefs=()=>page.evaluate(()=>({
    save:JSON.parse(localStorage.getItem('hc1:saveChannels')),
    channels:JSON.parse(localStorage.getItem('hc1:channels'))
  }));
  assert.equal(await page.isChecked('#remember'),true);
  assert.deepEqual(await prefs(),{save:true,channels:expected});
  assert.ok((await api()).channels.every(x=>x.phase==='off'));
  assert.deepEqual(await fields(),targets);
  assert.equal(await page.innerText('#connect'),'Подключить мои каналы');
  assert.match(await page.innerText('#giftStage'),/Максим, Юга и Влада/);
  const started=Date.now();
  await shot('first');await wait(Math.max(0,690-(Date.now()-started)));await shot('jump');
  const box=async()=>page.evaluate(()=>{
    const overflow=[];
    for(const sel of ['body','.top','.feed','.feedtop','#empty','.editor','#giftStage','footer']){
     const x=document.querySelector(sel);
     if(x.scrollWidth>x.clientWidth+2)overflow.push([sel,x.clientWidth,x.scrollWidth])
    }
    const a=document.querySelector('#empty');return {overflow,scroll:a.scrollHeight-a.clientHeight}
  });
  for(const [w,h] of [[1100,740],[1366,650],[860,550],[760,530],[720,550],[390,760],[320,568]]){
   await page.setViewportSize({width:w,height:h});
   await wait(95);await shot('view-'+w);
   const b=await box();console.log(w,h,b);if(b.overflow.length||b.scroll>2)errors.push(JSON.stringify(b));
  }
  await page.setViewportSize({width:1100,height:740});
  await wait(Math.max(0,4100-(Date.now()-started)));await shot('start');
  await page.click('#replay');await wait(675);await shot('postcard');
  await page.fill('#in-youtube','');
  await page.click('#restoreProfile');assert.deepEqual(await fields(),targets);
  assert.equal((await api()).channels.some(x=>x.target),false);
  await page.reload();await page.waitForSelector('#connect:enabled');
  assert.equal(await page.isVisible('#giftStage'),false);assert.equal(await page.isVisible('#replay'),false);
  await shot('ready');
  assert.equal(await page.isChecked('#remember'),true);
  assert.deepEqual(await fields(),targets);
  await page.uncheck('#remember');
  await page.reload();await page.waitForSelector('#connect:enabled');
  assert.equal(await page.isChecked('#remember'),false);
  assert.deepEqual(await prefs(),{save:false,channels:{}});
  assert.deepEqual(await fields(),targets);
  await page.check('#remember');
  assert.deepEqual(await prefs(),{save:true,channels:expected});
  const custom={youtube:'@test_channel',twitch:'test_twitch',vk:'test_vk'};
  await page.evaluate(map=>localStorage.setItem('hc1:channels',JSON.stringify(map)),custom);
  await page.reload();await page.waitForSelector('#connect:enabled');
  assert.deepEqual(await fields(),Object.values(custom));
  await page.click('#restoreProfile');
  await page.reload();await page.waitForSelector('#connect:enabled');
  assert.deepEqual(await prefs(),{save:true,channels:expected});
  assert.deepEqual(await fields(),targets);
  assert.ok((await api()).channels.every(x=>x.phase==='off'));
  console.log('PASS default checkbox and all IDs saved before connecting, reload, opt-out remembered, custom IDs and profile restore');
  const legacy=await browser.newContext({locale:'ru-RU'});
  const upgraded=await legacy.newPage();
  await upgraded.addInitScript(()=>{
    localStorage.setItem('hc1:remember','false');
    localStorage.setItem('hc1:opened','true');
    if(!localStorage.getItem('hc1:channels'))localStorage.setItem('hc1:channels','{}');
  });
  await upgraded.goto(site);
  await upgraded.waitForSelector('#connect:enabled');
  assert.ok(await upgraded.isChecked('#remember'));
  assert.deepEqual(await upgraded.locator('.editor input').evaluateAll(nodes=>nodes.map(n=>n.value)),targets);
  assert.deepEqual(await upgraded.evaluate(()=>JSON.parse(localStorage.getItem('hc1:channels'))),expected);
  await upgraded.uncheck('#remember');
  await upgraded.reload();await upgraded.waitForSelector('#connect:enabled');
  assert.equal(await upgraded.isChecked('#remember'),false);
  await legacy.close();
  await page.bringToFront();
  console.log('PASS 1.0.0 implicit false migrated to checked, later opt-out retained');
  await page.click('#giftButton');await page.waitForSelector('#cardStage .jumpers');
  await page.click('#cardReplay');await wait(665);await shot('again');
  await page.keyboard.press('Escape');
  await page.click('#goObs');await page.selectOption('#obsScope','all');
  assert.equal(await page.getAttribute('#openObs','href'),site+'/obs?only=all');
  await shot('settings');
  const [overlay]=await Promise.all([c.waitForEvent('page'),page.click('#openObs')]);
  await overlay.waitForLoadState();assert.equal(overlay.url(),site+'/obs?only=all');
  await page.bringToFront();
  await page.keyboard.press('Escape');await page.click('#demo');
  try{await page.waitForSelector('.line')}
  catch(e){
   console.log('demo state', (await api())?.demo,await page.evaluate(()=>[document.visibilityState,document.querySelectorAll('.line').length,document.querySelector('#toast').innerText,document.querySelector('#socketNote').hidden]));
   await shot('demo-timeout');throw e
  }
  await wait(1250);await shot('demo');
  assert.equal(await overlay.locator('dialog,button,#giftButton,.ol,img').count(),0);
  await page.click('#giftButton');await wait(250);assert.equal(await overlay.locator('dialog,button,#giftButton,.ol,img').count(),0);
  await page.keyboard.press('Escape');await page.click('#endDemo');
  await page.waitForSelector('#connect:enabled');assert.equal(await page.isVisible('#giftStage'),false);
  await overlay.close();await page.close();await wait(300);assert.equal((await api()).session,session);
  // Independent UI fixture for pre-stream state vs a real failure. No POST
  // is allowed to reach the collector during this part of the test.
  const stage=await c.newPage();
  await stage.setViewportSize({width:1100,height:740});
  const calls=[];
  let release;
  const delayed=new Promise(done=>{release=done});
  await stage.route(site+'/api/command',async route=>{
   calls.push(route.request().postDataJSON());
   if(calls.length===1)await delayed;
   return route.fulfill({status:200,json:{...s,channels:s.channels.map((x,i)=>({...x,target:targets[i],phase:'connecting'}))}})
  });
  await stage.addInitScript(()=>{
   window.EventSource=class extends EventTarget{
    constructor(){super();window.testStream=this}
    close(){}
   };
  });
  await stage.goto(site);
  await stage.waitForFunction(()=>window.testStream?.onmessage!==undefined);
  const push=payload=>stage.evaluate(data=>window.testStream.onmessage({data:JSON.stringify(data)}),payload);
  await push({...s,reset:true});
  assert.equal(await stage.isVisible('#giftStage'),false);
  await stage.setViewportSize({width:390,height:760});
  await stage.click('#quickStart');
  await until(async()=>calls.length===1);
  assert.deepEqual(calls[0],{action:'connect',channels:{youtube:targets[0],twitch:targets[1],vk:targets[2]}});
  await stage.setViewportSize({width:1100,height:740});
  const online={...s,reset:true,channels:s.channels.map((x,i)=>({...x,target:targets[i],phase:'online',exchange:Date.now(),detail:'Гостевой чат'}))};
  const before=structuredClone(online);
  for(const [i,detail] of [[0,'Открытый эфир не найден. Проверьте ссылку'],[2,'Канал пока не в эфире']]){
    Object.assign(before.channels[i],{phase:'retry',detail,exchange:0,retryAt:Date.now()+60000});
  }
  await push(before);
  release();
  await stage.waitForSelector('#connect:enabled');
  assert.equal(await stage.innerText('#healthInfo'),'Ожидаем начало эфира');
  assert.equal(await stage.locator('.stateText',{hasText:'Ждём эфир'}).count(),2);
  await stage.screenshot({path:path.join(out,'before-stream.png')});
  Object.assign(before.channels[0],{detail:'Площадка не ответила вовремя'});
  await push(before);
  assert.equal(await stage.innerText('#healthInfo'),'Идёт восстановление');
  assert.equal(await stage.innerText('#offlineText'),'YouTube · Площадка не ответила вовремя');
  await push(online);
  assert.equal(await stage.innerText('#connected'),'3 из 3');
  assert.equal(await stage.isVisible('#offlineStrip'),false);
  assert.equal(await stage.innerText('#emptyTitle'),'Ждём новые сообщения');
  const partial=structuredClone(online);partial.channels[2]=s.channels[2];
  await push(partial);await stage.click('#connectMore');
  await until(async()=>calls.length===2);
  assert.deepEqual(calls[1],{action:'connect',channels:{vk:'xo1ostyak'}});
  await stage.waitForSelector('#connect:enabled');
  await stage.close();
  assert.ok((await api()).channels.every(x=>x.phase==='off'));
  console.log('PASS simulated mobile preset, pre-stream, no false green, quiet live chat, single missing platform');
  assert.deepEqual(errors,[]);console.log('PASS first launch, personal channels, replay, no external browser requests, isolated demo and OBS, session survives closing windows');
 } finally{
  if(browser)await browser.close();
  if(session&&child.exitCode===null&&(await api())?.session===session){
   await fetch(site+'/api/command',{method:'POST',headers:{Origin:site,'Content-Type':'application/json','X-Holostyak':'local'},body:'{"action":"quit"}'});
   await until(async()=>child.exitCode===0);
  }
 }
})().catch(err=>{console.error(err);process.exitCode=1});
