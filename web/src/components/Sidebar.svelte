<script lang="ts">
  import { fromAction } from 'svelte/attachments';
  import type { Editor } from '../lib/editor.svelte';
  import { MOD, pickFile } from '../lib/files';
  import { instancesOf } from '../lib/doc';
  import Layers from './Layers.svelte';
  import { pressToDrag, type PressToDrag } from './drag';

  let { editor }: { editor: Editor } = $props();

  // The palette, by category: the Lip Gloss blocks, then the Bubbles
  // widgets by what they are for. A Lip Gloss list or table only draws;
  // the widgets of the same name are the ones the user moves through.
  const WIDGETS = ['Input', 'Data', 'Status'];
  const groups = $derived.by(() => {
    const out: { name: string; kinds: typeof editor.core.kinds }[] = [];
    for (const k of editor.core.kinds.filter((x) => x.palette)) {
      const name = WIDGETS.includes(k.category) ? k.category : 'Blocks';
      let g = out.find((x) => x.name === name);
      if (!g) out.push((g = { name, kinds: [] }));
      g.kinds.push(k);
    }
    return out.sort((a, b) => ['Blocks', ...WIDGETS].indexOf(a.name) - ['Blocks', ...WIDGETS].indexOf(b.name));
  });
  const components = $derived(editor.doc.components ?? []);

  async function open() {
    const f = await pickFile('.json,application/json');
    if (f) editor.open(f.text, f.name);
  }
</script>

<aside class="sidebar">
  <header class="brand">
    <span class="mark" aria-hidden="true">▚</span>
    <input
      class="project"
      aria-label="Project name"
      value={editor.doc.name}
      onchange={(e) => editor.setDocName(e.currentTarget.value)}
      spellcheck="false"
    />
    <div class="file">
      <button class="ghost" title="New project" onclick={() => editor.newProject()}>New</button>
      <button class="ghost" title="Open a design ({MOD}O)" onclick={open}>Open</button>
      <button
        class="ghost"
        title="Save the design as JSON ({MOD}S)"
        onclick={() => editor.save()}>Save</button
      >
    </div>
  </header>

  <section class="insert" aria-label="Insert">
    <h2 class="section-title">Insert</h2>
    {#each groups as g, gi (g.name)}
    {#if gi === 1}<h3 class="sub widgets" title="Bubbles: widgets with state, which the screen runs">Widgets · {g.name}</h3>{:else if gi > 1}<h3 class="sub">{g.name}</h3>{/if}
    <div class="tiles">
      {#each g.kinds as k (k.name)}
        <button
          class="tile"
          data-kind={k.name}
          title="{k.description} Drag it onto the canvas, or click to add it to the selection."
          {@attach fromAction(pressToDrag, (): PressToDrag => ({ editor, item: { type: 'new', kind: k.name }, label: k.label, onClick: () => editor.add({ type: 'new', kind: k.name }) }))}
        >
          <span class="glyph mono" aria-hidden="true">{k.icon}</span>
          <span>{k.label}</span>
        </button>
      {/each}
    </div>
    {/each}
  </section>

  <section class="components" aria-label="Components">
    <h2 class="section-title">Components</h2>
    {#if components.length === 0}
      <p class="hint">Select a block and press <span class="kbd">⌥{MOD}K</span> to reuse it on other screens.</p>
    {:else}
      <ul>
        {#each components as c (c.id)}
          {const uses = $derived(instancesOf(editor.doc, c.id).length)}
          <li class={{ current: editor.target.type === 'component' && editor.target.id === c.id }}>
            <button
              class="comp"
              data-component={c.id}
              title="Drag to place it. Click to edit it: every copy follows."
              {@attach fromAction(pressToDrag, (): PressToDrag => ({ editor, item: { type: 'instance', component: c.id }, label: c.name, onClick: () => editor.show({ type: 'component', id: c.id }) }))}
            >
              <span class="glyph mono" aria-hidden="true">◇</span>
              <span class="name">{c.name}</span>
              <span class="uses">{uses}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <Layers {editor} />
</aside>

<style>
  .sidebar {
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-right: 1px solid var(--line);
    background: var(--bg);
  }

  .brand {
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: center;
    gap: 4px 8px;
    padding: 12px 12px 10px;
    border-bottom: 1px solid var(--line);
  }

  .mark {
    color: var(--accent);
    font-family: var(--mono);
    font-size: 15px;
    line-height: 1;
  }

  .project {
    background: none;
    border: 1px solid transparent;
    font-weight: 600;
    font-size: 13px;
    padding: 2px 4px;
  }

  .project:hover {
    border-color: var(--line);
  }

  .file {
    grid-column: 2;
    display: flex;
    gap: 2px;
    margin-left: -2px;
  }

  .file .ghost {
    font-size: 11.5px;
    color: var(--text-faint);
    padding: 1px 5px;
  }

  section {
    padding: 10px 12px 12px;
    border-bottom: 1px solid var(--line);
  }

  h2 {
    margin: 0 0 8px;
  }

  .sub {
    margin: 10px 0 6px;
    font-size: 10.5px;
    font-weight: 500;
    color: var(--text-faint);
  }

  .tiles {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 4px;
  }

  .tile,
  .comp {
    display: flex;
    align-items: center;
    gap: 7px;
    width: 100%;
    padding: 5px 7px;
    background: var(--bg-raised);
    border: 1px solid var(--line);
    border-radius: var(--radius);
    color: var(--text-dim);
    text-align: left;
    touch-action: none;
    user-select: none;
  }

  .tile:hover,
  .comp:hover {
    color: var(--text);
    border-color: var(--line-strong);
    background: var(--bg-hover);
  }

  .glyph {
    width: 14px;
    text-align: center;
    color: var(--accent);
    font-size: 12px;
  }

  .components ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 4px;
  }

  .components li.current .comp {
    border-color: var(--accent-line);
    color: var(--text);
  }

  .comp .name {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .uses {
    font-family: var(--mono);
    font-size: 10.5px;
    color: var(--text-faint);
  }

  .hint {
    margin: 0;
    color: var(--text-faint);
    font-size: 11.5px;
  }
</style>
