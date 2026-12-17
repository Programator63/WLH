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
const alertBox = msg => { $('alert').firstChild.textContent = msg || ''; $('alert').hidden = !msg; };
$('alert').lastChild.onclick = () => alertBox();
const act = (method, url, body) => api(method, url, body).then(() => alertBox(), e => alertBox(e.message)).then(refresh);
// confirm() в окне приложения не работает — свой диалог
const ask = (title, text, yes) => new Promise(res => {
  $('askTitle').textContent = title; $('askText').textContent = text; $('askYes').textContent = yes;
  $('askDialog').onclose = () => res($('askDialog').returnValue === 'yes');
  $('askDialog').returnValue = 'no'; $('askDialog').showModal();
});
for (const b of document.querySelectorAll('[data-close]')) b.onclick = () => b.closest('dialog')?.close();
