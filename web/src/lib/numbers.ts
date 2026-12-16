/**
 * Numbers typed into the editor's fields. A field shows what the user
 * types, stores it as soon as it is a number the property takes, and,
 * once left with something else (out of range, empty, not a number), goes
 * back to the stored value and says why. A decimal comma is a decimal
 * point: a browser's number input turned "1,5" into 15.
 */

/** Where refusals are said: the editor's status line (set by the app). */
export const refusals = { say: (_text: string) => {} };

export type NumberRule = {
  /** The property, as a sentence starts with it: "The frequency". */
  what: string;
  min?: number;
  max?: number;
  /** Whole numbers only. */
  whole?: boolean;
};

/** Reads a typed number: the number, or why it is not one the rule takes. */
export function readNumber(text: string, rule: NumberRule): { value: number } | { why: string } {
  const t = text.trim().replace(',', '.');
  if (t === '') return { why: `${rule.what} needs a number` };
  if (!/^[-+]?(\d+\.?\d*|\.\d+)$/.test(t)) return { why: `"${text.trim()}" is not a number` };
  const n = Number(t);
  if (!Number.isFinite(n)) return { why: `"${text.trim()}" is not a number` };
  if (rule.whole && !Number.isInteger(n)) return { why: `${rule.what} takes whole numbers` };
  if ((rule.min !== undefined && n < rule.min) || (rule.max !== undefined && n > rule.max)) {
    return { why: `${rule.what} takes ${range(rule)}` };
  }
  return { value: n };
}

function range(rule: NumberRule): string {
  if (rule.min !== undefined && rule.max !== undefined) return `${rule.min} to ${rule.max}`;
  if (rule.min !== undefined) return `${rule.min} or more`;
  return `${rule.max} or less`;
}
