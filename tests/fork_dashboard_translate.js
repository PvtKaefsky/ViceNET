'use strict';
const {chromium} = require('playwright');
const {spawn} = require('child_process');
const fs = require('fs'), http = require('http'), os = require('os'), path = require('path');

const BIN = path.resolve(process.argv[2]);
const PORT = 18094, LLM = 18095, URL = `http://127.0.0.1:${PORT}`;
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'vn-')), docs = fs.mkdtempSync(path.join(os.tmpdir(), 'vnd-'));
const UUID = '11111111-aaaa-bbbb-cccc-000000000001', NPC = 'vn:vn-0001';
const MEMORY = 'Mike told me about the beach cafe by the pier', BIO = 'Runs a bait shop near the pier.';
const RU_MEMORY = 'Едем в Vice Beach, брат';
const now = new Date().toISOString();
fs.mkdirSync(path.join(docs, 'GTA VI Mods'));
fs.writeFileSync(path.join(work, 'config.json'), JSON.stringify({
  port: PORT, tts_engine: 'off', game_master: false, omnisight_interval_s: 0, language: 'ru', whisper_auto_start: false,
  setup_done: true, key_ptt: 78,
  roles: {meta: {provider: 'custom', models: [{name: 'm', temperature: 0.1}], max_tokens: 3000, timeout_s: 30}},
  providers: [{id: 'custom', name: 'Custom', base_url: `http://127.0.0.1:${LLM}/v1`, chat: true}],
}));
fs.mkdirSync(path.join(work, 'saves', 'default'), {recursive: true});
fs.writeFileSync(path.join(work, 'saves', 'default', 'npcs.json'), JSON.stringify({[NPC]: {
  key: NPC, uuid: UUID, vn_id: 'vn-0001', persistent: true, name: 'Rosa Diaz', first: 'Rosa', last: 'Diaz', spoken: 5,
  first_seen: now, last_seen: now, persisted_at: now, occupation: 'driver',
  bio: {summary: BIO, personality: 'Спокойная, любит Vice Beach.', full_name: 'Rosa Diaz', source: 'ai', generated: now},
  history: [{speaker: 'Rosa Diaz', text: 'You know the Vice Kings run this block.'}],
  thoughts: [{time: now, text: RU_MEMORY, said: 'Get lost before I call somebody.', to: 'Marco Bell'}],
}}));

const KNOWN = ['Meet Rosa Diaz', 'Rosa Diaz died'], UNKNOWN = ['Give Rosa Diaz the blue box quietly', 'Fire a warning shot at the door', 'Rosa Diaz walked off in a huff'];
const job = (id, endReason, steps) => ({id, title: 'Доставка', summary: 'Дело.', offerText: 'Есть работа.', giverId: 'vn-0001', giverKey: NPC, giverName: 'Rosa Diaz', status: 'failed',
  endReason, rewards: {money: 500}, source: 'ai', createdAt: now, objectives: steps.map((description, i) => ({id: 'objective_' + (i + 1), type: 'MeetNPC', params: {actorId: 'vn-0001'}, description, status: 'inactive'}))});
fs.mkdirSync(path.join(work, 'saves', 'default', 'quests'));
fs.writeFileSync(path.join(work, 'saves', 'default', 'quests', 'quests.json'), JSON.stringify({version: 1, next: 3, msgNext: 1, quests: [job('quest_000001', KNOWN[1], [KNOWN[0]]), job('quest_000002', UNKNOWN[2], UNKNOWN.slice(0, 2))]}));

const llm = http.createServer((q, r) => {
  let b = '';
  q.on('data', d => b += d);
  q.on('end', () => {
    let out = 'ok';
    try {
      const p = JSON.parse(b).messages.at(-1).content, o = JSON.parse(p.slice(p.lastIndexOf('\n\n') + 2));
      for (const k in o) o[k] = 'РУС ' + o[k];
      out = JSON.stringify(o);
    } catch { }
    r.setHeader('content-type', 'application/json');
    r.end(JSON.stringify({choices: [{message: {role: 'assistant', content: out}, finish_reason: 'stop'}], usage: {prompt_tokens: 1, completion_tokens: 1}}));
  });
});

