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
const saved = () => JSON.parse(fs.readFileSync(path.join(work, 'config.json'), 'utf8'));
const fails = [], errs = [], sent = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) fails.push(what); };
const cyr = s => /[\u0400-\u04FF]/.test(s);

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

    await pg.goto(URL + '/#plugins'); await pg.waitForTimeout(1500);
    await pg.evaluate("sessionStorage.setItem('vn-plugin','intel');render()"); await pg.waitForTimeout(1500);
    await pg.evaluate("plugSave('intel')"); await pg.waitForTimeout(800);
    const pick = ((((saved().plugins || {}).intel || {}).settings) || {}).pick_close;
    check(pick === 'Only near home/work' && posts.some(b => b.includes('"Only near home/work"')), `CHOICE-2: the intel plugin's pick_close stays Only near home/work (${pick})`);
    await pg.evaluate("sessionStorage.removeItem('vn-plugin')");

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
    await pg.unroute('**/api/apps'); await pg.unroute('**/api/i18n');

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

    const title = await pg.title();
    check(cyr(title), `the page title is translated: ${title}`);

    const dict = (await (await fetch(URL + '/api/i18n')).json()).dict;
    await pg.goto(URL + '/#npcs'); await pg.waitForTimeout(1500);
    const names = await pg.evaluate(`(()=>{const m=document.querySelector('#main');m.insertAdjacentHTML('afterbegin','<div class="card detail"><h2 id="fn-h">Ray Reyes <span></span></h2></div><table><tr><td><b id="fn-row">Ray Reyes</b></td></tr></table>');
      i18nWalk(m);return [document.querySelector('#fn-row').textContent,document.querySelector('#fn-h').textContent.trim()]})()`);
    check(dict['\u0000name:Ray Reyes'] === 'Рэй Рейес' && names[0] === 'Рэй Рейес' && names[1] === 'Рэй Рейес (Ray Reyes)' && !sent.some(s => s.includes('Ray Reyes')),
      `CYRNAME-10: the list row and the person's page show the name form from /api/i18n ${JSON.stringify(names)}`);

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
