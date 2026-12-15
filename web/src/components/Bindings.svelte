<script lang="ts">
  import type { Editor } from '../lib/editor.svelte';
  import type { Action, Binding } from '../lib/types';
  import { keyLabel, keystroke } from '../lib/keys';
  import { nodeLabel } from '../lib/doc';

  /**
   * The key bindings of the app (scope 'app') or of a screen (its ID). Each
   * binding is one line (name, keys, action); a click opens it to edit.
   */
  let { editor, scope }: { editor: Editor; scope: string } = $props();

  const bindings = $derived(editor.bindingsOf(editor.doc, scope) ?? []);
  const screen = $derived(scope === 'app' ? undefined : editor.doc.screens.find((s) => s.id === scope));
  const actions = $derived.by(() => {
    const out: { value: Action; label: string }[] = [
      { value: 'none', label: 'Your code' },
      { value: 'screen', label: 'Show screen' },
      { value: 'back', label: 'Back' },
      { value: 'quit', label: 'Quit' },
      { value: 'focusNext', label: 'Focus next' },
      { value: 'focusPrev', label: 'Focus previous' },
    ];
    if (screen) out.push({ value: 'overlay', label: 'Toggle overlay' });
    return out;
  });

  let recording = $state<string | null>(null);

  function record(e: KeyboardEvent, b: Binding) {
    if (recording !== b.id) return;
    const k = keystroke(e);
    if (!k) return;
    e.preventDefault();
    e.stopPropagation();
    recording = null;
    if (b.keys.includes(k)) return;
    editor.updateBinding(scope, b.id, { keys: [...b.keys, k] }, false);
  }

  function name(b: Binding) {
    return b.name || 'binding';
  }

  /** What a binding does, in a few words. */
  function summary(b: Binding): string {
    switch (b.action) {
      case 'screen':
        return '→ ' + (editor.doc.screens.find((s) => s.id === b.target)?.name ?? '?');
      case 'overlay': {
        const o = screen?.overlays?.find((x) => x.id === b.target);
        return '⇅ ' + (o ? nodeLabel(editor.doc, o, editor.kind(o.kind)) : '?');
      }
      default:
        return actions.find((a) => a.value === b.action)?.label ?? b.action;
    }
  }

  // The widgets of the screen on the canvas that take the keyboard, with
  // the keys each keeps while it has it.
  const takers = $derived.by(() => {
    const r = editor.result;
    if (!('ok' in r) || editor.play) return [];
    return (r.ok.focus ?? []).map((f) => ({ label: f.label, kind: editor.kind(f.kind), overlay: f.overlayId }));
  });

  /** The widget that keeps one of the binding's keys while it has the keyboard, as a hint. */
  function hint(b: Binding): string {
    for (const k of b.keys) {
      const typed = k === 'space' || [...k].length === 1;
      for (const t of takers) {
        const w = t.kind?.widget;
        // A key that toggles an overlay closes it whatever its widgets do.
        if (!w || (b.action === 'overlay' && t.overlay === b.target)) continue;
        if ((w.text && typed) || w.keys?.includes(k)) {
          return `${keyLabel(k)} goes to ${t.label} while it has the keyboard`;
        }
      }
    }
    return '';
  }
</script>

