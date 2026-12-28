export const sites = {
  youtube:{name:'YouTube',hint:'Ссылка на эфир или @канал'},
  twitch:{name:'Twitch',hint:'Имя канала или ссылка'},
  vk:{name:'VK Видео Live',hint:'Имя канала или ссылка'}
};
const symbols={
  gift:'<rect x="3" y="8" width="18" height="4" rx="1"/><path d="M5 12v8h14v-8M12 8v12M12 8C10 1 4 2 5 6q.4 2 7 2C14 1 20 2 19 6q-.4 2-7 2Z"/>',
  open:'<path d="M10 5H5v14h14v-5M13 4h7v7M20 4l-10 10"/>',
  youtube:'<rect x="1" y="4" width="22" height="16" rx="5" fill="#ff3544"/><path d="M10 8l6 4-6 4z" fill="#fff"/>',
  twitch:'<path d="M4 1H23V15L17 21H13L10 24H7V21H1V6Z" fill="#a66aff"/><path d="M6 3H21V14L17 18H13L10 21V18H6Z" fill="white"/><path d="M11 7h2v6h-2zm5 0h2v6h-2z" fill="#8250dc"/>',
  vk:'<rect x="1" y="1" width="22" height="22" rx="6.8" fill="#1685ff"/><path d="M4 7h2.5c.3 4 2.2 6.1 3.8 6.7V7h2.5v3.8c1.7-.2 3.4-2.1 4-3.8h2.6c-.5 2.1-2.3 4.1-3.5 4.9 1.2.6 3.3 2.4 4 5.2h-2.8c-.6-1.6-2-3.3-4.3-3.6V17C7.2 17 4.4 13.2 4 7Z" fill="#fff"/>',
  obs:'<circle cx="12" cy="12" r="10"/><path d="M9 10a5.4 5.4 0 0 1 10-1 5 5 0 0 0-7 3 5.4 5.4 0 0 1-3-7M15 10a5.5 5.5 0 0 1-2 10 5 5 0 0 0 1-7 5.5 5.5 0 0 1 7 1M13 16a5.5 5.5 0 0 1-8-7 5 5 0 0 0 5 5 5.4 5.4 0 0 1-4 5" fill="currentColor" stroke="none"/>',
  power:'<path d="M12 2v10M6.8 5a8.6 8.6 0 1 0 10.4 0"/>',
  help:'<circle cx="12" cy="12" r="9.5"/><path d="M9.3 9a2.8 2.8 0 1 1 4.8 2c-1 1-2.1 1.2-2.1 2.6M12 17h.01"/>',
  info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9h.01"/>',
  pulse:'<path d="M2 13h5l3-9 4 16 3-10 2 3h3"/>',
  plug:'<path d="m13 7 5 5m-8-2 4 4m-9 5-2 2m4-13-1.8 2a5.7 5.7 0 1 0 8.1 8l2-2-8.3-8Zm14-5-3 3m-7 0 2-2a5.6 5.6 0 0 1 7.7 7.7l-2 2"/>',
  link:'<path d="m9 15 6-6m-5 8-2 2a4.2 4.2 0 0 1-6-6l4-4a4.1 4.1 0 0 1 5-1m3-1 2-2a4.2 4.2 0 0 1 6 6l-4 4a4.1 4.1 0 0 1-5 1"/>',
  play:'<path d="M7 4.8c0-1 .9-1.3 1.6-.9l11 7.2c.7.5.7 1.3 0 1.8l-11 7.2c-.7.4-1.6.1-1.6-.9Z" fill="currentColor" stroke="none"/>',
  pause:'<path d="M8 5v14m8-14v14" stroke-width="3"/>',
  expand:'<path d="M4 10V4h6M4 14v6h6m4 0h6v-6m0-4V4h-6"/>',
  minimise:'<path d="M10 4v6H4m16 0h-6V4M4 14h6v6m4 0v-6h6"/>',
  autoscroll:'<path d="M5 6h14M5 10h14m-7 3v7m-4-4 4 4 4-4"/>',
  sliders:'<path d="M3 6h10m4 0h4M3 12h3m5 0h10M3 18h10m4 0h4"/><circle cx="15" cy="6" r="2"/><circle cx="8" cy="12" r="2"/><circle cx="15" cy="18" r="2"/>',
  close:'<path d="m6 6 12 12M6 18 18 6"/>',
  down:'<path d="m6 9 6 6 6-6"/>',
  chevron:'<path d="m9 6 6 6-6 6"/>',
  arrow:'<path d="M4 12h16m-6-6 6 6-6 6"/>',
  arrowDown:'<path d="M12 4v16m-6-6 6 6 6-6"/>',
  retry:'<path d="M21 5v6h-6M3 19v-6h6M4 8a9 9 0 0 1 16 1l1 2M3 13l1 2a9 9 0 0 0 16 1"/>',
  copy:'<rect x="8" y="8" width="12" height="13" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/>',
  warning:'<path d="m12 3 10 18H2Z"/><path d="M12 9v5m0 3h.01"/>',
  all:'<path d="M4 4h16v13H9l-5 4V4Z"/><path d="M8 9h8m-8 4h4"/>',
  stop:'<rect x="5" y="5" width="14" height="14" rx="3" fill="currentColor" stroke="none"/>',
  check:'<path d="m5 12 4 4 10-10"/>'
};
export const $=id=>document.getElementById(id);
const cachedIcons=new Map();
export function icon(name){
  // Only strings from the fixed drawing table above can enter this template.
  if(!Object.hasOwn(symbols,name))name='info';
  if(cachedIcons.has(name))return cachedIcons.get(name).cloneNode(true);
  const t=document.createElement('template');
  t.innerHTML='<svg class="glyph" viewBox="0 0 24 24" fill="none" stroke="'+(Object.hasOwn(sites,name)?'none':'currentColor')+'" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'+symbols[name]+'</svg>';
  const drawing=t.content.firstElementChild;
  cachedIcons.set(name,drawing);return drawing.cloneNode(true);
}
export function el(tag,cls='',value=''){
 const e=document.createElement(tag);if(cls)e.className=cls;if(value!=='')e.textContent=value;return e;
}
export function makeOverlayLine(m){
 const row=el('div','ol '+m.source);
 const user=el('bdi','ol-user',m.author);
 const text=el('bdi','ol-text',m.text);
 row.append(icon(m.source),user,document.createTextNode('  '),text);
 row.dataset.at=m.at;
 return row;
}
export function applyStyle(w,s){
 w.style.setProperty('--obs-size',s.size+'px');
 w.style.setProperty('--obs-shade',s.shade/100);
}

