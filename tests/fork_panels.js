'use strict';
const {chromium} = require('playwright');
const {spawn} = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');

const BIN = path.resolve(process.argv[2]), ONLY = process.argv.slice(3);
const PORT = 20000 + process.pid % 20000, URL = `http://127.0.0.1:${PORT}`;
const work = fs.mkdtempSync(path.join(os.tmpdir(), 'vn-')), docs = fs.mkdtempSync(path.join(os.tmpdir(), 'vnd-')), chain = path.join(work, 'saves', 'default'), driver = path.join(work, 'System32', 'nvcuda.dll');
const dict = JSON.parse(fs.readFileSync(path.join(__dirname, '..', 'companion', 'fork_i18n_ru.json'), 'utf8'));
const write = (file, o) => fs.writeFileSync(file, JSON.stringify(o));
const stored = () => JSON.parse(fs.readFileSync(path.join(work, 'config.json'), 'utf8'));
const sleep = ms => new Promise(r => setTimeout(r, ms));
const fails = [], WINDOWS = process.platform === 'win32';
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) fails.push(what); };
const get = async u => (await fetch(URL + u)).json();
const post = async (u, b) => { const r = await fetch(URL + u, {method: 'POST', body: JSON.stringify(b || {})}); if (!r.ok) throw new Error(`${u}: ${r.status} ${await r.text()}`); return r.json().catch(() => ({})); };
const until = async (f, ms = 5000) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(100)) if (await f()) return true; return false; };

const LAST = new Date(new Date().getFullYear() - 1, 11, 5, 14, 30);
const person = (key, name, extra) => ({key, uuid: `00000000-0000-4000-8000-${key.padStart(12, '0')}`, name, first: name.split(' ')[0], last: name.split(' ')[1], spoken: 9, male: true, age: 30, persistent: true, first_seen: LAST, last_seen: LAST, ...extra});
const SHAWN = person('a1', 'Shawn Reed', {trait_values: {friendly: 10, greedy: 10}, traits_by_hand: true, bio: {summary: 'A bartender.', source: 'ai', generated: LAST}});

let proc, browser;
async function open(hash, {store = {}, routes = {}, locale = 'en-US'} = {}) {
  const ctx = await browser.newContext({viewport: {width: 1366, height: 900}, locale}), pg = await ctx.newPage();
  pg.setDefaultTimeout(6000);
  await pg.addInitScript(s => { if (!sessionStorage.length) for (const k in s) sessionStorage.setItem(k, s[k]); }, store);
  for (const u in routes) await pg.route(u, typeof routes[u] === 'function' ? routes[u] : r => r.fulfill({json: routes[u]}));
  pg.errs = []; pg.asks = []; pg.sent = []; pg.gets = []; pg.agree = true;
  pg.on('pageerror', e => pg.errs.push(String(e)));
  pg.on('dialog', d => { pg.asks.push(d.message()); (pg.agree ? d.accept() : d.dismiss()).catch(() => {}); });
  pg.on('request', r => { const p = new globalThis.URL(r.url()).pathname; if (r.method() === 'POST') pg.sent.push([p, r.postData()]); else pg.gets.push(p); });
  await pg.goto(`${URL}/#${hash}`);
  await pg.waitForFunction(() => document.querySelector('#main h1'));
  await sleep(300);
  pg.toast = () => pg.evaluate(() => document.querySelector('#toast.show')?.textContent || '');
  pg.said = async () => { await until(pg.toast, 3000); return pg.toast(); };
  pg.type = (sel, v) => pg.evaluate(([sel, v]) => { const x = document.querySelector(sel); x.value = v; x.dispatchEvent(new Event('input', {bubbles: true})); x.dispatchEvent(new Event('change', {bubbles: true})); }, [sel, String(v)]);
  pg.button = (text, root = '#main') => pg.locator(`${root} button:text-is("${text}")`).first();
  pg.posts = p => pg.sent.filter(([u]) => u === p).length;
  return pg;
}
const patched = change => async r => { const res = await r.fetch(), json = await res.json(); change(json); await r.fulfill({response: res, json}); };
const role = (provider, name) => ({provider, models: [{name, temperature: 0.3}], max_tokens: 500, timeout_s: 30});
const roleList = async () => (await get('/api/providers')).roles;
const setRoles = async pick => post('/api/roles', {roles: Object.fromEntries((await roleList()).map((r, i) => [r.name, pick(r.name, i)]))});
const setSpeech = language => post('/api/roles', {roles: {}, stt: {provider: 'openai', model: 'whisper-1', language}});
const TURBO = 'ggml-large-v3-turbo-q5_0.bin', SMALL = 'ggml-small.bin';
const russian = async f => { await post('/api/language', {code: 'ru'}); try { await f(); } finally { await post('/api/language', {code: 'en'}); } };
const nvidia = on => { fs.mkdirSync(path.dirname(driver), {recursive: true}); if (on) fs.writeFileSync(driver, ''); else fs.rmSync(driver, {force: true}); };
const models = (pg, list) => pg.evaluate(s => [...document.querySelectorAll(s + ' option')].map(o => ({file: o.value, text: o.textContent, on: o.selected})), list);
const marked = list => list.filter(o => /recommended|рекомендуется/.test(o.text)).map(o => o.file).join();
const untranslated = (pg, texts) => pg.sent.filter(([u]) => u === '/api/i18n/translate').flatMap(([, b]) => JSON.parse(b).strings).filter(t => texts.test(t)).join();
const next = async (pg, step) => { await pg.button('Save & continue').click(); await pg.locator(`.wzsteps .on:has-text("${step}")`).waitFor(); };

