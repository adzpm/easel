<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { readNumber, refusals, type NumberRule } from '../lib/numbers';

  /**
   * A number field. Typing stores nothing: what is typed is stored once, as
   * the field is left (Enter, Tab, a click elsewhere, or the field going
   * away with its inspector), when it is a number the rule takes; anything
   * else goes back to the stored value and the status line says why. One
   * stored value is one undo step. Up and down step it. A comma is a
   * decimal point.
   */
  let {
    value,
    rule,
    step = 1,
    onvalue,
    id,
    label,
    title,
    class: cls = '',
    autofocus = false,
  }: {
    value: number;
    rule: NumberRule;
    step?: number;
    onvalue: (v: number) => void;
    id?: string;
    label?: string;
    title?: string;
    class?: string;
    autofocus?: boolean;
  } = $props();

  let text = $state('');
  let editing = $state(false);
  let invalid = $state(false);
  // What typing began with, and where it is stored: taken as the field is
  // focused, so that a field left as its inspector shows another block (or
  // goes away) stores into the block it was typed for.
  let started: { value: number; rule: NumberRule; store: (v: number) => void } | null = null;

  $effect(() => {
    // The stored value, shown while the field is not being typed into.
    const v = value;
    if (!editing) {
      text = String(v);
      invalid = false;
    }
  });

  function begin() {
    editing = true;
    started = { value, rule, store: onvalue };
  }

  function typed(t: string) {
    if (!started) begin();
    text = t;
    invalid = !('value' in readNumber(t, started?.rule ?? rule));
  }

  /** Stores what was typed, or says why not; the field shows the stored value. */
  function commit(): number | undefined {
    const s = started;
    if (!s) return undefined;
    started = null;
    editing = false;
    invalid = false;
    const r = readNumber(text, s.rule);
    if (!('value' in r)) {
      refusals.say(`That change was not made: ${r.why}.`);
      return undefined;
    }
    if (r.value !== s.value) s.store(r.value);
    return r.value;
  }

  function leave() {
    const v = commit();
    text = String(v ?? value);
  }

  onDestroy(() => {
    // Its inspector went away while it was typed into.
    if (started) commit();
  });

  function stepBy(dir: number) {
    if (!started) begin();
    const r = readNumber(text, rule);
    let n = ('value' in r ? r.value : value) + dir * step;
    n = Math.round(n * 1e6) / 1e6;
    if (rule.min !== undefined) n = Math.max(rule.min, n);
    if (rule.max !== undefined) n = Math.min(rule.max, n);
    typed(String(n));
  }

  // An attachment, so that it runs again when autofocus turns on after the
  // field is on the page. Only autofocus is tracked: focusing runs begin,
  // which reads the value and the rule.
  function focus(el: HTMLInputElement) {
    if (autofocus) {
      untrack(() => {
        el.focus();
        el.select();
      });
    }
  }
</script>

<input
  {id}
  {title}
  class="number {cls}"
  type="text"
  inputmode={rule.whole ? 'numeric' : 'decimal'}
  autocomplete="off"
  spellcheck="false"
  aria-label={label}
  aria-invalid={invalid}
  value={text}
  {@attach focus}
  onfocus={begin}
  oninput={(e) => typed(e.currentTarget.value)}
  onblur={() => started && leave()}
  onkeydown={(e) => {
    if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
      e.preventDefault();
      stepBy(e.key === 'ArrowUp' ? 1 : -1);
    } else if (e.key === 'Enter') {
      leave();
    } else if (e.key === 'Escape') {
      // Back to the stored value, nothing stored.
      started = null;
      editing = false;
      invalid = false;
      text = String(value);
    }
  }}
/>

<style>
  input[aria-invalid='true'] {
    outline: 1px solid var(--danger, #f7768e);
  }
</style>
