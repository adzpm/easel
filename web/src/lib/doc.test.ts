import { describe, expect, it } from 'vitest';
import * as D from './doc';
import type { EaselDocument } from './types';

function doc(): EaselDocument {
  return D.starterDocument();
}

describe('document operations', () => {
  it('finds nodes and their place', () => {
    const d = doc();
    const p = D.findNode(d, 'n_intro')!;
    expect(p.parent?.id).toBe('n_root');
    expect(p.index).toBe(1);
    expect(p.screen?.id).toBe('s_main');
    expect(D.findNode(d, 'n_root')!.root).toBe(true);
    expect(D.findNode(d, 'nope')).toBeNull();
  });

  it('moves a node, counting the index before the move', () => {
    const d = doc();
    expect(D.moveNode(d, 'n_title', 'n_root', 3)).toBe(true);
    expect(d.screens[0].root.children!.map((n) => n.id)).toEqual(['n_intro', 'n_space', 'n_title', 'n_help']);
  });

  it('refuses to move a node into itself', () => {
    const d = doc();
    const box = D.wrapNode(d, 'n_title', 'row')!;
    expect(D.moveNode(d, box.id, 'n_title', 0)).toBe(false);
    expect(D.moveNode(d, box.id, box.id, 0)).toBe(false);
  });

  it('wraps and unwraps', () => {
    const d = doc();
    const box = D.wrapNode(d, 'n_intro', 'column')!;
    expect(box.children![0].id).toBe('n_intro');
    expect(box.props?.width).toEqual({ mode: 'fill' });
    expect(D.unwrapNode(d, box.id)).toBe(true);
    expect(d.screens[0].root.children!.map((n) => n.id)).toEqual(['n_title', 'n_intro', 'n_space', 'n_help']);
  });

  it('clones with fresh, unique IDs', () => {
    const d = doc();
    const copy = D.cloneNode(d, d.screens[0].root);
    const ids = D.allIds(d);
    const walk = (n: typeof copy): string[] => [n.id, ...(n.children ?? []).flatMap(walk)];
    for (const id of walk(copy)) expect(ids.has(id)).toBe(false);
    expect(new Set(walk(copy)).size).toBe(walk(copy).length);
  });

  it('makes a component and detaches an instance', () => {
    const d = doc();
    const comp = D.makeComponent(d, 'n_title', 'Title')!;
    expect(d.components).toHaveLength(1);
    const inst = d.screens[0].root.children![0];
    expect(inst.kind).toBe('instance');
    expect(inst.props?.component).toBe(comp.id);
    expect(D.instancesOf(d, comp.id)).toHaveLength(1);
    expect(D.wouldCycle(d, { type: 'component', id: comp.id }, comp.id)).toBe(true);
    expect(D.wouldCycle(d, { type: 'screen', id: 's_main' }, comp.id)).toBe(false);
    const copy = D.detachInstance(d, inst.id)!;
    expect(copy.kind).toBe('text');
    expect(copy.id).not.toBe('n_title');
    expect(D.instancesOf(d, comp.id)).toHaveLength(0);
  });

  it('sets and removes props', () => {
    const d = doc();
    const n = D.findNode(d, 'n_space')!.node;
    D.setProp(n, 'background', '#fff');
    expect(n.props).toEqual({ background: '#fff' });
    D.setProp(n, 'background', undefined);
    expect(n.props).toBeUndefined();
  });

  it('names things uniquely', () => {
    expect(D.uniqueName(['Screen', 'Screen 2'], 'Screen')).toBe('Screen 3');
    expect(D.uniqueName([], 'Screen')).toBe('Screen');
  });
});
