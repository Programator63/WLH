// Состояние, адреса страниц и общий цикл перерисовки. Страницы лежат в pages/, плата — в scene.js.
const STATUS = { running: [tr('Работает'), 'var(--text)'], starting: [tr('Запускается'), 'var(--text)'], stopped: [tr('Остановлен'), 'var(--idle)'], crashed: [tr('Упал'), 'var(--red)'] };
// СУБД: название, метка на крыше, порт по умолчанию, строка подключения
const ENG = {
  postgres: ['PostgreSQL', 'PG', 5432, 'postgres'],
  mysql: ['MySQL', 'MY', 3306, 'root'],
  redis: ['Redis', 'RD', 6379, ''],
  mongo: ['MongoDB', 'MG', 27017, ''],
};
// адрес и примеры подключения к базе; ENG[kind][3] — главный пользователь
const connUrl = s => { const u = ENG[s.kind][3], pw = s.password; return ({ postgres: 'postgres', mysql: 'mysql', redis: 'redis', mongo: 'mongodb' })[s.kind] + '://' + (u || pw ? `${u}${pw && ':' + pw}@` : '') + `127.0.0.1:${s.port}` + (s.kind === 'postgres' ? '/postgres' : ''); };
const connExamples = s => {
  const pw = s.password, p = s.port, env = (c, db) => `DB_CONNECTION=${c}\nDB_HOST=127.0.0.1\nDB_PORT=${p}\nDB_DATABASE=${db}\nDB_USERNAME=${ENG[s.kind][3]}\nDB_PASSWORD=${pw}`;
  return [[tr('Адрес'), connUrl(s)], ...({
    postgres: [[tr('Терминал'), `${pw && `PGPASSWORD=${pw} `}psql -h 127.0.0.1 -p ${p} -U postgres`], ['.env (Laravel)', env('pgsql', 'postgres')]],
    mysql: [[tr('Терминал'), `mysql -h 127.0.0.1 -P ${p} -u root${pw && ' -p' + pw}`], ['.env (Laravel)', env('mysql', 'mysql')]],
    redis: [[tr('Терминал'), `redis-cli -p ${p}${pw && ' -a ' + pw}`], ['.env (Laravel)', `REDIS_HOST=127.0.0.1\nREDIS_PORT=${p}\nREDIS_PASSWORD=${pw || 'null'}`]],
    mongo: [[tr('Терминал'), `mongosh --port ${p}`]],
  })[s.kind]];
};
const status = s => el('span', { className: 'st ' + s.status, style: { '--c': STATUS[s.status][1] } }, STATUS[s.status][0]);
const url = s => `https://${s.domain}${state.httpsPort === 443 ? '' : ':' + state.httpsPort}`;
const toggle = (s, key) => s.running ? btn(tr('Остановить'), key, () => act('POST', `sites/${s.id}/stop`), 'sm') : btn(tr('Запустить'), key, () => act('POST', `sites/${s.id}/start`), 'sm primary');
const hostsNote = (s, key) => el('div', { className: 'note' }, tr('Домен {0} не указывает на этот компьютер, поэтому сайт по нему не откроется. ', s.domain),
  btn(tr('Добавить в /etc/hosts'), key, () => addHosts(s), 'sm'));
// первый раз спрашиваем; с «запомнить выбор» дальше WLH дописывает домены сам (пароль macOS спросит всё равно)
const addHosts = async s => {
  if (!state.autoHosts) {
    if (!await ask(tr('Добавить {0} в /etc/hosts?', s.domain), tr('WLH допишет в системный файл /etc/hosts строку «127.0.0.1 {0}», чтобы домен открывался на этом компьютере. macOS спросит пароль администратора.', s.domain), tr('Добавить'), tr('Запомнить выбор и добавлять домены самому'))) return;
    if ($('askKeep').checked) await api('POST', 'auto-hosts', { on: true }).catch(() => {});
  }
  act('POST', `sites/${s.id}/hosts`);
};
// зависимости проекта не установлены: WLH ставит их сам, вывод идёт в логи сайта
const depsNote = (s, key) => el('div', { className: 'note', title: s.deps === 'composer' ? 'composer install' : 'npm install' }, el('b', {}, s.deps === 'composer' ? tr('Зависимости PHP не установлены') : tr('Зависимости Node.js не установлены')),
  s.depsBusy ? el('span', { className: 'cap' }, tr('Ставится…')) : btn(tr('Установить'), key,
    () => api('POST', `sites/${s.id}/deps`).then(() => { siteTab = 'logs'; location.hash = '#site/' + s.id; refresh(); }, e => alertBox(e.message)), 'sm'));
