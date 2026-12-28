import {$,makeOverlayLine,applyStyle,listen,sites} from './base.js';
const requested=new URLSearchParams(location.search).get('only');
const scope=Object.hasOwn(sites,requested)||requested==='all'?requested:'twitch';
const list=$('list');
let data=[],config,last=0,timer=0,styleKey='';
const rendered=new WeakMap();
function paint(){
 clearTimeout(timer);
 const now=Date.now();
 const show=data.filter(x=>!config.fade||x.at+config.fade*1000>now).slice(-config.lines);
 const rows=show.map(x=>{
   if(!rendered.has(x))rendered.set(x,makeOverlayLine(x));
   return rendered.get(x)
 });
 while(list.firstElementChild&&!rows.includes(list.firstElementChild))list.firstElementChild.remove();
 for(let i=0;i<rows.length;i++){
   if(list.children[i]!==rows[i])list.insertBefore(rows[i],list.children[i]||null);
 }
 while(list.childElementCount>rows.length)list.lastElementChild.remove();
 if(config.fade&&show.length)timer=setTimeout(paint,Math.max(30,show[0].at+config.fade*1000-now+20));
}
listen('/obs-events?only='+scope,snap=>{
 const style=JSON.stringify(snap.style);
 const refresh=snap.reset||style!==styleKey;
 if(snap.reset){data=[];last=0}
 config=snap.style;
 if(style!==styleKey){styleKey=style;applyStyle(list,config)}
 const old=last;
 for(const x of snap.lines||[]){
   if(x.n<=last||x.demo||(scope!=='all'&&scope!==x.source))continue;
   last=x.n;data.push(x);
 }
 data=data.slice(-10);
 if(refresh||last!==old)paint();
},ok=>{if(!ok){clearTimeout(timer);data=[];last=0;list.replaceChildren()}});
