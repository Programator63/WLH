// Страница «Базы» и форма базы.
function pageDbs() {
  const engs = dbEngines(), toRuntimes = k => btn(tr('Открыть «Среды»'), k, () => { setTab = 'runtimes'; location.hash = '#settings'; render(); }, 'sm');
  put($('pageDbs'), el('h2', {}, tr('Базы данных'), engs.length ? btn(tr('Добавить базу'), 'db:add', () => openDb(null), 'primary') : null),
    !dbs.length && el('p', { className: 'empty' }, engs.length ? tr('Баз пока нет. WLH сам создаст папку с данными и запустит сервер на выбранном порту.')
      : [tr('Ни одной СУБД не установлено. PostgreSQL, MySQL и Redis нужной версии ставятся в настройках, на вкладке «Среды». '), toRuntimes('db:rt')]),
    dbs.length ? el('table', {},
      el('thead', {}, el('tr', {}, [tr('База'), tr('Проект'), tr('Порт'), tr('Состояние'), tr('Действия')].map(h => el('th', { scope: 'col' }, h)))),
      el('tbody', {}, dbs.map(s => el('tr', {},
        el('td', {}, el('strong', {}, s.name, el('span', { className: 'tag' }, s.runtime ? rtTag(s.runtime) : ENG[s.kind][0]))),
        el('td', {}, el('span', { className: 'row' }, swatch(s.project, 'dsw:' + s.id), s.project)),
        el('td', { className: 'mono' }, s.port),
        el('td', { className: 'grow' }, status(s), s.status === 'crashed' && el('small', { className: 'err mono' }, s.error)),
        el('td', {}, el('div', { className: 'row' }, toggle(s, 'd:toggle:' + s.id), copyBtn(connUrl(s), 'd:copy:' + s.id), btn(tr('Управление'), 'd:open:' + s.id, () => openDb(s), 'sm'))))))) : null);
}

const dbForm = $('dbForm');
let editingDb = null;
const dbEngine = $('dbEngine');
function fillDb(s, project = '') {
  editingDb = s?.kind ? s : null; // тип и версия у существующей базы не меняются: от них зависят данные на диске
  $('dbTitle').textContent = editingDb ? tr('Настройки базы') : tr('Новая база данных');
  $('dbSave').textContent = editingDb ? tr('Сохранить') : tr('Создать');
  $('dbError').textContent = ''; $('dbDelete').hidden = !editingDb;
  dbForm.reset(); fillProjects(dbForm.project, s?.project || project);
  const opts = dbEngines(), cur = editingDb && `${s.kind}|${s.runtime}`;
  if (cur && !opts.some(o => o[0] === cur)) opts.push([cur, s.runtime ? rtName(s.runtime) : ENG[s.kind][0]]);
  dbEngine.replaceChildren(...opts.map(([value, t]) => el('option', { value }, t)));
  dbEngine.disabled = !!editingDb;
  if (editingDb) { dbEngine.value = cur; for (const k of ['kind', 'runtime', 'name', 'port']) dbForm[k].value = s[k]; }
  else dbEngine.onchange();
}
function openDb(s, project = '') {
  if (s?.kind) { siteTab = 'settings'; location.hash = '#site/' + s.id; return; }
  fillDb(null, project); siteShown = ''; $('dbDialog').append(dbForm); $('dbDialog').showModal();
}
$('dbDelete').onclick = async () => {
  const s = editingDb;
  if (await ask(tr('Удалить «{0}»?', s.name), tr('База исчезнет из WLH и будет остановлена. Папка с данными останется на диске: {0}', s.dir), tr('Удалить'))) { location.hash = '#dbs'; act('DELETE', `sites/${s.id}`); }
};
dbEngine.onchange = () => { // свободный порт, начиная со стандартного для этой СУБД
  [dbForm.kind.value, dbForm.runtime.value] = dbEngine.value.split('|');
  let p = ENG[dbForm.kind.value][2];
  while (state.sites.some(s => s.port === p)) p++;
  dbForm.port.value = p;
  dbForm.name.value = dbForm.kind.value;
};
dbForm.onsubmit = save(dbForm, $('dbError'), () => editingDb?.id || '');