const fails = [], errs = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) fails.push(what); };
const cyr = s => /[\u0400-\u04FF]/.test(s);
const sleep = ms => new Promise(r => setTimeout(r, ms));
const post = (u, b) => fetch(URL + u, {method: 'POST', body: JSON.stringify(b)});
const remember = content => post('/api/fw/memory/add', {id: NPC, content, importance: 0.6});
const once = list => new Set(list).size === list.length;
const key = async () => (await (await fetch(URL + '/api/settings')).json()).key_ptt;

let proc;
async function startServer() {
  proc = spawn(BIN, ['--dir', work], {stdio: 'ignore', env: {...process.env, VICENET_DOCS: docs}});
  for (let i = 0; i < 100; i++) {
    try { if ((await fetch(URL + '/api/i18n')).ok) return; } catch { }
    await sleep(200);
  }
  throw new Error('the companion did not start');
}
async function stopServer() {
  if (proc.exitCode !== null || proc.signalCode) throw new Error('the companion stopped by itself');
  const gone = new Promise(r => proc.once('exit', r));
  proc.kill();
  await gone;
}

const PEOPLE = ['Maria Lopez', 'Tony Reyes', 'Shawn Miller', 'Kim Carter'];
const JOBS = ['Bartender', 'Fisherman', 'Mechanic', 'Nurse', 'Florist', 'Welder'];
const DOING = ['leaning on a wall', 'jogging', 'smoking', 'waiting for a bus'];
const STATES = ['standing', 'walking around', 'sitting', 'driving a car'];
const overview = (d, tick) => {
  d.omnisight = {text: `A quiet street number ${'abcdefghijk'[tick % 11]} by the harbour`, age_s: 5 + tick, has_image: false};
  d.nearby = PEOPLE.map((name, i) => ({id: 'p' + i, name, dist: 3 + tick + i, state: DOING[i]}));
  d.events = [
    {ago: '3s', type: 'gunshot', text: `Somebody fired near pier ${'abcdefghijk'[tick % 11]}`},
    {ago: '4s', type: 'vanilla_line', text: 'Watch where you are going, pal'},
    {ago: '5s', type: 'npc_shout', text: 'Call the cops right now'},
    {ago: '6s', type: 'dialogue_player', text: 'You owe me some money'},
    {ago: '7s', type: 'dialogue', text: 'I will pay you on Friday'},
  ];
  return d;
};
const SPOKEN = ['Watch where', 'Call the cops', 'You owe me', 'I will pay', 'Vice Kings', 'Get lost before'];
const npclist = tick => Array.from({length: 24}, (_, i) => ({
  key: 'k' + i, uuid: 'u' + i, name: `${PEOPLE[i % 4]} ${'ABCDEF'[i % 6]}`, occupation: i === 23 ? 'Таксист' : JOBS[i % 6], state: STATES[(i + (i / 6 | 0)) % 4],
  distance: 2 + i * 3 + tick, last_seen: now, persistent: i === 0,
}));
const EMPLOYEES = {
  employees: [{key: 'k0', name: 'Maria Lopez', role: 'Cashier girl', desc: 'Runs the front counter', status: 'active', terms: 'employed', pay: 90, makes: 200, start: 9, end: 17, work_name: 'Pier Market', home: 'Little Cuba', where: 'behind the counter', is_manager: true}],
  places: [{place: 'Pier Market', manager: 'Maria Lopez', balance: 10, staff: 1, makes: 200, entries: []}], work_log: [], roles: [],
};
const VOICES = Array.from({length: 300}, (_, i) => ({
  id: 'voice-' + i, name: 'Velvet ' + String.fromCharCode(65 + i % 26, 97 + (i / 26 | 0)), kind: 'premade', gender: 'female', age_group: 'middle_aged', accent: 'southern', lang: 'en',
  description: 'A warm raspy tone for storytelling ' + String.fromCharCode(97 + i % 26, 97 + (i / 26 | 0)), deletable: true, mine: i === 0,
}));

async function open(b) {
  const pg = await b.newPage({viewport: {width: 1366, height: 900}, locale: 'ru-RU'}), sent = [];
  pg.on('pageerror', e => errs.push(String(e)));
  pg.on('request', r => { if (r.url().endsWith('/api/i18n/translate')) sent.push(...JSON.parse(r.postData()).strings); });
  return {
    pg, sent,
    go: async (h, ms = 2500) => { await pg.goto(URL + '/#' + h); await pg.waitForTimeout(ms); },
    texts: sel => pg.evaluate(s => [...document.querySelectorAll(s)].map(e => e.textContent.trim()), sel),
    sentWith: list => sent.filter(s => list.some(x => s.includes(x))),
  };
}

