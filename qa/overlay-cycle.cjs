// Use only together with the local TestBrowserLab fixture, never a public chat.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const site='http://127.0.0.1:17844';
const api=async()=>await (await fetch(site+'/api/status')).json();
const wait=n=>new Promise(r=>setTimeout(r,n));
const options={executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']};
(async()=>{
 const baseline=await api();
 assert.equal(baseline.version,'1.0.1');assert.equal(baseline.head,0);
 const confirm=await fetch(site+'/test?mode=disconnect',{method:'POST',headers:{'X-Lab':'fixture'}});
 assert.ok(confirm.ok&&await confirm.text()==='0','local lab required');
 const b=await chromium.launch(options);
 const c=await b.newContext({locale:'ru-RU',viewport:{width:1100,height:740}});
 const errors=[];
 let sources=0;
 try{
  await c.route('**/*',r=>{if(r.request().url().startsWith(site+'/'))return r.continue();errors.push('external request');return r.abort()});
  c.setDefaultTimeout(11000);
  c.on('page',p=>{
    p.on('pageerror',e=>errors.push(e.message));
    p.on('response',r=>{if(r.status()>=400)errors.push([r.status(),r.url()]);if(r.url().includes('/obs-events'))sources++});
  });
  const page=await c.newPage();await page.goto(site);await page.waitForSelector('#connect:enabled');
  assert.equal(await page.innerText('#connect'),'Подключить мои каналы');
  await page.click('#connect');
  await page.waitForSelector('#lines .line:nth-child(6)');
  const started=await api();
  assert.ok(started.channels.every(x=>x.phase==='online'));
  assert.deepEqual(started.channels.map(x=>x.target),['@Xo1ostyak','xo1ostyak','xo1ostyak']);
  let last=started.head;
  for(let n=1;n<=20;n++){
    await page.bringToFront();await page.click('#goObs');
    const filter=['all','vk','twitch','youtube'][(n-1)%4];
    await page.selectOption('#obsScope',filter);
    assert.equal(await page.inputValue('#address'),site+'/obs?only='+filter);
    const [obs]=await Promise.all([c.waitForEvent('page'),page.click('#openObs')]);
    await obs.waitForSelector('.ol');
    assert.equal(obs.url(),site+'/obs?only='+filter);
    if(filter!=='all')assert.equal(await obs.locator('.ol:not(.'+filter+')').count(),0);
    assert.equal(await obs.locator('dialog,button,#offlineText,.postcard,.ol a,.ol img').count(),0);
    if(n%4===0){await obs.reload();await obs.waitForSelector('.ol')}
    await obs.close();await page.bringToFront();
    await page.keyboard.press('Escape');
    await wait(85);
    const state=await api();
    assert.equal(state.session,baseline.session);assert.ok(state.channels.every(x=>x.phase==='online'));
    assert.ok(state.head>last,'collector stopped during overlay changes');last=state.head;
    if(n%5===0)console.log(n,'overlay windows closed and reopened, collector head',last);
    if(n===10){await page.reload();await page.waitForSelector('#lines .line')}
  }
  assert.equal(sources,25);
  assert.deepEqual(errors,[]);
  console.log('PASS 20 overlay windows, 5 overlay reloads, 1 dashboard reload, all 4 filters, collector stayed online');
 }finally{
  await b.close();
  if((await api()).session===baseline.session)await fetch(site+'/api/command',{method:'POST',headers:{Origin:site,'Content-Type':'application/json','X-Holostyak':'local'},body:'{"action":"quit"}'});
 }
})().catch(err=>{console.error(err);process.exitCode=1});
