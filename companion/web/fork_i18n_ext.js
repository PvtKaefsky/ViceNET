'use strict';
const FORK_CHROME='.autotabs>a,h1,h2,h3,h4,h5,h6,th,button,label,summary,legend,.lead,.k,.note';
const FORK_IDENT=/^(?=.*[A-Za-z])(?=.*[_\d])[\w.:/-]+$/;
const FORK_NUM=/\d+(?:[.,:\u00A0\u202F]\d+)*/g;
const FORK_CYR=/\p{Script=Cyrillic}/u;
const FORK_PARTS=/(\s*·\s*|\s+(?=\d+\s\p{Script=Cyrillic}))/u;
const FORK_SEND_SCENES=true;
const FORK_CARD='div[style="max-width:760px"]>h3+.kv.small:has(>:nth-child(18))>div';
const FORK_SPLIT='.npcrow .l2,.ts,.mmeta,'+FORK_CARD+':nth-child(2)';
const FORK_COUNT=/^\d+ memories$/;
const FORK_SPEECH=/^(vanilla_line|npc_shout|dialogue)/;
const FORK_LOOK_ALL='#phm-from option[value="npc"],#emp-box td,#modal td,#modal h2[style*="border-left"],#modal .kv.small>div:not(.muted),:is(#pk-a,#pv-npc,#te-o,#tr-who,#kn-npc,#ac-npc) option[value]:not([value=""],[value="player"])';
const FORK_LOOK={
 '#overview':'[onclick^="openNPC("] b,.fork-say'+(FORK_SEND_SCENES?'':',.shot .cap,.two td:nth-child(2)'),
 '#npcs':'.npcrow .l1,.npcrow .ph',
 '#npc':'h1,.mitem,a[href^="#npc/"],h3+table.mini td:nth-child(3),.two>div>h3:first-child+.kv.small>div:not(.muted)',
 '#actions':'td>.chip',
 '#memory':'h2:has(+.row #ms-q)',
 '#packages':'td>a,td:nth-child(5)',
 '#phone':'td,.fi,.plist a,h2:has(button)',
 '#emotes':'td',
 '#voices':'tr[class^="selrow-"] td,label.chip',
 '#spawn':'a[href^="#npc/"]',
 '#plugins':'#main:has([onclick^="plugRun(\'hearts\'"]) td,#in-now .row>b,.in-pane[data-tab="errands"] td:nth-child(odd),.in-pane[data-tab="log"] td'};
