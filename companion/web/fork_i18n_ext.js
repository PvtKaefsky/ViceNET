'use strict';
const FORK_CHROME='h1,h2,h3,h4,h5,h6,th,button,label,summary,legend,.lead,.k,.note';
const FORK_IDENT=/^(?=.*[A-Za-z])(?=.*[_\d])[\w.:/-]+$/;
const FORK_NUM=/\d+(?:[.,:\u00A0\u202F]\d+)*/g;
const FORK_CYR=/\p{Script=Cyrillic}/u;
const FORK_PARTS=/(\s*·\s*|\s+(?=\d+\s\p{Script=Cyrillic}))/u;
const FORK_SEND_SCENES=true;
const FORK_SPLIT='.npcrow .l2,.ts,.mmeta';
const FORK_COUNT=/^\d+ memories$/;
const FORK_SPEECH=/^(vanilla_line|npc_shout|dialogue)/;
const FORK_LOOK_ALL='#emp-box td,#modal td,#modal h2[style*="border-left"],#modal .kv.small>div:not(.muted),:is(#pk-a,#pv-npc,#te-o,#tr-who,#kn-npc,#ac-npc) option[value]:not([value=""],[value="player"])';
const FORK_LOOK={
 '#overview':'[onclick^="openNPC("] b,.fork-say'+(FORK_SEND_SCENES?'':',.shot .cap,.two td:nth-child(2)'),
 '#npcs':'.npcrow .l1,.npcrow .ph',
 '#npc':'h1,.mitem,a[href^="#npc/"],.two>div>h3:first-child+.kv.small>div:not(.muted)',
 '#actions':'td>.chip',
 '#memory':'h2:has(+.row #ms-q)',
 '#packages':'td>a,td:nth-child(5)',
 '#phone':'td,.fi,.plist a,h2:has(button)',
 '#emotes':'td',
 '#voices':'tr[class^="selrow-"] td,label.chip',
 '#plugins':'#in-now .row>b,.in-pane[data-tab="errands"] td:nth-child(odd),.in-pane[data-tab="log"] td',
 '#spawn':'a[href^="#npc/"]'};
const FORK_DATA=new Map(),FORK_TRIES=new Map();
const forkBaseText=i18nText,forkBaseQ=i18nQ,forkBaseFlush=i18nFlush;

function forkRoute(){return location.hash.split('/')[0]||'#overview'}

