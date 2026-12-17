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
  btn(tr('Добавить в /etc/hosts'), key, () => act('POST', `sites/${s.id}/hosts`), 'sm'));
const problems = (s, k) => [
  s.status === 'crashed' && el('div', { className: 'note bad mono' }, s.error || tr('Процесс завершился с ошибкой — подробности в логах.')),
  s.status === 'starting' && el('div', { className: 'note' }, tr('Процесс запущен, но порт {0} пока не отвечает.', s.port)),
  !s.resolves && hostsNote(s, k + ':hosts')];
const swatch = (name, key) => el('input', { type: 'color', className: 'sw', key, value: state.colors[name] || '#8c8c8c', title: tr('Цвет проекта'), ariaLabel: tr('Цвет проекта «{0}»', name),
  onchange: e => act('POST', 'project', { name, color: e.target.value }) });
// среды: формула Homebrew → понятное название; СУБД, из которых можно создать базу
const RT = { php: 'PHP', node: 'Node.js', postgres: 'PostgreSQL', mysql: 'MySQL', redis: 'Redis' };
const rtName = f => RT[f.split('@')[0].replace('postgresql', 'postgres')] + (f.includes('@') ? ' ' + f.split('@')[1] : tr(' — последняя'));
const ready = kinds => state.runtimes.filter(r => r.version && kinds.includes(r.kind));
// короткая метка версии: «PHP 8.2», а для «последней» — та, что установлена на деле
const rtTag = f => { const v = state.runtimes.find(r => r.formula === f)?.version; return RT[f.split('@')[0].replace('postgresql', 'postgres')] + ' ' + (f.split('@')[1] || (v ? v.split('.').slice(0, 2).join('.') : '')); };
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
let setTab = 'general', siteTab = 'settings', siteShown = '';
const up = list => list.filter(s => s.status === 'running').length;
const trust = k => btn(tr('Доверять сертификату'), k, () => act('POST', 'trust'));
const updateBtn = k => el('button', { className: 'btn sm primary', key: k, disabled: state.updating, onclick: installUpdate }, state.updating ? tr('Обновляю…') : tr('Обновить до {0}', state.update));

// ---------- страницы: адрес в #, «назад» работает ----------
function route() {
  const [p, arg] = location.hash.slice(1).split('/');
  page = ['projects', 'sites', 'dbs', 'settings'].includes(p) ? p : p === 'site' && arg ? 'site' : 'overview';
  if (page === 'site') { selId = arg; siteShown = ''; render(); }
  document.body.dataset.page = page;
  for (const a of document.querySelectorAll('nav a')) a.getAttribute('href') === '#' + (page === 'site' ? (selected()?.kind ? 'dbs' : 'sites') : page) ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current');
  kick(); artKick();
}
addEventListener('hashchange', route);

async function refresh() {
  try { state = await api('GET', 'state'); } catch { state = null; }
  render();
}

function render() {
  const key = JSON.stringify([state, selId, setTab, siteTab, page]);
  if (key === lastKey) return; // не перерисовываем без изменений
  lastKey = key;
  const focused = document.activeElement?.dataset?.key;
  if (!state) { // нет связи — это не «пусто»: ничего не обнуляем и не предлагаем добавить сайт
    const lost = t => [el('h2', {}, t), el('p', { className: 'empty' }, tr('Программа не отвечает, поэтому данные недоступны. Перезапустите WLH — сайты, базы и настройки сохранены.'))];
    put($('status'), el('span', { className: 'note bad' }, tr('Нет связи с WLH')));
    put($('hero'), el('span', { className: 'cap' }, tr('Нет связи с WLH')));
    put($('pageSites'), lost(tr('Сайты'))); put($('pageProjects'), lost(tr('Проекты'))); put($('pageDbs'), lost(tr('Базы данных'))); put($('pageSettings'), lost(tr('Настройки')));
    put($('siteHead'));
    projects = []; buildWorld();
    return;
  }
  all = state.sites; sites = all.filter(s => !s.kind); dbs = all.filter(s => s.kind);
  if (page === 'site' && !all.some(s => s.id === selId)) location.hash = '#sites'; // сайт удалён
  if (!all.some(s => s.id === selId)) selId = all[0]?.id ?? null;
  const groups = new Map();
  for (const s of all) { const p = s.project || tr('Общий'); if (!groups.has(p)) groups.set(p, []); groups.get(p).push(s); }
  for (const name of Object.keys(state.colors).sort()) if (!groups.has(name)) groups.set(name, []); // пустые проекты тоже видны
  projects = [...groups].map(([name, list]) => ({ name, sites: list }));
  sel = selected(); down = all.filter(s => s.status === 'crashed');
  put($('status'), state.proxyErrors.map(e => el('span', { className: 'note bad' }, e)), state.update && updateBtn('h:update'), !state.caTrusted && trust('trust'));

  pageOverview(); pageProjects(); pageSites(); pageDbs(); pageSite(); pageSettings();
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
  try {
    await api('POST', 'sites', { ...d, id: id(), port: Number(d.port) || 0 });
    errBox.textContent = '';
    f.closest('dialog')?.close();
    if (!f.closest('dialog')) flash(f.querySelector('.primary'));
    refresh();
  } catch (err) { errBox.textContent = err.message; }
};
