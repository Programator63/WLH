// Перевод интерфейса. Исходный язык — русский: строка в коде служит ключом, переводы лежат в ui/lang/<код>.json.
// LANG, LANGS и DICT отдаёт сервер в /lang.js. Язык меняется в настройках, после этого страница перезагружается.
const tr = (s, ...a) => (DICT[s] ?? s).replace(/\{(\d)\}/g, (_, i) => a[i]);
document.documentElement.lang = LANG;
// статичная разметка index.html переводится один раз: текст, подсказки и подписи для скринридера
for (const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT); w.nextNode();) {
  const n = w.currentNode;
  if (n.nodeType === 3) { const k = n.data.trim(); if (DICT[k]) n.data = n.data.replace(k, () => DICT[k]); }
  else for (const a of ['placeholder', 'title', 'aria-label']) { const v = n.getAttribute(a); if (DICT[v]) n.setAttribute(a, DICT[v]); }
}
