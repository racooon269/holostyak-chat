import {$,el,icon,listen,sites,applyStyle,makeOverlayLine} from './base.js';
import {postcard,profile} from './gift.js';

const keys=Object.keys(sites);
const state={online:false,session:'',channels:[],demo:false,config:{size:22,lines:6,fade:0,shade:66}};
const pref={
 get(key,fallback){try{return JSON.parse(localStorage.getItem('hc1:'+key))??fallback}catch{return fallback}},
 set(key,v){try{localStorage.setItem('hc1:'+key,JSON.stringify(v))}catch{}}
};
const fields={},phases={off:'Отключён',connecting:'Подключение',online:'На связи',retry:'Повтор'};
let scope='all', paused=false, latest=[],seenHead=0,unread=0, pendingStyle=null,exited=false,toastTimer,connectionKey='',userFont=Number(pref.get('font',17));
function text(node,s){if(node.textContent!==s)node.textContent=s}
function title(btn,s){if(btn.title!==s)btn.title=s;if(btn.getAttribute('aria-label')!==s)btn.setAttribute('aria-label',s)}
function iBtn(i,tip){
 const b=el('button','icon');b.type='button';b.append(icon(i));title(b,tip);return b;
}
function toast(msg){
 text($('toast'),msg);$('toast').hidden=false;clearTimeout(toastTimer);
 toastTimer=setTimeout(()=>{$('toast').hidden=true},3000);
}
const fullTime=new Intl.DateTimeFormat('ru-RU',{hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false});
const shortTime=new Intl.DateTimeFormat('ru-RU',{hour:'2-digit',minute:'2-digit'});
function when(ts){return ts?fullTime.format(ts):'—'}
function ago(ts){
 if(!ts)return '—';
 const sec=Math.max(0,Math.floor((Date.now()-ts)/1000));
 if(sec<2)return 'сейчас';
 if(sec<60)return sec+' с назад';
 if(sec<3600)return Math.floor(sec/60)+' мин назад';
 return when(ts);
}
function plural(n){
 const d=n%10;
 return n+' '+(n%100>=11&&n%100<=14?'сообщений':d===1?'сообщение':d>=2&&d<=4?'сообщения':'сообщений');
}
const active=()=>state.channels.filter(x=>x.phase!=='off');
// An offline channel is expected before the broadcast. Keep failures visible
// separately and never treat a quiet but confirmed subscription as offline.
function awaitingShow(x){
 if(x.phase!=='retry')return false;
 if(x.key==='vk')return x.detail==='Канал пока не в эфире';
 return x.key==='youtube'&&x.target?.startsWith('@')&&x.detail?.startsWith('Открытый эфир не найден');
}
function phaseName(x){return awaitingShow(x)?'Ждём эфир':phases[x.phase]}
function countdown(x){
 const remaining=Math.max(1,Math.ceil((x.retryAt-Date.now())/1000));
 return remaining>90?Math.ceil(remaining/60)+' мин':remaining+' с';
}
function source(key){return state.channels.find(x=>x.key===key)||{phase:'off',target:'',count:0}}
function setError(message=''){$('formError').hidden=!message;text($('formError'),message)}
async function action(data){
 const r=await fetch('/api/command',{method:'POST',headers:{'Content-Type':'application/json','X-Holostyak':'local'},body:JSON.stringify(data),signal:AbortSignal.timeout(6000)});
 const j=await r.json();if(!r.ok)throw Error(j.error||'Не удалось выполнить команду');
 return j;
}
function visibleError(e){return e instanceof TypeError||e.name==='TimeoutError'?'Нет связи с приложением. Повторите попытку.':e.message}
function setIcon(btn,name,label){
 if(btn.dataset.draw!==name){btn.replaceChildren(icon(name));btn.dataset.draw=name}
 title(btn,label);
}
function showSources(){document.body.classList.add('drawer');$('curtain').hidden=false}
function hideSources(){document.body.classList.remove('drawer');$('curtain').hidden=true}
function showDialog(id){
 $('menu').hidden=true;$('filter').setAttribute('aria-expanded','false');
 if(id==='diagnostics')renderDiagnostics();
 if(id==='obs'){updateObs(state.config);preview()}
 $(id).showModal();
}
document.querySelectorAll('[data-i]').forEach(x=>{x.append(icon(x.dataset.i));if(x.title)title(x,x.title)});
document.querySelectorAll('button[title]').forEach(x=>title(x,x.title));
document.querySelectorAll('[data-close]').forEach(x=>x.onclick=()=>x.closest('dialog').close());
document.querySelectorAll('dialog').forEach(x=>x.addEventListener('click',e=>{
 if(e.target!==x)return;
 const b=x.getBoundingClientRect();
 if(e.clientX<b.left||e.clientX>b.right||e.clientY<b.top||e.clientY>b.bottom)x.close();
}));
$('drawer').onclick=$('mobileSources').onclick=showSources;
$('closeSources').onclick=$('curtain').onclick=hideSources;
$('goObs').onclick=()=>showDialog('obs');
const showGift=postcard(pref,showDialog);
$('health').onclick=$('offlineDetails').onclick=()=>{hideSources();showDialog('diagnostics')};
$('help').onclick=()=>showDialog('info');
$('quit').onclick=()=>showDialog('confirm');
$('exit').onclick=async()=>{
 try{await action({action:'quit'});exited=true;endListen();
 $('confirm').close();
 const closed=el('section','closed');const img=el('img');img.src='/badge.svg';img.width=56;
 closed.append(img,el('h1','','Работа завершена'),el('p','','Можно закрыть окно. Для нового сеанса запустите «Холостяк. Чат» ещё раз.'));
 document.body.replaceChildren(closed);
 }catch(e){toast(visibleError(e))}
};