// Reopen the local stream after a half-open connection, not just EventSource errors.
export function listen(url,accept,state){
 let src=null,dead=false,failures=0,timer=0,last=0;
 function stop(){if(src){src.close();src=null}clearTimeout(timer);timer=0}
 function failed(){
  if(dead)return;
  stop();state(false);
  const pause=[600,1200,2400,5000,9000][Math.min(4,failures++)];
  timer=setTimeout(open,pause+Math.random()*180);
 }
 function open(){
  if(dead)return;stop();last=Date.now();
  const es=new EventSource(url);src=es;
  es.onmessage=event=>{
   if(es!==src)return;
   let snap;
   try{snap=JSON.parse(event.data)}catch{failed();return}
   last=Date.now();failures=0;state(true);accept(snap);
  };
  es.addEventListener('heartbeat',()=>{if(src===es)last=Date.now()});
  es.onerror=()=>{if(es===src)failed()};
 }
 function inspect(){if(!dead&&Date.now()-last>27000&&src)failed()}
 const watchdog=setInterval(inspect,5000);
 window.addEventListener('online',open);
 document.addEventListener('visibilitychange',()=>{if(!document.hidden){if(!src)open();else inspect()}});
 window.addEventListener('pageshow',e=>{if(e.persisted&&!dead)open()});
 window.addEventListener('pagehide',stop);
 open();
 return ()=>{dead=true;clearInterval(watchdog);stop()};
}