async function fakeOverview(pg) {
  let tick = 0;
  await pg.route('**/api/fw/overview', async r => { const q = await r.fetch(); await r.fulfill({json: overview(await q.json(), ++tick)}); });
}

async function settled(pg, read, done) {
  let list;
  for (let i = 0; i < 50; i++) {
    list = await pg.evaluate(read);
    if (list.length && list.every(done)) break;
    await sleep(200);
  }
  return list;
}

async function keyButton(b) {
  const {pg, go} = await open(b);
  await go('settings', 1500);
  await pg.click('#kbb-key_ptt');
  await pg.click('.kb:has(#kbb-key_ptt) .kbclr');
  check(await pg.inputValue('#kb-key_ptt') === '0', 'DASH-26: the ✕ beside a waiting key button clears the key');
  await pg.close();
  for (const leave of ['another page', 'a click elsewhere', 'a right click elsewhere']) {
    const {pg, go} = await open(b);
    await go('settings', 1500);
    const label = await pg.textContent('#kbb-key_ptt');
    await pg.click('#kbb-key_ptt');
    if (leave === 'another page') {
      await pg.evaluate("location.hash='#whisper'"); await pg.waitForTimeout(800);
      await pg.evaluate("location.hash='#settings'"); await pg.waitForTimeout(1500);
    } else await pg.click('#main h1', {button: leave === 'a click elsewhere' ? 'left' : 'right'});
    await pg.focus('#set-q');
    await pg.keyboard.type('vo');
    await pg.waitForTimeout(600);
    const got = [await pg.inputValue('#set-q'), await key(), await pg.textContent('#kbb-key_ptt')];
    check(got[0] === 'vo' && got[1] === 78 && got[2] === label && label === 'N', `DASH-26: a waiting key button after ${leave} ${JSON.stringify(got)}`);
    await post('/api/settings', {key_ptt: 78});
  }
}

async function translations(b) {
  let p = await open(b);
  const dash27 = async () => {
    await p.go('npc/' + UUID + '/bios', 3500);
    const bio = (await p.texts('.bio-t')).join(' | ');
    await p.go('npc/' + UUID + '/memories', 3500);
    return {bio, mem: (await p.texts('.mtx')).join(' | ')};
  };
  const first = await dash27();
  check(p.sent.includes(MEMORY) && p.sent.includes(BIO) && first.mem.includes('РУС ' + MEMORY) && first.bio.includes('РУС ' + BIO), `DASH-27: the first visit translates the memory and the bio ${JSON.stringify(first)}`);
  const names = ['Rosa Diaz', 'Marco Bell'];
  check(!p.sentWith(SPOKEN).length && !p.sent.some(s => names.includes(s) || s.includes('to Marco Bell')), `DASH-29: the person's page sends no name and no spoken line ${JSON.stringify([...p.sentWith(SPOKEN), ...p.sentWith(['Marco Bell']), ...p.sent.filter(s => names.includes(s))])}`);
  check((await p.texts('#main h3')).every(cyr) && (await p.texts('#main .tabs button')).every(cyr), `DASH-29: headings and tabs of the person's page in Russian ${JSON.stringify(await p.texts('#main h3'))}`);
  for (const how of ['a reload', 'a restart']) {
    p.sent.length = 0;
    if (how === 'a restart') { await stopServer(); await startServer(); await remember(MEMORY); }
    await p.pg.close(); p = await open(b);
    const again = await dash27();
    check(!p.sentWith([MEMORY, BIO]).length && again.mem.includes('РУС ' + MEMORY) && again.bio.includes('РУС ' + BIO), `DASH-27: after ${how} both are in Russian and not sent ${JSON.stringify(again)}`);
  }

  p.sent.length = 0;
  await p.go('overview', 1500);
  await p.pg.evaluate(t => {
    document.querySelector('#main').insertAdjacentHTML('beforeend', `<p id="ru-p">${t}</p>`);
    modal(`<h2 id="ru-m" title="${t} 2">${t}, eh</h2><p>Таксист, night shift</p>`); toast('Таксист: Rosa');
  }, RU_MEMORY);
  await p.pg.waitForTimeout(1500);
  const ruShown = [await p.pg.textContent('#ru-p'), await p.pg.textContent('#ru-m')];
  await dash27();
  check(ruShown[0] === RU_MEMORY && ruShown[1] === RU_MEMORY + ', eh' && !p.sent.some(cyr), `DASH-28: text with a Cyrillic letter is shown and never sent ${JSON.stringify(p.sent.filter(cyr))}`);
}