// 1.0.0 wrote "remember=false" even if the viewer never touched it.
// Adopt its stored IDs, but start the new switch on once per profile.
$('remember').checked=pref.get('saveChannels',true)===true;
function remember(){
 const should=$('remember').checked;
 pref.set('saveChannels',should);
 const kept={};
 if(should){
   for(const k of keys)kept[k]=fields[k].linked;
 }
 pref.set('channels',kept);
}
$('remember').onchange=remember;
const saved=$('remember').checked?pref.get('channels',{}):{};
for(const k of keys){
 const item=el('section','channel '+k);item.dataset.phase='off';
 const name=el('label','siteName',sites[k].name);name.prepend(icon(k));name.htmlFor='in-'+k;
 const label=el('div','rowName');
 const tag=el('button','stateBtn');tag.type='button';
 title(tag,'Подробнее о соединении');tag.onclick=()=>showDialog('diagnostics');
 const hint=el('span','stateText');
 tag.append(el('span','dot'),hint);
 label.append(name,tag);
 const editor=el('div','editor');const input=el('input');input.type='text';input.id=name.htmlFor;
 input.autocapitalize='none';input.autocomplete='off';input.spellcheck=false;input.maxLength=2048;
 input.placeholder=sites[k].hint;input.value=typeof saved[k]==='string'?saved[k]:profile[k];
 const button=iBtn('arrow','Подключить '+sites[k].name);
 const helper=el('small','problem');helper.hidden=true;
 editor.append(input,button);
 item.append(label,editor,helper);
 $('rows').append(item);
 fields[k]={item,input,button,helper,tag,hint,linked:input.value,dirty:false};
 input.oninput=()=>{
   fields[k].dirty=true;setError();refreshForm();
   if(!input.value.trim())fields[k].linked='';
 };
 input.onkeydown=e=>{
  if(e.key==='Enter'){e.preventDefault();if(input.value.trim())connect([k]);else if(source(k).target)disconnect(k);else input.focus()}
 };
 button.onclick=()=>{
  const x=source(k);
  if(x.phase!=='off'&&input.value.trim()===x.target)disconnect(k);
  else if(input.value.trim())connect([k]);
  else if(x.phase!=='off')disconnect(k);
  else input.focus()
 };
}
// The first visit is already configured, even without any platform request.
// Preserve a deliberate opt-out and previously accepted custom IDs.
if($('remember').checked)remember();
let busy=false;
function remaining(){
 return keys.filter(k=>source(k).phase==='off'&&fields[k].input.value.trim());
}
$('connectMore').onclick=()=>connect(remaining());
$('restoreProfile').onclick=()=>{
 for(const k of keys){
  fields[k].input.value=profile[k];
  fields[k].dirty=source(k).target!==profile[k];
  fields[k].linked=profile[k];
 }
 setError();refreshForm();
 if($('remember').checked)remember();
 toast(active().length?'Каналы заполнены. Нажмите «Применить изменения».':'Каналы Сергея заполнены.');
};
$('quickStart').onclick=()=>{
 if(active().length)return;
 if(!remaining().length){showSources();return}
 submit();
};
function changedFields(){
 return keys.filter(k=>{
   const f=fields[k],x=source(k);
   return f.dirty&&f.input.value.trim()!==x.target;
 })
}
function refreshForm(){
 let any=false;
 for(const k of keys){
   const f=fields[k],x=source(k),live=x.phase!=='off',val=f.input.value.trim();
   const same=live&&val===x.target;
   if(f.item.dataset.phase!==x.phase)f.item.dataset.phase=x.phase;
   text(f.hint,state.online?phaseName(x):'Нет данных');
   f.tag.hidden=x.phase==='off';
   title(f.tag,state.online?phaseName(x)+' · '+(live?x.detail+' · '+plural(x.count):''):'Нет связи с программой');
   let warn='';
   if(x.phase==='retry')warn=awaitingShow(x)?'Проверим начало эфира через '+countdown(x):x.detail+' · ещё '+countdown(x);
   if(live&&!same)warn='Сейчас подключён '+x.target;
   f.helper.hidden=!warn;text(f.helper,warn);
   f.button.classList.toggle('disconnect',!!same);
   f.button.disabled=busy||!state.online;
   setIcon(f.button,same||live&&!val?'close':'arrow',(same||live&&!val?'Отключить ':'Подключить ')+sites[k].name);
   any=any||live;
 }
 const stop=any&&changedFields().length===0;
 const many=keys.filter(k=>fields[k].input.value.trim()).length>1;
 const defaults=keys.every(k=>profile[k]===fields[k].input.value.trim());
 const label=stop?'Отключить все':any?'Применить изменения':defaults?'Подключить мои каналы':many?'Подключить все':'Подключить';
 $('connect').disabled=busy||!state.online;
 $('restoreProfile').hidden=defaults;
 $('restoreProfile').disabled=busy;
 $('connectMore').hidden=!stop||!remaining().length;
 $('connectMore').disabled=$('quickStart').disabled=busy||!state.online;
 text($('quickStart'),!any&&!remaining().length?'Выбрать каналы':label);
 if(!any&&scope==='all'&&!state.demo){
   text($('emptyTitle'),remaining().length?'Каналы готовы':'Здесь появятся сообщения');
   text($('emptyText'),remaining().length?'Нажмите «'+label+'», чтобы читать чат в одном окне.':'Укажите хотя бы один канал или верните каналы Сергея.');
 }
 $('connect').classList.toggle('deactivate',stop);
 if($('connect').dataset.label!==label){
   $('connect').replaceChildren(icon(stop?'stop':any?'check':'plug'),document.createTextNode(label));
   $('connect').dataset.label=label
 }
 $('connect').dataset.stop=stop?'1':'0';
}
function syncInputs(snap,changed=[]){
 for(const x of snap.channels||[]){
   const f=fields[x.key];if(!f)continue;
   if(changed.includes(x.key))f.dirty=false;
   if(x.target&&!f.dirty&&f.linked!==x.target){
      f.input.value=x.target;f.linked=x.target
   }
   if(changed.includes(x.key)&&x.target){f.input.value=x.target;f.linked=x.target}
 }
}
async function configure(channels,cmd='connect'){
 if(busy)return;busy=true;setError();refreshForm();
 const initial=state.channels,session=state.session;
 const inputs=Object.fromEntries(keys.map(k=>[k,fields[k].input.value]));
 try{
  const result=await action({action:cmd,channels});
  if(result.session!==session||state.session!==session)return;
  // A new stream event can arrive before the answer to this command.
  // Never roll live status back to the earlier HTTP snapshot.
  if(state.channels===initial)state.channels=result.channels;
  const submitted=(cmd==='stop'?keys:Object.keys(channels)).filter(k=>fields[k].input.value===inputs[k]);
  syncInputs(result,submitted);
  if(state.channels!==result.channels)syncInputs(state);
  remember();
  if(cmd==='connect'&&Object.values(channels).some(Boolean)){
    if(document.activeElement?.tagName==='INPUT')document.activeElement.blur();
    hideSources();
  }
 }catch(e){setError(visibleError(e));if(!document.body.classList.contains('drawer')&&innerWidth<=755)toast(visibleError(e))}
 finally{busy=false;refreshForm()}
}
function connect(which){return configure(Object.fromEntries(which.map(k=>[k,fields[k].input.value.trim()])))}
function disconnect(k){return configure({[k]:''})}
async function submit(){
 if($('connect').dataset.stop==='1')return configure({},'stop');
 if(!keys.some(k=>fields[k].input.value.trim())){
   if(active().length)return configure({},'stop');
   fields.youtube.input.focus();setError('Введите хотя бы один канал или ссылку на эфир.');return
 }
 await connect(active().length?changedFields():keys);
}
$('form').onsubmit=e=>{e.preventDefault();submit()};
$('demo').onclick=$('endDemo').onclick=async()=>{
 try{await action({action:'demo',enabled:!state.demo});hideSources();if(document.body.classList.contains('focus'))setFocus(false);setFilter('all')}
 catch(e){toast(visibleError(e))}
};

