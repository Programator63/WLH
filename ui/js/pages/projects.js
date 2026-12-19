// Список проектов, страница проекта и форма проекта.
const projHash = name => '#project/' + encodeURIComponent(name || tr('Общий'));
const count = list => list.length ? tr('{0} из {1} работает', up(list), list.length) : '—';
// большой знак проекта: своя картинка или плитка в цвете проекта с буквами из точек
const ptile = (name, logo = state.logos[name], color = state.colors[name] || '#8c8c8c') => logo ? el('img', { className: 'ptile', src: logo, alt: '' })
  : el('i', { className: 'ptile', ariaHidden: 'true', style: { '--c': color } }, el('b', {}, initials(name)));
const runAll = (p, k, cls = '') => p.sites.some(s => !s.running) ? btn(tr('Запустить всё'), k + ':start', e => { e.stopPropagation(); act('POST', 'start-all', { project: p.name }); }, cls + ' primary')
  : p.sites.length ? btn(tr('Остановить всё'), k + ':stop', e => { e.stopPropagation(); act('POST', 'stop-all', { project: p.name }); }, cls) : null;

function pageProjects() {
  put($('pageProjects'), el('h2', {}, tr('Проекты'), btn(tr('Создать проект'), 'pr:add', () => openProject(null), 'primary')),
    !projects.length ? el('p', { className: 'empty' }, tr('Проектов пока нет. Проект объединяет сайты, ботов и базы: на плате это отдельный модуль, который запускается и останавливается целиком.'))
      : el('div', { className: 'pgrid' }, projects.map(p => {
        const ws = p.sites.filter(s => !s.kind), ds = p.sites.filter(s => s.kind), bad = p.sites.some(s => s.status === 'crashed');
        return el('a', { className: 'pcard', href: projHash(p.name), key: 'pr:' + p.name },
          el('span', { className: 'row' }, ptile(p.name), el('span', { className: 'st ' + (bad ? 'crashed' : up(p.sites) ? 'running' : 'stopped'), style: { '--c': bad ? 'var(--red)' : up(p.sites) ? 'var(--text)' : 'var(--idle)' } }, bad ? tr('Есть упавшие') : up(p.sites) ? tr('Работает') : tr('Остановлен'))),
          el('strong', {}, p.name),
          el('dl', {}, el('dt', {}, tr('Сайты и боты')), el('dd', {}, count(ws)), el('dt', {}, tr('Базы')), el('dd', {}, count(ds))),
          el('span', { className: 'row' }, el('span', { className: 'cap' }, tr('Открыть →')), runAll(p, 'pr:' + p.name, 'sm')));
      })));
}

// ---------- страница проекта: шапка по брендбуку, ниже сайты, базы и общее окружение ----------
let projTab = 'items', projName = '', projEnvFor = null, projEnvForm = null;
const projEnv = () => projEnvForm ||= (() => {
  const err = el('p', { className: 'error', role: 'alert' });
  const f = el('form', { className: 'penv', onsubmit: e => { e.preventDefault(); err.textContent = ''; api('POST', 'project', { name: projName, env: f.env.value, phpini: f.phpini.value }).then(() => { toast(tr('Окружение проекта сохранено')); refresh(); }, x => { err.textContent = x.message; }); } },
    el('div', { className: 'row' }, el('p', { className: 'empty' }, tr('Общее для всех сайтов, ботов и команд проекта. Значение, заданное у самого сайта, сильнее. Применяется при следующем запуске сайта.')), el('button', { className: 'btn primary' }, tr('Сохранить'))),
    err,
    el('div', { className: 'pcols' },
      el('label', { className: 'pbox' }, el('span', { className: 'cap' }, tr('Переменные окружения')),
        el('span', {}, tr('Общий .env проекта. По одной на строку: ИМЯ=значение. Доходят до PHP, Node.js и любой команды в консоли.')),
        el('code', {}, 'APP_ENV=local'),
        el('textarea', { name: 'env', className: 'mono', key: 'pj:env', placeholder: tr('ИМЯ=значение'), spellcheck: false })),
      el('label', { className: 'pbox' }, el('span', { className: 'cap' }, tr('Настройки PHP')),
        el('span', {}, tr('Для PHP-сайтов проекта. По одной на строку, как в php.ini: ключ = значение.')),
        el('code', {}, 'memory_limit = 512M'),
        el('textarea', { name: 'phpini', className: 'mono', key: 'pj:ini', placeholder: tr('ключ = значение'), spellcheck: false }))));
  return f;
})();

