// Страница «Настройки»: общие и среды; обновление программы.
let rtAsked = false, rtBusy = false, phpIniForm;
const POPULAR = ['redis', 'xdebug', 'imagick', 'mongodb', 'apcu', 'pcov', 'memcached', 'swoole', 'igbinary', 'yaml', 'amqp', 'grpc'];
const loadExts = f => api('GET', 'php-ext?formula=' + encodeURIComponent(f)).then(r => { rtExts[f] = r; render(); }, () => {});
const openVer = f => { rtVer = f; render(); loadExts(f); };
// быстрый переход к среде из любого места: у PHP — сразу на страницу версии с расширениями
const goRuntime = f => { const r = state.runtimes.find(x => x.formula === f); if (!r) return; setTab = 'runtimes'; rtKind = r.kind; rtTab = 'versions'; rtVer = r.kind === 'php' && r.version ? f : ''; if (r.kind === 'php') phpIni().content.value = state.phpIni; location.hash = '#settings'; render(); if (rtVer) loadExts(f); }; // полный список версий ядро запрашивает у издателей один раз, когда открывают «Среды»
const verNum = f => f.includes('@') ? f.split('@')[1].split('.').map(Number) : null;
// новые версии сверху; запись без номера («последняя» из Homebrew) — в конце
const byVersion = (a, b) => { const x = verNum(a.formula), y = verNum(b.formula); return !x || !y ? (x ? -1 : y ? 1 : 0) : (y[0] - x[0]) || ((y[1] || 0) - (x[1] || 0)); };
// общие настройки PHP: форма живёт между перерисовками, чтобы набранное не стиралось
const phpIni = () => phpIniForm ||= (() => {
  const err = el('p', { className: 'error', role: 'alert' });
  const f = el('form', { className: 'rtset', onsubmit: e => { e.preventDefault(); err.textContent = ''; api('POST', 'php-ini', { content: f.content.value }).then(() => { toast(tr('Настройки PHP сохранены')); refresh(); }, x => { err.textContent = x.message; }); } },
    el('span', { className: 'cap' }, tr('Настройки PHP для всех сайтов')),
    el('p', {}, tr('По одной на строку, как в php.ini. Настройка сайта с тем же ключом сильнее. Запущенным сайтам нужен перезапуск.')),
    el('textarea', { name: 'content', className: 'mono', rows: 5, key: 'rt:phpini', placeholder: 'memory_limit = 512M\nupload_max_filesize = 64M', spellcheck: false, ariaLabel: tr('Настройки PHP для всех сайтов') }),
    err, el('div', { className: 'row' }, el('button', { className: 'btn primary' }, tr('Сохранить'))));
  return f;
})();
function pageSettings() {
  const all = state.runtimes, kinds = Object.keys(RT).filter(k => all.some(r => r.kind === k));
  if (setTab === 'runtimes' && !rtAsked) { rtAsked = true; api('POST', 'runtimes-refresh').catch(() => {}); }
  const list = k => all.filter(r => r.kind === k).sort(byVersion), ver = all.find(r => r.formula === rtVer && r.version), ext = rtExts[rtVer];
  if (ver && rtBusy && !state.installing) loadExts(rtVer); // расширение доставили — список версии устарел
  rtBusy = !!state.installing;
  const ilog = state.installLog.length ? el('pre', { className: 'ilog', key: 'ilog' }, state.installLog.slice(-14).join('\n')) : null;
  const rtSection = !kinds.length ? [el('p', { className: 'empty' }, tr('Загружаю список версий…'))] : !kinds.includes(rtKind) ? [
    el('p', { key: 'rt:note' }, tr('PHP, Node.js и PostgreSQL WLH скачивает сам и хранит в своей папке — от программ на компьютере они не зависят. MySQL и Redis готовыми для macOS не выпускают: они ставятся через Homebrew, если он есть.')),
    el('div', { className: 'rtgrid' }, kinds.map(k => {
      const vs = list(k), got = [...new Set(vs.filter(r => r.version).map(r => r.formula.split('@')[1] || r.version.split(/[._]/).slice(0, ['node', 'postgres'].includes(k) ? 1 : 2).join('.')))].sort((x, y) => y.localeCompare(x, undefined, { numeric: true }));
      return el('button', { className: 'rtcard' + (got.length ? ' on' : ''), key: 'rtk:' + k, onclick: () => { rtKind = k; rtVer = ''; rtTab = 'versions'; if (k === 'php') phpIni().content.value = state.phpIni; render(); } },
        chip(k), el('span', { className: 'n' }, got.length ? '● ' + got.length : '○'), el('b', {}, RT[k]),
        el('small', {}, got.length ? got.join(' · ') : tr('не установлено')), el('span', { className: 'cap' }, tr('Доступно версий: {0}', vs.length)));
    })), ilog] : rtKind === 'php' && ver ? [
    // страница одной версии PHP: что в ней подключено и что можно доставить
    el('div', { className: 'rthead' }, btn('← PHP', 'rt:back', () => { rtVer = ''; render(); }, 'sm'), chip('php'), el('b', {}, rtName(ver.formula)),
      el('small', { className: 'mono dim' }, ver.version + ' · ' + (ver.pecl ? 'Homebrew' : tr('Скачивает WLH')))),
    el('span', { className: 'cap', key: 'rt:extcap' }, ext ? tr('Подключено расширений: {0}', ext.exts.length) : tr('Расширения')),
    el('div', { className: 'exts' }, ext ? ext.exts.map(x => el('span', {}, x)) : tr('Загружаю…')),
    !ver.pecl ? el('p', { className: 'empty' }, tr('В сборке, которую скачивает WLH, набор расширений постоянный. Если нужного нет — поставьте эту версию PHP через Homebrew: к ней расширения добавляются.')) : [
      el('span', { className: 'cap' }, tr('Доставить расширение')),
      el('form', { className: 'extadd', key: 'rt:ext', onsubmit: e => { e.preventDefault(); act('POST', 'php-ext', { formula: ver.formula, ext: e.target.ext.value.trim().toLowerCase() }); } },
        (i => (i.setAttribute('list', 'extList'), i))(el('input', { name: 'ext', key: 'rt:extn', className: 'mono', required: true, placeholder: 'redis', pattern: '[A-Za-z][A-Za-z0-9_]{1,30}', autocomplete: 'off', spellcheck: false, ariaLabel: tr('Расширение') })),
        el('datalist', { id: 'extList' }, (ext?.available || []).map(x => el('option', { value: x }))),
        el('button', { className: 'btn primary', disabled: !!state.installing }, state.installing ? tr('Ставится…') : tr('Установить')),
        el('p', {}, ext?.available.length ? tr('В каталоге PECL доступно {0} — начните вводить название. Как в ошибке Composer: «ext-redis» → redis. Сборка идёт несколько минут.', ext.available.length)
          : tr('Название как в ошибке Composer: «ext-redis» → redis. Сборка идёт несколько минут.'))),
      el('div', { className: 'exts pick' }, POPULAR.filter(x => ext?.available.includes(x)).map(x => el('button', { type: 'button', key: 'ext:' + x, title: tr('Подставить в поле'), onclick: () => { const i = document.querySelector('.extadd input'); i.value = x; i.focus(); } }, '+ ' + x)))],
    ilog] : [
    el('div', { className: 'rthead' }, btn('← ' + tr('Среды'), 'rt:back', () => { rtKind = ''; render(); }, 'sm'), chip(rtKind), el('b', {}, RT[rtKind]),
      rtKind === 'php' && el('span', { className: 'seg', role: 'tablist' }, ...[['versions', tr('Версии')], ['settings', tr('Настройки')]].map(([id, label]) =>
        el('button', { className: 'btn sm' + (rtTab === id ? ' on' : ''), key: 'rtt:' + id, role: 'tab', ariaSelected: rtTab === id, onclick: () => { rtTab = id; render(); } }, label)))),
    ...(rtKind === 'php' && rtTab === 'settings' ? [phpIni()] : [el('table', {},
      el('thead', {}, el('tr', {}, [tr('Версия'), tr('Состояние'), tr('Источник'), tr('Действия')].map(h => el('th', { scope: 'col' }, h)))),
      el('tbody', {}, list(rtKind).map(r => el('tr', {},
        el('td', {}, el('strong', {}, rtName(r.formula))),
        el('td', {}, r.version ? el('span', { className: 'st', style: { '--c': 'var(--text)' } }, tr('Установлен · {0}', r.version)) : state.installing === r.formula ? tr('Ставится…') : el('span', { className: 'cap' }, tr('Не установлен'))),
        el('td', {}, el('span', { className: 'cap' }, r.version ? (r.pecl ? 'Homebrew' : r.own ? tr('Скачивает WLH') : 'Homebrew') : r.own ? tr('Скачивает WLH') : 'Homebrew')),
        el('td', {}, el('div', { className: 'row' }, r.version ? rtKind === 'php' && btn(tr('Расширения'), 'rtv:' + r.formula, () => openVer(r.formula), 'sm')
          : el('button', { className: 'btn sm', key: 'rt:' + r.formula, disabled: !!state.installing || (!r.own && !state.brew), title: !r.own && !state.brew ? tr('Нужен Homebrew') : '', onclick: () => act('POST', 'install', { formula: r.formula }) }, tr('Установить')))))))), ilog])];
  const lost = sites.filter(s => !s.resolves);
  const card = (title, ...body) => el('div', { className: 'card' }, el('span', { className: 'cap' }, title), el('div', {}, body));
  const tab = (id, label) => el('button', { className: 'btn sm' + (setTab === id ? ' on' : ''), key: 'tab:' + id, role: 'tab', ariaSelected: setTab === id, onclick: () => { setTab = id; render(); } }, label);
  put($('pageSettings'), el('h2', {}, tr('Настройки'), el('span', { className: 'seg', role: 'tablist' }, tab('general', tr('Общие')), tab('runtimes', tr('Среды')))),
    ...(setTab === 'runtimes' ? rtSection : [
    card(tr('HTTPS-прокси'), state.proxyErrors.length ? state.proxyErrors.map(e => el('div', { className: 'note bad' }, e))
      : el('p', {}, tr('Работает на порту {0}. Запросы по HTTP перенаправляются на HTTPS.', state.httpsPort))),
    card(tr('Сертификат'), state.caTrusted ? el('p', {}, tr('Локальный центр сертификации добавлен в доверенные: браузеры открывают сайты без предупреждений.'))
      : [el('p', {}, tr('Локальный центр сертификации не добавлен в доверенные, поэтому браузер покажет предупреждение о небезопасном сайте. macOS спросит пароль.')), trust('s:trust')],
      el('p', { className: 'mono' }, state.dataDir + '/ca.crt')),
    card(tr('Домены'), !lost.length ? el('p', {}, sites.some(s => s.domain) ? tr('Все домены указывают на этот компьютер.') : tr('Доменов пока нет. Домены *.localhost работают без настройки.'))
      : lost.map(s => hostsNote(s, 's:hosts:' + s.id)),
      el('label', { className: 'chk' }, el('input', { type: 'checkbox', key: 's:autohosts', checked: state.autoHosts, onchange: e => act('POST', 'auto-hosts', { on: e.target.checked }) }),
        el('span', {}, tr('Добавлять домены в /etc/hosts самому, без вопроса — при сохранении и запуске сайта. macOS спросит пароль.')))),
    card(tr('Версия'), el('p', {}, state.version === 'dev' ? tr('Сборка для разработки — обновления не проверяются.')
        : state.update ? tr('Установлена {0}, доступна {1}.', state.version, state.update) + (state.canUpdate ? tr(' Запущенные сайты и базы остановятся и поднимутся снова после перезапуска.') : '')
        : tr('Установлена {0} — это последняя версия.', state.version)),
      state.version !== 'dev' && el('div', { className: 'row' }, state.update && updateBtn('s:update'),
        btn(tr('Проверить обновления'), 's:check', e => { const b = e.target; b.disabled = true; api('POST', 'check-update').then(() => alertBox(), err => alertBox(err.message)).then(refresh).finally(() => { b.disabled = false; }); }, 'sm'))),
    card(tr('Язык'), el('select', { key: 's:lang', ariaLabel: tr('Язык'), style: { 'max-width': '260px' },
      onchange: e => api('POST', 'lang', { lang: e.target.value }).then(() => location.reload(), err => alertBox(err.message)) },
      LANGS.map(([code, name]) => el('option', { value: code, selected: code === LANG }, name)))),
    card(tr('Данные'), el('p', {}, tr('Список сайтов, базы и ключи сертификатов хранятся только на этом компьютере. Аккаунтов и телеметрии нет: в сеть WLH обращается только за номером новой версии.')), el('p', { className: 'mono' }, state.dataDir))]));
}

async function installUpdate() {
  if (!await ask(tr('Обновить WLH до {0}?', state.update), tr('Программа скачает новую версию с GitHub и перезапустится. Запущенные сайты и базы остановятся и поднимутся снова.'), tr('Обновить'))) return;
  state.updating = true; render();
  api('POST', 'update').then(() => toast(tr('Обновление установлено — WLH перезапускается.')), e => alertBox(e.message)).then(refresh);
}