function forkDict(k){const nums=k.match(FORK_NUM)||[];const v=I18N.dict[nums.length?k.replace(FORK_NUM,'#'):k];
 if(v===undefined)return undefined;let i=0;return nums.length?v.replace(/#/g,()=>nums[i++]??'#'):v}

i18nLook=k=>{const v=forkDict(k);if(v===undefined)i18nQ(k.replace(FORK_NUM,'#'));return v};
i18nQ=k=>{if(!forkIsRussian(k))forkBaseQ(k)};
i18nFlush=()=>{I18N.queue.forEach(k=>{if(I18N.dict[k]!==undefined)I18N.queue.delete(k)});return forkBaseFlush()};
function forkIsRussian(k){return I18N.lang==='ru'&&FORK_CYR.test(k)}
function forkLookOnly(el){if(!el)return false;const list=FORK_LOOK_ALL+(I18N.lang==='ru'?',#toast':'')+(FORK_LOOK[forkRoute()]?','+FORK_LOOK[forkRoute()]:'');
 if(!el.closest(list))return false;return !el.closest(el.closest('#emp-box')?'button':'button,.pill,.ts,.mmeta')}
function forkMark(root){if(forkRoute()==='#overview')root.querySelectorAll('.two td:last-child>.pill').forEach(p=>{if(FORK_SPEECH.test(p.textContent))p.parentElement.previousElementSibling?.classList.add('fork-say')})}
function forkPart(p,look){if(!/\p{L}/u.test(p)||I18N.out.has(p)||FORK_IDENT.test(p)||I18N_RAWTXT.test(p))return p;
 const v=(look&&!FORK_COUNT.test(p))||p.startsWith('to ')?forkDict(p):i18nLook(p);if(v===undefined||v===p)return p;I18N.out.add(v);return v}
function forkSplit(t,k,look){const v=forkDict(k);if(v!==undefined)I18N.out.add(v);
 const s=v??k.split(FORK_PARTS).map((p,i)=>i%2?p:forkPart(p,look)).join('');if(s!==k)t.nodeValue=t.nodeValue.replace(k,()=>s)}

function forkHardSkip(el){return !el||!el.closest||!!el.closest('script,style,textarea,code,pre,input,.noi18n,[contenteditable],#sp-model,#sv-model,.mtx,.bio-t,.fork-mem')||
 (forkRoute()==='#apidoc'&&!!el.closest('#main .md'))}
i18nSkip=function(el){if(forkHardSkip(el))return true;return !!el.closest('#main')&&I18N_RAW.includes(forkRoute())&&!el.closest(FORK_CHROME)};

const FORK_NAME='\u0000name:',FORK_BUTTON='\u0000button:';
function forkName(t){const k=(t.nodeValue||'').trim(),v=k&&I18N.dict[FORK_NAME+k];if(!v||v===k||forkHardSkip(t.parentElement))return false;
 const s=t.parentElement.closest('.card.detail h2')?v+' ('+k+')':v;I18N.out.add(s);t.nodeValue=t.nodeValue.replace(k,()=>s);return true}

i18nText=function(t){const o=t.parentElement;if(o&&o.tagName==='OPTION'&&!o.hasAttribute('value'))o.setAttribute('value',o.value);if(forkName(t))return;
 const raw=t.nodeValue,k=raw.trim();if(FORK_IDENT.test(k))return;
 if(!/\p{L}/u.test(k)||I18N.out.has(k)||i18nSkip(o))return;
 const b=o.closest('button')&&I18N.dict[FORK_BUTTON+k];if(b){I18N.out.add(b);t.nodeValue=raw.replace(k,()=>b);return}
 const look=forkLookOnly(o);if(look||o.closest(FORK_SPLIT)){forkSplit(t,k,look);return}
 if(k.length<=600){forkBaseText(t);return}
 const v=forkDict(k);if(v!==undefined&&v!==k){I18N.out.add(v);t.nodeValue=raw.replace(k,()=>v)}};

i18nAttr=function(el){if(forkHardSkip(el.parentElement||el)&&!el.matches('input,textarea'))return;
 if(el.closest('#main')&&I18N_RAW.includes(forkRoute())&&!el.closest(FORK_CHROME))return;
 for(const a of ['placeholder','title','data-tip']){const k=(el.getAttribute(a)||'').trim();if(!k||k.length>600||!/\p{L}/u.test(k)||I18N.out.has(k)||FORK_IDENT.test(k))continue;
  const v=forkLookOnly(el)?forkDict(k):i18nLook(k);if(v!==undefined&&v!==k){I18N.out.add(v);el.setAttribute(a,v)}}};

function forkDataNodes(root){const out=[];const add=t=>{const k=(t.nodeValue||'').trim();if(k&&/\p{L}/u.test(k)&&!I18N.out.has(k)&&!forkIsRussian(k))out.push(t)};
 root.querySelectorAll('.mtx,.bio-t').forEach(e=>{const w=document.createTreeWalker(e,NodeFilter.SHOW_TEXT);let n;while((n=w.nextNode()))add(n)});
 root.querySelectorAll('button[onclick*="/api/fw/memory/delete"]').forEach(b=>{const c=b.closest('tr')?.cells[1];if(!c)return;c.classList.add('fork-mem');if(c.firstChild&&c.firstChild.nodeType===3)add(c.firstChild)});
 return out}
function forkSwap(t,k,v){if(v&&v!==k&&t.nodeValue.trim()===k){I18N.out.add(v);t.nodeValue=t.nodeValue.replace(k,()=>v)}}
async function forkData(root){const nodes=forkDataNodes(root).filter(t=>{const k=t.nodeValue.trim(),v=I18N.dict[k];forkSwap(t,k,v);return v===undefined});if(!nodes.length)return;
 const need=[...new Set(nodes.map(t=>t.nodeValue.trim()).filter(k=>!FORK_DATA.has(k)))].slice(0,120);
 if(need.length){const d=post('/api/i18n/translate',{strings:need},180000).then(r=>Object.assign(I18N.dict,r?.dict),()=>I18N.dict);
  need.forEach(k=>{FORK_TRIES.set(k,(FORK_TRIES.get(k)||0)+1);FORK_DATA.set(k,d.then(x=>{if(!x[k]&&FORK_TRIES.get(k)<3)FORK_DATA.delete(k);return x[k]||k}))})}
 for(const t of nodes){const k=t.nodeValue.trim();forkSwap(t,k,await FORK_DATA.get(k))}}

const forkBaseWalk=i18nWalk;
i18nWalk=function(root){if(root?.nodeType===1)forkMark(root);forkBaseWalk(root);if(I18N.lang==='en'||!root||root.nodeType!==1)return;
 if(root===document.body){const v=forkDict(document.title);if(v)document.title=v}
 forkData(root).catch(()=>{})};

function forkDialogText(m){return I18N.lang==='en'||typeof m!=='string'?m:(forkDict(m.trim())??m)}
const forkConfirm=window.confirm.bind(window),forkPrompt=window.prompt.bind(window);
window.confirm=m=>forkConfirm(forkDialogText(m));
window.prompt=(m,d)=>forkPrompt(forkDialogText(m),d);

for(const f of ['toLocaleString','toLocaleDateString','toLocaleTimeString']){const base=Date.prototype[f];
 Date.prototype[f]=function(locale,options){return base.call(this,I18N.lang==='ru'?'ru':locale,options)}}
