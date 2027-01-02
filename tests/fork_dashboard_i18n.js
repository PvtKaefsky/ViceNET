'use strict';
const {chromium} = require('playwright');
const {spawn} = require('child_process');
const fs = require('fs'), net = require('net'), os = require('os'), path = require('path');

const BIN = path.resolve(process.argv[2]);
const PORT = 18093, URL = `http://127.0.0.1:${PORT}`, WINDOWS = process.platform === 'win32';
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
  const NAMES=['Ray Reyes','Nora Quill','Dex Marlow','Tina Voss','Pier Market','Vance Holdings','Reef Street Crew','Harbor Annex','Shoreline Party','Vice King','Ocean Beach','Harbor Flats 7','Kestrel on the wharf','Ana de la Vega'];
  const [RAY,NORA,DEX,TINA,PIER,VANCE,REEF,ANNEX,PARTY,,OCEAN,HOME_AT,OFFICE]=NAMES;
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
  const mineOf = x => ({propertyId: 'prop_1', district: 'Ocean Beach', businesses: [], ownsBuilding: true, kind: 'commercial', owner: 'Jason', acquiredAt: '2026-10-02', paid: 4000, value: 5000, unrealized: 1000, tenants: [], occupants: [], employees: [], ...x});
  const PORTFOLIO = {items: [mineOf({name: HOME_AT, kind: 'residential', designation: 'Private Residence', valueEstimated: true, ownerOccupied: true, occupants: [NORA]}),
    mineOf({name: ANNEX, designation: 'Investment Property', tenants: [PIER, OFFICE], unrealized: -1000, rentDaily: 300, rentEarned: 900, rentPending: 1250}), mineOf({name: OFFICE, vacant: true, owner: 'the player'}),
    mineOf({name: PIER, ownsBuilding: false, businesses: [OFFICE], manager: NORA, employees: [`${TINA} (Кассир)`], wagesDaily: 90})],
    totals: {properties: 4, value: 15000, cost: 16000, unrealized: -1000, rentDaily: 300, rentEarned: 900, wagesDaily: 90}};
  const SNAP = {chain:'chain_1', every:10, keep:5, pending:'s_2', snapshots:['auto','manual','before_restore'].map((kind,i)=>({id:'s_'+(i+1),at:t,kind,persistent:3,size:2e6})),
    notices:["phone.json can't be read (bad): kept as phone.json.bad","phone.json has a value that can't be read (bad) and can't be copied (no): kept as phone.json","phone.json has a value that can't be read (bad): the rest is loaded, a copy is kept as phone.json.bad","phone.json couldn't be written, it is tried again: disk","phone.json couldn't be written, the one before stays: disk","phone.json was damaged (kept as phone.json.bad) and no snapshot has it: it starts empty","phone.json was damaged (kept as phone.json.bad): the copy from the snapshot of 2026-12-28 20:00 is used","phone.json is damaged: it isn't in the snapshot","no snapshot made: disk","nothing was restored, the save is as it was: the state before couldn't be kept (disk)","the restore failed (disk) and so did going back (disk): the state before is in backup","nothing was restored, the save is as it was: disk","restored the snapshot of 2026-12-28 20:00: 3 persistent people"].map((text,i)=>({at:t,bad:i<12,text}))};
  const EXP = {enabled:false, mood:'still shaken, a bit lonely', affect:{stress:.1,grief:.2,resentment:.3,anxiety:.1,confidence:.5,emotionalFatigue:.2,violenceFamiliarity:.1,dangerSensitivity:.4},
    episodes:[{category:'robbery',subcategory:'betrayal',summary:'Ограбление на пирсе.',meaning:'Not the first time in that car (2 bad ones before this).',endedAt:t,place:PIER,role:'witness',perception:'direct_witness',emotion:'shaken',impact:.5,timesDiscussed:2},{category:'social',summary:`${NORA} didn't follow through.`,role:'told',perception:'told_later',impact:.2},{category:'social',summary:'Разговор.',meaning:`You expected better from ${NORA}.`,role:'told',perception:'told_later',impact:.2}],
    beliefs:[{subject:NORA,dimension:'driving_safety',value:.5,confidence:.7,positive:3,negative:0,text:`you've learned ${NORA} drives safely (from 3 times you were there for yourself)`},{subject:DEX,dimension:'loyalty',value:-.5,confidence:.5,positive:0,negative:1,text:`you've come to feel ${DEX} isn't loyal (from 1 time you were there for yourself)`}],
    traits:{setByHand:true,original:{reckless_driver:40},effective:{reckless_driver:45},development:{reckless_driver:5}},
    pending:[{reactionType:'aftermath',summary:'Ограбление на пирсе.'}], concerns:[{description:`you're still bothered that ${NORA} let you down`,theme:'disappointment',priority:.5}],
    commitments:[{text:'Позвонить',byOther:true,withKey:'p:nora'},{text:'Заехать',byOther:false,withKey:'p:nora'}],
    worldview:[{theme:'people_trustworthy',interpretation:'people mostly come through for you',attitude:.5,confidence:.5,sources:['a']}],
    associations:[{entityType:'place',entityId:'x',name:PIER,theme:'danger',valence:-.5,count:2},{entityType:'person',entityId:'p:nora',name:NORA,theme:'loyalty',valence:.5,count:1}],
    autobiography:{lifeChapters:[{summary:'Глава',episodeIds:['1']}],personalMilestones:[{text:'Веха'}],coreLessons:[{interpretation:'your life is in a good place',confidence:.5},{interpretation:`you've learned ${NORA} drives safely (from 3 times you were there for yourself)`,confidence:.7}]}};
  const dupe = (id,name) => ({propertyId:id,name,owner:DEX,x:1,y:2,z:3,catalogueId:'12',bought:true,ownershipSource:'bought',aliases:[ANNEX],sourceKeys:['k_1'],businesses:[{name:PIER,owner:DEX,manager:NORA,acquired:true}],transactions:[{}]});
  const DUPES = {review:[{reason:'Одно здание?',distanceM:12,conflicts:['Два владельца'],a:dupe('prop_1',ANNEX),b:dupe('prop_2',PIER)}],archived:[{record:{name:PIER,propertyId:'prop_3',owner:DEX},nowName:ANNEX,now:'prop_1'}],unresolvedEmployees:[{name:NORA,workplace:PIER}]};
  const FISH = {active:false,has_key:true,model:'s3-pro',models:['s3-pro'],cloning:true,prefer_bank:true,male:[],female:[],public_male:3,public_female:4,clones:[{sample:'npc/a_1',voice_id:'abc_1'}]};
  return {NAMES, HEARTS, OK: /^(Inworld|Gemini|inworld-tts-2-flash|(Microsoft (David|Zira) Desktop(@pitch=(low|high))?\n?)+|[\w.-]+\/[\w.,/ -]+|UUID|ID|Harbor Office|Jason|Tina|investor2|prop_1 · Ocean Beach|MR|name|isValid|true|type|access|district|kind|radius|models|colors|jurisdiction|designation|tenant|prospect|buyer|host:[a-z]+|[a-z]+([A-Z][a-z]+)+|[\w :·]*\bmymod\b[\w :·]*|oldmod|official|properties|kuruma,|stretch|dashboard \(FR\)|[A-Z][a-z]+[A-Z]\w+( → [A-Z]\w+)*|\d: MeetNPC → GoToLocation|[\w:]+_[\w: →]+|\(\w+_\w+\)|name: "x"|Fish Audio|s3-pro|whisper\.cpp|https?:\/\/[\w.:/]+|[\w-]+\.(bin|prompt)|Florida → Leonida|· npc_say|[\w ]+ didn't follow through\.)$/, GET: {'/api/v1/ownership/portfolio/summary':PORTFOLIO,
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
    '/api/fw/snapshots':SNAP, '/api/voices/fishaudio':FISH, '/api/v1/world/property-identity':DUPES,
  }, POST: {
    '/api/fw/snapshots/create':{persistent:3}, '/api/voices/fishaudio/refresh':{public_male:3,public_female:4}, '/api/voices/test':{seconds:2},
    '/api/fw/prefixes/preview':{enabled:false,context:{Task:'npc_dialogue',NPCName:RAY,IsCompanion:true},tokens:120,budget:100,report:{over_budget:true},matched:[{order:1,name:'Natural Human Dialogue',text:'Speak plainly.',error:'bad template name'}],
      excluded:{'Companion Familiarity':'not for reaction','Contextual Memory Recall':'switched off','Emotional Continuity':'memory_consolidation answers in a fixed format: only prefixes that name it apply','Independent NPC Motivations':'not for the default role','Independent NPC Personality':"not one of the people it's for",'Leonida World Consistency':'not in its groups','Natural Social Boundaries':'companions only'},
      vocabulary:[{text:'Florida',replacement:'Leonida',match_mode:'whole_word',enforcement:'replace'}],messages:[{role:'system',content:"(ViceNet's own instructions for this task)"}]},
    '/api/v1/hangouts/preview':{name:'Meet a friend\'s contact',template:'friend_contact',tier:'casual',eligible:true,organizer:RAY,steps:['CollectParticipants','MeetGroup'],participants:[NORA],newPeopleAllowed:true,notMetYet:[TINA],venues:[{name:PIER,place:'',access:'public',ok:false}],circle:{friends:[NORA],family:[],coworkers:[DEX],organization:[],previous:[TINA],partner:'player',birthday:[NORA]}},
    '/api/v1/business/scenarios/preview':{name:'Returning customer',ok:true,visitors:[RAY],about:DEX,extra:'',noMoneyAtVisit:false},
    '/api/v1/world/events/preview':{ok:true,objectives:3,delivery:'phone offer',plan:{name:'Property viewing',category:'property',giverName:RAY,target:DEX,organizationId:'org_1',agreedPrice:5000,blocks:['MeetNPC','GoToLocation'],candidates:4},properties:[{name:ANNEX,place:'',owner:DEX,access:'private'}]},
  }, LIKE: [
    [/\/npc\/[^/]+\/details$/,{name:RAY,male:true,dob:'1996-02-03',age:33,age_from_dob:30,occupation:'driver'}],[/\/npc\/[^/]+\/history$/,{name:RAY,lines:[{speaker:RAY,text:'Привет',time:t}]}],[/\/npc\/[^/]+\/traits$/,{values:{},written:false,lens:''}],
    [/\/actors\/[^/]+\/connections$/,{bonds:[{name:NORA,vnId:'vn-0002',key:'p:nora',kind:'sibling',label:'сестра'}],relations:[{name:DEX,vnId:'vn-0003',key:'p:dex',level:'Friend',affinity:3.5,dead:true}],noAutoFamily:true,notMetYet:[{first:'Tina',last:'Voss',relation:'cousin',id:'c1',place:PIER,kind:'family'},{first:'Tina',kind:'friend',id:'c2'}],peopleInPower:[{name:DEX,what:'the mayor',actorId:'wa_1'}]}],
    [/\/actors\/[^/]+\/romance$/,{enabled:true,adult:true,withPlayer:'dating',preferences:{by:'bio'},romances:[{withName:NORA,withVnId:'vn-0002',with:'p:nora',label:'engaged',stage:'engaged',active:true,secret:true,startedAt:t,engagedAt:t,marriedAt:t,concern:'Тревога'}],interestInPlayer:5,affinity:3,trust:2,familiarity:9,level:'Friend',livesWith:[NORA],plannedDates:[{template:'dinner_date',status:'planned'}]}],
    [/\/actors\/[^/]+\/world$/,{offices:[{title:'Mayor',jurisdiction:'Vice City',officialVehicleProfile:'official'}],party:PARTY,affiliations:[{organizationId:'org_0',kind:'member',role:'treasurer',affiliationId:'a1',source:'player'}],formerAffiliations:[{organizationId:'org_1',kind:'member',ended:t}],colleagues:[{name:NORA,vnId:'vn-0002',role:'City Council Member',organization:VANCE}],ownership:{companies:[{organizationId:'org_0',name:VANCE,percentageUnspecified:true,buildings:2}],businesses:[{role:'owner',name:PIER,landlords:[{name:DEX}]},{role:'manager',name:ANNEX}]},properties:{total:2,commercial:1,owned:[{name:ANNEX}],managed:[{name:PIER}],occupies:[{name:PIER}]}}],
    [/\/organizations\/[^/]+\/hierarchy$/,{organizationId:'org_0',name:VANCE,type:'corporation',source:'core',leaderId:'wa_1',leaderName:DEX,leaderSource:'player',members:[{name:NORA,vnId:'vn-0002',role:'member',source:'player',actorId:'wa_1'},{name:TINA,dead:true,role:'leader',source:'core'}],subsidiaries:[{name:REEF,type:'street_gang',leaderName:RAY}],activeOwners:[{actorId:'wa_1',name:DEX,percentageUnspecified:true,role:'founder'},{actorId:'wa_2',name:TINA,ownershipBasisPoints:2500}],tenantBusinesses:[{name:PIER,ownerId:'player',managerName:NORA}],sharedOwnerCompanies:[{organizationId:'org_1',name:REEF}]}],
    [/\/organizations\/[^/]+\/properties$/,[{name:ANNEX,ownerId:'org_0'},{name:PIER,managedBy:'x'}]],
    [/\/organizations\/[^/]+\/relationships$/,[{sourceOrganizationId:'org_0',targetOrganizationId:'org_1',relationship:'rival',relationshipValue:-20,source:'core'}]],
    [/\/organizations\/[^/]+\/territories$/,[{district:OCEAN,kind:'primary',influenceLevel:40}]],
    [/\/properties\/nearby$/,[{name:ANNEX,distance:20,ownerName:DEX,managedByName:VANCE}]],
    [/\/actors\/[^/]+\/experiences$/,EXP],
    [/\/api\/calls\/1$/,{id:1,role:'dialogue',kind:'chat',time:t,provider:'x',model:'m',latency_ms:5,priority:0,request:[],prefix:{task:'npc_dialogue',applied_names:['Natural Human Dialogue'],estimated_tokens:120,revision:3,over_budget:true,errors:['bad template name'],excluded:{'Companion Familiarity':'switched off'}}}],
    [/\/phone\/threads\/[^/]+$/,{contact:'vn-0001',name:NAMES.at(-1),messages:[{from:'npc',text:'Привет',time:t}]}],
  ]};
}

