// Главная: сколько всего работает.
function pageOverview() {
  put($('hero'), el('span', { className: 'cap' }, tr('Работает')),
    el('div', { className: 'n', ariaLabel: tr('{0} из {1}', up(all), all.length) }, el('span', { className: 'dots', style: { '--c': 'var(--red)' } }, up(all)), el('span', {}, tr('из {0}', all.length))),
    el('dl', {}, el('dt', {}, tr('Сайты')), el('dd', {}, `${up(sites)} / ${sites.length}`), el('dt', {}, tr('Базы')), el('dd', {}, `${up(dbs)} / ${dbs.length}`)),
    down.length ? btn(tr('Упало: {0} — открыть логи', down.length), 'h:down', () => openLogs(down[0].id), 'danger') : !all.length && btn(tr('Добавить первый сайт'), 'h:add', () => { location.hash = '#projects'; openEdit(null); }, 'primary'));
}
