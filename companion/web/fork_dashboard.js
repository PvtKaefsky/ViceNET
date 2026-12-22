'use strict';
(()=>{
const NEEDS_NUMBER='This field needs a number. The stored value stays.';
const NEEDS_MODEL='This role needs a model. The stored one stays.';
const FIELD='input:not([type=file]),textarea,select',SETTING='[data-s],[data-n],[data-t],[data-w],[data-we]';
const main=$('#main');

const valueOf=x=>x.type==='checkbox'||x.type==='radio'?x.checked:x.value;
const setValue=(x,v)=>{if(typeof v==='boolean')x.checked=v;else x.value=v};
const quoteNames=h=>String(h??'').replace(/ on\w+="[^"]*"/g,a=>a.replace(/&#92;/g,'&#92;&#92;').replace(/&#39;/g,'\\&#39;').replace(/\r/g,'\\r').replace(/\n/g,'\\n'));
const inner=Object.getOwnPropertyDescriptor(Element.prototype,'innerHTML'),insert=Element.prototype.insertAdjacentHTML;
Object.defineProperty(Element.prototype,'innerHTML',{...inner,set(h){
 inner.set.call(this,quoteNames(h));
 if(this===main)for(const x of this.querySelectorAll(FIELD))x._was=valueOf(x)}});
Element.prototype.insertAdjacentHTML=function(where,h){insert.call(this,where,quoteNames(h))};

window.addEventListener('unhandledrejection',e=>toast((e.reason&&e.reason.message)||String(e.reason),true));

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

savePlayerBio=async()=>{const bio={},name=$('#pl-name');document.querySelectorAll('[data-pb]').forEach(x=>bio[x.dataset.pb]=x.value);
 try{await post('/api/player/bio',{bio,name:name.value===name._was?undefined:name.value,items:$('#pl-items').value.split(',').map(x=>x.trim()).filter(Boolean)});
  sessionStorage.removeItem('vn-pedit');toast('Saved');render()}catch(e){toast(e.message,true)}};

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
post=async(url,body,ms)=>{const names=url==='/api/roles'?[...document.querySelectorAll('tr[data-role] .mn')].map(x=>[x,x.value]):[];
 const r=await basePost(url,body,ms);for(const [x,v] of names)x.defaultValue=v;return r};
rolesFromPage=()=>{for(const tr of document.querySelectorAll('tr[data-role]')){const names=[...tr.querySelectorAll('.mn')],stored=names.find(x=>x.defaultValue);
  if(stored&&!names.some(x=>x.value.trim())){stored.value=stored.defaultValue;throw new Error(NEEDS_MODEL)}}
 return baseRoles()};
document.addEventListener('click',e=>{const b=e.target.closest('tr[data-role] .mrow button');if(!b)return;
 const name=b.parentElement.querySelector('.mn');if(!name.value.trim())return;
 if([...b.closest('tr').querySelectorAll('.mn')].some(x=>x!==name&&x.value.trim())){setTimeout(saveRolesQuiet,0);return}
 e.stopPropagation();toast(NEEDS_MODEL,true)},true);
})();