const S = {
  async 'DASH-34'() {
    await setRoles(name => name === 'decisions' ? role('custom', 'own') : name === 'default' ? role('openrouter', 'chosen/model') : role('ollama', 'llama'));
    const pg = await open('setup'); await pg.button('Set up ViceNet').click();
    await pg.locator('.wzcard:has([value=openrouter])').click(); await sleep(400); await next(pg, 'Voices');
    const now = await roleList(), of = name => now.find(r => r.name === name), rest = now.filter(r => !['decisions', 'default'].includes(r.name));
    check(rest.length > 5 && rest.every(r => r.provider === 'openrouter' && JSON.stringify(r.models) === JSON.stringify(r.default.models)) && of('decisions').models[0].name === 'own' && of('default').models[0].name === 'chosen/model',
      `DASH-34: ${rest.filter(r => r.provider === 'openrouter').length} of ${rest.length} roles moved to OpenRouter's defaults, decisions has ${of('decisions').models[0].name}, default has ${of('default').models[0].name}`);
  },
  async 'DASH-19'() {
    const slow = async r => { await sleep(600); await r.continue(); }, pg = await open('overview', {routes: {'**/api/setup': slow}});
    await pg.evaluate(() => { location.hash = '#setup'; }); await sleep(200); await pg.evaluate(() => { location.hash = '#keys'; }); await sleep(1500);
    const title = await pg.locator('#main h1').first().textContent();
    check(!title.startsWith('Setup'), `DASH-19: the keys page opened while the wizard loads shows "${title}"`);
  },
  async 'DASH-66'() {
    await setRoles((name, i) => name === 'default' ? role('openrouter', 'chosen/model') : role('ollama', i > 3 && i < 6 ? 'second' : 'llama')); await setSpeech('');
    await post('/api/tts', {engine: 'openai', provider: 'kokoro', cloning: false});
    const state = () => { const c = stored(); return JSON.stringify([c.roles, c.tts_engine, c.tts_provider, c.voice_cloning, c.stt_provider, c.stt_model, c.stt_language]); }, before = state();
    const pg = await open('setup'); await pg.button('Set up ViceNet').click(); await sleep(400);
    const shown = await pg.evaluate(() => document.querySelector('input[name=llm]:checked')?.value);
    await next(pg, 'Voices'); await next(pg, 'Keybinds'); await pg.button('Finish').click(); await sleep(500);
    check(shown === 'ollama' && state() === before, `DASH-66: the wizard shows ${shown} and walking through it ${state() === before ? 'changes nothing' : 'changed ' + state()}`);
  },
  async 'DASH-40'() {
    for (const provider of ['openai', 'kokoro']) {
      await post('/api/tts', {engine: 'openai', provider, key: provider === 'openai' ? 'sk-test' : '', cloning: false});
      const pg = await open('setup'); await pg.evaluate(() => { WZ.step = 2; render(); }); await pg.locator('#wz-tkey').waitFor(); await next(pg, 'Keybinds');
      check(stored().tts_provider === provider && stored().voice_cloning === false, `DASH-40: ${provider} voices stay ${stored().tts_provider}, cloning ${stored().voice_cloning}`);
    }
  },
  async 'WHIS-13'() {
    for (const gpu of [true, false]) {
      nvidia(gpu);
      const seen = async lang => {
        const pg = await open('whisper'); await sleep(1500);
        const list = await models(pg, '#wm'), sent = untranslated(pg, / MB\)$|Bigger models|What the button does/);
        check(marked(list) === (gpu ? TURBO : SMALL) && (lang === 'en' || list.every(o => o.text.endsWith('МБ)'))) && !sent, `WHIS-13: ${gpu ? 'with' : 'without'} NVIDIA in ${lang}, the page marks ${marked(list)}, sent for translation: "${sent}"`);
      };
      await seen('en'); await russian(() => seen('ru'));
    }
    nvidia(true);
    const pg = await open('whisper', {routes: {'**/api/fw/whisper/install': {}}});
    await pg.selectOption('#wm', SMALL); await pg.locator('#wg').uncheck(); await pg.locator('#main button.primary').click(); await pg.said(); await sleep(700);
    const kept = [(await models(pg, '#wm')).find(o => o.on).file, await pg.locator('#wg').isChecked(), pg.sent.find(([u]) => u === '/api/fw/whisper/install')[1]].join();
    check(kept === `${SMALL},false,${JSON.stringify({model: SMALL, gpu: false})}`, `WHIS-13: another choice stays on the Whisper page after Install: ${kept}`);
  },
  async 'WHIS-16'() {
    const cases = [[true, {}, TURBO, true], [false, {}, SMALL, null], [true, {selected_model: 'ggml-small.en.bin'}, 'ggml-small.en.bin', true], [true, {selected_model: 'ggml-base.bin'}, 'ggml-base.bin', true], [true, {selected_model: 'ggml-medium.bin'}, 'ggml-medium.bin', true], [true, {exe: 'whisper-server.exe', gpu: false, selected_model: 'ggml-base.en.bin'}, 'ggml-base.en.bin', false], [false, {exe: 'whisper-server.exe', gpu: true, selected_model: TURBO}, TURBO, true]];
    for (const [gpu, now, model, build] of cases) {
      nvidia(gpu);
      const seen = async lang => {
        const pg = await open('setup', {routes: {'**/api/fw/whisper': patched(w => Object.assign(w, now)), '**/api/settings': patched(c => { c.whisper_model = now.selected_model || c.whisper_model; }), '**/api/fw/whisper/install': {}}});
        await pg.evaluate(() => { WZ.step = 2; WZ.stt = 'whisper_local'; render(); }); await pg.locator('#wz-wm').waitFor(); await sleep(1500);
        const list = await models(pg, '#wz-wm'), box = await pg.evaluate(() => document.querySelector('#wz-wg')?.checked ?? null), early = pg.posts('/api/fw/whisper/install'), text = await pg.locator('.kv:has(#wz-wm)').innerText(), sent = untranslated(pg, / MB\)$|^(Downloads once.*|Local Whisper|Install local Whisper|NVIDIA GPU build.*)$/);
        await pg.evaluate(() => { location.hash = '#whisper'; }); await pg.locator('#wm').waitFor();
        const file = (await models(pg, '#wm')).find(o => o.on).file, cuda = await pg.locator('#wg').isChecked(), none = !pg.posts('/api/fw/whisper/install');
        check(file === model && cuda === !!build && none, `WHIS-13: ${gpu ? 'with' : 'without'} NVIDIA and ${JSON.stringify(now)} in ${lang}, the Whisper page selects ${file}, GPU build ${cuda}`);
        await pg.evaluate(() => { location.hash = '#setup'; }); await pg.locator('#wz-wm').waitFor();
        await pg.locator('#wz-wm ~ button').click(); const said = await pg.said(), asked = pg.sent.find(([u]) => u === '/api/fw/whisper/install')?.[1];
        check(marked(list) === (gpu ? TURBO : SMALL) && list.find(o => o.on).file === model && box === build && !early && /9 .*735 /.test(text) && asked === JSON.stringify({model, gpu: !!build}) && !sent && (lang === 'en' || said.startsWith('Whisper устанавливается')),
          `WHIS-16: ${gpu ? 'with' : 'without'} NVIDIA and ${JSON.stringify(now)} in ${lang}, the wizard shows ${list.find(o => o.on).file}, GPU build ${box}, ${early} requests before the press, then ${asked}, "${said}", sent for translation: "${sent}"`);
      };
      await seen('en'); await russian(() => seen('ru'));
    }
    nvidia(true);
    const pg = await open('setup', {routes: {'**/api/fw/whisper/install': {}}}); await pg.evaluate(() => { WZ.step = 2; WZ.stt = 'whisper_local'; render(); });
    await pg.selectOption('#wz-wm', SMALL); await pg.click('#wz-wg'); await pg.locator('.wzcard:has([value=off])').click(); await sleep(600);
    await pg.locator('#wz-wm ~ button').click(); await pg.said(); const asked = pg.sent.find(([u]) => u === '/api/fw/whisper/install')[1];
    check(asked === JSON.stringify({model: SMALL, gpu: false}), `WHIS-16: another choice stays after the page is drawn again: ${asked}`);
  },
  async 'WHIS-17'() {
    await post('/api/roles', {roles: {}, stt: {provider: 'whisper_local', model: '', language: ''}});
    const press = async (button, routes) => {
      const pg = await open('overview', {routes: {...routes, '**/api/fw/whisper/*': {}}});
      const hint = await pg.locator(`.todo .it:has(button:text-is("${button}")) .why`).textContent(); await pg.button(button).click(); await sleep(700);
      return [new globalThis.URL(pg.url()).hash, pg.posts('/api/fw/whisper/install'), pg.posts('/api/fw/whisper/start'), /The Whisper page shows/.test(hint) && !/\d/.test(hint), /9 MB.*735 MB/.test(await pg.locator('#main').textContent())].join();
    };
    const install = await press('Install Whisper'), start = await press('Start Whisper', {'**/api/fw/todo': patched(l => { l.find(x => x.kind === 'whisper').button = 'Start Whisper'; })});
    check(install === '#whisper,0,0,true,true' && start === '#overview,0,1,true,false', `WHIS-17: page, installs, starts, hint without a size and sizes on the page after Install Whisper are ${install}, after Start Whisper ${start}`);
  },
  async 'DASH-35'() {
    await post('/api/tts', {engine: 'qwen3tts', provider: 'qwen3tts'}); await post('/api/fw/qwen3tts/settings', {language: 'Russian'});
    const pg = await open('providers'); await pg.locator('#qwen-l').waitFor({state: 'attached'});
    await pg.type('#qwen-l', 'Auto'); await sleep(700); const first = stored().qwen3tts_language;
    await pg.evaluate(() => document.querySelector('#qwen-s').click()); await sleep(700);
    const shown = await pg.evaluate(() => document.querySelector('#qwen-l').value);
    check(first === 'Auto' && shown === 'Auto' && stored().qwen3tts_language === 'Auto', `DASH-35: the language is ${first}, then shown as ${shown} and stored as ${stored().qwen3tts_language}`);
  },
  async 'DASH-36'() {
    const drafts = Array.from({length: 40}, (_, i) => ({id: 'v' + i, name: 'Voice ' + i, kind: 'stock', age: 30, style: 'calm'})), job = {running: false, phase: 'done', total: 40, done: 40, started: 'one', drafts};
    const pg = await open('voices', {store: {'vn-vt': 'designed'}, routes: {'**/api/voices/account?*': [{id: 'v0', name: 'Voice 0', kind: 'stock'}], '**/api/voices/account/describe*': r => r.fulfill({json: job}), '**/api/voices/account/catalog': {added: 40}}});
    const shown = async () => { await pg.evaluate(() => { closeModal(); vwOpen('inworld'); }); await pg.locator('#vr-u0, .vw-cb').first().waitFor(); return pg.locator('[id^=vr-u]').count(); };
    const first = await shown(); await pg.button('← Back to the list', '#modal').click(); await sleep(200); const back = await pg.locator('.vw-cb').count(), again = await shown();
    await pg.button('Dismiss them all', '#modal').click(); await sleep(200); const dismissed = await pg.locator('.vw-cb').count(), after = await shown();
    job.started = 'two'; const second = await shown(); await pg.locator('#modal button:has-text("Import into")').click(); await pg.locator('#modal:has-text("40 added")').waitFor();
    check(JSON.stringify([first, back, again, dismissed, after, second, await shown()]) === '[40,1,40,1,0,40,0]' && !pg.posts('/api/voices/account/describe'),
      `DASH-36: finished descriptions are reviewed until imported or dismissed: ${[first, back, again, dismissed, after, second]}`);
  },
  async 'DASH-37'() {
    await post('/api/fw/knowledge', [{id: 'k1', title: 'Old title', content: 'x', enabled: true}]);
    const pg = await open('knowledge', {routes: {'**/api/fw/lore/reload': {records: 5}, '**/api/fw/knowledge/restore': {restored: 1}}});
    const title = '#kn input[placeholder=title]', now = () => pg.evaluate(s => document.querySelector(s)?.value, title);
    await pg.type(title, 'New title'); await pg.button('Reload pack').click(); await sleep(700); const first = await now();
    pg.agree = false; await pg.button('Restore deleted defaults').click(); await sleep(700);
    const refused = pg.posts('/api/fw/knowledge/restore'), second = await now(), asked = pg.asks.length;
    pg.agree = true; await pg.button('Restore deleted defaults').click(); await sleep(700);
    check(first === 'New title' && second === 'New title' && asked === 1 && !refused && pg.posts('/api/fw/knowledge/restore') === 1, `DASH-37: the unsaved title is "${first}", then "${second}" after ${asked} refused question and ${refused} requests`);
  },
  async 'DASH-45'() {
    await post('/api/fw/knowledge', [{id: 'k1', title: 'One', content: 'x', enabled: true}]);
    const pg = await open('knowledge'); await pg.button('Expand all').click();
    for (let i = 0; i < 2; i++) { await pg.locator('#kn button[title=Duplicate]').first().click(); await sleep(100); }
    await pg.button('Save').click(); await sleep(500);
    const list = (await get('/api/fw/memory')).knowledge.filter(k => k.title === 'One');
    check(list.length === 3 && new Set(list.map(k => k.id)).size === 3, `DASH-45: ${list.length} entries are stored after two copies: ${list.map(k => k.id)}`);
  },
  async 'DASH-38'() {
    const pg = await open('prompts', {store: {'vn-prompt': 'dialogue_system'}, routes: {'**/api/fw/prompt/preview': r => r.fulfill({json: {npc: 'Shawn', messages: r.request().postDataJSON().body ? [{role: 'user', content: 'EDITED'}] : [{role: 'system', content: 'SAVED'}, {role: 'user', content: 'SAVED'}]}})}});
    await pg.type('#pe', 'a new text'); await pg.evaluate(() => previewPrompt('dialogue_system')); const text = await pg.textContent('#pv');
    check(text.includes('Preview of the edited text · Shawn') && text.indexOf('EDITED') >= 0 && text.indexOf('made with the saved version') > text.indexOf('EDITED') && text.indexOf('SAVED') > text.indexOf('made with'), `DASH-38: the preview reads "${text.slice(0, 140)}"`);
  },
  async 'DASH-39'() {
    const cell = async ({engine = 'elevenlabs', cloning = true, key = 'saved', row = 'game:1A2B3C4D'}) => {
      const pg = await open('voices', {store: {'vn-vt': 'elevenlabs'}, routes: {'**/api/fw/voice-samples': patched(d => Object.assign(d, {engine, cloning, rows: [{key: row, files: ['a.wav'], seconds: 30, need: 5, names: ['Ana']}]})),
        '**/api/providers': patched(d => { d.elevenlabs_key = key; d.providers.forEach(p => { if (p.id === 'elevenlabs') p.api_key = ''; }); })}});
      const text = await pg.locator('.selrow-vr td:nth-child(7)').textContent(); await pg.context().close(); return text.trim();
    };
    const seen = await Promise.all([{}, {engine: 'piper'}, {cloning: false}, {key: ''}, {row: 'npc:pc:072B3FF4'}].map(cell));
    check(seen[0] === 'clones automatically in a moment' && seen.slice(1).every(t => t === 'ready to clone'), `DASH-39: the voices read ${JSON.stringify(seen)}`);
  },
  async 'DASH-41'() {
    for (const language of ['', 'ru']) {
      await setSpeech(language); const pg = await open('whisper'); await pg.button('Use it').click(); await sleep(500);
      check(stored().stt_language === language && stored().stt_provider === 'whisper_local', `DASH-41: "${language}" stays "${stored().stt_language}" with ${stored().stt_provider}`);
    }
  },
  async 'DASH-42'() {
    const engine = e => patched(d => { d.tts.engine = e; }), busy = patched(d => Object.assign(d, {installed: true, running: true, ready: false, installing: false}));
    const run = async (hash, url, routes, save, times) => {
      const pg = await open(hash, {routes}); await sleep(1500);
      for (let i = 0; i < times; i++) { await pg.evaluate(save); await sleep(120); }
      await sleep(500); pg.gets.length = 0; await sleep(8000); return pg.gets.filter(u => u === url).length;
    };
    const boxes = [['Pocket-TTS', 'providers', '/api/fw/pockettts', {'**/api/providers': engine('pockettts'), '**/api/fw/pockettts': busy, '**/api/fw/pockettts/settings': {}}, 'pocketSave()'],
      ['Qwen3-TTS', 'providers', '/api/fw/qwen3tts', {'**/api/providers': engine('qwen3tts'), '**/api/fw/qwen3tts': busy, '**/api/fw/qwen3tts/settings': {}}, 'qwenSave()'],
      ['the Living World', 'triggers', '/api/fw/livingworld', {'**/api/fw/livingworld': r => r.request().method() === 'POST' ? r.fulfill({json: {}}) : patched(d => Object.assign(d, {on: true, running: false, starting: false}))(r)}, "document.querySelector('#llw-card input').dispatchEvent(new Event('change'))"]];
    const seen = await Promise.all(boxes.flatMap(([, ...box]) => [run(...box, 0), run(...box, 4)]));
    boxes.forEach(([name], i) => check(seen[2 * i] > 0 && seen[2 * i + 1] <= seen[2 * i] + 1, `DASH-42: ${name} is asked ${seen[2 * i + 1]} times after four saves and ${seen[2 * i]} times without`));
  },
  async 'DASH-43'() {
    const job = {running: true, phase: 'Describing', total: 9, done: 1, drafts: [], started: 'one'}, bulk = {running: true, provider: 'inworld', total: 9, done: 1, failed: 0, results: []};
    const slow = json => async r => { await sleep(400); await r.fulfill({json}); };
    const seen = await Promise.all([["vwOpen('inworld')", 'Describing'], ["VW.bcShown=true;modal('');bcPoll('inworld')", 'Cloning 2 of 9']].map(async ([start, text]) => {
      const pg = await open('voices', {store: {'vn-vt': 'designed'}, routes: {'**/api/voices/account?*': [], '**/api/voices/account/describe*': slow(job), '**/api/fw/voice-samples/bulk': slow(bulk)}});
      await pg.evaluate(s => { eval(s); }, start); await pg.locator(`#modal:has-text("${text}")`).waitFor();
      const last = pg.gets.length; await until(() => pg.gets.length > last); await sleep(100);
      await pg.evaluate(() => { closeModal(); modal('<p id="other">another window</p>'); }); await sleep(10000);
      return pg.locator('#modal.show #other').count();
    }));
    check(seen.join() === '1,1', `DASH-43: the window opened after a description and a bulk clone stays: ${seen}`);
    const pg = await open('voices', {store: {'vn-vt': 'designed'}, routes: {'**/api/voices/account?*': slow([]), '**/api/voices/account/describe*': slow({running: false, drafts: []})}});
    await pg.evaluate(() => { vwOpen('inworld'); closeModal(); }); await sleep(1500);
    check(await pg.locator('#modal.show').count() === 0, 'DASH-43: a window closed while it loads stays closed');
    let cloning = false;
    const starting = await open('voices', {store: {'vn-vt': 'designed'}, routes: {'**/api/voices/account?*': [{id: 'v0', name: 'Voice 0'}], '**/api/voices/account/describe*': r => slow(r.request().method() === 'POST' ? {} : job)(r),
      '**/api/fw/voice-samples/bulk': r => r.request().method() === 'POST' ? (cloning = true, slow({})(r)) : slow(cloning ? bulk : {})(r),
      '**/api/fw/voice-samples/bulk/plan?*': [{key: 'game:1', ready: true, seconds: 30, need: 20, names: ['Ana'], files: ['a.wav']}]}});
    const left = [];
    for (const start of ["bcOpen('inworld').then(()=>{document.querySelector('#modal button.primary').click();closeModal()})", "VW={p:'inworld'};modal('<input class=vw-cb type=checkbox checked value=v0>');vwDescribe();closeModal()"]) {
      await starting.evaluate(s => { eval(s); }, start); await sleep(2000); left.push(await starting.locator('#modal.show').count());
    }
    check(left.join() === '0,0', `DASH-43: a window closed while a clone or a description starts stays closed: ${left}`);
  },
  async 'DASH-44'() {
    await post('/api/fw/memory/add', {id: 'a1', content: 'A quiet day.', importance: 0.6});
    for (const [end, text] of [[{state: 'done'}, 'Switched; memories re-embedded.'], [{state: 'failed', error: 'no such model'}, 'Not changed: no such model']]) {
      let job = {state: 're-embedding', done: 1, total: 9};
      const pg = await open('memory', {routes: {'**/api/fw/embedding': patched(d => { d.job = job; })}}), save = '#main button[onclick="embedSave()"]';
      const locked = await pg.locator(save).isDisabled(); await sleep(1000); job = end; const at = Date.now();
      const done = await until(async () => (await pg.textContent('#main')).includes(text) && !await pg.locator(save).isDisabled());
      check(locked && done, `DASH-44: the card says "${text}" ${done ? `${Date.now() - at} ms after the end` : 'never'}`); await pg.context().close();
    }
  },
  async 'DASH-46'() {
    const pg = await open('voices', {store: {'vn-vt': 'elevenlabs'}, routes: {'**/api/fw/voice-samples/upload*': {file: 'a.wav'}}}), file = {name: 'a.wav', mimeType: 'audio/wav', buffer: Buffer.from('RIFF')};
    const choose = () => pg.locator('#vs-k + input[type=file]').setInputFiles(file);
    await choose(); const said = await pg.said(), empty = await pg.evaluate(() => document.querySelector('#vs-k + input').value);
    await pg.fill('#vs-k', 'game:1A2B3C4D'); await choose(); await until(() => pg.posts('/api/fw/voice-samples/upload'));
    check(said.startsWith('Type who the recording is for') && empty === '' && pg.posts('/api/fw/voice-samples/upload') === 1, `DASH-46: without a key the page says "${said}", then sends ${pg.posts('/api/fw/voice-samples/upload')} recording`);
    const src = fs.readFileSync(path.join(__dirname, '..', 'companion', 'web', 'fork_panels.js'), 'utf8'), texts = [...src.matchAll(/^const [A-Z_]+='([^']+)';$/gm)].map(m => m[1]);
    for (const text of [...texts, 'Taken off', 'ready to clone', 'Dismiss them all']) check(texts.length > 3 && /[а-я]/i.test(dict[text] || ''), `DASH-46: "${text}" has a Russian entry`);
  },
  async 'DASH-47'() {
    let pg = await open('apidoc'); await pg.locator('#main .md h1').waitFor();
    check(!(await pg.locator('#main .md p').allTextContents()).some(t => t.startsWith('#')) && await pg.locator('#main .md h3').count() > 0, 'DASH-47: no heading of the API page shows its #');
    for (const [hash, button, dir] of [['actions', 'New action', 'actions'], ['triggers', 'New trigger', 'triggers']]) {
      pg = await open(hash); await pg.button(button).click(); const line = (await pg.inputValue('#ye')).split('\n')[0];
      check(line.endsWith(`${dir}/<name>.yaml`), `DASH-47: a new file starts with "${line}"`);
    }
    const call = {id: 1, time: new Date(), kind: 'vision', role: 'vision', provider: 'custom', model: 'm', who: 'Ana', latency_ms: 5, status: 200, tokens: 9, request: [{role: 'user', content: [{type: 'text', text: 'What is here?'}]}], response: 'A pier'};
    pg = await open('calls', {routes: {'**/api/calls': [call], '**/api/calls?*': [call], '**/api/calls/1': call}});
    await pg.evaluate(() => { document.querySelector('#main').insertAdjacentHTML('beforeend', '<table><tr id="call-1" style="display:none"><td></td></tr></table>'); return showCall(1); });
    const text = await pg.evaluate(() => document.querySelector('[id=call-1][style=""]').textContent);
    check(text.includes('What is here?') && !text.includes('[object Object]'), 'DASH-47: a vision call shows its request as text');
  },
  async 'DASH-48'() {
    const pg = await open(`npc/${SHAWN.uuid}/day`, {routes: {'**/api/fw/outfits/a1': {done: 'red shirt'}, '**/api/character/schedule': r => r.fulfill({status: 502, json: {error: 'no AI'}})}});
    await pg.evaluate(() => clothOp('a1', {op: 'off', items: ['x']})); const said = await pg.toast();
    check(said === 'Taken off', `DASH-48: after a red shirt is taken off the page says "${said}"`);
    const b = pg.locator('#main button[onclick*="character/schedule"]'), label = await b.textContent(); await b.click(); await sleep(500);
    check(await b.textContent() === label && await b.isEnabled(), `DASH-48: the button reads "${await b.textContent()}" again`);
  },
  async 'DASH-49'() {
    const pg = await open(`npc/${SHAWN.uuid}/traits`); await pg.locator('.trow').first().waitFor();
    await pg.evaluate(() => { traitSet('friendly', 60, true); traitSet('greedy', -60, true); }); await sleep(1000);
    const v = (await get('/api/fw/npc/a1/traits')).values;
    check(v.friendly === 60 && v.greedy === -60, `DASH-49: friendly is ${v.friendly} and greedy ${v.greedy}`);
  },
  async 'DASH-50'() {
    await post('/api/v1/mods/register', {name: 'Bank Mod'}); await post('/api/v1/actions', {name: 'PayOut', description: 'test', mod: 'Bank Mod', callbackUrl: 'http://127.0.0.1:9/'});
    const pg = await open('apimod/bank%20mod', {routes: {'**/api/fw/actions/run': {}}});
    await pg.locator('[id^=am-prm-]').first().fill('{"amount":50,"to":"Ana"}'); await pg.button('Run it now').click(); await sleep(400);
    const params = JSON.parse(pg.sent.find(([u]) => u === '/api/fw/actions/run')[1]).Params;
    check(params.amount === '50' && params.to === 'Ana', `DASH-50: ViceNet, which reads texts, gets ${JSON.stringify(params)}`);
  },
  async 'DASH-51'() {
    await post('/api/language', {code: 'ru'});
    try { for (const hash of ['providers', 'keys']) {
      const pg = await open(hash); await sleep(1200);
      const wide = await pg.evaluate(() => [...document.querySelectorAll('#main table')].filter(t => t.offsetWidth).map(t => t.offsetWidth - (document.querySelector('#main').clientWidth - 64)));
      check(wide.length > 0 && wide.every(w => w <= 0), `DASH-51: the tables of ${hash} are ${wide} px wider than the page`);
    } } finally { await post('/api/language', {code: 'en'}); }
  },
  async 'DASH-55'() {
    const pg = await open('overview'), text = await pg.evaluate(() => intelNowHTML({stories: [{who: 'Ana', target: 'you', label: 'visit', state: 'driving', live: true, age: '5 minutes ago'}]}));
    check(text.includes('started 5 minutes ago<'), `DASH-55: the card says "${text.match(/started[^<]*/)[0]}"`);
  },
  async 'DASH-56'() {
    for (const [name, engine, kind] of [['Qwen3-TTS', 'qwen3tts', 'qwen'], ['Pocket-TTS', 'pockettts', 'pocket']]) {
      const pg = await open('providers', {store: {['vn-mg-' + kind]: '1'}, routes: {'**/api/providers': patched(d => { d.tts.engine = engine; }), [`**/api/fw/${engine}`]: patched(d => Object.assign(d, {installed: true})), [`**/api/fw/ttsmanage/${kind}`]: {exists: true, dir: 'x', sizes: {}}}});
      await pg.locator('#main button:text-is("Reinstall")').first().dispatchEvent('click'); await sleep(400);
      check(pg.asks.some(a => a.includes(`Reinstall ${name}?`)) && pg.sent.some(([u, b]) => u === `/api/fw/ttsmanage/${kind}` && b.includes('"reinstall"')), `DASH-56: Reinstall of ${name} asks and is sent ${pg.errs}`);
    }
  },
  async 'DASH-57'() {
    const pct = {pct: 10, step: 'Downloading', total: 1e8, done: 1e7}, pg = await open('whisper', {routes: {'**/api/fw/whisper': patched(d => Object.assign(d, {installing: true, progress: pct})), '**/api/fw/whisper/install': {}}});
    const hide = on => pg.evaluate(on => { for (const [k, v] of [['hidden', on], ['visibilityState', on ? 'hidden' : 'visible']]) Object.defineProperty(document, k, {value: v, configurable: true}); document.dispatchEvent(new Event('visibilitychange')); }, on);
    await pg.evaluate(() => whInstall()); await sleep(1000); await hide(true); await sleep(300); pg.gets.length = 0; await sleep(10000);
    const asked = pg.gets.filter(u => u === '/api/fw/whisper').length; pct.pct = 70; pct.done = 7e7; await hide(false);
    const shown = await until(async () => await pg.locator('#main .bar > div[style*="70%"]').count() > 0);
    check(asked === 0 && shown, `DASH-57: a hidden tab asks ${asked} times, and shows the progress after the return: ${shown}`);
  },
  async 'DASH-58'() {
    await post('/api/player/bio', {items: ['phone', 'map']});
    const pg = await open('player', {store: {'vn-pedit': '1'}}); await pg.locator('#pl-items').waitFor();
    await pg.type('#pl-items', 'phone, map, gum'); await post('/api/player/bio', {items: ['phone', 'lighter']}); await sleep(5500);
    await pg.evaluate(() => { savePlayerBio(); savePlayerBio(); }); await sleep(600);
    check(stored().player_items.slice().sort().join() === 'gum,lighter,phone', `DASH-58: the stored items are ${stored().player_items}`);
    await pg.route('**/api/player/bio', async r => { if (r.request().method() === 'GET') await sleep(800); await r.continue(); });
    const save = async item => { await pg.evaluate(() => { sessionStorage.setItem('vn-pedit', '1'); render(); }); await pg.locator('#pl-items').waitFor(); await sleep(1000); await pg.type('#pl-items', item); await pg.evaluate(() => { savePlayerBio(); }); };
    await save('rope'); await sleep(1100); await pg.evaluate(() => { location.hash = '#log'; }); await sleep(1500); await pg.evaluate(() => { location.hash = '#player'; }); await sleep(1500);
    await save('torch');
    check(await until(() => stored().player_items.join() === 'torch', 3000), `DASH-58: a save after the page was left during the last one stores ${stored().player_items}`);
  },
  async 'DASH-61'() {
    const scripts = [{hash: 'AA11', starts: 1, running: true, last_start: new Date(), where: 'x', label: ''}], streets = [{hash: 'BB22', name: '', near: 'x', label: ''}];
    for (const [hash, store, url, list, add, field, save] of [['scripts', {}, '**/api/scripts', scripts, {...scripts[0], hash: 'CC33'}, '#sl-AA11', 'AA11'], ['assets', {'vn-at': 'streets'}, '**/api/fw/streets', streets, {...streets[0], hash: 'CC33'}, '#st-BB22', 'BB22']]) {
      const what = hash === 'scripts' ? 'script' : 'street', label = () => (stored()[what + '_labels'] || {})[save];
      const pg = await open(hash, {store, routes: {[url]: r => r.fulfill({json: list.map(x => ({...x, label: x.hash === save ? label() || '' : ''}))})}});
      await pg.locator(field).waitFor(); await pg.type(field, ' a robbery '); await pg.locator(field).locator('xpath=..').locator('button').click(); await sleep(400);
      list.push(add); await pg.evaluate(() => { softRender(); }); const appeared = await until(async () => await pg.locator(field.replace(save, 'CC33')).count() > 0, 3000), shown = await pg.inputValue(field);
      list.splice(0, 1); await pg.evaluate(() => { softRender(); }); const gone = await until(async () => await pg.locator(field).count() === 0, 3000);
      check(label() === 'a robbery' && shown === 'a robbery' && appeared && gone, `DASH-61: the ${what} label is stored as "${label()}" and shown as "${shown}", a new ${what} appears: ${appeared}, an old one goes: ${gone}`);
    }
  },
  async 'DASH-62'() {
    const contact = (vn_id, name) => ({vn_id, name, level: 'friend', last: ''}); let list = [contact('vn-1', 'Shawn'), contact('vn-2', 'Maria')];
    const pg = await open('phone', {routes: {'**/api/v1/phone/contacts': r => r.fulfill({json: list}), '**/api/v1/phone/threads/*': r => { const id = r.request().url().split('/').pop(); return r.fulfill({json: {name: id === 'vn-1' ? 'Shawn' : 'Maria', contact: id, messages: []}}); }}});
    await pg.type('#ph-in', 'for Shawn only'); list = [list[1]]; await pg.evaluate(() => { softRender(); }); await sleep(1500);
    const [text, to] = await pg.evaluate(() => [document.querySelector('#ph-in').value, document.querySelector('#ph-in').getAttribute('onkeydown')]);
    check(text === '' || to.includes('vn-1'), `DASH-62: "${text}" is in a field that sends to ${to.match(/vn-\d/)}`);
  },
  async 'DASH-63'() {
    await post('/api/settings', {gm_text_minutes: 45}); const pg = await open('phone'), f = '#main input[type=number]';
    await pg.type(f, ''); const said = await pg.said();
    check(stored().gm_text_minutes === 45 && said.startsWith('This field needs a number'), `DASH-63: a cleared pause keeps ${stored().gm_text_minutes} and says "${said}"`);
    await pg.type(f, 30); check(await until(() => stored().gm_text_minutes === 30), 'DASH-63: a typed pause is stored');
  },
  async 'DASH-64'() {
    await post('/api/language', {code: 'ru'});
    try {
      const pg = await open('npcs'); await sleep(1500);
      const dates = await pg.locator('#main .ts').allTextContents(), sent = pg.sent.filter(([u]) => u === '/api/i18n/translate').map(([, b]) => b).join();
      check(dates.some(t => t.includes('5 дек.')) && !/\bDec\b|дек/.test(sent), `DASH-64: the dates read ${JSON.stringify(dates.slice(0, 2))} and ${/\bDec\b|дек/.test(sent) ? 'are' : 'are not'} sent for translation`);
    } finally { await post('/api/language', {code: 'en'}); }
  },
};