let lastDiag=0,windowGap='',windowGapAt=0,seenEpoch=0;
function renderDiagnostics(){
 lastDiag=Date.now();
 const list=$('diagChannels');
 if(!state.online){
   list.dataset.identities='';list.replaceChildren(el('div','gap','Связь с программой потеряна. Ждём новый ответ…'));text($('footMemory'),'');return
 }
 const identities=state.channels.map(x=>[x.phase,x.key,x.target,x.detail].join('/')).join('|');
 if(list.dataset.identities!==identities){
   list.dataset.identities=identities;
   list.replaceChildren();
   for(const x of state.channels){
     const root=el('div','diagRow '+x.key);root.dataset.phase=x.phase;
     const row=el('div','diagTop');
     row.append(icon(x.key),el('b','',sites[x.key].name),el('span','labelTarget',x.target||''),el('span','spacer'),el('span','dot'),el('span','diagState',phaseName(x)));
     const extra=el('div','diagDetail');extra.id='extra-'+x.key;
     root.append(row,extra);
     if(x.target){
      const retry=iBtn('retry','Обновить подключение '+sites[x.key].name);
      retry.onclick=()=>configure({[x.key]:x.target},'retry');
      row.append(retry);
     }
     list.append(root)
   }
 }
 for(const x of state.channels){
   const out=$('extra-'+x.key);if(!out)continue;
   if(!x.target){out.hidden=true;continue}
   const info=x.detail+(x.phase==='retry'?' · следующая попытка через '+countdown(x):'');
   const b=el('div','diagGrid');
   for(const [k,v] of [['Связь',x.exchange?ago(x.exchange):'—'],['Сообщение',x.last?when(x.last):'—'],['Принято',String(x.count)],['Переподключений',String(x.retries)]]){
    const piece=el('div');piece.append(el('span','',k),el('strong','',v));b.append(piece)
   }
   out.replaceChildren(el('div','muted',info),b);
   if(x.video)out.append(el('div','muted','Эфир YouTube · '+x.video));
   if(x.gapAt){
     let suffix=x.key==='twitch'?'В гостевом режиме истории Twitch нет.':'Из истории получено '+x.recovered+'.';
     out.append(el('div','gap','Обрыв в '+when(x.gapAt)+' · '+x.reason+'. Возможен пропуск. '+suffix))
   }
 }
 text($('footMemory'),'В памяти '+latest.filter(m=>!m.demo).length+' из 300 сообщений. Отсеяно повторов по ID — '+state.channels.reduce((sum,c)=>sum+c.skipped,0)+'. Программа не ведёт журнал чата.'+(windowGap?' '+windowGap:''));
}
function refreshHealth(force=false){
 if(!state.online){
  text($('connected'),'— из 3');$('connected').classList.remove('on');
  text($('healthInfo'),'Нет связи с программой');$('health').dataset.phase='off';$('offlineStrip').hidden=true;
  if($('diagnostics').open&&force)renderDiagnostics();
  refreshForm();return
 }
 const all=active(),ok=all.filter(x=>x.phase==='online').length;
 const waiting=all.filter(awaitingShow);
 const lost=all.filter(x=>x.phase==='retry'&&!awaitingShow(x)||x.phase==='connecting'&&x.gapAt),resumed=all.filter(x=>x.gapAt&&x.phase==='online');
 text($('connected'),ok+' из 3');
 $('connected').classList.toggle('on',ok>0);
 const maxAge=all.filter(x=>x.phase==='online'&&x.exchange>0).map(x=>x.exchange);
 const v=lost.length?'Идёт восстановление':waiting.length?'Ожидаем начало эфира':!all.length?state.demo?'Локальное демо':'Нет подключений':maxAge.length?'Связь · '+ago(Math.min(...maxAge)):'Подключаемся…';
 text($('healthInfo'),v);
 $('health').dataset.phase=lost.length||waiting.length?'retry':ok?'online':'off';
 const recent=resumed.filter(x=>Date.now()-x.restoredAt<120000);
 const lag=Date.now()-windowGapAt<120000?windowGap:'';
 $('offlineStrip').hidden=!(lost.length||recent.length||lag||waiting.length);
 const namesOf=group=>group.map(x=>sites[x.key].name).join(', ');
 text($('offlineText'),lost.length?namesOf(lost)+' · '+(lost.length===1?lost[0].detail:'восстанавливаем связь'):recent.length?namesOf(recent)+' · связь восстановлена, возможен пропуск':lag||(waiting.length?namesOf(waiting)+' · ждём эфир и проверяем автоматически':''));
 refreshForm();
 if($('diagnostics').open&&(force||Date.now()-lastDiag>=900))renderDiagnostics()
}

