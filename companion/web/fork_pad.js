'use strict';
const PAD_FIRST=0xC3,PAD_LAST=0xD4;
const PAD_NAMES=[['Cross','A'],['Circle','B'],['Square','X'],['Triangle','Y'],['R1','RB'],['L1','LB'],['L2','LT'],['R2','RT'],['D-pad Up','D-pad Up'],['D-pad Down','D-pad Down'],['D-pad Left','D-pad Left'],['D-pad Right','D-pad Right'],['Options','Menu'],['Create','View'],['L3','LS'],['R3','RS'],['PS','Guide'],['Touchpad','Touchpad']];
const PAD_STD=[0xC3,0xC4,0xC5,0xC6,0xC8,0xC7,0xC9,0xCA,0xD0,0xCF,0xD1,0xD2,0xCB,0xCC,0xCD,0xCE,0xD3,0xD4];
const PAD_PROMPT='Press a key, a key combination, a controller button or a button combination';
let FORK={pad_reported:false,pad:false,voice_notes:[]};

function padIsBind(v){const k=(+v||0)&0xFF;return k>=PAD_FIRST&&k<=PAD_LAST}
function padLabel(v){v=+v||0;const ids=[];for(let i=0;i<PAD_NAMES.length;i++)if((v>>(12+i))&1)ids.push(i);ids.push((v&0xFF)-PAD_FIRST);
 const ps=ids.map(i=>PAD_NAMES[i][0]).join(' + '),xb=ids.map(i=>PAD_NAMES[i][1]).join(' + ');return ps===xb?ps:ps+' / '+xb}
function padCode(pressed,fire){let v=fire;for(const b of pressed)if(b!==fire)v|=1<<(12+b-PAD_FIRST);return v}

function padPressed(){const out=new Set();for(const g of navigator.getGamepads?navigator.getGamepads():[]){if(!g||g.mapping!=='standard')continue;
 PAD_STD.forEach((vk,i)=>{if(g.buttons[i]&&g.buttons[i].pressed)out.add(vk)})}return out}

function padNote(v){if(!padIsBind(v))return '';
 const none=FORK.pad_reported&&!FORK.pad?'<span class="err">VISE reads no controller, so this binding does nothing in game.</span> ':'';
 return `${none}<span class="muted">The game also sees this button: its own action happens too.</span>`}
function forkPaint(){document.querySelectorAll('.fork-pad').forEach(e=>{const i=document.getElementById('kb-'+e.dataset.f);forkPut(e,padNote(i?i.value:0))});
 document.querySelectorAll('.fork-vn').forEach(e=>forkPut(e,forkNotes()))}
function forkNotes(){return (I18N.lang==='ru'&&FORK.voice_notes||[]).map(([t,id])=>`<span class="pill warn">${esc(t)}${id?` <code class="noi18n">${esc(id)}</code>`:''}</span>`).join(' ')}
function forkPut(e,h){if(e.dataset.h!==h){e.dataset.h=h;e.innerHTML=h}}
async function forkFetch(){if(document.hidden)return;try{FORK=await get('/api/fork/state')}catch{}forkPaint()}

const forkKeyLabel=keyLabel;keyLabel=v=>padIsBind(v)?padLabel(v):forkKeyLabel(v);
const forkKeybindBtn=keybindBtn;keybindBtn=(f,v)=>`<div>${forkKeybindBtn(f,v)}<div class="fork-pad" data-f="${f}">${padNote(v)}</div></div>`;
const forkSetKey=setKey;setKey=(f,v)=>{forkSetKey(f,v);forkPaint()};
const forkLangSelect=langSelect;langSelect=()=>{const h=forkNotes();return `${forkLangSelect()}<span class="fork-vn" data-h="${esc(h)}">${h}</span>`};
function forkCancelKey(){if(!keyListen)return;try{keyListen.cancel()}catch{}}
for(const n of ['hashchange','popstate'])window.addEventListener(n,forkCancelKey,true);
for(const n of ['click','auxclick','contextmenu'])document.addEventListener(n,e=>{if(!e.target.closest('.listening'))forkCancelKey()},true);
const forkListenKey=listenKey;listenKey=field=>{forkListenKey(field);const b=document.getElementById('kbb-'+field);if(b)b.textContent=PAD_PROMPT;
 const mine=keyListen,ignore=padPressed(),order=[];
 const tick=()=>{if(keyListen!==mine)return;const now=padPressed();
  for(const vk of ignore)if(!now.has(vk))ignore.delete(vk);
  for(const vk of now)if(!ignore.has(vk)&&!order.includes(vk))order.push(vk);
  if(order.some(vk=>!now.has(vk))){const v=padCode(order,order[order.length-1]);mine.cancel();setKey(field,v);if(window.onKeySet)onKeySet(field,v);return}
  requestAnimationFrame(tick)};
 requestAnimationFrame(tick)};

document.addEventListener('visibilitychange',forkFetch);
forkFetch();setInterval(forkFetch,3000);