async function jobs(b) {
  const {pg, sent, go, sentWith} = await open(b);
  await go('quests', 1000);
  const shown = [];
  for (const id of ['quest_000001', 'quest_000002']) {
    await pg.evaluate(id => { sessionStorage.setItem('vn-q-tab', 'history'); sessionStorage.setItem('vn-q-open', id); }, id);
    await pg.reload(); await pg.waitForTimeout(3500);
    shown.push(await pg.evaluate("document.querySelector('#main').innerText"));
  }
  check(!sentWith(KNOWN).length && !KNOWN.some(t => shown.join().includes(t)), `DASH-74: with a provider a known step and end reason are in Russian and not sent ${JSON.stringify(sentWith(KNOWN))}`);
  check(UNKNOWN.every(t => sent.includes(t) && shown[1].includes('РУС ' + t)), `DASH-74: with a provider an unknown step and end reason are sent whole and translated ${JSON.stringify([sentWith(['Rosa', 'Fire']), shown[1]])}`);
}

async function dashboard(b) {
  const {pg, sent, go, texts, sentWith} = await open(b);
  await fakeOverview(pg);
  await go('overview', 3500);
  const scenes = [];
  const scene = async () => scenes.push(await settled(pg, () => [...document.querySelectorAll('.shot .cap,.two td:nth-child(2)')].map(e => e.textContent.trim()).filter(s => /quiet street|fired/.test(s)), s => cyr(s) && !scenes.flat().includes(s)));
  await scene();
  for (let i = 0; i < 4; i++) { await pg.evaluate('softRender()'); await scene(); }
  const said = await texts('.two td:nth-child(2)');
  check(!sentWith([...PEOPLE, ...SPOKEN]).length && said.includes('Call the cops right now') && (await texts('#main h2')).every(cyr), `DASH-29: the Dashboard sends no name and no spoken line ${JSON.stringify(sentWith([...PEOPLE, ...SPOKEN]))}`);
  const live = sent.filter(s => /quiet street|fired near/.test(s));
  check(scenes.flat().length === 10 && scenes.flat().every(cyr) && live.length >= 10 && once(live), `DASH-30: each scene and event row is sent once and shown in Russian ${JSON.stringify([scenes.at(-1), live.length])}`);
}

async function people(b) {
  const {pg, go, texts, sentWith} = await open(b);
  let tick = 0;
  await pg.route('**/api/fw/npclist?*', r => r.fulfill({json: {items: npclist(tick), total: 24, page: 1, pageSize: 50, totalPages: 1, hasNext: false, hasPrevious: false}}));
  await go('npcs', 1500);
  const l2 = () => [...document.querySelectorAll('.npcrow .l2')].map(e => e.textContent.trim());
  const russian = s => s.split(' · ').every(cyr);
  const still = await settled(pg, l2, russian);
  check(still.length === 24 && still.every(russian), `DASH-30: rows of people who stand still in Russian ${JSON.stringify(still.slice(0, 2))}`);
  for (; tick < 4; tick++) { await pg.evaluate('softRender()'); await pg.waitForTimeout(1500); }
  const rows = await settled(pg, l2, russian);
  const jobs = sentWith(JOBS), states = sentWith(STATES);
  check(!sentWith(PEOPLE).length && (await texts('.npcrow .pill')).every(cyr) && (await texts('#main button')).every(cyr), `DASH-29: the NPCs page sends no name ${JSON.stringify(sentWith(PEOPLE))}`);
  check(jobs.every(s => JOBS.includes(s)) && once(jobs) && states.length > 0 && states.every(s => STATES.includes(s)) && once(states),
    `DASH-30: each job and each state of the NPCs page is sent alone and once ${JSON.stringify([...jobs, ...states])}`);
  check(rows.length === 24 && rows.every(r => /^(РУС [A-Z][a-z]+|[А-Я][а-я]+) · \d+ м · (РУС [a-z ]+|стоит)$/.test(r)), `DASH-30: rows in Russian ${JSON.stringify(rows.slice(0, 6))}`);
}

