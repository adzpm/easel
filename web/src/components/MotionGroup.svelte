<script lang="ts">
  import type { Editor } from '../lib/editor.svelte';
  import NumberInput from './NumberInput.svelte';
  import type { EaselNode, Kind, Motion, MoveProp, Size } from '../lib/types';

  /**
   * A block's motion: absent from view until turned on, then one quiet
   * group with what moves, its values and its spring, and a replay of the
   * spring on the canvas.
   */
  let { editor, node, kind }: { editor: Editor; node: EaselNode; kind: Kind } = $props();

  const springs = $derived(editor.core.springs);
  const motion = $derived(node.motion);
  const moves = $derived.by(() => {
    const out: { value: MoveProp; label: string }[] = [
      { value: 'x', label: 'Offset across' },
      { value: 'y', label: 'Offset down' },
    ];
    if (kind.props.some((p) => p.name === 'width')) out.push({ value: 'width', label: 'Width' });
    if (kind.props.some((p) => p.name === 'height')) out.push({ value: 'height', label: 'Height' });
    return out;
  });
  const preset = $derived(motion ? (springs.presets.find((p) => p.frequency === motion.frequency && p.damping === motion.damping)?.name ?? '') : '');
  const from = $derived(editor.replayFrom(node.id));
  const replaying = $derived(editor.replaying?.id === node.id);

  function set(patch: Partial<Motion>, typing?: string) {
    if (!motion) return;
    editor.setMotion(node.id, { ...motion, ...patch }, typing);
  }

  function designed(): number {
    if (!motion) return 0;
    if (motion.prop === 'width' || motion.prop === 'height') {
      const size = node.props?.[motion.prop] as Size | undefined;
      return size?.value ?? 0;
    }
    return motion.value ?? 0;
  }

  function setDesigned(v: number) {
    if (!motion) return;
    if (motion.prop === 'width' || motion.prop === 'height') {
      editor.setProp(node.id, motion.prop, { mode: 'fixed', value: v } as Size, 'motion-size');
      return;
    }
    set({ value: v }, 'value');
  }
</script>

{#if !motion}
  <button class="ghost add-motion" title="Give the block a spring (Harmonica) that moves its offset, width or height" onclick={() => editor.setMotion(node.id, editor.newMotion())}
    >+ Motion</button
  >
{:else}
  <section class="group motion" aria-label="Motion">
    <h3 class="section-title">Motion</h3>
    <div class="row">
      <label for="motion-prop">Moves</label>
      <select id="motion-prop" value={motion.prop} onchange={(e) => set({ prop: e.currentTarget.value as MoveProp })}>
        {#each moves as m (m.value)}
          <option value={m.value}>{m.label}</option>
        {/each}
      </select>
    </div>
    <div class="row" title="Where the block is drawn at rest, in cells: on the canvas, and where it comes back to.">
      <label for="motion-value">Designed</label>
      <NumberInput
        id="motion-value"
        class="mono"
        value={designed()}
        rule={{ what: 'The designed value', min: motion.prop === 'x' || motion.prop === 'y' ? -1000 : 0, max: 1000, whole: true }}
        onvalue={setDesigned}
      />
    </div>
    <div class="row" title="Every time its screen or its overlay shows, the block starts here and moves to its designed value: also after a binding moved it elsewhere.">
      <label for="motion-from">Appears from</label>
      <div class="control">
        <input
          type="checkbox"
          aria-label="Appears from somewhere"
          checked={motion.from !== undefined}
          onchange={(e) => set({ from: e.currentTarget.checked ? designed() + (motion.prop === 'x' ? -10 : motion.prop === 'y' ? 3 : -designed()) : undefined })}
        />
        {#if motion.from !== undefined}
          <NumberInput id="motion-from" class="mono" value={motion.from} rule={{ what: 'Appears from', min: -1000, max: 1000, whole: true }} onvalue={(v) => set({ from: v }, 'from')} />
        {/if}
      </div>
    </div>
    {#if motion.from !== undefined}
      <p class="hint">It starts there every time its screen or overlay shows.</p>
    {/if}
    <div class="row">
      <label for="motion-preset">Spring</label>
      <select
        id="motion-preset"
        value={preset}
        onchange={(e) => {
          const p = springs.presets.find((x) => x.name === e.currentTarget.value);
          if (p) set({ frequency: p.frequency, damping: p.damping });
        }}
      >
        {#each springs.presets as p (p.name)}
          <option value={p.name}>{p.label}</option>
        {/each}
        {#if !preset}<option value="">Your own</option>{/if}
      </select>
    </div>
    <div class="row" title="The spring's angular frequency: how fast it moves ({springs.minFrequency} to {springs.maxFrequency}).">
      <label for="motion-frequency">Frequency</label>
      <NumberInput
        id="motion-frequency"
        class="mono"
        step={0.5}
        value={motion.frequency}
        rule={{ what: 'The frequency', min: springs.minFrequency, max: springs.maxFrequency }}
        onvalue={(v) => set({ frequency: v }, 'frequency')}
      />
    </div>
    <div class="row" title="The spring's damping ratio: 1 comes to rest without passing its target, below 1 it overshoots ({springs.minDamping} to {springs.maxDamping}).">
      <label for="motion-damping">Damping</label>
      <NumberInput
        id="motion-damping"
        class="mono"
        step={0.05}
        value={motion.damping}
        rule={{ what: 'The damping', min: springs.minDamping, max: springs.maxDamping }}
        onvalue={(v) => set({ damping: v }, 'damping')}
      />
    </div>
    <div class="actions">
      <button
        class="ghost replay"
        disabled={from === undefined}
        aria-pressed={replaying}
        title={from === undefined ? 'Give it a place to appear from, or a binding that animates it, to replay its spring' : `Plays the spring on the canvas, from ${from} to its designed value`}
        onclick={() => (replaying ? editor.stopReplay() : editor.replay(node.id))}>{replaying ? '■ Stop' : '▶ Replay'}</button
      >
      <button class="ghost danger" title="Take the motion away" onclick={() => editor.setMotion(node.id, undefined)}>Remove</button>
    </div>
  </section>
{/if}

<style>
  .group {
    padding: 10px 14px 12px;
    border-bottom: 1px solid var(--line);
  }

  h3 {
    margin: 0 0 8px;
  }

  .hint {
    margin: -2px 0 6px 84px;
    color: var(--text-faint);
    font-size: 10.5px;
  }

  .row {
    display: grid;
    grid-template-columns: 84px minmax(0, 1fr);
    align-items: center;
    gap: 8px;
    margin-bottom: 6px;
  }

  .row label {
    color: var(--text-dim);
    font-size: 11.5px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .add-motion {
    margin: 8px 14px;
    align-self: flex-start;
    color: var(--text-faint);
  }

  .motion .control {
    display: flex;
    gap: 6px;
    align-items: center;
  }

  .motion :global(input:not([type='checkbox'])) {
    width: 72px;
  }

  .actions {
    display: flex;
    gap: 4px;
    margin-top: 4px;
  }
</style>
