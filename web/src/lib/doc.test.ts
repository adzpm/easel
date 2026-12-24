import { describe, expect, it } from 'vitest';
import * as D from './doc';
import type { ParfaitDocument, ParfaitNode } from './types';

function doc(): ParfaitDocument {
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
  function withNested(): ParfaitDocument {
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
  function withOverlay(): ParfaitDocument {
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
  function withToggle(): ParfaitDocument {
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

describe('focus paths under structural edits', () => {
  const focusable = (k: string) => k === 'textinput' || k === 'textarea' || k === 'viewport';
  // The names of the widgets the focus order leads to, in order.
  function order(d: ParfaitDocument): string[] {
    const s = d.screens[0];
    const out: string[] = [];
    for (const path of s.focus ?? []) {
      let roots: ParfaitNode[] = [s.root, ...(s.overlays ?? [])];
      let node: ParfaitNode | null = null;
      for (const id of path.split('/')) {
        const find = (ns: ParfaitNode[]): ParfaitNode | null => {
          for (const n of ns) {
            if (n.id === id) return n;
            if (n.kind === 'instance') continue;
            const f = find(n.children ?? []);
            if (f) return f;
          }
          return null;
        };
        node = find(roots);
        if (!node) break;
        if (node.kind === 'instance') roots = [d.components!.find((c) => c.id === node!.props?.component)!.root];
      }
      expect(node, `path ${path} leads nowhere`).not.toBeNull();
      out.push(node!.name!);
    }
    return out;
  }

  function seeded(seed: number) {
    let x = seed;
    return (n: number) => {
      x = (x * 1103515245 + 12345) % 2147483648;
      return x % n;
    };
  }

  it('keep every path alive and the order of what stays, over random edits', () => {
    for (let seed = 1; seed <= 40; seed++) {
      const rnd = seeded(seed);
      const d = D.starterDocument();
      const root = d.screens[0].root;
      let k = 0;
      const widget = (): ParfaitNode => ({ id: 'w' + ++k, kind: ['textinput', 'textarea', 'viewport'][rnd(3)], name: 'W' + k });
      root.children = [];
      for (let i = 0; i < 6; i++) {
        const box: ParfaitNode = { id: 'b' + i, kind: 'container', name: 'B' + i, children: [widget(), widget()] };
        root.children.push(rnd(2) ? box : widget());
      }
      // A focus order that is not document order.
      const all: string[] = [];
      const walk = (n: ParfaitNode) => {
        if (focusable(n.kind)) all.push(n.id);
        n.children?.forEach(walk);
      };
      walk(root);
      d.screens[0].focus = [...all].reverse();
      for (let step = 0; step < 12; step++) {
        const before = order(d);
        const nodes: ParfaitNode[] = [];
        const collect = (n: ParfaitNode) => {
          if (n !== root) nodes.push(n);
          if (n.kind !== 'instance') n.children?.forEach(collect);
        };
        collect(root);
        if (!nodes.length) break;
        const n = nodes[rnd(nodes.length)];
        const op = rnd(4);
        if (op === 0) D.makeComponent(d, n.id, 'C' + step);
        else if (op === 1 && n.kind === 'instance') D.detachInstance(d, n.id);
        else if (op === 2) D.removeNode(d, n.id);
        else if (n.kind === 'container') D.wrapNode(d, n.id, 'row');
        D.pruneFocus(d, focusable);
        const after = order(d);
        // What stays keeps its order: after is a subsequence of before.
        let i = 0;
        for (const name of after) {
          while (i < before.length && before[i] !== name) i++;
          expect(i, `seed ${seed} step ${step} (${op}): ${after} is not in the order of ${before}`).toBeLessThan(before.length);
          i++;
        }
        if (op !== 2) expect(after.length, `seed ${seed} step ${step} (${op}) lost a widget`).toBe(before.length);
      }
    }
  });
});

describe('event bindings and following lists', () => {
  function withList(): ParfaitDocument {
    const d = doc();
    d.screens[0].root.children!.push({ id: 'n_list', kind: 'itemlist' });
    d.screens[0].keys = [{ id: 'k_open', name: 'Open', event: { path: 'n_list', name: 'chosen' }, action: 'quit' }];
    return d;
  }
  const hasEvent = (kind: string, ev: string) => kind === 'itemlist' && ev === 'chosen';

  it('follow their widget into a component and back out', () => {
    const d = withList();
    const comp = D.makeComponent(d, 'n_list', 'Picker')!;
    const inst = D.instancesOf(d, comp.id)[0];
    expect(d.screens[0].keys![0].event!.path).toBe(`${inst.id}/n_list`);
    expect(D.pruneEvents(d, hasEvent)).toBe(0);
    const copy = D.detachInstance(d, inst.id)!;
    expect(d.screens[0].keys![0].event!.path).toBe(copy.id);
    expect(D.pruneEvents(d, hasEvent)).toBe(0);
  });

  it('go with their widget, or when its kind has no such event', () => {
    const d = withList();
    expect(D.pruneEvents(d, () => false)).toBe(1);
    const e = withList();
    D.removeNode(e, 'n_list');
    expect(D.pruneEvents(e, hasEvent)).toBe(1);
    expect(e.screens[0].keys).toBeUndefined();
  });

  it('rows drop the cells of a removed column', () => {
    const n: ParfaitNode = {
      id: 't',
      kind: 'datatable',
      props: {
        columns: [{ id: 'c1', title: 'A' }],
        rows: [
          { c1: 'x', c2: 'gone' },
          { c2: 'gone' },
        ],
      },
    };
    D.pruneFollowing(n, 'rows', 'columns');
    expect(n.props!.rows).toEqual([{ c1: 'x' }, {}]);
  });
});

describe('hasBackgrounds', () => {
  it('finds a background in screens, overlays and components', () => {
    const d = doc();
    expect(D.hasBackgrounds(d)).toBe(false);
    const withBg: ParfaitNode = { id: 'bg', kind: 'container', props: { background: '#123456' } };
    d.components = [{ id: 'c', name: 'C', root: { id: 'cr', kind: 'container', children: [withBg] } }];
    expect(D.hasBackgrounds(d)).toBe(true);
    d.components = [];
    d.screens[0].overlays = [withBg];
    expect(D.hasBackgrounds(d)).toBe(true);
  });
});

describe('parts of a widget (a form, its groups and fields)', () => {
  const kinds: Record<string, import('./types').Kind> = {
    container: { name: 'container', label: 'Container', description: '', category: 'Layout', icon: '', container: true, palette: true, props: [], word: 'box' },
    text: { name: 'text', label: 'Text', description: '', category: 'Content', icon: '', palette: true, props: [], word: 'text' },
    form: {
      name: 'form',
      label: 'Form',
      description: '',
      category: 'Input',
      icon: '',
      owns: true,
      palette: true,
      props: [],
      word: 'form',
      template: [{ kind: 'formgroup', children: [{ kind: 'forminput', props: { title: 'Name' } }] }],
    },
    formgroup: { name: 'formgroup', label: 'Group', description: '', category: 'Input', icon: '', owns: true, parents: ['form'], palette: false, props: [], word: 'group', template: [{ kind: 'forminput' }] },
    forminput: { name: 'forminput', label: 'Input', description: '', category: 'Input', icon: '', parents: ['formgroup'], palette: false, props: [], word: 'input', create: { title: 'Input' } },
  };
  const kindOf = (n: string) => kinds[n];

  it('a form starts with the children of its template, each with a fresh id and its kind’s props', () => {
    const d = doc();
    const f = D.createNode(d, kinds.form, {}, kindOf);
    expect(f.children).toHaveLength(1);
    const g = f.children![0];
    expect(g.kind).toBe('formgroup');
    expect(g.children![0].kind).toBe('forminput');
    expect(g.children![0].props).toEqual({ title: 'Name' });
    const ids = new Set([f.id, g.id, g.children![0].id, ...D.allIds(d)]);
    expect(ids.size).toBe(3 + D.allIds(d).size);
    // A group added on its own takes its own template.
    expect(D.createNode(d, kinds.formgroup, {}, kindOf).children![0].props).toEqual({ title: 'Input' });
  });

  it('a container takes blocks, a form only its groups, a group only its fields', () => {
    expect(D.canHold(kinds.container, kinds.text)).toBe(true);
    expect(D.canHold(kinds.container, kinds.form)).toBe(true);
    expect(D.canHold(kinds.container, kinds.forminput)).toBe(false);
    expect(D.canHold(kinds.form, kinds.formgroup)).toBe(true);
    expect(D.canHold(kinds.form, kinds.forminput)).toBe(false);
    expect(D.canHold(kinds.form, kinds.text)).toBe(false);
    expect(D.canHold(kinds.formgroup, kinds.forminput)).toBe(true);
    expect(D.canHold(kinds.text, kinds.text)).toBe(false);
  });

  it('finds the form that owns a field', () => {
    const d = doc();
    const f = D.createNode(d, kinds.form, {}, kindOf);
    D.insertNode(d, 'n_root', 0, f);
    const input = f.children![0].children![0];
    expect(D.ownerOf(d, input.id, kindOf)?.id).toBe(f.id);
    expect(D.ownerOf(d, f.id, kindOf)).toBeNull();
  });
});

describe('the first design a visitor sees', () => {
  it('is the six-module sample the core holds to the invariant', async () => {
    const { readFileSync } = await import('node:fs');
    const { resolve } = await import('node:path');
    const core = readFileSync(resolve(__dirname, '../../../core/testdata/samples/launch.json'), 'utf8');
    const web = readFileSync(resolve(__dirname, 'launch.json'), 'utf8');
    expect(JSON.parse(web)).toEqual(JSON.parse(core));
  });
});
