'use strict';
const {chromium} = require('playwright');
const {spawn} = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');

const BIN = path.resolve(process.argv[2]);
const PORT = 18093, URL = `http://127.0.0.1:${PORT}`;
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'vn-')), docs = fs.mkdtempSync(path.join(os.tmpdir(), 'vnd-'));
fs.mkdirSync(path.join(docs, 'GTA VI Mods'));
fs.writeFileSync(path.join(work, 'config.json'), JSON.stringify({
  port: PORT, tts_engine: 'off', game_master: false, omnisight_interval_s: 0, language: 'ru',
  default_tone: 'sarcastic', speaker_strictness: 'strict',
  plugins: {intel: {settings: {pick_close: 'Only near home/work'}}},
}));
fs.mkdirSync(path.join(work, 'i18n'));
fs.writeFileSync(path.join(work, 'i18n', 'ru.json'), JSON.stringify({'\u0000name:Ray Reyes': 'Рэй Рейес'}));
const chain = path.join(work, 'saves', 'default'), now = new Date().toISOString(), RAY = 'p:ray', WHY = 'Нужна помощь с посылкой.';
const store = (f, d) => { fs.mkdirSync(path.dirname(path.join(chain, f)), {recursive: true}); fs.writeFileSync(path.join(chain, f), JSON.stringify(d)); };
const person = (key, n, name) => ({key, uuid: `00000000-0000-4000-8000-00000000000${n}`, vn_id: `vn-000${n}`, persistent: true, name, first: name.split(' ')[0], last: name.split(' ')[1], first_seen: now, last_seen: now, persisted_at: now});
const job = (n, status, extra) => ({id: `quest_00000${n}`, title: 'Доставка', summary: WHY, giverId: 'vn-0001', giverKey: RAY, giverName: 'Ray Reyes', status, messageId: `msg_00000${n}`, createdAt: now, rewards: {money: 500},
  locations: {home: {locationType: 'home', actorId: 'vn-0001', x: 10, y: 10, label: "Ray's place"}},
  objectives: [{id: 'objective_1', type: 'TransportNPC', params: {actorId: 'vn-0001', locationKey: 'home'}, status: 'active', progress: 'drive Ray Reyes to Ocean Beach (120 ft away)'}, {id: 'objective_2', type: 'WaitForDuration', params: {minutes: 5}, status: 'inactive'}], ...extra});
const drive = {type: 'TransportNPC', params: {actorId: 'vn-0001', locationKey: 'home'}};
const OWN = ['Need help with a package.', 'Can you help me out?'];
const UNKNOWN = ['Give Ray Reyes the blue box quietly', 'Ray Reyes walked off in a huff', 'Buy flowers · Wait', 'Fire a warning shot at the door'];
const STEPS = ['completed', 'failed', 'inactive', 'skipped'].map((status, i) => ({...drive, id: `objective_${i + 1}`, status, ...i === 0 && {description: "Drive Ray Reyes to Ray's place"}}));
const employee = (key, name, extra) => ({key, name, role: 'guard', desc: '', pay: 100, start: 9, end: 17, outfit: 'none', work_name: 'Rusty Anchor', hired_at: now, status: 'active', terms: 'employed', level: 1, ...extra});
store('npcs.json', {[RAY]: person(RAY, 1, 'Ray Reyes'), 'p:ana': person('p:ana', 2, 'Ana Cruz')});
store('relationships.json', {[RAY + '|player']: {a: RAY, b: 'player', a_name: 'Ray Reyes', b_name: 'player', contact: true, familiarity: 10, affinity: 10, first: now, last: now}});
store('phone.json', {threads: {[RAY]: [2, 3, 4].map(n => ({from: 'npc', text: 'Есть работа.', time: now, read: true, source: 'quest', id: `msg_00000${n}`, quest: `quest_00000${n}`}))}});
store('quests/quests.json', {version: 1, next: 7, msgNext: 7, quests: [job(1, 'in_progress', {deadlineGameMinute: 6664}), ...[2, 3, 4].map(n => job(n, 'pending', {expiresAtGameMinute: 6664, ...n === 4 && {rewards: {}}})), job(5, 'failed', {endReason: 'Ray Reyes died', summary: OWN[0], offerText: OWN[1], current: 1, objectives: STEPS}), job(6, 'declined', {decisionMode: 'silent', endReason: UNKNOWN[1], objectives: [0, 2, 3].map(i => ({...drive, id: `objective_${i + 1}`, status: 'inactive', description: UNKNOWN[i]}))})]});
store('employees.json', {employees: {[RAY]: employee(RAY, 'Ray Reyes', {manager: true}), 'p:ana': employee('p:ana', 'Ana Cruz')}, roles: {guard: {name: 'guard', desc: '', outfit_from: 'Ray Reyes', outfit_key: 'k', pieces: ['1:2']}}, ledgers: {}});
const saved = () => JSON.parse(fs.readFileSync(path.join(work, 'config.json'), 'utf8'));
const fails = [], errs = [], sent = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) fails.push(what); };
const cyr = s => /[\u0400-\u04FF]/.test(s);

