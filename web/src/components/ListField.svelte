<script lang="ts">
  import type { ListItem, PropSpec } from '../lib/types';

  /**
   * A list prop: ordered items, each an object with one value per field.
   * Items keep an "id" field of their own, which the field does not show.
   * A list that follows another (table rows and their columns) has a text
   * for each item of the other list, by its id: one row of cells per item.
   */
  let {
    spec,
    value,
    onchange,
    columns = [],
  }: {
    spec: PropSpec;
    value: ListItem[];
    /** typing names the cell typed into (see Editor.setProp); + Row, Remove and Move have none. */
    onchange: (v: ListItem[], typing?: string) => void;
    columns?: ListItem[];
  } = $props();

  const fields = $derived.by((): PropSpec[] => {
    if (spec.follows) {
      return columns.map((c) => ({ name: String(c.id), label: String(c.title || c.id), type: 'string', group: '', default: '' }));
    }
    return (spec.fields ?? []).filter((f) => f.name !== 'id');
  });
  const hasIds = $derived((spec.fields ?? []).some((f) => f.name === 'id'));
  const items = $derived(Array.isArray(value) ? value : []);
  const full = $derived(!!spec.maxItems && items.length >= spec.maxItems);

  function blank(): ListItem {
    const item: ListItem = {};
    if (spec.follows) return item;
    if (hasIds) {
      const taken = new Set(items.map((it) => String(it.id)));
      let n = items.length + 1;
      while (taken.has('c' + n)) n++;
      item.id = 'c' + n;
    }
    for (const f of fields) item[f.name] = f.default as string | number | boolean;
    return item;
  }

  function set(i: number, name: string, v: string | number | boolean, typed = false) {
    onchange(
      items.map((it, j) => {
        if (j !== i) return it;
        const next = { ...it, [name]: v };
        // A row keeps only the cells it has: an empty one goes.
        if (spec.follows && v === '') delete next[name];
        return next;
      }),
      typed ? `${i}:${name}` : undefined,
    );
  }

  function move(i: number, d: number) {
    const next = [...items];
    [next[i], next[i + d]] = [next[i + d], next[i]];
    onchange(next);
  }

  const noun = $derived((spec.item ?? 'Item').toLowerCase());
</script>

<div class="list" class:grid={!!spec.follows} class:scroll={!!spec.follows && fields.length > 5} role="group" aria-label={spec.label} style="--cols: {fields.length}">
  <!-- Column titles, over the cells they name, once a list has items of
       more than one field (an option's label, value and whether it is
       selected). -->
  {#if fields.length > 1 && items.length > 0}
    <div class="item head" aria-hidden="true">
      {#each fields as f, j (f.name)}<span class={f.type} class:first={j === 0 && !spec.follows}>{f.label}</span>{/each}
    </div>
  {/if}
  {#each items as item, i (i)}
    <div class="item">
      {#each fields as f, j (f.name)}
        {#if f.type === 'bool'}
          <span class="bool"><input type="checkbox" aria-label="{f.label} {i + 1}" checked={!!item[f.name]} onchange={(e) => set(i, f.name, e.currentTarget.checked)} /></span>
        {:else if f.type === 'int'}
          <input
            type="number"
            class="num"
            aria-label="{f.label} {i + 1}"
            value={item[f.name] as number}
            min={f.min}
            max={f.max}
            oninput={(e) => set(i, f.name, Math.max(f.min ?? -Infinity, Math.min(f.max ?? Infinity, Math.round(+e.currentTarget.value || 0))), true)}
          />
        {:else if f.type === 'enum'}
          <select aria-label="{f.label} {i + 1}" value={item[f.name]} onchange={(e) => set(i, f.name, e.currentTarget.value)}>
            {#each f.options ?? [] as o (o.value)}
              <option value={o.value}>{o.label}</option>
            {/each}
          </select>
        {:else}
          <input
            type="text"
            class:first={j === 0 && !spec.follows}
            title={String(item[f.name] ?? '')}
            aria-label="{f.label} {i + 1}"
            placeholder={spec.follows ? '' : f.label}
            value={String(item[f.name] ?? '')}
            spellcheck="false"
            oninput={(e) => set(i, f.name, e.currentTarget.value, true)}
          />
        {/if}
      {/each}
      <button class="ghost" aria-label="Move {noun} {i + 1} up" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
      <button class="ghost" aria-label="Remove {noun} {i + 1}" onclick={() => onchange(items.filter((_, j) => j !== i))}>×</button>
    </div>
  {/each}
  {#if spec.follows && fields.length === 0}
    <p class="empty">Add a column first.</p>
  {:else}
    <button class="ghost add" disabled={full} onclick={() => onchange([...items, blank()])}>+ {spec.item ?? 'Item'}</button>
  {/if}
</div>

<style>
  /* The list takes the panel's width, never its items': with many columns
     the cells shrink, so the row's buttons stay in reach. */
  .list {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 3px;
    min-width: 0;
  }

  .item {
    display: flex;
    gap: 2px;
    align-items: center;
    min-width: 0;
  }

  /* Past five columns the cells keep a readable width and the rows scroll
     sideways, the row's buttons with them. */
  .list.scroll {
    overflow-x: auto;
    padding-bottom: 4px;
  }

  .list.scroll .item {
    min-width: max-content;
  }

  .list.scroll .item input[type='text'],
  .list.scroll .head span {
    flex: 0 0 72px;
    width: 72px;
  }

  .item input[type='text'],
  .item select {
    flex: 1;
    min-width: 0;
  }

  .item .num {
    width: 46px;
    flex: none;
  }

  /* The first text of an item (an option's label) takes twice the room of
     the others (its value), so that it shows whole more often; the cell
     shows it whole as its tooltip. */
  .item input.first,
  .head span.first {
    flex: 2;
  }

  /* A flag (an option selected) is a narrow column under its title. */
  .item .bool,
  .head span.bool {
    flex: 0 0 52px;
    width: 52px;
    display: flex;
    justify-content: center;
    padding-left: 0;
  }

  .head span.int {
    flex: 0 0 46px;
  }

  .head span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 10.5px;
    color: var(--text-faint);
    padding-left: 3px;
  }

  .head::after {
    content: '';
    width: 44px;
    flex: none;
  }

  .item .ghost {
    padding: 0 5px;
    color: var(--text-faint);
  }

  .add {
    justify-self: start;
    font-size: 11.5px;
    color: var(--text-dim);
    margin-left: -6px;
  }

  .empty {
    margin: 0;
    font-size: 11.5px;
    color: var(--text-faint);
  }
</style>
