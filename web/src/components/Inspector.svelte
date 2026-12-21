<script lang="ts">
  import type { Editor } from '../lib/editor.svelte';
  import type { ListItem, PropSpec, PropValue } from '../lib/types';
  import { instancesOf, nodeLabel } from '../lib/doc';
  import { MOD } from '../lib/files';
  import Field from './Field.svelte';
  import Bindings from './Bindings.svelte';
  import MotionGroup from './MotionGroup.svelte';

  let { editor }: { editor: Editor } = $props();

  let showKeys = $state(false);
  let showAppKeys = $state(false);

  function usedText(n: number): string {
    return n === 0 ? 'Not used yet' : n === 1 ? 'Used once' : `Used ${n} times`;
  }
  let moduleError = $state('');

  const GROUP_ORDER = ['Content', 'Form', 'Group', 'Field', 'Options', 'Checks', 'Component', 'Colors', 'Cursor', 'Focus', 'Layout', 'Spacing', 'Border', 'Style', 'Overlay'];
  const FLAG_GLYPHS: Record<string, string> = {
    bold: 'B',
    italic: 'I',
    underline: 'U',
    strikethrough: 'S',
    faint: 'F',
    reverse: 'R',
    blink: 'K',
  };

  const place = $derived(editor.selected);
  const kind = $derived(place ? editor.kind(place.node.kind) : undefined);
  const allWarnings = $derived.by(() => {
    const r = editor.result;
    if (!place || !('ok' in r)) return [];
    return (r.ok.warnings ?? []).filter((w) => w.id === place.node.id);
  });
  // Warnings about a prop show under its field; the others at the top.
  const warnings = $derived(allWarnings.filter((w) => !w.prop).map((w) => w.message));
  const propWarnings = (name: string) => allWarnings.filter((w) => w.prop === name).map((w) => w.message);
  // The name the export gives a form field's value.
  const goName = $derived.by(() => {
    const r = editor.result;
    if (!place || !('ok' in r)) return undefined;
    return r.ok.goNames?.[place.node.id];
  });
  const box = $derived.by(() => {
    const r = editor.result;
    if (!place || !('ok' in r)) return undefined;
    return r.ok.boxes.find((b) => b.id === place.node.id);
  });

  const groups = $derived.by(() => {
    if (!kind || !place) return [];
    const out: { name: string; specs: PropSpec[] }[] = [];
    for (const spec of kind.props) {
      if (spec.scope === 'overlay' && !place.overlay) continue;
      // A prop that does nothing with the others as they are (a form's rows
      // in a layout without rows) is not shown; its value is kept.
      if (spec.when) {
        const other = kind.props.find((p) => p.name === spec.when!.prop);
        const v = (place.node.props?.[spec.when.prop] ?? other?.default) as string;
        if (!spec.when.values.includes(v)) continue;
      }
      let g = out.find((x) => x.name === spec.group);
      if (!g) out.push((g = { name: spec.group, specs: [] }));
      g.specs.push(spec);
    }
    return out.sort((a, b) => GROUP_ORDER.indexOf(a.name) - GROUP_ORDER.indexOf(b.name));
  });

  function valueOf(spec: PropSpec): PropValue {
    return (place?.node.props?.[spec.name] as PropValue | undefined) ?? spec.default;
  }

  function change(spec: PropSpec, v: PropValue, typing?: string) {
    if (!place) return;
    const isDefault = JSON.stringify(v) === JSON.stringify(spec.default);
    editor.setProp(place.node.id, spec.name, isDefault ? undefined : v, typing);
  }

  // The first field of the Content group takes focus on request
  // (double-click on the canvas).
  let focusContent = $state(false);
  $effect(() => {
    if (editor.focusProp === 'content') {
      focusContent = true;
      editor.focusProp = null;
      queueMicrotask(() => (focusContent = false));
    }
  });

  const comps = $derived((editor.doc.components ?? []).map((c) => ({ id: c.id, name: c.name })));
  const instanceOf = $derived(
    place?.node.kind === 'instance' ? editor.doc.components?.find((c) => c.id === place.node.props?.component) : undefined,
  );
  const screen = $derived.by(() => {
    const t = editor.target;
    return t.type === 'screen' ? editor.doc.screens.find((s) => s.id === t.id) : undefined;
  });
  const component = $derived.by(() => {
    const t = editor.target;
    return t.type === 'component' ? editor.doc.components?.find((c) => c.id === t.id) : undefined;
  });
  // The focus order of the design, shown while playing too (the widget
  // that has the keyboard is marked).
  const focusOrder = $derived.by(() => {
    const r = editor.design;
    return 'ok' in r ? (r.ok.focus ?? []) : [];
  });
  const playing = $derived(editor.play && editor.target.type === 'screen' && editor.play.frame.screen === editor.target.id ? editor.play.frame.focus : null);

  // A form's groups and a group's fields are its parts: listed here, added
  // here. A part is placed in its owner only.
  const parts = $derived(kind?.owns ? editor.partsOf(kind.name) : []);
  const isPart = $derived(!!kind?.parents?.length);
  const owner = $derived(isPart && place?.parent ? place.parent : undefined);
  let partPick = $state('');
  // A block can move unless it is a part of a widget (a form's field) or
  // in a viewport's content, which is laid out once for its width.
  const canMove = $derived(!!place && !isPart && !editor.inViewportContent(place.node.id));