// первая ячейка строки: логотип среды слева, справа название с версией и подпись; без среды место под логотип остаётся, чтобы названия стояли в столбик
const who = (s, sub) => {
  const tag = (s.runtime || s.kind) && rtTag(s.runtime, s.kind), logo = tag ? tag.querySelector('.logo') : null;
  return el('td', {}, el('div', { className: 'who' }, logo || el('i', { className: 'logo' }), el('div', {}, el('strong', {}, s.name, tag), sub)));
};
// почему упал процесс — человеческими словами; сам текст ошибки остаётся ниже, под «Показать ошибку»
// почему упал процесс: [коротко для строки, подробно для окна]
const explain = (s, e = s.error || '') =>
  /another postmaster|postmaster\.pid|lock file .* already exists/i.test(e) ? [tr('Базу держит другой процесс'), tr('Эту базу уже держит другой процесс PostgreSQL{0}. Завершите его или перезагрузите компьютер, затем запустите базу снова.', (e.match(/PID (\d+)/) || [])[1] ? ' (PID ' + e.match(/PID (\d+)/)[1] + ')' : '')]
  : /address already in use|EADDRINUSE|failed to listen|could not bind|can't start server.*bind/i.test(e) ? [tr('Порт {0} занят', s.port || ''), tr('Порт {0} занят другой программой. Закройте её или смените порт в настройках.', s.port || '')]
  : /permission denied|EACCES|operation not permitted/i.test(e) ? [tr('Нет прав доступа'), tr('Не хватает прав на файл, папку или порт. Проверьте папку в настройках и права на неё.')]
  : /vendor\/autoload\.php|Cannot find module|MODULE_NOT_FOUND|ModuleNotFoundError/i.test(e) ? [tr('Не установлены зависимости'), tr('Не установлены зависимости проекта. Установите их кнопкой «Установить» или командой в консоли.')]
  : /command not found|executable file not found|no such file or directory|ENOENT/i.test(e) ? [tr('Не найдена команда или файл'), tr('Не найдена команда запуска или файл. Проверьте команду, папку и версию среды в настройках.')]
  : /syntax error|parse error|SyntaxError/i.test(e) ? [tr('Ошибка в коде или конфиге'), tr('Ошибка в коде или конфиге: программа не смогла его прочитать.')]
  : /out of memory|allowed memory size/i.test(e) ? [tr('Не хватило памяти'), tr('Процессу не хватило памяти.')]
  : [tr('Завершился с ошибкой'), tr('Процесс завершился с ошибкой — подробности в логах.')];
// в строке — одна короткая причина; по нажатию окно с объяснением и полным текстом ошибки
const crashNote = (s, k) => el('button', { type: 'button', className: 'crash', key: k, title: tr('Подробнее'), onclick: () => {
  const [short, long] = explain(s);
  $('crashTitle').textContent = s.name + ' — ' + short.toLowerCase(); $('crashText').textContent = long;
  $('crashRaw').textContent = s.error || ''; $('crashRaw').hidden = !s.error;
  $('crashLogs').onclick = () => { $('crashDialog').close(); openLogs(s.id); };
  $('crashDialog').showModal();
} }, explain(s)[0], el('span', { ariaHidden: 'true' }, ' ›'));
const problems = (s, k) => [
  s.deps && depsNote(s, k + ':deps'),
  s.status === 'crashed' && crashNote(s, k + ':crash'),
  s.status === 'starting' && s.port && el('div', { className: 'note' }, tr('Процесс запущен, но порт {0} пока не отвечает.', s.port)),
  !s.resolves && hostsNote(s, k + ':hosts')];
// логотип проекта: загруженная картинка или буквы из названия в цвете проекта («Web Shop» → WS, «api» → AP)
const initials = name => { const w = name.trim().split(/[\s._-]+/).filter(Boolean); return ((w.length > 1 ? w[0][0] + w[1][0] : (w[0] || '?').slice(0, 2))).toUpperCase(); };
const plogo = (name, logo = state.logos[name], color = state.colors[name] || '#8c8c8c') => logo
  ? el('img', { className: 'plogo', src: logo, alt: '' })
  : el('i', { className: 'plogo', ariaHidden: 'true', style: { '--c': color } }, initials(name));