async function windows(b) {
  const {pg, sent, go, texts, sentWith} = await open(b);
  await pg.route('**/api/fw/employees', r => r.fulfill({json: EMPLOYEES}));
  await pg.route('**/api/voices/account?*', r => r.fulfill({json: VOICES}));
  await pg.route('**/api/voices/account/describe?*', r => r.fulfill({json: {}}));
  await go('plugins/sever', 1000);
  await pg.waitForTimeout(3500);
  const cells = ['Maria Lopez', 'Cashier girl', 'Runs the front', 'Pier Market', 'Little Cuba', 'behind the counter', 'manager', 'Employed', 'on duty', 'off duty'];
  const emp = await texts('#emp-box td');
  check(emp.length === 10 && !sent.some(s => cells.some(c => s.startsWith(c))) && (await texts('#emp-box th,#emp-box button')).filter(Boolean).every(cyr), `DASH-29: no cell of the employee table is sent ${JSON.stringify(sentWith(cells))}`);

  sent.length = 0;
  await pg.evaluate("feed=[{id:7,kind:'speech',who:'Maria Lopez',text:'I will pay you on Friday',time:'12:00:00',gt:'Fri 21:10'}];feedModal(7)");
  await pg.waitForTimeout(2500);
  check(!sentWith([...PEOPLE, ...SPOKEN]).length && (await texts('#modal .kv>.muted,#modal .msg>b,#modal .back')).every(cyr) && (await texts('#modal h2'))[0] === 'речь · Maria Lopez', `DASH-29: a Live Feed line's window sends no name and no line ${JSON.stringify([sent, await texts('#modal h2')])}`);

  sent.length = 0;
  await pg.evaluate("vwOpen('inworld').then(()=>{VW.filter='all';vwList()})");
  await pg.waitForTimeout(4000);
  check((await texts('#modal tr')).length === 301 && !sentWith(['Velvet', 'raspy', 'southern', 'premade']).length && (await texts('#modal th,#modal button,#modal .pill')).filter(s => s && !/^(\d|ViceNet)/.test(s)).every(cyr),
    `DASH-29: 300 account voices send no name and no description (${sent.length} strings sent)`);

  sent.length = 0;
  for (const t of ['Maria Lopez', 'Tony Reyes will speak now', 'Saving failed for Kim Carter']) { await pg.evaluate(t => toast(t, true), t); await pg.waitForTimeout(700); }
  await pg.evaluate("toast('nobody near')"); await pg.waitForTimeout(300);
  check(!sent.length && await pg.textContent('#toast') === 'рядом никого', `DASH-29: messages are looked up and never sent ${JSON.stringify(sent)}`);
}

async function names(b) {
  const {pg, sent, go, texts, sentWith} = await open(b);
  const nearby = PEOPLE.map((name, i) => ({id: 'p' + i, UUID: 'u' + i, name, distance: 3, occupation: ''}));
  await pg.route('**/api/fw/npcs', async r => { const q = await r.fetch(); await r.fulfill({json: {...await q.json(), nearby}}); });
  const shown = [];
  for (const page of ['triggers', 'packages', 'knowledge']) {
    await go(page, 1500);
    if (await pg.evaluate(n => [...document.querySelectorAll('#main option')].some(o => o.textContent.includes(n)), PEOPLE[0])) shown.push(page);
  }
  check(shown.length === 3 && !sentWith(PEOPLE).length, `DASH-29: the lists of people on ${shown} send no name ${JSON.stringify(sentWith(PEOPLE))}`);
  await pg.route('**/api/fw/actions', async r => { const q = await r.fetch(), d = await q.json(); d.actions[0].eligible_npcs = nearby; await r.fulfill({json: d}); });
  await pg.route('**/api/fw/intel/stories', r => r.fulfill({json: {stories: [], log: [], nemeses: [0, 1].map(i => ({key: 'k' + i, name: PEOPLE[i], score: 40, why: ''}))}}));
  await pg.route('**/api/fw/plugins', async r => { const q = await r.fetch(), d = await q.json(); d.find(x => x.id === 'intel').status = {errands: [{npc: PEOPLE[2], kind: 'visit', target: PEOPLE[3], stage: 'walking', note: '', age: '5s'}]}; await r.fulfill({json: d}); });
  await go('actions', 2000);
  const chips = (await texts('#main td>.chip')).filter(s => PEOPLE.includes(s));
  await go('plugins/intel', 1000);
  await pg.waitForTimeout(1500);
  const cells = (await texts('.in-pane td')).filter(s => PEOPLE.includes(s));
  check(chips.length === 4 && cells.length === 4 && !sentWith(PEOPLE).length, `DASH-29: the tables of actions, errands and nemeses send no name ${JSON.stringify([chips, cells, sentWith(PEOPLE)])}`);
  await pg.evaluate(id => sessionStorage.setItem('vn-mem', id), NPC);
  await go('memory', 1500);
  const [heading] = await settled(pg, () => [...document.querySelectorAll('h2:has(+.row #ms-q)')].map(e => e.textContent.trim()), cyr);
  check(/^Rosa Diaz · воспоминаний: \d+$/.test(heading) && !sentWith(['Rosa Diaz']).length, `DASH-29: the heading of a person's memories ${JSON.stringify(heading)}`);

  sent.length = 0;
  await pg.evaluate("I18N.lang='de';toast('Nobody wrote this text down')");
  await pg.waitForTimeout(1000);
  check(sent.includes('Nobody wrote this text down'), 'DASH-29: a message in another language than Russian is still translated');
}