</script>

<aside class="inspector" aria-label="Properties">
  {#if place && kind}
    <header>
      <div class="title">
        <span class="icon mono" aria-hidden="true">{kind.icon}</span>
        <input
          class="name"
          aria-label="Name"
          value={place.node.name ?? ''}
          placeholder={nodeLabel(editor.doc, { ...place.node, name: undefined }, kind)}
          spellcheck="false"
          oninput={(e) => editor.rename(place.node.id, e.currentTarget.value, true)}
        />
      </div>
      <p class="kind">
        {kind.label}{#if place.root}<span> · root</span>{/if}{#if place.overlay}<span> · overlay</span>{/if}
        {#if box}<span class="mono dim">{box.w}×{box.h}</span>{/if}
      </p>
      <div class="actions">
        {#if place.list && !isPart}
          <button class="ghost" title="Wrap in a column ({MOD}G), or a row (⌥{MOD}G)" onclick={() => editor.wrap('column')}>Wrap</button>
        {/if}
        {#if kind.container && place.list}
          <button class="ghost" title="Replace it by its children (⇧{MOD}G)" onclick={() => editor.unwrap()}>Unwrap</button>
        {/if}
        {#if place.node.kind === 'instance'}
          <button class="ghost" title="Edit the component: every copy follows" onclick={() => editor.show({ type: 'component', id: String(place.node.props?.component) })}
            >Edit component</button
          >
          <button class="ghost" title="Turn it into plain blocks (⌥{MOD}B)" onclick={() => editor.detach()}>Detach</button>
        {:else if place.list && !place.component && !isPart}
          <button class="ghost" title="Make a reusable component of it (⌥{MOD}K)" onclick={() => editor.makeComponent()}>Component</button>
        {/if}
        {#if place.list}
          <button class="ghost" title="Duplicate ({MOD}D)" onclick={() => editor.duplicate()}>Duplicate</button>
          <button class="ghost danger" title="Delete (⌫)" onclick={() => editor.deleteSelection()}>Delete</button>
        {/if}
      </div>
      {#each warnings as w, i (i)}
        <p class="warning">{w}</p>
      {/each}
    </header>

    <div class="groups">
      {#if parts.length}
        {const word = $derived(parts.length === 1 ? parts[0].label + 's' : 'Fields')}
        <section class="group parts" aria-label={word}>
          <h3 class="section-title">{word}</h3>
          <ol class="part-list">
            {#each place.node.children ?? [] as c (c.id)}
              {const ck = $derived(editor.kind(c.kind))}
              <li>
                <button class="ghost part" onclick={() => editor.select(c.id)}
                  ><span class="icon mono" aria-hidden="true">{ck?.icon}</span>{nodeLabel(editor.doc, c, ck)}<span class="dim">{ck?.label}</span></button
                >
              </li>
            {/each}
          </ol>
          {#if parts.length === 1}
            <button class="ghost add-part" onclick={() => editor.addPart(place.node.id, parts[0].name)}>+ {parts[0].label}</button>
          {:else}
            <select
              class="add-part"
              aria-label="Add a field"
              bind:value={partPick}
              onchange={() => {
                if (partPick) editor.addPart(place.node.id, partPick);
                partPick = '';
              }}
            >
              <option value="">+ Field…</option>
              {#each parts as k (k.name)}
                <option value={k.name}>{k.label}</option>
              {/each}
            </select>
          {/if}
        </section>
      {/if}
      {#if owner}
        <p class="note">
          {kind.label} of <button class="link" onclick={() => editor.select(owner.id)}>{nodeLabel(editor.doc, owner, editor.kind(owner.kind))}</button>. Drag it in the layers to
          move it.
        </p>
        {#if goName}
          <p class="note" data-testid="go-name">
            In Go: <code>values.{goName}</code>{#if !place.node.name}, from its title; a layer name of its own names it instead{/if}.
          </p>
        {/if}
      {/if}
      {#if instanceOf}
        <p class="note">
          A copy of <strong>{instanceOf.name}</strong>. Its blocks and sizes come from the component; edit the component to change every copy.
        </p>
      {/if}
      {#each groups as g (g.name)}
        {const flags = $derived(g.name === 'Style' ? g.specs.filter((s) => s.type === 'bool') : [])}
        <section class="group">
          <h3 class="section-title">{g.name}</h3>
          {#each g.specs.filter((s) => !flags.includes(s)) as spec, i (spec.name)}
            <div class={['row', { wide: spec.type === 'text' || spec.type === 'sides' || spec.type === 'list' }]} title={spec.help}>
              <label for="prop-{spec.name}">{spec.label}</label>
              <div class="control">
                <Field
                  {spec}
                  value={valueOf(spec)}
                  onchange={(v, typing) => change(spec, v, typing)}
                  components={comps}
                  autofocus={focusContent && g.name === 'Content' && i === 0}
                  columns={spec.follows ? (valueOf(kind.props.find((p) => p.name === spec.follows)!) as ListItem[]) : undefined}
                />
                {#each propWarnings(spec.name) as w, j (j)}
                  <p class="field-warning" role="note">{w}</p>
                {/each}
              </div>
            </div>
          {/each}
          {#if flags.length}
            <div class="flags" role="group" aria-label="Text attributes">
              {#each flags as f (f.name)}
                <button
                  class="flag flag-{f.name}"
                  aria-pressed={!!valueOf(f)}
                  title={f.label}
                  onclick={() => change(f, !valueOf(f))}>{FLAG_GLYPHS[f.name] ?? f.label[0]}</button
                >
              {/each}
            </div>
          {/if}
        </section>
      {/each}
      {#if canMove && place}
        <MotionGroup {editor} node={place.node} {kind} />
      {/if}
    </div>
  {:else}
    <div class="groups">
      {#if screen}
        <section class="group">
          <h3 class="section-title">Screen</h3>
          <div class="row">
            <label for="screen-name">Name</label>
            <input id="screen-name" value={screen.name} onchange={(e) => editor.renameTarget(screen.id, e.currentTarget.value)} />
          </div>
          <button class="ghost danger" onclick={() => editor.deleteTarget()} disabled={editor.doc.screens.length === 1}>Delete screen</button>
        </section>
        <section class="group" aria-label="Screen keys">
          <h3 class="section-title" title="Key bindings of this screen. A help widget lists those with a help text.">Screen keys</h3>
          <Bindings {editor} scope={screen.id} />
        </section>
        {#if focusOrder.length}
          <section class="group" aria-label="Focus order">
            <h3 class="section-title">Focus order</h3>
            <ol class="focus-order">
              {#each focusOrder as f, i (f.path)}
                <li data-focus={f.path} class={{ hidden: f.hidden, current: playing === f.path }} aria-current={playing === f.path ? 'true' : undefined}>
                  <span class="n mono">{i + 1}</span>
                  <span class="flabel" title={f.overlay ? `In the overlay ${f.overlay}${f.hidden ? ', hidden at start: it takes the keyboard once shown' : ''}` : undefined}
                    >{f.label}{#if f.overlay}<span class="in">&nbsp;· {f.overlay}{f.hidden ? ' (hidden)' : ''}</span>{/if}</span
                  >
                  <button class="ghost" aria-label="Move {f.label} up the focus order" disabled={i === 0 || !!editor.play} onclick={() => editor.moveFocus(f.path, -1)}>↑</button>
                  <button
                    class="ghost"
                    aria-label="Move {f.label} down the focus order"
                    disabled={i === focusOrder.length - 1 || !!editor.play}
                    onclick={() => editor.moveFocus(f.path, 1)}>↓</button
                  >
                </li>
              {/each}
            </ol>
            <p class="note">{editor.play ? 'Playing: the marked one has the keyboard.' : 'The first one shown has the keyboard at start.'}</p>
          </section>
        {/if}
      {:else if component}
        <section class="group">
          <h3 class="section-title">Component</h3>
          <div class="row">
            <label for="comp-name">Name</label>
            <input id="comp-name" value={component.name} onchange={(e) => editor.renameTarget(component.id, e.currentTarget.value)} />
          </div>
          <p class="note">
            {usedText(instancesOf(editor.doc, component.id).length)}. It becomes a Go function in components.go, or a model type when it
            holds widgets.
          </p>
          <div class="actions">
            <button class="ghost" onclick={() => editor.show({ type: 'screen', id: editor.doc.screens[0].id })}>Back to screens</button>
            <button class="ghost danger" onclick={() => editor.deleteTarget()}>Delete component</button>
          </div>
        </section>
      {/if}
      <section class="group">
        <h3 class="section-title">Project</h3>
        <div class="row">
          <label for="doc-name">Name</label>
          <input id="doc-name" value={editor.doc.name} onchange={(e) => editor.setDocName(e.currentTarget.value)} />
        </div>
        <div class="row">
          <label for="doc-module">Go module</label>
          <input
            id="doc-module"
            class={['mono', { invalid: !!moduleError }]}
            placeholder="from the name"
            value={editor.doc.module ?? ''}
            spellcheck="false"
            aria-invalid={!!moduleError}
            aria-describedby={moduleError ? 'module-error' : undefined}
            oninput={(e) => (moduleError = editor.checkModule(e.currentTarget.value))}
            onchange={(e) => {
              moduleError = editor.checkModule(e.currentTarget.value);
              if (!moduleError) editor.setModule(e.currentTarget.value);
            }}
          />
        </div>
        {#if moduleError}
          <p class="field-error" id="module-error" role="alert">{moduleError}. The export keeps the last valid module.</p>
        {/if}
      </section>
      <section class="group app-keys" aria-label="App keys">
        <button class="ghost disclose" aria-expanded={showAppKeys} onclick={() => (showAppKeys = !showAppKeys)} title="Key bindings that work on every screen">
          <span class="caret" aria-hidden="true">{showAppKeys ? '▾' : '▸'}</span> App keys
          <span class="count">{(editor.doc.keys ?? []).length}</span>
        </button>
        {#if showAppKeys}
          <Bindings {editor} scope="app" />
        {/if}
      </section>
      <section class="group keys">
        <button class="ghost help" aria-expanded={showKeys} onclick={() => (showKeys = !showKeys)} title="Keyboard shortcuts">
          <span class="q" aria-hidden="true">?</span> Keyboard shortcuts
        </button>
        {#if showKeys}
        <dl>
          <dt>↑ ↓ ← →</dt><dd>move through the layers</dd>
          <dt>⌥↑ ⌥↓</dt><dd>reorder</dd>
          <dt>Enter</dt><dd>rename</dd>
          <dt>{MOD}C {MOD}X {MOD}V</dt><dd>copy, cut, paste</dd>
          <dt>{MOD}D ⌫</dt><dd>duplicate, delete</dd>
          <dt>{MOD}Z ⇧{MOD}Z</dt><dd>undo, redo</dd>
          <dt>{MOD}G ⇧{MOD}G</dt><dd>wrap, unwrap</dd>
          <dt>⌥{MOD}K ⌥{MOD}B</dt><dd>component, detach</dd>
          <dt>{MOD}S {MOD}O {MOD}E</dt><dd>save, open, export</dd>
        </dl>
        {/if}
      </section>
    </div>
  {/if}
</aside>

<style>
  .inspector {
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-left: 1px solid var(--line);
    background: var(--bg);
  }

  header {
    padding: 12px 14px 10px;
    border-bottom: 1px solid var(--line);
  }

  .title {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .icon {
    color: var(--accent);
    width: 16px;
    text-align: center;
  }

  .name {
    flex: 1;
    font-weight: 600;
    font-size: 13px;
    background: none;
    border-color: transparent;
    padding: 2px 4px;
  }

  .name:hover {
    border-color: var(--line);
  }

  .kind {
    margin: 2px 0 8px 22px;
    color: var(--text-faint);
    font-size: 11.5px;
    display: flex;
    gap: 6px;
  }

  .dim {
    margin-left: auto;
    color: var(--text-faint);
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 2px;
    margin-left: 16px;
  }

  .actions .ghost {
    font-size: 11.5px;
  }

  .danger:hover {
    color: var(--danger);
  }

  .field-warning {
    margin: 3px 0 0;
    color: var(--warn);
    font-size: 11px;
    line-height: 1.35;
  }

  .warning {
    margin: 8px 0 0;
    padding: 6px 8px;
    border-radius: 4px;
    border: 1px solid rgba(231, 182, 92, 0.3);
    color: var(--warn);
    font-size: 11.5px;
  }

  .groups {
    flex: 1;
    overflow: auto;
    padding-bottom: 24px;
  }

  .group {
    padding: 10px 14px 12px;
    border-bottom: 1px solid var(--line);
  }

  h3 {
    margin: 0 0 8px;
  }

  .row {
    display: grid;
    grid-template-columns: 84px minmax(0, 1fr);
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
  }

  .row.wide {
    grid-template-columns: minmax(0, 1fr);
    gap: 4px;
  }

  .row label {
    color: var(--text-dim);
    font-size: 11.5px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .row > input {
    width: 100%;
  }

  .flags {
    display: flex;
    gap: 3px;
  }

  .flag {
    width: 26px;
    height: 24px;
    border: 1px solid var(--line);
    border-radius: 4px;
    background: var(--sunk);
    color: var(--text-faint);
    font-family: var(--mono);
    font-size: 11.5px;
  }

  .flag:hover {
    color: var(--text);
  }

  .flag[aria-pressed='true'] {
    border-color: var(--accent-line);
    background: var(--accent-soft);
    color: var(--accent-strong);
  }

  .flag-bold {
    font-weight: 700;
  }

  .flag-italic {
    font-style: italic;
  }

  .flag-underline {
    text-decoration: underline;
  }

  .flag-strikethrough {
    text-decoration: line-through;
  }

  .flag-faint {
    opacity: 0.6;
  }

  .part-list {
    list-style: none;
    margin: 0 0 6px;
    padding: 0;
  }

  .part {
    width: 100%;
    display: flex;
    gap: 6px;
    align-items: center;
    padding: 3px 4px;
    text-align: left;
    font-size: 12px;
  }

  .part .icon {
    width: 16px;
    color: var(--text-faint);
  }

  .part .dim {
    margin-left: auto;
  }

  .add-part {
    font-size: 12px;
  }

  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    font: inherit;
    cursor: pointer;
  }

  .note {
    margin: 4px 0 10px;
    color: var(--text-faint);
    font-size: 11.5px;
  }

  .groups > .note {
    padding: 10px 14px 0;
  }


  .keys {
    border-bottom: 0;
  }

  .focus-order {
    list-style: none;
    margin: 0 0 6px;
    padding: 0;
    display: grid;
    gap: 2px;
  }

  .focus-order li {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
  }

  .focus-order li.current .flabel {
    color: var(--accent);
  }

  .focus-order li.current .n {
    color: var(--accent);
  }

  .focus-order li.hidden .flabel {
    color: var(--text-faint);
  }

  .focus-order .in {
    color: var(--text-faint);
    font-size: 11px;
  }

  .app-keys {
    padding-top: 6px;
    padding-bottom: 6px;
  }

  .disclose {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    margin-left: -6px;
    font-size: 11.5px;
    color: var(--text-dim);
  }

  .disclose .caret {
    width: 10px;
    color: var(--text-faint);
  }

  .disclose .count {
    margin-left: auto;
    font-family: var(--mono);
    font-size: 10.5px;
    color: var(--text-faint);
  }

  .focus-order .n {
    width: 16px;
    color: var(--text-faint);
    font-size: 10.5px;
  }

  .focus-order .flabel {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .focus-order .ghost {
    padding: 0 5px;
    color: var(--text-faint);
  }

  .help {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-left: -6px;
    font-size: 11.5px;
    color: var(--text-faint);
  }

  .q {
    display: inline-grid;
    place-items: center;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    border: 1px solid var(--line-strong);
    font-size: 10px;
  }

  .field-error {
    margin: -2px 0 8px 92px;
    color: var(--danger);
    font-size: 11px;
  }

  input.invalid {
    border-color: var(--danger);
  }

  .keys dl {
    margin-top: 8px !important;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 3px 10px;
    margin: 0;
    font-size: 11.5px;
  }

  .keys dt {
    font-size: 11px;
    color: var(--text-dim);
  }

  .keys dd {
    margin: 0;
    color: var(--text-faint);
  }
</style>