// среды: формула Homebrew → понятное название; СУБД, из которых можно создать базу
const RT = { php: 'PHP', composer: 'Composer', node: 'Node.js', postgres: 'PostgreSQL', mysql: 'MySQL', redis: 'Redis' };
const rtName = f => RT[f.split('@')[0].replace('postgresql', 'postgres')] + (f.includes('@') ? ' ' + f.split('@')[1] : tr(' — последняя'));
const ready = kinds => state.runtimes.filter(r => r.version && kinds.includes(r.kind));
// короткая метка версии: «PHP 8.2», а для «последней» — та, что установлена на деле
// значок среды — официальный логотип языка или СУБД, набранный из точек (ui/js/logos.js); размер точки — по закрашенности клетки
const logoCache = {};
const chip = kind => {
  const [color, rows] = LOGO[kind] || ['#8C8C8C', ['909', '090', '909']], w = rows[0].length, h = rows.length;
  logoCache[kind] ||= 'url("data:image/svg+xml,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" fill="${color}">` +
    rows.flatMap((r, y) => [...r].map((c, x) => c < 2 ? '' : `<circle cx="${x + .5}" cy="${y + .5}" r="${(.16 + .3 * c / 9).toFixed(2)}"/>`)).join('') + '</svg>') + '")';
  return el('i', { className: 'logo', ariaHidden: 'true', style: { 'background-image': logoCache[kind] } });
};
// метка среды у сайта или базы: чип и версия («последняя» — та, что установлена на деле); полное название — в подсказке
const rtTag = (f, kind) => {
  if (!f) return el('span', { className: 'tag', title: ENG[kind][0] }, chip(kind));
  const k = f.split('@')[0].replace('postgresql', 'postgres'), v = state.runtimes.find(r => r.formula === f)?.version;
  const ver = f.split('@')[1] || (v ? v.split('.').slice(0, 2).join('.') : '');
  // метка среды — заодно быстрый переход к ней в «Средах»
  return el('button', { type: 'button', className: 'tag', title: tr('{0} — открыть в «Средах»', RT[k] + ' ' + ver), ariaLabel: RT[k] + ' ' + ver, onclick: e => { e.stopPropagation(); goRuntime(f); } }, chip(k), ver);
};
const dbEngines = () => [...ready(Object.keys(ENG)).map(r => [`${r.kind}|${r.formula}`, `${rtName(r.formula)} (${r.version})`]),
  ...Object.keys(ENG).filter(k => state.engines[k] && !ready([k]).length).map(k => [k + '|', tr('{0} — из системы', ENG[k][0])])];
// адрес подключения к базе не занимает место в таблице — копируется кнопкой
const copyBtn = (text, key, label = tr('Адрес')) => el('button', { className: 'btn sm', key, title: text, onclick: e => navigator.clipboard.writeText(text).then(
  () => { e.target.textContent = tr('Скопировано'); setTimeout(() => { e.target.textContent = label; }, 1500); }, () => alertBox(tr('Не удалось скопировать: {0}', text))) }, label);
const openLogs = id => { siteTab = 'logs'; location.hash = '#site/' + id; };

let state = null, lastKey = '', selId = null, projects = [], page = 'overview';
const selected = () => state?.sites.find(s => s.id === selId);

// то, что нужно нескольким страницам; пересчитывается в render()
let all = [], sites = [], dbs = [], sel = null, down = [];
let setTab = 'general', rtKind = '', rtVer = '', rtTab = 'versions', rtExts = {}, siteTab = 'settings', siteShown = '';
const up = list => list.filter(s => s.status === 'running').length;
const trust = k => btn(tr('Доверять сертификату'), k, () => act('POST', 'trust'));
const updateBtn = k => el('button', { className: 'btn sm primary', key: k, disabled: state.updating, onclick: installUpdate }, state.updating ? tr('Обновляю…') : tr('Обновить до {0}', state.update));