async function lead(b) {
  const {pg, go, sentWith} = await open(b);
  await go('calls', 3000);
  for (const n of [4000, 1234567]) {
    const lead = await pg.evaluate(async n => {
      const src = (await (await fetch('index.html')).text()).match(/<p class="lead">(Every request ViceNet sent[^<]*?)</)[1];
      const num = n.toLocaleString('ru-RU'), text = src.replace(/\$\{[^}]*\}/, () => num);
      const e = Object.assign(document.createElement('p'), {className: 'lead', textContent: text});
      document.querySelector('#main').prepend(e);
      await new Promise(r => setTimeout(r, 600));
      return {num, shown: e.textContent};
    }, n);
    check(/[\u00A0\u202F]/.test(lead.num) && cyr(lead.shown) && lead.shown.includes(lead.num) && !sentWith(['The newest']).length, `DASH-31: the lead of AI Requests with ${n} ${JSON.stringify(lead.shown.slice(-120))}`);
  }
}

async function hidden(b) {
  const {pg} = await open(b);
  await pg.clock.install();
  let asked = 0;
  await pg.route('**/api/fork/state', r => { asked++; r.continue(); });
  await pg.goto(URL + '/#settings');
  await pg.clock.runFor(4000); await sleep(500);
  const visible = asked;
  const hide = h => pg.evaluate(h => {
    Object.defineProperty(document, 'hidden', {configurable: true, get: () => h});
    Object.defineProperty(document, 'visibilityState', {configurable: true, get: () => h ? 'hidden' : 'visible'});
    document.dispatchEvent(new Event('visibilitychange'));
  }, h);
  await hide(true); asked = 0;
  await pg.clock.runFor(60000);
  await pg.clock.pauseAt(await pg.evaluate('Date.now()') + 1000); await sleep(500);
  const away = asked;
  await hide(false); await sleep(500);
  check(visible > 0 && away === 0 && asked === 1, `DASH-32: the controller's state is asked for ${visible} times in view, ${away} times hidden, ${asked} on return`);
}

async function warning(b) {
  const {pg, go} = await open(b);
  await pg.route('**/api/fork/state', r => r.fulfill({json: {pad_reported: false, pad: false, voice_notes: [['Pocket-TTS does not speak Russian.', '']]}}));
  await fakeOverview(pg);
  await pg.route('**/api/i18n/translate', r => r.abort());
  await go('overview', 4000);
  const missing = await pg.evaluate(async () => {
    let gone = 0;
    const end = Date.now() + 15000;
    for (let i = 0; Date.now() < end; i++) {
      if (i % 10 === 0) await softRender();
      if (!document.querySelector('.fork-vn .pill')) gone++;
      await new Promise(r => setTimeout(r, 100));
    }
    return gone;
  });
  check(missing === 0, `DASH-33: the voice warning is missing in ${missing} samples of 15 s`);
}

