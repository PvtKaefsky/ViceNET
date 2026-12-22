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
const nearby = async r => { const res = await r.fetch(); await r.fulfill({response: res, json: {...await res.json(), nearby: [MARIA, SHAWN].map(p => ({UUID: p.uuid, id: p.uuid, name: p.name, distance: 3}))}}); };

const S = {
  async 'DASH-9'() {
    const pg = await open(`npc/${SHAWN.uuid}`), sent = (p, part = '') => pg.sent.some(([u, b]) => u === p && (b || '').includes(part));
    const ok = (what, v) => check(v && !pg.errs.length, `DASH-9: ${what} ${pg.errs.splice(0).join()}`);
    const go = async (hash, sel) => { await pg.evaluate(h => { closeModal(); sessionStorage.removeItem('vn-plugin'); if (location.hash === '#' + h) render(); else location.hash = h; }, hash); await pg.waitForSelector(sel, {state: 'attached'}); };
    await pg.click('button:text-is("Set Home here")'); await sleep(300);
    ok("Set Home here for Shawn O'Malley", pg.asks.some(a => a.includes("Shawn O'Malley")) && sent('/api/fw/npc/a1/homework', 'set_home'));
    await go(`npc/${SHAWN.uuid}/bios`, 'button:text-is("Design Bio with AI")');
    await pg.click('button:text-is("Design Bio with AI")'); await sleep(300);
    ok('Design Bio opens with the name', (await pg.textContent('#modal')).includes("Shawn O'Malley"));
    await go('plugins', '.hublist'); await pg.evaluate("sessionStorage.setItem('vn-plugin','sever');render()");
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
