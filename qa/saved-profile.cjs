// Regression: close the browser AND the EXE, keeping only a separate test profile.
// Run with signed-off local copies of the previous and current portable files.
// No live connections, page screenshots or access to the default browser profile.
const {chromium}=require('playwright');
const fs=require('node:fs');
const path=require('node:path');
const assert=require('node:assert/strict');
const {spawn}=require('node:child_process');
const [before,after,folder]=process.argv.slice(2);
if(!before||!after||!folder)throw Error('saved-profile.cjs old.exe new.exe fresh-profile-dir');
const dir=path.resolve(folder);
fs.mkdirSync(dir,{recursive:false});
const port=17852;
const site='http://127.0.0.1:'+port;
const personal={youtube:'@Xo1ostyak',twitch:'xo1ostyak',vk:'xo1ostyak'};
const wait=n=>new Promise(r=>setTimeout(r,n));
async function status(){
 try{
  const res=await fetch(site+'/api/status',{signal:AbortSignal.timeout(600)});
  if(res.ok)return await res.json();
 }catch{}
 return null;
}
async function until(fn){
 const end=Date.now()+10000;
 while(Date.now()<end){if(await fn())return;await wait(100)}
 throw Error('local process did not reach expected state');
}
async function visit(file,version,verify){
 assert.equal(await status(),null);
 const proc=spawn(path.resolve(file),['-headless','-port',String(port)],{windowsHide:true,stdio:'ignore',shell:false});
 let context,session;
 try{
  await until(async()=>!!await status());
  await wait(200);
  assert.equal(proc.exitCode,null);
  const start=await status();assert.equal(start.version,version);session=start.session;
  const issues=[];
  context=await chromium.launchPersistentContext(dir,{
   executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
   headless:true,locale:'ru-RU',args:['--disable-background-networking','--no-first-run','--disable-sync',
     '--disable-default-apps','--no-default-browser-check','--disable-extensions']
  });
  await context.route('**/*',r=>{
   if(r.request().url().startsWith(site+'/'))return r.continue();
   issues.push('non-local request');return r.abort()
  });
  const page=context.pages()[0]||await context.newPage();
  page.on('pageerror',err=>issues.push(err.message));
  page.setDefaultTimeout(7500);
  await page.goto(site);await page.waitForSelector('#connect:enabled');
  assert.deepEqual(await page.locator('.editor input').evaluateAll(fields=>fields.map(x=>x.value)),Object.values(personal));
  const read=key=>page.evaluate(k=>JSON.parse(localStorage.getItem('hc1:'+k)),key);
  await verify(page,read);
  assert.ok((await status()).channels.every(x=>x.phase==='off'&&!x.target));
  assert.deepEqual(issues,[]);
 }finally{
  if(context)await context.close();
  if(session&&proc.exitCode===null&&(await status())?.session===session){
   await fetch(site+'/api/command',{method:'POST',headers:{Origin:site,'Content-Type':'application/json','X-Holostyak':'local'},body:'{"action":"quit"}'});
   await until(async()=>proc.exitCode===0);
  }
 }
}
(async()=>{
 await visit(before,'1.0.0',async(p,read)=>{
  assert.equal(await p.isChecked('#remember'),false);
  await p.check('#remember');await p.uncheck('#remember');
  assert.equal(await read('remember'),false);assert.deepEqual(await read('channels'),{});
 });
 console.log('PASS 1.0.0, old false value present, no external channels');
 const enabled=async(p,read)=>{
  assert.ok(await p.isChecked('#remember'));assert.equal(await read('saveChannels'),true);
  assert.deepEqual(await read('channels'),personal);
 };
 await visit(after,'1.0.1',enabled);
 console.log('PASS 1.0.1, three saved defaults after upgrade');
 await visit(after,'1.0.1',async(p,read)=>{
  await enabled(p,read);await p.uncheck('#remember');
 });
 console.log('PASS 1.0.1, three saved defaults after browser and process restart');
 await visit(after,'1.0.1',async(p,read)=>{
  assert.equal(await p.isChecked('#remember'),false);
  assert.equal(await read('saveChannels'),false);assert.deepEqual(await read('channels'),{});
  await p.check('#remember');
 });
 await visit(after,'1.0.1',enabled);
 console.log('PASS opt-out and opt-in both preserved after complete restarts');
})().catch(err=>{console.error(err.message);process.exitCode=1});
