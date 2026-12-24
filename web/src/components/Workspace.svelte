<script lang="ts">
  import { fromAction } from 'svelte/attachments';
  import NumberInput from './NumberInput.svelte';
  import { SIZE_PRESETS, type Editor } from '../lib/editor.svelte';
  import { MOD } from '../lib/files';
  import Terminal from './Terminal.svelte';
  import ExportSheet from './ExportSheet.svelte';

  let { editor }: { editor: Editor } = $props();

  let statusVisible = $state(false);
  $effect(() => {
    if (!editor.status) return;
    statusVisible = true;
    const t = setTimeout(() => (statusVisible = false), editor.status.tone === 'error' ? 5000 : 2600);
    return () => clearTimeout(t);
  });

  function focusSelect(el: HTMLInputElement) {
    el.focus();
    el.select();
  }

  function commitScreenName(id: string, value: string) {
    editor.renameTarget(id, value);
    editor.renaming = null;
  }

  const custom = $derived(!SIZE_PRESETS.some((p) => p.w === editor.size.w && p.h === editor.size.h));
  const editingComponent = $derived.by(() => {
    const t = editor.target;
    return t.type === 'component' ? editor.doc.components?.find((c) => c.id === t.id) : undefined;
  });
</script>

<section class="workspace">
  <header class="bar">
    <nav class="tabs" aria-label="Screens">
      {#each editor.doc.screens as s (s.id)}
        {const current = $derived(editor.target.type === 'screen' && editor.target.id === s.id)}
        {#if editor.renaming === s.id}
          <input
            class="tab-input"
            value={s.name}
            aria-label="Screen name"
            {@attach fromAction(focusSelect)}
            onkeydown={(e) => {
              if (e.key === 'Enter') commitScreenName(s.id, e.currentTarget.value);
              if (e.key === 'Escape') editor.renaming = null;
              e.stopPropagation();
            }}
            onblur={(e) => commitScreenName(s.id, e.currentTarget.value)}
          />
        {:else}
          <button
            class={['tab', { current }]}
            data-screen={s.id}
            onclick={() => editor.show({ type: 'screen', id: s.id })}
            ondblclick={() => (editor.renaming = s.id)}
            title="Double-click to rename">{s.name}</button
          >
        {/if}
      {/each}
      {#if editingComponent}
        <span class="tab current component" title="Editing a component: every copy follows">◇ {editingComponent.name}</span>
      {/if}
      <button class="ghost new" title="New screen" aria-label="New screen" onclick={() => editor.addScreen()}>+</button>
    </nav>

    <div class="sizes" role="group" aria-label="Terminal size">
      {#each SIZE_PRESETS as p (p.label)}
        <button
          class={['seg', { on: editor.size.w === p.w && editor.size.h === p.h }]}
          onclick={() => editor.setSize(p.w, p.h)}
          title="Preview at {p.w} columns by {p.h} rows">{p.label}</button
        >
      {/each}
      <span class={['custom', { on: custom }]}>
        <NumberInput label="Columns" value={editor.size.w} rule={{ what: 'The terminal width', min: 1, max: 1000, whole: true }} onvalue={(v) => editor.setSize(v, editor.size.h)} />
        <span>×</span>
        <NumberInput label="Rows" value={editor.size.h} rule={{ what: 'The terminal height', min: 1, max: 1000, whole: true }} onvalue={(v) => editor.setSize(editor.size.w, v)} />
      </span>
    </div>

    <div class="zoom" role="group" aria-label="Zoom">
      <button class="ghost" aria-label="Zoom out" title="Zoom out ({MOD}−)" onclick={() => (editor.zoom = Math.max(0.5, editor.zoom - 0.125))}>−</button>
      <button class="ghost pct" title="Actual size ({MOD}0)" onclick={() => (editor.zoom = 1)}>{Math.round(editor.zoom * 100)}%</button>
      <button class="ghost" aria-label="Zoom in" title="Zoom in ({MOD}+)" onclick={() => (editor.zoom = Math.min(2.5, editor.zoom + 0.125))}>+</button>
    </div>

    <button
      class={['play', { on: !!editor.play }]}
      aria-pressed={!!editor.play}
      disabled={editor.target.type !== 'screen'}
      title={editor.play ? 'Back to the design ({MOD}.)' : 'Run the screen: type into it, press its keys ({MOD}.)'}
      onclick={() => (editor.play ? editor.stopPlay() : editor.startPlay())}>{editor.play ? '■ Stop' : '▶ Play'}</button
    >

    <button class={['export', { on: editor.exportOpen }]} onclick={() => editor.toggleExport()} title="Show the Go code ({MOD}E)">
      Export Go
    </button>
  </header>

  {#if editor.updated}
    <div class="banner updated" role="alert">
      <span>parfait was updated while this page was open, and some of its files are gone. Your project is saved in this browser: reload to get the new version.</span>
      <button
        class="ghost"
        onclick={() => {
          editor.flush();
          location.reload();
        }}>Reload</button
      >
    </div>
  {/if}
  {#if editor.unsavedOriginal}
    <div class="banner" role="alert">
      <span
        >This browser has no room to keep the project as an earlier parfait saved it, beside this version. Nothing is saved here until you
        download that copy: saving would overwrite it.</span
      >
      <button class="ghost" onclick={() => editor.downloadOriginal()}>Download it</button>
      <button class="ghost" onclick={() => editor.releaseOriginal()}>Save without it</button>
    </div>
  {/if}
  {#if editor.conflict}
    <div class="banner" role="alert">
      <span>This project was changed in another tab. Changes made here are not being saved.</span>
      <button class="ghost" onclick={() => editor.loadOtherTab()}>Load the other version</button>
      <button class="ghost" onclick={() => editor.keepThisTab()}>Keep this one</button>
    </div>
  {/if}
  <div class="stage-area">
    <Terminal {editor} />
    {#if editor.exportOpen}
      <ExportSheet {editor} />
    {/if}
    {#if editor.status}
      <div class={['status', editor.status.tone, { visible: statusVisible }]} role="status" aria-live="polite">{editor.status.text}</div>
    {/if}
    {#if editor.markdown?.state === 'loading'}
      <div class="module-note" role="status" data-testid="markdown-loading">Loading the Markdown renderer…</div>
    {:else if editor.markdown?.state === 'failed'}
      <div class="module-note failed" role="alert" data-testid="markdown-failed">
        <span>Markdown blocks show “…”: {editor.markdown.message}.</span>
        {#if !editor.updated}<button class="ghost" onclick={() => editor.retryMarkdown()}>Retry</button>{/if}
      </div>
    {/if}
  </div>
</section>

<style>
  .workspace {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--sunk);
  }

  .module-note {
    position: absolute;
    left: 12px;
    bottom: 10px;
    display: flex;
    align-items: center;
    gap: 8px;
    max-width: calc(100% - 24px);
    padding: 4px 10px;
    border-radius: 4px;
    background: var(--bg);
    border: 1px solid var(--line);
    color: var(--text-faint);
    font-size: 11.5px;
  }

  .module-note.failed {
    color: var(--danger);
  }

  .bar {
    display: flex;
    align-items: center;
    gap: 14px;
    height: 44px;
    padding: 0 10px 0 6px;
    border-bottom: 1px solid var(--line);
    background: var(--bg);
  }

  .tabs {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 2px;
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .tab {
    flex: none;
    border: 0;
    background: none;
    color: var(--text-faint);
    padding: 5px 9px;
    border-radius: 4px;
    white-space: nowrap;
  }

  .tab:hover {
    color: var(--text);
    background: var(--bg-hover);
  }

  .tab.current {
    color: var(--text);
    background: var(--bg-active);
  }

  .tab.component {
    color: var(--accent-strong);
    background: var(--accent-soft);
  }

  .tab-input {
    width: 120px;
  }

  .new {
    font-size: 14px;
    padding: 0 7px;
    color: var(--text-faint);
  }

  .sizes {
    display: flex;
    align-items: center;
    gap: 1px;
    padding: 2px;
    border: 1px solid var(--line);
    border-radius: 6px;
    background: var(--sunk);
  }

  .seg {
    border: 0;
    background: none;
    color: var(--text-faint);
    font-family: var(--mono);
    font-size: 11px;
    padding: 3px 7px;
    border-radius: 4px;
  }

  .seg:hover {
    color: var(--text);
  }

  .seg.on {
    background: var(--bg-active);
    color: var(--text);
  }

  .custom {
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 0 3px 0 6px;
    color: var(--text-faint);
    font-size: 11px;
    border-left: 1px solid var(--line);
  }

  .custom :global(input) {
    width: 40px;
    padding: 2px 4px;
    text-align: center;
    border-color: transparent;
    background: none;
  }

  .custom.on :global(input) {
    color: var(--text);
  }

  .zoom {
    display: flex;
    align-items: center;
  }

  .pct {
    font-family: var(--mono);
    font-size: 11px;
    min-width: 46px;
  }

  .play {
    border: 1px solid var(--line);
    background: none;
    color: var(--text-dim);
    border-radius: 5px;
    padding: 5px 10px;
    white-space: nowrap;
    font-size: 12px;
  }

  .play:hover:not(:disabled) {
    color: var(--text);
    border-color: var(--line-strong);
  }

  .play.on {
    color: var(--ok, #9ece6a);
    border-color: rgba(158, 206, 106, 0.45);
  }

  .export {
    border: 1px solid var(--accent-line);
    background: var(--accent-soft);
    color: var(--accent-strong);
    border-radius: 5px;
    padding: 5px 12px;
    font-weight: 600;
    white-space: nowrap;
  }

  .export:hover,
  .export.on {
    background: var(--accent);
    color: #15121f;
  }

  .banner {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 7px 12px;
    border-bottom: 1px solid rgba(231, 182, 92, 0.3);
    background: rgba(231, 182, 92, 0.08);
    color: var(--warn);
    font-size: 12px;
  }

  .banner span {
    flex: 1;
  }

  .banner .ghost {
    color: var(--text);
    border-color: var(--line-strong);
  }

  .stage-area {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
  }

  .status {
    position: absolute;
    left: 50%;
    bottom: 18px;
    transform: translate(-50%, 6px);
    max-width: 80%;
    padding: 6px 12px;
    border-radius: 6px;
    background: var(--bg-raised);
    border: 1px solid var(--line-strong);
    color: var(--text-dim);
    font-size: 12px;
    opacity: 0;
    pointer-events: none;
    transition:
      opacity 0.18s ease,
      transform 0.18s ease;
    box-shadow: 0 6px 24px rgba(0, 0, 0, 0.4);
  }

  .status.visible {
    opacity: 1;
    transform: translate(-50%, 0);
  }

  .status.error {
    color: var(--danger);
    border-color: rgba(242, 119, 122, 0.35);
  }
</style>
