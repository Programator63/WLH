// Страница «Проекты» и форма проекта.
function pageProjects() {
  const count = list => list.length ? tr('{0} из {1} работает', up(list), list.length) : '—';
  put($('pageProjects'), el('h2', {}, tr('Проекты'), btn(tr('Создать проект'), 'pr:add', () => openProject(null), 'primary')),
    !projects.length ? el('p', { className: 'empty' }, tr('Проектов пока нет. Проект объединяет сайты, ботов и базы: на плате это отдельный модуль, который запускается и останавливается целиком.')) : el('table', {},
      el('thead', {}, el('tr', {}, [tr('Проект'), tr('Сайты и боты'), tr('Базы'), tr('Действия')].map(h => el('th', { scope: 'col' }, h)))),
      el('tbody', {}, projects.map(p => el('tr', {},
        el('td', {}, el('span', { className: 'row' }, swatch(p.name, 'psw:' + p.name), el('strong', {}, p.name))),
        el('td', {}, count(p.sites.filter(s => !s.kind))), el('td', {}, count(p.sites.filter(s => s.kind))),
        el('td', {}, el('div', { className: 'row' },
          p.sites.some(s => !s.running) && btn(tr('Запустить всё'), `pr:${p.name}:start`, () => act('POST', 'start-all', { project: p.name }), 'sm primary'),
          p.sites.some(s => s.running) && btn(tr('Остановить всё'), `pr:${p.name}:stop`, () => act('POST', 'stop-all', { project: p.name }), 'sm'),
          el('span', { className: 'seg' }, Object.assign(btn(tr('+ Сайт'), `pr:${p.name}:site`, () => openEdit(null, p.name), 'sm'), { ariaLabel: tr('Добавить сайт') }),
            Object.assign(btn(tr('+ База'), `pr:${p.name}:db`, () => openDb(null, p.name), 'sm'), { ariaLabel: tr('Добавить базу') })),
          btn(tr('Настройки'), `pr:${p.name}:edit`, () => openProject(p), 'sm'))))))));
}

const projForm = $('projForm');
let editingProj = null;
function openProject(p) {
  editingProj = p;
  $('projTitle').textContent = p ? tr('Настройки проекта') : tr('Новый проект');
  $('projError').textContent = '';
  $('projDelete').hidden = !p;
  projForm.reset();
  projForm.rename.value = p?.name || '';
  projForm.color.value = p ? state.colors[p.name] : '#' + Math.floor(Math.random() * 0xFFFFFF).toString(16).padStart(6, '0');
  $('projDialog').showModal();
}
projForm.onsubmit = async e => {
  e.preventDefault();
  const rename = projForm.rename.value.trim();
  if (!editingProj && state.colors[rename]) return void ($('projError').textContent = tr('Проект с таким названием уже есть'));
  try {
    await api('POST', 'project', { name: editingProj?.name || rename, rename, color: projForm.color.value });
    $('projDialog').close(); refresh();
  } catch (err) { $('projError').textContent = err.message; }
};
$('projDelete').onclick = async () => {
  const p = editingProj;
  $('projDialog').close();
  if (await ask(tr('Удалить проект «{0}»?', p.name), tr('Удалить можно только пустой проект: сайты и базы сначала перенесите в другой проект или удалите.'), tr('Удалить'))) act('POST', 'project-delete', { name: p.name });
};
