// QA only. Inspect the first click without forwarding it to any platform.
const {chromium}=require('playwright');
const path=require('node:path');
const assert=require('node:assert/strict');
const {spawn}=require('node:child_process');
const wait=n=>new Promise(r=>setTimeout(r,n));
const port=17853,origin='http://127.0.0.1:'+port;
const file=path.resolve(process.argv[2]);
const ids={youtube:'@Xo1ostyak',twitch:'xo1ostyak',vk:'xo1ostyak'};
async function status(){
 try{const r=await fetch(origin+'/api/status',{signal:AbortSignal.timeout(600)});if(r.ok)return await r.json()}catch{}
 return null
}
(async()=>{
 assert.equal(await status(),null);
 const child=spawn(file,['-headless','-port',String(port)],{windowsHide:true,stdio:'ignore',shell:false});
 let session,browser;
 try{
  for(let i=0;i<70&&!await status();i++)await wait(100);
  await wait(200);
  assert.equal(child.exitCode,null);
  const a=await status();assert.equal(a.version,'1.0.1');session=a.session;
  browser=await chromium.launch({executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']});
  console.log('Browser',browser.version());
  for(const mode of ['blocked','full','malformed','legacy-saved','partial','opt-out']){
   const context=await browser.newContext({locale:'ru-RU',viewport:{width:1100,height:740}});
   const expected={...ids},errors=[],posts=[];
   if(mode==='legacy-saved')Object.assign(expected,{youtube:'@another1',twitch:'another2',vk:'another3'});
   if(mode==='partial')expected.twitch='test_twitch';
   await context.addInitScript(({mode,expected})=>{
    if(mode==='blocked')Object.defineProperty(window,'localStorage',{get:()=>{throw new DOMException('Denied','SecurityError')}});
    if(mode==='full')Storage.prototype.setItem=()=>{throw new DOMException('Full','QuotaExceededError')};
    if(mode==='malformed'){localStorage.setItem('hc1:channels','{');localStorage.setItem('hc1:saveChannels','bad')}
    if(mode==='legacy-saved'){localStorage.setItem('hc1:remember','true');localStorage.setItem('hc1:channels',JSON.stringify(expected))}
    if(mode==='partial')localStorage.setItem('hc1:channels',JSON.stringify({twitch:expected.twitch}));
    if(mode==='opt-out'){localStorage.setItem('hc1:channels','{"youtube":"@unused"}');localStorage.setItem('hc1:saveChannels','false')}
   },{mode,expected});
   await context.route('**/*',r=>{
    const q=r.request();
    if(!q.url().startsWith(origin+'/')){errors.push('external request');return r.abort()}
    if(q.method()==='POST'){
     assert.equal(q.url(),origin+'/api/command');posts.push(q.postDataJSON());
     return r.fulfill({status:200,contentType:'application/json',body:JSON.stringify(a)})
    }
    return r.continue()
   });
   const p=await context.newPage();p.on('pageerror',err=>errors.push(err.message));
   p.setDefaultTimeout(7500);await p.goto(origin);
   for(let index=0;index<2;index++){
    if(index)await p.reload();
    await p.waitForSelector('#connect:enabled');
    assert.equal(await p.isChecked('#remember'),mode!=='opt-out');
    assert.deepEqual(await p.locator('.editor input').evaluateAll(nodes=>nodes.map(x=>x.value)),Object.values(expected));
   }
   assert.deepEqual(posts,[]);
   await p.click('#connect');await p.waitForSelector('#connect:enabled');
   assert.deepEqual(posts,[{action:'connect',channels:expected}]);
   assert.deepEqual(errors,[]);
   assert.ok((await status()).channels.every(x=>x.phase==='off'));
   console.log('PASS',mode,'reload, values, checkbox and one intercepted click');
   await context.close()
  }
 }finally{
  if(browser)await browser.close();
  if(session&&child.exitCode===null&&(await status())?.session===session){
    await fetch(origin+'/api/command',{method:'POST',headers:{Origin:origin,'Content-Type':'application/json','X-Holostyak':'local'},body:'{"action":"quit"}'});
  }
 }
})().catch(err=>{console.error(err.message);process.exitCode=1})
