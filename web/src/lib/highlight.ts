// A small Go highlighter for the export view: comments, strings, numbers,
// keywords and called names. It returns HTML built from escaped text.

const KEYWORDS = new Set(
  'break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var nil true false'.split(
    ' ',
  ),
);

function esc(s: string): string {
  return s.replace(/[&<>]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' })[c]!);
}

const TOKEN = /(\/\/[^\n]*)|("(?:[^"\\\n]|\\.)*"|`[^`]*`|'(?:[^'\\\n]|\\.)*')|(\b\d+\b)|([A-Za-z_][A-Za-z0-9_]*)(?=\s*\()|([A-Za-z_][A-Za-z0-9_]*)/g;

export function highlightGo(src: string): string {
  let out = '';
  let last = 0;
  for (const m of src.matchAll(TOKEN)) {
    out += esc(src.slice(last, m.index));
    last = m.index! + m[0].length;
    const [text, comment, str, num, call, word] = m;
    if (comment) out += `<span class="c">${esc(comment)}</span>`;
    else if (str) out += `<span class="s">${esc(str)}</span>`;
    else if (num) out += `<span class="n">${num}</span>`;
    else if (call) out += KEYWORDS.has(call) ? `<span class="k">${call}</span>` : `<span class="f">${call}</span>`;
    else if (word) out += KEYWORDS.has(word) ? `<span class="k">${word}</span>` : word;
    else out += esc(text);
  }
  return out + esc(src.slice(last));
}
