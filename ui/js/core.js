// Основа интерфейса: сборка DOM, запросы к API, сообщения и диалог подтверждения.
const $ = id => document.getElementById(id);
// DOM собираем через textContent — логи и названия не могут внедрить HTML
const clean = kids => kids.flat(Infinity).filter(k => k != null && k !== false && k !== '');
const el = (tag, props = {}, ...kids) => {
  const { style, key, ...rest } = props;
  const e = Object.assign(document.createElement(tag), rest);
  if (key) e.dataset.key = key; // по ключу возвращаем фокус после перерисовки
  if (style) for (const k in style) e.style.setProperty(k, style[k]);
  e.append(...clean(kids));
  return e;
};
const put = (node, ...kids) => node.replaceChildren(...clean(kids));
const btn = (label, key, onclick, cls = '') => el('button', { className: 'btn ' + cls, key, onclick }, label);

const api = async (method, url, body) => {
  const r = await fetch('/api/' + url, { method, body: body && JSON.stringify(body) });
  const j = await r.json();
  if (!r.ok) throw new Error(j.error || r.statusText);
  return j;
};
// ошибка остаётся на экране, пока её не закроют или действие не удастся
// уведомления — стопкой справа сверху; ошибка висит, пока её не закроют, остальные уходят сами
// сверху — откуда оно и когда, ниже — что случилось и подробность; у события сайта — переход к его логам
const toast = (text, kind = 'ok', title = '', src = '', site = '') => {
  const close = () => { t.classList.add('out'); setTimeout(() => t.remove(), 260); };
  if (!title) [title, text] = [text, ''];
  const t = el('div', { className: 'toast ' + kind, role: kind === 'bad' ? 'alert' : 'status' },
    el('div', { className: 'src' }, el('span', {}, src || (kind === 'bad' ? tr('Ошибка') : 'WLH')), el('time', {}, new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }))),
    el('b', {}, title), text && el('p', { className: 'mono' }, text),
    site.startsWith('mail:') ? el('button', { className: 'btn sm', onclick: () => { close(); openMail(site.slice(5)); } }, tr('Открыть письмо'))
      : site && el('button', { className: 'btn sm', onclick: () => { close(); openLogs(site); } }, tr('Открыть логи')),
    el('button', { className: 'x', ariaLabel: tr('Закрыть'), onclick: close }, '×'));
  $('toasts').prepend(t);
  while ($('toasts').children.length > 4) $('toasts').lastChild.remove();
  if (kind !== 'bad') setTimeout(close, 6000);
};
const alertBox = msg => { if (msg) toast(msg, 'bad'); };
// события из ядра (упал сайт, кончилась установка): показываем только те, что случились после открытия окна
let seenNotice = -1;
const showNotices = list => {
  if (seenNotice < 0) seenNotice = list.at(-1)?.id || 0;
  for (const n of list) if (n.id > seenNotice) { seenNotice = n.id; toast(n.text, n.kind, n.title, n.src, n.site); }
};
const act = (method, url, body) => api(method, url, body).then(() => alertBox(), e => alertBox(e.message)).then(refresh);
// confirm() в окне приложения не работает — свой диалог
// keep — подпись галочки «запомнить выбор»; отмечена ли она, читают из $('askKeep').checked
const ask = (title, text, yes, keep = '') => new Promise(res => {
  $('askTitle').textContent = title; $('askText').textContent = text; $('askYes').textContent = yes;
  $('askKeepRow').hidden = !keep; $('askKeepText').textContent = keep; $('askKeep').checked = false; $('askYes').classList.toggle('danger', !keep); $('askYes').classList.toggle('primary', !!keep);
  $('askDialog').onclose = () => res($('askDialog').returnValue === 'yes');
  $('askDialog').returnValue = 'no'; $('askDialog').showModal();
});
for (const b of document.querySelectorAll('[data-close]')) b.onclick = () => b.closest('dialog')?.close();
