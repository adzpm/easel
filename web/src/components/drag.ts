// pressToDrag: a press that turns into a drag once the pointer moves a few
// pixels, or a click when it does not.

import type { DragItem, Editor } from '../lib/editor.svelte';

export interface PressToDrag {
  editor: Editor;
  item: DragItem;
  label: string;
  onClick?: () => void;
}

export function pressToDrag(node: HTMLElement, params: PressToDrag) {
  let p = params;
  const down = (e: PointerEvent) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const x0 = e.clientX;
    const y0 = e.clientY;
    let dragging = false;
    const move = (m: PointerEvent) => {
      if (!dragging && Math.hypot(m.clientX - x0, m.clientY - y0) > 4) {
        dragging = true;
        p.editor.startDrag(p.item, p.label, m.clientX, m.clientY);
      }
    };
    const up = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', up);
      if (!dragging) p.onClick?.();
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
  };
  node.addEventListener('pointerdown', down);
  return {
    update(next: PressToDrag) {
      p = next;
    },
    destroy() {
      node.removeEventListener('pointerdown', down);
    },
  };
}
