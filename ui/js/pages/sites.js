// Строка сайта в таблице проекта и форма сайта.
const siteRow = s => el('tr', {},
  who(s, s.domain ? el('a', { className: 'url open', href: url(s), title: tr('Открыть в браузере'), key: 't:url:' + s.id, onclick: e => { e.preventDefault(); act('POST', `sites/${s.id}/open`); } }, url(s).replace('https://', ''), el('span', { ariaHidden: 'true' }, ' ↗'))
    : el('small', {}, tr('без домена'))),
  el('td', { className: 'mono' }, s.port || '—'),
  el('td', { className: 'grow' }, status(s), s.status === 'crashed' && crashNote(s, 't:crash:' + s.id), s.deps && depsNote(s, 't:deps:' + s.id), !s.resolves && hostsNote(s, 't:hosts:' + s.id)),
  el('td', {}, el('div', { className: 'row' }, toggle(s, 't:toggle:' + s.id),
    s.domain && btn(tr('Открыть'), 't:open:' + s.id, () => act('POST', `sites/${s.id}/open`), 'sm'),
    btn(tr('Управление'), 't:open-site:' + s.id, () => openEdit(s), 'sm'))));

const form = $('editForm');
let editing = null;
// основа сайта → как его запускать; '@php' — сервер WLH, пустая строка — своя команда
const PRESETS = {
  php: [['@php', tr('Сервер WLH: домен, HTTPS и настройки без команд')], ['php -S 127.0.0.1:$PORT -t public', tr('Laravel / Symfony — папка public')], ['php -S 127.0.0.1:$PORT', tr('Корень проекта')], ['', tr('Своя команда')]],
  node: [['npm run dev -- --port $PORT', 'npm run dev'], ['npm start', tr('npm start — порт в переменной PORT')], ['', tr('Своя команда')]],
  '': [['', tr('Своя команда')]],
};
const BASES = [['php', 'PHP', tr('Сайты и API')], ['node', 'Node.js', tr('Сайты, сборка, боты')], ['', tr('Своё'), tr('Бот, воркер, любая команда')]];
let base = null; // null — в мастере ещё не выбрана
const rtsOf = k => ready(k ? [k] : ['php', 'node']).sort((x, y) => (x.kind === y.kind ? 0 : x.kind === 'php' ? -1 : 1) || (y.version || '').localeCompare(x.version || '', undefined, { numeric: true }));
function drawPickers() {
  $('baseCards').replaceChildren(...BASES.map(([k, name, hint]) => el('button', { type: 'button', className: 'bcard' + (base === k ? ' on' : ''), ariaPressed: base === k, onclick: () => pickBase(k) },
    k ? chip(k) : el('i', { className: 'logo own' }, '>_'), el('b', {}, name), el('small', {}, k ? (rtsOf(k).length ? tr('Версий: {0}', rtsOf(k).length) : tr('не установлено')) : hint))));
  const cur = form.runtime.value, list = rtsOf(base || ''), vchip = (f, main, sub) => el('button', { type: 'button', className: 'vchip' + (cur === f ? ' on' : ''), ariaPressed: cur === f,
    onclick: () => { form.runtime.value = f; form.dataset.rt = f.split('@')[0]; drawPickers(); } }, el('b', {}, main), el('small', {}, sub));
  $('verChips').replaceChildren(...[
    ...list.map(r => vchip(r.formula, (base ? '' : RT[r.kind] + ' ') + (r.formula.split('@')[1] || tr('последняя')), r.version)),
    cur && !list.some(r => r.formula === cur) && vchip(cur, cur, tr('не установлен')),
    vchip('', tr('Из системы'), tr('что найдётся в PATH')),
    base && !list.length && el('span', { className: 'note' }, tr('Версии ставятся в настройках, на вкладке «Среды».'), toRuntimes('e:rt'))].filter(Boolean));
}
// выбор основы: свои способы запуска и версии
function setBase(k) {
  base = k; form.dataset.base = k ?? '';
  $('preset').replaceChildren(...PRESETS[k || ''].map(([value, t]) => el('option', { value }, t)));
  $('presetRow').hidden = !k;
}
// человек нажал карточку основы: подставляем способ запуска и версию по умолчанию, в мастере идём дальше
function pickBase(k) {
  setBase(k);
  if (!k || !form.runtime.value.startsWith(k)) form.runtime.value = (k && rtsOf(k)[0]?.formula) || '';
  $('preset').value = PRESETS[k][0][0]; $('preset').onchange({ target: $('preset') });
  if (form.dataset.step) setStep(2);
}
// мастер из трёх шагов: go(n) показывает шаг, go(0) — всю форму разом (настройки); на шаг, где уже был, можно вернуться нажатием
function makeSteps(f, ol, back, next, saveBtn, draw) {
  const go = n => {
    if (n) { f.dataset.step = n; f.dataset.max = Math.max(+f.dataset.max || 0, n); } else { delete f.dataset.step; delete f.dataset.max; }
    [...ol.children].forEach((li, i) => {
      const can = !!n && i + 1 !== n && i + 1 <= +f.dataset.max;
      li.className = (i + 1 === n ? 'on' : i + 1 < n ? 'done' : '') + (can ? ' can' : '');
      li.tabIndex = can ? 0 : -1; li.onclick = can ? () => go(i + 1) : null; li.onkeydown = e => { if (can && e.key === 'Enter') go(i + 1); };
    });
    back.hidden = !n || n === 1; next.hidden = n !== 2; saveBtn.hidden = !!n && n !== 3; draw();
  };
  back.onclick = () => go(+f.dataset.step - 1); next.onclick = () => go(3);
  return go;
}
const setStep = makeSteps(form, $('editSteps'), $('stepBack'), $('stepNext'), $('editSave'), drawPickers);
function fillEdit(s, project = '') {
  editing = s;
  $('editTitle').textContent = s ? tr('Настройки сайта') : tr('Новый сайт');
  $('editError').textContent = '';
  $('deleteBtn').hidden = !s;
  form.reset();
  const rts = ready(['php', 'node']).map(r => r.formula);
  if (s?.runtime && !rts.includes(s.runtime)) rts.push(s.runtime);
  form.runtime.replaceChildren(el('option', { value: '' }), ...rts.map(value => el('option', { value })));
  if (s) for (const k of ['name', 'project', 'dir', 'command', 'domain', 'runtime', 'docroot', 'phpini', 'env']) form[k].value = s[k] || '';
  form.front.checked = s ? s.front : true; form.listing.checked = !!s?.listing;
  form.port.value = s?.port || '';
  fillProjects(form.project, s?.project || project); form.project.closest('label').hidden = !s && !!project; // со страницы проекта он уже известен
  const rt = s?.runtime.split('@')[0] || '', cmd = s?.command || '';
  setBase(!s ? null : s.server || rt === 'php' || /^php\b/.test(cmd) ? 'php' : rt === 'node' || /^(npm|node|npx|yarn|pnpm|bun)\b/.test(cmd) ? 'node' : '');
  $('preset').value = s?.server ? '@php' : [...$('preset').options].some(o => o.value === s?.command) ? s.command : '';
  setServer(s?.server || '');
  delete form.dataset.max; setStep(s ? 0 : 1);
}
// сайт на сервере WLH: команда и порт не нужны, появляются настройки сервера; версию PHP подставляем первую установленную
function setServer(v) {
  form.server.value = form.dataset.server = v; form.command.required = !v;
  if (v && !form.runtime.value.startsWith('php')) form.runtime.value = rtsOf('php')[0]?.formula || '';
  form.dataset.rt = form.runtime.value.split('@')[0];
}
function openEdit(s, project = '') {
  if (s) { siteTab = 'settings'; location.hash = '#site/' + s.id; return; }
  $('editDialog').append(form); siteShown = ''; form.dataset.sec = 'settings'; fillEdit(null, project); $('editDialog').showModal();
}
$('preset').onchange = e => { const v = e.target.value; setServer(v === '@php' ? 'php' : ''); if (v && v !== '@php') form.command.value = v; drawPickers(); };
$('pickBtn').onclick = async () => {
  try {
    form.dir.value = (await api('POST', 'pick-folder')).dir;
    if (!form.name.value) form.name.value = form.dir.value.split('/').pop();
  } catch {}
};
$('deleteBtn').onclick = async () => {
  const s = editing;
  $('editDialog').close();
  if (await ask(tr('Удалить «{0}»?', s.name), tr('Сайт исчезнет из WLH и будет остановлен. Файлы проекта не трогаются.'), tr('Удалить'))) { location.hash = projHash(s.project); act('DELETE', `sites/${s.id}`); }
};
form.onsubmit = save(form, $('editError'), () => editing?.id || '');
