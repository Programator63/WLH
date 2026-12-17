// Плата на главной: процессор WLH, модули проектов, детали сайтов и баз, камера.
const HOME = { rx: 58, rz: 45, zoom: 0.92 };
const cam = { ...HOME }, tgt = { ...HOME }; // cam плавно догоняет tgt
const bMap = new Map(), pinMap = new Map(), zones = new Map();
const still = matchMedia('(prefers-reduced-motion: reduce)');
let worldKey = '';
// класс меняется — анимация стартует заново; задержка ставит её в общий такт модуля, чтобы детали мигали разом
const setCls = (e, cls, p) => { if (e.className !== cls) { e.className = cls; e.style.setProperty('--d', -(document.timeline.currentTime % p) + 'ms'); } };
const rng = seed => () => { seed = seed + 0x6D2B79F5 | 0; let t = Math.imul(seed ^ seed >>> 15, 1 | seed); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; };
const hash = t => [...t].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7);
const SHAPES = { // корпуса: [ширина, глубина, высота]
  chip: { q: [84, 84, 18], so: [100, 58, 14], hs: [74, 74, 30] },
  cap: { lo: [62, 62, 40], mid: [62, 62, 54], hi: [62, 62, 68] },
  smd: { w: [64, 32, 14], v: [32, 64, 14], sm: [46, 26, 10] },
};
// Всё, что лежит на плате плашмя (модули, дорожки, свет, ножки, мелочь), рисуется на одном холсте:
// отдельные слои вплотную к плате движок окна резал и терял. art — что рисовать, art.bg — неизменная часть.
const S = 2, MONO = getComputedStyle(document.documentElement).getPropertyValue('--mono') || 'monospace';
const rgba = (h, a) => `rgba(${parseInt(h.slice(1, 3), 16)},${parseInt(h.slice(3, 5), 16)},${parseInt(h.slice(5, 7), 16)},${a})`;
let art = null, artRaf = 0, artLast = 0;
function drawBg() {
  const bg = Object.assign(document.createElement('canvas'), { width: art.w * S, height: art.h * S }), c = bg.getContext('2d');
  c.scale(S, S);
  c.beginPath(); c.roundRect(.5, .5, art.w - 1, art.h - 1, 22); c.fillStyle = '#090909'; c.fill(); c.strokeStyle = '#3C3C3C'; c.stroke();
  c.fillStyle = '#303030';
  for (let x = 15; x < art.w - 8; x += 30) for (let y = 15; y < art.h - 8; y += 30) { c.beginPath(); c.arc(x, y, 1.4, 0, 7); c.fill(); }
  for (const [x, y] of [[20, 20], [art.w - 20, 20], [20, art.h - 20], [art.w - 20, art.h - 20]]) { // крепёжные отверстия
    c.beginPath(); c.arc(x, y, 6.5, 0, 7); c.fillStyle = '#000'; c.fill(); c.lineWidth = 3; c.strokeStyle = '#5A5A5A'; c.stroke();
  }
  c.fillStyle = '#6A6A6A'; c.font = `11px ${MONO}`; c.letterSpacing = '1.5px'; c.fillText('WLH MAINBOARD · REV 1', 38, 25); c.letterSpacing = '0px';
  c.fillStyle = '#8C8C8C';
  for (let x = art.w - 254; x < art.w - 64; x += 12) c.fillRect(x, art.h - 16, 7, 16); // контакты разъёма
  for (const [type, x, y, turn, label] of art.decor) {
    c.save(); c.translate(x, y); if (turn) c.rotate(Math.PI / 2);
    if (type === 'r') { c.fillStyle = '#8C8C8C'; c.fillRect(-6, -3, 12, 6); c.fillStyle = '#1E1E1E'; c.fillRect(-3, -3, 6, 6); }
    else if (type === 'via') { c.beginPath(); c.arc(0, 0, 2.5, 0, 7); c.fillStyle = '#000'; c.fill(); c.lineWidth = 2; c.strokeStyle = '#5A5A5A'; c.stroke(); }
    else { c.fillStyle = '#505050'; c.font = `7px ${MONO}`; c.fillText(label, 0, 0); }
    c.restore();
  }
  c.fillStyle = '#9A9A9A';
  for (const [cx, cy, w, d, all] of art.legs) { // ножки чипов: по длинным сторонам, у квадратных — по всем четырём
    for (let x = cx - w / 2 + 6; x < cx + w / 2 - 8; x += 11) { c.fillRect(x, cy - d / 2 - 9, 5, 9); c.fillRect(x, cy + d / 2, 5, 9); }
    if (all) for (let y = cy - d / 2 + 6; y < cy + d / 2 - 8; y += 11) { c.fillRect(cx - w / 2 - 9, y, 9, 5); c.fillRect(cx + w / 2, y, 9, 5); }
  }
  art.bg = bg;
}
const animating = () => !still.matches && page === 'overview' && [...zones.values()].some(z => z.live);
function paint(now = performance.now()) {
  if (!art) return;
  const c = art.cv.getContext('2d'), move = animating();
  c.setTransform(1, 0, 0, 1, 0, 0); c.clearRect(0, 0, art.cv.width, art.cv.height); c.drawImage(art.bg, 0, 0); c.setTransform(S, 0, 0, S, 0, 0);
  const glow = (x, y, w, d, color, a, k) => { // свет под деталью
    c.save(); c.translate(x, y); c.scale((w / 2 + 26) * k, (d / 2 + 26) * k);
    const g = c.createRadialGradient(0, 0, 0, 0, 0, 1); g.addColorStop(0, rgba(color, a)); g.addColorStop(1, rgba(color, 0));
    c.fillStyle = g; c.beginPath(); c.arc(0, 0, 1, 0, 7); c.fill(); c.restore();
  };
  glow(art.cpu[0], art.cpu[1], 110, 110, '#ffffff', .2, 1);
  for (const z of zones.values()) {
    const phase = move && z.live ? now % z.period / z.period : .4, t = 1 - (1 - phase) ** 2; // t: вспышка в начале такта и затухание
    c.beginPath(); c.roundRect(z.x + .75, z.y + .75, z.w - 1.5, z.h - 1.5, 14);
    c.fillStyle = rgba(z.color, .08); c.fill(); c.lineWidth = 1.5; c.strokeStyle = z.color; c.stroke();
    c.fillStyle = z.color; c.font = `600 11px ${MONO}`; c.fillText(z.label, z.x + 12, z.y + z.h - 9);
    for (const p of z.parts) {
      if (p.status === 'crashed') glow(p.x, p.y, p.w, p.d, '#e8202a', .5, 1); // упавшая горит красным ровно и не бьётся
      else if (p.status !== 'stopped') glow(p.x, p.y, p.w, p.d, z.color, .55 * (1 - .7 * t), 1.12 - .27 * t);
    }
    c.lineWidth = 3;
    for (const [x1, y1, x2, y2, id] of z.segs) { // шина и дорожка к процессору живут, пока работает хоть что-то; отвод — пока работает его деталь
      const on = id ? z.parts.find(p => p.id === id).status === 'running' : z.live;
      c.beginPath(); c.moveTo(x1, y1); c.lineTo(x2, y2);
      c.globalAlpha = on ? 1 : .28; c.lineCap = 'square'; c.strokeStyle = z.color; c.stroke(); c.globalAlpha = 1;
      if (on && move) { c.lineCap = 'butt'; c.setLineDash([11, 33]); c.lineDashOffset = -phase * 44; c.strokeStyle = '#FFF'; c.stroke(); c.setLineDash([]); }
    }
  }
}
function artLoop(now) { // около 30 кадров в секунду и только пока что-то работает и открыта главная
  artRaf = 0;
  if (now - artLast > 30) { artLast = now; paint(now); }
  if (animating()) artRaf = requestAnimationFrame(artLoop);
}
const artKick = () => { paint(); if (animating()) artRaf ||= requestAnimationFrame(artLoop); };