function newPages() {
  const t='2026-12-28T20:00:00Z';
  const NAMES=['Ray Reyes','Nora Quill','Dex Marlow','Tina Voss','Pier Market','Vance Holdings','Reef Street Crew','Harbor Annex','Shoreline Party','Vice King','Ocean Beach','Ana de la Vega'];
  const [RAY,NORA,DEX,TINA,PIER,VANCE,REEF,ANNEX,PARTY,,OCEAN]=NAMES;
  const ov=[{modId:'dashboard',fields:{name:1}},{modId:'mymod',fields:{type:1}}];
  const place={place:PIER,manager:NORA,balance:10,staff:1,makes:200,coords:[1.5,2.5,3.5],info:'',entries:[{day:'Mon',kind:'made',amount:5,note:''}],station:{no_interior:true,station:'interior'},
   business:{category:'commercial',district:OCEAN,businessId:'biz_1',ownerName:DEX,previousOwnerName:TINA,managerName:NORA,propertyName:ANNEX,propertyId:'prop_1',buildingOwnerName:VANCE,acquisition:{gameDate:'2026-10-02',price:4000,includesProperty:true,transactionId:'tx_1',paymentStatus:'ledger'}}};
  const outcomes=['accept','refuse','negotiate','end'].map(id=>({id,label:id,description:'Описание.',money:'$50',relationship:'лучше',business:'лучше',follow_up:id==='accept'?'Продолжение.':''}));
  const fups=['preparing','ready','scheduled','started','offered','dropped','failed'].map((state,i)=>({outcome:i<1?'accept':'',state,title:'Дело',summary:'Суть.',giver:RAY,when:'21:00',people:[NORA],pays:50,checked:'yes',steps:[{text:'Шаг',place:PIER,status:'active'}],error:state==='failed'?'':'',questId:'quest_9',payload:{a:1}}));
  const story=(i,x)=>({uid:'st_'+i,id:i,kind:'visit',label:'A friend comes to see you',who:RAY,target:'you',reason:'Причина',result:'',state:'driving',age:'3 min ago',visit:true,live:true,distance_m:30,in_car:true,by:'car',crew:2,companion:true,greeted:true,expect:'Ожидание',...x});
  const REC={key:'p:ray',uuid:'u1',vn_id:'vn-0001',id:'u1',name:RAY,first:'Ray',last:'Reyes',spoken:3,persistent:true,ped_type:'Мужчина',model_name:'a_m_y',outfit:'o1',first_seen:t,last_seen:t,last_talk:t,persisted_at:t,quick_bio:{occupation:'водитель',age:'30',wealth:'средне',hometown:'Тампа',personality:'Спокойный',background:'Фон',speech_style:'Тихо',talks_about:'Машины',avoid:'Полиция',made:t,facts:'Факты',public:{face_mood:'спокойно',age:'30',likes:'машины',tone:'ровный',speech_style:'тихо',description:'описание'}},
   bio:{source:'ai',generated:t,summary:'Кратко',date_of_birth:'1996-02-03',address:{text:'дом 5',wealth:'средне',homeless:true,visitor:true,hometown:'Тампа'},schedule:[{startTime:9,category:'work',locationName:PIER,locationCoords:[1,2,3],days:''}]},
   car:{color:'красный',name:'Kuruma',kind:'sedan',condition:'clean',plate:'AB12',rental:true,model:'kuruma',mk:'k1',trunk:['ящик'],seen:true,live_at:t,live_color:'красный',live_parts:['спойлер'],live_other:2},
   memories:['Память'],items:['ключи'],diary:[{time:t,game_time:'Пн 9:00',text:'Запись'}],history:[{speaker:RAY,text:'Привет'}],bonds:[]};
  const NPC={record:REC,info:{name:RAY,isValid:true,with:NORA,with_ids:[{id:'e1',uuid:'u2',name:NORA}],items:['ключи'],occupation:'driver',tags:[]},dynamic_bio_on:true,voice:{tts:'v1',tts_source:'stock',game_voice:'gv_1',designed:'d1',designed_fit:.8,speech_style:'тихо'},packages:[{name:'Follow',behaviour:'follow',priority:5}],memories:[{time:t,content:'Память',emotion:'joy',importance:.5,tags:['diary','thought'],game_time:'Пн'}],knowledge:[],actions:[],meta:[]};
  const HEARTS={your_relationships:[{with:RAY,stage:'engaged',agreed:'exclusive',affinity:3,trust:2,'romantic interest':5,since:'3 days ago',concern:'are upset that Jason stood you up (Ужин)'}],couples:['met at work','met through friends','met at a bar on Ocean Beach','met on a dating app','were neighbors who got talking','met at the gym',"met at a friend's party",'met at church','were high school sweethearts','met at a wedding','met on vacation in the Keys','met at school','met in college','met at a club','met online','they know each other'].map((how,i)=>({couple:NORA+' & '+DEX,stage:['married','dating','committed','casual'][i%4],agreed:'open',how,since:['married about 5 years','together 2 years, engaged','a few months','about a year','two years','a few weeks','a few weeks, nothing official'][i%7]})),log:['x']};
  return {NAMES, HEARTS, OK: /^(Inworld|Gemini|inworld-tts-2-flash|(Microsoft (David|Zira) Desktop(@pitch=(low|high))?\n?)+|[\w.-]+\/[\w.,/ -]+|UUID|ID|Harbor Office|Tina|investor2|prop_1 · Ocean Beach|MR|name|isValid|true|type|access|district|kind|radius|models|colors|jurisdiction|[a-z]+([A-Z][a-z]+)+|[\w :·]*\bmymod\b[\w :·]*|oldmod|official|properties|kuruma,|stretch|dashboard \(FR\)|[A-Z][a-z]+[A-Z]\w+( → [A-Z]\w+)*|\d: MeetNPC → GoToLocation|[\w:]+_[\w: →]+|\(\w+_\w+\)|name: "x")$/, GET: {
    '/api/v1/world/summary':{properties:1,organizations:2,offices:1,actors:1,overrides:2},
    '/api/v1/properties':[{propertyId:'prop_1',name:ANNEX,district:OCEAN,propertyType:'commercial',ownerType:'individual',ownerId:'wa_1',ownerName:DEX,ownerConfirmed:false,managedByName:VANCE,responsibleName:NORA,occupyingOrganizationName:VANCE,access:'public',source:'native_game',x:1,y:2,z:3,_overrides:ov}],
    '/api/v1/organizations':[['corporation',VANCE,'procedural'],['street_gang',REEF,'native_game'],['political_party',PARTY,'core'],['government_department','Harbor Office','mod:mymod']].map(([type,name,source],i)=>({organizationId:'org_'+i,type,name,source,leaderId:i%2?'':'wa_1',leaderName:DEX,leaderSource:'player',leadershipVacant:i===1,parentName:i?VANCE:'',nativeGroupIds:i===1?['GANG_1']:[],nativeModels:['a','b'],_overrides:i?[]:ov})),
    '/api/v1/government/offices':[{officeId:'of_1',title:'Mayor',organizationName:'Harbor Office',kind:'elected',holderId:'wa_1',holderName:DEX,holderParty:PARTY,partisan:true,officePropertyName:ANNEX,officialVehicleProfile:'official'},{officeId:'of_2',title:'Sheriff',organizationName:'Harbor Office',kind:'appointed',partisan:true}],
    '/api/v1/territories':[{territoryId:'ter_1',district:OCEAN,organizationName:REEF,kind:'primary',influenceLevel:50,radius:200,source:'observed'}],
    '/api/v1/world/actors':[{actorId:'wa_1',name:DEX,occupation:'City Council Member',party:PARTY,status:'active',source:'procedural'},{actorId:'wa_2',name:TINA,occupation:'Bar Owner',status:'dead',resolvedCharacterId:'vn-0009',pedModel:'a_f_y',source:'succession'}],
    '/api/v1/vehicle-profiles':[{profileId:'vp_1',name:'Government executive',models:['kuruma','stretch'],availableModels:['kuruma'],colors:['black'],condition:'clean',officialDriver:true,securityPersonnel:2}],
    '/api/v1/world/providers':{providers:[{modId:'mymod',provides:['properties'],priority:5,authoritative:true,overrides:2},{modId:'oldmod',provides:[],priority:5,removed:true,overrides:2}],authoritative:{'property:prop_1':'mymod'}},
    '/api/v1/world/overrides':[{recordType:'property',recordId:'prop_1',modId:'mymod',fields:{name:'x'},original:{name:'y'},rank:3},{recordType:'property',recordId:'prop_1',modId:'dashboard',fields:{name:'x'},original:{name:'y'},rank:4,inactive:true}],
    '/api/v1/world/conflicts':[{recordType:'property',recordId:'prop_1',field:'name',mods:['a_1','b_1'],winner:'dashboard'}],
    '/api/v1/world/followups':[{parentQuestId:'quest_1',templateId:'property_sale',status:'eligible',questId:'quest_2',why:''}],
    '/api/v1/phone/contacts':[{vn_id:'vn-0001',name:RAY,level:'Friend',nearby:true,unread:1,last:'Привет'}],
    '/api/v1/phone/archived':[{name:TINA,level:'Friend',last:'Пока'}],
    '/api/v1/phone/groups':[{id:'g1',name:'Группа',members:[RAY],messages:2}],
    '/api/v1/phone/meetings':[{created:t,name:RAY,place:PIER,state:'met',note:''}],
    '/api/fw/npclist':[{key:'p:ray',uuid:'u1',vn_id:'vn-0001',name:RAY,persistent:true,state:'standing',last_seen:t,occupation:'driver'},{key:'p:nora',uuid:'u2',vn_id:'vn-0002',name:NORA,persistent:true,state:'standing',last_seen:t,occupation:'cashier'}],
    '/api/v1/business/visit-log':{places:[PIER],visits:[],plans:[{Place:PIER,Day:'2026-10-05',Time:'21:00',Group:'Гости',Scenario:'returning_customer',Visitors:[RAY],Occupations:['driver'],Organization:VANCE,Purpose:'Цель',Conseq:'Раньше',Property:ANNEX,State:'planned',UID:'v1',Deal:'Сделка',Outcomes:outcomes,Followups:fups,IfNoDo:'attack',Pending:'',Live:{stage:'arrived',elapsed_s:5,spawned:1,required:2,vehicles_made:0,vehicles_wanted:1,selected_outcome:'accept',quest:{id:'quest_1'},waiting:'',outcomes:outcomes,timeline:['x']}}],
     history:[{day:'2026-10-05',place:PIER,group:'Гости',kind:'dispute',purpose:'Цель',outcome:'Мир',uid:'v2',outcomes:[],followups:[]}],consequences:[{place:PIER,why:'Причина',kind:'police',done:true,result:'Итог'},{place:PIER,why:'Причина',kind:'payback',planned:true},{place:PIER,why:'Причина',kind:'payback'}]},
    '/api/fw/intel/stories':{director_next:'5 min',log:['line'],nemesis_counts:{total:2,alive:1,dead:1},nemeses:[{key:'p:ray',name:RAY,score:5,why:'Причина',known:true},{key:'x',name:DEX,score:3,why:'Причина',dead:true}],
     stories:[story(1),story(2,{kind:'business',business:{place:PIER,participants:[{name:RAY,role:'leader',distance_m:5},{name:DEX,down:true}],deal:'Сделка',negotiating:true,waiting:'x_1',outcomes,followups:fups.map((f,i)=>({...f,outcome:outcomes[i%4].id})),required:2,quest:{id:'quest_1',stages:[]},timeline:['x']}}),...fups.map((f,i)=>story(3+i,{live:false,state:'arrived',kind:'business',business:{place:PIER,outcomes:[outcomes[0]],followups:[{...f,outcome:'accept'}],selected_outcome:'accept',refuse_means:'attack'}}))]},
    '/api/fw/employees':{employees:[{key:'p:nora',name:NORA,role:'Кассир',desc:'',status:'active',terms:'employed',pay:90,makes:200,start:9,end:17,work_name:PIER,home:OCEAN,where:'at work',is_manager:true,uniform:{state:'applied'},prev_job:'driver'}],places:[place,{...place,manager:'',business:{...place.business,acquisition:null,managerName:'',previousOwnerName:''},station:{inside:{x:1,y:2,z:3}}},{...place,business:null,station:{}}],work_log:[],roles:[{name:'Кассир',desc:'',customer_facing:true,outfit_key:'k',outfit_from:NORA,male_pieces:['1'],female_pieces:[]}]},
    '/api/v1/situations':{aftermath_s:180,npc:RAY,knows:[{type:'ambush',phase:'developing',status:'active',theirSide:'A'}],context:[],situations:[{type:'ambush',phase:'developing',status:'active',dominant:true,situationId:'sit_001',startedAgoS:5,lastEventAgoS:2,threatStatus:'active',confidence:.8,questId:'quest_1',encounterId:'enc_1',businessId:'biz_1',suspendedBy:'sit_002',interrupted:'sit_003',participants:[{name:RAY,side:'A',roles:['companion']},{name:DEX,side:'B'},{name:TINA,side:'N'}],observedFacts:[],inferredFacts:[],knowers:[RAY],recentEventIds:[1]}]},
    '/api/v1/rollback':{pending:null},
    '/api/v1/quests':[],
    '/api/fw/npc':NPC,
    '/api/v1/outfit/transactions':{transactions:[{started:t,operation:'change_piece_automatic',original_entity:'0000001234567890',current_entity:'0000001234567899',entity_generation:1,entity_generation_after:2,outfit_revision:3,rig:'MR',source:'dashboard',source_rig:'FR',requested_items:['0x1234ABCD','0x1234ABCE'],applied:['0x1234ABCD'],rejected:['0x1234ABCE'],missing:['0x1234ABCF'],identity_kits_before:5,identity_kits_after:5,result:'partially_applied',note:'already wearing it',rollback:'rolled back to the whole previous outfit',persistence:'permanent',verification_times:['0.5 s','2 s'],late_checks:['15:04:05 5 s after: still on','15:04:15 10 s after: lost 0x1234ABCD'],native:{task_state:'done',collection:3}}]},
  }, POST: {
    '/api/v1/hangouts/preview':{name:'Meet a friend\'s contact',template:'friend_contact',tier:'casual',eligible:true,organizer:RAY,steps:['CollectParticipants','MeetGroup'],participants:[NORA],newPeopleAllowed:true,notMetYet:[TINA],venues:[{name:PIER,place:'',access:'public',ok:false}],circle:{friends:[NORA],family:[],coworkers:[DEX],organization:[],previous:[TINA],partner:'player',birthday:[NORA]}},
    '/api/v1/business/scenarios/preview':{name:'Returning customer',ok:true,visitors:[RAY],about:DEX,extra:'',noMoneyAtVisit:false},
    '/api/v1/world/events/preview':{ok:true,objectives:3,delivery:'phone offer',plan:{name:'Property viewing',category:'property',giverName:RAY,target:DEX,organizationId:'org_1',agreedPrice:5000,blocks:['MeetNPC','GoToLocation'],candidates:4},properties:[{name:ANNEX,place:'',owner:DEX,access:'private'}]},
  }, LIKE: [
    [/\/npc\/[^/]+\/details$/,{name:RAY,male:true,dob:'1996-02-03',age:33,age_from_dob:30,occupation:'driver'}],[/\/npc\/[^/]+\/history$/,{name:RAY,lines:[{speaker:RAY,text:'Привет',time:t}]}],[/\/npc\/[^/]+\/traits$/,{values:{},written:false,lens:''}],
    [/\/actors\/[^/]+\/connections$/,{bonds:[{name:NORA,vnId:'vn-0002',key:'p:nora',kind:'sibling',label:'сестра'}],relations:[{name:DEX,vnId:'vn-0003',key:'p:dex',level:'Friend',affinity:3.5,dead:true}],notMetYet:[{first:'Tina',last:'Voss',relation:'cousin',id:'c1',place:PIER},{first:'Tina',kind:'friend',id:'c2'}],peopleInPower:[{name:DEX,what:'the mayor',actorId:'wa_1'}]}],
    [/\/actors\/[^/]+\/romance$/,{enabled:true,adult:true,withPlayer:'dating',preferences:{by:'bio'},romances:[{withName:NORA,withVnId:'vn-0002',with:'p:nora',label:'engaged',stage:'engaged',active:true,secret:true,startedAt:t,engagedAt:t,marriedAt:t,concern:'Тревога'}],interestInPlayer:5,affinity:3,trust:2,familiarity:9,level:'Friend',livesWith:[NORA],plannedDates:[{template:'dinner_date',status:'planned'}]}],
    [/\/actors\/[^/]+\/world$/,{offices:[{title:'Mayor',jurisdiction:'Vice City',officialVehicleProfile:'official'}],party:PARTY,affiliations:[{organizationId:'org_0',kind:'member',role:'treasurer',affiliationId:'a1',source:'player'}],formerAffiliations:[{organizationId:'org_1',kind:'member',ended:t}],colleagues:[{name:NORA,vnId:'vn-0002',role:'City Council Member',organization:VANCE}],properties:{total:2,commercial:1,owned:[{name:ANNEX}],managed:[{name:PIER}],occupies:[{name:PIER}]}}],
    [/\/organizations\/[^/]+\/hierarchy$/,{organizationId:'org_0',name:VANCE,type:'corporation',source:'core',leaderId:'wa_1',leaderName:DEX,leaderSource:'player',members:[{name:NORA,vnId:'vn-0002',role:'member',source:'player',actorId:'wa_1'},{name:TINA,dead:true,role:'leader',source:'core'}],subsidiaries:[{name:REEF,type:'street_gang',leaderName:RAY}]}],
    [/\/organizations\/[^/]+\/properties$/,[{name:ANNEX,ownerId:'org_0'},{name:PIER,managedBy:'x'}]],
    [/\/organizations\/[^/]+\/relationships$/,[{sourceOrganizationId:'org_0',targetOrganizationId:'org_1',relationship:'rival',relationshipValue:-20,source:'core'}]],
    [/\/organizations\/[^/]+\/territories$/,[{district:OCEAN,kind:'primary',influenceLevel:40}]],
    [/\/properties\/nearby$/,[{name:ANNEX,distance:20,ownerName:DEX,managedByName:VANCE}]],
    [/\/phone\/threads\/[^/]+$/,{contact:'vn-0001',name:NAMES.at(-1),messages:[{from:'npc',text:'Привет',time:t}]}],
  ]};
}

