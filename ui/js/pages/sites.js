// Страница «Сайты» и форма сайта.
function pageSites() {
  put($('pageSites'), el('h2', {}, tr('Сайты'), btn(tr('Добавить сайт'), 'add', () => openEdit(null), 'primary')),
    !sites.length ? el('p', { className: 'empty' }, tr('Сайтов пока нет. Сайт — это папка и команда запуска: PHP, Node или любой свой процесс, например бот.')) : el('table', {},
      el('thead', {}, el('tr', {}, [tr('Сайт'), tr('Порт'), tr('Состояние'), tr('Действия')].map(h => el('th', { scope: 'col' }, h)))),
      projects.map(p => ({ name: p.name, sites: p.sites.filter(s => !s.kind) })).filter(p => p.sites.length).map(p => el('tbody', {},
        el('tr', { className: 'grp' }, el('td', { colSpan: 4 }, el('div', { className: 'row' }, el('span', { className: 'row' }, plogo(p.name), p.name), el('span', { className: 'row' },
          p.sites.some(s => !s.running) && btn(tr('Запустить всё'), `p:${p.name}:start`, () => act('POST', 'start-all', { project: p.name }), 'sm'),
          p.sites.some(s => s.running) && btn(tr('Остановить всё'), `p:${p.name}:stop`, () => act('POST', 'stop-all', { project: p.name }), 'sm'))))),
        p.sites.map(s => el('tr', {},
          who(s, el('small', { className: s.domain ? 'url' : '' }, s.domain ? url(s).replace('https://', '') : tr('без домена'))),
          el('td', { className: 'mono' }, s.port || '—'),
          el('td', { className: 'grow' }, status(s), s.status === 'crashed' && el('small', { className: 'err mono' }, s.error), s.deps && depsNote(s, 't:deps:' + s.id), !s.resolves && hostsNote(s, 't:hosts:' + s.id)),
          el('td', {}, el('div', { className: 'row' }, toggle(s, 't:toggle:' + s.id),
            s.domain && btn(tr('Открыть'), 't:open:' + s.id, () => act('POST', `sites/${s.id}/open`), 'sm'),
            btn(tr('Управление'), 't:open-site:' + s.id, () => openEdit(s), 'sm')))))))));
}

const form = $('editForm');
let editing = null;
function fillEdit(s, project = '') {
  editing = s;
  $('editTitle').textContent = s ? tr('Настройки сайта') : tr('Новый сайт');
  $('editError').textContent = '';
  $('deleteBtn').hidden = !s;
  form.reset();
  const rts = ready(['php', 'node']).map(r => [r.formula, `${rtName(r.formula)} (${r.version})`]);
  if (s?.runtime && !rts.some(r => r[0] === s.runtime)) rts.push([s.runtime, tr('{0} — не установлен', s.runtime)]);
  form.runtime.replaceChildren(el('option', { value: '' }, tr('Из системы — что найдётся в PATH')), ...rts.map(([value, t]) => el('option', { value }, t)));
  if (s) for (const k of ['name', 'project', 'dir', 'command', 'domain', 'runtime', 'docroot', 'phpini', 'env']) form[k].value = s[k] || '';
  form.front.checked = s ? s.front : true; form.listing.checked = !!s?.listing;
  form.port.value = s?.port || '';
  fillProjects(form.project, s?.project || project);
  $('preset').value = s?.server ? '@php' : [...$('preset').options].some(o => o.value === s?.command) ? s.command : '';
  setServer(s?.server || '');
}
// сайт на сервере WLH: команда и порт не нужны, появляются настройки сервера; версию PHP подставляем первую установленную
function setServer(v) {
  form.server.value = form.dataset.server = v; form.command.required = !v; form.runtime.onchange = () => { form.dataset.rt = form.runtime.value.split('@')[0]; };
  if (v && !form.runtime.value.startsWith('php')) form.runtime.value = [...form.runtime.options].find(o => o.value.startsWith('php'))?.value || '';
  form.runtime.onchange();
}
function openEdit(s, project = '') {
  if (s) { siteTab = 'settings'; location.hash = '#site/' + s.id; return; }
  $('editDialog').append(form); fillEdit(null, project); siteShown = ''; form.dataset.sec = 'settings'; $('editDialog').showModal();
}
$('preset').onchange = e => { const v = e.target.value; setServer(v === '@php' ? 'php' : ''); if (v && v !== '@php') form.command.value = v; };
$('pickBtn').onclick = async () => {
  try {
    form.dir.value = (await api('POST', 'pick-folder')).dir;
    if (!form.name.value) form.name.value = form.dir.value.split('/').pop();
  } catch {}
};
$('deleteBtn').onclick = async () => {
  const s = editing;
  $('editDialog').close();
  if (await ask(tr('Удалить «{0}»?', s.name), tr('Сайт исчезнет из WLH и будет остановлен. Файлы проекта не трогаются.'), tr('Удалить'))) act('DELETE', `sites/${s.id}`);
};
form.onsubmit = save(form, $('editError'), () => editing?.id || '');