<ul class="bindings" aria-label={scope === 'app' ? 'App keys' : 'Screen keys'}>
  {#each bindings as b (b.id)}
    {@const open = editor.openBinding === b.id}
    {@const why = hint(b)}
    <li class="binding" class:open data-binding={b.id}>
      <button
        class="row"
        aria-expanded={open}
        aria-label="Edit the binding {name(b)}"
        onclick={() => (editor.openBinding = open ? null : b.id)}
      >
        <span class="bn">{b.name || 'Key'}</span>
        <span class="ks">
          {#each b.keys as k (k)}<span class="chip mono">{keyLabel(k)}</span>{/each}
        </span>
        <span class="act">{summary(b)}</span>
      </button>
      {#if why}
        <p class="hint" title="While a widget has the keyboard, it keeps the keys it handles itself; the bindings get the others.">{why}</p>
      {/if}
      {#if open}
        <div class="edit">
          <div class="line">
            <input
              class="bname"
              aria-label="Binding name"
              value={b.name ?? ''}
              placeholder="Name"
              spellcheck="false"
              oninput={(e) => editor.updateBinding(scope, b.id, { name: e.currentTarget.value })}
            />
            <button class="ghost x" aria-label="Remove the binding {name(b)}" title="Remove" onclick={() => editor.removeBinding(scope, b.id)}>×</button>
          </div>
          <div class="keys">
            {#each b.keys as k (k)}
              <span class="chip mono" data-key={k}
                >{keyLabel(k)}<button
                  class="unkey"
                  aria-label="Remove the key {k} from {name(b)}"
                  disabled={b.keys.length === 1}
                  title={b.keys.length === 1 ? 'A binding needs a key' : 'Remove'}
                  onclick={() => editor.updateBinding(scope, b.id, { keys: b.keys.filter((x) => x !== k) }, false)}>×</button
                ></span
              >
            {/each}
            <button
              class="ghost add-key"
              class:on={recording === b.id}
              aria-label="Add a key to {name(b)}"
              title="Click, then press the key"
              onclick={() => (recording = recording === b.id ? null : b.id)}
              onkeydown={(e) => record(e, b)}
              onblur={() => recording === b.id && (recording = null)}>{recording === b.id ? 'Press a key…' : '+ key'}</button
            >
          </div>
          <div class="line">
            <select aria-label="Action of {name(b)}" value={b.action} onchange={(e) => editor.setBindingAction(scope, b.id, e.currentTarget.value as Action)}>
              {#each actions as a (a.value)}
                <option value={a.value}>{a.label}</option>
              {/each}
            </select>
            {#if b.action === 'screen'}
              <select aria-label="Screen {name(b)} shows" value={b.target} onchange={(e) => editor.updateBinding(scope, b.id, { target: e.currentTarget.value }, false)}>
                {#each editor.doc.screens as s (s.id)}
                  <option value={s.id}>{s.name}</option>
                {/each}
              </select>
            {:else if b.action === 'overlay' && screen}
              <select aria-label="Overlay {name(b)} shows" value={b.target} onchange={(e) => editor.updateBinding(scope, b.id, { target: e.currentTarget.value }, false)}>
                {#each screen.overlays ?? [] as o (o.id)}
                  <option value={o.id}>{nodeLabel(editor.doc, o, editor.kind(o.kind))}</option>
                {/each}
              </select>
            {/if}
          </div>
          <input
            class="help-text"
            aria-label="Help text of {name(b)}"
            placeholder="Help text (empty: not in the help)"
            value={b.help ?? ''}
            spellcheck="false"
            oninput={(e) => editor.updateBinding(scope, b.id, { help: e.currentTarget.value })}
          />
        </div>
      {/if}
    </li>
  {/each}
</ul>
<button class="ghost add" onclick={() => editor.addBinding(scope)}>+ Key binding</button>

<style>
  .bindings {
    list-style: none;
    margin: 0 0 4px;
    padding: 0;
    display: grid;
    gap: 1px;
  }

  .binding.open {
    margin: 3px 0;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    background: var(--bg-raised);
  }

  .row {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    min-width: 0;
    padding: 3px 4px;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--text-dim);
    font-size: 12px;
    text-align: left;
  }

  .row:hover {
    background: var(--bg-hover);
    color: var(--text);
  }

  .bn {
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text);
  }

  .ks {
    display: flex;
    gap: 2px;
    flex: none;
  }

  .act {
    margin-left: auto;
    flex: 0 1 auto;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-faint);
    font-size: 11px;
  }

  .hint {
    margin: -1px 0 2px 4px;
    color: var(--text-faint);
    font-size: 10.5px;
    font-style: italic;
  }

  .edit {
    display: grid;
    gap: 4px;
    padding: 2px 6px 6px;
  }

  .line {
    display: flex;
    gap: 4px;
    min-width: 0;
  }

  .line > * {
    min-width: 0;
  }

  .bname {
    flex: 1;
    font-weight: 600;
  }

  .line select {
    flex: 1;
  }

  .x {
    padding: 0 6px;
    color: var(--text-faint);
  }

  .keys {
    display: flex;
    flex-wrap: wrap;
    gap: 3px;
    align-items: center;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 0 5px;
    border: 1px solid var(--line-strong);
    border-radius: 4px;
    background: var(--sunk);
    font-size: 10.5px;
    color: var(--text);
  }

  .edit .chip {
    padding: 1px 2px 1px 6px;
    font-size: 11px;
  }

  .unkey {
    border: 0;
    background: none;
    color: var(--text-faint);
    padding: 0 3px;
    font-size: 11px;
  }

  .unkey:disabled {
    opacity: 0.35;
  }

  .add-key {
    font-size: 11px;
    padding: 1px 6px;
    color: var(--text-faint);
  }

  .add-key.on {
    color: var(--accent-strong);
    border-color: var(--accent-line);
  }

  .help-text {
    font-size: 11.5px;
  }

  .add {
    font-size: 11.5px;
    color: var(--text-dim);
    margin-left: -6px;
  }
</style>
