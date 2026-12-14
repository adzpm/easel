// Draws box-drawing and block characters as shapes, so borders join
// seamlessly at any cell size, the way terminal emulators do. Everything
// else is drawn with the bundled font.

// Arms of each line character: up, right, down, left. 0 none, 1 light,
// 2 heavy, 3 double.
const ARMS: Record<number, string> = {
  0x2500: '0101', 0x2501: '0202', 0x2502: '1010', 0x2503: '2020',
  0x250c: '0110', 0x250d: '0210', 0x250e: '0120', 0x250f: '0220',
  0x2510: '0011', 0x2511: '0012', 0x2512: '0021', 0x2513: '0022',
  0x2514: '1100', 0x2515: '1200', 0x2516: '2100', 0x2517: '2200',
  0x2518: '1001', 0x2519: '1002', 0x251a: '2001', 0x251b: '2002',
  0x251c: '1110', 0x251d: '1210', 0x251e: '2110', 0x251f: '1120',
  0x2520: '2120', 0x2521: '2210', 0x2522: '1220', 0x2523: '2220',
  0x2524: '1011', 0x2525: '1012', 0x2526: '2011', 0x2527: '1021',
  0x2528: '2021', 0x2529: '2012', 0x252a: '1022', 0x252b: '2022',
  0x252c: '0111', 0x252d: '0112', 0x252e: '0211', 0x252f: '0212',
  0x2530: '0121', 0x2531: '0122', 0x2532: '0221', 0x2533: '0222',
  0x2534: '1101', 0x2535: '1102', 0x2536: '1201', 0x2537: '1202',
  0x2538: '2101', 0x2539: '2102', 0x253a: '2201', 0x253b: '2202',
  0x253c: '1111', 0x253d: '1112', 0x253e: '1211', 0x253f: '1212',
  0x2540: '2111', 0x2541: '1121', 0x2542: '2121', 0x2543: '2112',
  0x2544: '2211', 0x2545: '1122', 0x2546: '1221', 0x2547: '2212',
  0x2548: '1222', 0x2549: '2122', 0x254a: '2221', 0x254b: '2222',
  0x2550: '0303', 0x2551: '3030', 0x2552: '0310', 0x2553: '0130',
  0x2554: '0330', 0x2555: '0013', 0x2556: '0031', 0x2557: '0033',
  0x2558: '1300', 0x2559: '3100', 0x255a: '3300', 0x255b: '1003',
  0x255c: '3001', 0x255d: '3003', 0x255e: '1310', 0x255f: '3130',
  0x2560: '3330', 0x2561: '1013', 0x2562: '3031', 0x2563: '3033',
  0x2564: '0313', 0x2565: '0131', 0x2566: '0333', 0x2567: '1303',
  0x2568: '3101', 0x2569: '3303', 0x256a: '1313', 0x256b: '3131',
  0x256c: '3333',
  0x2574: '0001', 0x2575: '1000', 0x2576: '0100', 0x2577: '0010',
  0x2578: '0002', 0x2579: '2000', 0x257a: '0200', 0x257b: '0020',
  0x257c: '0201', 0x257d: '1020', 0x257e: '0102', 0x257f: '2010',
};

// Dashed lines: [horizontal?, dashes, heavy?]
const DASHES: Record<number, [boolean, number, boolean]> = {
  0x2504: [true, 3, false], 0x2505: [true, 3, true], 0x2506: [false, 3, false], 0x2507: [false, 3, true],
  0x2508: [true, 4, false], 0x2509: [true, 4, true], 0x250a: [false, 4, false], 0x250b: [false, 4, true],
  0x254c: [true, 2, false], 0x254d: [true, 2, true], 0x254e: [false, 2, false], 0x254f: [false, 2, true],
};

// Rounded corners: the arms they join.
const ARCS: Record<number, [number, number]> = {
  0x256d: [1, 2], // ╭ right, down
  0x256e: [3, 2], // ╮ left, down
  0x256f: [3, 0], // ╯ left, up
  0x2570: [1, 0], // ╰ right, up
};

/** Whether drawBoxChar draws this character. */
export function isBoxChar(ch: string): boolean {
  const c = ch.codePointAt(0)!;
  return ch.length === 1 && ((c >= 0x2500 && c <= 0x257f && !(c >= 0x2571 && c <= 0x2573)) || (c >= 0x2580 && c <= 0x259f));
}

/**
 * Draws a box or block character in the cell (x, y, w, h), in device
 * pixels. lw is the light line width.
 */
