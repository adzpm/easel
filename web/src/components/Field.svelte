<script lang="ts">
  import type { ListItem, PropSpec, PropValue, Size, SizeMode } from '../lib/types';
  import { docColor, PALETTE, validColor } from '../lib/colors';
  import ListField from './ListField.svelte';

  let {
    spec,
    value,
    onchange,
    components = [],
    autofocus = false,
    columns = [],
  }: {
    spec: PropSpec;
    value: PropValue;
    /** typing names the text field typed into, for undo (see Editor.setProp). */
    onchange: (v: PropValue, typing?: string) => void;
    components?: { id: string; name: string }[];
    autofocus?: boolean;
    /** The items of the list prop a list follows (a table's columns). */
    columns?: ListItem[];
  } = $props();

  const id = $derived('prop-' + spec.name);
  let paletteOpen = $state(false);

  function focus(el: HTMLElement) {
    if (autofocus) {
      el.focus();
      if (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement) el.select();
    }
  }

  function clampInt(v: string): number {
    let n = Math.round(Number(v));
    if (!Number.isFinite(n)) n = 0;
    if (spec.min !== undefined) n = Math.max(spec.min, n);
    if (spec.max !== undefined) n = Math.min(spec.max, n);
    return n;
  }

  const size = $derived(spec.type === 'size' ? (value as Size) : { mode: 'hug' as SizeMode });
  const sides = $derived(spec.type === 'sides' ? (value as number[]) : [0, 0, 0, 0]);
  const edges = $derived(spec.type === 'edges' ? (value as boolean[]) : [true, true, true, true]);
  const color = $derived(spec.type === 'color' ? (value as string) : '');
  const segmented = $derived(spec.type === 'enum' && (spec.options?.length ?? 0) <= 3);
  const sideNames = ['Top', 'Right', 'Bottom', 'Left'];
  const sideGlyphs = ['↑', '→', '↓', '←'];
  const quickColors = [...PALETTE.slice(0, 16), '#1a1b26', '#24283b', '#414868', '#7aa2f7', '#bb9af7', '#9ece6a', '#e0af68', '#f7768e'];

  // What the user types, reset whenever the value changes from outside.
  let colorDraft = $derived(color);
</script>

