import { describe, expect, it } from 'vitest';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { crc32, zip } from './zip';
import { highlightGo } from './highlight';

describe('zip', () => {
  it('computes CRC-32', () => {
    expect(crc32(new TextEncoder().encode('123456789'))).toBe(0xcbf43926);
  });

  it('writes an archive unzip can read', () => {
    const dir = mkdtempSync(join(tmpdir(), 'parfait-zip-'));
    const file = join(dir, 'a.zip');
    writeFileSync(file, zip([{ path: 'app/main.go', content: 'package main // é ─\n' }, { path: 'app/go.mod', content: 'module app\n' }]));
    execFileSync('unzip', ['-q', file, '-d', dir]);
    expect(readFileSync(join(dir, 'app/main.go'), 'utf8')).toBe('package main // é ─\n');
    expect(readFileSync(join(dir, 'app/go.mod'), 'utf8')).toBe('module app\n');
  });
});

describe('highlightGo', () => {
  it('escapes and marks tokens', () => {
    const html = highlightGo('func f() string { return "<b>" } // a < b');
    expect(html).toContain('<span class="k">func</span>');
    expect(html).toContain('<span class="f">f</span>');
    expect(html).toContain('<span class="s">"&lt;b&gt;"</span>');
    expect(html).toContain('<span class="c">// a &lt; b</span>');
    expect(html).not.toContain('<b>');
  });
});
