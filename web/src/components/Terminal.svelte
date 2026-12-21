<script lang="ts">
  import { onMount } from 'svelte';
  import type { DragItem, DropTarget, Editor } from '../lib/editor.svelte';
  import type { Box, Grid, RenderResult } from '../lib/types';
  import { cssColor, TERMINAL_BG, TERMINAL_FG } from '../lib/colors';
  import { drawBoxChar, isBoxChar } from '../lib/boxdraw';
  import { canHold, findNode, isAncestor, nodeLabel } from '../lib/doc';
  import { keystroke } from '../lib/keys';

  let { editor }: { editor: Editor } = $props();

  let canvas: HTMLCanvasElement | undefined = $state();
  let stage: HTMLElement | undefined = $state();
  let hover = $state<string | null>(null);
  let dpr = $state(typeof window === 'undefined' ? 1 : window.devicePixelRatio || 1);

  const BASE_FONT = 14;
  let viewW = $state(0);
  let viewH = $state(0);
  // At 100% the canvas shrinks to fit the workspace; zoom scales from there.
  const fit = $derived.by(() => {
    const r = 'ok' in editor.result ? editor.result.ok : null;
    if (!r || !viewW || !viewH) return 1;
    const w = r.width * BASE_FONT * 0.6;
    const h = r.height * Math.round(BASE_FONT * 1.32);
    return Math.max(0.35, Math.min(1, (viewW - 96) / w, (viewH - 110) / h));
  });
  const fontSize = $derived(Math.round(BASE_FONT * fit * editor.zoom * 4) / 4);

  // Cell metrics of the bundled font at the current zoom.
  const metrics = $derived.by(() => {
    const c = document.createElement('canvas').getContext('2d')!;
    c.font = `${fontSize}px "JetBrains Mono"`;
    const m = c.measureText('M');
    return {
      w: m.width,
      h: Math.round(fontSize * 1.32),
      ascent: m.fontBoundingBoxAscent,
      descent: m.fontBoundingBoxDescent,
    };
  });

  const result = $derived<RenderResult | null>('ok' in editor.result ? editor.result.ok : null);
  const error = $derived('error' in editor.result ? editor.result.error : null);

  // Boxes with their layer: 0 for the screen, 1.. for overlays.
  const layered = $derived.by(() => {
    let layer = 0;
    return (result?.boxes ?? []).map((b) => {
      if (b.overlay) layer++;
      return { box: b, layer };
    });
  });
  const byId = $derived(new Map((result?.boxes ?? []).map((b) => [b.id, b])));

  function draw(grid: Grid) {
    if (!canvas) return;
    const ctx = canvas.getContext('2d')!;
    const cw = metrics.w * dpr;
    const ch = metrics.h * dpr;
    const X = (i: number) => Math.round(i * cw);
    const Y = (j: number) => Math.round(j * ch);
    canvas.width = X(grid.width);
    canvas.height = Y(grid.height);
    canvas.style.width = canvas.width / dpr + 'px';
    canvas.style.height = canvas.height / dpr + 'px';
    ctx.fillStyle = TERMINAL_BG;
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    const fs = fontSize * dpr;
    const lw = Math.max(1, Math.round(fs / 13));
    const baselineOffset = (ch - (metrics.ascent + metrics.descent) * dpr) / 2 + metrics.ascent * dpr;
    ctx.textBaseline = 'alphabetic';
    for (let y = 0; y < grid.height; y++) {
      for (const run of grid.rows[y] ?? []) {
        const a = run.a ?? 0;
        const bold = !!(a & 1);
        const faint = !!(a & 2);
        const italic = !!(a & 4);
        const reverse = !!(a & 32);
        const conceal = !!(a & 64);
        const strike = !!(a & 128);
        const underline = (a >> 8) & 7;
        let fg = cssColor(run.fg) ?? TERMINAL_FG;
        let bg = cssColor(run.bg);
        if (reverse) {
          const f = fg;
          fg = bg ?? TERMINAL_BG;
          bg = f;
        }
        const x0 = X(run.x);
        const x1 = X(run.x + run.w);
        if (bg) {
          ctx.fillStyle = bg;
          ctx.fillRect(x0, Y(y), x1 - x0, Y(y + 1) - Y(y));
        }
        if (conceal) continue;
        ctx.fillStyle = fg;
        ctx.globalAlpha = faint ? 0.55 : 1;
        ctx.font = `${italic ? 'italic ' : ''}${bold ? 'bold ' : ''}${fs}px "JetBrains Mono"`;
        const chars = [...run.t];
        const base = Y(y) + baselineOffset;
        if (chars.length === run.w) {
          for (let i = 0; i < chars.length; i++) {
            const c = chars[i];
            if (c === ' ') continue;
            const cx = X(run.x + i);
            if (isBoxChar(c)) drawBoxChar(ctx, c, cx, Y(y), X(run.x + i + 1) - cx, Y(y + 1) - Y(y), lw);
            else ctx.fillText(c, cx, base);
          }
        } else {
          // One wide grapheme over run.w cells.
          ctx.textAlign = 'center';
          ctx.fillText(run.t, (x0 + x1) / 2, base);
          ctx.textAlign = 'left';
        }
        if (underline) ctx.fillRect(x0, Math.round(base + 2 * dpr), x1 - x0, lw);
        if (strike) ctx.fillRect(x0, Math.round(Y(y) + ch / 2), x1 - x0, lw);
        ctx.globalAlpha = 1;
      }
    }
  }

  $effect(() => {
    if (result) draw(result.grid);
  });

  onMount(() => {
    const mq = () => (dpr = window.devicePixelRatio || 1);
    window.addEventListener('resize', mq);
    editor.dropZones.unshift(dropAt);
    return () => {
      window.removeEventListener('resize', mq);
      editor.dropZones = editor.dropZones.filter((z) => z !== dropAt);
    };
  });

  /** Cell coordinates (fractional) of a client point, or null outside. */
  function cellAt(x: number, y: number): { x: number; y: number } | null {
    if (!stage || !result) return null;
    const r = stage.getBoundingClientRect();
    const cx = (x - r.left) / metrics.w;
    const cy = (y - r.top) / metrics.h;
    if (cx < 0 || cy < 0 || cx >= result.width || cy >= result.height) return null;
    return { x: cx, y: cy };
  }

  function inside(b: { x: number; y: number; w: number; h: number }, p: { x: number; y: number }) {
    return p.x >= b.x && p.x < b.x + b.w && p.y >= b.y && p.y < b.y + b.h;
  }

  /** The top-most, deepest box at a cell, skipping some. */
  function hit(p: { x: number; y: number }, skip?: (b: Box) => boolean): Box | null {
    let best: { box: Box; layer: number } | null = null;
    for (const lb of layered) {
      if (!inside(lb.box, p) || skip?.(lb.box)) continue;
      if (!best || lb.layer > best.layer || (lb.layer === best.layer && lb.box.depth >= best.box.depth)) best = lb;
    }
    return best?.box ?? null;
  }

  function childrenOf(id: string): Box[] {
    return (result?.boxes ?? []).filter((b) => b.parent === id);
  }

  function dropAt(x: number, y: number, item: DragItem): DropTarget | null {
    const p = cellAt(x, y);
    if (!p) return null;
    const moving = item.type === 'move' ? findNode(editor.doc, item.id)?.node : undefined;
    const skip = (b: Box) => !!moving && isAncestor(moving, b.id);
    const dragged = editor.kind(item.type === 'new' ? item.kind : item.type === 'instance' ? 'instance' : (moving?.kind ?? ''));
    // The parts of a form (groups, fields) are not drawn as blocks: they move
    // in the layers only.
    if (dragged?.parents?.length) return { zone: 'canvas', parentId: '', index: 0, refused: `${dragged.label} moves in the layers, between the groups of a form` };
    let b = hit(p, skip);
    const over = b;
    while (b) {
      const isContainer = canHold(editor.kind(b.kind), dragged);
      const parent = b.parent ? byId.get(b.parent) : undefined;
      const kids = childrenOf(b.id);
      const nearEdge =
        parent &&
        (parent.dir === 'row' ? p.x < b.x + 1 || p.x >= b.x + b.w - 1 : p.y < b.y + 1 || p.y >= b.y + b.h - 1) &&
        (parent.dir === 'row' ? b.w >= 4 : b.h >= 3);
      if (isContainer && (!parent || (inside(b.inner, p) && !(nearEdge && kids.length > 0)) || kids.length === 0) && !skip(b)) {
        const along = b.dir === 'row' ? p.x : p.y;
        const index = kids.filter((k) => (b!.dir === 'row' ? k.x + k.w / 2 : k.y + k.h / 2) < along).length;
        return { zone: 'canvas', parentId: b.id, index };
      }
      if (!parent) break;
      const place = findNode(editor.doc, b.id);
      if (!place?.parent) break;
      const mid = parent.dir === 'row' ? b.x + b.w / 2 : b.y + b.h / 2;
      const after = (parent.dir === 'row' ? p.x : p.y) >= mid;
      if (!skip(parent) && canHold(editor.kind(parent.kind), dragged)) return { zone: 'canvas', parentId: parent.id, index: place.index + (after ? 1 : 0) };
      b = parent;
    }
    // Over the screen where it cannot go: the status line says why on drop.
    const at = over?.id ?? editor.roots[0]?.id;
    return at ? editor.refusedDrop(item, at, 'canvas') : null;
  }

  // The drop indicator, in cells.
  const indicator = $derived.by(() => {
    const d = editor.drop;
    if (!d || d.zone !== 'canvas') return null;
    const p = byId.get(d.parentId);
    if (!p) return null;
    const kids = childrenOf(p.id);
    if (!kids.length) return { area: p.inner, line: null };
    const row = p.dir === 'row';
    let at: number;
    if (d.index < kids.length) at = row ? kids[d.index].outer.x : kids[d.index].outer.y;
    else {
      const last = kids[kids.length - 1];
      at = row ? last.outer.x + last.outer.w : last.outer.y + last.outer.h;
    }
    const line = row ? { x: at, y: p.inner.y, w: 0, h: p.inner.h } : { x: p.inner.x, y: at, w: p.inner.w, h: 0 };
    return { area: p.inner, line };
  });

  const selectedBox = $derived(editor.selection ? byId.get(editor.selection) : undefined);
  const hoverBox = $derived(hover && hover !== editor.selection ? byId.get(hover) : undefined);
  const selectedKind = $derived(selectedBox ? editor.kind(selectedBox.kind) : undefined);
  const resizable = $derived(!!selectedKind?.props.some((p) => p.name === 'width'));
  const selectedLabel = $derived.by(() => {
    const p = editor.selected;
    return p ? nodeLabel(editor.doc, p.node, editor.kind(p.node.kind)) : '';
  });

  function px(r: { x: number; y: number; w: number; h: number }) {
    return `left:${r.x * metrics.w}px;top:${r.y * metrics.h}px;width:${r.w * metrics.w}px;height:${r.h * metrics.h}px`;
  }

  // Play mode: the canvas takes the keyboard and the design runs.
  const playing = $derived(!!editor.play);
  // While playing, the keyboard goes to an invisible text field on the
  // canvas: it takes key presses like the canvas did, and it lets an input
  // method compose text (Chinese, Japanese, Korean), which goes to the
  // program as the characters it typed.
  let ime: HTMLTextAreaElement | undefined = $state();
  let composing = false;
  $effect(() => {
    if (playing && ime) ime.focus({ preventScroll: true });
  });

  function typeText(text: string) {
    const keys = [...text].filter((c) => c !== '\n' && c !== '\r').map((c) => ({ type: 'key' as const, key: c === ' ' ? 'space' : c }));
    if (keys.length) editor.sendPlay(keys);
  }
  // The terminal follows the preview size while playing.
  $effect(() => {
    const { w, h } = editor.size;
    if (editor.play && (editor.play.frame.result.width !== w || editor.play.frame.result.height !== h)) {
      editor.sendPlay([{ type: 'resize', width: w, height: h }]);
    }
  });
  const playScreen = $derived(editor.play ? (editor.doc.screens.find((s) => s.id === editor.play!.frame.screen)?.name ?? '') : '');
  const playFocus = $derived(editor.play?.frame.focusLabel ?? '');

  function onPlayKey(e: KeyboardEvent) {
    if (!editor.play) return;
    // Keys that go to an input method while it composes are its own.
    if (e.isComposing || composing || e.key === 'Process') return;
    // Paste comes as a paste event, as a terminal's bracketed paste, and
    // ⌘. or ctrl+. stops Play.
    if ((e.ctrlKey || e.metaKey) && (e.code === 'KeyV' || e.code === 'Period')) return;
    const k = keystroke(e);
    if (!k) return;
    e.preventDefault();
    e.stopPropagation();
    editor.sendPlay([{ type: 'key', key: k }]);
  }

  // The mouse wheel scrolls the widget that has the keyboard, as in the
  // exported program. A trackpad sends many small turns: one step per 40
  // pixels.
  let wheelRest = 0;
  function onPlayWheel(e: WheelEvent) {
    if (!editor.play) return;
    e.preventDefault();
    wheelRest += e.deltaMode === 0 ? e.deltaY : e.deltaY * 40;
    const steps = Math.trunc(wheelRest / 40);
    if (!steps) return;
    wheelRest -= steps * 40;
    const dir = steps > 0 ? 'down' : 'up';
    editor.sendPlay(Array.from({ length: Math.min(10, Math.abs(steps)) }, () => ({ type: 'wheel' as const, dir })));
  }

  function onPlayPaste(e: ClipboardEvent) {
    if (!editor.play) return;
    const text = e.clipboardData?.getData('text/plain') ?? '';
    e.preventDefault();
    if (text) editor.sendPlay([{ type: 'paste', text }]);
  }

  function onPointerMove(e: PointerEvent) {
    if (playing) return;
    if (editor.drag || e.buttons) return;
    const p = cellAt(e.clientX, e.clientY);
    hover = p ? (hit(p)?.id ?? null) : null;
  }

  function onPointerDown(e: PointerEvent) {
    if (playing) {
      ime?.focus({ preventScroll: true });
      return;
    }
    if (e.button !== 0) return;
    const p = cellAt(e.clientX, e.clientY);
    const b = p ? hit(p) : null;
    editor.select(b?.id ?? null);
    (document.activeElement as HTMLElement | null)?.blur?.();
    if (!b) return;
    const place = findNode(editor.doc, b.id);
    if (!place?.list) return;
    const x0 = e.clientX;
    const y0 = e.clientY;
    const move = (m: PointerEvent) => {
      if (Math.hypot(m.clientX - x0, m.clientY - y0) > 4) {
        stop();
        editor.startDrag({ type: 'move', id: b.id }, nodeLabel(editor.doc, place.node, editor.kind(place.node.kind)), m.clientX, m.clientY);
      }
    };
    const stop = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', stop);
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', stop);
  }

  function onDoubleClick() {
    if (playing) return;
    const p = editor.selected;
    if (p && editor.kind(p.node.kind)?.props.some((s) => s.group === 'Content')) editor.focusProp = 'content';
  }

  // Each drag of a handle is one undo step.
  let resizeGestures = 0;

  function startResize(e: PointerEvent, axis: 'x' | 'y' | 'xy') {
    if (!selectedBox || !editor.selection) return;
    e.stopPropagation();
    e.preventDefault();
    const id = editor.selection;
    const gesture = ++resizeGestures;
    const { w: w0, h: h0 } = selectedBox;
    const x0 = e.clientX;
    const y0 = e.clientY;
    let last = '';
    const target = e.currentTarget as HTMLElement;
    target.setPointerCapture(e.pointerId);
    const move = (m: PointerEvent) => {
      const w = axis !== 'y' ? Math.max(1, w0 + Math.round((m.clientX - x0) / metrics.w)) : null;
      const h = axis !== 'x' ? Math.max(1, h0 + Math.round((m.clientY - y0) / metrics.h)) : null;
      const key = `${w}x${h}`;
      if (key !== last) {
        last = key;
        editor.resize(id, w, h, gesture);
      }
    };
    const up = () => {
      target.removeEventListener('pointermove', move);
      target.removeEventListener('pointerup', up);
    };
    target.addEventListener('pointermove', move);
    target.addEventListener('pointerup', up);
  }

  const screenText = $derived(
    result
      ? result.grid.rows
          .map((runs) => {
            let line = '';
            for (const r of runs ?? []) line += r.t;
            return line.replace(/\s+$/, '');
          })
          .join('\n')
      : '',
  );
  const targetName = $derived.by(() => {
    const t = editor.target;
    return (t.type === 'screen' ? editor.doc.screens.find((s) => s.id === t.id)?.name : editor.doc.components?.find((c) => c.id === t.id)?.name) ?? '';
  });
