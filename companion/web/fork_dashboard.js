'use strict';
(()=>{
const NEEDS_NUMBER='This field needs a number. The stored value stays.';
const NEEDS_MODEL='This role needs a model. The stored one stays.';
const FIELD='input:not([type=file]),textarea,select',SETTING='[data-s],[data-n],[data-t],[data-w],[data-we]';
const main=$('#main'),never=new Promise(()=>{}),startTimer=window.setTimeout;
let turn=0,loading=0,keep=false,again=false,late=null,full=false,timer=0,callsAt=0,held=[],replaced=()=>{};

const valueOf=x=>x.type==='checkbox'||x.type==='radio'?x.checked:x.value;
const setValue=(x,v)=>{if(typeof v==='boolean')x.checked=v;else x.value=v};
const unsaved=x=>x._typed&&!x.hasAttribute('onchange')&&valueOf(x)!==x._was;
document.addEventListener('input',e=>{e.target._typed=true},true);

function fields(root){const seen={},out=new Map();
 for(const x of root.querySelectorAll(FIELD)){const k=x.id&&x.id+(x.dataset.to||'')||[...x.attributes].filter(a=>/^(data-|name$|oninput$)/.test(a.name)).map(a=>a.name+a.value).join();
  seen[k]=(seen[k]||0)+1;out.set(k+'#'+seen[k],x)}
 return out}
function holding(){const a=document.activeElement;
 return [...fields(main)].filter(([,x])=>unsaved(x)||x===a).map(([k,x])=>({k,v:unsaved(x)?valueOf(x):undefined,was:x._was,focus:x===a,text:x.selectedOptions?.[0]?.text,from:x.selectionStart,to:x.selectionEnd}))}
function fits(h){const t=document.createElement('template');t.innerHTML=h;const next=fields(t.content);
 return holding().every(({k,v})=>v===undefined||next.has(k))}
function restore(list){const now=fields(main);
 for(const h of list){const x=now.get(h.k);if(!x)continue;
  if(h.v!==undefined){if(valueOf(x)!==h.v)x._was=h.was;setValue(x,h.v);x._typed=true;if(x.options&&x.value!==h.v)x.add(new Option(h.text,h.v,false,true))}
  if(h.focus&&document.activeElement!==x){x.focus({preventScroll:true});if(typeof h.from==='number')x.setSelectionRange(h.from,h.to)}}}

document.addEventListener('input',e=>{const to=e.target.matches('#ph-in,#phm-tx')&&$('#ph-in')?.dataset.to;if(to)sessionStorage.setItem('vn-ph',to)});

const quoteNames=h=>String(h??'').replace(/ on\w+="[^"]*"/g,a=>a.replace(/&#92;/g,'&#92;&#92;').replace(/&#39;/g,'\\&#39;').replace(/\r/g,'\\r').replace(/\n/g,'\\n'));
const inner=Object.getOwnPropertyDescriptor(Element.prototype,'innerHTML'),insert=Element.prototype.insertAdjacentHTML;
Object.defineProperty(Element.prototype,'innerHTML',{...inner,set(h){
 if(this!==main){inner.set.call(this,quoteNames(h));return}
 if(h.startsWith('<div class="loading-page">')&&(keep||!loading||late!==curHash()))return;
 held=keep?holding():[];
 this.dataset.at=curHash();
 inner.set.call(this,quoteNames(h));
 for(const x of this.querySelectorAll(FIELD))x._was=valueOf(x);
 restore(held)}});
Element.prototype.insertAdjacentHTML=function(where,h){insert.call(this,where,quoteNames(h))};

window.setTimeout=(f,ms,...args)=>{const at=curHash();
 return startTimer(typeof f!=='function'?f:(...a)=>{late=at;try{f(...a)}finally{late=null}},ms,...args)};
const soon=ms=>{clearTimeout(timer);timer=startTimer(tick,ms)};
function tick(){if(mouseDown||String(getSelection())||$('#modal.show'))soon(1000);else if(full){full=false;late=curHash();try{render()}finally{late=null}}else softRender()}
async function run(load){const n=loading=++turn;again=full=false;clearTimeout(timer);replaced();
 try{await Promise.race([load(),new Promise(end=>{replaced=end})])}finally{if(loading===n){loading=0;if(again)soon(1000)}}
 return n===turn}

const baseRender=render,baseSoftRender=softRender;
render=async opt=>{const delayed=late!==null;
 if(delayed){if(late!==curHash())return;if(document.hidden||loading){again=full=true;return}}
 keep=delayed;if(await run(()=>baseRender(opt))&&delayed)restore(held)};
softRender=async()=>{
 if(late!==null&&late!==curHash())return;
 if(document.hidden||loading){again=true;return}
 if(page==='calls'){const wait=callsShown>1000||document.querySelector('[id^=call-][style=""]')?5000:callsAt+5000-Date.now();if(wait>0){soon(wait);return}}
 keep=true;await run(baseSoftRender)};
document.addEventListener('visibilitychange',()=>{if(!document.hidden&&again){again=false;tick()}});
for(const k of Object.keys(pages)){const load=pages[k];
 pages[k]=async()=>{const n=turn;if(k==='calls')callsAt=Date.now();
  let h,failed;try{h=await load.call(pages)}catch(e){failed=e}
  if(n!==turn)return never;
  if(keep&&(failed||!fits(h))){loading=0;soon(5000);return never}
  if(failed)throw failed;
  return h}}

window.addEventListener('unhandledrejection',e=>toast((e.reason&&e.reason.message)||String(e.reason),true));

window.feedReload=async()=>{feed=[];const list=await get('/api/feed').catch(()=>[]),top=list.length?list[list.length-1].id:0;
 feed=[...list,...feed.filter(x=>x.id>top)];$('#b-feed').textContent=feed.length;if(page==='feed')drawFeed(true)};

const sameSetting=(a,b)=>['s','n','t','w','we'].every(k=>a.dataset[k]===b.dataset[k]);
document.addEventListener('change',e=>{const x=e.target;if(x.matches(SETTING))for(const y of document.querySelectorAll(SETTING))if(x!==y&&sameSetting(x,y))setValue(y,valueOf(x))},true);
let saving=Promise.resolve();
saveSettings=()=>{const all=[...document.querySelectorAll(SETTING)].map(x=>[x,valueOf(x)]);return saving=saving.then(()=>storeSettings(all))};
async function storeSettings(all){const o={},sent=[];let empty=false;
 for(const [x,v] of all){const d=x.dataset;if(v===x._was)continue;
  if((d.n||d.w)&&v===''){if(!x.value)x.value=x._was;empty=true;continue}
  sent.push([x,v]);
  if(d.s)o[d.s]=v;else if(d.n)o[d.n]=+v;else if(d.t)o[d.t]=v.trim();else if(d.w)(o.mem_weights??={})[d.w]=+v;
  else o.world_events_off=all.filter(([y,on])=>y.dataset.we&&!on).map(([y])=>y.dataset.we)}
 try{
  if(sent.length)await post('/api/settings',o);
  const stored=Object.values(o).some(v=>typeof v==='number'&&v%1)?await get('/api/settings'):{};
  for(const [x,v] of sent){const now=x.dataset.n in stored?String(stored[x.dataset.n]):v;
   if(valueOf(x)===v)setValue(x,now);
   x._was=now}
  toast(empty?NEEDS_NUMBER:'Saved',empty)}catch(e){toast(e.message,true)}}

plugSave=async id=>{const o={},sent=[];let empty=false;
 for(const x of document.querySelectorAll('[data-pg]')){let v=valueOf(x);
  if(x.dataset.pgn){if(v===''){x.value=x._was;empty=true;continue}
   v=Math.max(x.min===''?-Infinity:+x.min,Math.min(x.max===''?Infinity:+x.max,+v));x.value=v}
  o[x.dataset.pg]=v;sent.push([x,valueOf(x)])}
 try{await post('/api/fw/plugins/'+id,{settings:o});for(const [x,v] of sent)x._was=v;toast(empty?NEEDS_NUMBER:'Saved',empty)}catch(e){toast(e.message,true)}};

let savingBio=false;
savePlayerBio=async()=>{if(savingBio)return;savingBio=true;const bio={},{of}=$('[data-pb]').dataset,name=$('#pl-name'),box=$('#pl-items'),typed=box.value,names=s=>s.split(',').map(x=>x.trim()).filter(Boolean);document.querySelectorAll('[data-pb]').forEach(x=>bio[x.dataset.pb]=x.value);
 try{const now=await get('/api/player/bio');await post('/api/player/bio',{bio,of,name:name.value===name._was?undefined:name.value,items:mergeList(names(box._was),names(typed),names((now.items||[]).join()))});
  box._was=typed;sessionStorage.removeItem('vn-pedit');toast('Saved');render()}catch(e){toast(e.message,true)}finally{savingBio=false}};

function mergeList(loaded,edited,current){const left=new Map();const count=(list,by)=>list.forEach(x=>left.set(x,(left.get(x)||0)+by));
 count(edited,1);count(current,1);count(loaded,-1);
 return [...edited,...current].filter(x=>{const n=left.get(x);left.set(x,n-1);return n>0})}
let memorySaves=Promise.resolve();
saveMem=async key=>{const fields=[['memories',$('#ch-mem'),'\n','\n'],['items',$('#ch-items'),',',', ']];
 const run=memorySaves.then(()=>storeMemories(key,fields));memorySaves=run.catch(()=>{});return run};
async function storeMemories(key,fields){const body={key},boxes=fields.map(b=>[...b,b[1].value]);
 const now=await get('/api/character?key='+encodeURIComponent(key));
 for(const [k,x,sep,,v] of boxes){const split=s=>s.split(sep).map(t=>t.trim()).filter(Boolean);body[k]=mergeList(split(x._was),split(v),split((now[k]||[]).join(sep)))}
 await post('/api/character/memories',body);
 for(const [k,x,,glue,v] of boxes){if(x.value===v)x.value=x._was=body[k].join(glue);else x._was=v}
 toast('Saved')}

const baseRoles=rolesFromPage,basePost=post;
let asked={};
post=async(url,body,ms)=>{const names=url==='/api/roles'?[...document.querySelectorAll('tr[data-role] .mn')].map(x=>[x,x.value]):[];
 const r=await basePost(url,body,ms);if(url==='/api/fw/whisper/install')asked=body;
 for(const [x,v] of names)x.defaultValue=v;return r};
rolesFromPage=()=>{for(const tr of document.querySelectorAll('tr[data-role]')){const names=[...tr.querySelectorAll('.mn')],stored=names.find(x=>x.defaultValue);
  if(stored&&!names.some(x=>x.value.trim())){stored.value=stored.defaultValue;throw new Error(NEEDS_MODEL)}}
 return baseRoles()};
document.addEventListener('click',e=>{const b=e.target.closest('tr[data-role] .mrow button');if(!b)return;
 const name=b.parentElement.querySelector('.mn');if(!name.value.trim())return;
 if([...b.closest('tr').querySelectorAll('.mn')].some(x=>x!==name&&x.value.trim())){setTimeout(saveRolesQuiet,0);return}
 e.stopPropagation();toast(NEEDS_MODEL,true)},true);

const baseAiShow=aiShow,baseAiSet=aiSet;
aiShow=on=>{$('#aion').checked=!!on;baseAiShow(on)};
aiSet=async on=>{await baseAiSet(on);await status();aiShow(state.ai_on)};

const baseVoiceList=vwList,voiceBoxes=()=>[...document.querySelectorAll('.vw-cb')],shown=c=>c.closest('tr').style.display!=='none';
let listed={};
vwList=()=>{const q=VW.q;
 if(!listed.box||listed.box!==$('#modal.show .mbox')||listed.list!==VW.list||listed.filter!==VW.filter){
  VW.q='';baseVoiceList();VW.q=q;listed={box:$('#modal .mbox'),list:VW.list,filter:VW.filter};
  listed.box.querySelector('input[placeholder]').value=q}
 const ids=new Set(vwRows().map(v=>v.id));voiceBoxes().forEach(c=>{c.closest('tr').style.display=ids.has(c.value)?'':'none'});
 $('#vw-none')?.remove();if(!ids.size)listed.box.querySelector('table')?.insertAdjacentHTML('afterend','<p class="muted" id="vw-none">No voices match.</p>')};
const baseVoiceDelete=vwDelete;
vwDelete=b=>{const unseen=voiceBoxes().filter(c=>c.checked&&!shown(c));unseen.forEach(c=>c.checked=false);
 const done=baseVoiceDelete(b);unseen.forEach(c=>c.checked=true);return done};
vwTick=on=>{voiceBoxes().forEach(c=>{if(!on||shown(c))c.checked=on});vwCount()};
vwShift=(e,el)=>{const all=voiceBoxes().filter(shown),i=all.indexOf(el),j=all.indexOf(VW.last);
 if(e.shiftKey&&j>=0)for(let k=Math.min(i,j);k<=Math.max(i,j);k++)all[k].checked=el.checked;
 VW.last=el;vwCount()};

window.whisperPick=(w,stored,model,gpu)=>{const marked=w.models.find(m=>m.label.includes(' - recommended')),nvidia=marked.label.includes('NVIDIA');
 if(!w.exe){model??=asked.model;gpu??=asked.gpu}
 model??=w.exe||stored&&stored!=='ggml-base.en.bin'?w.selected_model:marked.file;
 return {nvidia,gpu:gpu??(w.exe?w.gpu:nvidia),options:w.models.map(m=>`<option value="${m.file}" ${m.file===model?'selected':''}>${esc(m.label)} (${m.size_mb} MB)</option>`).join('')+(w.models.some(m=>m.file===model)?'':`<option selected>${esc(model)}</option>`)}};
window.wzWhisper=async stored=>{const w=await get('/api/fw/whisper'),pick=whisperPick(w,stored,WZ.whModel,WZ.whGPU);
 return `<div><span id="wz-wl">Local Whisper</span><div class="sdesc">Downloads once: the model (its size is in the list) and whisper.cpp, about 9 MB, or about 735 MB for the NVIDIA GPU build.</div></div>
  <div style="min-width:0"><select id="wz-wm" style="width:100%" aria-labelledby="wz-wl" onchange="WZ.whModel=this.value">${pick.options}</select>
  ${pick.nvidia||w.gpu?`<label class="switch"><input type="checkbox" id="wz-wg" ${pick.gpu?'checked':''} onchange="WZ.whGPU=this.checked"> NVIDIA GPU build (CUDA)</label>`:''}
  <button onclick="wzWhisperInstall()">Install local Whisper</button></div>`};
window.wzWhisperInstall=async()=>{await post('/api/fw/whisper/install',{model:$('#wz-wm').value,gpu:!!$('#wz-wg')?.checked});toast('Installing Whisper… (progress on the Whisper page)')};
})();
