// Страница «Почта»: письма, которые отправили сайты. Слева список, справа письмо или подключение.
let mailList = null, mailSig = '', mailSel = null, mailOpen = null, mailView = 'html', mailDrawn = '';
const mailWhen = ms => { const d = new Date(ms), now = new Date(); return d.toDateString() === now.toDateString() ? d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : d.toLocaleDateString([], { day: 'numeric', month: 'short' }); };
const mailName = s => (s || '').replace(/\s*<[^>]*>/, '').replace(/^"|"$/g, '') || s || '—';
const mailSize = n => n < 1024 ? n + ' B' : n < 1 << 20 ? (n / 1024).toFixed(0) + ' KB' : (n / (1 << 20)).toFixed(1) + ' MB';
const loadMail = () => api('GET', 'mail').then(l => { mailList = l; render(); }, () => {});
const pickMail = id => {
  mailSel = id; mailOpen = null; render();
  if (id) api('GET', 'mail/' + id).then(m => { if (mailSel !== id) return; mailOpen = m; mailView = m.hasHtml ? 'html' : 'text'; refresh(); }, e => { mailSel = null; alertBox(e.message); render(); });
};
const openMail = id => { location.hash = '#mail'; pickMail(id); };

function mailSetup(m) {
  const form = el('form', { className: 'mform', onsubmit: e => { e.preventDefault(); act('POST', 'mail/settings', { port: +form.port.value, off: !form.on.checked, user: form.user.value.trim(), pass: form.pass.value }); } },
    el('div', { className: 'fields' },
      el('label', {}, tr('Порт SMTP'), el('input', { name: 'port', type: 'number', min: 1024, max: 65535, value: m.port, key: 'm:port' })),
      el('label', {}, tr('Логин'), el('input', { name: 'user', value: m.user, placeholder: tr('любой'), autocomplete: 'off', spellcheck: false, key: 'm:user' })),
      el('label', {}, tr('Пароль'), el('input', { name: 'pass', value: m.pass, placeholder: tr('любой'), autocomplete: 'off', spellcheck: false, key: 'm:pass' }))),
    el('div', { className: 'row' },
      el('label', { className: 'check' }, el('input', { name: 'on', type: 'checkbox', checked: m.on, key: 'm:on' }), tr('Принимать письма')),
      el('span', { className: 'gap' }), btn(tr('Сохранить'), 'm:save', null, '')),
    el('small', { className: 'cap' }, m.user ? tr('Письма принимаются только с этим логином и паролем.') : tr('Логин и пароль пустые — подойдут любые. Задайте свои, если сайту нужен настоящий вход.')));
  const u = m.user || 'null', p = m.pass || 'null', cred = m.user ? `${encodeURIComponent(m.user)}:${encodeURIComponent(m.pass)}@` : '';
  const ex = [
    [tr('Любая программа'), `host: 127.0.0.1\nport: ${m.port}\n` + (m.user ? `user: ${m.user}\npassword: ${m.pass}\n` + tr('шифрование: нет') : tr('шифрование: нет · логин и пароль: любые или пустые'))],
    ['Laravel · .env', `MAIL_MAILER=smtp\nMAIL_HOST=127.0.0.1\nMAIL_PORT=${m.port}\nMAIL_USERNAME=${u}\nMAIL_PASSWORD=${p}\nMAIL_ENCRYPTION=null`],
    ['Symfony · .env', `MAILER_DSN=smtp://${cred}127.0.0.1:${m.port}`],
    ['Node.js · Nodemailer', `nodemailer.createTransport({ host: '127.0.0.1', port: ${m.port}, secure: false${m.user ? `, auth: { user: '${m.user}', pass: '${m.pass}' }` : ''} })`],
    ['Django · settings.py', `EMAIL_HOST = '127.0.0.1'\nEMAIL_PORT = ${m.port}` + (m.user ? `\nEMAIL_HOST_USER = '${m.user}'\nEMAIL_HOST_PASSWORD = '${m.pass}'` : '')]];
  return el('div', { className: 'mread' }, el('h3', {}, tr('Подключение')),
    el('p', { className: 'empty' }, tr('WLH принимает любое письмо, которое сайт отправит на этот адрес, и показывает его здесь. Наружу письма не уходят — настоящим людям ничего не придёт.')),
    form, ex.map(([t, text], i) => el('div', { className: 'card' }, el('span', { className: 'cap' }, t), el('div', { className: 'row code' }, el('pre', { className: 'mono' }, text), copyBtn(text, 'mx:' + i, tr('Копировать'))))));
}

