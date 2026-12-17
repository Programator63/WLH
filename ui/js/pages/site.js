// Страница одного сайта или базы: настройки, подключение, .env и логи.
function pageSite() {
  const stab = (id, label) => el('button', { className: 'btn sm' + (siteTab === id ? ' on' : ''), key: 'stab:' + id, role: 'tab', ariaSelected: siteTab === id, onclick: () => { siteTab = id; render(); } }, label);
  put($('siteHead'), page === 'site' && sel && [
    el('h2', {}, el('span', { className: 'row' }, el('a', { className: 'btn sm', href: sel.kind ? '#dbs' : '#sites', key: 'st:back' }, sel.kind ? tr('← Базы') : tr('← Сайты')), sel.name, (sel.runtime || sel.kind) && el('span', { className: 'tag' }, sel.runtime ? rtTag(sel.runtime) : ENG[sel.kind][0])),
      el('span', { className: 'row' }, status(sel), toggle(sel, 'st:toggle'), sel.domain && btn(tr('Открыть'), 'st:open', () => act('POST', `sites/${sel.id}/open`), 'sm'))),
    el('div', { className: 'row' }, el('span', { className: 'seg', role: 'tablist' }, stab('settings', tr('Настройки')), sel.kind ? stab('conn', tr('Подключение')) : stab('env', '.env'), stab('logs', tr('Логи'))),
      el('small', { className: 'mono dim' }, sel.kind ? connUrl(sel) : sel.domain ? url(sel).replace('https://', '') : tr('без домена'))),
    problems(sel, 'st')]);
  put($('connInfo'), page === 'site' && sel?.kind && [
    el('p', {}, ENG[sel.kind][3] ? [tr('Главный пользователь — '), el('b', { className: 'mono' }, ENG[sel.kind][3]), sel.password ? '.' : tr(', вход без пароля.')] : sel.password ? tr('Вход по общему паролю.') : tr('Вход без пароля.'),
      tr(' Сервер слушает только этот компьютер.')),
    connExamples(sel).map(([t, text], i) => el('div', { className: 'card' }, el('span', { className: 'cap' }, t), el('div', { className: 'row code' }, el('pre', { className: 'mono' }, text), copyBtn(text, 'cx:' + i, tr('Копировать')))))]);
  $('passForm').hidden = sel?.kind === 'mongo';
  mountSite();
}

async function loadLog() {
  const id = selId, pre = $('siteLog');
  if (!id || page !== 'site') return;
  const text = (await api('GET', `sites/${id}/log`).catch(() => ({ log: [] }))).log.join('\n') || tr('Ещё не запускалось — вывод появится после запуска.');
  if (id !== selId || pre.textContent === text) return;
  const atBottom = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 20;
  pre.textContent = text;
  if (atBottom) pre.scrollTop = pre.scrollHeight;
}

// вкладка страницы сайта заполняется один раз при открытии, чтобы обновление раз в 2 секунды не стирало набранное
function mountSite() {
  const s = selected();
  if (page !== 'site' || !s) return;
  if (siteTab === (s.kind ? 'env' : 'conn')) siteTab = 'settings';
  $('pageSite').dataset.tab = siteTab;
  if (siteShown === s.id + siteTab) return;
  siteShown = s.id + siteTab;
  if (siteTab === 'settings') { s.kind ? fillDb(s) : fillEdit(s); $('siteSettings').replaceChildren(s.kind ? dbForm : form); }
  else if (siteTab === 'env') loadEnv(s);
  else if (siteTab === 'conn') { $('passError').textContent = ''; $('passForm').password.value = s.password; }
  else { $('siteLog').textContent = ''; loadLog(); }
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