function setFont(n){
 userFont=Math.min(32,Math.max(13,n||17));
 document.documentElement.style.setProperty('--reading',userFont+'px');
 $('smaller').disabled=userFont===13;$('larger').disabled=userFont===32;
 title($('smaller'),'Уменьшить текст · '+userFont+' пкс');title($('larger'),'Увеличить текст · '+userFont+' пкс');
 pref.set('font',userFont);if(!paused)toEnd()
}
function setFocus(on){
 hideSources();document.body.classList.toggle('focus',on);
 $('focus').hidden=on;$('unfocus').hidden=!on;
 if(!paused)toEnd()
}
function toEnd(){const e=$('scroll');e.scrollTop=e.scrollHeight}
function updatePause(){
 $('jump').hidden=!paused||!latest.length;
 text($('jumpText'),unread?'Новые · '+unread:'Вернуться к новым');
 text($('autoText'),paused?'Прокрутка на паузе':'Автопрокрутка');
 $('autoscroll').setAttribute('aria-pressed',String(!paused));$('pause').setAttribute('aria-pressed',String(paused));
 setIcon($('pause'),paused?'play':'pause',(paused?'Продолжить':'Приостановить')+' прокрутку (пробел)');
}
function setPause(p){
 if(p===paused)return;
 paused=p;
 if(!paused){unread=0;drawAll()}
 updatePause();
}
$('pause').onclick=$('autoscroll').onclick=()=>setPause(!paused);
$('jump').onclick=()=>setPause(false);
$('smaller').onclick=()=>setFont(userFont-1);
$('larger').onclick=()=>setFont(userFont+1);
$('focus').onclick=()=>setFocus(true);
$('unfocus').onclick=()=>setFocus(false);
$('scroll').onscroll=()=>{
 const el=$('scroll');
 if(!paused&&!el.hidden&&el.scrollHeight-el.scrollTop-el.clientHeight>45)setPause(true)
};
window.addEventListener('resize',()=>{if(innerWidth>755)hideSources();if(!paused)toEnd()});
document.addEventListener('keydown',e=>{
 if(e.ctrlKey||e.altKey||e.metaKey||e.repeat||document.querySelector('dialog[open]'))return;
 if(e.key==='Escape'){
   if(!$('menu').hidden){toggleMenu(false);return}
   hideSources();setFocus(false);return
 }
 if(/^(INPUT|SELECT|TEXTAREA)$/.test(e.target.tagName))return;
 if(e.code==='KeyF'){e.preventDefault();setFocus(!document.body.classList.contains('focus'))}
 if(e.code==='Space'&&!(e.target.tagName==='BUTTON'&&e.target.matches(':focus-visible'))){e.preventDefault();setPause(!paused)}
});