function mailRead(m) {
  const src = `/api/mail/${m.id}/`, tab = (k, t) => el('button', { className: 'btn sm' + (mailView === k ? ' on' : ''), key: 'm:v:' + k, onclick: () => { mailView = k; render(); } }, t);
  const line = (k, v) => v && el('div', {}, el('span', { className: 'cap' }, k), el('span', {}, v));
  return el('div', { className: 'mread' },
    el('h3', {}, m.subject),
    el('div', { className: 'mhead' }, line(tr('От'), m.from), line(tr('Кому'), m.to), line(tr('Копия'), m.cc), line(tr('Ответ на'), m.replyTo), line(tr('Когда'), new Date(m.date).toLocaleString())),
    el('div', { className: 'row' }, el('span', { className: 'seg' }, m.hasHtml && tab('html', 'HTML'), tab('text', tr('Текст')), tab('raw', tr('Исходник'))),
      el('span', { className: 'gap' }), btn(tr('Удалить'), 'm:del', () => { mailSel = null; act('DELETE', 'mail/' + m.id); }, 'sm danger')),
    m.parts.length ? el('div', { className: 'row' }, m.parts.map((p, i) => el('a', { className: 'btn sm', href: src + 'part/' + i, download: p.name, target: '_blank' }, p.name, el('small', {}, ' · ' + mailSize(p.size))))) : null,
    mailView === 'text' ? el('pre', { className: 'mbody mono' }, m.text || tr('В письме нет текстовой части.'))
      : el('iframe', { // песочница — в заголовке ответа (CSP sandbox): с атрибутом запрос уходит с Origin: null, и API его отклоняет
        className: 'mbody' + (mailView === 'html' ? ' paper' : ''), src: src + (mailView === 'html' ? 'html' : 'raw'), title: m.subject }));
}

function pageMail() {
  const m = state.mail, sig = [m.total, m.unread, m.last].join();
  document.querySelector('nav a[href="#mail"]').dataset.n = m.unread || '';
  if (page !== 'mail') return;
  if (sig !== mailSig) { mailSig = sig; loadMail(); }
  const key = JSON.stringify([m, mailList, mailSel, mailOpen, mailView]);
  if (key === mailDrawn) return; // письмо в iframe не перезагружаем без причины
  mailDrawn = key;
  const list = mailList || [];
  const filter = e => { const q = e.target.value.toLowerCase(); for (const b of $('pageMail').querySelectorAll('.mitem')) b.hidden = !b.textContent.toLowerCase().includes(q); };
  put($('pageMail'),
    el('h2', {}, tr('Почта'), el('span', { className: 'row' },
      btn(tr('Подключение'), 'm:setup', () => pickMail(null), 'sm'),
      btn(tr('Тестовое письмо'), 'm:test', () => act('POST', 'mail/test'), 'sm'),
      list.length ? btn(tr('Очистить'), 'm:clear', async () => { if (await ask(tr('Удалить все письма?'), tr('Писем: {0}. Вернуть их будет нельзя.', list.length), tr('Удалить'))) { mailSel = null; act('DELETE', 'mail/all'); } }, 'sm danger') : null)),
    m.error && el('span', { className: 'note bad' }, m.error),
    !m.on && el('span', { className: 'note' }, tr('Приём писем выключен.')),
    el('div', { className: 'mail' },
      el('div', { className: 'mlist' },
        list.length ? el('input', { type: 'search', placeholder: tr('Поиск по письмам'), ariaLabel: tr('Поиск по письмам'), oninput: filter, key: 'm:q' }) : null,
        list.length ? list.map(it => el('button', { className: 'mitem' + (it.seen ? '' : ' new') + (it.id === mailSel ? ' on' : ''), key: 'm:' + it.id, onclick: () => pickMail(it.id) },
          el('span', { className: 'mtop' }, el('b', {}, mailName(it.from)), el('time', {}, mailWhen(it.date))),
          el('span', { className: 'msub' }, it.subject, it.atts ? ' · ' + tr('вложений: {0}', it.atts) : ''),
          el('span', { className: 'msnip' }, tr('Кому') + ': ' + mailName(it.to) + (it.snippet ? ' — ' + it.snippet : ''))))
          : el('p', { className: 'empty' }, tr('Писем пока нет. Подключите сайт по примерам справа или отправьте тестовое письмо.'))),
      mailSel && mailOpen ? mailRead(mailOpen) : mailSel ? el('div', { className: 'mread' }) : mailSetup(m)));
}
