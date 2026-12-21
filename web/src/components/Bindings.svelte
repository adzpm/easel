<script lang="ts">
  import NumberInput from './NumberInput.svelte';
  import { LEAVES, type Editor } from '../lib/editor.svelte';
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
    if (screen && (verbSources.length || bindings.some((b) => b.action === 'widget'))) out.push({ value: 'widget', label: 'Tell a widget' });
    if (screen && (motionSources.length || bindings.some((b) => b.action === 'animate'))) out.push({ value: 'animate', label: 'Animate' });
    return out;
  });

  // The blocks of the screen with motion: what 'animate' moves.
  const motionSources = $derived(editor.motionSources(scope));
  const ANIMATE: { value: string; label: string; help: string }[] = [
    { value: 'toggle', label: 'Toggle to', help: 'Moves it to the value, or back to its designed value when it is going there: pressed again in flight, it turns round.' },
    { value: 'to', label: 'Move to', help: 'Moves it to the value, from where it is.' },
    { value: 'back', label: 'Move back', help: 'Moves it back to its designed value.' },
  ];
  const REST_AT: { value: '' | 'home' | 'away'; label: string }[] = [
    { value: '', label: 'anywhere' },
    { value: 'home', label: 'at its designed value' },
    { value: 'away', label: 'away from it' },
  ];

  // The widgets of the screen a binding can tell something (start a
  // timer), with what each takes.
  const verbSources = $derived(editor.verbSources(scope));

  /** What a 'widget' binding tells, as the editor names it. */
  function verbOf(b: Binding) {
    return verbSources.find((x) => x.path === b.target && x.verb.name === b.verb);
  }

  let recording = $state<string | null>(null);

  function record(e: KeyboardEvent, b: Binding) {
    if (recording !== b.id) return;
    const k = keystroke(e);
    if (!k) return;
    e.preventDefault();
    e.stopPropagation();
    recording = null;
    if (keysOf(b).includes(k)) return;
    editor.updateBinding(scope, b.id, { keys: [...keysOf(b), k] }, false);
  }

  // The widgets of the screen that have events, with their events, and the
  // blocks with motion, which come to rest: what an event binding can run
  // on.
  const REST = { name: 'rest', label: 'Came to rest', help: 'Its spring came to rest: an exit animation can close an overlay or change screens next. Sent to where it already is, it does not move and this does not fire.' };
  const sources = $derived.by(() => {
    // The design's frame lists them; Play's does not.
    const r = editor.design;
    if (!screen || !('ok' in r)) return [];
    return (r.ok.events ?? []).flatMap((src) => [
      ...(editor.kind(src.kind)?.widget?.events ?? []).map((ev) => ({ path: src.path, label: src.label, event: ev as { name: string; label: string; help?: string; keys?: string[] } })),
      ...(src.motion ? [{ path: src.path, label: src.label, event: REST as { name: string; label: string; help?: string; keys?: string[] } }] : []),
    ]);
  });

  /** The event a binding runs on, as the editor names it. */
  function eventOf(b: Binding) {
    return b.event ? sources.find((x) => x.path === b.event!.path && x.event.name === b.event!.name) : undefined;
  }

  /** The keys of a binding: its own, or those of its event (enter chooses an item). */
  function keysOf(b: Binding): string[] {
    return b.event ? (eventOf(b)?.event.keys ?? []) : (b.keys ?? []);
  }

  function name(b: Binding) {
    return b.name || 'binding';
  }

  /** What a binding does, in a few words. */
  /** The whole row as words, for its title: the panel may cut it. */
  function rowTitle(b: Binding): string {
    let trigger: string;
    if (b.event) {
      const ev = eventOf(b);
      trigger = ev ? `${ev.label}: ${ev.event.label.toLowerCase()}${b.event.at ? ' ' + REST_AT.find((x) => x.value === b.event?.at)?.label : ''}` : '?';
    } else {
      trigger = (b.keys ?? []).map(keyLabel).join(', ');
    }
    return `${b.name || (b.event ? 'Event' : 'Key')} (${trigger}): ${summary(b)}`;
  }

  function summary(b: Binding): string {
    switch (b.action) {
      case 'screen':
        return '→ ' + (editor.doc.screens.find((s) => s.id === b.target)?.name ?? '?');
      case 'overlay': {
        const o = screen?.overlays?.find((x) => x.id === b.target);
        return '⇅ ' + (o ? nodeLabel(editor.doc, o, editor.kind(o.kind)) : '?');
      }
      case 'widget': {
        const v = verbOf(b);
        return v ? `${v.label}: ${v.verb.label.toLowerCase()}${v.verb.value && b.value !== undefined ? ' ' + b.value + v.verb.value.unit : ''}` : '?';
      }
      case 'animate': {
        const m = motionSources.find((x) => x.path === b.target);
        const how = b.verb === 'back' ? 'back' : `${b.verb === 'toggle' ? '⇄' : '→'} ${b.value ?? 0}`;
        return m ? `↝ ${m.label} ${how}` : '?';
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
    return (r.ok.focus ?? []).map((f) => ({ path: f.path, label: f.label, kind: editor.kind(f.kind), overlay: f.overlayId }));
  });

  /** The widget that keeps one of the binding's keys while it has the keyboard, as a hint. */
  function hint(b: Binding): string {
    // What the core says about the binding itself (an event's Start again on
    // a form with nothing to fill in).
    const r = editor.result;
    const said = 'ok' in r ? (r.ok.warnings ?? []).find((w) => w.id === b.id) : undefined;
    if (said) return said.message;
    if (b.event) return '';
    for (const k of b.keys ?? []) {
      const typed = k === 'space' || [...k].length === 1;
      for (const t of takers) {
        const w = t.kind?.widget;
        // A key that toggles an overlay closes it whatever its widgets do.
        if (!w || (b.action === 'overlay' && t.overlay === b.target)) continue;
        // The keys of the widget's events that have bindings (enter
        // chooses a list's item) are its own too.
        const events = bindings.filter((x) => x.event?.path === t.path).flatMap((x) => keysOf(x));
        if ((w.text && typed) || w.keys?.includes(k) || events.includes(k)) {
          return `${keyLabel(k)} goes to ${t.label} while it has the keyboard`;
        }
      }
    }
    return '';
  }
</script>

<ul class="bindings" aria-label={scope === 'app' ? 'App keys' : 'Screen keys'}>
  {#each bindings as b (b.id)}
    {const open = $derived(editor.openBinding === b.id)}
    {const why = $derived(hint(b))}
    <!-- Why this binding cannot leave the screen: another of its event does. -->
    {const leaving = $derived(b.event ? editor.eventRace(scope, b.id, { action: 'quit' }) : '')}
    <li class={['binding', { open }]} data-binding={b.id}>
      <button
        class="row"
        aria-expanded={open}
        aria-label="Edit the binding {name(b)}"
        title={rowTitle(b)}
        onclick={() => (editor.openBinding = open ? null : b.id)}
      >
        <span class="bn">{b.name || (b.event ? 'Event' : 'Key')}</span>
        <span class="ks">
          {#if b.event}
            {const ev = $derived(eventOf(b))}
            <span class="chip ev" title={ev?.event.help}
              >{ev ? `${ev.label}: ${ev.event.label.toLowerCase()}${b.event.at ? ' ' + REST_AT.find((x) => x.value === b.event?.at)?.label : ''}` : '?'}</span
            >
          {:else}
            {#each b.keys ?? [] as k (k)}<span class="chip mono">{keyLabel(k)}</span>{/each}
          {/if}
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
          {#if b.event}
            <select
              aria-label="Event of {name(b)}"
              value={b.event.path + ' ' + b.event.name}
              onchange={(e) => {
                const [path, ev] = e.currentTarget.value.split(' ');
                editor.setBindingEvent(scope, b.id, { path, name: ev });
              }}
            >
              {#each sources as src (src.path + ' ' + src.event.name)}
                <option value={src.path + ' ' + src.event.name}
                  >{src.label}: {src.event.label.toLowerCase()}{src.event.keys?.length ? ` (${src.event.keys.map(keyLabel).join(', ')})` : ''}</option
                >
              {/each}
            </select>
            {#if b.event.name === 'rest'}
              <select
                aria-label="Where {name(b)} fires"
                value={b.event.at ?? ''}
                onchange={(e) => {
                  const at = e.currentTarget.value as '' | 'home' | 'away';
                  editor.setBindingEvent(scope, b.id, { path: b.event!.path, name: 'rest', ...(at ? { at } : {}) });
                }}
              >
                {#each REST_AT as r (r.value)}
                  <option value={r.value}>Came to rest {r.label}</option>
                {/each}
              </select>
            {/if}
          {:else}
          <div class="keys">
            {#each b.keys ?? [] as k (k)}
              <span class="chip mono" data-key={k}
                >{keyLabel(k)}<button
                  class="unkey"
                  aria-label="Remove the key {k} from {name(b)}"
                  disabled={keysOf(b).length === 1}
                  title={keysOf(b).length === 1 ? 'A binding needs a key' : 'Remove'}
                  onclick={() => editor.updateBinding(scope, b.id, { keys: keysOf(b).filter((x) => x !== k) }, false)}>×</button
                ></span
              >
            {/each}
            <button
              class={['ghost add-key', { on: recording === b.id }]}
              aria-label="Add a key to {name(b)}"
              title="Click, then press the key"
              onclick={() => (recording = recording === b.id ? null : b.id)}
              onkeydown={(e) => record(e, b)}
              onblur={() => recording === b.id && (recording = null)}>{recording === b.id ? 'Press a key…' : '+ key'}</button
            >
          </div>
          {/if}
          {#if leaving && !LEAVES[b.action]}
            <p class="hint race">{leaving}</p>
          {/if}
          <div class="line">
            <select aria-label="Action of {name(b)}" value={b.action} onchange={(e) => editor.setBindingAction(scope, b.id, e.currentTarget.value as Action)}>
              {#each actions as a (a.value)}
                <option value={a.value} disabled={!!leaving && !!LEAVES[a.value] && a.value !== b.action} title={LEAVES[a.value] ? leaving : undefined}
                  >{a.label}</option
                >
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
            {:else if b.action === 'widget' && screen}
              <select
                aria-label="What {name(b)} tells"
                value={b.target + ' ' + b.verb}
                onchange={(e) => {
                  const [target, verb] = e.currentTarget.value.split(' ');
                  editor.setBindingVerb(scope, b.id, target, verb);
                }}
              >
                {#each verbSources as v (v.path + ' ' + v.verb.name)}
                  <option value={v.path + ' ' + v.verb.name} title={v.verb.help}>{v.label}: {v.verb.label.toLowerCase()}</option>
                {/each}
              </select>
            {:else if b.action === 'animate' && screen}
              <select aria-label="Block {name(b)} moves" value={b.target} onchange={(e) => editor.updateBinding(scope, b.id, { target: e.currentTarget.value }, false)}>
                {#each motionSources as m (m.path)}
                  <option value={m.path}>{m.label}</option>
                {/each}
              </select>
            {/if}
          </div>
          {#if b.action === 'animate' && screen}
            <div class="line">
              <select aria-label="How {name(b)} moves it" value={b.verb} onchange={(e) => editor.setAnimateVerb(scope, b.id, e.currentTarget.value)}>
                {#each ANIMATE as a (a.value)}
                  <option value={a.value} title={a.help}>{a.label}</option>
                {/each}
              </select>
              {#if b.verb !== 'back'}
                <NumberInput
                  class="num mono"
                  label="Cells {name(b)} moves it to"
                  value={b.value ?? 0}
                  rule={{ what: 'The cells it moves to', min: -1000, max: 1000, whole: true }}
                  onvalue={(v) => editor.updateBinding(scope, b.id, { value: v }, false)}
                /><span class="unit">cells</span>
              {/if}
            </div>
          {:else if b.action === 'widget' && verbOf(b)?.verb.value}
            {const vv = $derived(verbOf(b)!.verb.value!)}
            <div class="line">
              <NumberInput
                class="num mono"
                label="Value of {name(b)}"
                value={b.value ?? vv.default}
                rule={{ what: 'The value', min: vv.min, max: vv.max, whole: true }}
                onvalue={(v) => editor.updateBinding(scope, b.id, { value: v }, false)}
              /><span class="unit">{vv.unit}</span>
            </div>
          {/if}
          {#if !b.event || keysOf(b).length}
          <input
            class="help-text"
            aria-label="Help text of {name(b)}"
            placeholder="Help text (empty: not in the help)"
            value={b.help ?? ''}
            spellcheck="false"
            oninput={(e) => editor.updateBinding(scope, b.id, { help: e.currentTarget.value })}
          />
          {/if}
        </div>
      {/if}
    </li>
  {/each}
</ul>
<div class="adds">
  <button class="ghost add" onclick={() => editor.addBinding(scope)}>+ Key binding</button>
  {#if sources.length}
    <button
      class="ghost add"
      title="Run an action when a widget of the screen tells something (an item chosen, a timer run out, a file selected) or a block's spring comes to rest"
      onclick={() => editor.addEvent(scope)}
      >+ Event</button
    >
  {/if}
</div>

<style>
  .line :global(.num) {
    width: 64px;
  }

  .unit {
    color: var(--text-faint);
    font-size: 11px;
    align-self: center;
  }

  .adds {
    display: flex;
    gap: 6px;
  }

  .chip.ev {
    font-size: 11px;
    max-width: 150px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .bindings {
    list-style: none;
    margin: 0 0 4px;
    padding: 0;
    display: grid;
    /* A row is as wide as the panel: what does not fit ends in an ellipsis. */
    grid-template-columns: minmax(0, 1fr);
    gap: 1px;
  }

  .binding {
    min-width: 0;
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
