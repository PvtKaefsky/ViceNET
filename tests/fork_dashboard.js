'use strict';
const {chromium} = require('playwright');
const {spawn} = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path'), http = require('http');

const BIN = path.resolve(process.argv[2]), ONLY = process.argv.slice(3);
const PORT = 20000 + process.pid % 20000, URL = `http://127.0.0.1:${PORT}`;
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'vn-')), docs = fs.mkdtempSync(path.join(os.tmpdir(), 'vnd-')), chain = path.join(work, 'saves', 'default');
const write = (file, o) => fs.writeFileSync(file, JSON.stringify(o));
const stored = () => JSON.parse(fs.readFileSync(path.join(work, 'config.json'), 'utf8'));
const sleep = ms => new Promise(r => setTimeout(r, ms));
const fails = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) fails.push(what); };
const get = async u => (await fetch(URL + u)).json();
const post = async (u, b) => { const r = await fetch(URL + u, {method: 'POST', body: JSON.stringify(b || {})}); if (!r.ok) throw new Error(`${u}: ${r.status} ${await r.text()}`); return r.json().catch(() => ({})); };
const until = async (f, ms = 5000) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(100)) if (await f()) return true; return false; };

const llm = {reply: 'ok', wait: 0};
const llmServer = http.createServer((q, r) => { q.resume(); setTimeout(() => {
  r.setHeader('Content-Type', 'application/json');
  r.end(JSON.stringify({choices: [{message: {role: 'assistant', content: llm.reply}, finish_reason: 'stop'}], usage: {prompt_tokens: 9, completion_tokens: 1}}));
}, llm.wait); });
const aiCall = () => post('/api/roles/meta/test');

const person = (key, name, extra) => ({key, uuid: `00000000-0000-4000-8000-${key.padStart(12, '0')}`, name, first: name.split(' ')[0], last: name.split(' ').slice(1).join(' '), spoken: 9,
  male: true, age: 30, first_seen: new Date(), last_seen: new Date(), ...extra});
const SHAWN = person('a1', "Shawn O'Malley", {work_set: true, trait_values: {friendly: 88, greedy: -40}, traits_by_hand: true, memories: ['likes jazz', 'owes me fifty', 'met at the pier'], items: ['lighter', 'map'],
  bio: {summary: 'A bartender from Vice Beach.', full_name: "Shawn O'Malley", date_of_birth: '1996-02-03', source: 'ai', generated: '2026-12-01T10:00:00Z',
    schedule: [{startTime: 9, category: 'work', locationName: 'The pier bar', locationCoords: [1, 2, 3]}, {startTime: 20, category: 'home', locationName: 'Home', locationCoords: [4, 5, 6]}],
    public: {job: 'bartender'}}});
const MARIA = person('a2', 'Maria Lopez');
const EVIL = ["x');window.hit=1;//", "x\\');window.hit=1;//", 'x"onmouseover="window.hit=1'];
const trigger = (file, name) => ({file, yaml: `name: ${JSON.stringify(name)}\neventCriteria:\n  eventType: death\nresponse:\n  type: notification\n  content: test\n`});

let proc, browser;
async function startCompanion(ready = '/api/i18n') {
  proc = spawn(BIN, ['--dir', work], {stdio: 'ignore', env: {...process.env, VICENET_DOCS: docs}});
  if (!await until(() => fetch(URL + ready).then(r => r.ok, () => false), 20000)) throw new Error('the companion did not start');
}
const stopCompanion = () => new Promise(r => { if (proc.exitCode !== null || proc.signalCode) return r(); proc.once('exit', r); proc.kill(); });

async function open(hash, {store = {}, routes = {}} = {}) {
  const ctx = await browser.newContext({viewport: {width: 1366, height: 900}, locale: 'en-US'}), pg = await ctx.newPage();
  pg.setDefaultTimeout(8000);
  await pg.addInitScript(s => { if (!sessionStorage.length) for (const k in s) sessionStorage.setItem(k, s[k]); }, store);
  for (const u in routes) await pg.route(u, routes[u]);
  pg.errs = []; pg.asks = []; pg.sent = [];
  pg.on('pageerror', e => pg.errs.push(String(e)));
  pg.on('dialog', d => { pg.asks.push(d.message()); d.accept().catch(() => {}); });
  pg.on('request', r => { if (r.method() === 'POST') pg.sent.push([new globalThis.URL(r.url()).pathname, r.postData()]); });
  await pg.goto(`${URL}/#${hash}`);
  await pg.waitForFunction(() => document.querySelector('#main h1'));
  await sleep(300);
  pg.toast = () => pg.evaluate(() => document.querySelector('#toast.show')?.textContent || '');
  pg.type = (sel, v, n = 0) => pg.evaluate(([sel, v, n]) => { const x = document.querySelectorAll(sel)[n]; x.value = v; x.dispatchEvent(new Event('input', {bubbles: true})); x.dispatchEvent(new Event('change', {bubbles: true})); }, [sel, String(v), n]);
  pg.tick = sel => pg.evaluate(s => document.querySelector(s).click(), sel);
  pg.val = (sel, n = 0) => pg.evaluate(([s, n]) => document.querySelectorAll(s)[n]?.value, [sel, n]);
  return pg;
}
const hide = (pg, on) => pg.evaluate(on => { for (const [k, v] of [['hidden', on], ['visibilityState', on ? 'hidden' : 'visible']]) Object.defineProperty(document, k, {value: v, configurable: true}); document.dispatchEvent(new Event('visibilitychange')); }, on);
const nearby = async r => { const res = await r.fetch(); await r.fulfill({response: res, json: {...await res.json(), nearby: [MARIA, SHAWN].map(p => ({UUID: p.uuid, id: p.uuid, name: p.name, distance: 3}))}}); };

