'use strict';
const FORK_CHROME='h1,h2,h3,h4,h5,h6,th,button,label,summary,legend,.lead,.k,.note';
const FORK_IDENT=/^(?=.*[A-Za-z])(?=.*[_\d])[\w.:/-]+$/;
const FORK_DATA=new Map(),FORK_TRIES=new Map();
const forkBaseText=i18nText;

function forkRoute(){return location.hash.split('/')[0]||'#overview'}

function forkDict(k){const nums=k.match(I18N_NUM)||[];const v=I18N.dict[nums.length?k.replace(I18N_NUM,'#'):k];
 if(v===undefined)return undefined;let i=0;return nums.length?v.replace(/#/g,()=>nums[i++]??'#'):v}

function forkHardSkip(el){return !el||!el.closest||!!el.closest('script,style,textarea,code,pre,input,.noi18n,[contenteditable],#sp-model,#sv-model,.mtx,.bio-t,.fork-mem')||
 (forkRoute()==='#apidoc'&&!!el.closest('#main .md'))}
i18nSkip=function(el){if(forkHardSkip(el))return true;return !!el.closest('#main')&&I18N_RAW.includes(forkRoute())&&!el.closest(FORK_CHROME)};

const FORK_NAME='\u0000name:';
function forkName(t){const k=(t.nodeValue||'').trim(),v=k&&I18N.dict[FORK_NAME+k];if(!v||v===k||forkHardSkip(t.parentElement))return false;
 const s=t.parentElement.closest('.card.detail h2')?v+' ('+k+')':v;I18N.out.add(s);t.nodeValue=t.nodeValue.replace(k,()=>s);return true}

i18nText=function(t){const o=t.parentElement;if(o&&o.tagName==='OPTION'&&!o.hasAttribute('value'))o.setAttribute('value',o.value);if(forkName(t))return;
 const raw=t.nodeValue,k=raw.trim();if(FORK_IDENT.test(k))return;
 if(k.length<=600){forkBaseText(t);return}
 if(I18N.out.has(k)||i18nSkip(o))return;const v=forkDict(k);if(v!==undefined&&v!==k){I18N.out.add(v);t.nodeValue=raw.replace(k,()=>v)}};

i18nAttr=function(el){if(forkHardSkip(el.parentElement||el)&&!el.matches('input,textarea'))return;
 if(el.closest('#main')&&I18N_RAW.includes(forkRoute())&&!el.closest(FORK_CHROME))return;
 for(const a of ['placeholder','title','data-tip']){const k=(el.getAttribute(a)||'').trim();if(!k||k.length>600||!/\p{L}/u.test(k)||I18N.out.has(k)||FORK_IDENT.test(k))continue;
  const v=i18nLook(k);if(v!==undefined&&v!==k){I18N.out.add(v);el.setAttribute(a,v)}}};

function forkDataNodes(root){const out=[];const add=t=>{const k=(t.nodeValue||'').trim();if(k&&/\p{L}/u.test(k)&&!I18N.out.has(k))out.push(t)};
 root.querySelectorAll('.mtx,.bio-t').forEach(e=>{const w=document.createTreeWalker(e,NodeFilter.SHOW_TEXT);let n;while((n=w.nextNode()))add(n)});
 root.querySelectorAll('button[onclick*="/api/fw/memory/delete"]').forEach(b=>{const c=b.closest('tr')?.cells[1];if(!c)return;c.classList.add('fork-mem');if(c.firstChild&&c.firstChild.nodeType===3)add(c.firstChild)});
 return out}
async function forkData(root){const nodes=forkDataNodes(root);if(!nodes.length)return;
 const need=[...new Set(nodes.map(t=>t.nodeValue.trim()).filter(k=>!FORK_DATA.has(k)))].slice(0,120);
 if(need.length){const d=post('/api/i18n/translate',{strings:need},180000).then(r=>(r&&r.dict)||{},()=>({}));
  need.forEach(k=>{FORK_TRIES.set(k,(FORK_TRIES.get(k)||0)+1);FORK_DATA.set(k,d.then(x=>{if(!x[k]&&FORK_TRIES.get(k)<3)FORK_DATA.delete(k);return x[k]||k}))})}
 for(const t of nodes){const k=t.nodeValue.trim(),v=await FORK_DATA.get(k);if(v&&v!==k&&t.nodeValue.trim()===k){I18N.out.add(v);t.nodeValue=t.nodeValue.replace(k,()=>v)}}}

const forkBaseWalk=i18nWalk;
i18nWalk=function(root){forkBaseWalk(root);if(I18N.lang==='en'||!root||root.nodeType!==1)return;
 if(root===document.body){const v=forkDict(document.title);if(v)document.title=v}
 forkData(root).catch(()=>{})};

function forkDialogText(m){return I18N.lang==='en'||typeof m!=='string'?m:(forkDict(m.trim())??m)}
const forkConfirm=window.confirm.bind(window),forkPrompt=window.prompt.bind(window);
window.confirm=m=>forkConfirm(forkDialogText(m));
window.prompt=(m,d)=>forkPrompt(forkDialogText(m),d);
