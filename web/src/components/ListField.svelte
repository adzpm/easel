<script lang="ts">
  import type { ListItem, PropSpec } from '../lib/types';

  // A list prop: ordered items, each an object with one value per field.
  let { spec, value, onchange }: { spec: PropSpec; value: ListItem[]; onchange: (v: ListItem[]) => void } = $props();

  const fields = $derived(spec.fields ?? []);
  const items = $derived(Array.isArray(value) ? value : []);
  const full = $derived(!!spec.maxItems && items.length >= spec.maxItems);

  function blank(): ListItem {
    const item: ListItem = {};
    for (const f of fields) item[f.name] = f.default as string | number | boolean;
    return item;
  }

  function set(i: number, name: string, v: string | number | boolean) {
    onchange(items.map((it, j) => (j === i ? { ...it, [name]: v } : it)));
  }

  function move(i: number, d: number) {
    const next = [...items];
    [next[i], next[i + d]] = [next[i + d], next[i]];
    onchange(next);
  }
</script>

<div class="list" role="group" aria-label={spec.label}>
  {#each items as item, i (i)}
    <div class="item">
      {#each fields as f (f.name)}
        {#if f.type === 'bool'}
          <input type="checkbox" aria-label="{f.label} {i + 1}" checked={!!item[f.name]} onchange={(e) => set(i, f.name, e.currentTarget.checked)} />
        {:else if f.type === 'int'}
          <input type="number" aria-label="{f.label} {i + 1}" value={item[f.name] as number} oninput={(e) => set(i, f.name, Math.round(+e.currentTarget.value || 0))} />
        {:else if f.type === 'enum'}
          <select aria-label="{f.label} {i + 1}" value={item[f.name]} onchange={(e) => set(i, f.name, e.currentTarget.value)}>
            {#each f.options ?? [] as o (o.value)}
              <option value={o.value}>{o.label}</option>
            {/each}
          </select>
        {:else}
          <input type="text" aria-label="{f.label} {i + 1}" value={String(item[f.name] ?? '')} spellcheck="false" oninput={(e) => set(i, f.name, e.currentTarget.value)} />
        {/if}
      {/each}
      <button class="ghost" aria-label="Move {f0(i)} up" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
      <button class="ghost" aria-label="Remove {f0(i)}" onclick={() => onchange(items.filter((_, j) => j !== i))}>×</button>
    </div>
  {/each}
  <button class="ghost add" disabled={full} onclick={() => onchange([...items, blank()])}>+ {fields[0]?.label ?? 'Item'}</button>
</div>

<script module lang="ts">
  function f0(i: number): string {
    return 'item ' + (i + 1);
  }
</script>

<style>
  .list {
    display: grid;
    gap: 3px;
  }

  .item {
    display: flex;
    gap: 2px;
    align-items: center;
  }

  .item input[type='text'],
  .item select {
    flex: 1;
    min-width: 0;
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
</style>