// ---------- страницы: адрес в #, «назад» работает ----------
function route() {
  const [p, arg] = location.hash.slice(1).split('/');
  if (p === 'sites' || p === 'dbs') return void (location.hash = '#projects'); // старые адреса: сайты и базы теперь внутри проекта
  page = ['projects', 'mail', 'settings'].includes(p) ? p : (p === 'site' || p === 'project') && arg ? p : 'overview';
  if (page === 'site') { selId = arg; siteShown = ''; render(); }
  if (page === 'project') { projName = decodeURIComponent(arg); render(); }
  document.body.dataset.page = page;
  for (const a of document.querySelectorAll('nav a')) a.getAttribute('href') === '#' + (page === 'site' || page === 'project' ? 'projects' : page) ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current');
  kick(); artKick();
}
addEventListener('hashchange', route);

async function refresh() {
  try { state = await api('GET', 'state'); showNotices(state.notices); } catch { state = null; }
  render();
}

function render() {
  const key = JSON.stringify([projTab, projName, mailList, mailSel, mailOpen, mailView, state, selId, setTab, rtKind, rtVer, rtTab, rtExts[rtVer], siteTab, page]);
  if (key === lastKey) return; // не перерисовываем без изменений
  lastKey = key;
  const focused = document.activeElement?.dataset?.key;
  if (!state) { // нет связи — это не «пусто»: ничего не обнуляем и не предлагаем добавить сайт
    const lost = t => [el('h2', {}, t), el('p', { className: 'empty' }, tr('Программа не отвечает, поэтому данные недоступны. Перезапустите WLH — сайты, базы и настройки сохранены.'))];
    put($('status'), el('span', { className: 'note bad' }, tr('Нет связи с WLH'))); document.body.classList.remove('clear');
    put($('hero'), el('span', { className: 'cap' }, tr('Нет связи с WLH')));
    put($('pageProjects'), lost(tr('Проекты'))); put($('pageProject'), lost(tr('Проекты'))); put($('pageMail'), lost(tr('Почта'))); put($('pageSettings'), lost(tr('Настройки')));
    put($('siteHead'));
    projects = []; buildWorld();
    return;
  }
  all = state.sites; sites = all.filter(s => !s.kind); dbs = all.filter(s => s.kind);
  if (page === 'site' && !all.some(s => s.id === selId)) location.hash = '#projects'; // сайт удалён
  if (!all.some(s => s.id === selId)) selId = all[0]?.id ?? null;
  const groups = new Map();
  for (const s of all) { const p = s.project || tr('Общий'); if (!groups.has(p)) groups.set(p, []); groups.get(p).push(s); }
  for (const name of Object.keys(state.colors).sort()) if (!groups.has(name)) groups.set(name, []); // пустые проекты тоже видны
  projects = [...groups].map(([name, list]) => ({ name, sites: list }));
  sel = selected(); down = all.filter(s => s.status === 'crashed');
  put($('status'), state.proxyErrors.map(e => el('span', { className: 'note bad' }, e)), state.update && updateBtn('h:update'), !state.caTrusted && trust('trust'));

  document.body.classList.toggle('clear', !$('status').childElementCount); // угол свободен — уведомления встают в него
  pageOverview(); pageProjects(); pageProject(); pageSite(); pageSettings(); pageMail();
  buildWorld();
  if (focused) document.querySelector(`[data-key="${CSS.escape(focused)}"]`)?.focus();
}

// список проектов в форме; новый проект создаётся на странице «Проекты»
const fillProjects = (sel, cur) => {
  const names = [...new Set([...projects.map(p => p.name), cur || (projects.length ? '' : tr('Общий'))].filter(Boolean))];
  sel.replaceChildren(...names.map(n => el('option', { value: n }, n)));
  sel.value = cur || names[0];
};
const flash = b => { const t = b.textContent; b.textContent = tr('Сохранено'); setTimeout(() => { b.textContent = t; }, 1500); };
const save = (f, errBox, id) => async e => {
  e.preventDefault();
  const d = Object.fromEntries(new FormData(f));
  for (const c of f.querySelectorAll('input[type=checkbox]')) d[c.name] = c.checked;
  try {
    await api('POST', 'sites', { ...d, id: id(), port: Number(d.port) || 0 });
    errBox.textContent = '';
    f.closest('dialog')?.close();
    if (!f.closest('dialog')) flash(f.querySelector('.primary'));
    refresh();
  } catch (err) { errBox.textContent = err.message; }
};