(async () => {
  try { await fetch(URL + '/api/i18n'); console.error(`port ${PORT} is in use`); process.exit(2); } catch { }
  let b;
  const proc = spawn(BIN, ['--dir', work], {stdio: 'ignore', env: {...process.env, VICENET_DOCS: docs}});
  try {
    for (let i = 0; i < 100; i++) {
      try { if ((await fetch(URL + '/api/i18n')).ok) break; } catch { }
      await new Promise(r => setTimeout(r, 200));
    }
    b = await chromium.launch();
    const pg = await b.newPage({viewport: {width: 1280, height: 900}});
    pg.on('pageerror', e => errs.push(String(e)));
    const posts = [];
    pg.on('request', r => { if (r.url().endsWith('/api/i18n/translate')) sent.push(r.postData() || ''); else if (r.method() === 'POST') posts.push(r.postData() || ''); });

    await pg.goto(URL + '/#settings'); await pg.waitForTimeout(1500);
    await pg.evaluate('saveSettings()'); await pg.waitForTimeout(800);
    const untouched = saved();
    await pg.selectOption('[data-t=default_tone]', 'annoyed', {force: true}); await pg.selectOption('[data-t=speaker_strictness]', 'balanced', {force: true}); await pg.waitForTimeout(800);
    const c = saved();
    check(untouched.default_tone === 'sarcastic' && untouched.speaker_strictness === 'strict' && c.default_tone === 'annoyed' && c.speaker_strictness === 'balanced' && posts.some(b => b.includes('"annoyed"')) && posts.some(b => b.includes('"balanced"')),
      `CHOICE-1: Settings saved in Russian keep sarcastic and strict, and then store the two values picked (${c.default_tone}, ${c.speaker_strictness})`);

    await pg.goto(URL + '/#plugins/intel'); await pg.waitForTimeout(1500);
    await pg.evaluate("plugSave('intel')"); await pg.waitForTimeout(800);
    const pick = ((((saved().plugins || {}).intel || {}).settings) || {}).pick_close;
    check(pick === 'Only near home/work' && posts.some(b => b.includes('"Only near home/work"')), `CHOICE-2: the intel plugin's pick_close stays Only near home/work (${pick})`);

    await pg.goto(URL + '/#knowledge'); await pg.waitForTimeout(1500);
    const opt = pg.locator('#kn-cat option').nth(1);
    const val = await opt.getAttribute('value'), label = await opt.textContent();
    await pg.selectOption('#kn-cat', {index: 1}); await pg.waitForTimeout(300);
    const shown = await pg.evaluate("document.querySelectorAll('#kn > *').length");
    check(!!val && val !== label && cyr(label) && shown > 0, `CHOICE-9: knowledge category ${val} shown as ${label} lists ${shown} entries`);
    await pg.goto(URL + '/#spawn'); await pg.waitForTimeout(1500);
    for (const [tab, sel, list] of [['ped', '#sp-cat', '#sp-model'], ['veh', '#sv-cat', '#sv-model']]) {
      await pg.evaluate(t => dbgTab(t), tab); await pg.waitForTimeout(300);
      if (await pg.locator(sel + ' option').count() < 2) { console.log(`skip CHOICE-9: ${sel} has no category without the game's data`); continue; }
      await pg.selectOption(sel, {index: 1}); await pg.waitForTimeout(300);
      const n = await pg.locator(list + ' option').count();
      check(n > 0, `CHOICE-9: ${sel} category lists ${n} entries`);
    }

    let lang;
    await pg.route('**/api/apps', r => r.fulfill({json: {seen: true, kit: true, phone: false, hud: false}}));
    await pg.route('**/api/i18n', async r => { if (lang === 'ru') return r.fallback(); const res = await r.fetch(); await r.fulfill({response: res, json: {...await res.json(), lang, dict: {}}}); });
    for (const [l, parts] of [['en', ['opens from its tile', 'switches frame generation off']], ['ru', ['открывается с плитки', 'отключает генерацию кадров']]]) {
      lang = l;
      await pg.goto(URL + '/#settings'); await pg.reload(); await pg.waitForTimeout(2000);
      const line = await pg.evaluate("document.querySelector('#app-st').textContent");
      check([...parts, 'game_ui', 'enable_overlay = true', 'frame_gen_compat = off'].every(p => line.includes(p)) && !/not available|недоступ/.test(line),
        `DASH-1: the phone line in ${l}: ${line}`);
    }
    await pg.unroute('**/api/apps');

    await pg.route('**/api/fw/npc?*', async r => { const res = await r.fetch(); await r.fulfill({response: res, json: {...await res.json(), actions: [{name: 'Wave', enabled: true, eligible: true, detail: []}]}}); });
    for (const [l, button, pace] of [['en', 'Run', 'Run'], ['ru', 'Выполнить', 'Бег']]) {
      lang = l;
      const from = sent.length;
      await pg.goto(URL + '/#npc/' + RAY + '/actions'); await pg.reload(); await pg.waitForTimeout(1500);
      const b = await pg.evaluate("document.querySelector('button[onclick*=\"/api/fw/actions/run\"]')?.textContent");
      await pg.goto(URL + '/#settings'); await pg.waitForTimeout(1500);
      const p = await pg.evaluate("document.querySelector('[data-t=companion_pace] option[value=run]').textContent");
      const run = sent.slice(from).filter(s => (JSON.parse(s).strings || []).includes('Run'));
      check(b === button && p === pace && run.length === 0, `DASH-71: with ${l} the button reads ${b}, the pace ${p}, and Run is sent ${run.length} times`);
    }
    await pg.unroute('**/api/fw/npc?*'); await pg.unroute('**/api/i18n');

    const memText = 'Mike told me about the beach cafe by the pier';
    await fetch(URL + '/api/fw/memory/add', {method: 'POST', body: JSON.stringify({id: 'vn:vn-0001', content: memText, importance: 0.6})});
    await pg.evaluate("sessionStorage.setItem('vn-mem','vn:vn-0001')");
    await pg.goto(URL + '/#memory'); await pg.waitForTimeout(2500);
    const stored = await (await fetch(URL + '/api/fw/memory/npc?id=vn:vn-0001')).json();
    check(sent.some(s => s.includes(memText)) && stored.some(m => m.content === memText),
      'a memory goes to POST /api/i18n/translate for display and stays English when stored');
    const ks = await pg.evaluate("[...document.querySelectorAll('#main .k')].map(e=>e.textContent.trim())");
    check(ks.length > 0 && ks.every(cyr), `I18N-15: #memory chrome in Russian ${JSON.stringify(ks)}`);

    await pg.goto(URL + '/#apidoc'); await pg.waitForTimeout(1500);
    const md = await pg.evaluate("(document.querySelector('#main .md h1,#main .md h2')||{}).textContent||''");
    check(md !== '' && !cyr(md), `#apidoc reference stays English: ${md}`);

    const dialogs = [];
    pg.on('dialog', d => { dialogs.push(d.message()); d.dismiss(); });
    await pg.evaluate("confirm('Replace your two-person animation list with the GTA VI 1.0.2.1 catalog? Your own lines are removed.')");
    await pg.evaluate("prompt('Date of birth (YYYY-MM-DD)','')");
    check(dialogs.length === 2 && dialogs[0].includes('1.0.2.1') && cyr(dialogs[0]) && cyr(dialogs[1]),
      `I18N-16: dialogs in Russian with the number in place ${JSON.stringify(dialogs)}`);

    await pg.goto(URL + '/#settings'); await pg.waitForTimeout(1000);
    const title = await pg.title();
    check(cyr(title), `the page title is translated: ${title}`);

    const dict = (await (await fetch(URL + '/api/i18n')).json()).dict;
    await pg.goto(URL + '/#npcs'); await pg.waitForTimeout(1500);
    const names = await pg.evaluate(`(()=>{const m=document.querySelector('#main');m.insertAdjacentHTML('afterbegin','<div class="card detail"><h2 id="fn-h">Ray Reyes <span></span></h2></div><table><tr><td><b id="fn-row">Ray Reyes</b></td></tr></table>');
      i18nWalk(m);return [document.querySelector('#fn-row').textContent,document.querySelector('#fn-h').textContent.trim()]})()`);
    check(dict['\u0000name:Ray Reyes'] === 'Рэй Рейес' && names[0] === 'Рэй Рейес' && names[1] === 'Рэй Рейес (Ray Reyes)' && !sent.some(s => s.includes('Ray Reyes')),
      `CYRNAME-10: the list row and the person's page show the name form from /api/i18n ${JSON.stringify(names)}`);

    const NEW = newPages();
    const listed = (await Promise.all(['world/actors', 'organizations', 'properties'].map(async u => (await fetch(`${URL}/api/v1/${u}`)).json()))).flat().map(x => x.name.trim()).filter(Boolean);
    const NAMES = new RegExp([...[...NEW.NAMES, ...listed].map(n => n.replace(/[.()]/g, '\\$&')).sort((a, b) => b.length - a.length), /Ray Reyes|Ana Cruz|Rusty Anchor(?: \([\w .'-]+\))?|Vice City|ViceNet_\w+|ViceNe[tT]|Intel ?Engine|Vice Hearts|BuckMe|Omnisight|Plugin Hub|NPC|API|Ocean Beach|quest_\d+|vn-\d+/.source].join('|'));
    const english = (sel, page = pg) => page.evaluate(([sel, names]) => {
      const out = [], root = document.querySelector(sel), w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT); let n;
      const look = s => { const t = s.trim().replace(new RegExp(names, 'g'), ''); if (/[A-Za-z]{2}/.test(t) && !/[\u0400-\u04FF]/.test(t)) out.push(s.trim()); };
      while ((n = w.nextNode())) if ((n.parentElement.closest('select') || n.parentElement).checkVisibility() && !n.parentElement.closest('script,style,code,pre,textarea,.noi18n')) look(n.nodeValue);
      for (const e of root.querySelectorAll('[placeholder],[title],[data-tip]')) for (const a of ['placeholder', 'title', 'data-tip']) if (e.checkVisibility() && !e.closest('.noi18n')) look(e.getAttribute(a) || '');
      return [...new Set(out)];
    }, [sel, NAMES.source]);
    const open = async (hash, tab) => { await pg.goto(URL + '/#overview'); await pg.evaluate(t => t && sessionStorage.setItem(t[0], t[1]), tab); await pg.goto(URL + '/' + hash); await pg.waitForTimeout(1500); };
    const russian = async (what, sel = '#main', ok = [], id = 'DASH-68') => { const left = (await english(sel)).filter(t => !ok.includes(t)); check(left.length === 0, `${id}: ${what} in Russian ${JSON.stringify(left)}`); };
    const BIO = 'Работает в порту и знает там каждого. ' + 'Помогает соседям, когда просят. '.repeat(8) + 'Конец.';
    await fetch(URL + '/api/player/bio', {method: 'POST', body: JSON.stringify({bio: {summary: BIO}})});
    const API = await (await fetch(URL + '/api/v1/quests/objective-types')).json();
    const idents = API.flatMap(t => [t.type, (t.params || []).map(p => p.name + (p.required ? '*' : '')).join(', ')]);
    for (const tab of ['active', 'offers', 'history', 'test', 'types', 'settings']) { await open('#quests', ['vn-q-tab', tab]); await russian('#quests ' + tab, '#main', [...idents, ...UNKNOWN]); }
    await russian('the menu', 'nav');
    await open('#player'); await russian('#player');
    await open('#player', ['vn-pedit', '1']); await russian('#player open for editing');
    await pg.evaluate("sessionStorage.removeItem('vn-pedit')");
    await open('#npcs'); await russian("the player's row on #npcs");
    const row = await pg.evaluate("document.querySelector('[onclick*=\"#player\"] .bio-t')?.textContent || ''");
    check(row === BIO && !sent.some(s => s.includes('Работает в порту')), `the player's row holds the whole summary, which is not sent as interface text: ${row.slice(-12)}`);
    await open('#phone', ['vn-ph', 'vn-0001']); await russian('#phone');
    const card = await pg.evaluate("document.querySelector('#ph-th .noi18n').closest('div').innerText");
    check(['Задание: Доставка', 'Награда: $500', 'дом (Рэй Рейес)', 'Истекает: Пн 3:04 после полудня'].every(p => card.includes(p)), `DASH-68: the job card's parts ${JSON.stringify(card)}`);
    await open('#plugins/sever');
    for (const tab of ['people', 'places', 'roles']) { await pg.evaluate(t => { severGo(t); empLoad(); }, tab); await pg.waitForTimeout(800); if (tab === 'people') { await pg.evaluate("EMP_EDIT='p:ana';empDraw()"); await pg.waitForTimeout(500); } await russian('employees ' + tab, '#emp-box', ['guard']); }
    await open('#settings'); await russian('#settings');
    const DRIVE = 'Отвезти: Рэй Рейес, место: дом (Рэй Рейес)', HOME = 'дом (Рэй Рейес)';
    for (const [tab, n, steps] of [
      ['active', 1, [WHY, `1. ▶ ${DRIVE} (сейчас · ${HOME})`, 'отвезите: Рэй Рейес, место: Ocean Beach (ещё 120 фт)', '2. Подождать 5 мин (не начат)']],
      ['offers', 2, [WHY, `1. ${DRIVE} (текущий · ${HOME})`, '2. Подождать 5 мин (не начат)']],
      ['history', 5, [...OWN, ...['выполнено', 'провалено', 'не начат', 'пропущено'].map((st, i) => `${i + 1}. ${DRIVE} (${st} · ${HOME})`)]],
    ]) {
      await pg.evaluate(q => sessionStorage.setItem('vn-q-open', q), `quest_00000${n}`);
      await open('#quests', ['vn-q-tab', tab]); await russian(`a job opened on ${tab}`, '#main', UNKNOWN, 'DASH-74');
      if (tab === 'history') { const text = await pg.evaluate("document.querySelector('#main').innerText"); check([...UNKNOWN, 'погиб персонаж Рэй Рейес'].every(t => text.includes(t)), 'DASH-74: a known end reason is in Russian, and without a provider an unknown step and end reason stay as they are'); }
      const [shown, kept] = await pg.evaluate(() => { const c = [...document.querySelectorAll('#main .card .kv')].find(e => e.offsetParent && e.children.length === 10); return [c.innerText.replace(/\u00a0/g, ' ').split('\n').map(s => s.trim()), [...c.children].filter((_, i) => i % 2 === 0).map(e => e.innerText)]; });
      check(steps.every(l => shown.includes(l)) && kept.join('|') === 'Зачем|Задание (текст сообщения)|Этапы|Награда|Источник', `DASH-74: the parts of a job on ${tab} ${JSON.stringify(shown)}`);
    }
    await pg.evaluate("sessionStorage.removeItem('vn-q-open')");
    check(!sent.some(s => OWN.some(t => s.includes(t))), 'DASH-74: the reason and the offer text are not sent');
    const steps = sent.filter(s => ['rive Ray Reyes', 'Ray Reyes died', 'Wait #'].some(t => s.includes(t)));
    check(!steps.length, `DASH-74: no known step, progress or end reason is sent ${JSON.stringify(steps)}`);
    const queued = sent.flatMap(s => JSON.parse(s).strings);
    check(UNKNOWN.every(t => queued.includes(t)), `DASH-74: an unknown step and end reason are sent whole ${JSON.stringify(queued)}`);
    await open('#packages'); await russian('#packages');

    await open('#quests', ['vn-q-tab', 'active']);
    const lead = await pg.evaluate("document.querySelector('#main .lead').textContent");
    check(['крестовина', 'Cross', 'Left', 'Right', 'Enter'].every(w => lead.includes(w)), `DASH-70: the lead names the controller's and the keyboard's keys: ${lead}`);

    const asked = [], before = sent.length;
    pg.removeAllListeners('dialog'); pg.on('dialog', d => { asked.push(d.message()); d.accept(); });
    const said = async (what, want, js, id = 'DASH-69') => {
      await pg.evaluate(js); await pg.waitForTimeout(1200);
      const t = await pg.evaluate("document.querySelector('#toast').textContent");
      check(want.test(t), `${id}: ${what}: ${t}`);
    };
    const press = sel => `document.querySelector(${JSON.stringify(sel)}).click()`;
    await said('abandon', /^Готово$/, press(`[onclick="qAct('quest_000001','abandon')"]`));
    await open('#quests', ['vn-q-tab', 'offers']);
    await said('accept', /^Принято$/, press(`[onclick^="qDecide('quest_000004','accept'"]`));
    await said('deny', /^Отклонено: ваш ответ отправлен$/, press(`[onclick^="qDecide('quest_000003','deny'"]`));
    await said('deny silently', /^Отклонено молча: ничего не отправлено$/, press(`[onclick^="qDecide('quest_000002','deny_silent'"]`));
    await said('an answered offer', /^задание уже отклонено$/, "qDecide('quest_000002','accept','')");
    await open('#quests', ['vn-q-tab', 'test']);
    await said('a job with no reason', /^Укажите, зачем это нужно/, 'qTest()');
    await said('a job with a reason, no game', /^задание quest_\d+ создано, но предложить его не удалось: игра не подключена/, "document.getElementById('qt-why').value='Срочно';document.getElementById('qt-kind').value='meet';qTest()");
    const cant = await pg.evaluate(`[trT("Ray Reyes can't pay the $1,500 any more"), trT('Ana Cruz met you 3 times'), questPlace({locationType: 'home', label: "Ana's place", actorId: 'vn-0002'}, {giverId: 'vn-0001', giverName: 'Ray Reyes'}), trN('Offered: {x} (check your phone)', 'quest_000009'), trT("made quest_000007 but couldn't offer it: Ray Reyes is your companion right now: companions don't give you jobs")]`);
    check(cant[0].includes('Рэй Рейес') && cant[0].includes('$1,500') && !/[a-z]/.test(cant[0]) && cant[1] === 'Ana Cruz met you 3 times' && cant[2] === 'дом (Ana)' && cant[3] === 'Предложено: quest_000009 (посмотрите телефон)' && cant[4] === 'задание quest_000007 создано, но предложить его не удалось: Рэй Рейес сейчас ваш спутник: спутники заданий не дают', `DASH-69: a refusal with a name is looked up ${JSON.stringify(cant)}`);
    await pg.goto(URL + '/#plugins/sever'); await pg.waitForTimeout(1500);
    await pg.evaluate("severGo('people');EMP_EDIT='p:ana';empLoad()"); await pg.waitForTimeout(800);
    await said("the employee's job", /^Сохранено$/, "empSaveEdit('p:ana')");
    await pg.evaluate("EMP_EDIT='p:ana';empDraw();document.getElementById('ee-outfit').value='custom'");
    await said('the uniform of an employee who is away', /^чтобы узнать, что надето на человеке/, "empSaveEdit('p:ana')");
    await said("the role's uniform", /^надели: \d+$/, "roleApply('guard',false)");
    await said("a role's outfit taken from an employee", /^Одежда теперь задана для роли «guard» по образцу: Ana Cruz \(вещей: 3\)\.$/, `toast("Ana Cruz's outfit is now the guard outfit (3 pieces).")`);
    await pg.evaluate("severGo('roles');empLoad()"); await pg.waitForTimeout(800);
    await pg.evaluate(press('[onclick*="clear_outfit"]')); await pg.waitForTimeout(500);
    check(asked.length === 3 && asked[0] === 'Отказаться от этого задания?' && /^Надеть одежду роли «guard» на всех в этой роли/.test(asked[1]) && asked[2] === 'Убрать одежду роли «guard»?', `DASH-69: the questions ${JSON.stringify(asked)}`);
    const leaked = sent.slice(before).filter(s => /already declined|couldn't offer|can't pay|met you|they need to be in the game/.test(s));
    check(leaked.length === 0, `DASH-29: no message is sent ${JSON.stringify(leaked)}`);
    await said('a role marked', /^guard: теперь работает с клиентами$/, press(`[onchange^="roleCust('guard'"]`), 'DASH-75');
    await said('a role no longer marked', /^guard: больше не работает с клиентами$/, press(`[onchange^="roleCust('guard'"]`), 'DASH-75');
    await pg.evaluate("severGo('places');empLoad()"); await pg.waitForTimeout(800);
    check(await pg.evaluate("trT('Held by nobody:')") === 'Управляющего нет:', 'DASH-75: a place with no manager');
    await said('a text about a place', /^Сохранено$/, "document.getElementById('pl-info-0').value='Бар у причала';plInfo(0,false)", 'DASH-75');
    await said('the text cleared', /^Очищено$/, 'plInfo(0,true)', 'DASH-75');
    check(asked.length === 4 && asked[3] === 'Удалить то, что вы написали об этом месте: Rusty Anchor?', `DASH-75: the question ${JSON.stringify(asked[3])}`);

    await open('#quests', ['vn-q-tab', 'maker']); await russian('Mission maker', '#main', [], 'DASH-72');
    const lists = await pg.evaluate(() => ['#qt-tpl', '[onchange^="qmTemplate"]', '#qm-b1', '#qm-b3'].map(s => [...document.querySelector(s).options].map(o => o.text)));
    check(lists.map(l => l.length).join() === '42,41,28,29' && lists.flat().every(t => cyr(t) && !/[A-Za-z]/.test(t.replace('IntelEngine', ''))) && lists[2].filter(t => t.endsWith(' (бой)')).length === 3
      && lists[1].includes('Забрать и доставить: Взять у кого-то вещь → Передать вещь') && lists[0].slice(0, 2).join('|') === 'Случайный шаблон|Без шаблона (решает IntelEngine)', `DASH-72: the templates and the parts ${JSON.stringify(lists.map(l => l.slice(0, 3)))}`);
    const hints = await pg.evaluate(async () => { const out = []; for (const t of window._qmTpls) { qmTemplate(t.id); await new Promise(r => setTimeout(r, 20)); out.push(document.querySelector('#qm-hint').placeholder); } return out; });
    check(hints.length === 40 && hints.every(t => cyr(t) && !/[A-Za-z]/.test(t)), `DASH-72: the help of each template ${JSON.stringify(hints.filter(t => !cyr(t)))}`);
    const parts = async (...p) => { await pg.evaluate(p => { p.forEach((v, i) => { document.querySelector('#qm-b' + (i + 1)).value = v; }); qmCheck(); }, p); await pg.waitForTimeout(100); return pg.evaluate("document.querySelector('#qm-msg').textContent"); };
    const make = press('[onclick="qMake()"]'), wrong = /^Сначала исправьте части$/;
    let line = await parts('', '', ''); check(line === 'Выберите хотя бы 1 часть.', `DASH-73: no part: ${line}`);
    await said('no part', wrong, make, 'DASH-73');
    line = await parts('GoToLocation', 'DeliverItem', ''); check(line === 'Для «Передать вещь» сначала нужно «Взять у кого-то вещь».', `DASH-73: a part without the one before it: ${line}`);
    await said('a part without the one before it', wrong, make, 'DASH-73');
    line = await parts('AcquireItem', 'DeliverItem', ''); check(line === '1. Взять у кого-то вещь → 2. Передать вещь', `DASH-73: parts that fit: ${line}`);
    await pg.evaluate("document.querySelector('#qm-who').insertAdjacentHTML('afterbegin','<option value=\"\"></option>');document.querySelector('#qm-who').value=''");
    await said('nobody picked', /^Выберите, от кого оно$/, make, 'DASH-73');
    await pg.evaluate("document.querySelector('#qm-who').value='vn-0001'");
    const ask = body => `post('/api/v1/quests/generate',${JSON.stringify(body)}).then(()=>toast('?'),e=>toast(e.message,true))`;
    await said('the server gets six parts', /^выберите от 1 до 5 частей$/, ask({blocks: Array(6).fill('GoToLocation')}), 'DASH-73');
    await said('the server gets a part without the one before it', /^для «Передать вещь» сначала нужно «Взять у кого-то вещь»$/, ask({blocks: ['GoToLocation', 'DeliverItem']}), 'DASH-73');
    await said('the server gets an unknown part', /^в конструкторе заданий нет части «Nope»$/, ask({blocks: ['Nope', 'DeliverItem']}), 'DASH-73');
    await said('the server gets an unknown template', /^нет шаблона nope$/, ask({template: 'nope'}), 'DASH-73');
    await said('nobody can give a job', /^нет контакта, который мог бы дать задание$/, make, 'DASH-73');
    let reply, release;
    await pg.route('**/api/v1/quests/generate', async r => { await new Promise(d => { release = d; }); await r.fulfill(reply); });
    for (const [what, status, json, want] of [
      ['this one cannot give a job', 409, {error: "vn-0001 can't give a job now (not a contact, with you, already has one out, or an enemy)"}, /^vn-0001 сейчас не может дать задание/],
      ['a part the game cannot check', 400, {error: "Pay someone can't be checked in the game yet"}, /^«Заплатить кому-то»: игра пока не может это проверить$/],
      ['a job written', 200, {title: 'Night run'}, /^Предложено: Night run \(посмотрите телефон\)$/],
    ]) {
      reply = {status, json};
      await said('writing', /^IntelEngine сочиняет задание\.\.\.$/, make, 'DASH-73');
      release();
      await said(what, want, '0', 'DASH-73');
    }
    const leak = sent.slice(before).filter(s => /Night run|can't give a job|needs |Rusty Anchor/.test(s));
    check(leak.length === 0, `DASH-73: no message is sent ${JSON.stringify(leak)}`);

    const REFUSED = "objective objective_1: Ana Cruz can't be in this step: ";
    for (const [why, want] of [['dead', 'нет в живых'], ['a gang member', 'состоит в банде'], ['down or dead right now', 'сейчас лежит без сил или нет в живых'], ['holds a grudge against Jason', 'держит обиду на игрока (Jason)']]) {
      reply = {status: 409, json: {error: `${REFUSED}${why}; pick someone else`}};
      await said('writing', /^IntelEngine сочиняет задание\.\.\.$/, make, 'DASH-83');
      release(); await pg.waitForTimeout(1200);
      const t = await pg.evaluate("document.querySelector('#toast').textContent");
      check(t === `шаг objective_1: Ana Cruz не может в нём участвовать (${want}), выберите кого-нибудь другого`, `DASH-83: ${why}: ${t}`);
    }
    check(!sent.slice(before).some(s => s.includes('pick someone else')), 'DASH-83: no refusal is sent');
    const outfit = await pg.evaluate(`trT("the role's outfit couldn't be put on: the game won't rebuild their hair or face in a new outfit: nothing was changed")`);
    check(outfit === 'одежду роли не удалось надеть: игра не может сохранить волосы или лицо в новой одежде, поэтому ничего не изменено', `I18N-30: the dashboard's message: ${outfit}`);

    await open('#settings');
    for (const [id, rows] of Object.entries({
      'DASH-76': {companion_car_mph: 'Предельная скорость машин компаньонов (миль/ч)', car_follow_supervisor: 'Следование на машине: контроль вождения', car_follow_task: 'Следование на машине: задача вождения', car_follow_supervisor_overflow: 'Контроль вождения и для второй машины', companion_stealth: 'Компаньоны крадутся вместе с вами'},
      'DASH-77': {causal_context: 'Увиденное людьми отражается в их репликах', gm_developments: 'Game Master: сначала недавние события', situational_awareness: 'Понимание ситуации', relationship_progression: 'Развитие отношений', npc_needs: 'Потребности компаньонов', conversation_offers: 'Приглашения и просьбы в разговоре', activity_suggest_cooldown_min: 'Минут между предложениями одного компаньона', staff_sandbox: 'Занятия сотрудников на работе', companion_menu: 'Меню компаньона рядом с Greet и Taunt'},
    })) for (const [key, want] of Object.entries(rows)) {
      const [label, tip] = await pg.evaluate(k => { const d = document.querySelector(`[data-t=${k}],[data-n=${k}],[data-s=${k}]`).closest('.kv>*').previousElementSibling; return [d.firstChild.nodeValue.trim(), d.querySelector('.sdesc')?.textContent]; }, key);
      const bare = ['car_follow_task', 'activity_suggest_cooldown_min'].includes(key);
      check(label === want && (bare ? !tip : cyr(tip) && !/[A-Za-z]{2}/.test(tip.replace(/ViceNet\.asi|Greet|Taunt|LT/g, ''))), `${id}: the setting ${key}: ${label}: ${tip}`);
    }
    const [talk, tasks, menuTip] = await pg.evaluate(() => [[...document.querySelectorAll('#main h2')].some(h => h.textContent.trim() === 'Разговор'), [...document.querySelector('[data-t=car_follow_task]').options].map(o => o.text).join('|'), document.querySelector('[data-s=companion_menu]').closest('.kv>*').previousElementSibling.querySelector('.sdesc').textContent]);
    check(talk && tasks === 'Ехать к вам (по умолчанию, проверено)|Игровая задача следования за машиной (в этой сборке не проверена)|Игровая задача сопровождения (в этой сборке не проверена)', `DASH-76: the heading and the choices of the driving task: ${tasks}`);
    check(menuTip.includes('«Дать...»') && menuTip.includes('«Взять...»'), `DASH-77: the help of the companion menu names both pages: ${menuTip}`);

    const NOW = new Date().toISOString(), SENT = ['Ray Reyes', 'Ana Cruz', 'first token', 'spoken aloud', 'cut short', 'shared meal', 'under way', 'main guest', 'sat down together', 'left early', 'Tiki Shack', 'grab a drink', 'she is thirsty', 'still open', 'kept a promise', 'came on time', 'sneaking about', 'private yard', 'catching up', 'escort', 'tall stranger', 'old neighbour', 'shop clerk', 'own eyes', 'saw it', 'a parcel changed hands', 'silver lighter', 'handed over', 'Bike Kitchen', 'late delivery', 'on the road', 'fresh stock', 'afbe12'];
    const FULL = {
      'dialogue/traces': {stats: {first_token: {n: 3, median_ms: 410, p90_ms: 700, p95_ms: 900}}, stages: ['first_token'], recent: [{speaker: 'Ray Reyes', target: 'player', outcome: 'spoken aloud', order: ['first_token'], stages_ms: {first_token: 410}, total_ms: 900}, {speaker: 'Ana Cruz', target: 'Ray Reyes', outcome: 'cut short', order: [], stages_ms: {}, total_ms: 5}]},
      situation: {active: [{type: 'shared_meal', place: 'Tiki Shack', offer_id: 'o1', status: 'under way', confidence: 0.8, involvement: {a: 'main guest'}, names: {a: 'Ray Reyes'}, evidence: [{text: 'sat down together', weight: 2}], contradicting: [{text: 'left early'}]}], recent: [{type: 'shared_meal', status: 'under way', confidence: 0.5}], log: [], observer: []},
      offers: {offers: [{name: 'Ana Cruz', kind: 'grab a drink', place: 'Tiki Shack', why: 'she is thirsty', status: 'still open'}]},
      needs: {needs: {a: {name: 'Ana Cruz', hunger: 1, thirst: 2, boredom: 3, stress: 4, social: 5, fun: 6, fatigue: 7}}},
      'relationship/history': {ledger: [{at: NOW, name: 'Ana Cruz', kind: 'kept_a promise', reason: 'came on time', applied: {trust: 1}, factor: 1}]},
      workplace: {scenario_points: Array.from({length: 12}, () => ({workplace: 'Bike Kitchen', x: 1, y: 2, scenario: 0xafbe12, occupant: 'a', reserved_by: 'b', failures: 0})), log: []},
      'vehicles/reservations': {reserved: [], log: []},
      'business/visit-log': {visits: [{place: 'Bike Kitchen', kind: 'late delivery', lifecycle: 'on the road', purpose: 'fresh stock'}]},
      stealth: {state: 'sneaking about', location: 'private yard', player_crouched: true, quiet_ordered: false, whisper_radius_m: 6, suppressed: 2, companions: [{name: 'Ray Reyes', whispers: true, in_combat: true}, {name: 'Ana Cruz', whispers: false}], log: []},
      carfollow: {supervisor_on: true, task: 'escort', supervised: [{name: 'Ray Reyes', mode: 'catching up', d: 9, dz: 1, my: 3, you: 4, closing: 1, brake_m: 5, cruise: 8, max: 30, reissues: 0, parked: true}], sessions: [{npc: 'a', name: 'Ray Reyes', gen: 4, slot: 1}]},
      'social/known': {name: 'Ray Reyes', people: [{knows_name: true, name: 'Ana Cruz', relation: 'old neighbour', role: 'shop clerk', source: 'own eyes', since: NOW}, {knows_name: false, seen_as: 'tall stranger', relation: 'old neighbour', source: 'own eyes'}, {knows_name: false, relation: 'old neighbour', source: 'own eyes'}]},
      'memory/working': {working: [{at: NOW, how: 'saw_it', text: 'a parcel changed hands'}], items: [{item: 'silver lighter', how: 'handed over', from: 'Ana Cruz', at: NOW}]},
    };
    const EMPTY = {'dialogue/traces': {stats: {}, recent: [], stages: []}, situation: {}, offers: {}, needs: {}, 'relationship/history': {}, workplace: {scenario_points: FULL.workplace.scenario_points.slice(0, 1)}, 'vehicles/reservations': {}, 'business/visit-log': {}, stealth: {}, carfollow: {supervisor_on: false}, 'social/known': {name: 'Ray Reyes'}, 'memory/working': {}};
    let data;
    for (const p of Object.keys(FULL)) await pg.route(u => u.pathname === '/api/v1/' + p, r => r.fulfill({json: data[p]}));
    const PANES = {
      dlg: ['DASH-78', 'Скорость ответов', ['Этап', 'Реплик', 'Медиана', 'p90', 'p95', 'Последние реплики', 'Кто', 'Кому', 'Итог', 'Этапы (мс)', 'Всего', 'вы', 'последние 300 реплик'], ['В этом сеансе реплик ещё не было.']],
      social: ['DASH-79', 'Кто что знает', ['Ray Reyes: люди вокруг', 'Человек', 'Знает имя', 'Откуда знакомы', 'Роль глазами этого человека', 'Источник', 'кто-то', 'Увиденное и сделанное (15 мин.)', 'Откуда взялись вещи'], ['Вокруг никого нет (или игра не подключена).', 'Ничего не сохранено.', 'Записей нет.']],
      sit: ['DASH-80', 'Ситуации', ['Сейчас', 'Недавно закончилось', 'Приглашения и просьбы', 'Потребности компаньонов', 'Изменения отношений', 'Свои значения таблицы наград', '/api/v1/relationship/rewards', 'Наблюдатель', 'Журнал распознавания', 'Занятие', 'Статус', 'Увер.', 'Признаки', 'Что это', 'Зачем', 'Голод', 'Жажда', 'Скука', 'Стресс', 'Общение', 'Веселье', 'Усталость', 'Когда', 'Применено', 'по плану', 'против: left early', 'Сохранить'], ['Сейчас ничего не распознано.', 'Пока нет.', 'Пока нет компаньонов, за которыми идёт наблюдение.']],
      world: ['DASH-81', 'Сотрудники и машины', ['Занятия сотрудников', 'замеченные на ваших рабочих местах (12)', 'Визиты в бизнес', 'Расстановка припаркованных машин', 'Место работы', 'Где', 'Сценарий', 'Занято', 'Забронировано', 'Сбоев', 'Сохранить'], ['замеченные на ваших рабочих местах (1)', 'Сейчас нет.']],
      drive: ['DASH-82', 'Скрытность и вождение', ['Скрытность', 'Следование на машине', 'Состояние группы', 'Где вы', 'Вы пригнулись', 'Велено вести себя тихо', 'Шёпот слышен в пределах', '6 м', 'Реплик придержано', 'Компаньон', 'Шепчет', 'В бою', 'Водитель', 'Режим', 'Расстояние', 'Выше/ниже', 'Их скорость', 'Вы', 'Сближение', 'Нужно для торможения', 'Задано', 'Предел', 'Повторов задачи', 'Стоит', 'Контроль вождения вкл. · задача: escort. Скорость в м/с (×2.24 = миль/ч), расстояния в м.', 'Сеансы: Ray Reyes (#4, место 1)'], ['Контроль вождения выкл.', 'Сейчас никто не едет за вами на машине.']],
    };
    const MARKS = {social: 'да,нет,нет', world: Array(24).fill('да').join(), drive: 'да,да,нет,да'};
    const flat = s => s.replace(/\s+/g, ' '), firstSent = sent.length, shownSent = [];
    for (const [tab, [id, name, full, empty]] of Object.entries(PANES)) {
      const pane = `.dbg-pane[data-tab="${tab}"]`;
      for (const [what, d, words] of [['with data', FULL, full], ['with no data', EMPTY, empty]]) {
        data = d;
        await open('#spawn', ['vn-dbg', tab]);
        if (tab === 'social') { await pg.fill('#sk-q', 'Ray Reyes'); await pg.click('#sk-q + button'); await pg.waitForTimeout(600); }
        await russian(`${name} ${what}`, pane, [], id);
        const text = flat(await pg.evaluate(p => document.querySelector(p).textContent, pane));
        check(words.every(w => text.includes(w)), `${id}: ${name} ${what} says ${JSON.stringify(words.filter(w => !text.includes(w)))}`);
        const marks = await pg.evaluate(p => [...document.querySelectorAll(p + ' td')].map(d => d.textContent).filter(t => /^(yes|no|да|нет)$/.test(t)).join(), pane);
        check(marks === (d === FULL ? MARKS[tab] || '' : tab === 'world' ? 'да,да' : ''), `${id}: ${name} ${what} marks ${marks}`);
        shownSent.push(...SENT.filter(v => text.includes(v)));
      }
      const link = await pg.evaluate(k => [...document.querySelectorAll('.tabs a')].find(a => a.getAttribute('onclick') === `dbgTab('${k}')`).textContent, tab);
      check(link === name, `${id}: the tab is ${link}`);
      if (tab === 'sit' || tab === 'world') await said('saved', /^Сохранено$/, press(`${pane} button[onclick^="saveJsonSet"]`), id);
    }
    check(SENT.every(v => shownSent.includes(v)), `DASH-78: sent values show as they are ${JSON.stringify(SENT.filter(v => !shownSent.includes(v)))}`);
    const older = await pg.evaluate(() => ['status', 'ped', 'veh'].flatMap(k => { const out = [], w = document.createTreeWalker(document.querySelector(`.dbg-pane[data-tab="${k}"]`), NodeFilter.SHOW_TEXT); while (w.nextNode()) out.push(w.currentNode.nodeValue.trim().replace(/\d+/g, '#')); return out; }));
    const leaks = sent.slice(firstSent).flatMap(s => JSON.parse(s).strings).filter(s => !older.includes(s));
    check(leaks.length === 0, `DASH-78: the five Debug tabs send nothing ${JSON.stringify(leaks)}`);

    const tabs = (hash, key, acts) => Object.entries(acts).map(([tab, does]) => [hash, {[key]: tab}, does]);
    const visits = [
      ...tabs('world', 'vn-wtab', {properties: ["wNew('property')", "closeModal();wEdit('property',0)", 'closeModal();wNearby()'], organizations: ["wNew('organization')", "closeModal();wEdit('organization',0)", "closeModal();wOrg('org_0')"], government: [], politics: ["wAssign('of_1')"], gangs: ['wRel()'], territories: ["wNew('territory')", "closeModal();wDel('territories','ter_1')"], people: ["wResolve('wa_1')"], vehicles: ["wNew('vehicle_profile')"], providers: [], events: ['wevPreview()']}),
      ...tabs('quests', 'vn-q-tab', {hangouts: ['hgPreview()', 'hgFit()'], business: ["bvDetail('plans',0,document.querySelector('tr.clickrow'))", "bvRun('preview')", "bvRemove('v1',0,false)"], maker: ['qmCheck()'], test: [], settings: [], debug: []}),
      ...tabs('spawn', 'vn-dbg', {status: [], ped: [], veh: [], spawned: [], nav: [], ctx: ['attrLook()', 'memElig()', 'memClean(0)', 'prLook()', 'voiceDiag()'], dlg: [], social: [], sit: [], world: [], drive: [], types: []}),
      ...tabs('plugins/intel', 'vn-intel-tab', {now: ["[1,2,3,4,5,6,7,8,9].forEach(i=>INOPEN.add('st_'+i));intelRefresh(true)"], start: [], stories: [], people: [], rules: [], errands: [], log: ["nemRemove('all')"], actions: []}),
      ...['identity', 'meta', 'packages', 'day', 'outfit', 'voices', 'bios', 'memories', 'traits', 'actions', 'edit', 'convo', 'texts', 'world'].map(tab => ['npc/u1/' + tab, {}, tab === 'world' ? ["document.querySelector('#cn-p').value='x';connAdd('u1')", "romAdd('u1')"] : tab === 'bios' ? ["designBioModal('u1','Ray Reyes')"] : []]),
      ...['overview', 'settings', 'plugins', 'plugins/hearts', 'plugins/agency', 'omnisight', 'uninstall', 'setup', 'bus', 'npcs'].map(hash => [hash, {}, hash === 'uninstall' ? ['unDo()'] : []]),
      ...tabs('voices', 'vn-vt', {game: [], designed: [], elevenlabs: [], inworld: []}), ...tabs('assets', 'vn-at', {groups: [], packages: [], streets: []}),
      ['plugins/sever', {}, [0, 1, 2, 3].map(i => `document.querySelectorAll('.tabs a')[${i}].click()`)],
      ['phone', {}, ["get=(g=>u=>u==='/api/v1/rollback'?Promise.resolve({pending:{game_now:1,now:'5 окт',max:'6 окт',memories:2,diaries:1,quests:1,visits:1}}):g(u))(get);rbCheck()"]],
      ...['bus', 'calls', 'memory', 'prompts', 'feed'].map(hash => [hash, {}, [], 'de']), ['spawn', {'vn-dbg': 'spawned'}, [], 'de'],
    ];
    const unsent = [], left = [], wide = [], broken = [], pages = new Map();
    const visit = async ([hash, store, does, lang = '']) => {
      const what = [hash, ...Object.values(store), lang].join('/'), cx = await b.newContext({viewport: {width: 1366, height: 900}}), p = await cx.newPage();
      p.on('pageerror', e => broken.push(`${what} ${e}`));
      p.on('dialog', d => { if (!cyr(d.message())) left.push(`${what}: ${d.message()}`); d.dismiss(); });
      p.on('request', r => { if (r.url().endsWith('/api/i18n/translate')) unsent.push(...JSON.parse(r.postData()).strings.filter(s => [...NEW.NAMES, ...listed].some(n => s.includes(n))).map(s => `${what}: ${s}`)); });
      await p.route('**/api/**', async r => {
        const u = new globalThis.URL(r.request().url()).pathname, method = r.request().method();
        if (method === 'GET' && u === '/api/fw/plugins') { const res = await r.fetch(), d = await res.json(); d.forEach(x => { x.enabled = true; if (x.id === 'hearts') x.status = NEW.HEARTS; }); return r.fulfill({json: d}); }
        if (hash === 'overview' && u === '/api/setup') return r.fulfill({json: {done: true}});
        if (lang && u === '/api/fw/debug/status') { const d = await (await r.fetch()).json(); return r.fulfill({json: {...d, spawned: [{kind: 'ped', key: 'nora', name: NEW.NAMES[1], model: 'a_f_y', time: d.time}]}}); }
        if (lang && u.startsWith('/api/i18n')) return r.fulfill({json: {lang, languages: [], dict: {}}});
        const json = method === 'GET' ? NEW.GET[u] ?? NEW.LIKE.find(([re]) => re.test(u))?.[1] : NEW.POST[u];
        if (json !== undefined) return r.fulfill({json});
        return method === 'GET' || u.endsWith('/translate') ? r.continue() : r.fulfill({json: {}});
      });
      await cx.addInitScript(s => { for (const k in s) sessionStorage.setItem(k, s[k]); }, store);
      await p.goto(`${URL}/#${hash}`); await p.waitForTimeout(2000);
      const text = await p.evaluate(() => document.querySelector('.loading-page') ? '' : document.querySelector('#main').innerText.trim());
      if (!text || pages.has(text)) broken.push(`${what} shows ${text ? 'the same as ' + pages.get(text) : 'nothing'}`);
      pages.set(text, what);
      for (const act of lang ? [] : ['', ...does]) {
        if (act) { await p.evaluate(act); await p.waitForTimeout(600); }
        const seen = await english('body', p); await p.waitForTimeout(200);
        left.push(...(await english('body', p)).filter(t => seen.includes(t) && !NEW.OK.test(t)).map(t => `${what}: ${t}`));
        wide.push(...await p.evaluate(() => { const m = document.querySelector('#main'), end = m.getBoundingClientRect().right + 1; return [...m.querySelectorAll('table')].filter(t => t.checkVisibility() && (t.getBoundingClientRect().right > end || m.scrollWidth > m.clientWidth + 1)).map(t => t.innerText.slice(0, 60)); }).then(l => l.map(t => `${what}: ${t}`)));
      }
      await cx.close();
    };
    await Promise.all([1, 2, 3, 4, 5].map(async () => { while (visits.length) await visit(visits.shift()); }));
    check(!left.length, `DASH-84: the new pages in Russian ${JSON.stringify([...new Set(left)])}`);
    check(!broken.length, `DASH-84: the new pages have no errors ${JSON.stringify(broken)}`);
    check(!unsent.length, `DASH-88: no name on the new pages is sent ${JSON.stringify([...new Set(unsent)])}`);
    check(!wide.length, `DASH-89: no table of the new pages is wider than its page ${JSON.stringify([...new Set(wide)])}`);

    const at243 = sent.length, [, NORA, DEX, TINA, PIER, , , ANNEX] = NEW.NAMES, HOME_AT = 'Harbor Flats 7';
    const see = (sel, page = pg) => page.evaluate(q => document.querySelector(q).innerText.replace(/\s+/g, ' '), sel);
    const place = (name, x) => ({propertyId: '', name, address: 'Ocean Beach', district: 'Vice City', kind: 'commercial', residential: false, x: 1, y: 2, z: 3, distance: 30, ownerId: '', ownerName: '', yours: false, businesses: [], ...x});
    const MINE = [place(PIER, {propertyId: 'prop_9', ownerId: 'player', yours: true, previousOwnerId: 'wa_1', previousOwnerName: DEX, distance: 0,
      businesses: [{businessId: 'biz_1', name: ANNEX, category: 'commercial', ownerId: 'wa_2', ownerName: TINA, previousOwnerId: 'player', previousOwnerName: 'You', managerName: NORA}]})];
    const FOUND = [place(HOME_AT, {propertyId: 'prop_8', kind: 'residential', residential: true, ownerId: 'wa_1', ownerName: DEX}), place(ANNEX, {propertyId: 'prop_7'}), place(PIER)];
    let mine = [], set = {json: {}};
    const asks = [], sets = [];
    await pg.route('**/api/v1/ownership/*', r => {
      const u = new globalThis.URL(r.request().url());
      if (r.request().method() === 'POST') { sets.push(r.request().postDataJSON()); return r.fulfill(set); }
      if (u.pathname.endsWith('/mine')) return r.fulfill({json: mine});
      const q = u.searchParams.get('q'); asks.push(q); return r.fulfill({json: FOUND.filter(f => !q || f.name.includes(q))});
    });
    const own = async js => { await pg.evaluate(js); await pg.waitForTimeout(700); };
    const find = q => own(`document.querySelector('#own-q').value=${JSON.stringify(q)};ownFind(false)`);
    const owned = (what, sel = '#emp-box') => russian(what, sel, [HOME_AT], 'DASH-90');
    await open('#plugins/sever'); await own("severGo('own')");
    await owned('the tab of a player who owns nothing'); await owned('the names of the tabs', '#sv-tabs');
    check((await see('#own-box')).includes('Ваше (0)') && await pg.inputValue('#own-q') === '', `DASH-90: a player who owns nothing: ${(await see('#own-box')).slice(-60)}`);
    mine = MINE; await own('ownLoad()'); await owned('an own building with a business in it');
    await find('Nowhere'); await owned('a search with no result');
    await find('Harbor'); await owned('a search by a stored name');
    check(asks.join() === 'Nowhere,Harbor' && (await see('#own-box')).includes(HOME_AT), `DASH-90: the search sends the stored name ${JSON.stringify(asks)}`);
    await own('ownFind(true)'); await owned('the ten nearest places');
    const near = await see('#own-box');
    check([HOME_AT, 'жильё', '98 фт', PIER, 'ещё не в реестре мира'].every(t => near.includes(t)), `DASH-90: a home, a distance and a place outside the registry: ${near}`);
    await own("ownPick('found',0,'building','')"); await owned('the dialog', '#sever-dialog');
    check((await see('#sever-dialog')).includes('Рэй Рейес'), `DASH-90: the dialog lists people by their stored names: ${(await see('#sever-dialog')).slice(0, 300)}`);
    await own("document.querySelector('#own-pq').value='Zzz';ownPickDraw()"); await owned('the dialog with nobody found', '#sever-dialog');
    await own("document.querySelector('#sever-dialog').close()");

    set = {json: {ok: true, message: `Jason now owns the building ${ANNEX}`}};
    await said('Make it mine', new RegExp(`^Здание ${ANNEX}, новый владелец: Jason$`), press('#own-box [onclick^="ownSet(\'found\',1,\'building\'"]'), 'DASH-91');
    set = {json: {ok: true, message: `${DEX} now owns the building ${PIER}`}};
    await said('Give back', new RegExp(`^Здание ${PIER}, новый владелец: ${DEX}$`), press('#own-box [onclick^="ownSet(\'mine\',0,\'building\'"][onclick*="previous"]'), 'DASH-91');
    set = {json: {ok: true, message: `Jason now owns ${PIER}`}};
    await said('Add it to my Enterprises', new RegExp(`^${PIER}, новый владелец: Jason$`), press('#own-box [onclick^="ownSet(\'found\',2,\'business\'"]'), 'DASH-91');
    set = {json: {ok: true, message: `Ray Reyes now owns the building ${HOME_AT}`}};
    await own("ownPick('found',0,'building','')"); await pg.waitForSelector('#own-pl button');
    await said('Choose', new RegExp(`^Здание ${HOME_AT}, новый владелец: Рэй Рейес$`), press('#own-pl [data-id="vn-0001"]'), 'DASH-91');
    check(sets.map(s => [s.what, s.owner, s.name].join()).join('|') === [['building', 'player', ANNEX], ['building', 'previous', PIER], ['business', 'player', PIER], ['building', 'vn-0001', HOME_AT]].map(a => a.join()).join('|'), `DASH-91: what is sent ${JSON.stringify(sets)}`);
    for (const error of ['bad request', 'the World Registry is off (Settings → World Registry)', 'no such property', 'a place (its name and where it is) is needed', `couldn't register ${PIER}`, "that person isn't in the World Registry (or is dead)", `${DEX} is dead`, 'nobody by that id', `couldn't make ${DEX} a full character`,
      'nobody owned it before', 'nobody (alive) owned it before', 'no such business', `${HOME_AT} is a home: there's no business in it (set the building's owner)`, `couldn't make the business record for ${PIER}`]) {
      set = {status: 400, json: {error}};
      const name = [PIER, DEX, HOME_AT].find(n => error.includes(n)) || '';
      await pg.evaluate("ownSet('found',0,'building','','player')"); await pg.waitForTimeout(400);
      const t = await pg.evaluate("document.querySelector('#toast').textContent");
      check(cyr(t) && t.includes(name) && !/[A-Za-z]{2}/.test(t.replace(name, '').replace('ID', '')), `DASH-91: ${error}: ${t}`);
    }

    await own("severGo('places');empLoad()");
    const NOTES = ['added on the dashboard', 'bought for $4,000 (business only; native; transaction tx_1)', 'bought for $85,000 (business and building; ledger; transaction tx_2)'];
    const notes = await pg.evaluate(async notes => {
      EMP.places[0].entries = notes.map(note => ({day: 'Mon', kind: 'acquired', amount: 0, note})); showSeverLedger(EMP.places[0].place);
      await new Promise(r => setTimeout(r, 700)); return [...document.querySelectorAll('#sever-dialog tbody tr')].map(r => [r.cells[1].textContent, r.cells[3].textContent]).reverse();
    }, NOTES);
    check(notes.every(([kind, n]) => cyr(kind) && cyr(n) && !/[A-Za-z]{2}/.test(n.replace(/tx_\d|ViceNet/g, ''))) && notes[1][1].includes('$4,000') && notes[1][1].includes('tx_1') && notes[2][1].includes('$85,000') && notes[2][1].includes('tx_2') && notes[1][1].includes('только бизнес') && notes[2][1].includes('бизнес и здание'), `I18N-48: the notes of the ledger ${JSON.stringify(notes)}`);
    await pg.evaluate("document.querySelector('#sever-dialog').close()");

    asked.length = 0;
    await pg.route('**/api/fw/workplaces', r => r.fulfill({json: {message: 'Saved'}}));
    await own("severDeleteBusiness('Rusty Anchor')"); await pg.unroute('**/api/fw/workplaces');
    check(asked.length === 1 && asked[0].includes('Rusty Anchor') && cyr(asked[0]) && !/[A-Za-z]{2}/.test(asked[0].replace('Rusty Anchor', '')), `DASH-94: the question before a business is deleted: ${asked[0]}`);
    await open('#prompts');
    const [first, second] = await pg.evaluate('_prList.map(p=>p.name)');
    await own(`promptPick(${JSON.stringify(first)})`);
    check(await pg.title() === `${first} · Промпты · ViceNet`, `DASH-94: the title of a prompt: ${await pg.title()}`);
    asked.length = 0;
    await own(`document.querySelector('#pe').dispatchEvent(new Event('input'));promptPick(${JSON.stringify(second)})`);
    check(asked.join() === 'Уйти, не сохранив изменения?', `DASH-94: a changed prompt is left: ${asked}`);
    await open('#world', ['vn-wtab', 'events']);
    for (const [key, want] of [['owned_place_clear_staff', "Send the game's own staff home in places you own"], ['fame_reactions', 'People recognise officials']]) {
      const [label, tip] = await pg.evaluate(k => { const l = document.querySelector(`[onchange*="${k}"]`).closest('label'); return [l.textContent.trim(), l.nextElementSibling.dataset.tip || l.nextElementSibling.title]; }, key);
      check(label === dict[want] && cyr(label) && cyr(tip) && !/[A-Za-z]{2}/.test(tip.replace('ViceNet', '')), `DASH-94: the setting ${key}: ${label}: ${tip}`);
    }

    const get = async u => (await fetch(URL + u)).json(), actors = (await get('/api/v1/world/actors')).filter(a => a.status !== 'dead');
    const made = {};
    for (const [typ, url, idKey, body] of [['property', 'properties', 'propertyId', {name: HOME_AT, propertyType: 'commercial', ownerType: 'individual', access: 'public', district: 'Ocean Beach', x: 1, y: 2}],
      ['territory', 'territories', 'territoryId', {organizationId: (await get('/api/v1/organizations'))[0].organizationId, district: 'Ocean Beach', kind: 'primary', influenceLevel: 50, radius: 200, x: 1, y: 2}]]) {
      await fetch(`${URL}/api/v1/${url}`, {method: 'POST', body: JSON.stringify(body)});
      made[typ] = (await get('/api/v1/' + url))[0][idKey];
    }
    made.organization = (await get('/api/v1/organizations'))[0].organizationId;
    made.government_office = (await get('/api/v1/government/offices'))[0].officeId;
    made.actor = actors.find(a => a.wealthTier !== 'wealthy').actorId;
    made.vehicle_profile = (await get('/api/v1/vehicle-profiles'))[0].profileId;
    await open('#world', ['vn-wtab', 'properties']);
    const form = async (what, js) => {
      await own(js); const left = (await english('#modal')).filter(t => t !== HOME_AT && !(/^[a-z]+([A-Z][a-z]+)*$/.test(t) && !['pick', 'list'].includes(t)) && !(t.startsWith('= ') && !/^= (You|not found)$|\(organization\)/.test(t)));
      check(await pg.isVisible('#modal.show') && !left.length, `DASH-92: ${what} in Russian ${JSON.stringify(left)}`);
      const bad = await pg.evaluate(() => [...document.querySelectorAll('#modal select option,#modal datalist option')].map(o => o.textContent).filter(t => /^You$|\((organization|property|business)\)|\bft\b|registered|_/.test(t)));
      const choices = await pg.evaluate(() => [...document.querySelectorAll('#modal select option')].map(o => o.textContent.trim()));
      check(!bad.length && choices.every(cyr), `DASH-92: the choices of ${what} ${JSON.stringify([...bad, ...choices.filter(t => !cyr(t))].slice(0, 5))}`);
    };
    for (const typ of ['property', 'organization', 'territory', 'vehicle_profile']) await form(`a new ${typ}`, `closeModal();wNew('${typ}')`);
    for (const [typ, id] of Object.entries(made)) await form(`${typ} opened for editing`, `closeModal();wEditId('${typ}','${id}')`);
    const wealth = () => pg.evaluate(() => { const e = document.querySelector('#modal [data-wk=wealthTier]'); return [e.value, e.selectedOptions[0].textContent]; });
    await own(`closeModal();wEditId('actor','${made.actor}')`);
    await pg.selectOption('#modal [data-wk=wealthTier]', 'wealthy', {force: true});
    await own(`wSave('actor','${made.actor}',WREC.actor.findIndex(r=>r.actorId==='${made.actor}'))`); await pg.waitForTimeout(1500);
    const kept = (await get('/api/v1/world/actors/' + made.actor)).wealthTier;
    await pg.reload(); await pg.waitForTimeout(1500); await own(`wEditId('actor','${made.actor}')`);
    check(kept === 'wealthy' && (await wealth()).join() === 'wealthy,богатство', `DASH-92: wealthy is stored in English and shown in Russian: ${kept}, ${await wealth()}`);
    await own('closeModal()');

    const OFFICES = () => ({'Assistant District Attorney (prosecutor)': 0, "District Attorney's Investigator": 0, 'Victim Advocate': 0, Paralegal: 0, 'Clerk of Court': 0, Bailiff: 0, 'Court Reporter': 0});
    const picks = [];
    await pg.route('**/api/v1/quests/generate', r => { picks.push(r.request().postDataJSON().targetActorId); return r.fulfill({json: {title: 'Pier job'}}); });
    for (const [tab, id] of [['test', '#qt-tgt'], ['maker', '#qm-tgt']]) {
      const offices = OFFICES();
      await open('#quests', ['vn-q-tab', tab]);
      const options = await pg.evaluate(q => [...document.querySelectorAll(q + ' option')].map(o => [o.value, o.textContent]), id);
      const justice = options.map(([v, text]) => [actors.find(a => a.actorId === v), text]).filter(([a]) => a && a.occupation);
      const off = justice.filter(([a, text]) => !text.startsWith(a.name + ' (') || !cyr(text) || /[A-Za-z]{2}/.test(text.slice(a.name.length)));
      for (const [a] of justice) if (a.occupation in offices) offices[a.occupation]++;
      check(justice.length > 0 && !off.length && Object.values(offices).every(Boolean), `DASH-93: the offices on ${tab} ${JSON.stringify([offices, off.slice(0, 5).map(x => x[1])])}`);
      const orgs = await pg.evaluate(q => [...document.querySelectorAll(q + ' option')].map(o => o.textContent), id.replace('tgt', 'org'));
      const heads = await pg.evaluate(() => [...document.querySelectorAll('#main optgroup')].map(g => g.label));
      check(heads.length > 0 && heads.every(cyr), `DASH-84: the headings inside the lists on ${tab} ${JSON.stringify([...new Set(heads)])}`);
      check(orgs.some(t => t.endsWith(' (ведомство)')) && !orgs.some(t => /\([a-z_ ]+\)$/.test(t)), `DASH-93: the kinds of organizations on ${tab} ${JSON.stringify(orgs.filter(t => /\([a-z_ ]+\)$/.test(t)))}`);
      await pg.selectOption(id, justice[0][0].actorId, {force: true}); await own(tab === 'test' ? 'qIntel()' : 'qMake()');
      check(picks.pop() === justice[0][0].actorId, `DASH-93: a pick on ${tab} sends the person's id`);
    }
    const named = sent.slice(at243).flatMap(s => JSON.parse(s).strings).filter(s => !UNKNOWN.includes(s) && [...NEW.NAMES, ...listed, HOME_AT].some(n => s.includes(n)));
    check(!named.length, `DASH-95: without a provider no name is sent ${JSON.stringify(named)}`);

    await open('#settings'); await own('infHealth(false)');
    await russian('the routes with no calls yet', '#infh-out', [], 'DASH-84');
    check((await see('#infh-out')).includes(dict['No calls yet.']), 'DASH-84: the routes with no calls yet are shown');
    const RAW = /^[a-z\d_./:-]+( \$)?$|^openrouter · |^no API key|^semantic |\(Ollama\)$|^OpenAI |^Game Master$/;
    for (const hash of ['calls', 'memory', 'prompts', 'conversations']) { await open('#' + hash); const left = (await english('#main')).filter(t => t !== memText && !RAW.test(t)); check(!left.length, `DASH-84: the page ${hash} in Russian ${JSON.stringify(left)}`); }

    await open('#phone', ['vn-ph', 'vn-0001']);
    const SAID = ['at the bar tonight? bring cash', 'Checked: a friend', 'since you left, nothing is the same'];
    const written = await pg.evaluate(async said => {
      const a = said.map((t, i) => { const e = document.createElement(i < 2 ? 'div' : 'p'); e.className = i < 2 ? 'fi' : ''; e.textContent = t; document.querySelector('#main').append(e); return e; });
      await new Promise(r => setTimeout(r, 500)); return a.map(e => e.textContent);
    }, SAID);
    check(written.join() === SAID.join(), `DASH-84: a text somebody wrote is shown as it is ${JSON.stringify(written)}`);

    const longKey = 'Support for the Crime Syndicate mod';
    await pg.goto(URL + '/#plugins'); await pg.waitForTimeout(2500);
    const body = await pg.evaluate('document.body.innerText');
    check(!body.includes(longKey) && !sent.some(s => s.includes(longKey)), 'text over 600 characters translated from the dictionary only');
  } finally {
    if (b) await b.close();
    proc.kill();
    fs.rmSync(work, {recursive: true, force: true});
    fs.rmSync(docs, {recursive: true, force: true});
  }
  check(errs.length === 0, `no page errors ${JSON.stringify(errs)}`);
  process.exit(fails.length ? 1 : 0);
})().catch(e => { console.error(e); process.exit(2); });
