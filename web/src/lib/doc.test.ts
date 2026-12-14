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

describe('importing pasted blocks', () => {
  function withNested(): EaselDocument {
    const d = doc();
    // Outer contains Inner; the title is an Outer.
    const inner = D.makeComponent(d, 'n_help', 'Inner')!;
    const outer = D.makeComponent(d, 'n_intro', 'Outer')!;
    outer.root = { id: 'n_box', kind: 'container', children: [outer.root, { id: 'n_ii', kind: 'instance', props: { component: inner.id } }] };
    return d;
  }

  it('brings components used through other components', () => {
    const src = withNested();
    const outerId = src.components!.find((c) => c.name === 'Outer')!.id;
    const inst = { id: 'x1', kind: 'instance', props: { component: outerId } };
    const dst = doc();
    const [copy] = D.importNodes(dst, [inst], src.components!);
    expect(dst.components!.map((c) => c.name).sort()).toEqual(['Inner', 'Outer']);
    expect(copy.props?.component).toBe(outerId);
    expect(D.usedComponents([copy], dst.components!).size).toBe(2);
  });

  it('shares an identical component and renames a different one with the same ID', () => {
    const src = withNested();
    const outer = src.components!.find((c) => c.name === 'Outer')!;
    const inst = { id: 'x1', kind: 'instance', props: { component: outer.id } };
    const dst = doc();
    D.importNodes(dst, [inst], src.components!);
    D.importNodes(dst, [inst], src.components!);
    expect(dst.components).toHaveLength(2); // shared the second time

    const other = doc();
    other.components = [{ id: outer.id, name: 'Something else', root: { id: 'n_z', kind: 'text' } }];
    const [copy] = D.importNodes(other, [inst], src.components!);
    expect(copy.props?.component).not.toBe(outer.id);
    expect(other.components.find((c) => c.id === copy.props?.component)?.name).toBe('Outer');
    expect(other.components.find((c) => c.id === outer.id)?.name).toBe('Something else');
  });
});

describe('overlay placement', () => {
  function withOverlay(): EaselDocument {
    const d = doc();
    d.screens[0].overlays = [{ id: 'n_ov', kind: 'text', props: { text: 'Hi', anchor: 'bottomRight', offsetX: -2 } }];
    return d;
  }

  it('survives wrap and unwrap', () => {
    const d = withOverlay();
    const box = D.wrapNode(d, 'n_ov', 'column')!;
    expect(box.props).toMatchObject({ anchor: 'bottomRight', offsetX: -2 });
    expect(D.findNode(d, 'n_ov')!.node.props?.anchor).toBeUndefined();
    D.unwrapNode(d, box.id);
    expect(d.screens[0].overlays![0].props).toMatchObject({ anchor: 'bottomRight', offsetX: -2 });
  });

  it('survives make component and detach', () => {
    const d = withOverlay();
    D.makeComponent(d, 'n_ov', 'Toast');
    const inst = d.screens[0].overlays![0];
    expect(inst.props).toMatchObject({ anchor: 'bottomRight', offsetX: -2 });
    const copy = D.detachInstance(d, inst.id)!;
    expect(copy.props).toMatchObject({ anchor: 'bottomRight', offsetX: -2, text: 'Hi' });
  });
});

describe('key bindings', () => {
  function withToggle(): EaselDocument {
    const d = doc();
    d.screens[0].overlays = [{ id: 'n_ov', kind: 'text', props: { text: 'Hi', hidden: true } }];
    d.screens[0].keys = [{ id: 'k_t', name: 'Toggle', keys: ['?'], action: 'overlay', target: 'n_ov' }];
    return d;
  }

  it('follow an overlay through wrap, unwrap, make component and detach', () => {
    const d = withToggle();
    const target = () => d.screens[0].keys![0].target;
    const box = D.wrapNode(d, 'n_ov', 'row')!;
    expect(target()).toBe(box.id);
    expect(box.props?.hidden).toBe(true);
    D.unwrapNode(d, box.id);
    expect(target()).toBe('n_ov');
    D.makeComponent(d, 'n_ov', 'Tip');
    const inst = d.screens[0].overlays![0];
    expect(target()).toBe(inst.id);
    const copy = D.detachInstance(d, inst.id)!;
    expect(target()).toBe(copy.id);
    expect(D.dropDanglingBindings(d)).toBe(0);
  });

  it('go when what they show is deleted', () => {
    const d = withToggle();
    d.keys!.push(D.newBinding(d, 'Go', ['g'], 'screen', 's_gone'));
    d.screens[0].overlays = [];
    expect(D.dropDanglingBindings(d)).toBe(2);
    expect(d.keys!.map((b) => b.name)).toEqual(['Quit']);
    expect(d.screens[0].keys).toEqual([]);
  });

  it('take IDs no node uses', () => {
    const d = withToggle();
    expect(D.allIds(d).has('k_t')).toBe(true);
    expect(D.allIds(d).has('k_quit')).toBe(true);
    const b = D.newBinding(d, 'X', ['x'], 'none');
    expect(D.allIds(d).has(b.id)).toBe(false);
  });
});