{#if spec.type === 'list'}
  <ListField {spec} value={value as ListItem[]} onchange={(v, typing) => onchange(v, typing)} {columns} />
{:else if spec.type === 'string'}
  <input {id} type="text" value={value as string} spellcheck="false" use:focus oninput={(e) => onchange(e.currentTarget.value, 'text')} />
{:else if spec.type === 'text'}
  <textarea
    {id}
    class="mono"
    rows={Math.min(8, Math.max(2, String(value).split('\n').length))}
    value={value as string}
    spellcheck="false"
    use:focus
    oninput={(e) => onchange(e.currentTarget.value, 'text')}
  ></textarea>
{:else if spec.type === 'int'}
  <input
    {id}
    type="number"
    min={spec.min}
    max={spec.max}
    value={value as number}
    use:focus
    oninput={(e) => e.currentTarget.value !== '' && onchange(clampInt(e.currentTarget.value), 'text')}
  />
{:else if spec.type === 'bool'}
  <button
    {id}
    class="switch"
    role="switch"
    aria-checked={!!value}
    aria-label={spec.label}
    onclick={() => onchange(!value)}
  ><span></span></button>
{:else if spec.type === 'enum' && segmented}
  <div class="seg" role="radiogroup" aria-label={spec.label}>
    {#each spec.options ?? [] as o (o.value)}
      <button role="radio" aria-checked={value === o.value} class:on={value === o.value} onclick={() => onchange(o.value)}>{o.label}</button>
    {/each}
  </div>
{:else if spec.type === 'enum'}
  <select {id} value={value as string} onchange={(e) => onchange(e.currentTarget.value)}>
    {#each spec.options ?? [] as o (o.value)}
      <option value={o.value}>{o.label}</option>
    {/each}
  </select>
{:else if spec.type === 'component'}
  <select {id} value={value as string} onchange={(e) => onchange(e.currentTarget.value)}>
    {#each components as c (c.id)}
      <option value={c.id}>{c.name}</option>
    {/each}
  </select>
{:else if spec.type === 'color'}
  <div class="color">
    <button
      class="swatch"
      class:empty={!docColor(color)}
      style:--c={docColor(color) ?? 'transparent'}
      aria-label="Pick a color"
      aria-expanded={paletteOpen}
      onclick={() => (paletteOpen = !paletteOpen)}
    ></button>
    <input
      {id}
      type="text"
      class="mono"
      class:invalid={!validColor(colorDraft)}
      placeholder={spec.help?.startsWith('Empty inherits') ? 'inherit' : spec.help?.startsWith('Empty keeps') ? 'default' : 'none'}
      value={colorDraft}
      spellcheck="false"
      oninput={(e) => {
        colorDraft = e.currentTarget.value.trim();
        if (validColor(colorDraft)) onchange(colorDraft, 'text');
      }}
    />
    {#if color}
      <button class="ghost clear" aria-label="Clear the color" title="Clear" onclick={() => onchange('')}>×</button>
    {/if}
  </div>
  {#if paletteOpen}
    <div class="palette" role="listbox" aria-label="Colors">
      {#each quickColors as c, i (i)}
        {@const v = i < 16 ? String(i) : c}
        <button
          class="chip"
          role="option"
          aria-selected={color === v}
          title={i < 16 ? `ANSI ${i} (follows the terminal theme)` : c}
          style:--c={c}
          onclick={() => {
            onchange(v);
            paletteOpen = false;
          }}
        ></button>
      {/each}
      <label class="native" title="Any color">
        <input type="color" value={docColor(color) ?? '#a796ff'} oninput={(e) => onchange(e.currentTarget.value, 'picker')} />
        <span>…</span>
      </label>
    </div>
  {/if}
{:else if spec.type === 'sides'}
  <div class="sides">
    {#each [0, 1, 2, 3] as i (i)}
      <label title={sideNames[i]}>
        <span aria-hidden="true">{sideGlyphs[i]}</span>
        <input
          type="number"
          min={spec.min}
          max={spec.max}
          aria-label="{spec.label} {sideNames[i].toLowerCase()}"
          value={sides[i]}
          oninput={(e) => {
            if (e.currentTarget.value === '') return;
            const next = [...sides];
            next[i] = clampInt(e.currentTarget.value);
            onchange(next, 'side' + i);
          }}
        />
      </label>
    {/each}
  </div>
{:else if spec.type === 'edges'}
  <div class="seg edges">
    {#each [0, 1, 2, 3] as i (i)}
      <button
        aria-pressed={edges[i]}
        class:on={edges[i]}
        title={sideNames[i]}
        onclick={() => {
          const next = [...edges];
          next[i] = !next[i];
          onchange(next);
        }}>{sideGlyphs[i]}</button
      >
    {/each}
  </div>
{:else if spec.type === 'size'}
  <div class="size">
    <div class="seg" role="radiogroup" aria-label={spec.label}>
      {#each ['hug', 'fixed', 'fill'] as const as m (m)}
        <button
          role="radio"
          aria-checked={size.mode === m}
          class:on={size.mode === m}
          onclick={() => onchange(m === 'fixed' ? { mode: 'fixed', value: size.value ?? 20 } : { mode: m })}
          >{m === 'hug' ? 'Hug' : m === 'fixed' ? 'Fixed' : 'Fill'}</button
        >
      {/each}
    </div>
    {#if size.mode === 'fixed'}
      <input
        type="number"
        min={spec.min}
        max={spec.max}
        aria-label="{spec.label} in cells"
        value={size.value ?? 0}
        oninput={(e) => e.currentTarget.value !== '' && onchange({ mode: 'fixed', value: clampInt(e.currentTarget.value) }, 'text')}
      />
    {/if}
  </div>
{/if}

<style>
  input[type='text'],
  textarea,
  select {
    width: 100%;
  }

  textarea {
    resize: vertical;
    font-size: 11.5px;
    line-height: 1.45;
  }

  .seg {
    display: flex;
    padding: 2px;
    gap: 1px;
    border: 1px solid var(--line);
    border-radius: 5px;
    background: var(--sunk);
  }

  .seg button {
    flex: 1;
    border: 0;
    background: none;
    color: var(--text-faint);
    padding: 2px 6px;
    border-radius: 3px;
    font-size: 11.5px;
    white-space: nowrap;
  }

  .seg button:hover {
    color: var(--text);
  }

  .seg button.on {
    background: var(--bg-active);
    color: var(--text);
  }

  .edges button {
    font-size: 11px;
  }

  .switch {
    width: 28px;
    height: 16px;
    padding: 2px;
    border-radius: 8px;
    border: 1px solid var(--line-strong);
    background: var(--sunk);
    display: flex;
  }

  .switch span {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--text-faint);
    transition: transform 0.12s ease;
  }

  .switch[aria-checked='true'] {
    background: var(--accent-soft);
    border-color: var(--accent-line);
  }

  .switch[aria-checked='true'] span {
    background: var(--accent);
    transform: translateX(12px);
  }

  .color {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .color input {
    flex: 1;
    font-size: 11.5px;
  }

  .color input.invalid {
    border-color: var(--danger);
  }

  .swatch {
    flex: none;
    width: 20px;
    height: 20px;
    border-radius: 4px;
    border: 1px solid var(--line-strong);
    background: var(--c);
  }

  .swatch.empty {
    background:
      linear-gradient(135deg, transparent 45%, var(--text-faint) 45%, var(--text-faint) 55%, transparent 55%),
      var(--sunk);
  }

  .clear {
    padding: 0 5px;
  }

  .palette {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: repeat(12, 1fr);
    gap: 3px;
    margin-top: 6px;
  }

  .chip {
    aspect-ratio: 1;
    border-radius: 3px;
    border: 1px solid rgba(255, 255, 255, 0.08);
    background: var(--c);
    padding: 0;
  }

  .chip[aria-selected='true'] {
    outline: 1.5px solid var(--accent);
    outline-offset: 1px;
  }

  .native {
    position: relative;
    display: grid;
    place-items: center;
    border-radius: 3px;
    border: 1px dashed var(--line-strong);
    color: var(--text-faint);
    font-size: 10px;
    cursor: pointer;
  }

  .native input {
    position: absolute;
    inset: 0;
    opacity: 0;
    width: 100%;
    height: 100%;
    cursor: pointer;
  }

  .sides {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 4px;
  }

  .sides label {
    display: flex;
    align-items: center;
    gap: 2px;
    color: var(--text-faint);
    font-size: 10.5px;
  }

  .sides input {
    width: 100%;
    padding: 2px 4px;
  }

  .size {
    display: flex;
    gap: 6px;
  }

  .size .seg {
    flex: 1;
  }

  .size input {
    width: 52px;
  }
</style>