export function drawBoxChar(ctx: CanvasRenderingContext2D, ch: string, x: number, y: number, w: number, h: number, lw: number): boolean {
  const c = ch.codePointAt(0)!;
  if (c >= 0x2580 && c <= 0x259f) {
    drawBlock(ctx, c, x, y, w, h);
    return true;
  }
  const cx = Math.round(x + w / 2);
  const cy = Math.round(y + h / 2);
  const width = (weight: number) => (weight === 2 ? lw * 2 : lw);
  // Fill a line as a rectangle centered on its axis, snapped to pixels.
  const hline = (x0: number, x1: number, yy: number, t: number) => ctx.fillRect(Math.min(x0, x1), Math.round(yy - t / 2), Math.abs(x1 - x0), t);
  const vline = (y0: number, y1: number, xx: number, t: number) => ctx.fillRect(Math.round(xx - t / 2), Math.min(y0, y1), t, Math.abs(y1 - y0));

  const arc = ARCS[c];
  if (arc) {
    const [hd, vd] = arc;
    const r = Math.min(w, h) / 2;
    // Stroke on the same pixel centers as the straight lines.
    const o = (lw % 2) / 2;
    const ax = cx + o;
    const ay = cy + o;
    const ex = hd === 1 ? x + w : x;
    const ey = vd === 2 ? y + h : y;
    const sx = hd === 1 ? 1 : -1;
    const sy = vd === 2 ? 1 : -1;
    ctx.save();
    ctx.lineWidth = lw;
    ctx.strokeStyle = ctx.fillStyle;
    ctx.lineCap = 'butt';
    ctx.beginPath();
    ctx.moveTo(ex, ay);
    ctx.lineTo(ax + sx * r, ay);
    ctx.arcTo(ax, ay, ax, ay + sy * r, r);
    ctx.lineTo(ax, ey);
    ctx.stroke();
    ctx.restore();
    return true;
  }

  const dash = DASHES[c];
  if (dash) {
    const [horizontal, n, heavy] = dash;
    const t = heavy ? lw * 2 : lw;
    const len = horizontal ? w : h;
    const seg = len / n;
    for (let i = 0; i < n; i++) {
      const a = i * seg + seg * 0.15;
      const b = (i + 1) * seg - seg * 0.15;
      if (horizontal) hline(x + a, x + b, cy, t);
      else vline(y + a, y + b, cx, t);
    }
    return true;
  }

  const arms = ARMS[c];
  if (!arms) return false;
  const [u, r, d, l] = [...arms].map(Number);
  const g = Math.max(1, Math.round(lw * 1.2)); // half the gap of a double line
  // Single and heavy arms run from the center to the edge, overlapping the
  // perpendicular line so corners close.
  const tH = Math.max(width(u === 3 ? 1 : u), width(d === 3 ? 1 : d));
  const tV = Math.max(width(l === 3 ? 1 : l), width(r === 3 ? 1 : r));
  if (u && u !== 3) vline(y, cy + (l || r ? tV / 2 : 0), cx, width(u));
  if (d && d !== 3) vline(cy - (l || r ? tV / 2 : 0), y + h, cx, width(d));
  if (l && l !== 3) hline(x, cx + (u || d ? tH / 2 : 0), cy, width(l));
  if (r && r !== 3) hline(cx - (u || d ? tH / 2 : 0), x + w, cy, width(r));
  // Double arms are two lines; each stops at the inside of a perpendicular
  // arm on its side, runs through when the opposite arm continues it, and
  // closes the outer corner otherwise.
  const end = (side: boolean, straight: boolean, sign: number) => (side ? sign * g : straight ? 0 : -sign * g);
  if (l === 3 || r === 3) {
    for (const [off, side] of [[-g, u], [g, d]] as const) {
      if (r === 3) hline(cx + end(!!side, !!l, 1) - (side ? 0 : lw / 2), x + w, cy + off, lw);
      if (l === 3) hline(x, cx - end(!!side, !!r, 1) + (side ? 0 : lw / 2), cy + off, lw);
    }
  }
  if (u === 3 || d === 3) {
    for (const [off, side] of [[-g, l], [g, r]] as const) {
      if (d === 3) vline(cy + end(!!side, !!u, 1) - (side ? 0 : lw / 2), y + h, cx + off, lw);
      if (u === 3) vline(y, cy - end(!!side, !!d, 1) + (side ? 0 : lw / 2), cx + off, lw);
    }
  }
  return true;
}

function drawBlock(ctx: CanvasRenderingContext2D, c: number, x: number, y: number, w: number, h: number) {
  const rect = (fx: number, fy: number, fw: number, fh: number) => {
    const x0 = Math.round(x + fx * w);
    const y0 = Math.round(y + fy * h);
    const x1 = Math.round(x + (fx + fw) * w);
    const y1 = Math.round(y + (fy + fh) * h);
    ctx.fillRect(x0, y0, x1 - x0, y1 - y0);
  };
  if (c === 0x2580) return rect(0, 0, 1, 0.5);
  if (c >= 0x2581 && c <= 0x2588) {
    const f = (c - 0x2580) / 8;
    return rect(0, 1 - f, 1, f);
  }
  if (c >= 0x2589 && c <= 0x258f) {
    const f = (0x2590 - c) / 8;
    return rect(0, 0, f, 1);
  }
  if (c === 0x2590) return rect(0.5, 0, 0.5, 1);
  if (c >= 0x2591 && c <= 0x2593) {
    ctx.save();
    ctx.globalAlpha *= (c - 0x2590) * 0.25;
    rect(0, 0, 1, 1);
    ctx.restore();
    return;
  }
  if (c === 0x2594) return rect(0, 0, 1, 1 / 8);
  if (c === 0x2595) return rect(7 / 8, 0, 1 / 8, 1);
  // Quadrants: bits for upper left, upper right, lower left, lower right.
  const quads: Record<number, number> = {
    0x2596: 0b0010, 0x2597: 0b0001, 0x2598: 0b1000, 0x2599: 0b1011, 0x259a: 0b1001,
    0x259b: 0b1110, 0x259c: 0b1101, 0x259d: 0b0100, 0x259e: 0b0110, 0x259f: 0b0111,
  };
  const q = quads[c] ?? 0;
  if (q & 0b1000) rect(0, 0, 0.5, 0.5);
  if (q & 0b0100) rect(0.5, 0, 0.5, 0.5);
  if (q & 0b0010) rect(0, 0.5, 0.5, 0.5);
  if (q & 0b0001) rect(0.5, 0.5, 0.5, 0.5);
}
