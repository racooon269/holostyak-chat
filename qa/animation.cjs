// Optional silent preview, drawn from the actual vector rig on a fixed clock.
// Only the two SVGs and the product icon are used. No network or user media.
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path');
const sharp=require('sharp');
const width=720,height=480,frames=81,step=50;
const out=path.resolve(process.argv[2]||'animation');
fs.mkdirSync(out,{recursive:true});
const svg=name=>fs.readFileSync(path.join(__dirname,'..','web',name+'.svg'));
const uri=name=>'data:image/svg+xml;base64,'+svg(name).toString('base64');
const opts={executablePath:process.env.CHROME_EXE||'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',headless:true,args:['--disable-background-networking','--no-first-run','--disable-sync','--disable-default-apps','--no-default-browser-check','--disable-extensions']};
(async()=>{
 const browser=await chromium.launch(opts);
 const raw=Buffer.alloc(width*height*frames*3);
 try{
  const c=await browser.newContext({locale:'ru-RU',viewport:{width,height},reducedMotion:'no-preference'});
  await c.route('**/*',r=>r.abort());
  const page=await c.newPage();
  const elements=svg('gift').toString('utf8');
  await page.setContent('<!doctype html><html lang="ru"><meta charset="utf-8"><style>'+
   '*{box-sizing:border-box}body{background:#101216;margin:0;color:#fff4ea;text-align:center;font-family:"Segoe UI Variable Text","Segoe UI",sans-serif}'+
   'header,span{display:flex;align-items:center;justify-content:center}header{font-weight:655;font-size:16px;gap:8px;letter-spacing:-.03em;padding-top:16px;height:42px}header b{font-size:12px;background:#31221b;color:#ffaf7c;border:1px solid #553322;padding:1px 5px 2px;border-radius:4px}'+
   'main{width:640px;height:294px;margin:0 auto;position:relative}main:before{content:"";position:absolute;inset:8% 0 0;background:center 66%/contain no-repeat url('+uri('landscape')+')}main>svg{display:block;position:relative}'+
   'h1{font-size:34px;line-height:1.15;font-weight:720;letter-spacing:-.04em;margin:0 0 9px}p{font-size:17px;margin:0 0 15px;color:#dedde4}span{font-size:17px;gap:14px;color:#ffae7a;font-weight:630}span:before,span:after{content:"";width:31px;height:1px;background:#a7643f}'+
   '</style><body><header><img src="'+uri('badge')+'" width="25" alt="">Холостяк. Чат<b>1.0</b></header><main>'+elements+'</main>'+
   '<h1>Сергей, спасибо за стримы!</h1><p>Пусть в Черноруси всегда будут патроны, а в чате — свои.</p><span>Максим, Юга и Влада</span></body></html>');
  const count=await page.evaluate(async()=>{
    await document.fonts.ready;
    window.motion=document.getAnimations();for(const a of motion)a.pause();return motion.length
  });
  assert.ok(count>25);
  for(let i=0;i<frames;i++){
    const pose=await page.evaluate(t=>{
     for(const a of motion)a.currentTime=t;
     return Array.from(document.querySelectorAll('.jump')).map(n=>n.getCTM().f);
    },step*i);
    if([0,13,16,19,80].includes(i))console.log('frame',i,pose);
    const png=await page.screenshot();
    if(i===14)fs.writeFileSync(path.join(out,'jump.png'),png);
    const rgb=await sharp(png).removeAlpha().raw().toBuffer();
    assert.equal(rgb.length,width*height*3);rgb.copy(raw,i*rgb.length);
  }
  await page.emulateMedia({reducedMotion:'reduce'});
  assert.equal(await page.evaluate(()=>document.getAnimations().length),0);
 }finally{await browser.close()}
 const delays=Array(frames).fill(step);delays[0]=340;delays[frames-1]=2000;
 const name=path.join(out,'Postcard.gif');
 sharp.cache(false);sharp.concurrency(2);
 await sharp(raw,{raw:{width,height:frames*height,pageHeight:height,channels:3}})
  .gif({loop:0,delay:delays,dither:.2,effort:8,interFrameMaxError:3,interPaletteMaxError:8})
  .toFile(name);
 const m=await sharp(name,{animated:true}).metadata();
 assert.ok(m.pages>55&&m.width===width&&m.pageHeight===height);
 console.log('PASS',m.pages,'frames',m.delay.reduce((a,b)=>a+b,0),'ms',fs.statSync(name).size,'bytes, reduced motion stopped');
})().catch(err=>{console.error(err);process.exitCode=1});