function toggleMenu(on){
 $('menu').hidden=!on;$('filter').setAttribute('aria-expanded',String(on));
 if(!on)return;
 $('menu').replaceChildren();
 for(const key of ['all',...keys]){
  const item=el('button',key===scope?'selected':'');item.append(icon(key),el('span','',key==='all'?'Общий чат':sites[key].name),el('span','spacer'));
  if(key===scope)item.append(icon('check'));
  item.onclick=()=>setFilter(key);$('menu').append(item)
 }
}
function setFilter(k){
 scope=k;toggleMenu(false);text($('filterName'),k==='all'?'Общий чат':sites[k].name);
 paused=false;unread=0;drawAll();updatePause()
}
$('filter').onclick=()=>toggleMenu($('menu').hidden);
$('showAll').onclick=()=>setFilter('all');
document.addEventListener('click',e=>{if(!e.target.closest('.filterwrap'))toggleMenu(false)});

function row(m){
 const r=el('article','line '+m.source);
 r.dataset.n=m.n;
 const side=el('span','siteIcon');side.title=sites[m.source].name;side.append(icon(m.source));
 const body=el('div','lineBody');
 const author=el('bdi','who',m.author);
 const content=el('bdi','content',m.text);
 const time=el('time','time',shortTime.format(m.at));time.title=when(m.at);
 body.append(author,document.createTextNode('  '),content);
 r.append(side,body,time);return r;
}
function match(m){return scope==='all'||scope===m.source}
function updateEmpty(){
 const n=$('lines').childElementCount;
 showGift(!!state.session,n===0&&!active().length&&scope==='all'&&!state.demo);
 $('empty').hidden=n!==0;$('scroll').hidden=n===0;
 if(n===0){
   const some=active().length>0;
   const filtered=scope!=='all';
   if(filtered||some){
    const confirmed=active().some(x=>x.phase==='online');
    const waiting=active().some(awaitingShow);
    text($('emptyTitle'),filtered?'Нет сообщений '+sites[scope].name:confirmed?'Ждём новые сообщения':waiting?'Ждём начало эфира':'Подключаемся к чатам');
    text($('emptyText'),filtered?'В этом фильтре видны сообщения только одной площадки.':waiting?'Можно оставить окно открытым. Программа повторит попытку сама.':'Новые сообщения появятся здесь. Ответы площадок видны в разделе «Состояние связи».');
   }
   $('demo').hidden=some||filtered||state.demo;
   $('quickStart').hidden=some||filtered||state.demo;
   $('mobileSources').hidden=some||filtered||state.demo;
   $('showAll').hidden=!filtered
 }
 const total=state.demo?latest.filter(match).length:state.channels.reduce((sum,c)=>sum+((scope==='all'||c.key===scope)?c.count:0),0);
 text($('totals'),plural(total));
 $('totals').title='Получено с начала подключения. В памяти — последние 300 сообщений.';
}
function drawAll(){
 const list=$('lines');list.replaceChildren(...latest.filter(match).map(row));updateEmpty();toEnd();
}
function accept(s){
 const newSession=s.session!==state.session;
 const reset=s.reset||newSession;
 if(newSession||s.demo){windowGap='';windowGapAt=0}
 else if(reset&&seenEpoch===s.epoch&&s.lines?.length&&s.lines[0].n>seenHead+1){
   windowGapAt=Date.now();
   windowGap='В '+when(windowGapAt)+' окно отстало. Вне буфера осталось '+plural(s.lines[0].n-seenHead-1)+'.';
 }
 seenEpoch=s.epoch;
 state.session=s.session;state.demo=s.demo;state.channels=s.channels;
 text($('appVersion'),s.version);$('demoLabel').hidden=!state.demo;$('endDemo').hidden=!state.demo;
 if(newSession){
   const remembered=pref.get('style',null);
   if(remembered&&JSON.stringify(remembered)!==JSON.stringify(s.style)&&JSON.stringify(s.style)===JSON.stringify({size:22,lines:6,fade:0,shade:66})){
     state.config=remembered;sendStyle(remembered)
   }
 }
 if(!pendingStyle)state.config=s.style;
 if(reset){latest=[];seenHead=0;paused=false;unread=0}
 const fresh=[];
 for(const m of s.lines||[]){
   if(m.n<=seenHead||!Object.hasOwn(sites,m.source))continue;
   seenHead=m.n;latest.push(m);if(match(m))fresh.push(m);
 }
 latest=latest.slice(-300);
 seenHead=Math.max(seenHead,s.head);
 if(reset)drawAll();
 else if(paused){unread+=fresh.length;updateEmpty()}
 else{
   const list=$('lines');
   if(fresh.length)list.append(...fresh.map(row));
   while(list.firstElementChild&&latest.length&&Number(list.firstElementChild.dataset.n)<latest[0].n)list.firstElementChild.remove();
   updateEmpty();
   if(fresh.length)toEnd()
 }
 const sk=JSON.stringify(s.channels.map(x=>[x.key,x.phase,x.target,x.detail]));
 const changed=sk!==connectionKey;
 if(changed){connectionKey=sk;syncInputs(s)}
 updatePause();refreshHealth(changed||reset)
}