async function registry(b) {
  const {pg, sent, go} = await open(b), all = async u => (await fetch(URL + '/api/v1/' + u)).json();
  const NAMES = ['Harbor Flats Seven', 'Pier Market', 'Dex Marlow', 'Tina Voss', 'Nora Quill', 'Rosa Diaz', ...[...await all('world/actors'), ...await all('organizations')].map(x => x.name.trim()).filter(n => n.includes(' '))];
  const row = {propertyId: 'prop_9', name: 'Harbor Flats Seven', address: 'Ocean Beach', district: 'Vice City', kind: 'commercial', x: 1, y: 2, z: 3, distance: 30, ownerId: 'wa_1', ownerName: 'Dex Marlow',
    businesses: [{businessId: 'biz_1', name: 'Pier Market', category: 'commercial', ownerId: 'player', yours: true, previousOwnerId: 'wa_2', previousOwnerName: 'Tina Voss', managerName: 'Nora Quill'}]};
  await pg.route('**/api/v1/ownership/*', r => r.fulfill({json: r.request().method() === 'POST' ? {ok: true, message: 'Dex Marlow now owns Pier Market'} : [row]}));
  await pg.addInitScript(() => sessionStorage.setItem('vn-emp-tab', 'own'));
  await go('plugins/sever');
  const seen = [await pg.evaluate("document.querySelector('#own-box').textContent.includes('Pier Market')")];
  for (const js of ['ownFind(true)', "ownSet('mine',0,'business','biz_1','previous')", "ownPick('mine',0,'building','')"]) { await pg.evaluate(js); await sleep(1000); }
  await go('world');
  for (const typ of ['property', 'organization', 'territory', 'vehicle_profile']) { await pg.evaluate(t => wNew(t), typ); await sleep(1000); seen.push(await pg.isVisible('#modal.show')); await pg.evaluate('closeModal()'); }
  for (const tab of ['test', 'maker']) { await pg.evaluate(t => sessionStorage.setItem('vn-q-tab', t), tab); await go('overview', 500); await go('quests'); }
  const people = await pg.evaluate("document.querySelectorAll('#qm-tgt option').length"), named = sent.filter(s => !UNKNOWN.includes(s) && NAMES.some(n => s.includes(n)));
  check(people > 50 && seen.every(Boolean) && named.length === 0, `DASH-95: with a paid provider no name is sent (${people} people listed, shown: ${seen}) ${JSON.stringify(named.slice(0, 9))}`);
  await pg.close();
}