const S = {
  async 'DASH-4'() {
    const read = async () => { const r = (await get('/api/fw/npc?id=' + SHAWN.uuid)).record; return {b: r.bio, set: r.work_set}; };
    const before = await read();
    for (const word of ['', ' Quiet']) {
      const pg = await open(`npc/${SHAWN.uuid}/bios`);
      await pg.click('button:text-is("Edit")'); await pg.waitForSelector('[data-b=summary]');
      const text = await pg.val('[data-b=summary]');
      await pg.fill('[data-b=summary]', text + word); await pg.click('button:text-is("Save")'); await sleep(700);
      const now = await read();
      check(now.b.summary === text + word && before.b.schedule.length === 2 && JSON.stringify([now.b.schedule, now.b.public, now.set]) === JSON.stringify([before.b.schedule, before.b.public, before.set]),
        `DASH-4: a saved bio${word && ' with one new word'} keeps the usual day, the workplace and the public profile`);
      await pg.context().close();
    }
  },
  async 'DASH-5'() {
    const pg = await open('settings');
    await post('/api/settings', {volume: 0, hearing_radius: 45, formation: 'column'});
    const old = stored().mute_pain; await pg.tick('[data-s=mute_pain]'); await sleep(600);
    const c = stored();
    check(c.mute_pain === !old && c.volume === 0 && c.hearing_radius === 45 && c.formation === 'column', `DASH-5: one ticked box is stored alone (${c.volume}, ${c.hearing_radius}, ${c.formation})`);
    const again = await open('settings');
    check(await again.val('[data-n=volume]') === '0' && await again.textContent('#vol-v') === '0%', 'DASH-5: a stored volume of 0 is shown as 0');
  },
  async 'DASH-6'() {
    const dict = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'companion', 'fork_i18n_ru.json'), 'utf8'));
    await post('/api/settings', {hearing_radius: 45});
    for (const lang of ['en', 'ru']) {
      await post('/api/language', {code: lang});
      const pg = await open('settings');
      for (const [k, v] of [['hearing_radius', 45], ['port', PORT]]) {
        await pg.evaluate(() => document.querySelector('#toast').classList.remove('show'));
        await pg.type(`[data-n=${k}]`, ''); await sleep(700);
        const text = 'This field needs a number. The stored value stays.', said = await pg.toast();
        check(stored()[k] === v && said === (lang === 'ru' ? dict[text] : text), `DASH-6: a cleared ${k} keeps ${v} and says so in ${lang}: ${said}`);
      }
      await pg.context().close();
    }
    await post('/api/language', {code: 'en'});
    const src = fs.readFileSync(path.join(__dirname, '..', 'companion', 'web', 'fork_dashboard.js'), 'utf8') + fs.readFileSync(path.join(__dirname, '..', 'companion', 'traits.go'), 'utf8');
    const texts = [...src.matchAll(/(?:NEEDS_\w+='|fail\(w, 502, ")([^'"]+)/g)].map(m => m[1]);
    check(texts.length > 0 && texts.every(t => /[а-я]/.test(dict[t] || '')), `DASH-6: each of the ${texts.length} new texts has a Russian entry`);
  },
  async 'DASH-7'() {
    const pg = await open('settings'), twins = await pg.locator('[data-n=keep_alive_max]').count();
    await pg.type('[data-n=keep_alive_max]', 50); await sleep(400);
    for (const [k, v] of [['gm_interval_s', 7.5], ['hearing_radius', 7.5], ['overhead_size', 0.025]]) { await pg.type(`[data-n=${k}]`, v); await sleep(400); }
    const old = stored().mute_pain; await pg.tick('[data-s=mute_pain]'); await sleep(600);
    const c = stored(), said = await pg.toast();
    check(twins === 2 && c.keep_alive_max === 50 && c.gm_interval_s === 8 && c.hearing_radius === 7.5 && c.overhead_size === 0.025 && c.mute_pain === !old && said === 'Saved',
      `DASH-7: numbers are stored as typed or rounded (${c.keep_alive_max}, ${c.gm_interval_s}, ${c.hearing_radius}, ${c.overhead_size}, ${said})`);
    await pg.route('**/api/settings', async r => { await sleep(300); await r.continue(); });
    await pg.type('[data-n=keep_alive_max]', 40); await pg.tick('[data-s=mute_pain]'); await sleep(1200);
    check(stored().keep_alive_max === 40 && stored().mute_pain === old, `DASH-7: a second save during the first keeps ${stored().keep_alive_max}`);
  },
  async 'DASH-8'() {
    const pg = await open('plugins/agency'), minutes = async () => (await get('/api/fw/plugins')).find(p => p.id === 'agency').values.interval_min;
    const f = '[data-pg=interval_min]', save = () => pg.evaluate("plugSave('agency')");
    await pg.type(f, ''); await save(); await sleep(500);
    const first = await minutes(), said = await pg.toast();
    await pg.type(f, 0); await save(); await sleep(500);
    check(first === 12 && said.startsWith('This field needs a number') && await minutes() === 1, `DASH-8: an empty plugin number keeps ${first}, says "${said}", and 0 becomes ${await minutes()}`);
  },
  async 'DASH-9'() {
    const pg = await open(`npc/${SHAWN.uuid}`), sent = (p, part = '') => pg.sent.some(([u, b]) => u === p && (b || '').includes(part));
    const ok = (what, v) => check(v && !pg.errs.length, `DASH-9: ${what} ${pg.errs.splice(0).join()}`);
    const go = async (hash, sel) => { await pg.evaluate(h => { closeModal(); navTo('#' + h); }, hash); await pg.waitForSelector(sel, {state: 'attached'}); };
    await pg.click('button:text-is("Set Home here")'); await sleep(300);
    ok("Set Home here for Shawn O'Malley", pg.asks.some(a => a.includes("Shawn O'Malley")) && sent('/api/fw/npc/a1/homework', 'set_home'));
    await go(`npc/${SHAWN.uuid}/bios`, 'button:text-is("Design Bio with AI")');
    await pg.click('button:text-is("Design Bio with AI")'); await sleep(300);
    ok('Design Bio opens with the name', (await pg.textContent('#modal')).includes("Shawn O'Malley"));
    await go('plugins/sever', 'tr:has-text("D\'Andre Lewis")');
    await pg.click('tr:has-text("D\'Andre Lewis") button:text-is("Fire")', {timeout: 5000}); await sleep(300);
    ok("Fire for D'Andre Lewis", pg.asks.some(a => a.includes("Fire D'Andre Lewis")) && sent('/api/fw/employees/a3', 'fire'));
    await go('plugins', '.prow:has-text("Larry\'s Mod")'); await sleep(300);
    await pg.click('.prow:has-text("Larry\'s Mod") label.switch'); await sleep(400);
    ok("the switch of Larry's Mod", sent('/api/fw/apimods/toggle', "larry's mod"));
    await pg.click('.prow:has-text("Larry\'s Mod") button'); await sleep(500);
    ok("Details of Larry's Mod", (await pg.textContent('#main h1')).includes("Larry's Mod"));
    await pg.click('.card:has-text("Larry\'s Act") label.switch'); await pg.click('.card:has-text("Larry\'s Act") button:text-is("Run it now")'); await sleep(300);
    ok("the switch and Run it now of an action on the mod's page", sent('/api/fw/actions/toggle', "Larry's Act") && sent('/api/fw/actions/run', "Larry's Act"));
    await go('actions', `tr:has-text("Larry's Act")`);
    await pg.dispatchEvent('tr:has-text("Larry\'s Act") button:text-is("YAML")', 'click'); await sleep(400);
    ok('YAML of an action', (await pg.textContent('#modal')).includes("Larry's Act"));
    await go('triggers', `tr:has-text("Larry's Trig")`); pg.sent.length = 0;
    await pg.click('tr:has-text("Larry\'s Trig") label.tog'); await pg.click('tr:has-text("Larry\'s Trig") button:text-is("YAML")'); await sleep(400);
    ok('the switch and YAML of a trigger', sent('/api/fw/triggers/toggle', "Larry's Trig") && (await pg.textContent('#modal')).includes("Larry's Trig"));
    await go('packages', `tr:has-text("Larry's Pack")`);
    await pg.click('tr:has-text("Larry\'s Pack") button:text-is("Remove")'); await sleep(400);
    ok('Remove for a package', !(await get('/api/fw/packages')).some(p => p.name === "Larry's Pack"));
    await pg.click('tr:has-text("two lines") button:text-is("Remove")'); await sleep(400);
    ok('Remove for a package whose name has a line break', !(await get('/api/fw/packages')).some(p => p.name === 'two\nlines'));
  },
  async 'DASH-10'() {
    for (const name of EVIL) {
      await post('/api/v1/mods/register', {name}); await post('/api/v1/actions', {name, description: 'test', mod: name}); await post('/api/fw/triggers/save', trigger(`evil${EVIL.indexOf(name)}.yaml`, name)); await post('/api/v1/packages', {actor: 'a2', packageName: name});
      const seen = [];
      for (const [hash, row] of [['plugins', '.prow'], ['apimod/' + encodeURIComponent(name.toLowerCase()), '.card'], ['triggers', '#main tr'], ['packages', '#main tr']]) {
        for (let i = 0; i < 6; i++) {
          const pg = await open(hash), b = pg.locator(row).filter({hasText: name}).locator('button, label'), many = await b.count();
          if (!i) seen.push(await pg.locator(row).filter({hasText: name}).count() > 0);
          await pg.evaluate(() => document.querySelectorAll('#main *').forEach(x => x.dispatchEvent(new MouseEvent('mouseover', {bubbles: true}))));
          if (i < many) await b.nth(i).click({timeout: 2000}).catch(() => {});
          await sleep(200);
          check(await pg.evaluate(() => window.hit) === undefined && !pg.errs.length, `DASH-10: ${name} runs nothing on ${hash.split('/')[0]}, button ${i + 1} of ${many}`);
          await pg.context().close();
          if (i + 1 >= many) break;
        }
      }
      check(seen.every(Boolean), `DASH-10: ${name} is shown as text on each page ${seen}`);
    }
  },
  async 'DASH-12'() {
    const text = 'A new summary that is not saved yet';
    const a = open('player', {store: {'vn-pedit': '1'}}).then(async pg => {
      await pg.fill('[data-pb=summary]', text); await pg.click('#main h1'); await sleep(15000);
      check(await pg.val('[data-pb=summary]') === text, "DASH-12: the player's bio text stays while the page refreshes");
    });
    const contact = {vn_id: 'vn-0001', name: 'Maria Lopez', level: 'friend', last: ''};
    let wrote = false;
    const b = open('phone', {routes: {'**/api/v1/phone/contacts': r => r.fulfill({json: [...wrote ? [{...contact, vn_id: 'vn-0002', name: 'Shawn'}] : [], {...contact, last: String(Math.random())}]}), '**/api/v1/phone/threads/*': r => { const id = r.request().url().split('/').pop(); return r.fulfill({json: {name: id === 'vn-0001' ? contact.name : 'Shawn', contact: id, messages: []}}); },
      '**/api/v1/phone/player-text': r => r.fulfill({json: {}})}}).then(async pg => {
      await pg.fill('#ph-in', 'first'); await pg.click('button:text-is("Send as you")'); await sleep(800);
      wrote = true; await pg.fill('#ph-in', 'second text'); await pg.click('#main h1'); await sleep(15000);
      const shown = async () => (await pg.locator('.plist a.on').innerText()).split(/\s/)[0];
      check(await pg.val('#ph-in') === 'second text' && await shown() === 'Maria', 'DASH-12: a phone text typed after another one was sent stays with its contact while the page refreshes');
    });
    let first = 'Maria';
    const c = open('phone', {routes: {'**/api/v1/phone/contacts': r => r.fulfill({json: [first, first === 'Maria' ? 'Shawn' : 'Maria'].map(name => ({...contact, vn_id: name, name, last: String(Math.random())}))}), '**/api/v1/phone/threads/*': r => { const id = r.request().url().split('/').pop(); return r.fulfill({json: {name: id, contact: id, messages: [{from: id, text: 'Текст ' + first}]}}); }}}).then(async pg => {
      const shown = () => pg.evaluate("document.querySelector('.plist a.on b').textContent+' '+document.querySelector('#ph-th').innerText");
      first = 'Shawn'; await sleep(12000);
      check(/^Shawn/.test(await shown()), 'DASH-12: with no text typed and no chat picked, the page shows the first of the list');
      await pg.fill('#phm-tx', 'a note'); first = 'Maria'; await pg.click('#main h1'); await sleep(15000);
      const now = await shown();
      check(await pg.val('#phm-tx') === 'a note' && /^Shawn/.test(now) && now.includes('Текст Maria'), `DASH-12: a text typed for the chat stays with its contact, and the chat still refreshes: ${now}`);
    });
    await Promise.all([a, b, c]);
  },
  async 'DASH-13'() {
    const asked = (pg, u) => { let n = 0; pg.on('request', r => { if (new globalThis.URL(r.url()).pathname === u && r.method() === 'GET') n++; }); return () => n; };
    await post('/api/settings', {tts_prices: {openai: 10}});
    const calls = open('calls').then(async pg => {
      const loads = asked(pg, '/api/calls');
      await pg.fill('#ttsp-openai', '15'); await pg.click('#main h1'); await sleep(500); await aiCall(); await sleep(15000);
      const kept = await pg.val('#ttsp-openai');
      await pg.click('button:text-is("Save prices")'); await sleep(1000);
      const n = loads(); await aiCall();
      check(kept === '15' && await until(() => loads() > n, 8000) && (stored().tts_prices || {}).openai === 15, `DASH-13: a typed price stays (${kept}), and the page refreshes after the save`);
    });
    const pack = open('packages', {routes: {'**/api/fw/npcs': nearby}}).then(async pg => {
      const loads = asked(pg, '/api/fw/packages'), form = () => Promise.all(['#pk-a', '#pk-b', '#pk-s'].map(s => pg.val(s)));
      await pg.selectOption('#pk-a', SHAWN.uuid); await pg.selectOption('#pk-b', 'follow'); await pg.fill('#pk-s', '300'); await pg.click('#main h1');
      await sleep(500); await post('/api/v1/packages', {actor: 'a2', packageName: 'Another'}); await sleep(15000);
      const kept = String(await form());
      await pg.click('button:text-is("Add")'); await sleep(800);
      const n = loads();
      check(kept === `${SHAWN.uuid},follow,300` && await until(() => loads() > n, 8000), `DASH-13: the package form keeps its choices (${kept}), and the page refreshes after the save`);
      await pg.selectOption('#pk-a', SHAWN.uuid); await pg.click('#main h1');
      await pg.route('**/api/fw/npcs', async r => { const res = await r.fetch(); await r.fulfill({response: res, json: {...await res.json(), nearby: []}}); });
      await post('/api/v1/packages', {actor: 'a2', packageName: 'Later'});
      check(await until(() => pg.evaluate(() => document.querySelector('#main').textContent.includes('Later')), 12000) && await pg.val('#pk-a') === SHAWN.uuid, 'DASH-13: a chosen person who left stays chosen, and the page refreshes');
    });
    const plugin = open('plugins/agency').then(async pg => {
      const f = '[data-pg=max_day],[data-pg=interval_min]';
      await pg.locator('#main label.switch').first().click(); await pg.locator(f).first().fill('33'); await sleep(15000);
      check(await pg.locator(f).first().inputValue() === '33', "DASH-13: a plugin's number typed right after the switch stays");
    });
    await Promise.all([calls, pack, plugin]);
  },
  async 'DASH-12 tabs'() {
    const held = [], pg = await open('quests');
    const tab = name => pg.evaluate(name => { sessionStorage.setItem('vn-q-tab', name); tabRender().then(() => { window.ended = (window.ended || 0) + 1; }); }, name);
    await pg.route('**/api/v1/quests?**', async r => { const response = await r.fetch(); held.push(() => r.fulfill({response})); });
    await pg.evaluate(() => GETCACHE.clear());
    await tab('offers'); await until(() => held.length === 1); await tab('history'); await until(() => held.length === 2);
    await held[1](); await until(() => pg.evaluate(() => window.ended === 2), 3000);
    const seen = () => pg.evaluate(() => [TABMODE, window.ended, document.querySelector('#main').innerHTML]);
    const [mode, ended, page] = await seen();
    check(mode === 0 && ended === 2, `DASH-12: after two quick clicks on tabs both page loads end (${ended}), and requests go to the companion again (${mode})`);
    await held[0](); await sleep(500);
    check((await seen())[2] === page && page.includes('class="on" onclick="sessionStorage.setItem(\'vn-q-tab\',\'history\')'), 'DASH-12: the answer to the first click draws nothing over the second tab');
  },
  async 'DASH-14'() {
    const voices = ['Maria', 'Mario', 'Anna', 'Boris'].map(name => ({id: name, name, kind: 'cloned', deletable: true}));
    const pg = await open('voices', {routes: {'**/api/voices/account?**': r => r.fulfill({json: voices}), '**/api/voices/account/delete': r => r.fulfill({json: {deleted: 1}}), '**/api/voices/account/describe?**': r => r.fulfill({json: {running: false}})}});
    await pg.evaluate("vwOpen('elevenlabs')"); await pg.waitForSelector('.vw-cb');
    await pg.click('.vw-cb[value=Anna]'); await pg.click('.vw-cb[value=Boris]');
    await pg.click('#modal input[placeholder^=search]');
    await pg.keyboard.type('maria', {delay: 180}); await sleep(600);
    const word = await pg.val('#modal input[placeholder^=search]'), rows = await pg.locator('.vw-cb:visible').count();
    await pg.fill('#modal input[placeholder^=search]', ''); await sleep(600);
    const ticked = await pg.evaluate(() => [...document.querySelectorAll('.vw-cb:checked')].map(x => x.value).join());
    check(word === 'maria' && rows === 1 && ticked === 'Anna,Boris', `DASH-14: the search holds ${word}, shows ${rows}, and keeps ${ticked} ticked`);
    await pg.fill('#modal input[placeholder^=search]', 'zzz'); await sleep(600);
    const none = await pg.locator('#modal').innerText();
    await pg.fill('#modal input[placeholder^=search]', 'maria'); await sleep(600);
    await pg.click('.vw-cb[value=Maria]'); await pg.click('#modal button.danger'); await sleep(500);
    const gone = (pg.sent.find(([u]) => u === '/api/voices/account/delete') || [])[1];
    check(none.includes('No voices match.') && gone && String(JSON.parse(gone).ids) === 'Maria', `DASH-14: a search without a match says so, and delete takes only the voices on screen (${gone})`);
  },
  async 'DASH-15'() {
    const names = [];
    for (const [name, bio] of [[null, 'Runs the marina.'], ['Мария', null], ['', null]]) {
      const pg = await open('player', {store: {'vn-pedit': '1'}});
      if (name !== null) await pg.fill('#pl-name', name);
      if (bio) await pg.fill('[data-pb=summary]', bio);
      await pg.click('button:text-is("Save")'); await sleep(600);
      names.push(stored().player_name || ''); await pg.context().close();
    }
    check(JSON.stringify(names) === '["","Мария",""]', `DASH-15: the player's name is stored only where it was changed ${JSON.stringify(names)}`);
  },
  async 'DASH-67'() {
    const play = name => post('/api/player', {name}), bios = () => stored().player_bios || {};
    const shows = (pg, name, bio) => until(() => pg.evaluate(([n, b]) => { const t = document.querySelector('#main').textContent; return t.includes('Your character: ' + n) && document.querySelector('#pl-name').value === n && t.includes(b); }, [name, bio]), 10000);
    for (const [name, summary] of [['Jason', 'Runs boats at night.'], ['Lucia', 'Left prison in spring.']]) { await play(name); await post('/api/player/bio', {bio: {summary}}); }
    const pg = await open('player', {store: {'vn-pedit': '1'}});
    await pg.locator('[data-pb=summary]').pressSequentially(' Now free.'); await pg.evaluate(() => document.activeElement.blur());
    await play('Jason'); await sleep(6000);
    await pg.click('button:text-is("Save")'); await sleep(600);
    check(bios().Lucia.summary.includes('Now free.') && bios().Jason.summary === 'Runs boats at night.', `DASH-67: an unsaved biography stays Lucia's ${JSON.stringify(bios())}`);
    check(await shows(pg, 'Jason', 'Runs boats at night.'), 'DASH-67: the page shows Jason after the save');
    await play('Lucia');
    check(await shows(pg, 'Lucia', 'Now free.'), 'DASH-67: the page follows the switch back to Lucia');
    await pg.click('button:text-is("Design Bio with AI")'); await pg.waitForSelector('#dbio-guide'); await play('Jason');
    const role = stored().roles.CharacterProfileGeneration;
    await post('/api/roles', {roles: {CharacterProfileGeneration: {provider: 'custom', models: [{name: 'm', temperature: 0.1}], max_tokens: 500, timeout_s: 30}}});
    try { llm.reply = '{"summary":"Boxes on Sundays."}'; await pg.click('#dbio-go'); await sleep(1500); }
    finally { llm.reply = 'ok'; await post('/api/roles', {roles: {CharacterProfileGeneration: role}}); }
    check(bios().Lucia.summary === 'Boxes on Sundays.' && bios().Jason.summary === 'Runs boats at night.', `DASH-67: a designed biography goes to the character it was asked for ${JSON.stringify(bios())}`);
    await play('');
  },
  async 'DASH-16'() {
    const pg = await open(`npc/${SHAWN.uuid}/memories`);
    await post('/api/character/memories', {key: 'a1', memories: ['likes jazz', 'owes me fifty', 'met at the pier', 'saw a shark'], items: ['lighter', 'sunglasses']});
    await pg.fill('#ch-mem', 'likes jazz\nowes me sixty'); await pg.click('button:has-text("Save memories")'); await sleep(700);
    const r = (await get('/api/fw/npc?id=' + SHAWN.uuid)).record;
    check([...r.memories].sort().join('|') === 'likes jazz|owes me sixty|saw a shark' && [...r.items].sort().join('|') === 'lighter|sunglasses', `DASH-16: only the player's changes are stored: ${r.memories.join('|')} / ${r.items.join('|')}`);
  },
  async 'DASH-17'() {
    const starts = []; let at = 0, most = 0;
    const pg = await open('calls', {routes: {'**/api/calls': async r => {
      starts.push(Date.now()); most = Math.max(most, ++at);
      const res = await r.fetch(), l = await res.json(); for (let i = l.length; i < 1000; i++) l.push({...l[0], id: -i}); await sleep(900); at--;
      await r.fulfill({response: res, json: l.slice(0, 1000)}).catch(() => {});
    }}});
    starts.length = 0; most = 0;
    for (let i = 0; i < 10; i++) { await aiCall(); await sleep(300); }
    const last = (await get('/api/calls'))[0].id, shown = await until(() => pg.evaluate(id => !!document.querySelector('#call-' + id), last), 10000);
    const gap = Math.min(...starts.slice(1).map((t, i) => t - starts[i]));
    check(shown && most <= 1 && starts.length > 0 && gap >= 4900, `DASH-17: ten calls make ${starts.length} loads, ${most} at a time, ${gap} ms apart, and the last call is ${shown ? '' : 'not '}shown`);
  },
  async 'DASH-18'() {
    const all = ['overview', 'npcs', 'events', 'scripts', 'conversations', 'bus', 'packages', 'whisper', 'phone', 'calls', 'plugins/intel'];
    const pages = await Promise.all(all.map(h => open(h)));
    const seen = pages.map(() => []);
    pages.forEach((pg, i) => pg.on('request', r => { const u = new globalThis.URL(r.url()).pathname; if (!['/api/state', '/api/fork/state', '/api/stream', '/api/feed'].includes(u) && !u.startsWith('/api/i18n')) seen[i].push(u); }));
    await Promise.all(pages.map(pg => hide(pg, true))); await sleep(500); seen.forEach(l => l.length = 0);
    for (let i = 0; i < 6; i++) { await aiCall(); await sleep(10000); }
    const quiet = seen.map(l => [...new Set(l)]); seen.forEach(l => l.length = 0);
    await Promise.all(pages.map(pg => hide(pg, false))); await sleep(3000);
    all.forEach((h, i) => check(!quiet[i].length && seen[i].length > 0, `DASH-18: ${h} asks for nothing while hidden (${quiet[i]}) and refreshes on return`));
    const last = (await get('/api/calls'))[0].id;
    check(await until(() => pages[all.indexOf('calls')].evaluate(id => !!document.querySelector('#call-' + id), last), 6000), 'DASH-18: AI Requests shows the last call after the return');
    await Promise.all(pages.map(pg => pg.context().close()));
  },
  async 'DASH-19'() {
    const pg = await open('overview', {routes: {'**/api/fw/npclist*': async r => { await sleep(1500); await r.fallback(); }}});
    await pg.click('nav a[href="#npcs"]'); await sleep(200); await pg.click('nav a[href="#log"]');
    const state = () => pg.evaluate(() => [curHash(), document.querySelector('nav a.on').getAttribute('href'), document.querySelector('#main h1').textContent].join());
    await sleep(700); const first = await state(); await sleep(3000);
    check(/^#log,#log,Log/.test(first) && await state() === first, `DASH-19: Log stays after a slow page was left: ${await state()}`);
  },
  async 'DASH-21'() {
    const role = o => post('/api/roles', {roles: {meta: {provider: 'custom', models: [{name: 'm', temperature: 0.1}], max_tokens: 500, timeout_s: 30, ...o}}});
    const before = JSON.stringify(SHAWN.trait_values);
    try { for (const [what, prepare] of [['an unreadable reply', () => { llm.reply = 'I would rather not.'; }], ['a timeout', () => { llm.reply = '{"friendly":1}'; llm.wait = 4000; return role({timeout_s: 1}); }], ['no provider', () => { llm.wait = 0; return role({provider: 'openrouter'}); }]]) {
      await prepare();
      const pg = await open(`npc/${SHAWN.uuid}/traits`);
      const label = await pg.textContent('#tr-regen');
      await pg.click('#tr-regen'); await until(async () => !!await pg.toast(), 15000);
      const said = await pg.toast(), r = (await get('/api/fw/npc?id=' + SHAWN.uuid)).record;
      check(JSON.stringify(r.trait_values) === before && r.traits_by_hand === true && await pg.textContent('#tr-regen') === label && said.startsWith('The traits were not written'), `DASH-21: ${what} keeps ${before} set by hand: ${JSON.stringify(r.trait_values || null).slice(0, 60)}, ${said}`);
      await pg.context().close();
    } } finally { llm.wait = 0; llm.reply = 'ok'; await role({}); }
  },
  async 'DASH-22'() {
    await post('/api/roles', {roles: {memory: {provider: 'custom', models: [{name: 'one', temperature: 0.1}, {name: 'two', temperature: 0.1}], max_tokens: 500, timeout_s: 30}}});
    const names = () => stored().roles.memory.models.map(m => m.name).join(), cross = 'tr[data-role=memory] .mrow button';
    let pg = await open('providers'); await pg.locator(cross).last().click(); await sleep(500);
    const first = names(); await pg.context().close(); pg = await open('providers');
    await pg.locator(cross).last().click(); await sleep(500);
    check(first === 'one' && names() === 'one' && await pg.toast() === 'This role needs a model. The stored one stays.' && await pg.val('tr[data-role=memory] .mn') === 'one', `DASH-22: a cross stores ${first}, and the last model stays with "${await pg.toast()}"`);
    const field = 'tr[data-role=memory] .mn';
    await pg.type(field, 'three'); await sleep(400); await pg.type(field, ''); await sleep(400);
    check(names() === 'three' && await pg.val(field) === 'three', `DASH-22: a cleared model comes back as the stored ${names()}`);
  },
  async 'DASH-24'() {
    const pg = await open('overview'), same = on => pg.evaluate(on => document.querySelector('#aion').checked === on && document.querySelector('#ailbl').textContent === (on ? 'AI on' : 'AI off'), on);
    await pg.focus('#aion'); await post('/api/settings', {ai_on: false});
    check(await until(() => same(false)), 'DASH-24: the focused AI switch follows ViceNet');
    await post('/api/settings', {ai_on: true}); await until(() => same(true));
    await pg.route('**/api/settings', r => r.request().method() === 'POST' ? r.fulfill({status: 500, json: {error: 'disk full'}}) : r.fallback());
    await pg.evaluate(() => { const x = document.querySelector('#aion'); x.focus(); x.click(); });
    await sleep(4900);
    check(await same(true), 'DASH-24: after a failed save the switch and its label show ViceNet\'s state');
  },
  async 'DASH-25'() {
    const line = (text, vanilla) => ({time: new Date().toISOString(), speaker: 'Someone', text, vanilla, source: vanilla ? 'vanilla' : 'ai'});
    const pg = await open('conversations', {routes: {'**/api/dialogue': r => r.fulfill({json: [line('hey ' + Math.random(), false), line('a vanilla line', true)]})}});
    const clear = async () => !await pg.isChecked('#cv-van') && !(await pg.textContent('#main')).includes('a vanilla line');
    await pg.uncheck('#cv-van'); await sleep(15000); const first = await clear();
    await pg.click('nav a[href="#log"]'); await sleep(700); await pg.click('nav a[href="#conversations"]'); await sleep(700);
    check(first && await clear(), 'DASH-25: vanilla lines stay hidden through refreshes and another page');
  },
  async 'DASH-20'() {
    const pg = await open('feed');
    await post('/api/v1/mods/register', {name: 'Old Session'}); await sleep(300);
    const old = await pg.locator('.fi').allTextContents();
    await stopCompanion(); await startCompanion();
    await post('/api/v1/mods/register', {name: 'New Session'}); await aiCall();
    await sleep(6000);
    const now = await get('/api/feed'), shown = await pg.evaluate(() => feed.map(f => f.id + f.text).join('|'));
    check(old.some(t => t.includes('Old Session')) && shown === now.map(f => f.id + f.text).join('|'), 'DASH-20: Live Feed lists the new session only, with the lines from before the connection');
    await post('/api/v1/mods/register', {name: 'Newest'}); await sleep(400);
    await pg.click('.fi:has-text("Newest")', {timeout: 3000}); await sleep(400);
    check((await pg.textContent('#modal')).includes('Mod connected: Newest'), 'DASH-20: a new line opens its own window');
  },
  async 'DASH-85'() {
    await post('/api/language', {code: 'ru'});
    try {
      const pg = await open('overview'), scripts = [];
      const title = () => pg.evaluate(() => [location.pathname, /[а-я]/i.test(document.querySelector('#main').innerText), !!document.querySelector('#main h1')].join());
      const bind = async () => {
        await pg.evaluate(() => { window.held = []; navigator.getGamepads = () => [{mapping: 'standard', buttons: Array.from({length: 18}, (_, i) => ({pressed: held.includes(i)}))}]; });
        await pg.locator('#kbb-key_ptt').click(); await pg.evaluate(() => { held = [0]; }); await sleep(200); await pg.evaluate(() => { held = []; }); await sleep(200);
        return pg.textContent('#kbb-key_ptt');
      };
      pg.on('response', r => { const u = new globalThis.URL(r.url()).pathname; if (/\.js$/.test(u)) scripts.push([u, r.status()].join(' ')); });
      await pg.goto(URL + '/plugins/agency'); await pg.waitForSelector('#main h1'); await sleep(1000);
      check(scripts.length === 4 && scripts.every(s => /^\/fork_\w+\.js 200$/.test(s)), `DASH-85: a page opened by its own address loads ${scripts}`);
      const first = await title(); await pg.click('nav a[href="#settings"]'); await pg.waitForSelector('#kbb-key_ptt', {state: 'attached'}); await pg.evaluate(() => document.querySelector('#kbb-key_ptt').closest('details')?.setAttribute('open', ''));
      const second = await title(), bound = await bind();
      await pg.locator('#kbb-key_ptt').click(); await pg.goBack(); await sleep(1000);
      const back = await title(), waits = await pg.evaluate(() => !!keyListen);
      check(first === '/plugins/agency,true,true' && second === '/settings,true,true' && back === first, `DASH-85: the pages show in Russian, Back included: ${first}, ${second}, ${back}`);
      check(/A$/.test(bound) && !waits && !pg.errs.length, `DASH-85: a controller button is taken as "${bound}", and Back ends the wait for the next one ${pg.errs}`);
    } finally { await post('/api/language', {code: 'en'}); }
  },
  async 'DASH-86'() {
    await post('/api/language', {code: 'ru'});
    try {
      const pg = await open('overview', {routes: {'**/api/fw/npclist*': async r => { await sleep(1500); await r.fallback(); }}});
      const waits = () => pg.evaluate(() => !!document.querySelector('#main .loading-page'));
      await pg.click('nav a[href="#npcs"]'); await sleep(600); const slow = await waits();
      await pg.click('nav a[href="#log"]'); await sleep(2500); await pg.click('nav a[href="#npcs"]'); await sleep(30);
      await pg.click('nav a[href="#log"]'); await sleep(500); const left = await waits(), log = await pg.textContent('#main h1');
      await pg.click('nav a[href="#npcs"]'); await sleep(600); const again = await waits();
      await sleep(2500); const shown = await waits(), text = await pg.innerText('#main');
      const kept = []; for (let i = 0; i < 40; i++) { kept.push(await waits()); await sleep(200); }
      check(slow && !left && again && !shown && text.includes("Shawn O'Malley") && !kept.includes(true), `DASH-86: the placeholder shows while the page loads (${slow}, ${again}), and not on the page left for (${left}, ${log}), after the answer (${shown}) or while the page refreshes (${kept.includes(true)})`);
    } finally { await post('/api/language', {code: 'en'}); }
  },
  async 'DASH-87'() {
    let pending = {game_now: 5, now: 'Mon 10:00', max: 'Tue 12:00', memories: 1, diaries: 0, quests: 0, visits: 0}, asked = 0;
    const pg = await open('overview', {routes: {'**/api/v1/rollback': r => { asked++; return r.fulfill({json: {pending}}); }}}), box = () => pg.evaluate(() => !!document.querySelector('#modal.show #rb-box'));
    const opened = await until(box, 6000);
    await hide(pg, true); await sleep(300); asked = 0; pending = null; await sleep(10000);
    const quiet = asked, still = await box();
    await hide(pg, false);
    check(opened && quiet === 0 && still && await until(async () => !await box(), 6000), `DASH-87: the question is open, ${quiet} requests ask for its state while the tab is hidden, and it closes after the return`);
  },
  async 'DASH-11'() {
    const act = await open('actions'), mem = await open(`npc/${SHAWN.uuid}/memories`), trig = await open('triggers');
    await trig.click('tr:has-text("vicenet_gift_diary") button:text-is("YAML")'); await trig.waitForSelector('#ye');
    await stopCompanion();
    await act.locator('#main .tabs a').nth(1).click(); await act.locator('#main label.tog:visible').first().click(); await mem.click('button:has-text("Save memories")'); await trig.click('#modal button:text-is("Delete")'); await sleep(800);
    for (const [what, pg] of [['an action switch', act], ['saved memories', mem], ['a deleted trigger file', trig]]) check(/isn't answering|fetch/i.test(await pg.toast()), `DASH-11: ${what} with ViceNet stopped says why: ${await pg.toast()}`);
    await startCompanion();
  },
  async 'DASH-23'() {
    await stopCompanion(); fs.rmSync(path.join(chain, 'npcs.json'), {force: true}); await startCompanion();
    const pg = await open('translator'); await sleep(500);
    check(!pg.errs.length && (await pg.textContent('#tr-who')).includes('nobody with a bio yet'), `DASH-23: the Translator page opens with nobody known ${(await pg.textContent('#main')).slice(0, 60)}`);
  },
};

(async () => {
  if (await fetch(URL + '/api/i18n').then(() => true, () => false)) { console.error(`port ${PORT} is in use`); process.exit(2); }
  await new Promise(r => llmServer.listen(0, '127.0.0.1', r));
  fs.mkdirSync(path.join(docs, 'GTA VI Mods')); fs.mkdirSync(chain, {recursive: true});
  const base_url = `http://127.0.0.1:${llmServer.address().port}/v1`, role = {provider: 'custom', models: [{name: 'm', temperature: 0.1}], max_tokens: 500, timeout_s: 30};
  write(path.join(work, 'config.json'), {port: PORT, tts_engine: 'off', game_master: false, omnisight_interval_s: 0, language: 'en', whisper_auto_start: false, setup_done: true, hearing_radius: 45,
    providers: [{id: 'custom', name: 'Custom', base_url, chat: true}, {id: 'openrouter', name: 'OpenRouter', base_url, need_key: true, chat: true}], roles: {meta: role, memory: role}});
  write(path.join(chain, 'npcs.json'), {a1: SHAWN, a2: MARIA, a3: person('a3', "D'Andre Lewis")});
  write(path.join(chain, 'employees.json'), {employees: {a3: {key: 'a3', name: "D'Andre Lewis", role: 'bouncer', pay: 50, start: 9, end: 17, status: 'active', terms: 'employed', work_name: 'The club', hired_at: '2026-12-01T10:00:00Z'}}});
  try {
    await startCompanion(); browser = await chromium.launch();
    await post('/api/v1/mods/register', {name: "Larry's Mod"}); await post('/api/fw/triggers/save', trigger('larry.yaml', "Larry's Trig"));
    await post('/api/v1/actions', {name: "Larry's Act", description: 'test', mod: "Larry's Mod"}); await post('/api/v1/packages', {actor: 'a2', packageName: "Larry's Pack"}); await post('/api/v1/packages', {actor: 'a2', packageName: 'two\nlines'});
    for (const id of Object.keys(S)) if (!ONLY.length || ONLY.includes(id)) {
      try { await S[id](); } catch (e) { check(false, `${id}: ${String(e.message || e).split('\n').slice(0, 3).join(' ')}`); }
      await Promise.all(browser.contexts().map(c => c.close()));
    }
  } finally {
    if (browser) await browser.close();
    proc.kill(); llmServer.close(); llmServer.closeAllConnections();
    fs.rmSync(work, {recursive: true, force: true}); fs.rmSync(docs, {recursive: true, force: true});
  }
  process.exit(fails.length ? 1 : 0);
})().catch(e => { console.error(e); process.exit(2); });
