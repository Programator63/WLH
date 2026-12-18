// Страница одного сайта или базы: настройки, подключение, .env и логи.
function pageSite() {
  const stab = (id, label) => el('button', { className: 'btn sm' + (siteTab === id ? ' on' : ''), key: 'stab:' + id, role: 'tab', ariaSelected: siteTab === id, onclick: () => { siteTab = id; render(); } }, label);
  put($('siteHead'), page === 'site' && sel && [
    el('h2', {}, el('span', { className: 'row' }, el('a', { className: 'btn sm', href: sel.kind ? '#dbs' : '#sites', key: 'st:back' }, sel.kind ? tr('← Базы') : tr('← Сайты')), sel.name, (sel.runtime || sel.kind) && rtTag(sel.runtime, sel.kind)),
      el('span', { className: 'row' }, status(sel), toggle(sel, 'st:toggle'), sel.domain && btn(tr('Открыть'), 'st:open', () => act('POST', `sites/${sel.id}/open`), 'sm'))),
    el('div', { className: 'row' }, el('span', { className: 'seg', role: 'tablist' }, stab('settings', tr('Настройки')), sel.kind ? stab('conn', tr('Подключение')) : [!sel.runtime.startsWith('node') && stab('php', 'PHP'), stab('vars', tr('Окружение')), stab('env', '.env')], stab('logs', tr('Логи'))),
      el('small', { className: 'mono dim' }, sel.kind ? connUrl(sel) : sel.domain ? url(sel).replace('https://', '') : tr('без домена'))),
    problems(sel, 'st')]);
  put($('connInfo'), page === 'site' && sel?.kind && [
    el('p', {}, ENG[sel.kind][3] ? [tr('Главный пользователь — '), el('b', { className: 'mono' }, ENG[sel.kind][3]), sel.password ? '.' : tr(', вход без пароля.')] : sel.password ? tr('Вход по общему паролю.') : tr('Вход без пароля.'),
      tr(' Сервер слушает только этот компьютер.')),
    connExamples(sel).map(([t, text], i) => el('div', { className: 'card' }, el('span', { className: 'cap' }, t), el('div', { className: 'row code' }, el('pre', { className: 'mono' }, text), copyBtn(text, 'cx:' + i, tr('Копировать')))))]);
  $('passForm').hidden = sel?.kind === 'mongo';
  cmdForm.hidden = !!sel?.kind; $('cmdStop').hidden = !sel?.cmdBusy; $('cmdRun').disabled = !!sel?.cmdBusy;
  mountSite();
}