</script>

<div
  class="viewport"
  bind:clientWidth={viewW}
  bind:clientHeight={viewH}
  role="presentation"
  onpointerdown={(e) => {
    // A click on the empty workspace around the terminal clears the selection.
    if (e.button === 0 && !playing && !(e.target as HTMLElement).closest('.stage')) editor.select(null);
  }}
>
  <div class="frame-wrap">
    {#if result}
      <!-- The canvas is a terminal: in Play mode it takes the keyboard like one. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div
        class={['stage', { playing }]}
        bind:this={stage}
        tabindex={playing ? 0 : -1}
        data-playing={playing ? '' : undefined}
        data-pending={editor.drawPending ? '' : undefined}
        data-testid="stage"
        data-cell-w={metrics.w}
        data-cell-h={metrics.h}
        data-cols={result.width}
        data-rows={result.height}
        style="width:{result.width * metrics.w}px;height:{result.height * metrics.h}px"
        role="application"
        aria-label={playing ? `Playing ${playScreen}: keys go to the program` : `Canvas: ${targetName} at ${result.width} by ${result.height}`}
        onkeydown={onPlayKey}
        onpaste={onPlayPaste}
        onwheel={onPlayWheel}
        onpointermove={onPointerMove}
        onpointerleave={() => (hover = null)}
        onpointerdown={onPointerDown}
        ondblclick={onDoubleClick}
      >
        <canvas bind:this={canvas} aria-hidden="true"></canvas>
        {#if playing}
          <textarea
            class="ime"
            bind:this={ime}
            aria-label="Keys for the program"
            autocapitalize="off"
            autocomplete="off"
            spellcheck="false"
            oncompositionstart={() => (composing = true)}
            oncompositionend={(e) => {
              composing = false;
              typeText(e.data ?? '');
              e.currentTarget.value = '';
            }}
            oninput={(e) => {
              const ev = e as unknown as InputEvent;
              if (composing || ev.isComposing || ev.inputType === 'insertCompositionText') return;
              typeText(e.currentTarget.value);
              e.currentTarget.value = '';
            }}
          ></textarea>
        {/if}
        {#if hoverBox && !editor.drag && !playing}
          <div class="hover" style={px(hoverBox)}></div>
        {/if}
        {#if indicator}
          <div class="drop-area" style={px(indicator.area)}></div>
          {#if indicator.line}
            {const l = $derived(indicator.line)}
            <div
              class="drop-line"
              data-testid="drop-line"
              style={l.w === 0
                ? `left:${l.x * metrics.w - 1}px;top:${l.y * metrics.h}px;width:2px;height:${l.h * metrics.h}px`
                : `left:${l.x * metrics.w}px;top:${l.y * metrics.h - 1}px;width:${l.w * metrics.w}px;height:2px`}
            ></div>
          {/if}
        {/if}
        {#if selectedBox && !editor.drag && !playing}
          <div class="selection" style={px(selectedBox)} data-testid="selection">
            {#if resizable}
              <span class="handle e" role="presentation" data-handle="e" onpointerdown={(e) => startResize(e, 'x')}></span>
              <span class="handle s" role="presentation" data-handle="s" onpointerdown={(e) => startResize(e, 'y')}></span>
              <span class="handle se" role="presentation" data-handle="se" onpointerdown={(e) => startResize(e, 'xy')}></span>
            {/if}
          </div>
        {/if}
      </div>
      <p class="caption mono">
        {#if playing}
          <span class="live" data-testid="play-caption">▶ {playScreen} · {result.width}×{result.height}{playFocus ? ` · keys go to ${playFocus}` : ''}</span>
        {:else}
          {targetName} · {result.width}×{result.height}
        {/if}
        {#if selectedBox && !playing}
          <span class="picked" data-testid="selection-size">· {selectedLabel} <span class="size">{selectedBox.w}×{selectedBox.h}</span></span>
        {/if}
        {#if result.contentWidth > result.width || result.contentHeight > result.height}
          <span class="overflow">· the view is {result.contentWidth}×{result.contentHeight}: a terminal cuts what does not fit</span>
        {/if}
      </p>
      <pre class="sr-only" data-testid="screen-text">{screenText}</pre>
    {:else if error}
      <div class="error" role="alert">{error}</div>
    {/if}
  </div>
</div>

<style>
  .ime {
    position: absolute;
    left: 0;
    top: 0;
    width: 1px;
    height: 1em;
    padding: 0;
    border: 0;
    opacity: 0;
    resize: none;
    overflow: hidden;
    caret-color: transparent;
    pointer-events: none;
  }

  .viewport {
    flex: 1;
    min-width: 0;
    overflow: auto;
    display: flex;
    background:
      radial-gradient(circle at 1px 1px, rgba(255, 255, 255, 0.035) 1px, transparent 0) 0 0 / 16px 16px,
      var(--sunk);
  }

  .frame-wrap {
    margin: auto;
    padding: 40px 48px 32px;
  }

  .stage {
    position: relative;
    box-shadow:
      0 0 0 1px #2a2d34,
      0 18px 50px rgba(0, 0, 0, 0.55);
    border-radius: 2px;
    cursor: default;
    touch-action: none;
  }

  canvas {
    display: block;
  }

  .stage:focus {
    outline: none;
  }

  .stage.playing {
    cursor: text;
    box-shadow:
      0 0 0 1px rgba(158, 206, 106, 0.55),
      0 18px 50px rgba(0, 0, 0, 0.55);
  }

  .live {
    color: #9ece6a;
  }

  .hover {
    position: absolute;
    pointer-events: none;
    box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.28);
  }

  .selection {
    position: absolute;
    pointer-events: none;
    box-shadow:
      inset 0 0 0 1.5px var(--accent),
      0 0 0 1px rgba(0, 0, 0, 0.35);
  }


  .handle {
    position: absolute;
    width: 9px;
    height: 9px;
    background: var(--sunk);
    border: 1.5px solid var(--accent);
    border-radius: 2px;
    pointer-events: auto;
  }

  .handle.e {
    right: -5px;
    top: calc(50% - 5px);
    cursor: ew-resize;
  }

  .handle.s {
    bottom: -5px;
    left: calc(50% - 5px);
    cursor: ns-resize;
  }

  .handle.se {
    right: -5px;
    bottom: -5px;
    cursor: nwse-resize;
  }

  .drop-area {
    position: absolute;
    pointer-events: none;
    background: var(--accent-soft);
    box-shadow: inset 0 0 0 1px var(--accent-line);
  }

  .drop-line {
    position: absolute;
    pointer-events: none;
    background: var(--accent);
    border-radius: 1px;
  }

  .picked {
    color: var(--accent-strong);
  }

  .picked .size {
    color: var(--text-dim);
  }

  .caption {
    margin: 12px 0 0;
    font-size: 11px;
    color: var(--text-faint);
  }

  .overflow {
    color: var(--warn);
  }

  .error {
    max-width: 560px;
    padding: 14px 16px;
    border: 1px solid rgba(242, 119, 122, 0.35);
    border-radius: 6px;
    color: var(--danger);
    background: var(--bg);
  }
</style>
