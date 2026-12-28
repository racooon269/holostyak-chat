// Static privacy and rendering checks for local START.html. No network allowed.
const {chromium}=require('playwright');
const fs=require('node:fs'),path=require('node:path');
const assert=require('node:assert/strict');
const {pathToFileURL}=require('node:url');
const input=path.resolve(process.argv[2]||'START.html');
const out=path.resolve(process.argv[3]||'guide');
const url=pathToFileURL(input).href;
fs.mkdirSync(out,{recursive:true});
(async()=>{
 const options={executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']};
 const b=await chromium.launch(options);
 const c=await b.newContext({locale:'ru-RU',viewport:{width:1160,height:975}});
 const bad=[];
 try{
  await c.route('**/*',r=>{if(r.request().url()===url||r.request().url().startsWith('data:'))return r.continue();bad.push('remote request');return r.abort()});
  const p=await c.newPage();
  p.on('pageerror',err=>bad.push(err.message));
  p.on('console',e=>{if(e.type()==='error')bad.push(e.text().slice(0,125))});
  await p.goto(url);
  await p.waitForFunction(()=>[...document.images].every(x=>x.complete&&x.naturalWidth>0));
  const shot=async n=>p.screenshot({path:path.join(out,n+'.png'),fullPage:true});
  await p.waitForTimeout(650);
  await shot('card');
  assert.match(await p.innerText('body'),/Максим, Юга и Влада/);
  assert.match(await p.innerText('body'),/HolostyakChat-1\.0\.1-win64\.msi/);
  assert.equal(await p.locator('script,form,iframe,video,audio').count(),0);
  assert.equal(await p.locator('details').count(),4);
  for(const item of await p.locator('summary').all())await item.click();
  assert.equal(await p.locator('details[open]').count(),4);
  assert.match(await p.innerText('body'),/@Xo1ostyak/);
  for(const width of [1440,1024,840,768,390,320]){
   await p.setViewportSize({width,height:800});
   assert.ok(await p.evaluate(()=>document.body.scrollWidth<=innerWidth),'layout overflow '+width);
   if(width===390||width===1024)await shot('guide-'+width);
  }
  assert.deepEqual(bad,[]);
  console.log('PASS offline personal guide, no external requests, 4 sections, 6 viewport sizes')
 }finally{await b.close()}
})().catch(err=>{console.error(err);process.exitCode=1});
