// Страница «Проекты» и форма проекта.
function pageProjects() {
  const count = list => list.length ? tr('{0} из {1} работает', up(list), list.length) : '—';
  put($('pageProjects'), el('h2', {}, tr('Проекты'), btn(tr('Создать проект'), 'pr:add', () => openProject(null), 'primary')),
    !projects.length ? el('p', { className: 'empty' }, tr('Проектов пока нет. Проект объединяет сайты, ботов и базы: на плате это отдельный модуль, который запускается и останавливается целиком.')) : el('table', {},
      el('thead', {}, el('tr', {}, [tr('Проект'), tr('Сайты и боты'), tr('Базы'), tr('Действия')].map(h => el('th', { scope: 'col' }, h)))),
      el('tbody', {}, projects.map(p => el('tr', {},
        el('td', {}, el('span', { className: 'row' }, plogo(p.name), el('strong', {}, p.name))),
        el('td', {}, count(p.sites.filter(s => !s.kind))), el('td', {}, count(p.sites.filter(s => s.kind))),
        el('td', {}, el('div', { className: 'row' },
          p.sites.some(s => !s.running) ? btn(tr('Запустить всё'), `pr:${p.name}:start`, () => act('POST', 'start-all', { project: p.name }), 'sm primary')
            : p.sites.length ? btn(tr('Остановить всё'), `pr:${p.name}:stop`, () => act('POST', 'stop-all', { project: p.name }), 'sm') : null,
          btn(tr('Настройки'), `pr:${p.name}:edit`, () => openProject(p), 'sm'))))))));
}

const projForm = $('projForm');
let editingProj = null, projLogo = ''; // projLogo — картинка в форме: загруженная сейчас или уже сохранённая
const showProjLogo = () => { $('projLogoView').replaceChildren(plogo(projForm.rename.value || '?', projLogo, projForm.color.value)); $('projLogoDrop').hidden = !projLogo; };
projForm.rename.oninput = projForm.color.oninput = showProjLogo;
$('projLogoPick').onclick = () => $('projLogoFile').click();
$('projLogoDrop').onclick = () => { projLogo = ''; showProjLogo(); };
// картинку ужимаем до 96×96 прямо здесь: в данных программы лежит маленький PNG, а не исходный файл
$('projLogoFile').onchange = async e => {
  const file = e.target.files[0]; e.target.value = '';
  if (!file) return;
  try {
    const img = await createImageBitmap(file), c = el('canvas', { width: 96, height: 96 }), k = Math.max(96 / img.width, 96 / img.height);
    c.getContext('2d').drawImage(img, (96 - img.width * k) / 2, (96 - img.height * k) / 2, img.width * k, img.height * k);
    projLogo = c.toDataURL('image/png'); $('projError').textContent = ''; showProjLogo();
  } catch { $('projError').textContent = tr('Не получилось прочитать картинку. Подойдёт PNG, JPEG или WebP.'); }
};
function openProject(p) {
  editingProj = p;
  $('projTitle').textContent = p ? tr('Настройки проекта') : tr('Новый проект');
  $('projError').textContent = '';
  $('projDelete').hidden = $('projAdd').hidden = !p;
  projForm.reset();
  projForm.rename.value = p?.name || '';
  projForm.color.value = p ? state.colors[p.name] : '#' + Math.floor(Math.random() * 0xFFFFFF).toString(16).padStart(6, '0');
  projLogo = (p && state.logos[p.name]) || ''; showProjLogo();
  $('projDialog').showModal();
}
projForm.onsubmit = async e => {
  e.preventDefault();
  const rename = projForm.rename.value.trim();
  if (!editingProj && state.colors[rename]) return void ($('projError').textContent = tr('Проект с таким названием уже есть'));
  try {
    await api('POST', 'project', { name: editingProj?.name || rename, rename, color: projForm.color.value, logo: projLogo });
    $('projDialog').close(); refresh();
  } catch (err) { $('projError').textContent = err.message; }
};
$('projAddSite').onclick = () => { $('projDialog').close(); openEdit(null, editingProj.name); };
$('projAddDb').onclick = () => { $('projDialog').close(); openDb(null, editingProj.name); };
$('projDelete').onclick = async () => {
  const p = editingProj;
  $('projDialog').close();
  if (await ask(tr('Удалить проект «{0}»?', p.name), tr('Удалить можно только пустой проект: сайты и базы сначала перенесите в другой проект или удалите.'), tr('Удалить'))) act('POST', 'project-delete', { name: p.name });
};