let styleTimer=0,styleRev=0;
function sendStyle(conf){
 const rev=++styleRev;
 pendingStyle=conf;clearTimeout(styleTimer);
 styleTimer=setTimeout(async()=>{
    try{const j=await action({action:'style',style:conf});if(rev===styleRev){state.config=j.style;pref.set('style',j.style)}}
    catch(e){toast(visibleError(e))}
    finally{if(rev===styleRev)pendingStyle=null}
 },120)
}
const sliders=[['size','Размер текста',14,42,' пкс'],['lines','Сообщений в кадре',1,10,''],['shade','Затемнение фона',0,95,'%']];
for(const [id,label,lo,hi,unit] of sliders){
 const line=el('label','setting',label),v=el('output');v.id=id+'Value';
 const input=el('input');input.type='range';input.min=lo;input.max=hi;input.id='setting-'+id;input.setAttribute('aria-label',label);
 line.append(v,input);$('sliders').append(line);
 input.oninput=()=>{const st={...state.config,[id]:Number(input.value)};state.config=st;updateObs(st);sendStyle(st)}
}
function updateObs(conf){
 for(const [id,label,lo,hi,unit] of sliders){
  $('setting-'+id).value=conf[id];text($(id+'Value'),conf[id]+unit);
 }
 $('fade').value=String(conf.fade);preview()
}
$('fade').onchange=()=>{state.config={...state.config,fade:Number($('fade').value)};sendStyle(state.config)};
const examples=[['Кедр','Что в рюкзаке?'],['Рома','Игра хорошо слышна'],['Fox','Добрый вечер!'],['Никита','Когда идём в город?'],['Борис','Красивый закат'],['Марина','Где вы сейчас?'],['Лесник','Удачного рейда!'],['kira_7','Впереди у дома кто-то есть 👀'],['Антон','Вижу дым на горизонте'],['NordLive','Вот это выстрел!']];
function preview(){
 const filter=$('obsScope').value,cfg=state.config;
 $('address').value=location.origin+'/obs?only='+filter;
 $('openObs').href=$('address').value;
 text($('scopeNote'),filter==='twitch'?'Для одновременного вещания на Twitch.':filter==='all'?'Не выводите общий чат в эфир Twitch при одновременной трансляции.':'В личном окне остаются все площадки.');
 $('scopeNote').classList.toggle('warn',filter==='all');
 const ex=$('exampleOverlay');
 applyStyle(ex,{...cfg,size:Math.round(cfg.size*.73)});
 ex.replaceChildren(...examples.slice(-cfg.lines).map(([author,txt],i)=>makeOverlayLine({author,text:txt,source:filter==='all'?keys[(i+2)%3]:filter,at:0})));
}
$('obsScope').onchange=preview;
$('address').onclick=()=>$('address').select();
$('copy').onclick=async()=>{
 const b=$('copy');
 try{await navigator.clipboard.writeText($('address').value)}
 catch{ $('address').select();if(!document.execCommand('copy')){b.textContent='Нажмите Ctrl+C';return}}
 b.replaceChildren(icon('check'),document.createTextNode('Скопировано'));
 setTimeout(()=>b.replaceChildren(icon('copy'),document.createTextNode('Копировать')),1700);
};
function connection(ok){
 if(exited||(ok===state.online&&$('socketNote').hidden===ok))return;
 state.online=ok;
 $('socketNote').hidden=ok;
 if(!ok)text($('socketNote'),'Окно потеряло связь с программой. Восстанавливаем… Если вы вышли, запустите «Холостяк. Чат» снова.');
 document.body.classList.toggle('disconnected',!ok);
 if(!ok)refreshHealth(true);
}
setFont(userFont);refreshForm();
setInterval(()=>{if(!document.hidden&&!exited)refreshHealth()},1000);
const endListen=listen('/events',accept,connection);