async function pages249(b) {
  const {pg, go, sentWith} = await open(b);
  const [OWNER, TENANT, CLERK, BOSS, HOME, SHOP, OFFICE, FIRM] = ['Dex Marlow', 'Tina Voss', 'Nora Quill', 'Vera Stone', 'Harbor Flats Seven', 'Pier Lantern', 'Kestrel Wharf', 'Vance Holdings'], NAMES = [OWNER, TENANT, CLERK, BOSS, HOME, SHOP, OFFICE, FIRM];
  const paged = items => ({items, total: items.length, page: 1, pageSize: 50, totalPages: 1, hasNext: false, hasPrevious: false});
  const property = {propertyId: 'prop_9', name: HOME, propertyType: 'commercial', typeLabel: 'Commercial', ownerType: 'individual', ownerName: OWNER, ownerConfirmed: true, managedByName: CLERK, responsibleName: BOSS, occupyingOrganizationName: FIRM, access: 'public', source: 'core', district: 'Ocean Beach', designation: 'Warehouse', distanceFt: 1234, x: 1, y: 2, z: 3};
  const actor = {actorId: 'wa_9', name: OWNER, occupation: `Clerk at ${SHOP}`, status: 'active', source: 'core', organizations: [FIRM]};
  const owned = x => ({propertyId: 'prop_9', district: 'Ocean Beach', businesses: [], ownsBuilding: true, kind: 'commercial', owner: OWNER, paid: 4000, value: 5000, unrealized: 1000, tenants: [], occupants: [], employees: [], ...x});
  const JSONS = {'/api/fw/npclist': paged([{key: 'k9', uuid: 'u9', name: CLERK, occupation: `Clerk at ${SHOP}`, distance: 3, last_seen: now}, {key: 'k8', uuid: 'u8', name: BOSS, occupation: `Cashier for ${OWNER} (at ${SHOP})`, distance: 4, last_seen: now}]), '/api/v1/properties': paged([property]), '/api/v1/world/actors': paged([actor]),
    '/api/v1/ownership/portfolio/summary': {items: [owned({name: HOME, occupants: [TENANT]}), owned({name: OFFICE, businesses: [SHOP], tenants: [FIRM], manager: BOSS, employees: [`${CLERK} (Cashier girl)`]})], totals: {}},
    '/api/fw/employees': {...EMPLOYEES, places: [{...EMPLOYEES.places[0], place: SHOP, manager: BOSS}]},
    '/api/v1/world/premises': {key: 'place:x', recorded: true, ready: true, regions: [{id: 'r1', label: 'Floor 1', interiorId: 777, minZ: 13, maxZ: 16, polygon: [{x: 0, y: 0}, {x: 6, y: 0}, {x: 6, y: 5}], corners: 3, anchors: [], scenarioPoints: []}], premises: {mode: 'interior'}, employees: [{key: 'a', name: CLERK, role: 'Cashier girl', region: 'r1', now: 'r1'}]},
    '/api/v1/world/choices/search': [{id: 'wa_9', name: OWNER}, {id: 'prop_9', name: HOME, distanceFt: 1234}, {id: 'biz_9', name: SHOP}, {id: 'org_9', name: FIRM}]};
  await pg.route(u => u.pathname in JSONS && (!['/api/v1/properties', '/api/v1/world/actors'].includes(u.pathname) || u.searchParams.has('paginate')), async r => { await sleep(300); await r.fulfill({json: JSONS[new globalThis.URL(r.request().url()).pathname]}); });
  const shown = async (what, sel, names) => { await pg.waitForTimeout(2500); const t = await pg.evaluate(s => [...document.querySelectorAll(s)].map(e => e.textContent).join(' '), sel); const lost = names.filter(n => !t.includes(n)); check(!lost.length, `DASH-100: ${what} shows the names as stored ${JSON.stringify(lost)}`); };
  const tab = async (hash, key, value) => { await go('overview', 500); await pg.evaluate(([k, v]) => sessionStorage.setItem(k, v), [key, value]); await go(hash, 1000); };
  await go('npcs', 500); await shown('the page NPCs', '#npclist', [CLERK, BOSS, OWNER, SHOP]);
  await tab('world', 'vn-wtab', 'properties'); await shown('the tab Properties', '#wprop-list', [HOME, OWNER, CLERK, BOSS, FIRM]);
  await tab('world', 'vn-wtab', 'people'); await shown('the tab People', '#wpe-list', [OWNER]);
  await tab('plugins/sever', 'vn-emp-tab', 'own'); await shown('the portfolio', '#own-box', [HOME, OFFICE, SHOP, OWNER, TENANT, CLERK, BOSS, FIRM]);
  await tab('plugins/sever', 'vn-emp-tab', 'places'); await pg.evaluate(p => premOpen(p), SHOP); await shown('the window of premises', '#modal', [SHOP, CLERK]);
  await tab('world', 'vn-wtab', 'events');
  const search = async (what, sel) => {
    await pg.fill(sel, 'Quill'); await shown(what, `#${await pg.getAttribute(sel, 'list')} option`, [OWNER, HOME, SHOP, FIRM]);
    await pg.fill(sel, 'wa_9'); await shown(`${what}, under it,`, `:has(>${sel})>.wname`, [OWNER]);
  };
  for (const sel of ['#wev-a', '#wev-p']) await search(`the field ${sel}`, sel);
  await pg.evaluate("wNew('property')"); await pg.waitForTimeout(1000); await search('the owner in a form', '[data-wk=ownerId]');
  check(!sentWith(NAMES).length, `DASH-100: with a paid provider no name is sent ${JSON.stringify([...new Set(sentWith(NAMES))])}`);
  await pg.close();
}

(async () => {
  try { await fetch(URL + '/api/i18n'); console.error(`port ${PORT} is in use`); process.exit(2); } catch { }
  await new Promise((r, j) => llm.once('error', j).listen(LLM, r));
  let b;
  try {
    await startServer();
    for (const m of [MEMORY, RU_MEMORY]) await remember(m);
    b = await chromium.launch();
    await translations(b);
    await Promise.all([keyButton, jobs, dashboard, people, windows, names, lead, hidden, warning, registry, pages249].map(f => f(b)));
  } finally {
    if (b) await b.close();
    if (proc) proc.kill();
    llm.close();
    fs.rmSync(work, {recursive: true, force: true});
    fs.rmSync(docs, {recursive: true, force: true});
  }
  check(errs.length === 0, `no page errors ${JSON.stringify(errs)}`);
  process.exit(fails.length ? 1 : 0);
})().catch(e => { console.error(e); process.exit(2); });
