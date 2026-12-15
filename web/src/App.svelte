<script lang="ts">
  import { onMount } from 'svelte';
  import { AssetError, Core } from './lib/core';
  import { Editor } from './lib/editor.svelte';
  import { download, pickFile } from './lib/files';
  import { refusals } from './lib/numbers';
  import Sidebar from './components/Sidebar.svelte';
  import Workspace from './components/Workspace.svelte';
  import Inspector from './components/Inspector.svelte';
  import Recovery from './components/Recovery.svelte';

  let editor = $state<Editor | null>(null);
  let failure = $state<string | null>(null);
  // Set when the page asks for files a deploy removed: easel was updated.
  let updated = $state(false);

  onMount(() => void start());

  /** Loads the core and makes the editor; Retry runs it again. */
  async function start() {
    failure = null;
    try {
      const [core] = await Promise.all([
        Core.load(),
        document.fonts.load('14px "JetBrains Mono"'),
        document.fonts.load('bold 14px "JetBrains Mono"'),
        document.fonts.load('italic 14px "JetBrains Mono"'),
        document.fonts.load('italic bold 14px "JetBrains Mono"'),
      ]);
      editor = new Editor(core);
      const e = editor;
      refusals.say = (text) => e.say(text, 'error');
    } catch (e) {
      // Only easel's own messages are shown: any other error (a script of
      // the page that failed) is said in plain words.
      failure = e instanceof AssetError ? e.message : 'the page did not load whole';
      if (!(e instanceof AssetError)) console.error(e);
      updated = e instanceof AssetError && e.updated;
    }
  }

  function inField(t: EventTarget | null): boolean {
    const el = t as HTMLElement | null;
    return !!el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);
  }

  /** Focus is on a control of the properties panel (a radio, a switch…). */
  function inPanel(t: EventTarget | null): boolean {
    const el = t as HTMLElement | null;
    return !!el?.closest?.('.inspector, .sheet, .recovery, .banner');
  }

  function onButton(t: EventTarget | null): boolean {
    const el = t as HTMLElement | null;
    return !!el && (el.tagName === 'BUTTON' || el.getAttribute?.('role') === 'button');
  }

  async function openFile(ed: Editor) {
    const f = await pickFile('.json,application/json');
    if (f) ed.open(f.text, f.name);
  }

  function onKey(e: KeyboardEvent) {
    const ed = editor;
    if (!ed) return;
    const mod = e.metaKey || e.ctrlKey;
    const code = e.code;
    // These work everywhere, even while typing in a field.
    if (mod && code === 'KeyS') {
      e.preventDefault();
      download(ed.fileName(), ed.serialize(), 'application/json');
      ed.say('Saved ' + ed.fileName());
      return;
    }
    if (mod && code === 'KeyO') {
      e.preventDefault();
      void openFile(ed);
      return;
    }
    if (mod && code === 'KeyE') {
      e.preventDefault();
      ed.exportOpen = !ed.exportOpen;
      return;
    }
    if (mod && code === 'Period') {
      e.preventDefault();
      if (ed.play) ed.stopPlay();
      else ed.startPlay();
      return;
    }
    if (ed.recovery) return;
    // While playing, the canvas has the keys; the editor's shortcuts wait.
    if (ed.play) return;
    if (inField(e.target) || inPanel(e.target)) {
      // The control has the keys: Backspace on a focused radio must not
      // delete the selected block.
      if (e.key === 'Escape') {
        if (ed.exportOpen && (e.target as HTMLElement).closest?.('.sheet')) ed.exportOpen = false;
        else (e.target as HTMLElement).blur();
      }
      return;
    }
    // A focused button keeps Enter and Space for itself.
    if (onButton(e.target) && (e.key === 'Enter' || e.key === ' ')) return;
    if (mod && (code === 'Equal' || code === 'Minus' || code === 'Digit0')) {
      e.preventDefault();
      ed.zoom = code === 'Digit0' ? 1 : Math.max(0.5, Math.min(2.5, ed.zoom + (code === 'Equal' ? 0.125 : -0.125)));
      return;
    }
    if (mod && code === 'KeyZ') {
      e.preventDefault();
      if (e.shiftKey) ed.redo();
      else ed.undo();
      return;
    }
    if (mod && code === 'KeyY') {
      e.preventDefault();
      ed.redo();
      return;
    }
    if (mod && code === 'KeyC') {
      e.preventDefault();
      void ed.copy();
      return;
    }
    if (mod && code === 'KeyX') {
      e.preventDefault();
      void ed.copy(true);
      return;
    }
    if (mod && code === 'KeyV') {
      e.preventDefault();
      void ed.paste();
      return;
    }
    if (mod && code === 'KeyD') {
      e.preventDefault();
      ed.duplicate();
      return;
    }
    if (mod && code === 'KeyG') {
      e.preventDefault();
      if (e.shiftKey) ed.unwrap();
      else ed.wrap(e.altKey ? 'row' : 'column');
      return;
    }
    if (mod && e.altKey && code === 'KeyK') {
      e.preventDefault();
      ed.makeComponent();
      return;
    }
    if (mod && e.altKey && code === 'KeyB') {
      e.preventDefault();
      ed.detach();
      return;
    }
    if (mod) return;
    switch (e.key) {
      case 'Delete':
      case 'Backspace':
        e.preventDefault();
        ed.deleteSelection();
        break;
      case 'ArrowUp':
        e.preventDefault();
        if (e.altKey) ed.reorder(-1);
        else ed.moveSelection('up');
        break;
      case 'ArrowDown':
        e.preventDefault();
        if (e.altKey) ed.reorder(1);
        else ed.moveSelection('down');
        break;
      case 'ArrowLeft':
        e.preventDefault();
        ed.moveSelection('out');
        break;
      case 'ArrowRight':
        e.preventDefault();
        ed.moveSelection('in');
        break;
      case 'Enter':
        if (ed.selection) {
          e.preventDefault();
          ed.renaming = ed.selection;
        }
        break;
      case 'Escape':
        if (ed.exportOpen) ed.exportOpen = false;
        else if (ed.drag) {
          ed.drag = null;
          ed.drop = null;
        } else if (ed.selected?.parent) ed.select(ed.selected.parent.id);
        else ed.select(null);
        break;
    }
  }

  function onPointerMove(e: PointerEvent) {
    const ed = editor;
    if (!ed?.drag) return;
    ed.drag.x = e.clientX;
    ed.drag.y = e.clientY;
    ed.drop = ed.findDrop(e.clientX, e.clientY);
  }

  function onPointerUp() {
    const ed = editor;
    if (!ed?.drag) return;
    const { item } = ed.drag;
    const drop = ed.drop;
    ed.drag = null;
    ed.drop = null;
    if (drop?.refused) ed.say(drop.refused, 'error');
    else if (drop) ed.add(item, drop);
  }