function pageProject() {
  if (page !== 'project') return;
  const p = projects.find(x => x.name === projName);
  if (!p) { location.hash = '#projects'; return; } // проект удалён или переименован
  const ws = p.sites.filter(s => !s.kind), ds = p.sites.filter(s => s.kind), engs = dbEngines();
  const tab = (id, label) => el('button', { className: 'btn sm' + (projTab === id ? ' on' : ''), key: 'pj:tab:' + id, role: 'tab', ariaSelected: projTab === id, onclick: () => { projTab = id; render(); } }, label);
  const head = [tr('Порт'), tr('Состояние'), tr('Действия')];
  const table = (first, rows) => el('table', {}, el('thead', {}, el('tr', {}, [first, ...head].map(h => el('th', { scope: 'col' }, h)))), el('tbody', {}, rows));
  if (projEnvFor !== p.name) { const c = state.projects[p.name] || {}, f = projEnv(); f.env.value = c.env || ''; f.phpini.value = c.phpini || ''; projEnvFor = p.name; }
  put($('pageProject'),
    el('div', { className: 'phead' }, ptile(p.name),
      el('div', {}, el('a', { className: 'cap', href: '#projects', key: 'pj:back' }, tr('← Проекты')), el('h1', { className: 'dots', style: { '--c': 'var(--text)' } }, p.name),
        el('span', { className: 'cap' }, tr('Сайты и боты') + ': ' + count(ws) + ' · ' + tr('Базы') + ': ' + count(ds))),
      el('span', { className: 'row' }, runAll(p, 'pj:all'), btn(tr('Настройки'), 'pj:edit', () => openProject(p)))),
    el('div', { className: 'row' }, el('span', { className: 'seg', role: 'tablist' }, tab('items', tr('Сайты и базы')), tab('env', tr('Окружение')))),
    projTab === 'env' ? projEnv() : [
      el('h2', {}, tr('Сайты и боты'), btn(tr('Добавить сайт'), 'pj:site', () => openEdit(null, p.name), 'sm primary')),
      ws.length ? table(tr('Сайт'), ws.map(siteRow)) : el('p', { className: 'empty' }, tr('Сайтов пока нет. Сайт — это папка и команда запуска: PHP, Node или любой свой процесс, например бот.')),
      el('h2', {}, tr('Базы данных'), engs.length ? btn(tr('Добавить базу'), 'pj:db', () => openDb(null, p.name), 'sm') : null),
      ds.length ? table(tr('База'), ds.map(dbRow)) : el('p', { className: 'empty' }, engs.length ? tr('Баз пока нет. WLH сам создаст папку с данными и запустит сервер на выбранном порту.')
        : [tr('Ни одной СУБД не установлено. PostgreSQL, MySQL и Redis нужной версии ставятся в настройках, на вкладке «Среды». '), toRuntimes('pj:rt')])]);
}

const projForm = $('projForm');
let editingProj = null, projLogo = ''; // projLogo — картинка в форме: загруженная сейчас или уже сохранённая
const PALETTE = ['#FF7A1A', '#FFD21F', '#3DDC84', '#2EC5FF', '#7C6CFF', '#FF4FA3', '#00D5B0', '#B6F23C']; // та же, из которой ядро выбирает цвет новому проекту
const showProjLogo = () => {
  $('projLogoView').replaceChildren(ptile(projForm.rename.value || '?', projLogo, projForm.color.value)); $('projLogoDrop').hidden = !projLogo;
  const cur = projForm.color.value.toUpperCase(); let hit = false;
  for (const b of $('projColors').querySelectorAll('button')) hit = b.classList.toggle('on', b.dataset.c === cur) || hit;
  projForm.color.classList.toggle('on', !hit);
};
$('projColors').prepend(...PALETTE.map(c => el('button', { type: 'button', ariaLabel: c, style: { '--c': c }, onclick: () => { projForm.color.value = c; showProjLogo(); } })));
for (const b of $('projColors').querySelectorAll('button')) b.dataset.c = b.getAttribute('aria-label');
projForm.rename.oninput = projForm.color.oninput = showProjLogo;
$('projLogoDrop').onclick = () => { projLogo = ''; showProjLogo(); };
// картинку ужимаем до 256×256 прямо здесь: хватает для крупной плитки на экране Retina, а в данных программы лежит небольшой PNG
$('projLogoPick').onclick = async () => {
  let src; try { src = (await api('POST', 'pick-image')).url; } catch (e) { $('projError').textContent = e.message; return; }
  try {
    const img = new Image(); img.src = src; await img.decode();
    const N = 256, c = el('canvas', { width: N, height: N }), w = img.naturalWidth, h = img.naturalHeight, k = Math.max(N / w, N / h), x = c.getContext('2d');
    x.imageSmoothingQuality = 'high'; x.drawImage(img, (N - w * k) / 2, (N - h * k) / 2, w * k, h * k);
    projLogo = c.toDataURL('image/png'); $('projError').textContent = ''; showProjLogo();
  } catch { $('projError').textContent = tr('Не получилось прочитать картинку. Подойдёт PNG, JPEG или WebP.'); }
};
function openProject(p) {
  editingProj = p;
  $('projTitle').textContent = p ? tr('Настройки проекта') : tr('Новый проект');
  $('projError').textContent = '';
  $('projDelete').hidden = !p;
  projForm.reset();
  projForm.rename.value = p?.name || '';
  projForm.color.value = p ? state.colors[p.name] : PALETTE[Math.floor(Math.random() * PALETTE.length)];
  projLogo = (p && state.logos[p.name]) || ''; showProjLogo();
  $('projDialog').showModal();
}
projForm.onsubmit = async e => {
  e.preventDefault();
  const rename = projForm.rename.value.trim();
  if (!editingProj && state.colors[rename]) return void ($('projError').textContent = tr('Проект с таким названием уже есть'));
  try {
    await api('POST', 'project', { name: editingProj?.name || rename, rename, color: projForm.color.value, logo: projLogo });
    $('projDialog').close();
    if (page === 'project' || !editingProj) { projName = rename; projEnvFor = null; await refresh(); location.hash = projHash(rename); } else refresh();
  } catch (err) { $('projError').textContent = err.message; }
};
$('projDelete').onclick = async () => {
  const p = editingProj;
  $('projDialog').close();
  if (await ask(tr('Удалить проект «{0}»?', p.name), tr('Удалить можно только пустой проект: сайты и базы сначала перенесите в другой проект или удалите.'), tr('Удалить'))) act('POST', 'project-delete', { name: p.name });
};
