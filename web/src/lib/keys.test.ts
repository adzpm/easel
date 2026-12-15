import { describe, expect, it } from 'vitest';
import { keystroke } from './keys';

const ev = (key: string, code = '', mods: Partial<{ ctrlKey: boolean; altKey: boolean; shiftKey: boolean; metaKey: boolean }> = {}) => ({
  key,
  code,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  metaKey: false,
  ...mods,
});

describe('keystroke', () => {
  it('writes keys as Bubble Tea does', () => {
    expect(keystroke(ev('q', 'KeyQ'))).toBe('q');
    expect(keystroke(ev('Q', 'KeyQ', { shiftKey: true }))).toBe('Q');
    expect(keystroke(ev('c', 'KeyC', { ctrlKey: true }))).toBe('ctrl+c');
    expect(keystroke(ev('≈', 'KeyX', { altKey: true }))).toBe('alt+x');
    expect(keystroke(ev('Tab', 'Tab', { shiftKey: true }))).toBe('shift+tab');
    expect(keystroke(ev(' ', 'Space'))).toBe('space');
    expect(keystroke(ev(' ', 'Space', { shiftKey: true }))).toBe('space');
    expect(keystroke(ev('Escape', 'Escape'))).toBe('esc');
    expect(keystroke(ev('F5', 'F5'))).toBe('f5');
    expect(keystroke(ev('?', 'Slash', { shiftKey: true }))).toBe('?');
    expect(keystroke(ev('é', 'KeyE'))).toBe('é');
  });
  it('types characters made with AltGr or Option', () => {
    const altGr = { ...ev('@', 'KeyQ', { ctrlKey: true, altKey: true }), getModifierState: (k: string) => k === 'AltGraph' };
    expect(keystroke(altGr)).toBe('@');
    const euro = { ...ev('€', 'KeyE', { ctrlKey: true, altKey: true }), getModifierState: (k: string) => k === 'AltGraph' };
    expect(keystroke(euro)).toBe('€');
    // German Mac: Option+L is @, Option+5 is [.
    expect(keystroke(ev('@', 'KeyL', { altKey: true }))).toBe('@');
    expect(keystroke(ev('[', 'Digit5', { altKey: true }))).toBe('[');
    // US Mac: Option+X is ≈, which is alt+x; ctrl+alt+q without AltGr stays a chord.
    expect(keystroke(ev('≈', 'KeyX', { altKey: true }))).toBe('alt+x');
    expect(keystroke(ev('q', 'KeyQ', { ctrlKey: true, altKey: true }))).toBe('ctrl+alt+q');
    expect(keystroke(ev('x', 'KeyX', { altKey: true }))).toBe('alt+x');
  });
  it('leaves out what a terminal does not send', () => {
    expect(keystroke(ev('Shift', 'ShiftLeft', { shiftKey: true }))).toBeNull();
    expect(keystroke(ev('s', 'KeyS', { metaKey: true }))).toBeNull();
    expect(keystroke(ev('Dead', 'Quote'))).toBeNull();
  });
});
