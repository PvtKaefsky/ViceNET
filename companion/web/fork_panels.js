'use strict';
(()=>{
const LOSES_EDITS='Your World Knowledge edits are not saved yet, and this drops them. Go on?';
const NEEDS_KEY='Type who the recording is for first, then choose the file again.';
const EDITED='Preview of the edited text';
const FULL='The full request, made with the saved version';

document.head.append(Object.assign(document.createElement('style'),{textContent:':lang(ru) #main{:is(select,input){max-width:100%}.kv>*{min-width:0}td{overflow-wrap:anywhere}}'}));

const timers={};
window.pollAgain=(name,f,ms)=>{clearTimeout(timers[name]);timers[name]=setTimeout(f,ms)};

const baseModal=modal,baseClose=closeModal,stopWindow=()=>[VW.timer,VW.bct,VW.t].forEach(clearTimeout);
modal=html=>{stopWindow();baseModal(html)};
closeModal=()=>{stopWindow();baseClose()};
window.vwWaiting=job=>!job.error&&job.drafts?.length>0&&localStorage.getItem('vn-vw-'+VW.p)!==job.started;
window.vwDone=(w=VW)=>localStorage.setItem('vn-vw-'+w.p,w.started);

let inUse={};
const baseSetup=pages.setup,baseLLM=wzLLM;
pages.setup=async()=>{const at=curHash(),[{roles,tts},{done}]=await Promise.all([get('/api/providers'),get('/api/setup')]),users={};
 if(curHash()!==at)return new Promise(()=>{});
 for(const r of roles)if(r.name!=='decisions')(users[r.provider]??=[]).push(r);
 const [provider,own]=Object.entries(users).sort((a,b)=>b[1].length-a[1].length)[0];
 inUse={provider,model:own[0].models?.[0]?.name};
 if(provider!=='openrouter')LLM_MODEL_HINT[provider]=inUse.model;
 WZ.llm||=provider;if(done)WZ.tts||=tts.engine;
 return baseSetup.call(pages)};
wzLLM=async()=>{const id=WZ.llm,same=id===inUse.provider&&($('#wz-model')?.value.trim()??inUse.model)===inUse.model;
 if(!same&&id!=='openrouter')return baseLLM();
 const key=$('#wz-key')?.value.trim(),url=$('#wz-url')?.value.trim(),result=$('#wz-res');result.textContent='saving…';
 try{if(key||url)await post('/api/providers/'+id,{...key&&{api_key:key},...url&&{base_url:url}});
  if(!same){const moved=(await get('/api/providers')).roles.filter(r=>r.name!=='decisions'&&r.provider!==id);
   await post('/api/roles',{roles:Object.fromEntries(moved.map(r=>[r.name,{...r.default,provider:id}]))})}
  WZ.step=2;render()}catch(e){result.textContent='';toast(e.message,true)}};

const baseQwenSave=qwenSave;
qwenSave=()=>{const data=$('#tts-data');if(data)data.dataset.j=JSON.stringify({...ttsData(),qwen3tts_language:$('#qwen-l').value});return baseQwenSave()};

let loaded='';
const baseKnowledge=pages.knowledge,baseRestore=knRestore,edited=()=>JSON.stringify(KN)!==loaded;
pages.knowledge=async()=>{const h=await baseKnowledge.call(pages);loaded=JSON.stringify(KN);return h};
knSave=async()=>{const sent=JSON.stringify(KN);try{await post('/api/fw/knowledge',KN);loaded=sent;toast('World Knowledge saved')}catch(e){toast(e.message,true)}};
loReload=async()=>{try{const r=await post('/api/fw/lore/reload',{});toast(r.records+' lore records loaded');if(!edited())render()}catch(e){toast(e.message,true)}};
knRestore=async reset=>{if(!edited()||confirm(LOSES_EDITS))await baseRestore(reset)};

const messages=(title,r)=>`<h2>${title}${r.npc?`<span class="muted"> · ${esc(r.npc)}</span>`:''}</h2>${r.note?`<p class="muted">${esc(r.note)}</p>`:''}${r.messages.map(m=>`<div class="msg"><b>${esc(m.role)}${m.cache?' <span class="pill good">[ cache ]</span>':''}</b><pre>${esc(m.content)}</pre></div>`).join('')}`;
previewPrompt=async name=>{const box=$('#pv'),npc=$('#pv-npc').value;box.innerHTML='<p class="muted">rendering…</p>';
 try{const r=await post('/api/fw/prompt/preview',{name,body:$('#pe').value,npc}),full=await post('/api/fw/prompt/preview',{name,npc}).catch(()=>null);
  box.innerHTML=messages(EDITED,r)+(full?.messages?.length>1?messages(FULL,full):'')}catch(e){box.innerHTML=`<p class="err">${esc(e.message)}</p>`}};

const baseUpload=upSample;
upSample=async(key,input)=>{if(!input.files[0])return;
 if(key)await baseUpload(key,input);else toast(NEEDS_KEY,true);
 input.value=''};

let moved={},movedOf='',moveTimer=0;
const sendTraits=()=>{clearTimeout(moveTimer);const values=moved;moved={};
 if(Object.keys(values).length)post('/api/fw/npc/'+encodeURIComponent(movedOf)+'/traits',{values}).catch(e=>toast(e.message,true))};
window.traitSave=trait=>{if(movedOf!==TRAITKEY)sendTraits();movedOf=TRAITKEY;moved[trait]=TRAITVALS[trait];clearTimeout(moveTimer);moveTimer=setTimeout(sendTraits,350)};

const baseScript=labelScript,baseStreet=labelStreet,trim=id=>{const x=document.getElementById(id);x.value=x.value.trim()};
labelScript=hash=>{trim('sl-'+hash);return baseScript(hash)};
labelStreet=hash=>{trim('st-'+hash);return baseStreet(hash)};
})();
