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

/** The keystroke of a key event, or null for keys a terminal does not send (⌘, lone modifiers). */
export function keystroke(e: Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey'>): string | null {
  if (e.metaKey || MODIFIERS.has(e.key)) return null;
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