(async () => {
  if (await fetch(URL + '/api/i18n').then(() => true, () => false)) { console.error(`port ${PORT} is in use`); process.exit(2); }
  fs.mkdirSync(path.join(docs, 'GTA VI Mods')); fs.mkdirSync(chain, {recursive: true});
  write(path.join(work, 'config.json'), {port: PORT, tts_engine: 'off', game_master: false, omnisight_interval_s: 0, language: 'en', whisper_auto_start: false, setup_done: true});
  write(path.join(chain, 'npcs.json'), {a1: SHAWN});
  try {
    proc = spawn(BIN, ['--dir', work], {stdio: 'ignore', env: {...process.env, VICENET_DOCS: docs, ...!WINDOWS && {SystemRoot: work}}});
    if (!await until(() => fetch(URL + '/api/i18n').then(r => r.ok, () => false), 20000)) throw new Error('the companion did not start');
    browser = await chromium.launch();
    for (const id of Object.keys(S)) if (!ONLY.length || ONLY.includes(id)) {
      if (WINDOWS && id.startsWith('WHIS')) { console.log(`skip ${id}: it replaces SystemRoot, which Windows needs`); continue; }
      try { await S[id](); } catch (e) { check(false, `${id}: ${String(e.message || e).split('\n').slice(0, 3).join(' ')}`); }
      await Promise.all(browser.contexts().map(c => c.close()));
    }
  } finally {
    if (browser) await browser.close();
    proc.kill(); fs.rmSync(work, {recursive: true, force: true}); fs.rmSync(docs, {recursive: true, force: true});
  }
  process.exit(fails.length ? 1 : 0);
})().catch(e => { console.error(e); process.exit(2); });
