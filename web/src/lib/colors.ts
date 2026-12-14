// Terminal colors for the canvas: the 256-color palette and the default
// foreground and background. The first 16 are a calm dark theme; 16-255
// are the standard xterm cube and grays.

export const TERMINAL_BG = '#0e0f12';
export const TERMINAL_FG = '#d4d7dd';

const base16 = [
  '#1c1e24', '#e5737d', '#9cc98a', '#e6c27a', '#6fa6e8', '#c48be0', '#5fbdc4', '#c9cdd4',
  '#5d6370', '#f08891', '#b4e09f', '#f2d496', '#8fbcf7', '#d7a6f0', '#82d5dc', '#f4f5f7',
];

export const PALETTE: string[] = (() => {
  const out = [...base16];
  const levels = [0, 95, 135, 175, 215, 255];
  const hex = (n: number) => n.toString(16).padStart(2, '0');
  for (let r = 0; r < 6; r++)
    for (let g = 0; g < 6; g++) for (let b = 0; b < 6; b++) out.push('#' + hex(levels[r]) + hex(levels[g]) + hex(levels[b]));
  for (let i = 0; i < 24; i++) out.push('#' + hex(8 + i * 10).repeat(3));
  return out;
})();

const TRUE_COLOR = 0x1000000;

/** CSS color of a grid color value, or null for the terminal default. */
export function cssColor(c: number): string | null {
  if (c < 0) return null;
  if (c & TRUE_COLOR) return '#' + (c & 0xffffff).toString(16).padStart(6, '0');
  return PALETTE[c] ?? null;
}

/** CSS color of a document color value ("#hex" or "0".."255"). */
export function docColor(v: string): string | null {
  if (!v) return null;
  if (v.startsWith('#')) {
    if (v.length === 4) return '#' + [...v.slice(1)].map((c) => c + c).join('');
    return v;
  }
  const n = Number(v);
  return Number.isInteger(n) && n >= 0 && n <= 255 ? PALETTE[n] : null;
}

export const COLOR_PATTERN = /^(#[0-9a-fA-F]{6}|#[0-9a-fA-F]{3}|[0-9]{1,3})$/;

export function validColor(v: string): boolean {
  if (v === '') return true;
  if (!COLOR_PATTERN.test(v)) return false;
  return v.startsWith('#') || Number(v) <= 255;
}
