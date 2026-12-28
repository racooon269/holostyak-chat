// Real-time local fixture. No live platform traffic. Chromium CPU is for
// this isolated test instance only, including its browser and GPU processes.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const os=require('node:os');
const {performance}=require('node:perf_hooks');
const origin='http://127.0.0.1:17844';
const wait=n=>new Promise(r=>setTimeout(r,n));
const snap=async()=>await (await fetch(origin+'/api/status')).json();
const log=(...args)=>console.log(...args);
const names=['youtube','twitch','vk'];
async function main(){
 assert.equal(process.env.HC_UI_LOAD,'yes');
 const initial=await snap();assert.equal(initial.head,0);
 const ch=await chromium.launch({executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']});
 const workers=os.cpus().length;
 let page,obs,issues=0,unexpected=0;
 try{
  const c=await ch.newContext({locale:'ru-RU',viewport:{width:1100,height:740}});
  await c.route('**/*',r=>{if(r.request().url().startsWith(origin+'/'))return r.continue();unexpected++;return r.abort()});
  c.on('page',p=>p.on('pageerror',()=>issues++));
  const processInfo=await ch.newBrowserCDPSession();
  const cpu=async()=>{const {processInfo:list}=await processInfo.send('SystemInfo.getProcessInfo');return new Map(list.map(m=>[m.id,m.cpuTime]))};
  const pageInfo=async p=>await p.evaluate(()=>{let a=Array.from(document.querySelectorAll('.line'),el=>+el.dataset.n);return {count:a.length,ordered:a.every((n,i)=>i===0||n===a[i-1]+1),head:a.at(-1),nodes:document.getElementsByTagName('*').length,gap:document.querySelector('#scroll').scrollHeight-document.querySelector('#scroll').scrollTop-document.querySelector('#scroll').clientHeight,paused:document.querySelector('#pause').getAttribute('aria-pressed')==='true'}});
  const dash=async()=>{
    const p=await c.newPage();await p.goto(origin);await p.waitForSelector('#connect:enabled');return p
  };
  page=await dash();
  obs=await c.newPage();await obs.setViewportSize({width:460,height:720});await obs.goto(origin+'/obs?only=all');
  await page.bringToFront();
  for(let i=0;i<names.length;i++)await page.fill('#in-'+names[i],['abcdefghijk','test_twitch','test_vk'][i]);
  await page.click('#connect');await obs.waitForSelector('.ol');await page.waitForSelector('.line');
  let session=await c.newCDPSession(page);
  let cpu0=await cpu(),time0=performance.now(),begin=time0;
  let total=0,maxCPU=0,minCPU=100,worstLag=0,maxDom=0;
  log('render test',workers,'logical cores, local 1000/min');
  const ticks=Number(process.env.HC_LOAD_TICKS||20);
  assert.ok(ticks>=1&&ticks<=36);
  for(let i=1;i<=ticks;i++){
   await wait(Math.max(100,begin+i*30000-performance.now()));
   const state=await snap();
   const cpu1=await cpu(),time1=performance.now();
   let cost=0;
   for(const [id,n] of cpu1)cost+=Math.max(0,n-(cpu0.get(id)||0));
   let percent=(cost*100000/(time1-time0)/workers);
   total+=cost;cpu0=cpu1;time0=time1;maxCPU=Math.max(maxCPU,percent);minCPU=Math.min(minCPU,percent);
   const overlays=await obs.locator('.ol').count();
   assert.ok(overlays>0&&overlays<=6);
   let stats='overlay-only';
   if(page&&i!==15){
      const v=await pageInfo(page);
      assert.ok(v.count===300&&v.ordered&&v.gap<6&&!v.paused);
      maxDom=Math.max(v.nodes,maxDom);
      const lag=Math.max(0,state.head-v.head);
      worstLag=Math.max(worstLag,lag);assert.ok(lag<=40);
      stats='window='+v.count+' lag='+lag+' DOM='+v.nodes;
   }
   log('t='+Math.round((time1-begin)/1000)+'s, total='+state.head,'repeats='+state.channels.reduce((sum,z)=>sum+z.skipped,0),stats,'OBS='+overlays,'ChromeCPU='+percent.toFixed(3)+'%');
   if(i===5){await page.close();page=null}
   if(i===8){page=await dash();session=await c.newCDPSession(page)}
   if(i===10){await page.click('#focus');await page.setViewportSize({width:440,height:710})}
   if(i===12){await obs.reload();await obs.waitForSelector('.ol');await page.bringToFront()}
   if(i===14){await session.send('Page.setWebLifecycleState',{state:'frozen'})}
   if(i===15){await session.send('Page.setWebLifecycleState',{state:'active'});await page.bringToFront()}
   if(i===17){await page.keyboard.press('Escape');await page.setViewportSize({width:1100,height:740})}
  }
  assert.equal(issues,0);assert.equal(unexpected,0);
  log('PASS mean Chromium CPU (%)=',(total*100000/(time0-begin)/workers).toFixed(3),'min/max per sample=',minCPU.toFixed(3),maxCPU.toFixed(3),'max elements=',maxDom,'max lag=',worstLag);
 }finally{
  await ch.close();
  await fetch(origin+'/api/command',{method:'POST',headers:{Origin:origin,'Content-Type':'application/json','X-Holostyak':'local'},body:JSON.stringify({action:'quit'})}).catch(()=>{});
 }
}
main().catch(e=>{console.error(e);process.exitCode=1})
