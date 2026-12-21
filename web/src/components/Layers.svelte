<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { fromAction } from 'svelte/attachments';
  import type { DragItem, DropTarget, Editor } from '../lib/editor.svelte';
  import { canHold, findNode, isAncestor, nodeLabel } from '../lib/doc';
  import { pressToDrag, type PressToDrag } from './drag';

  let { editor }: { editor: Editor } = $props();

  let list: HTMLElement | undefined = $state();

  const rows = $derived(editor.visibleRows());

  // Only the rows in view are drawn: a design of thousands of blocks has a
  // tree of thousands of rows, of 24 pixels each.
  const ROW = 24;
  let scrollTop = $state(0);
  let viewHeight = $state(800);
  const first = $derived(Math.max(0, Math.floor(scrollTop / ROW) - 8));
  const last = $derived(Math.min(rows.length, Math.ceil((scrollTop + viewHeight) / ROW) + 8));
  const shown = $derived(rows.slice(first, last));
  const warned = $derived.by(() => {
    const r = editor.result;
    return new Set('ok' in r ? (r.ok.warnings ?? []).map((w) => w.id) : []);
  });
  const overlayIds = $derived.by(() => {
    const t = editor.target;
    if (t.type !== 'screen') return new Set<string>();
    return new Set((editor.doc.screens.find((s) => s.id === t.id)?.overlays ?? []).map((o) => o.id));
  });
  const title = $derived.by(() => {
    const t = editor.target;
    if (t.type === 'screen') return editor.doc.screens.find((s) => s.id === t.id)?.name ?? '';
    return '◇ ' + (editor.doc.components?.find((c) => c.id === t.id)?.name ?? '');
  });

  // Keep the selected row in view.
  $effect(() => {
    const id = editor.selection;
    if (!id || !list) return;
    const i = rows.findIndex((r) => r.node.id === id);
    if (i < 0) return;
    const top = i * ROW;
    const el = list;
    void tick().then(() => {
      const pad = 2;
      if (top < el.scrollTop) el.scrollTop = top;
      else if (top + ROW + pad > el.scrollTop + el.clientHeight) el.scrollTop = top + ROW + pad - el.clientHeight;
    });
  });

  /**
   * The drop target under the pointer, when it is over the tree: where the
   * dragged item goes, or, where it cannot go, why (the status line says it
   * on drop). Every place over the tree is one or the other.
   */
  function dropAt(x: number, y: number, item: DragItem): DropTarget | null {
    if (!list) return null;
    const box = list.getBoundingClientRect();
    if (x < box.left || x > box.right || y < box.top || y > box.bottom) return null;
    const { target, over } = placeAt(y, item);
    return target ?? (over ? editor.refusedDrop(item, over, 'layers') : null);
  }

  /** Where the item goes over the tree at y, if anywhere, and the row it is over. */
  function placeAt(y: number, item: DragItem): { target: DropTarget | null; over?: string } {
    const doc = editor.doc;
    const moving = item.type === 'move' ? findNode(doc, item.id)?.node : null;
    // What is dragged, and where it may go: a block into a container, a
    // form's group into a form, a field into a group.
    const dragged = editor.kind(item.type === 'new' ? item.kind : item.type === 'instance' ? 'instance' : (moving?.kind ?? ''));
    const holds = (id: string) => canHold(editor.kind(findNode(doc, id)?.node.kind ?? ''), dragged);
    for (const el of list!.querySelectorAll<HTMLElement>('[data-id]')) {
      const r = el.getBoundingClientRect();
      if (y < r.top || y >= r.bottom) continue;
      const id = el.dataset.id!;
      const place = findNode(doc, id);
      if (!place) return { target: null, over: id };
      const depth = Number(el.dataset.depth);
      const container = holds(id);
      const rel = (y - r.top) / r.height;
      const ok = (parentId: string) => (!moving || !isAncestor(moving, parentId)) && holds(parentId);
      const inside = (): DropTarget | null =>
        container && ok(id) ? { zone: 'layers', parentId: id, index: place.node.children?.length ?? 0, row: { id, pos: 'inside', depth } } : null;
      if (!place.parent) return { target: inside(), over: id };
      const before = (): DropTarget | null =>
        ok(place.parent!.id) ? { zone: 'layers', parentId: place.parent!.id, index: place.index, row: { id, pos: 'before', depth } } : null;
      const after = (): DropTarget | null => {
        if (container && place.node.children?.length && !editor.collapsed[id] && ok(id)) {
          return { zone: 'layers', parentId: id, index: 0, row: { id, pos: 'after', depth: depth + 1 } };
        }
        return ok(place.parent!.id) ? { zone: 'layers', parentId: place.parent!.id, index: place.index + 1, row: { id, pos: 'after', depth } } : null;
      };
      return { target: container ? (rel < 0.28 ? before() : rel > 0.72 ? after() : inside()) : rel < 0.5 ? before() : after(), over: id };
    }
    // Below the last row: the end of the first root.
    const root = editor.roots[0];
    if (!root) return { target: null };
    if (holds(root.id) && (!moving || !isAncestor(moving, root.id))) {
      return { target: { zone: 'layers', parentId: root.id, index: root.children?.length ?? 0, row: { id: root.id, pos: 'inside', depth: 0 } }, over: root.id };
    }
    return { target: null, over: root.id };
  }

  // Dragging a row to the top or bottom edge of the tree scrolls it, faster
  // the closer to the edge.
  $effect(() => {
    if (!editor.drag || !list) return;
    const el = list;
    let frame = 0;
    const step = () => {
      const d = editor.drag;
      if (!d) return;
      const box = el.getBoundingClientRect();
      const EDGE = 28;
      if (d.x >= box.left && d.x <= box.right) {
        if (d.y < box.top + EDGE && d.y > box.top - EDGE) el.scrollTop -= Math.ceil((box.top + EDGE - d.y) / 3);
        else if (d.y > box.bottom - EDGE && d.y < box.bottom + EDGE) el.scrollTop += Math.ceil((d.y - (box.bottom - EDGE)) / 3);
        editor.drop = editor.findDrop(d.x, d.y);
      }
      frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  });

  onMount(() => {
    editor.dropZones.push(dropAt);
    return () => {
      editor.dropZones = editor.dropZones.filter((z) => z !== dropAt);
    };
  });

  function commitRename(id: string, value: string) {
    editor.rename(id, value);
    editor.renaming = null;
  }

  function focusSelect(el: HTMLInputElement) {
    el.focus();
    el.select();
  }

  const drop = $derived(editor.drop?.zone === 'layers' ? editor.drop.row : undefined);
</script>

<section class="layers" aria-label="Layers">
  <header>
    <h2 class="section-title">Layers</h2>
    <span class="target" title={title}>{title}</span>
    {#if editor.target.type === 'screen'}
      <button class="ghost add" title="Add an overlay: a layer drawn over the screen (lipgloss.NewLayer)" onclick={() => editor.addOverlay()}
        >+ Overlay</button
      >
    {/if}
  </header>
  <div class="tree" role="tree" aria-label="Layer tree" bind:this={list} bind:clientHeight={viewHeight} onscroll={(e) => (scrollTop = e.currentTarget.scrollTop)}>
    <div style="height: {first * ROW}px" aria-hidden="true"></div>
    {#each shown as { node, depth, size, pos } (node.id)}
      {const kind = $derived(editor.kind(node.kind))}
      {const hasKids = $derived(!!node.children?.length)}
      {#if drop && drop.id === node.id && drop.pos === 'before'}
        <div class="line" style="--depth: {drop.depth}" aria-hidden="true"></div>
      {/if}
      <div
        class={[
          'row',
          {
            selected: editor.selection === node.id,
            'drop-inside': drop?.id === node.id && drop.pos === 'inside',
            dragged: editor.drag?.item.type === 'move' && editor.drag.item.id === node.id,
          },
        ]}
        role="treeitem"
        aria-selected={editor.selection === node.id}
        aria-expanded={hasKids ? !editor.collapsed[node.id] : undefined}
        aria-level={depth + 1}
        aria-setsize={size}
        aria-posinset={pos}
        tabindex="-1"
        data-id={node.id}
        data-depth={depth}
        style="--depth: {depth}"
        {@attach fromAction(pressToDrag, (): PressToDrag => ({
          editor,
          item: { type: 'move', id: node.id },
          label: nodeLabel(editor.doc, node, kind),
          onClick: () => editor.select(node.id),
        }))}
        ondblclick={() => (editor.renaming = node.id)}
      >
        {#if hasKids}
          <button
            class="twisty"
            aria-label={editor.collapsed[node.id] ? 'Expand' : 'Collapse'}
            onpointerdown={(e) => e.stopPropagation()}
            onclick={(e) => {
              e.stopPropagation();
              editor.fold(node.id, !editor.collapsed[node.id]);
            }}>{editor.collapsed[node.id] ? '▸' : '▾'}</button
          >
        {:else}
          <span class="twisty"></span>
        {/if}
        <span class="icon mono" aria-hidden="true">{kind?.icon ?? '?'}</span>
        {#if editor.renaming === node.id}
          <input
            class="rename"
            value={node.name ?? ''}
            placeholder={nodeLabel(editor.doc, { ...node, name: undefined }, kind)}
            {@attach fromAction(focusSelect)}
            onpointerdown={(e) => e.stopPropagation()}
            onkeydown={(e) => {
              if (e.key === 'Enter') commitRename(node.id, e.currentTarget.value);
              if (e.key === 'Escape') editor.renaming = null;
              e.stopPropagation();
            }}
            onblur={(e) => commitRename(node.id, e.currentTarget.value)}
          />
        {:else}
          <span class={['label', { unnamed: !node.name }]}>{nodeLabel(editor.doc, node, kind)}</span>
        {/if}
        {#if overlayIds.has(node.id)}<span class="tag">overlay</span>{/if}
        {#if depth === 0 && !overlayIds.has(node.id)}<span class="tag">root</span>{/if}
        {#if warned.has(node.id)}<span class="warn" title="Lip Gloss wraps its content: see the properties">●</span>{/if}
      </div>
      {#if drop && drop.id === node.id && drop.pos === 'after'}
        <div class="line" style="--depth: {drop.depth}" aria-hidden="true"></div>
      {/if}
    {/each}
    <div style="height: {(rows.length - last) * ROW}px" aria-hidden="true"></div>
  </div>
</section>

<style>
  .layers {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 12px 6px;
  }

  .target {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-dim);
    font-size: 11.5px;
  }

  .add {
    font-size: 11px;
    white-space: nowrap;
  }

  .tree {
    flex: 1;
    overflow: auto;
    padding: 2px 6px 24px;
    position: relative;
  }

  .row {
    position: relative;
    display: flex;
    align-items: center;
    gap: 4px;
    height: 24px;
    padding-left: calc(var(--depth) * 14px + 2px);
    padding-right: 6px;
    border-radius: 4px;
    color: var(--text-dim);
    cursor: default;
    user-select: none;
    touch-action: none;
    outline: none;
  }

  .row:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .row.selected {
    background: var(--accent-soft);
    color: var(--text);
  }

  .row.drop-inside {
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }

  .row.dragged {
    opacity: 0.45;
  }

  .twisty {
    width: 14px;
    flex: none;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text-faint);
    font-size: 9px;
    line-height: 1;
  }

  .icon {
    width: 14px;
    text-align: center;
    color: var(--text-faint);
    font-size: 11px;
  }

  .row.selected .icon {
    color: var(--accent);
  }

  .label {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .label.unnamed {
    color: var(--text-faint);
  }

  .row.selected .label.unnamed,
  .row:hover .label.unnamed {
    color: var(--text-dim);
  }

  .rename {
    flex: 1;
    height: 20px;
    padding: 1px 4px;
  }

  .tag {
    font-size: 9.5px;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-faint);
  }

  .warn {
    color: var(--warn);
    font-size: 8px;
  }

  .line {
    height: 2px;
    margin: -1px 0 -1px calc(var(--depth) * 14px + 20px);
    background: var(--accent);
    border-radius: 1px;
    position: relative;
  }
</style>