</script>

<!-- A message goes away with the next action. -->
<svelte:window
  onkeydowncapture={(e) => {
    if (editor && !['Shift', 'Meta', 'Control', 'Alt'].includes(e.key)) editor.status = null;
  }}
  onpointerdowncapture={() => editor && (editor.status = null)}
  onkeydown={onKey}
  onpointermove={onPointerMove}
  onpointerup={onPointerUp}
/>

{#if editor?.recovery}
  <Recovery {editor} />
{:else if editor}
  <main class="app" class:dragging={!!editor.drag}>
    <Sidebar {editor} />
    <Workspace {editor} />
    <Inspector {editor} />
  </main>
  {#if editor.drag}
    <div class="ghost-chip" style="left: {editor.drag.x + 12}px; top: {editor.drag.y + 10}px">{editor.drag.label}</div>
  {/if}
{:else if updated}
  <div class="splash" role="alert">
    <p class="updated">easel was updated while this page was open.</p>
    <p>Your project is saved in this browser. Reload to get the new version.</p>
    <button class="primary" onclick={() => location.reload()}>Reload</button>
  </div>
{:else if failure}
  <div class="splash error" role="alert">
    <p>easel could not start: {failure}.</p>
    <p>Your project is saved in this browser.</p>
    <div class="actions">
      <button class="primary" onclick={() => void start()}>Retry</button>
      <button class="ghost" onclick={() => location.reload()}>Reload</button>
    </div>
  </div>
{:else}
  <div class="splash"><span class="mono">easel</span><span class="dots">loading the core…</span></div>
{/if}

<style>
  .app {
    display: grid;
    grid-template-columns: 256px minmax(0, 1fr) 296px;
    height: 100vh;
  }

  .app.dragging {
    cursor: grabbing;
    user-select: none;
  }

  .splash {
    height: 100vh;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    color: var(--text-faint);
  }

  .splash .mono {
    color: var(--accent);
    font-size: 15px;
  }

  .splash .updated {
    color: var(--text);
    font-size: 15px;
  }

  .splash.error p:first-child {
    color: var(--danger);
  }

  .splash .actions {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }

  .ghost-chip {
    position: fixed;
    z-index: 100;
    pointer-events: none;
    padding: 3px 8px;
    border-radius: 4px;
    background: var(--accent);
    color: #15121f;
    font-size: 11.5px;
    font-weight: 600;
    box-shadow: 0 4px 14px rgba(0, 0, 0, 0.45);
  }
</style>
