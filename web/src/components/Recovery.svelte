<script lang="ts">
  import { recoveryFile, type Editor } from '../lib/editor.svelte';
  import { download, pickFile } from '../lib/files';

  let { editor }: { editor: Editor } = $props();
  const r = $derived(editor.recovery!);

  async function open() {
    const f = await pickFile('.json,application/json');
    if (f) editor.open(f.text, f.name);
  }
</script>

<div class="recovery" role="alertdialog" aria-labelledby="recovery-title" aria-describedby="recovery-text">
  <span class="mark mono" aria-hidden="true">▚</span>
  <h1 id="recovery-title">The project saved in this browser could not be opened</h1>
  <p class="reason mono">{r.message}</p>
  <p id="recovery-text">
    Nothing was overwritten. parfait keeps the saved text in this browser (<code>{r.backupKey}</code>) and will not replace it. Download it to keep a
    copy, open another design, or start a new project.
  </p>
  <div class="actions">
    <button class="primary" onclick={() => download('recovered-project.parfait.json', recoveryFile(r.raw), 'application/json')}>Download the saved project</button>
    <button onclick={open}>Open a file…</button>
    <button onclick={() => editor.recoverWithNewProject()}>Start a new project</button>
  </div>
  {#if editor.status}
    <p class="status" role="status">{editor.status.text}</p>
  {/if}
</div>

<style>
  .recovery {
    max-width: 560px;
    margin: 14vh auto 0;
    padding: 0 24px;
  }

  .mark {
    color: var(--accent);
    font-size: 18px;
  }

  h1 {
    font-size: 17px;
    font-weight: 600;
    margin: 14px 0 10px;
  }

  .reason {
    padding: 8px 10px;
    border: 1px solid rgba(231, 182, 92, 0.3);
    border-radius: 5px;
    color: var(--warn);
    font-size: 12px;
    word-break: break-word;
  }

  p {
    color: var(--text-dim);
  }

  code {
    font-family: var(--mono);
    font-size: 11px;
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 18px;
  }

  .actions button {
    border: 1px solid var(--line-strong);
    background: var(--bg-raised);
    border-radius: 5px;
    padding: 6px 12px;
  }

  .actions button:hover {
    background: var(--bg-hover);
  }

  .actions .primary {
    border-color: var(--accent);
    background: var(--accent);
    color: #15121f;
    font-weight: 600;
  }

  .status {
    margin-top: 14px;
    color: var(--danger);
  }
</style>
