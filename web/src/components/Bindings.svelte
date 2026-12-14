<script lang="ts">
  import type { Editor } from '../lib/editor.svelte';
  import type { Action, Binding } from '../lib/types';
  import { keyLabel, keystroke } from '../lib/keys';
  import { nodeLabel } from '../lib/doc';

  /** The key bindings of the app (scope 'app') or of a screen (its ID). */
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
</script>

<ul class="bindings" aria-label={scope === 'app' ? 'App keys' : 'Screen keys'}>
  {#each bindings as b (b.id)}
    <li class="binding" data-binding={b.id}>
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
        <span class="mini">Does</span>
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
      <div class="line">
        <span class="mini">Help</span>
        <input
          class="help-text"
          aria-label="Help text of {name(b)}"
          placeholder="not in the help"
          value={b.help ?? ''}
          spellcheck="false"
          oninput={(e) => editor.updateBinding(scope, b.id, { help: e.currentTarget.value })}
        />
      </div>
    </li>
  {/each}
</ul>
<button class="ghost add" onclick={() => editor.addBinding(scope)}>+ Key binding</button>

<style>
  .bindings {
    list-style: none;
    margin: 0 0 6px;
    padding: 0;
    display: grid;
    gap: 6px;
  }

  .binding {
    display: grid;
    gap: 4px;
    padding: 6px;
    border: 1px solid var(--line);
    border-radius: var(--radius);
    background: var(--bg-raised);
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
    padding: 1px 2px 1px 6px;
    border: 1px solid var(--line-strong);
    border-radius: 4px;
    background: var(--sunk);
    font-size: 11px;
    color: var(--text);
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
    flex: 1;
    font-size: 11.5px;
  }

  .mini {
    flex: none;
    width: 30px;
    align-self: center;
    font-size: 10.5px;
    color: var(--text-faint);
  }

  .add {
    font-size: 11.5px;
    color: var(--text-dim);
    margin-left: -6px;
  }
</style>
