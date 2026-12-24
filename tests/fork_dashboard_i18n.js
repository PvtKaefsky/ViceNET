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
const STEPS = ['completed', 'failed', 'inactive', 'skipped'].map((status, i) => ({...drive, id: `objective_${i + 1}`, status, ...i === 0 && {description: "Drive Ray Reyes to Ray's place"}}));
const employee = (key, name, extra) => ({key, name, role: 'guard', desc: '', pay: 100, start: 9, end: 17, outfit: 'none', work_name: 'Rusty Anchor', hired_at: now, status: 'active', terms: 'employed', level: 1, ...extra});
store('npcs.json', {[RAY]: person(RAY, 1, 'Ray Reyes'), 'p:ana': person('p:ana', 2, 'Ana Cruz')});
store('relationships.json', {[RAY + '|player']: {a: RAY, b: 'player', a_name: 'Ray Reyes', b_name: 'player', contact: true, familiarity: 10, affinity: 10, first: now, last: now}});
store('phone.json', {threads: {[RAY]: [2, 3, 4].map(n => ({from: 'npc', text: 'Есть работа.', time: now, read: true, source: 'quest', id: `msg_00000${n}`, quest: `quest_00000${n}`}))}});
store('quests/quests.json', {version: 1, next: 7, msgNext: 7, quests: [job(1, 'in_progress', {deadlineGameMinute: 6664}), ...[2, 3, 4].map(n => job(n, 'pending', {expiresAtGameMinute: 6664, ...n === 4 && {rewards: {}}})), job(5, 'failed', {endReason: 'Ray Reyes died', summary: OWN[0], offerText: OWN[1], current: 1, objectives: STEPS}), job(6, 'declined', {decisionMode: 'silent'})]});
store('employees.json', {employees: {[RAY]: employee(RAY, 'Ray Reyes', {manager: true}), 'p:ana': employee('p:ana', 'Ana Cruz')}, roles: {guard: {name: 'guard', desc: '', outfit_from: 'Ray Reyes', outfit_key: 'k', pieces: ['1:2']}}, ledgers: {}});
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

    const title = await pg.title();
    check(cyr(title), `the page title is translated: ${title}`);

    const dict = (await (await fetch(URL + '/api/i18n')).json()).dict;
    await pg.goto(URL + '/#npcs'); await pg.waitForTimeout(1500);
    const names = await pg.evaluate(`(()=>{const m=document.querySelector('#main');m.insertAdjacentHTML('afterbegin','<div class="card detail"><h2 id="fn-h">Ray Reyes <span></span></h2></div><table><tr><td><b id="fn-row">Ray Reyes</b></td></tr></table>');
      i18nWalk(m);return [document.querySelector('#fn-row').textContent,document.querySelector('#fn-h').textContent.trim()]})()`);
    check(dict['\u0000name:Ray Reyes'] === 'Рэй Рейес' && names[0] === 'Рэй Рейес' && names[1] === 'Рэй Рейес (Ray Reyes)' && !sent.some(s => s.includes('Ray Reyes')),
      `CYRNAME-10: the list row and the person's page show the name form from /api/i18n ${JSON.stringify(names)}`);

    const NAMES = /Ray Reyes|Ana Cruz|Rusty Anchor|Vice City|ViceNet_\w+|ViceNe[tT]|IntelEngine|BuckMe|Omnisight|Plugin Hub|NPC|API|Ocean Beach|quest_\d+|vn-\d+/g;
    const english = sel => pg.evaluate(([sel, names]) => {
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
    for (const tab of ['active', 'offers', 'history', 'test', 'types', 'settings']) { await open('#quests', ['vn-q-tab', tab]); await russian('#quests ' + tab, '#main', idents); }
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
    await open('#plugins'); await pg.evaluate("sessionStorage.setItem('vn-plugin','sever');render()"); await pg.waitForTimeout(1500);
    for (const tab of ['people', 'places', 'roles']) { await pg.evaluate(t => { severGo(t); empLoad(); }, tab); await pg.waitForTimeout(800); if (tab === 'people') { await pg.evaluate("EMP_EDIT='p:ana';empDraw()"); await pg.waitForTimeout(500); } await russian('employees ' + tab, '#emp-box', ['guard']); }
    await pg.evaluate("sessionStorage.removeItem('vn-plugin')");
    await open('#settings'); await russian('#settings');
    const DRIVE = 'Отвезти: Рэй Рейес, место: дом (Рэй Рейес)', HOME = 'дом (Рэй Рейес)';
    for (const [tab, n, steps] of [
      ['active', 1, [WHY, `1. ▶ ${DRIVE} (сейчас · ${HOME})`, 'отвезите: Рэй Рейес, место: Ocean Beach (ещё 120 фт)', '2. Подождать 5 мин (не начат)']],
      ['offers', 2, [WHY, `1. ${DRIVE} (текущий · ${HOME})`, '2. Подождать 5 мин (не начат)']],
      ['history', 5, [...OWN, ...['выполнено', 'провалено', 'не начат', 'пропущено'].map((st, i) => `${i + 1}. ${DRIVE} (${st} · ${HOME})`)]],
    ]) {
      await pg.evaluate(q => sessionStorage.setItem('vn-q-open', q), `quest_00000${n}`);
      await open('#quests', ['vn-q-tab', tab]); await russian(`a job opened on ${tab}`, '#main', [], 'DASH-74');
      const [shown, kept] = await pg.evaluate(() => { const c = [...document.querySelectorAll('#main .card .kv')].find(e => e.offsetParent && e.children.length === 10); return [c.innerText.replace(/\u00a0/g, ' ').split('\n').map(s => s.trim()), [...c.children].filter((_, i) => i % 2 === 0).map(e => e.innerText)]; });
      check(steps.every(l => shown.includes(l)) && kept.join('|') === 'Зачем|Задание (текст сообщения)|Этапы|Награда|Источник', `DASH-74: the parts of a job on ${tab} ${JSON.stringify(shown)}`);
    }
    await pg.evaluate("sessionStorage.removeItem('vn-q-open')");
    check(!sent.some(s => OWN.some(t => s.includes(t))), 'DASH-74: the reason and the offer text are not sent');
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
    await pg.goto(URL + '/#plugins'); await pg.waitForTimeout(800); await pg.evaluate("sessionStorage.setItem('vn-plugin','sever');render()"); await pg.waitForTimeout(1500);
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
    await pg.evaluate("sessionStorage.removeItem('vn-plugin')");

    await open('#quests', ['vn-q-tab', 'maker']); await russian('Mission maker', '#main', [], 'DASH-72');
    const lists = await pg.evaluate(() => ['#qt-tpl', '[onchange^="qmTemplate"]', '#qm-b1', '#qm-b3'].map(s => [...document.querySelector(s).options].map(o => o.text)));
    check(lists.map(l => l.length).join() === '32,31,26,27' && lists.flat().every(t => cyr(t) && !/[A-Za-z]/.test(t.replace('IntelEngine', ''))) && lists[2].filter(t => t.endsWith(' (бой)')).length === 3
      && lists[1].includes('Забрать и доставить: Взять у кого-то вещь → Передать вещь') && lists[0].slice(0, 2).join('|') === 'Случайный шаблон|Без шаблона (решает IntelEngine)', `DASH-72: the templates and the parts ${JSON.stringify(lists.map(l => l.slice(0, 3)))}`);
    const hints = await pg.evaluate(async () => { const out = []; for (const t of window._qmTpls) { qmTemplate(t.id); await new Promise(r => setTimeout(r, 20)); out.push(document.querySelector('#qm-hint').placeholder); } return out; });
    check(hints.length === 30 && hints.every(t => cyr(t) && !/[A-Za-z]/.test(t)), `DASH-72: the help of each template ${JSON.stringify(hints.filter(t => !cyr(t)))}`);
    const parts = async (...p) => { await pg.evaluate(p => { p.forEach((v, i) => { document.querySelector('#qm-b' + (i + 1)).value = v; }); qmCheck(); }, p); await pg.waitForTimeout(100); return pg.evaluate("document.querySelector('#qm-msg').textContent"); };
    const make = press('[onclick="qMake()"]'), wrong = /^Сначала исправьте части$/;
    let line = await parts('GoToLocation', '', ''); check(line === 'Выберите хотя бы 2 части.', `DASH-73: one part: ${line}`);
    await said('one part', wrong, make, 'DASH-73');
    line = await parts('GoToLocation', 'DeliverItem', ''); check(line === 'Для «Передать вещь» сначала нужно «Взять у кого-то вещь».', `DASH-73: a part without the one before it: ${line}`);
    await said('a part without the one before it', wrong, make, 'DASH-73');
    line = await parts('AcquireItem', 'DeliverItem', ''); check(line === '1. Взять у кого-то вещь → 2. Передать вещь', `DASH-73: parts that fit: ${line}`);
    await pg.evaluate("document.querySelector('#qm-who').insertAdjacentHTML('afterbegin','<option value=\"\"></option>');document.querySelector('#qm-who').value=''");
    await said('nobody picked', /^Выберите, от кого оно$/, make, 'DASH-73');
    await pg.evaluate("document.querySelector('#qm-who').value='vn-0001'");
    const ask = body => `post('/api/v1/quests/generate',${JSON.stringify(body)}).then(()=>toast('?'),e=>toast(e.message,true))`;
    await said('the server gets one part', /^выберите 2 или 3 части$/, ask({blocks: ['GoToLocation']}), 'DASH-73');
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
      'business/visits': {visits: [{place: 'Bike Kitchen', kind: 'late delivery', lifecycle: 'on the road', purpose: 'fresh stock'}]},
      stealth: {state: 'sneaking about', location: 'private yard', player_crouched: true, quiet_ordered: false, whisper_radius_m: 6, suppressed: 2, companions: [{name: 'Ray Reyes', whispers: true, in_combat: true}, {name: 'Ana Cruz', whispers: false}], log: []},
      carfollow: {supervisor_on: true, task: 'escort', supervised: [{name: 'Ray Reyes', mode: 'catching up', d: 9, dz: 1, my: 3, you: 4, closing: 1, brake_m: 5, cruise: 8, max: 30, reissues: 0, parked: true}], sessions: [{npc: 'a', name: 'Ray Reyes', gen: 4, slot: 1}]},
      'social/known': {name: 'Ray Reyes', people: [{knows_name: true, name: 'Ana Cruz', relation: 'old neighbour', role: 'shop clerk', source: 'own eyes', since: NOW}, {knows_name: false, seen_as: 'tall stranger', relation: 'old neighbour', source: 'own eyes'}, {knows_name: false, relation: 'old neighbour', source: 'own eyes'}]},
      'memory/working': {working: [{at: NOW, how: 'saw_it', text: 'a parcel changed hands'}], items: [{item: 'silver lighter', how: 'handed over', from: 'Ana Cruz', at: NOW}]},
    };
    const EMPTY = {'dialogue/traces': {stats: {}, recent: [], stages: []}, situation: {}, offers: {}, needs: {}, 'relationship/history': {}, workplace: {scenario_points: FULL.workplace.scenario_points.slice(0, 1)}, 'vehicles/reservations': {}, 'business/visits': {}, stealth: {}, carfollow: {supervisor_on: false}, 'social/known': {name: 'Ray Reyes'}, 'memory/working': {}};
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
