import {$,el} from './base.js';

export const profile=Object.freeze({youtube:'@Xo1ostyak',twitch:'xo1ostyak',vk:'xo1ostyak'});
let animation=0;
function play(stage){
 const cover=el('img','jumpers');
 cover.alt='Влада, Юга и Максим прыгают на закате';
 cover.src='/gift.svg?play='+(++animation);
 const scene=el('div','scene');
 scene.append(cover);
 stage.replaceChildren(scene,el('h1','','Сергей, спасибо за стримы!'),
    el('p','wish','Пусть в Черноруси всегда будут патроны, а в чате — свои.'),
    el('div','signature','Максим, Юга и Влада'));
}
export function postcard(pref,showDialog){
 let fresh=!pref.get('opened',false),visible=false;
 const first=$('giftStage'),panel=$('cardStage');
 $('replay').onclick=()=>play(first);
 $('giftButton').onclick=()=>{showDialog('cardDialog');play(panel)};
 $('cardDialog').onclose=()=>panel.replaceChildren();
 $('cardReplay').onclick=()=>play(panel);
 return (ready,empty)=>{
  if(!ready)return;
  if(fresh){
   fresh=false;
   if(empty){
    visible=true;
    first.hidden=$('replay').hidden=false;
    $('empty').classList.add('first');
    play(first);pref.set('opened',true);
   }
  }else if(!empty&&visible){
   visible=false;first.hidden=$('replay').hidden=true;
   $('empty').classList.remove('first');
   first.replaceChildren();
  }
 };
}