function buildWorld() {
  const key = JSON.stringify(projects.map(p => [p.name, p.sites.map(s => [s.id, s.domain, s.name, s.port, s.kind])]));
  if (key !== worldKey) { // состав изменился — строим заново; иначе меняем только классы, чтобы цвета перетекали плавно
    worldKey = key;
    const B = 92, GAP = 44, PAD = 40, ROAD = 90, EDGE = 80, per = Math.ceil(Math.sqrt(projects.length)) || 1;
    let x = 0, y = 0, rowD = 0, W = 0, D = 0, n = 0;
    const plots = projects.map((p, i) => {
      const cols = Math.ceil(Math.sqrt(p.sites.length)) || 1, rows = Math.ceil(p.sites.length / cols) || 1;
      const w = PAD * 2 + cols * B + (cols - 1) * GAP, d = PAD * 2 + rows * B + (rows - 1) * GAP;
      if (i && i % per === 0) { x = 0; y += rowD + ROAD; rowD = 0; }
      const plot = { p, cols, rows, w, d, x, y };
      x += w + ROAD; rowD = Math.max(rowD, d); W = Math.max(W, x - ROAD); D = Math.max(D, y + d);
      return plot;
    });
    // слева — процессор WLH; модули сдвинуты вправо, между ними и процессором — дорожки, своя полоса у каждого модуля
    const K = plots.length, OFF = 164 + K * 8, px = v => v + 'px';
    for (const pl of plots) { // модули стоят не по линейке: у каждого свой сдвиг
      const j = rng(hash(pl.p.name));
      pl.rowY = pl.y; pl.x += OFF + Math.round(j() * 24); pl.y += Math.round(j() * 34);
    }
    W = K ? W + OFF + 24 : 300; D = Math.max(D + 34, 190);
    const cpuX = EDGE + 55, cpuY = EDGE + D / 2; // центр процессора в координатах платы
    const cv = el('canvas', { className: 'board', width: (W + EDGE * 2) * S, height: (D + EDGE * 2) * S, style: { left: px(-W / 2 - EDGE), top: px(-D / 2 - EDGE), width: px(W + EDGE * 2), height: px(D + EDGE * 2) } });
    art = { cv, w: W + EDGE * 2, h: D + EDGE * 2, cpu: [cpuX, cpuY], legs: [[cpuX, cpuY, 110, 110, true]], decor: [] };
    // мелочь на плате разбросана случайно, но одинаково при каждом запуске
    const rnd = rng(hash(projects.map(p => p.name).join())), labels = ['R', 'C', 'Q', 'L', 'TP'];
    const free = (x, y) => x > EDGE + OFF - 10 && !plots.some(pl => x > EDGE + pl.x - 16 && x < EDGE + pl.x + pl.w + 16 && y > EDGE + pl.rowY - 60 && y < EDGE + pl.y + pl.d + 16);
    for (let i = 0; i < W * D / 6000; i++) {
      const x = Math.round(EDGE / 2 + rnd() * (W + EDGE)), y = Math.round(EDGE / 2 + rnd() * (D + EDGE)), t = rnd(), turn = rnd() < .5;
      if (free(x, y)) art.decor.push([t < .45 ? 'r' : t < .8 ? 'via' : 'tp', x, y, turn, labels[i % 5] + (1 + i % 97)]);
    }
    const nodes = [cv, el('div', { className: 'b chip q running cpu', style: { left: px(-W / 2), top: '-55px', width: '110px', height: '110px', '--h': '24px', '--i': 0, '--c': 'var(--red)', '--p': '2000ms', '--d': '0ms' } },
      el('i', { className: 't' }, 'WLH'), ['f', 'k', 'l', 'r'].map(c => el('i', { className: 's ' + c })))];
    bMap.clear(); pinMap.clear(); zones.clear();
    plots.forEach((pl, k) => {
      const seen = {}, shift = hash(pl.p.name), ox = EDGE + pl.x, oy = EDGE + pl.y, tx = ox + PAD / 2; // tx — ствол шины
      const busY = r => oy + PAD + r * (B + GAP) - GAP / 2, lastX = r => ox + PAD + (Math.min(pl.cols, pl.p.sites.length - r * pl.cols) - 1) * (B + GAP) + B / 2;
      // дорожка к процессору: вверх из модуля, по каналу над рядом влево, по своей полосе к своему выводу процессора
      const cy = EDGE + pl.rowY - 20 - (k % per) * 8, lane = EDGE + 134 + k * 8, pinY = cpuY + (k - (K - 1) / 2) * Math.min(10, 90 / K);
      const segs = [[tx, oy, tx, cy], [lane, cy, tx, cy], [lane, cy, lane, pinY], [cpuX + 55, pinY, lane, pinY]];
      if (pl.p.sites.length) { // шина: ствол слева и линия над каждым рядом
        segs.push([tx, oy, tx, busY(pl.rows - 1)]);
        for (let r = 0; r < pl.rows; r++) segs.push([tx, busY(r), lastX(r) + 8, busY(r)]);
      }
      const zone = { x: ox, y: oy, w: pl.w, h: pl.d, label: `M${k + 1} · ${pl.p.name}`.toUpperCase(), segs, period: [1800, 2400, 1400, 2100][k % 4], parts: [] };
      pl.p.sites.forEach((s, i) => {
        const name = s.domain || s.name, type = s.kind ? 'cap' : s.domain ? 'chip' : 'smd', kinds = Object.keys(SHAPES[type]);
        // соседние детали одного типа получают разные корпуса
        const v = kinds[(shift + (seen[type] = (seen[type] ?? -1) + 1)) % kinds.length], [w, d, h] = SHAPES[type][v];
        const r = Math.floor(i / pl.cols), jit = rng(hash(s.id)); // детали тоже чуть сдвинуты с сетки
        const lx = ox + PAD + (i % pl.cols) * (B + GAP) + B / 2 + Math.round(jit() * 16 - 8), ly = oy + PAD + r * (B + GAP) + B / 2 + Math.round(jit() * 12 - 6);
        segs.push([lx, busY(r), lx, ly, s.id]); // отвод от шины к детали
        if (type === 'chip' && v !== 'hs') art.legs.push([lx, ly, w, d, v === 'q']);
        const pin = el('button', { key: 'pin:' + s.id, onclick: () => openLogs(s.id) }, el('b', {}, name));
        const b = el('div', { onclick: () => moved || openLogs(s.id), onmouseenter: () => hot(s.id, true), onmouseleave: () => hot(s.id, false),
          style: { left: px(lx - art.w / 2 - w / 2), top: px(ly - art.h / 2 - d / 2), width: px(w), height: px(d), '--h': px(h), '--i': n++, '--p': zone.period + 'ms' } },
          el('i', { className: 't' }, s.kind ? ENG[s.kind][1] : s.port ? ':' + s.port : ''),
          type === 'cap' ? Array.from({ length: h / 2 }, (_, j) => el('i', { className: 'c', style: { '--z': j * 2 + 'px' } }))
            : ['f', 'k', 'l', 'r'].map(c => el('i', { className: 's ' + c })),
          el('i', { className: 'a' }));
        pin.anchor = b.lastChild; pin.site = name;
        pin.onmouseenter = pin.onfocus = () => hot(s.id, true); pin.onmouseleave = pin.onblur = () => hot(s.id, false);
        zone.parts.push({ id: s.id, b, x: lx, y: ly, w, d, base: `b ${type} ${v} ` });
        nodes.push(b); bMap.set(s.id, b); pinMap.set(s.id, pin);
      });
      zones.set(pl.p.name, zone);
    });
    drawBg();
    $('world').replaceChildren(...nodes); $('pins').replaceChildren(...pinMap.values());
  }
  const st = new Map(projects.flatMap(p => p.sites.map(s => [s.id, s.status])));
  for (const [name, z] of zones) {
    z.color = state?.colors[name] || '#8c8c8c';
    for (const c of z.parts) {
      const pin = pinMap.get(c.id);
      c.status = st.get(c.id);
      c.b.style.setProperty('--c', z.color);
      setCls(c.b, c.base + c.status + (c.b.classList.contains('hot') ? ' hot' : ''), z.period);
      pin.classList.add('pin');
      pin.ariaLabel = tr('{0}: {1}. Открыть логи', pin.site, STATUS[c.status][0]);
    }
    z.live = z.parts.some(c => c.status === 'running');
  }
  artKick(); kick(1600);
}
const hot = (id, on) => { bMap.get(id)?.classList.toggle('hot', on); pinMap.get(id)?.classList.toggle('hot', on); };
// камера: каждый кадр cam приближается к tgt, метки следуют за зданиями
let raf = 0, until = 0;
function kick(ms = 800) { until = Math.max(until, performance.now() + ms); raf ||= requestAnimationFrame(frame); }
function frame(now) {
  raf = 0;
  let moving = false;
  for (const k in cam) {
    const goal = k === 'zoom' && page !== 'overview' ? tgt.zoom * .72 : tgt[k], d = goal - cam[k];
    if (still.matches || Math.abs(d) < .002) cam[k] = goal; else { cam[k] += d * .14; moving = true; }
  }
  $('world').style.transform = `scale(${cam.zoom}) rotateX(${cam.rx}deg) rotateZ(${cam.rz}deg)`;
  for (const pin of $('pins').children) { const r = pin.anchor.getBoundingClientRect(); pin.style.left = r.left + 'px'; pin.style.top = r.top + 'px'; }
  if (moving || now < until) raf = requestAnimationFrame(frame);
}
const zoomBy = k => { tgt.zoom = Math.min(2.4, Math.max(.45, tgt.zoom * k)); kick(); };
let drag = null, moved = false;
$('scene').onpointerdown = e => { drag = { x: e.clientX, y: e.clientY }; moved = false; };
$('scene').onpointermove = e => {
  if (!drag) return;
  const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
  if (!moved && Math.hypot(dx, dy) < 4) return;
  if (!moved) $('scene').setPointerCapture(e.pointerId); // захват только при перетаскивании, иначе пропадут клики по зданиям
  moved = true; $('scene').classList.add('drag');
  tgt.rz -= dx * .35; tgt.rx = Math.min(80, Math.max(20, tgt.rx - dy * .3));
  drag = { x: e.clientX, y: e.clientY }; kick();
};
$('scene').onpointerup = $('scene').onpointercancel = () => { drag = null; $('scene').classList.remove('drag'); };
$('scene').onwheel = e => { e.preventDefault(); zoomBy(e.deltaY < 0 ? 1.08 : .93); };
document.querySelector('.view').onclick = e => {
  const v = e.target.dataset.view;
  if (v === 'left') tgt.rz += 30; else if (v === 'right') tgt.rz -= 30;
  else if (v === 'in') zoomBy(1.2); else if (v === 'out') zoomBy(.83);
  else if (v === 'reset') Object.assign(tgt, HOME);
  kick();
};
addEventListener('resize', () => kick());
