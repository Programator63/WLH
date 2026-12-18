#!/usr/bin/env python3
"""Переводит логотипы SVG в точечные значки для ui/js/logos.js.

  tools/dotlogos.py папка-с-svg > ui/js/logos.js

Нужен rsvg-convert. Логотипы — из набора Simple Icons (<имя>.svg); у MySQL и Composer там слишком мелкий рисунок,
поэтому они из Devicon (<имя>-original.svg, сохранённые как <имя>-dev.svg). Каждый растрируется,
обрезается по краям и делится на клетки; цифра 0–9 в клетке — насколько она закрашена, от неё зависит размер точки.
"""
import struct, subprocess, sys, zlib

ROWS, CELL = 18, 10  # точек по высоте; пикселей растра на клетку
ICONS = {  # вид среды в WLH → (файл Simple Icons, цвет)
    'php': ('php', '#8892BF'), 'node': ('nodedotjs', '#7CC24A'), 'postgres': ('postgresql', '#5B9BD5'),
    'mysql': ('mysql-dev', '#F29111'), 'redis': ('redis', '#FF4438'), 'mongo': ('mongodb', '#4FAA41'), 'composer': ('composer-dev', '#C9A26B'),
}


def alpha(path, height):
    """Альфа-канал SVG, растрированного в высоту height: список строк."""
    png = subprocess.run(['rsvg-convert', '-h', str(height), path], check=True, capture_output=True).stdout
    pos, data = 8, b''
    while pos < len(png):
        n, kind = struct.unpack('>I4s', png[pos:pos + 8])
        if kind == b'IHDR':
            w, h, depth, color = struct.unpack('>IIBB', png[pos + 8:pos + 18])
            assert (depth, color) == (8, 6), 'ожидался RGBA по 8 бит'
        if kind == b'IDAT':
            data += png[pos + 8:pos + 8 + n]
        pos += 12 + n
    raw, stride, prev, out = zlib.decompress(data), w * 4, bytearray(w * 4), []
    for y in range(h):
        f, line = raw[y * (stride + 1)], bytearray(raw[y * (stride + 1) + 1:(y + 1) * (stride + 1)])
        for i in range(stride):  # фильтры строк PNG
            a, b, c = (line[i - 4] if i >= 4 else 0), prev[i], (prev[i - 4] if i >= 4 else 0)
            if f == 1: line[i] = (line[i] + a) & 255
            elif f == 2: line[i] = (line[i] + b) & 255
            elif f == 3: line[i] = (line[i] + (a + b) // 2) & 255
            elif f == 4:
                p = a + b - c
                pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
                line[i] = (line[i] + (a if pa <= pb and pa <= pc else b if pb <= pc else c)) & 255
        out.append(line[3::4])
        prev = line
    return out


def dots(path):
    big = alpha(path, 480)
    ys = [y for y, r in enumerate(big) if any(v > 40 for v in r)]
    xs = [x for x in range(len(big[0])) if any(r[x] > 40 for r in big)]
    box_h, box_w = ys[-1] - ys[0] + 1, xs[-1] - xs[0] + 1
    rows = ROWS if box_h >= box_w * .6 else max(8, round(ROWS * box_h / box_w * 1.5))  # широкие логотипы ниже, чтобы не раздувать строку
    cell = box_h / rows
    cols, grid = max(1, round(box_w / cell)), []
    for r in range(rows):
        line = ''
        for c in range(cols):
            y0, y1 = ys[0] + int(r * cell), ys[0] + max(int((r + 1) * cell), int(r * cell) + 1)
            x0, x1 = xs[0] + int(c * box_w / cols), xs[0] + max(int((c + 1) * box_w / cols), int(c * box_w / cols) + 1)
            px = [v for row in big[y0:y1] for v in row[x0:x1]]
            line += str(min(9, round((sum(px) / len(px) / 255) ** .6 * 9)))  # степень вытягивает тонкие линии контурных логотипов
        grid.append(line)
    return grid


print('// Логотипы сред, набранные из точек: [цвет, строки]; цифра — насколько закрашена клетка. Собирается tools/dotlogos.py из Simple Icons.')
print('const LOGO = {')
for kind, (name, color) in ICONS.items():
    print(f"  {kind}: ['{color}', {dots(sys.argv[1] + '/' + name + '.svg')}],")
print('};')
