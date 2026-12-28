// Isolated loopback process and page lifecycle test. No external channels.
const {chromium}=require('playwright');
const path=require('node:path');
const assert=require('node:assert/strict');
const {spawn}=require('node:child_process');
const wait=n=>new Promise(r=>setTimeout(r,n));
const port=17843;
const site='http://127.0.0.1:'+port;
const exe=path.resolve(process.argv[2]||'HolostyakChat.exe');
let child;
async function api(){
 try{
   const r=await fetch(site+'/api/status',{signal:AbortSignal.timeout(600)});
   if(!r.ok)return null;return await r.json()
 }catch{return null}
}
async function cmd(data){
 assert.ok(child&&child.exitCode===null);
 return await (await fetch(site+'/api/command',{method:'POST',headers:{Origin:site,'Content-Type':'application/json','X-Holostyak':'local'},body:JSON.stringify(data)})).json()
}
async function until(fn,ttl=8000){
 const end=Date.now()+ttl;
 while(Date.now()<end){if(await fn())return;await wait(100)}
 throw Error('test timeout '+fn.toString())
}
async function launch(){
 assert.equal(await api(),null);
 child=spawn(exe,['-headless','-port',String(port)],{windowsHide:true,stdio:'ignore',shell:false});
 child.on('error',e=>console.log(e.message));
 await until(async()=>!!await api());
 await wait(250);
 assert.equal(child.exitCode,null);
 return await api()
}
async function quit(){
 if(child&&child.exitCode===null){
   await cmd({action:'quit'});await until(async()=>child.exitCode===0)
 }
}
(async()=>{
 const pre=await launch();
 let browser;
 try{
 assert.ok(pre.channels.every(x=>x.phase==='off')&&pre.head===0);
 browser=await chromium.launch({executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']});
 const c=await browser.newContext({locale:'ru-RU',viewport:{width:1100,height:740}});
 const errors=[];
 let obsStreams=0,dashStreams=0;
 c.on('page',p=>p.on('pageerror',e=>errors.push(e.message)));
 await c.route('**/*',r=>{if(r.request().url().startsWith(site+'/'))return r.continue();errors.push("unexpected external request");return r.abort()});
 c.on('response',resp=>{
    if(resp.ok()&&resp.url().startsWith(site+'/obs-events'))obsStreams++;
    if(resp.ok()&&resp.url().endsWith('/events'))dashStreams++
 });
 const page=await c.newPage();await page.goto(site);await page.waitForSelector('#connect:enabled');
 const profile=async()=>page.locator('.editor input').evaluateAll(x=>x.map(i=>i.value));
 const personal=['@Xo1ostyak','xo1ostyak','xo1ostyak'];
 assert.deepEqual(await profile(),personal);
 assert.equal(await page.isChecked('#remember'),true);
 const obs=await c.newPage();await obs.goto(site+'/obs?only=all');
 await page.bringToFront();
 await page.click('#demo');await page.waitForSelector('.line');
 await page.click('#goObs');await page.locator('#setting-lines').press('Home');await page.keyboard.press('Escape');
 await until(async()=>(await api()).style.lines===1);
 await page.bringToFront();
 assert.equal(await obs.locator('.ol').count(),0);
 await quit();
 await page.waitForSelector('#socketNote:visible');
 assert.equal(await page.isDisabled('#connect'),true);
 await wait(2600);
 const start=Date.now();
 const after=await launch();
 assert.notEqual(after.session,pre.session);
 assert.equal(after.head,0);assert.ok(after.channels.every(x=>x.phase==='off'));
 await page.waitForSelector('#connect:enabled',{timeout:14000});
 await until(async()=>obsStreams>=2&&dashStreams>=2,14000);
 await until(async()=>(await api()).style.lines===1);
 assert.equal(await page.locator('.line').count(),0);
 console.log('recovered both EventSources in',(Date.now()-start)/1000,'seconds. inactive channels and style retained, history cleared');
 await page.reload();await page.waitForSelector('#connect:enabled');
 assert.deepEqual(await profile(),personal);
 assert.equal(await page.isChecked('#remember'),true);
 assert.ok((await api()).channels.every(x=>x.phase==='off'));
 console.log('PASS all three channel IDs and checkbox after full process restart and page refresh');
 await page.click('#demo');await page.waitForSelector('.line');await page.locator('#scroll').focus();
 await page.keyboard.press('f');await page.waitForSelector('body.focus');
 await page.keyboard.press('Space');assert.equal(await page.getAttribute('#pause','aria-pressed'),'true');
 await page.keyboard.press('Escape');await page.waitForSelector('body:not(.focus)');
 await page.click('#quit');await page.click('#confirm [data-close]');
 assert.ok((await api()).demo);
 await page.click('#quit');await page.click('#exit');await page.waitForSelector('.closed');
 await until(async()=>child.exitCode===0);
 assert.equal(await api(),null);
 assert.deepEqual(errors,[]);
 console.log('PASS control keys, exit cancellation, explicit quit, process stopped, errors=0')
 }finally{if(browser)await browser.close();await quit()}
})().catch(err=>{console.error(err);process.exitCode=1})