(async () => {
  try { await fetch(URL + '/api/i18n'); console.error(`port ${PORT} is in use`); process.exit(2); } catch { }
  if (!WINDOWS) await new Promise(done => net.connect(18095, '127.0.0.1').on('connect', () => { console.error('port 18095 is in use'); process.exit(2); }).on('error', done));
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
      const out = [], roots = [...document.querySelectorAll(sel)]; if (!roots.some(e => e.textContent.trim())) out.push('nothing shown in ' + sel);
      const look = s => { const t = s.trim().replace(new RegExp(names, 'g'), ''); if (/[A-Za-z]{2}/.test(t) && !/[\u0400-\u04FF]/.test(t)) out.push(s.trim()); };
      for (const root of roots) { const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT); let n; while ((n = w.nextNode())) if ((n.parentElement.closest('select') || n.parentElement).checkVisibility() && !n.parentElement.closest('script,style,code,pre,textarea,.noi18n')) look(n.nodeValue); }
      for (const root of roots) for (const e of root.querySelectorAll('[placeholder],[title],[data-tip]')) for (const a of ['placeholder', 'title', 'data-tip']) if (e.checkVisibility() && !e.closest('.noi18n')) look(e.getAttribute(a) || '');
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
    for (const tab of ['people', 'places', 'roles']) { await pg.evaluate(t => { severGo(t); empLoad(); }, tab); await pg.waitForTimeout(800); if (tab === 'people') { await pg.evaluate("EMP_EDIT='p:ana';empDraw()"); await pg.waitForTimeout(500); } await russian('employees ' + tab, '#emp-box', ['guard', 'business:prop_00120']); }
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
      ...tabs('world', 'vn-wtab', {properties: ["wNew('property')", "closeModal();wEdit('property',0)", 'closeModal();wNearby()', 'wDupOpen()'], organizations: ["wNew('organization')", "closeModal();wEdit('organization',0)", "closeModal();wOrg('org_0')"], government: [], politics: ["wAssign('of_1')"], gangs: ['wRel()'], territories: ["wNew('territory')", "closeModal();wDel('territories','ter_1')"], people: ["wResolve('wa_1')"], vehicles: ["wNew('vehicle_profile')"], providers: [], events: ['wevPreview()']}),
      ...tabs('quests', 'vn-q-tab', {hangouts: ['hgPreview()', 'hgFit()'], business: ["bvDetail('plans',0,document.querySelector('tr.clickrow'))", "bvRun('preview')", "bvRemove('v1',0,false)"], maker: ['qmCheck()'], test: [], settings: [], debug: []}),
      ...tabs('spawn', 'vn-dbg', {status: [], ped: [], veh: [], spawned: [], nav: [], ctx: ['attrLook()', 'memElig()', 'memClean(0)', 'prLook()', 'voiceDiag()'], dlg: [], social: [], sit: [], world: [], drive: [], types: []}),
      ...tabs('plugins/intel', 'vn-intel-tab', {now: ["[1,2,3,4,5,6,7,8,9].forEach(i=>INOPEN.add('st_'+i));intelRefresh(true)"], start: [], stories: [], people: [], rules: [], errands: [], log: ["nemRemove('all')"], actions: []}),
      ...['identity', 'meta', 'packages', 'day', 'outfit', 'voices', 'bios', 'memories', 'traits', 'actions', 'edit', 'convo', 'texts', 'world', 'exp'].map(tab => ['npc/u1/' + tab, {}, tab === 'world' ? ["document.querySelector('#cn-p').value='x';connAdd('u1')", "romAdd('u1')"] : tab === 'bios' ? ["designBioModal('u1','Ray Reyes')"] : []]),
      ...['overview', 'settings', 'plugins', 'plugins/hearts', 'plugins/agency', 'omnisight', 'uninstall', 'setup', 'bus', 'npcs'].map(hash => [hash, {}, hash === 'uninstall' ? ['unDo()'] : []]),
      ...tabs('voices', 'vn-vt', {game: [], designed: [], elevenlabs: [], inworld: [], fishaudio: ['faRefresh()', 'faTest()', "toast('Fish Audio is now the voice engine')", "toast('Fish Audio settings saved')"]}), ...tabs('assets', 'vn-at', {groups: [], packages: [], streets: []}),
      ['plugins/sever', {}, [0, 1, 2, 3].map(i => `document.querySelectorAll('.tabs a')[${i}].click()`)],
      ['phone', {}, ["get=(g=>u=>u==='/api/v1/rollback'?Promise.resolve({pending:{game_now:1,now:'5 окт',max:'6 окт',memories:2,diaries:1,quests:1,visits:1}}):g(u))(get);rbCheck()"]],
      ['snapshots', {}, ["snapshotRestore('s_1','28 дек.')", "snapshotMake(document.querySelector('#main button.primary'))", ...['Restore cancelled', 'Will be restored at the next start', 'this save chain has no files yet', 'no such snapshot', "this snapshot can't be read: unexpected file in it: a.json", "this snapshot can't be read: damaged"].map(m => `toast(${JSON.stringify(m)},true)`)]],
      ['whisper', {}, []],
      ['prompts', {}, ['spxEdit(null)', "closeModal();spxEdit(SPX.prefixes[0].id);$('#sx-terms').insertAdjacentHTML('beforeend',spxTermRow())", 'closeModal();spxImportOpen()', "$('#sx-imp').value='x';spxImport()", 'closeModal();spxPreview()', 'spxToggle(SPX.prefixes[0].id,true)', "toast('a prefix needs a name',true)", "toast('Imported 2')"], '', '#spx,#modal'],
      ['feed', {}, ["$('#main').textContent='';feed=[{id:1,kind:'npc_say',time:'2026-12-28T20:00:00Z',text:'Привет',llm:{id:1,job:'NPC',model:'m',ms:1}}];feedModal(1)"], '', '#modal'],
      ...['bus', 'calls', 'memory', 'prompts', 'feed'].map(hash => [hash, {}, [], 'de']), ['spawn', {'vn-dbg': 'spawned'}, [], 'de'],
    ];
    const unsent = [], left = [], wide = [], broken = [], pages = new Map();
    const visit = async ([hash, store, does, lang = '', sel = 'body']) => {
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
        if (Array.isArray(json) && r.request().url().includes('paginate=true')) return r.fulfill({json: {items: json, total: json.length, page: 1, pageSize: 50, totalPages: 1, hasNext: false, hasPrevious: false}});
        if (json !== undefined) return r.fulfill({json});
        return method === 'GET' || u.endsWith('/translate') ? r.continue() : r.fulfill({json: {}});
      });
      await cx.addInitScript(s => { for (const k in s) sessionStorage.setItem(k, s[k]); }, store);
      await p.goto(`${URL}/#${hash}`); await p.waitForTimeout(2000);
      const text = await p.evaluate(() => document.querySelector('.loading-page') ? '' : document.querySelector('#main').innerText.trim());
      if (!text || pages.has(text)) broken.push(`${what} shows ${text ? 'the same as ' + pages.get(text) : 'nothing'}`);
      pages.set(text, what);
      let shown = false;
      for (const act of lang ? [] : ['', ...does]) {
        if (act) { await p.evaluate(act); await p.waitForTimeout(600); }
        const seen = await english(sel, p); await p.waitForTimeout(200);
        shown ||= !seen.includes('nothing shown in ' + sel);
        if (hash === 'npc/u1/exp') left.push(...await p.evaluate(() => [...document.querySelectorAll('#main div[style="max-width:900px"] :is(td,th)')].map(e => e.textContent.trim()).filter(t => /^[a-z]+(_[a-z]+)+$/.test(t))).then(l => l.map(t => `${what}: ${t}`)));
        left.push(...(await english('body', p)).filter(t => seen.includes(t) && !NEW.OK.test(t)).map(t => `${what}: ${t}`));
        wide.push(...await p.evaluate(() => { const m = document.querySelector('#main'), end = m.getBoundingClientRect().right + 1; return [...m.querySelectorAll('table')].filter(t => t.checkVisibility() && (t.getBoundingClientRect().right > end || m.scrollWidth > m.clientWidth + 1)).map(t => t.innerText.slice(0, 60)); }).then(l => l.map(t => `${what}: ${t}`)));
      }
      if (!lang && !shown) left.push(`${what}: nothing shown in ${sel}`);
      await cx.close();
    };
    await Promise.all([1, 2, 3, 4, 5].map(async () => { while (visits.length) await visit(visits.shift()); }));
    check(!left.length, `DASH-84: the new pages in Russian ${JSON.stringify([...new Set(left)])}`);
    check(!broken.length, `DASH-84: the new pages have no errors ${JSON.stringify(broken)}`);
    check(!unsent.length, `DASH-88: no name on the new pages is sent ${JSON.stringify([...new Set(unsent)])}`);
    check(!wide.length, `DASH-89: no table of the new pages is wider than its page ${JSON.stringify([...new Set(wide)])}`);
    for (const [id, pages, what] of [['DASH-101', /^snapshots\//, 'Save Snapshots, its dialog and its notices'], ['DASH-102', /^prompts\/[: ]/, 'the System Prefixes box'],
      ['DASH-103', /^(world\/(properties|organizations)|npc\/u1\/world)\//, 'the duplicate review and the company owners'], ['DASH-104', /^(voices\/fishaudio|npc\/u1\/exp|feed|whisper)\//, 'the other new settings and tabs'], ['DASH-105', /^settings\//, 'the activity settings']]) {
      const at = s => pages.test(s);
      check(!left.some(at), `${id}: ${what} in Russian ${JSON.stringify([...new Set(left.filter(at))])}`);
      check(!unsent.some(at), `${id}: ${what} sends no name ${JSON.stringify([...new Set(unsent.filter(at))])}`);
    }
    {
      const cx = await b.newContext({viewport: {width: 1366, height: 900}}), p = await cx.newPage();
      await p.route(u => ['/api/fw/snapshots', '/api/fw/prefixes/preview'].includes(u.pathname), r => r.fulfill({json: r.request().url().endsWith('snapshots') ? NEW.GET['/api/fw/snapshots'] : {...NEW.POST['/api/fw/prefixes/preview'], matched: [{order: 1, name: 'Natural Human Dialogue', text: 'Memory'}]}}));
      await p.goto(`${URL}/#snapshots`); await p.waitForTimeout(1500);
      const shown = await p.locator('#main').innerText(), english = shown.match(/can't be read|couldn't|was damaged|is damaged|no snapshot made|nothing was restored|the restore failed|restored the snapshot|it's put back/g);
      check(!english && ['автоматически', 'сделан вами', 'перед восстановлением', 'снимок не сделан', 'восстановлен снимок'].every(x => shown.includes(x)), `DASH-101: each kind of snapshot and each notice reads Russian ${JSON.stringify(english)}`);
      await p.goto(`${URL}/#prompts`); await p.waitForTimeout(1500);
      const [terms, text] = await p.evaluate(async () => {
        const wait = () => new Promise(done => setTimeout(done, 500));
        spxEdit(null); $('#sx-terms').insertAdjacentHTML('beforeend', spxTermRow({text: 'Vice', match_mode: 'whole_word', enforcement: 'replace'}));
        await wait();
        const terms = ['.m', '.e'].map(c => { const o = $('#sx-terms ' + c).selectedOptions[0]; return o.value + '=' + o.text; });
        closeModal(); await spxPreview(); await wait();
        return [terms, $('#spx-pv pre').textContent];
      });
      check(terms.join() === 'whole_word=слово целиком,replace=замена' && text === 'Memory', `DASH-102: the values read Russian and stay English, the text of a prefix stays ${JSON.stringify([terms, text])}`);
      await cx.close();
    }

    const at243 = sent.length, [, NORA, DEX, TINA, PIER, , , ANNEX, , , , HOME_AT, OFFICE] = NEW.NAMES;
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
    await pg.route('**/api/v1/ownership/portfolio/summary', r => r.fulfill({json: NEW.GET['/api/v1/ownership/portfolio/summary']}));
    const own = async js => { await pg.evaluate(js); await pg.waitForTimeout(700); };
    const find = q => own(`document.querySelector('#own-q').value=${JSON.stringify(q)};ownFind(false)`);
    const owned = (what, sel = '#emp-box') => russian(what, sel, ['Jason'], 'DASH-90');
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
      await own(js); const left = (await english('#modal')).filter(t => !(/^[a-z]+([A-Z][a-z]+)*$/.test(t) && !['pick', 'list'].includes(t)) && !(t.startsWith('= ') && !/^= (You|not found)$|\(organization\)/.test(t)));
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
    const named = sent.slice(at243).flatMap(s => JSON.parse(s).strings).filter(s => !UNKNOWN.includes(s) && [...NEW.NAMES, ...listed].some(n => s.includes(n)));
    check(!named.length, `DASH-95: without a provider no name is sent ${JSON.stringify(named)}`);

    const at249 = sent.length, TYPED = 'Warehouse';
    const LISTS = [['npcs', {}, '/npclist', 'npcListLoad', '#npc-q', '#npclist', NEW.GET['/api/fw/npclist']],
      ['world', {'vn-wtab': 'properties'}, '/properties', 'wPropLoad', '#wpp-q', '#wprop-list', [HOME_AT, ANNEX].map(name => ({...NEW.GET['/api/v1/properties'][0], name, designation: 'Private Residence', distanceFt: 1234}))],
      ['world', {'vn-wtab': 'people'}, '/actors', 'wPeopleLoad', '#wpe-q', '#wpe-list', NEW.GET['/api/v1/world/actors']]];
    const list = async (lang, [hash, store, end, load, q, box, items]) => {
      const cx = await b.newContext({viewport: {width: 1366, height: 900}}), p = await cx.newPage(), reqs = [], left = [], said = [];
      p.on('pageerror', e => errs.push(String(e)));
      p.on('request', r => { if (r.url().endsWith('/api/i18n/translate')) sent.push(r.postData()); });
      if (lang === 'en') await p.route('**/api/i18n', r => r.fulfill({json: {lang, languages: [], dict: {}}}));
      await p.route(u => u.pathname.endsWith(end) && u.searchParams.has('paginate'), async r => {
        const s = new globalThis.URL(r.request().url()).searchParams, found = items.filter(x => x.name.includes(s.get('q'))), page = +s.get('page'), pageSize = +s.get('pageSize'), total = found.length && 120, totalPages = Math.ceil(total / pageSize) || 1;
        reqs.push([...s].join('&'));
        if (reqs.length === 1) await p.waitForTimeout(1000);
        return r.fulfill({json: s.has('keysOnly') ? {total, keys: items.map(x => x.key)} : {items: found, total, page, pageSize, totalPages, hasNext: page < totalPages, hasPrevious: page > 1}});
      });
      const asks = async does => { const n = reqs.length; await does(); for (let i = 0; i < 200 && reqs.length === n; i++) await p.waitForTimeout(20); };
      const change = (sel, i, value, type = 'change') => asks(() => p.evaluate(([sel, i, value, type]) => { const e = document.querySelectorAll(sel)[i]; e.value = value; e.dispatchEvent(new Event(type)); }, [sel, i, value, type]));
      const click = (sel, i = 0) => p.locator(sel).nth(i).evaluate(e => e.click());
      const look = async () => { await p.waitForSelector(box + ' select', {state: 'attached'}); await p.waitForTimeout(500); if (lang === 'ru') left.push(...(await english('#main', p)).filter(t => !NEW.OK.test(t))); return p.evaluate(sel => document.querySelector(sel).textContent.replace(/\s+/g, ' '), box); };
      await cx.addInitScript(s => { for (const k in s) sessionStorage.setItem(k, s[k]); }, store);
      await asks(() => p.goto(`${URL}/#${hash}`));
      said.push(await look());
      const picks = `#main select[onchange*="${load}()"]`;
      for (const [i, values] of (await p.evaluate(sel => [...document.querySelectorAll(sel)].map(s => [...s.options].map(o => o.value)), picks)).entries()) for (const v of values) await change(picks, i, v);
      const marks = '#main input[onchange^="wppToggle"]', words = `#main input[onchange*="${load}()"]:not([type=checkbox])`;
      for (let i = await p.locator(marks).count(); i--;) await asks(() => click(marks, i));
      for (let i = await p.locator(words).count(); i--;) await change(words, i, 'Ocean Beach');
      await look(); await asks(() => click('#main button[onclick$="render()"]'));
      const cleared = reqs.at(-1) === reqs[0];
      for (const n of [2, 3]) await asks(() => click(`${box} button[onclick="${load}(${n})"]`));
      for (const [i, v] of [[0, '2'], [1, '25']]) await change(box + ' .row:first-child select', i, v);
      for (const name of [items.at(-1).name, 'Zzz']) { await change(q, 0, name, 'input'); said.push(await look()); }
      if (hash === 'npcs') {
        await change(q, 0, '', 'input'); await asks(() => click('[onclick="npcSelMode(true)"]')); await look();
        for (const [does, asksKeys] of [['npcSelAll()', false], ['npcSelAllMatching()', true], ['NPCSEL.clear();npcListRedraw()', false]]) {
          const go = () => click(`[onclick="${does}"]`); await (asksKeys ? asks(go) : go()); await look();
          said.push(await p.evaluate(() => document.querySelector('#npc-selcount').textContent + '|' + document.querySelector('#toast').textContent));
        }
      }
      await cx.close();
      return {reqs: reqs.filter((r, i) => hash !== 'npcs' || r !== reqs[i - 1]), left: [...new Set(left)], said, cleared};
    };
    for (const [l, [ru, en]] of (await Promise.all(LISTS.map(l => Promise.all([list('ru', l), list('en', l)])))).map((r, i) => [LISTS[i], r])) {
      const what = l[2], count = what === '/properties' ? 'Показана недвижимость: 1-50 из 120' : 'Показаны люди: 1-50 из 120';
      check(!ru.left.length, `DASH-96: the list ${what} in Russian ${JSON.stringify(ru.left)}`);
      check([count, 'Страница 1 из 3', 'по 50 на странице', 'Назад', 'Дальше', l[6].at(-1).name].every(t => ru.said[0].includes(t)), `DASH-96: the pages of ${what}: ${ru.said[0].slice(0, 200)}`);
      check(ru.said[1].includes(l[6].at(-1).name) && !l[6].some(x => ru.said[2].includes(x.name)) && cyr(ru.said[2]), `DASH-96: the search of ${what} finds a stored name: ${ru.said[2].slice(-60)}`);
      check(ru.reqs.length > 10 && ru.reqs.join('\n') === en.reqs.join('\n') && ru.cleared, `DASH-96: ${what} asks for the same as in English (${ru.reqs.length} requests, ${en.reqs.length} in English, cleared ${ru.cleared})`);
      if (what === '/npclist') check(ru.said.slice(3).join() === 'выбрано: 2|,выбрано: 2|Выбрано подходящих: 120,|Выбрано подходящих: 120', `DASH-96: the people selected ${JSON.stringify(ru.said.slice(3))}`);
    }

    await pg.setViewportSize({width: 1366, height: 900});
    await open('#plugins/sever'); await own("severGo('own')");
    for (const [f, rows] of [['all', 4], ['residential', 1], ['commercial', 3], ['investment', 0], ['owner', 1], ['vacant', 1], ['staff', 1]]) {
      await own(`{const s=document.querySelector('#own-box select');s.value='${f}';s.onchange()}`);
      await russian(`the portfolio with the filter ${f}`, '#own-box', ['Jason'], 'DASH-97');
      const shown = await pg.evaluate(() => document.querySelectorAll('#own-box td b').length);
      check(shown === rows && (await see('#own-box')).includes('Ничего такого нет.') === !rows, `DASH-97: the filter ${f} shows ${shown}`);
      const [table, main] = await pg.evaluate(() => [document.querySelector('#own-box table').getBoundingClientRect().right, document.querySelector('#main').getBoundingClientRect().right]);
      check(table <= main + 1, `DASH-89: the portfolio with the filter ${f} fits its page: ${table} of ${main}`);
    }
    await own("OWN.pff='all';ownDraw()");
    const portfolio = await see('#own-box'), FACTS = ['Частный дом', '(примерно)', `жильцы: ${NORA}`, `ваш бизнес: ${OFFICE}`, 'игрок', 'без управляющего', 'только бизнес (здание вы арендуете)', '$1,250', '-$1,000', '$15,000', `${PIER}, ${OFFICE}`, HOME_AT, `${TINA} (Кассир)`, 'Изменить'];
    check(FACTS.every(t => portfolio.replace(/[\u00a0\u202f]/g, ',').includes(t)), `DASH-97: the marks, sums and names ${JSON.stringify(FACTS.filter(t => !portfolio.replace(/[\u00a0\u202f]/g, ',').includes(t)))}`);

    const staffed = NEW.GET['/api/fw/employees'], [placeOf] = staffed.places;
    await pg.route('**/api/fw/employees', r => r.fulfill({json: {...staffed, places: [placeOf, {...placeOf, place: HOME_AT, business: null, station: {}}]}}));
    const fired = []; await pg.route('**/api/v1/employees/bulk', r => { fired.push(r.request().postDataJSON()); return r.fulfill({json: {done: 1}}); });
    await open('#plugins/sever'); await own("severGo('places')"); await own('empLoad()');
    await russian('the tab Locations & ledger', '#emp-box', ['biz_1'], 'DASH-98');
    asked.length = 0;
    const dismiss = name => `document.querySelector('[onclick^="plDismissAll"][data-place="${name}"]').click()`;
    await said('a place with no staff', /^Здесь никто не работает$/, dismiss(HOME_AT), 'DASH-98');
    await said('a place with staff', /^Уволено: 1$/, dismiss(PIER), 'DASH-98');
    check(asked.join() === `Уволить всех (1) в месте «${PIER}»?` && fired.length === 1 && fired[0].keys.join() === 'p:nora', `DASH-98: the question before all staff go: ${asked}`);

    const region = (id, label, x) => ({id, label, floorId: 'z15', interiorId: 777, minZ: 13.4, maxZ: 16.6, corners: 4, polygon: [{x: 0, y: 0}, {x: 6, y: 0}, {x: 6, y: 5}], anchors: [{x: 1, y: 1}], scenarioPoints: [{x: 2, y: 2}], checked: true, outlineOK: true, ...x});
    const native = (status, x) => ({status, count: 0, max: 10, floors: 0, interiors: 0, validated: 0, manual: false, ...x});
    const NONE = {key: 'place:x', recorded: false}, DRAFT = {key: 'place:x', recorded: true, ready: false, recording: 'r1', draftCorners: 2, floors: 1, interiors: [777], regions: [region('r1', 'Floor 1', {corners: 0, polygon: [], anchors: [], checked: false, outlineOK: false})], native: native('no positions yet: stand in the place while the game\'s staff are there'), premises: {mode: 'interior'}};
    const FULL249 = {...DRAFT, ready: true, recording: '', draftCorners: 0, floors: 3, anchors: 3, scenarioPoints: 3, confinedBy: 'manual', regions: [region('r1', 'Floor 1'), region('r2', 'Room 2'), region('r3', TYPED)], premises: {mode: 'interior', entrance: {x: 1, y: 1, z: 1}},
      native: native('recorded, but Manual boundaries is chosen', {count: 3, floors: 2, interiors: 1, validated: 2, manual: true, lastObserved: '2026-12-28 20:00'}),
      employees: [{key: 'a', name: NORA, role: 'Кассир', region: 'r1', now: 'r1', x: 1, y: 1}, {key: 'b', name: OFFICE, role: 'Кассир', region: 'r3', now: 'outside'}, {key: 'c', name: DEX, role: 'Кассир', region: '', now: 'stairs'}, {key: 'd', name: TINA, role: 'Кассир', region: ''}]};
    let premises = NONE, answer; const puts = [];
    await pg.route('**/api/v1/world/premises?*', r => r.fulfill({json: premises}));
    await pg.route('**/api/v1/world/businesses/*/premises{,/*}', r => { if (r.request().method() !== 'PUT') return r.fulfill(answer); puts.push(r.request().postDataJSON()); return r.fulfill({json: premises}); });
    for (const [what, st] of [['nothing recorded', NONE], ['an outline being recorded', DRAFT], ['spots still being checked', {...DRAFT, recording: ''}], ['automatic placement', {...DRAFT, native: native('automatic placement'), confinedBy: 'automatic'}], ['floors, positions and staff', FULL249]]) {
      premises = st; await own(`premOpen(${JSON.stringify(HOME_AT)})`);
      await russian(`the window with ${what}`, '#modal', [TYPED, 'r1'], 'DASH-98');
      check((await see('#modal')).includes(HOME_AT) && await pg.isVisible('#modal.show'), `DASH-98: the window with ${what} names the place`);
    }
    const labels = () => pg.evaluate(() => [[...document.querySelectorAll('#modal .prem-lab')].map(x => x.value).join(), [...document.querySelectorAll('#modal .prem-emp')][0].textContent]);
    const [inputs, floorChoices] = await labels();
    check(inputs === `Этаж 1,Комната 2,${TYPED}` && floorChoices === `Все этажиЭтаж 1Комната 2${TYPED}`, `I18N-52: the labels ${inputs}, ${floorChoices}`);
    const window249 = await see('#modal');
    check([NORA, OFFICE, DEX, TINA, 'снаружи', 'лестница'].every(t => window249.includes(t)), `DASH-98: the people in the window: ${window249.slice(-300)}`);
    await own(`document.querySelectorAll('#modal .prem-lab')[1].value='Kitchen'`); await own('premSave()');
    check(JSON.stringify(puts[0].labels) === JSON.stringify({r1: 'Floor 1', r2: 'Kitchen', r3: TYPED}) && (await labels())[0] === inputs, `I18N-52: the labels saved ${JSON.stringify(puts[0])}, then shown: ${(await labels())[0]}`);

    await pg.route('**/api/v1/world/businesses/*/premises', r => r.fulfill({status: 400, json: {error: 'an outline needs at least 3 corners'}}), {times: 1});
    await own('premSave()');
    check((await labels())[0] === inputs, `I18N-52: the labels after a save that failed: ${(await labels())[0]}`);

    const does = (status, text, js, want) => { answer = {status, json: status === 200 ? {message: text, status: premises} : {error: text}}; return said(text.slice(0, 40), want, js, 'I18N-52'); };
    const plain = new RegExp(`^(?=.*[а-я])(?!.*[A-Za-z]{2}).+$`);
    for (const lab of ['Floor 1', TYPED]) {
      const shown = lab === TYPED ? TYPED : 'Этаж 1';
      await does(200, `${lab} started (interior 777, at this height). Walk to each corner of the business's own floor space and press Record boundary point at each, then Complete boundary.`, "premDo('add_floor')", new RegExp(`^«${shown}»: запись начата \\(помещение 777, на этой высоте\\)[^A-Za-z]+$`));
      await does(200, `${lab}'s outline is kept (4 corners). Spots to stand in it are checked with the game now, while you're here.`, "premDo('complete_boundary')", new RegExp(`^Контур «${shown}» сохранён \\(углов: 4\\)[^A-Za-z]+$`));
      await does(400, `you're in ${lab} already: go to the other floor or room first`, "premDo('add_floor')", new RegExp(`^«${shown}»[^A-Za-z]+$`));
      await does(400, `you're not on ${lab} (another floor or interior): go back to it`, "premDo('boundary_point')", new RegExp(`^«${shown}»[^A-Za-z]+$`));
    }
    await does(200, "3 new position(s) kept from the game's staff here", "premNative('record')", /^[^A-Za-z]*3[^A-Za-z]*$/);
    await does(400, `stand inside ${HOME_AT} (a place of yours) while the game's staff are there`, "premNative('record')", new RegExp(`^[^A-Za-z]+«${HOME_AT}»[^A-Za-z]+$`));
    await does(400, `nothing recorded for ${HOME_AT} yet`, "premNative('auto')", new RegExp(`^[^A-Za-z]+«${HOME_AT}»[^A-Za-z]+$`));
    await does(400, 'an outline needs at least 3 corners', "premDo('complete_boundary')", plain);
    asked.length = 0;
    await does(200, 'Premises cleared.', "premDo('reset')", plain);
    await does(200, "Automatic positions cleared: learned again from the game's staff next time", "premNative('clear')", plain);
    check(asked.join() === 'Удалить записанные здесь границы?,Забыть здешние автоматические места?', `DASH-98: the questions of the window: ${asked}`);
    await own('closeModal()');

    const picked = [{id: 'wa_7', name: NORA}, {id: 'prop_7', name: OFFICE, distanceFt: 1234}, {id: 'wa_8', name: HOME_AT}];
    await pg.route('**/api/v1/world/choices/search?*', r => r.fulfill({json: r.request().url().includes('src=owners') ? [...picked, {id: 'org_7', name: `${ANNEX} (organization)`}] : picked}));
    const picksOne = async (what, sel, id) => {
      await pg.fill(sel, 'Quill'); await pg.waitForTimeout(700);
      const options = await pg.evaluate(s => [...document.querySelector(s).list.options].map(o => o.textContent), sel);
      await pg.fill(sel, 'wa_7'); await pg.waitForTimeout(700);
      const under = await pg.evaluate(s => document.querySelector(s).parentNode.querySelector('.wname').textContent, sel);
      check(options[0] === NORA && options[1].startsWith(`${OFFICE} · 1`) && options[1].endsWith(' фт') && options[2] === HOME_AT && (options[3] ?? '') === (sel.includes('ownerId') ? `${ANNEX} (организация)` : '') && under === `= ${NORA}`, `${id}: ${what} finds names as stored ${JSON.stringify([options, under])}`);
    };
    const ends = ['failed', 'abandoned', 'expired'].map(x => `the job ${x}: no positive follow-up`).concat('the player was interested at the asking price', 'not a meaningful job (nothing much happened in it)', 'no follow-up this time (the roll)', 'nobody else was in it to follow up with', 'the agreement expired');
    await pg.route('**/api/v1/world/followups*', r => r.fulfill({json: ends.map((why, i) => ({parentQuestId: `quest_${i}`, templateId: '', status: ['none', 'dropped', 'eligible', 'offered'][i % 4], why}))}));
    for (const [group, name] of [['', 'Все события'], ['landlord', 'Арендодатель'], ['meeting', 'Встречи в ваших местах']]) {
      await pg.evaluate(g => sessionStorage.setItem('vn-wev-f', g), group); await open('#world', ['vn-wtab', 'events']);
      check((await see('#main .pill.good')) === name, `DASH-99: the group ${group}: ${await see('#main .pill.good')}`);
      const left = (await english('#main')).filter(t => !NEW.OK.test(t) && !UNKNOWN.includes(t));
      check(!left.length && (await see('#main')).includes(dict['the agreement expired']), `DASH-99: the events ${group} in Russian ${JSON.stringify(left)}`);
    }
    await pg.unroute('**/api/v1/world/followups*');
    await pg.evaluate(() => sessionStorage.removeItem('vn-wev-f'));
    for (const sel of ['#wev-a', '#wev-p']) await picksOne(`the field ${sel}`, sel, 'DASH-99');
    const events = await see('#main'), secured = await pg.evaluate(() => [...document.querySelector('[onchange*="owned_place_security"]').options].map(o => o.textContent));
    check(events.includes('Охрана в ваших местах') && secured.length === 2 && secured.every(t => cyr(t) && !/[A-Za-z]{2}/.test(t)) && events.includes(dict['Buildings nobody registered become private residences']), `DASH-99: the security and the buildings nobody registered: ${secured}`);
    await open('#quests', ['vn-q-tab', 'settings']);
    check((await see('#main')).includes('Доставок не больше (%)'), 'DASH-99: the limit of deliveries');
    await russian('the settings of the missions', '#main', [], 'DASH-99');

    await open('#world', ['vn-wtab', 'properties']); await own(`wEditId('property','${made.property}')`);
    await russian("a property's form", '#modal', ['name', 'access', 'district', ...await pg.evaluate("W_EDIT.property")], 'DASH-99');
    const used = () => pg.evaluate(() => { const e = document.querySelector('#modal [data-wk=designation]'); return [e.selectedOptions[0].textContent, ...[...e.options].slice(1).map(o => o.textContent)]; });
    const kinds = (await used()).slice(1);
    check(kinds.length === 12 && kinds.every(t => cyr(t) && !/[A-Za-z]/.test(t)), `DASH-99: the 12 designations ${JSON.stringify(kinds)}`);
    await picksOne('the owner of a property', '#modal [data-wk=ownerId]', 'DASH-100'); await pg.fill('#modal [data-wk=ownerId]', '');
    await pg.selectOption('#modal [data-wk=designation]', 'Private Residence', {force: true});
    await own(`wSave('property','${made.property}',WREC.property.findIndex(r=>r.propertyId==='${made.property}'))`); await pg.waitForTimeout(1500);
    const usedAs = (await get('/api/v1/properties/' + made.property)).designation;
    await pg.reload(); await pg.waitForTimeout(1500); await own(`wEditId('property','${made.property}')`);
    check(usedAs === 'Private Residence' && (await used())[0] === 'Частный дом', `DASH-99: Private Residence is stored in English and shown in Russian: ${usedAs}, ${(await used())[0]}`);
    await own('closeModal()'); await pg.setViewportSize({width: 1280, height: 900});
    const named249 = sent.slice(at249).flatMap(s => JSON.parse(s).strings).filter(s => !UNKNOWN.includes(s) && [...NEW.NAMES, ...listed].some(n => s.includes(n)));
    check(!named249.length, `DASH-100: without a provider no name is sent ${JSON.stringify([...new Set(named249)])}`);

    await open('#settings'); await own('infHealth(false)');
    await russian('the routes with no calls yet', '#infh-out', [], 'DASH-84');
    check((await see('#infh-out')).includes(dict['No calls yet.']), 'DASH-84: the routes with no calls yet are shown');
    const RAW = /^[a-z\d_./:-]+( \$)?$|^openrouter · |^no API key|^semantic |\(Ollama\)$|^OpenAI |^Game Master$/;
    for (const hash of ['calls', 'memory', 'prompts', 'conversations']) { await open('#' + hash); const left = (await english('#main')).filter(t => t !== memText && !RAW.test(t)); check(!left.length, `DASH-84: the page ${hash} in Russian ${JSON.stringify(left)}`); }
    for (const hash of ['calls', 'memory']) {
      await open('#' + hash);
      const from = sent.length, text = `Ray Reyes waits by the ${hash} door`;
      await pg.evaluate(t => document.querySelector('#main').insertAdjacentHTML('beforeend', `<div class="card">${t}</div>`), text);
      await pg.waitForTimeout(2000);
      check(!sent.slice(from).some(s => s.includes(' door')), `DASH-84: on #${hash} a card with a name doesn't go to the translator`);
    }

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

    {
      const FOCUS = ['Names in the focus menu', "Under Greet and Taunt, the name ViceNet has for them instead of the game's own word (Dancer)."];
      const FOCUS_HELP = "Under Greet and Taunt the game writes its own word for people it has no name for, such as Dancer. With this on, it is the name ViceNet gave them, whether or not they have told you. Characters of the story keep the game's own.";
      if (WINDOWS) console.log('skip I18N-57: on Windows the game link is a named pipe, which a running game uses');
      else {
        const rows = await new Promise((done, fail) => {
          let buf = '';
          const end = rows => { clearTimeout(limit); game.destroy(); done(rows); };
          const game = net.connect(18095, '127.0.0.1', () => game.write('{"t":"hello"}\n'));
          const limit = setTimeout(end, 10000, []);
          game.setEncoding('utf8').on('error', fail).on('data', d => {
            const line = (buf += d).split('\n').slice(0, -1).find(l => l.startsWith('APPSET\t'));
            if (line) end(line.slice(7).split('\x1D').map(r => r.split('\x1F')));
          });
        });
        const [, tab, , label, , , , , , , desc] = rows.find(r => r[0] === 'focus_names') || [];
        check(tab === dict.Companions && label === dict[FOCUS[0]] && desc === dict[FOCUS[1]] && [tab, label, desc].every(cyr),
          `I18N-57: the setting for names in the focus menu in the game ${JSON.stringify([tab, label, desc])}`);
      }

      await open('#settings');
      const setting = await pg.evaluate(() => { const row = document.querySelector('[data-s=focus_names]').closest('.sctl').previousElementSibling; return [row.firstChild.textContent.trim(), row.querySelector('.sdesc').textContent.trim()]; });
      check(setting[0] === dict[FOCUS[0]] && setting[1] === dict[FOCUS_HELP] && setting.every(cyr), `DASH-106: the setting and its help ${JSON.stringify(setting)}`);

      const pair = (propertyId, name) => ({propertyId, name, x: 1, y: 2, z: 3});
      await pg.route('**/api/v1/world/property-identity', r => r.fulfill({json: {review: [{reason: 'Одно здание?', distanceM: 12, a: pair('mod_dock', 'Warehouse'), b: pair('prop_00002', 'Tequesta Pier (Annex 2)')}]}}));
      await open('#world', ['vn-wtab', 'properties']);
      await pg.evaluate('wDupOpen()'); await pg.waitForTimeout(700);
      const keep = await pg.evaluate(() => [...document.querySelectorAll('#modal button[onclick*="same"]')].map(e => e.textContent));
      check(keep.join('|') === 'Одно место: оставить запись и владение «Warehouse» (mod_dock)|Одно место: оставить запись и владение «Tequesta Pier (Annex 2)» (prop_00002)', `DASH-106: the buttons that keep one record ${JSON.stringify(keep)}`);

      const add = async () => {
        await pg.evaluate(() => wNew('property')); await pg.waitForTimeout(700);
        await pg.evaluate(() => { for (const [k, v] of [['name', 'Warehouse'], ['x', 900], ['y', 900]]) document.querySelector(`#modal [data-wk=${k}]`).value = v; return wCreate('property'); });
        await pg.waitForTimeout(700);
        return pg.locator('#toast').textContent();
      };
      await add();
      const registered = (await get('/api/v1/properties')).filter(x => x.name === 'Warehouse');
      const refusal = await add();
      check(registered.length === 1 && refusal === `Это место уже в реестре: «Warehouse» (${registered[0].propertyId}). Измените эту запись в списке`, `DASH-106: the refusal to add a registered place again ${JSON.stringify(refusal)}`);
    }
    {
      const now = new Date().toISOString(), NORA = NEW.NAMES[1], PIER = NEW.NAMES[4], ME = NEW.GET['/api/fw/npc'];
      const get = async u => (await fetch(URL + u)).json();
      const look = async (hash, gets, {store = {}, acts = [''], sel = '#main', ok = []} = {}) => {
        const cx = await b.newContext({viewport: {width: 1366, height: 900}}), p = await cx.newPage(), left = [], asked = [];
        p.on('pageerror', e => errs.push(`${hash} ${e}`));
        p.on('request', r => { if (r.url().endsWith('/api/i18n/translate')) asked.push(...JSON.parse(r.postData()).strings); });
        await p.route('**/api/**', r => { const u = new globalThis.URL(r.request().url()).pathname, json = r.request().method() === 'GET' ? gets[u] ?? NEW.LIKE.find(([re]) => re.test(u))?.[1] : undefined; return json === undefined ? r.continue() : r.fulfill({json}); });
        await cx.addInitScript(s => { for (const k in s) sessionStorage.setItem(k, s[k]); }, store);
        await p.goto(`${URL}/#${hash}`); await p.waitForTimeout(2000);
        for (const act of acts) { if (act) { await p.evaluate(act); await p.waitForTimeout(900); } left.push(...await english(sel, p)); }
        const text = await p.evaluate(q => document.querySelector(q).innerText, sel);
        await cx.close();
        return {left: [...new Set(left)].filter(t => !ok.includes(t)), asked, text};
      };
      const clean = (id, what, r, kept = []) => {
        const paid = r.asked.filter(s => kept.some(k => s.includes(k)));
        check(!r.left.length && !paid.length, `${id}: ${what} in Russian ${JSON.stringify(r.left)}, names sent ${JSON.stringify(paid)}`);
      };

      await open('#settings');
      const KEYS = ['game_speech_recognition_mode', 'native_speech_subtitles', 'native_speech_speaker_names', 'native_speech_show_recipients', 'native_speech_skip_game_subtitled', 'native_speech_record_conversations', 'native_speech_reactions', 'native_speech_living_experience', 'native_speech_scripted_context', 'native_speech_cutscene_context', 'native_speech_diagnostics', 'transcribe_vanilla', 'auto_assign_workplaces', 'companion_sandbox_return_ft', 'companion_mingle_duration_min', 'companion_activity_radius_m', 'companion_activity_max_conversation_lines', 'companion_activity_target_cooldown_s', 'companion_activity_decision_interval_s', 'companion_activity_auto_initiate'];
      const rows = await pg.evaluate(keys => keys.map(k => { const c = document.querySelector(`[data-t=${k}],[data-n=${k}],[data-s=${k}]`), d = c.closest('.kv>*').previousElementSibling; return [k, d.firstChild.nodeValue.trim(), d.querySelector('.sdesc')?.textContent.trim() ?? '', ...[...c.options ?? []].map(o => o.text)]; }), KEYS);
      const plain = rows.flatMap(([k, ...texts]) => texts.filter(t => t && !cyr(t)).map(t => `${k}: ${t}`));
      check(!plain.length && rows.find(r => r[0] === KEYS[0]).length === 7 && rows.find(r => r[0] === 'native_speech_scripted_context').length === 6, `DASH-107: the settings for game speech and people in Russian ${JSON.stringify(plain)}`);

      const mode = async () => (await get('/api/settings')).game_speech_recognition_mode;
      const before = await mode();
      await pg.evaluate(v => { document.querySelector('[data-t=game_speech_recognition_mode]').value = v; return saveSettings(); }, 'hybrid'); await pg.waitForTimeout(700);
      const saved = await mode();
      check(saved === 'hybrid', `DASH-107: a save on the Russian page keeps the value hybrid ${JSON.stringify(saved)}`);
      await pg.evaluate(v => { document.querySelector('[data-t=game_speech_recognition_mode]').value = v; return saveSettings(); }, before); await pg.waitForTimeout(700);

      const WHY = ["the game module wasn't found", "the game module's header isn't readable", 'the game module is smaller than expected', 'not game build 1.0.2.1', 'VISE is older than ABI 1.6 (no game function hooks)', 'VISE reports no hooks capability', "switched off in ViceNet's settings", 'not available',
        ...['the speech function', 'the subtitle function'].flatMap(f => [`${f} doesn't start with the expected bytes (another game build?)`, `${f} can't be hooked (VISE refused it)`, `${f} is already hooked by another plugin`, `${f} couldn't be hooked by VISE`])];
      const STATES = ['off', "off (Log the game's own NPC lines is off)", 'off (Settings → Game audio → Game dialogue recognition)',
        ...['native', 'hybrid'].flatMap(m => [`${m}: waiting for the game`, `${m}: waiting for ViceNet.asi (an older ViceNet.asi doesn't support it)`, `${m}: on (spoken lines)`, `${m}: on (subtitles)`, `${m}: on (spoken lines + subtitles)`, `${m}: on (subtitles); the speech hook read bad memory 16 times and switched itself off`, `${m}: on (spoken lines); the subtitle hook read bad memory 16 times and switched itself off`]),
        ...WHY.map(w => `native: not available: ${w} (choose Legacy Whisper to write lines down from the audio instead)`),
        ...['off (Settings → Game audio → Write down what game lines say)', "off (Log the game's own NPC lines is off)", 'needs Windows', 'no speech-to-text provider (Voice input page / Whisper page)', "local Whisper isn't running (Whisper page)", 'the speech-to-text provider has no API key', "game audio capture isn't running (it needs Windows 10 2004+; see the log)", 'on'].map(w => `legacy speech-to-text (${w})`)];
      const state = await get('/api/state'), status = [];
      const cx = await b.newContext({viewport: {width: 1366, height: 900}}), sp = await cx.newPage();
      sp.on('pageerror', e => errs.push(`settings ${e}`));
      let vanilla_text = STATES[0];
      await sp.route('**/api/state', r => r.fulfill({json: {...state, vanilla_text}}));
      await sp.goto(`${URL}/#settings`); await sp.waitForTimeout(2000);
      for (vanilla_text of STATES) {
        await sp.evaluate(() => { document.querySelector('#vt-st').textContent = ''; render(); });
        await sp.waitForFunction(() => document.querySelector('#vt-st')?.textContent, null, {timeout: 8000}).catch(() => {});
        await sp.waitForTimeout(100);
        await sp.evaluate(() => { for (let e = document.querySelector('#vt-st'); e && e !== document.body; e = e.parentElement) e.style.display = 'block'; });
        status.push(...(await english('#vt-st', sp)).map(t => `${vanilla_text} -> ${t}`));
        const words = (await sp.evaluate(() => document.querySelector('#vt-st').textContent)).replace(/ViceNet(\.asi)?|VISE|ABI|Whisper|Windows|NPC|API|dBFS/g, '').match(/\b[A-Za-z]{2,}\b/g);
        if (words) status.push(`${vanilla_text} -> left ${words.join(' ')}`);
      }
      await cx.close();
      check(!status.length, `DASH-107: the status line of recognition in each state in Russian ${JSON.stringify(status)}`);

      clean('DASH-108', 'the role cards', await look('providers', {}, {ok: ['OpenRouter', 'OpenAI', 'Groq', 'DeepSeek', 'NVIDIA NIM', 'NanoGPT', 'Meta', 'Game Master', 'OpenRouter Decisions API', ...await pg.evaluate(async () => { location.hash = '#providers'; await new Promise(r => setTimeout(r, 1500)); return [...document.querySelectorAll('#main [placeholder^="{"]')].map(e => e.getAttribute('placeholder').trim()); })]}));

      const WALK = 'Walk the boardwalk', CREW = 'Kestrel Crew';
      const hangouts = {templates: [], plans: [{name: 'Ray Reyes', text: WALK, status: 'proposed', when: '21:00', by_text: true, created: now}, {name: NORA, activity: '', status: 'planning', when: '22:00', created: now}]};
      const visit = {Place: PIER, Day: '2026-10-05', Time: '21:00', Visitors: ['Ray Reyes'], UID: 'v1', State: 'planned', Live: {stage: 'Spawning Visitors', elapsed_s: 5, spawned: 1, required: 2, vehicles_made: 0, vehicles_wanted: 1, selected_outcome: 'accept'}};
      const STOCK = {Group: 'two plainclothes detectives', Purpose: `they got a tip about what goes on at ${PIER} and want to ask some questions`};
      const WAITS = ["the game isn't sending its state (paused, loading, or in a cutscene)", "the leader isn't in the game (not streamed in yet)", 'the leader is down', 'no visitor could be made yet', 'their walk to you stopped (no walk): asked again', "not interactive after 60 s: the visitors haven't reached you", 'not interactive after 60 s: the leader is 12 m away (walk: none )'];
      const visits = {places: [PIER], history: [{day: '2026-10-04', place: PIER, group: 'a rival crew', kind: 'rival_crew', purpose: `a routine inspection of ${PIER}`, outcome: '(going on now)', uid: 'h1'}], consequences: [], visits: [], plans: [{...visit, Group: CREW, Scenario: 'returning_customer', State: 'called'}, {...visit, Visitors: [], UID: 'v2', Live: null},
        ...WAITS.map((waiting, i) => ({...visit, ...STOCK, UID: `w${i}`, State: 'going on', Live: {...visit.Live, waiting}}))]};
      const mission = (n, status) => ({...job(n, status), objectives: []});
      const offered = {'/api/v1/hangouts': hangouts, '/api/v1/business/visit-log': visits, '/api/v1/quests': [mission(8, 'pending'), mission(9, 'in_progress')]};
      const none = {'/api/v1/quests': [], '/api/v1/hangouts': {templates: [], plans: []}, '/api/v1/business/visit-log': {plans: [], history: [], consequences: []}};
      for (const tab of ['active', 'offers', 'business']) {
        const full = await look('quests', offered, {store: {'vn-q-tab': tab}, ok: [WALK, '(rival_crew)']});
        if (tab === 'active') check(!/\b(no walk|none)\b/.test(full.text), `DASH-109: no English walk state is left ${JSON.stringify(full.text)}`);
        if (tab !== 'business') check(full.text.includes('Задание'), `DASH-109: the tab ${tab} marks a mission ${JSON.stringify(full.text)}`);
        clean('DASH-109', `the tab ${tab} with one of each`, full, [WALK, CREW, PIER]);
        if (tab === 'active') check(full.text.includes(`${CREW} в ${PIER}`) && full.text.includes(`Гости в ${PIER}`) && full.text.includes(`двое детективов в штатском в ${PIER}`), `DASH-109: visitors and their place keep their names ${JSON.stringify(full.text)}`);
        if (tab === 'offers') check(full.text.includes(WALK), `DASH-109: an offer keeps its title ${JSON.stringify(full.text)}`);
        clean('DASH-109', `the tab ${tab} with nothing`, await look('quests', none, {store: {'vn-q-tab': tab}}));
      }

      clean('DASH-110', 'a person with no phone and no workplace', await look('npc/u1/identity', {'/api/fw/npc': ME}, {ok: ['UUID']}), ['Ray Reyes']);
      const STREET = 'Reef Street 12', AT_STREET = {...ME.record, bio: {...ME.record.bio, address: {...ME.record.bio.address, text: STREET}}};
      const JOB = `bartender at ${NEW.NAMES[5]}`;
      for (const [role, source] of [['worker', 'their usual day'], ['worker', 'works for you'], ['worker', 'seen working there'], ['worker', 'you gave them this workplace'], ['owner', 'the owner'], ['manager', 'the manager']])
        clean('DASH-110', `a workplace from "${source}"`, await look('npc/u1/identity', {'/api/fw/npc': {...ME, record: AT_STREET, info: {...ME.info, occupation: JOB, pedType: 'CIVMALE'}, work: {name: PIER, address: 'Ocean Beach', role, source}}}, {ok: ['UUID', STREET, JOB]}), ['Ray Reyes', PIER, 'Ocean Beach', STREET, NEW.NAMES[5]]);

      const LOGS = ["ViceNet.exe's own log (this run)", "VISE's log: ViceNet.asi's lines (the game side)", 'session log: everything, readable', 'who said what', 'every AI call in full', 'the settings at start (keys removed)'];
      const files = LOGS.map((what, i) => ({where: 'logs', name: i ? `part_${i}.log` : 'ViceNet.log', size: i ? 2097152 : 100, modified: now, what}));
      for (const [what, list] of [['several log files', files], ['no log file', []]])
        clean('DASH-111', `the log page with ${what}`, await look('log', {'/api/v1/logs': {folder: 'C:\\Logs', session: 'session_1', program_folder: 'C:\\ViceNet', files: list}}, {ok: [') · ViceNet.exe:', 'ViceNet.log', ...files.slice(1).map(f => f.name)]}), ['.log', 'C:\\']);

      clean('DASH-112', 'the staff tabs with their counts, after a second load', await look('plugins/sever', {}, {acts: ['', 'empLoad()'], sel: '#sv-tabs'}));

      const line = (id, who, extra) => ({id, kind: 'vanilla', time: '21:00:00', who, text: '"Привет" [game line, ambient]', ...extra});
      const lines = [line(1, 'TV / radio'), line(2, 'someone (not placed)'), line(3, 'M_Y_COP (not placed)'), line(4, 'someone (not placed) → Ray Reyes'), line(5, 'Ray Reyes', {kind: 'emote', text: 'Привет', data: {search: true}})];
      const feed = await look('feed', {'/api/feed': lines}, {sel: '#feedlist'});
      clean('DASH-113', 'who spoke on the Live Feed', feed, ['Привет', 'M_Y_COP']);
      check(['ТВ / радио', 'кто-то (без привязки)', 'M_Y_COP (без привязки)', 'ИГРА', 'ПОИСК ЭМОЦИИ', 'Привет'].every(w => feed.text.includes(w)), `DASH-113: the marks and speakers on the Live Feed ${JSON.stringify(feed.text)}`);
    }
  } finally {
    if (b) await b.close();
    proc.kill();
    fs.rmSync(work, {recursive: true, force: true});
    fs.rmSync(docs, {recursive: true, force: true});
  }
  check(errs.length === 0, `no page errors ${JSON.stringify(errs)}`);
  process.exit(fails.length ? 1 : 0);
})().catch(e => { console.error(e); process.exit(2); });
