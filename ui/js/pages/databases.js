// Строка базы в таблице проекта и форма базы.
const toRuntimes = k => btn(tr('Открыть «Среды»'), k, () => { setTab = 'runtimes'; location.hash = '#settings'; render(); }, 'sm');
const dbRow = s => el('tr', {},
  who(s, el('small', { className: 'url' }, connUrl(s))),
  el('td', { className: 'mono' }, s.port),
  el('td', { className: 'grow' }, status(s), s.status === 'crashed' && crashNote(s, 'd:crash:' + s.id)),
  el('td', {}, el('div', { className: 'row' }, toggle(s, 'd:toggle:' + s.id), copyBtn(connUrl(s), 'd:copy:' + s.id), btn(tr('Управление'), 'd:open:' + s.id, () => openDb(s), 'sm'))));

const dbForm = $('dbForm');
let editingDb = null;
const dbEngine = $('dbEngine');
// СУБД карточками, версия плитками; у существующей базы их нет: тип и версия не меняются, от них зависят данные на диске
function drawDb() {
  const opts = dbEngines(), kind = dbForm.kind.value, of = k => opts.filter(o => o[0].startsWith(k + '|'));
  $('dbCards').replaceChildren(...Object.keys(ENG).map(k => el('button', { type: 'button', className: 'bcard' + (kind === k && dbForm.dataset.max > 1 ? ' on' : ''), disabled: !of(k).length,
    onclick: () => { dbEngine.value = of(k)[0][0]; dbEngine.onchange(); dbStep(of(k).length > 1 ? 2 : 3); } },
    chip(k), el('b', {}, ENG[k][0]), el('small', {}, of(k).length ? tr('Версий: {0}', of(k).length) : tr('не установлено')))));
  $('dbChips').replaceChildren(...of(kind).map(([v]) => { const f = v.split('|')[1], r = state.runtimes.find(x => x.formula === f);
    return el('button', { type: 'button', className: 'vchip' + (dbEngine.value === v ? ' on' : ''), ariaPressed: dbEngine.value === v, onclick: () => { dbEngine.value = v; dbEngine.onchange(); drawDb(); } },
      el('b', {}, f ? f.split('@')[1] || tr('последняя') : tr('Из системы')), el('small', {}, r?.version || tr('что найдётся в PATH'))); }));
}
const dbStep = makeSteps(dbForm, $('dbSteps'), $('dbBack'), $('dbNext'), $('dbSave'), drawDb);
function fillDb(s, project = '') {
  editingDb = s?.kind ? s : null;
  $('dbTitle').textContent = editingDb ? tr('Настройки базы') : tr('Новая база данных');
  $('dbSave').textContent = editingDb ? tr('Сохранить') : tr('Создать');
  $('dbError').textContent = ''; $('dbDelete').hidden = !editingDb;
  dbForm.reset(); fillProjects(dbForm.project, s?.project || project); dbForm.project.closest('label').hidden = !s && !!project;
  dbEngine.replaceChildren(...dbEngines().map(([value]) => el('option', { value })));
  if (editingDb) for (const k of ['kind', 'runtime', 'name', 'port']) dbForm[k].value = s[k];
  delete dbForm.dataset.max; dbStep(editingDb ? 0 : 1);
}
function openDb(s, project = '') {
  if (s?.kind) { siteTab = 'settings'; location.hash = '#site/' + s.id; return; }
  $('dbDialog').append(dbForm); fillDb(null, project); siteShown = ''; $('dbDialog').showModal();
}
$('dbDelete').onclick = async () => {
  const s = editingDb;
  if (await ask(tr('Удалить «{0}»?', s.name), tr('База исчезнет из WLH и будет остановлена. Папка с данными останется на диске: {0}', s.dir), tr('Удалить'))) { location.hash = projHash(s.project); act('DELETE', `sites/${s.id}`); }
};
dbEngine.onchange = () => { // свободный порт, начиная со стандартного для этой СУБД
  [dbForm.kind.value, dbForm.runtime.value] = dbEngine.value.split('|');
  let p = ENG[dbForm.kind.value][2];
  while (state.sites.some(s => s.port === p)) p++;
  dbForm.port.value = p;
  dbForm.name.value = dbForm.kind.value;
};
dbForm.onsubmit = save(dbForm, $('dbError'), () => editingDb?.id || '');
