<script lang="ts">
  import type { Editor } from '../lib/editor.svelte';
  import type { Export } from '../lib/types';
  import { CoreError } from '../lib/core';
  import { download } from '../lib/files';
  import { zip } from '../lib/zip';
  import { highlightGo } from '../lib/highlight';

  let { editor }: { editor: Editor } = $props();

  const generated = $derived.by((): { ok: Export } | { error: string } => {
    try {
      return { ok: editor.core.generate(editor.doc) };
    } catch (e) {
      return { error: e instanceof CoreError ? e.message : String(e) };
    }
  });

  let current = $state('');
  const files = $derived('ok' in generated ? generated.ok.files : []);
  // The file of the screen on the canvas comes first.
  const screenFile = $derived.by(() => {
    const t = editor.target;
    return 'ok' in generated && t.type === 'screen' ? generated.ok.screens.find((s) => s.id === t.id)?.file : t.type === 'component' ? 'components.go' : undefined;
  });
  const file = $derived(files.find((f) => f.path === current) ?? files.find((f) => f.path === screenFile) ?? files[0]);
  const html = $derived(file ? (file.path.endsWith('.go') ? highlightGo(file.content) : escape(file.content)) : '');
  const archive = $derived(('ok' in generated ? generated.ok.module : 'app').split('/').pop() || 'app');

  function escape(s: string) {
    return s.replace(/[&<>]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' })[c]!);
  }

  let copied = $state(false);
  async function copy() {
    if (!file) return;
    try {
      await navigator.clipboard.writeText(file.content);
      copied = true;
      setTimeout(() => (copied = false), 1400);
    } catch {
      editor.say('The browser did not allow copying: select the code instead', 'error');
    }
  }

  function downloadZip() {
    if (!('ok' in generated)) return;
    const entries = generated.ok.files.map((f) => ({ path: `${archive}/${f.path}`, content: f.content }));
    download(`${archive}.zip`, zip(entries) as Uint8Array<ArrayBuffer>, 'application/zip');
    editor.say(`Downloaded ${archive}.zip: unzip it and run go run . inside`);
  }
</script>

<div class="sheet" role="dialog" aria-label="Exported Go code">
  <header>
    <div class="heading">
      <h2>Go code</h2>
      {#if 'ok' in generated}
        <span class="mono module">{generated.ok.module}</span>
      {/if}
    </div>
    <div class="buttons">
      <button class="ghost" onclick={copy} disabled={!file}>{copied ? 'Copied' : 'Copy file'}</button>
      <button class="primary" onclick={downloadZip} disabled={!('ok' in generated)}>Download .zip</button>
      <button class="ghost close" aria-label="Close" title="Close (Esc)" onclick={() => (editor.exportOpen = false)}>×</button>
    </div>
  </header>
  {#if 'error' in generated}
    <p class="error">{generated.error}</p>
  {:else}
    <div class="body">
      <nav aria-label="Files">
        {#each files as f (f.path)}
          <button class={['file mono', { on: f === file }]} onclick={() => (current = f.path)}>{f.path}</button>
        {/each}
        <p class="hint">
          Unzip and run <code>go run .</code>{#if generated.ok.screens.length > 1}, or <code>go run . -screen {generated.ok.screens[1].flag}</code>{/if}. Plain Bubble Tea
          and Lip Gloss: no parfait dependency.
        </p>
      </nav>
      <!-- eslint-disable-next-line svelte/no-at-html-tags -- highlighted from escaped text -->
      <pre class="code" data-testid="code" aria-label={file?.path}>{@html html}</pre>
    </div>
  {/if}
</div>

<style>
  .sheet {
    position: absolute;
    inset: 12px 12px 12px auto;
    width: min(860px, calc(100% - 24px));
    display: flex;
    flex-direction: column;
    background: var(--bg);
    border: 1px solid var(--line-strong);
    border-radius: 8px;
    box-shadow: 0 24px 70px rgba(0, 0, 0, 0.6);
    z-index: 10;
  }

  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 10px 12px 10px 16px;
    border-bottom: 1px solid var(--line);
  }

  .heading {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }

  h2 {
    margin: 0;
    font-size: 13px;
  }

  .module {
    color: var(--text-faint);
    font-size: 11px;
  }

  .buttons {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .primary {
    border: 1px solid var(--accent);
    background: var(--accent);
    color: #15121f;
    border-radius: 5px;
    padding: 4px 12px;
    font-weight: 600;
  }

  .primary:hover {
    background: var(--accent-strong);
  }

  .close {
    font-size: 16px;
    padding: 0 8px;
  }

  .body {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 180px minmax(0, 1fr);
  }

  nav {
    padding: 8px;
    border-right: 1px solid var(--line);
    display: flex;
    flex-direction: column;
    gap: 1px;
    overflow: auto;
  }

  .file {
    text-align: left;
    border: 0;
    background: none;
    color: var(--text-dim);
    padding: 4px 8px;
    border-radius: 4px;
    font-size: 11.5px;
  }

  .file:hover {
    background: var(--bg-hover);
  }

  .file.on {
    background: var(--accent-soft);
    color: var(--text);
  }

  .hint {
    margin: auto 4px 4px;
    padding-top: 12px;
    color: var(--text-faint);
    font-size: 11.5px;
  }

  code {
    font-family: var(--mono);
    font-size: 10.5px;
    color: var(--text-dim);
  }

  .code {
    margin: 0;
    padding: 14px 18px;
    overflow: auto;
    font-family: var(--mono);
    font-variant-ligatures: none;
    font-size: 12px;
    line-height: 1.55;
    color: #cfd3da;
    tab-size: 4;
    user-select: text;
  }

  .code :global(.k) {
    color: #c3a6ff;
  }

  .code :global(.s) {
    color: #a8d49a;
  }

  .code :global(.c) {
    color: #6c717c;
    font-style: italic;
  }

  .code :global(.n) {
    color: #f0c27b;
  }

  .code :global(.f) {
    color: #8fbcf7;
  }

  .error {
    margin: 16px;
    color: var(--danger);
  }
</style>