// строка лога: цвета ANSI от самой программы, а где их нет — подсветка по смыслу (команда, служебная строка, ошибка, предупреждение)
const ANSI = { 30: '#6B6B6B', 31: '#FF6A72', 32: '#3DDC84', 33: '#FFD21F', 34: '#6EA8FF', 35: '#C58CFF', 36: '#2EC5FF', 37: '#F2F2F2', 90: '#8C8C8C', 91: '#FF6A72', 92: '#3DDC84', 93: '#FFD21F', 94: '#6EA8FF', 95: '#C58CFF', 96: '#2EC5FF', 97: '#FFF' };
function logRow(line) {
  line = line.split('\r').filter(Boolean).pop() || ''; // индикаторы хода перерисовывают строку — берём последнее состояние
  line = line.replace(/\x1b\[[0-9;?]*[A-HJKSTfhlsu]|\x1b\][^\x07]*\x07/g, '');
  const plain = line.replace(/\x1b\[[0-9;]*m/g, '');
  const cls = plain.startsWith('$ ') ? 'cmd' : plain.startsWith('— ') ? (/не удал|ошибк|failed|error/i.test(plain) ? 'bad' : 'sys')
    : /\b(fatal|error|exception|failed|ERR!)\b|^\s*Problem \d|could not/i.test(plain) ? 'bad' : /\b(warn(ing)?|deprecated|notice)\b/i.test(plain) ? 'warn' : '';
  const row = el('div', { className: cls });
  let color = '', bold = false, at = 0;
  const push = text => {
    if (!text) return;
    const t = !row.childNodes.length && text.match(/^\[[A-Z][a-z]{2} [A-Z][a-z]{2} +\d+ [\d:]+ \d{4}\] /); // время встроенного сервера PHP — тише остального
    if (t) { row.append(el('span', { className: 't' }, t[0])); text = text.slice(t[0].length); }
    row.append(color || bold ? el('span', { style: { color: color || 'inherit', 'font-weight': bold ? 600 : 'inherit' } }, text) : text);
  };
  for (const m of line.matchAll(/\x1b\[([0-9;]*)m/g)) {
    push(line.slice(at, m.index)); at = m.index + m[0].length;
    for (const c of (m[1] || '0').split(';').map(Number)) {
      if (c === 0) { color = ''; bold = false; } else if (c === 1) bold = true; else if (c === 22) bold = false; else if (c === 39) color = ''; else if (ANSI[c]) color = ANSI[c];
    }
  }
  push(line.slice(at));
  return row;
}
let logShown = '';
async function loadLog() {
  const id = selId, pre = $('siteLog');
  if (!id || page !== 'site') return;
  const lines = (await api('GET', `sites/${id}/log`).catch(() => ({ log: [] }))).log, text = id + lines.join('\n');
  if (id !== selId || logShown === text) return;
  logShown = text;
  const atBottom = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 20;
  pre.replaceChildren(...(lines.length ? lines.map(logRow) : [el('div', { className: 'sys' }, tr('Ещё не запускалось — вывод появится после запуска.'))]));
  if (atBottom) pre.scrollTop = pre.scrollHeight;
}
// строка команды: выполняется в папке сайта с его версией PHP или Node.js; стрелки вверх и вниз листают уже введённое
const cmdForm = $('cmdForm'), cmdHist = [];
let cmdAt = 0;
cmdForm.onsubmit = async e => {
  e.preventDefault();
  const command = cmdForm.command.value.trim();
  if (!command) return;
  try {
    await api('POST', `sites/${selId}/run`, { command });
    cmdHist.push(command); cmdAt = cmdHist.length; cmdForm.command.value = '';
    $('siteLog').scrollTop = $('siteLog').scrollHeight; refresh(); loadLog();
  } catch (err) { alertBox(err.message); }
};
cmdForm.command.onkeydown = e => {
  if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
  e.preventDefault();
  cmdAt = Math.max(0, Math.min(cmdHist.length, cmdAt + (e.key === 'ArrowUp' ? -1 : 1)));
  cmdForm.command.value = cmdHist[cmdAt] || '';
};
$('cmdStop').onclick = () => act('POST', `sites/${selId}/run-stop`);

// вкладка страницы сайта заполняется один раз при открытии, чтобы обновление раз в 2 секунды не стирало набранное
function mountSite() {
  const s = selected();
  if (page !== 'site' || !s) return;
  if (s.kind ? ['env', 'php', 'vars'].includes(siteTab) : siteTab === 'conn' || (siteTab === 'php' && s.runtime.startsWith('node'))) siteTab = 'settings';
  // «PHP» и «Окружение» — части той же формы настроек: вкладка только выбирает, какую часть показать, набранное в остальных не теряется
  const tab = ['php', 'vars'].includes(siteTab) ? 'settings' : siteTab;
  $('pageSite').dataset.tab = tab; form.dataset.sec = siteTab;
  if (siteShown === s.id + tab) return;
  siteShown = s.id + tab;
  // сначала форма встаёт на страницу, потом заполняется: заполнение ищет её поля в документе, а вторая форма в это время снята
  if (tab === 'settings') { $('siteSettings').replaceChildren(s.kind ? dbForm : form); s.kind ? fillDb(s) : fillEdit(s); }
  else if (siteTab === 'env') loadEnv(s);
  else if (siteTab === 'conn') { $('passError').textContent = ''; $('passForm').password.value = s.password; }
  else { $('siteLog').textContent = ''; logShown = ''; loadLog(); }
}

$('passForm').onsubmit = async e => {
  e.preventDefault();
  try { await api('POST', `sites/${selId}/password`, { password: $('passForm').password.value }); $('passError').textContent = ''; flash($('passSave')); refresh(); }
  catch (err) { $('passError').textContent = err.message; }
};

let envSite = null;
function showEnv(e) { // e: { exists, content, example }
  const has = e.exists;
  $('envHint').textContent = has ? (envSite.running ? tr('Сайт запущен: изменения подействуют после перезапуска.') : envSite.dir + '/.env')
    : e.example ? tr('Файла .env в папке сайта пока нет. Его можно создать копией {0} или написать с нуля.', e.example) : tr('Файла .env в папке сайта пока нет. Напишите его здесь — он появится после сохранения.');
  $('envText').value = e.content;
  $('envCreate').hidden = has || !e.example; $('envCreate').textContent = tr('Создать из {0}', e.example);
  $('envSave').textContent = has ? tr('Сохранить') : tr('Создать .env');
}
function loadEnv(s) {
  envSite = s; $('envError').textContent = ''; $('envText').value = '';
  api('GET', `sites/${s.id}/env`).then(showEnv, e => { $('envError').textContent = e.message; });
}
$('envCreate').onclick = () => api('POST', `sites/${envSite.id}/env-create`).then(e => { $('envError').textContent = ''; showEnv(e); $('envText').focus(); }, e => { $('envError').textContent = e.message; });
$('envForm').onsubmit = async ev => {
  ev.preventDefault();
  try {
    await api('POST', `sites/${envSite.id}/env`, { content: $('envText').value });
    $('envError').textContent = ''; showEnv({ exists: true, content: $('envText').value }); flash($('envSave'));
  } catch (e) { $('envError').textContent = e.message; }
};