const FORK_WHOLE='#modal,#emp-box,#sever-dialog,#in-now,.in-pane[data-tab="log"]';
const FORK_WHOLE_ON={'#world':'#main','#quests':'#main','#spawn':'#main','#bus':'#main','#calls':'#main','#memory':'#main','#prompts':'#main','#feed':'#main','#npc':'div[style="max-width:820px"],div[style="max-width:900px"]'};
const FORK_VALUES='#modal option:not(#wr-r>[value="friendly"]),[id$="-org"] option,#own-box .muted.small,#own-box td:nth-child(2),#wprop-list .muted.small,#wpe-list td:nth-child(4),#main[data-at^="#npc/"] div[style="max-width:900px"] :is(td,th),#main[data-at^="#snapshots"] th,#spx-pv>p,#spx-task option,#sx-t option,#sx-terms option';
const FORK_STAGES='tr:has(>td>b.noi18n)>:is(td:nth-child(3),td:nth-child(4)),td[colspan="7"] .kv>div:nth-child(6)';
const FORK_OPEN={'#log':'.card .muted,.card a','#bus':'.card,.row,p,.kv>div,td[colspan]','#calls':'.card,.row','#memory':'.card,.row,p,td[colspan]','#prompts':'.card,.row,p,.pg,#spx','#conversations':'td[colspan]','#feed':'.row,.fi>.job,.fi>b,.fi>a>b'};
const FORK_NAME='\u0000name:',FORK_PAGE='\u0000page:',FORK_HOLE=/(\{\d\}|#)/,FORK_KEEP='{0}';
const FORK_PROSE=/\s(?!(?:of|the|and|de|del|la|las|los|da|di|du|van|von|der|y) )\p{Ll}|^(?!the )\p{Ll}\S*\s/u;
const FORK_SAID='.fi,[data-dt],.mitem:not(#spx-pv>.mitem,div[style="max-width:900px"] .mitem),.fork-say,.plist a>.muted:last-child,.dead>td:last-child';
const FORK_STORED='#own-box td:is(:nth-child(3),:nth-child(8)),#own-box td:first-child>b,#wprop-list td:first-child>b,#wpe-list td:first-child>b,.prem-emp option[value]:not([value=""]),#modal td:first-child:has(+td>.prem-emp),datalist:not(#wdl-places) option:not([value="player"])';
const FORK_GIVEN=/^(Floor|Room) \d+$/,FORK_NOT_NAME=/^(?:someone nobody seems to know|the player)$| · [\d.,\u00A0\u202F]+ ft$/;
const FORK_NAMED_JOB=/(?:^|[\s(])at\s/;
const FORK_DATA=new Map(),FORK_TRIES=new Map(),FORK_STEPS=new Map();
const forkBaseText=i18nText,forkBaseQ=i18nQ,forkBaseFlush=i18nFlush,forkBaseGet=get;

function forkRoute(){return ($('#main')?.dataset.at||curHash()).split('/')[0]||'#overview'}

function forkDict(k){const nums=k.match(FORK_NUM)||[];const v=I18N.dict[nums.length?k.replace(FORK_NUM,'#'):k];
 if(v===undefined)return undefined;let i=0;return nums.length?v.replace(/#/g,()=>nums[i++]??'#'):v}

const forkFills=new Map();
function forkFillsFor(prefix){let f=forkFills.get(prefix);if(f?.dict===I18N.dict)return f.list;
 const list=Object.keys(I18N.dict).filter(k=>/\{[01]\}/.test(k)&&(prefix?k.startsWith(prefix):!k.startsWith('\u0000'))).sort((a,b)=>b.length-a.length).map(key=>{
  const parts=key.slice(prefix.length).split(FORK_HOLE),words=parts.filter((_,i)=>i%2===0);
  return {key,holes:parts.filter((_,i)=>i%2),word:words.reduce((a,b)=>b.length>a.length?b:a),loose:words.join('').replace(/\P{L}/gu,'').length<6,
   re:new RegExp('^'+parts.map((p,i)=>i%2?(p==='#'?'('+FORK_NUM.source+')':'(.+?)'):p.replace(/[\\^$.*+?()[\]{}|]/g,'\\$&')).join('')+'$','s')}});
 forkFills.set(prefix,{dict:I18N.dict,list});return list}
function forkFill(s,prefix,inner){for(const f of forkFillsFor(prefix)){const m=s.includes(f.word)&&s.match(f.re);if(!m||prefix&&f.loose&&m.slice(1).some((p,i)=>f.holes[i]!==FORK_KEEP&&FORK_PROSE.test(p)&&inner(p)===p))continue;
  const nums=m.slice(1).filter((_,i)=>f.holes[i]==='#');
  return I18N.dict[f.key].replace(/\{\d\}|#/g,h=>{if(h==='#')return nums.shift();const p=m[f.holes.indexOf(h)+1];return h===FORK_KEEP?p:I18N.dict[FORK_NAME+p]||inner(p)})}}
function forkPage(k){return forkDict(k)??(I18N.lang==='ru'?forkFill(k,FORK_PAGE,forkWords):undefined)}
function forkWords(p){const v=forkPage(p);if(v!==undefined)return v;const parts=p.split(/(\s*[(),;·]\s*)/),out=parts.map((w,i)=>i%2?w:I18N.dict[FORK_NAME+w]||(forkPage(w)??w));
 return out.some((w,i)=>w===parts[i]&&FORK_PROSE.test(w))?p:out.join('')}

i18nLook=k=>{const v=forkDict(k);if(v===undefined)i18nQ(k.replace(FORK_NUM,'#'));return v};
i18nQ=k=>{if(!forkIsRussian(k))forkBaseQ(k)};
i18nFlush=()=>{I18N.queue.forEach(k=>{if(I18N.dict[k]!==undefined)I18N.queue.delete(k)});return forkBaseFlush()};
function forkIsRussian(k){return I18N.lang==='ru'&&FORK_CYR.test(k)}
get=async u=>{if(u!=='/api/v1/quests')return forkBaseGet(u);const list=await forkBaseGet(u+'?russian=1');
 FORK_STEPS.clear();for(const q of list)for(const [k,v] of Object.entries(q.inRussian||{}))FORK_STEPS.set(k,v);return list};
function forkStage(el){return I18N.lang==='ru'&&forkRoute()==='#quests'&&!!el.closest(FORK_STAGES)}
function forkWhole(el){const on=FORK_WHOLE_ON[forkRoute()];return I18N.lang==='ru'&&!!el.closest(on?FORK_WHOLE+','+on:FORK_WHOLE)}
function forkLookOnly(el){if(!el)return false;if(forkWhole(el))return true;const list=FORK_LOOK_ALL+(I18N.lang==='ru'?',#toast,'+FORK_CARD+':is(:nth-child(14),:nth-child(16))':'')+(FORK_LOOK[forkRoute()]?','+FORK_LOOK[forkRoute()]:'');
 if(!el.closest(list))return false;return !el.closest(el.closest('#emp-box')?'button':'button,.pill,.ts,.mmeta')}
function forkMark(root){if(forkRoute()==='#overview')root.querySelectorAll('.two td:last-child>.pill').forEach(p=>{if(FORK_SPEECH.test(p.textContent))p.parentElement.previousElementSibling?.classList.add('fork-say')})}
function forkPart(p,look){if(!/\p{L}/u.test(p)||I18N.out.has(p)||FORK_IDENT.test(p)||I18N_RAWTXT.test(p))return p;
 const v=look==='words'?forkWords(p):(look&&!FORK_COUNT.test(p))||p.startsWith('to ')||FORK_NAMED_JOB.test(p)?forkDict(p):i18nLook(p);if(v===undefined||v===p)return p;I18N.out.add(v);return v}
function forkSplit(t,k,look){const s=k.split(FORK_PARTS).map((p,i)=>i%2?p:forkPart(p,look)).join('');if(s!==k)t.nodeValue=t.nodeValue.replace(k,()=>s)}

function forkHardSkip(el){return !el||!el.closest||!!el.closest('script,style,textarea,code,pre,input,.noi18n,[contenteditable],#sv-model,.mtx,.bio-t,.fork-mem')||(I18N.lang!=='ru'&&!!el.closest('#sp-model'))||
 (forkRoute()==='#apidoc'&&!!el.closest('#main .md'))}
function forkRaw(el){return !!el.closest('#main')&&I18N_RAW.includes(forkRoute())&&!el.closest(FORK_CHROME)&&!(I18N.lang==='ru'&&FORK_OPEN[forkRoute()]&&el.closest(FORK_OPEN[forkRoute()]))}
i18nSkip=el=>forkHardSkip(el)||forkRaw(el);

const FORK_BUTTON='\u0000button:',FORK_VALUE='\u0000value:';
function forkValue(p){return I18N.dict[FORK_VALUE+p]??(FORK_IDENT.test(p)&&I18N.dict[p]||p)}
function forkName(t){const k=(t.nodeValue||'').trim(),v=k&&I18N.dict[FORK_NAME+k];if(!v||v===k||forkHardSkip(t.parentElement))return false;
 const s=t.parentElement.closest('.card.detail h2')?v+' ('+k+')':v;I18N.out.add(s);t.nodeValue=t.nodeValue.replace(k,()=>s);return true}

i18nText=function(t){const o=t.parentElement;if(o&&o.tagName==='OPTION'&&!o.hasAttribute('value'))o.setAttribute('value',o.value);if(forkName(t))return;
 const stored=I18N.lang==='ru'&&o?.matches(FORK_STORED);if(I18N.lang==='ru'&&o?.matches(FORK_VALUES)){const s=t.nodeValue.split(/(\s*[(),;·]\s*)/).map(p=>stored&&p!=='organization'?p:forkValue(p)).join('');if(s!==t.nodeValue)t.nodeValue=s}
 const raw=t.nodeValue,k=raw.trim();if(FORK_IDENT.test(k)||stored&&!FORK_GIVEN.test(k)&&!FORK_NOT_NAME.test(k))return;
 if(!/\p{L}/u.test(k)||I18N.out.has(k)||i18nSkip(o))return;
 const stage=forkStage(o),b=stage?FORK_STEPS.get(k):o.closest('button')&&I18N.dict[FORK_BUTTON+k];if(b){I18N.out.add(b);t.nodeValue=raw.replace(k,()=>b);return}
 const said=!o.matches('.fi>b,.fi>a>b')&&o.closest(FORK_SAID),v=stage||said||I18N_RAWTXT.test(k)?forkDict(k):forkPage(k);if(v!==undefined){if(v!==k){I18N.out.add(v);t.nodeValue=raw.replace(k,()=>v)}return}
 if(stage)return forkBaseText(t);const look=forkLookOnly(o);if(look||o.closest(FORK_SPLIT)){forkSplit(t,k,look&&!said&&I18N.lang==='ru'?'words':look);return}
 forkBaseText(t)};

i18nAttr=function(el){if(forkHardSkip(el.parentElement||el)&&!el.matches('input,textarea'))return;
 const raw=forkRaw(el);
 for(const a of ['placeholder','title','data-tip']){const k=(el.getAttribute(a)||'').trim();if(!/\p{L}/u.test(k)||I18N.out.has(k)||FORK_IDENT.test(k))continue;
  const v=raw?forkDict(k):forkPage(k)??(k.length>600||forkLookOnly(el)?undefined:i18nLook(k));if(v!==undefined&&v!==k){I18N.out.add(v);el.setAttribute(a,v)}}};

function forkDataNodes(root){const out=[];const add=t=>{const k=(t.nodeValue||'').trim();if(k&&!t.parentElement.matches('.mtx>b')&&/\p{L}/u.test(k)&&!I18N.out.has(k)&&!forkIsRussian(k))out.push(t)};
 root.querySelectorAll('.mtx:not(div[style="max-width:900px"] .mtx),.bio-t').forEach(e=>{const w=document.createTreeWalker(e,NodeFilter.SHOW_TEXT);let n;while((n=w.nextNode()))add(n)});
 root.querySelectorAll('button[onclick*="/api/fw/memory/delete"]').forEach(b=>{const c=b.closest('tr')?.cells[1];if(!c)return;c.classList.add('fork-mem');if(c.firstChild&&c.firstChild.nodeType===3)add(c.firstChild)});
 return out}
function forkSwap(t,k,v){if(v&&v!==k&&t.nodeValue.trim()===k){I18N.out.add(v);t.nodeValue=t.nodeValue.replace(k,()=>v)}}
async function forkData(root){const nodes=forkDataNodes(root).filter(t=>{const k=t.nodeValue.trim(),v=I18N.dict[k];forkSwap(t,k,v);return v===undefined});if(!nodes.length)return;
 const need=[...new Set(nodes.map(t=>t.nodeValue.trim()).filter(k=>!FORK_DATA.has(k)))].slice(0,120);
 if(need.length){const d=post('/api/i18n/translate',{strings:need},180000).then(r=>Object.assign(I18N.dict,r?.dict),()=>I18N.dict);
  need.forEach(k=>{FORK_TRIES.set(k,(FORK_TRIES.get(k)||0)+1);FORK_DATA.set(k,d.then(x=>{if(!x[k]&&FORK_TRIES.get(k)<3)FORK_DATA.delete(k);return x[k]||k}))})}
 for(const t of nodes){const k=t.nodeValue.trim();forkSwap(t,k,await FORK_DATA.get(k))}}

function forkLived(root){if(I18N.lang!=='ru')return;root.querySelectorAll('div[style="max-width:900px"] .mtx>:is(b,i)').forEach(e=>{const t=e.firstChild;if(t?.nodeType!==3)return;const k=t.nodeValue.trim();forkSwap(t,k,k.split(' · ').map(p=>forkPage(p)??p).join(' · '))});
 root.querySelectorAll(`tr[onclick^="bvDetail('plans"]`).forEach(r=>{const v=window.BVDATA?.plans?.[r.getAttribute('onclick').split(',')[1]],t=r.querySelector('td>b')?.firstChild;if(!v||t?.nodeType!==3)return;const g=v.Group||'Visitors';forkSwap(t,`${g} at ${v.Place}`,`${forkDict(g)??g} в ${v.Place}`)})}

const forkBaseWalk=i18nWalk;
i18nWalk=function(root){if(root?.nodeType===1)forkMark(root);forkBaseWalk(root);if(I18N.lang==='en'||!root||root.nodeType!==1)return;
 root.querySelectorAll('optgroup[label]').forEach(g=>{const v=forkPage(g.label);if(v)g.label=v});
 const title=document.title,shown=forkDict(title)??title.replace(/(?<= · )[^·]+(?= · )/,p=>forkDict(p)??p);if(shown!==title)document.title=shown;
 forkLived(root);forkData(root).catch(()=>{})};

const forkPremDraw=premDraw,forkPremSave=premSave;
function forkLabels(shown){if(I18N.lang==='ru')document.querySelectorAll('#modal .prem-lab').forEach(x=>{const own=x.defaultValue,v=FORK_GIVEN.test(own)&&forkDict(own);if(v&&x.value===(shown?own:v))x.value=shown?v:own})}
premDraw=()=>{forkPremDraw();forkLabels(true)};
premSave=()=>{forkLabels(false);const saved=forkPremSave();forkLabels(true);return saved};

function forkDialogText(m){return I18N.lang==='en'||typeof m!=='string'?m:(forkPage(m.trim())??m)}
const forkConfirm=window.confirm.bind(window),forkPrompt=window.prompt.bind(window);
window.confirm=m=>forkConfirm(forkDialogText(m));
window.prompt=(m,d)=>forkPrompt(forkDialogText(m),d);

for(const f of ['toLocaleString','toLocaleDateString','toLocaleTimeString']){const base=Date.prototype[f];
 Date.prototype[f]=function(locale,options){return base.call(this,I18N.lang==='ru'?'ru':locale,options)}}
