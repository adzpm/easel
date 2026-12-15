<script lang="ts">
  import { readNumber, refusals, type NumberRule } from '../lib/numbers';

  /**
   * A number field: what is typed is stored as soon as it is a number the
   * rule takes; left with anything else, the field goes back to the value
   * it had when typing began and says why. Up and down step it. A comma is
   * a decimal point.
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
  // The value when typing began: what a refused number goes back to (the
  // numbers typed on the way were stored as they came).
  let original = 0;

  $effect(() => {
    // The stored value, shown while the field is not being typed into.
    const v = value;
    if (!editing) {
      text = String(v);
      invalid = false;
    }
  });

  function typed(t: string) {
    text = t;
    const r = readNumber(t, rule);
    invalid = !('value' in r);
    if ('value' in r && r.value !== value) onvalue(r.value);
  }

  function leave() {
    if (!editing) return;
    editing = false;
    const r = readNumber(text, rule);
    if (!('value' in r)) {
      refusals.say(`That change was not made: ${r.why}.`);
      if (value !== original) onvalue(original);
      text = String(original);
    } else {
      text = String(value);
    }
    invalid = false;
  }

  function stepBy(dir: number) {
    const r = readNumber(text, rule);
    let n = ('value' in r ? r.value : value) + dir * step;
    n = Math.round(n * 1e6) / 1e6;
    if (rule.min !== undefined) n = Math.max(rule.min, n);
    if (rule.max !== undefined) n = Math.min(rule.max, n);
    typed(String(n));
  }

  function focus(el: HTMLInputElement) {
    if (autofocus) {
      el.focus();
      el.select();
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
  use:focus
  onfocus={() => {
    editing = true;
    original = value;
  }}
  oninput={(e) => typed(e.currentTarget.value)}
  onchange={leave}
  onblur={leave}
  onkeydown={(e) => {
    if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
      e.preventDefault();
      stepBy(e.key === 'ArrowUp' ? 1 : -1);
    } else if (e.key === 'Enter') {
      e.currentTarget.blur();
    }
  }}
/>

<style>
  input[aria-invalid='true'] {
    outline: 1px solid var(--danger, #f7768e);
  }
</style>
