// Страница «Настройки»: общие и среды; обновление программы.
function pageSettings() {
  const kinds = Object.keys(RT).filter(k => state.runtimes.some(r => r.kind === k));
  const rtSection = [
    !state.brew ? el('p', { className: 'empty' }, tr('WLH ставит PHP, Node и базы данных через Homebrew, а он на этом компьютере не найден. Установите его с сайта brew.sh и перезапустите WLH.'))
    : !kinds.length ? el('p', { className: 'empty' }, tr('Загружаю список версий из Homebrew…')) : el('table', {},
      el('thead', {}, el('tr', {}, [tr('Среда'), tr('Состояние'), tr('Действия')].map(h => el('th', { scope: 'col' }, h)))),
      kinds.map(k => el('tbody', {}, el('tr', { className: 'grp' }, el('td', { colSpan: 3 }, RT[k])),
        state.runtimes.filter(r => r.kind === k).map(r => el('tr', {},
          el('td', {}, el('strong', {}, rtName(r.formula)), el('small', { className: 'mono' }, r.formula)),
          el('td', {}, r.version ? tr('Установлен · {0}', r.version) : state.installing === r.formula ? tr('Ставится…') : el('span', { className: 'cap' }, tr('Не установлен'))),
          el('td', {}, !r.version && el('button', { className: 'btn sm', key: 'rt:' + r.formula, disabled: !!state.installing, onclick: () => act('POST', 'install', { formula: r.formula }) }, tr('Установить')))))))),
    state.installLog.length ? el('pre', { className: 'ilog', key: 'ilog' }, state.installLog.slice(-14).join('\n')) : null];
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
      : lost.map(s => hostsNote(s, 's:hosts:' + s.id))),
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
  api('POST', 'update').then(() => alertBox(tr('Обновление установлено — WLH перезапускается.')), e => alertBox(e.message)).then(refresh);
}
