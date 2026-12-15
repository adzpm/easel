// Turns browser key events into keystrokes as Bubble Tea writes them
// ("q", "Q", "ctrl+c", "shift+tab", "space"), for Play mode and for
// recording key bindings. The core checks every keystroke again.

const NAMED: Record<string, string> = {
  Enter: 'enter',
  Tab: 'tab',
  Backspace: 'backspace',
  Escape: 'esc',
  ' ': 'space',
  ArrowUp: 'up',
  ArrowDown: 'down',
  ArrowLeft: 'left',
  ArrowRight: 'right',
  Home: 'home',
  End: 'end',
  PageUp: 'pgup',
  PageDown: 'pgdown',
  Insert: 'insert',
  Delete: 'delete',
};
for (let i = 1; i <= 12; i++) NAMED['F' + i] = 'f' + i;

const MODIFIERS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'CapsLock', 'Fn', 'Dead', 'Unidentified', 'Process']);

type KeyEventLike = Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey'> & {
  getModifierState?: (key: string) => boolean;
};

/** The character a key's physical position gives on a US layout, if any. */
function plainOf(code: string): string | null {
  const letter = /^Key([A-Z])$/.exec(code);
  if (letter) return letter[1].toLowerCase();
  const digit = /^Digit(\d)$/.exec(code);
  return digit ? digit[1] : null;
}

/**
 * The keystroke of a key event, or null for keys a terminal does not send
 * (⌘, lone modifiers). A character typed with AltGr, or with Option when
 * the layout puts an ordinary character there (@ is Option+L on a German
 * Mac), is the character, as a terminal sends it.
 */
export function keystroke(e: KeyEventLike): string | null {
  if (e.metaKey || MODIFIERS.has(e.key)) return null;
  const single = [...e.key].length === 1;
  if (single && !NAMED[e.key]) {
    if (e.getModifierState?.('AltGraph')) return e.key;
    if (e.altKey && !e.ctrlKey && /^[\x21-\x7e]$/.test(e.key) && e.key.toLowerCase() !== plainOf(e.code)) return e.key;
  }
  let base = NAMED[e.key];
  const named = base !== undefined;
  if (!named) {
    if ([...e.key].length !== 1) return null;
    base = e.key;
    if (e.ctrlKey || e.altKey) {
      // With a modifier the layout's own letter, written in lower case (on
      // a Mac, option changes e.key: alt+x gives ≈).
      const letter = /^Key([A-Z])$/.exec(e.code);
      const digit = /^Digit(\d)$/.exec(e.code);
      if (letter) base = letter[1].toLowerCase();
      else if (digit) base = digit[1];
      else base = base.toLowerCase();
    }
  }
  const mods: string[] = [];
  if (e.ctrlKey) mods.push('ctrl');
  if (e.altKey) mods.push('alt');
  if (e.shiftKey && named && base !== 'space') mods.push('shift');
  return [...mods, base].join('+');
}

/** How a keystroke reads in the editor. */
export function keyLabel(k: string): string {
  return k.replace(/\bctrl\+/g, '⌃').replace(/\balt\+/g, '⌥').replace(/\bshift\+/g, '⇧');
}
