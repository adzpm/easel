// Operations on a parfait document. They mutate the document in place; the
// editor takes a snapshot for undo before each edit.

import type { Action, Binding, Component, ParfaitDocument, ParfaitNode, Kind, ListItem, PropValue, Screen, Target, Template } from './types';

export const FORMAT = 'parfait';
export const VERSION = 5;

// Note: never write `(x.list ??= []).push(v)` here. On Svelte state the
// assigned array is wrapped in a proxy and the original is not watched.

/** Deep copy of plain JSON data (works on Svelte state proxies too). */
export function clone<T>(v: T): T {
  return JSON.parse(JSON.stringify(v)) as T;
}

function randomId(prefix: string): string {
  const bytes = new Uint8Array(6);
  crypto.getRandomValues(bytes);
  return prefix + Array.from(bytes, (b) => (b % 36).toString(36)).join('');
}

/** Every ID in use in the document. */
export function allIds(doc: ParfaitDocument): Set<string> {
  const ids = new Set<string>();
  const walk = (n: ParfaitNode) => {
    ids.add(n.id);
    n.children?.forEach(walk);
  };
  for (const s of doc.screens) {
    ids.add(s.id);
    walk(s.root);
    s.overlays?.forEach(walk);
    s.keys?.forEach((b) => ids.add(b.id));
  }
  for (const c of doc.components ?? []) {
    ids.add(c.id);
    walk(c.root);
  }
  doc.keys?.forEach((b) => ids.add(b.id));
  return ids;
}

/** Whether a block of the document has a background color. */
export function hasBackgrounds(doc: ParfaitDocument): boolean {
  const has = (n: ParfaitNode): boolean => !!n.props?.background || (n.children ?? []).some(has);
  return doc.screens.some((s) => has(s.root) || (s.overlays ?? []).some(has)) || (doc.components ?? []).some((c) => has(c.root));
}

/** Whether a document has a block of a kind, on a screen or in a component. */
export function hasKind(doc: ParfaitDocument, kind: string): boolean {
  const has = (n: ParfaitNode): boolean => n.kind === kind || (n.children ?? []).some(has);
  return doc.screens.some((s) => has(s.root) || (s.overlays ?? []).some(has)) || (doc.components ?? []).some((c) => has(c.root));
}

export function newId(doc: ParfaitDocument, prefix = 'n'): string {
  const ids = allIds(doc);
  let id = randomId(prefix);
  while (ids.has(id)) id = randomId(prefix);
  return id;
}

/** Deep copy of a node with fresh IDs. */
export function cloneNode(doc: ParfaitDocument, node: ParfaitNode, taken = allIds(doc), ids?: Map<string, string>): ParfaitNode {
  const copy = clone(node) as ParfaitNode;
  const renew = (n: ParfaitNode) => {
    let id = randomId('n');
    while (taken.has(id)) id = randomId('n');
    taken.add(id);
    ids?.set(n.id, id);
    n.id = id;
    n.children?.forEach(renew);
  };
  renew(copy);
  return copy;
}

/** The IDs of a node and of its descendants. */
function subtreeIds(n: ParfaitNode, out = new Set<string>()): Set<string> {
  out.add(n.id);
  n.children?.forEach((c) => subtreeIds(c, out));
  return out;
}

/**
 * Rewrites the widget paths of a screen with fn (null drops a path): its
 * focus order, and the widgets its event bindings are about (a binding
 * whose widget goes goes with it).
 */
function rewriteFocus(screen: Screen | undefined, fn: (parts: string[]) => string[] | null) {
  if (!screen) return;
  if (screen.focus) {
    const out: string[] = [];
    for (const p of screen.focus) {
      const next = fn(p.split('/'));
      if (next) out.push(next.join('/'));
    }
    screen.focus = out;
  }
  if (screen.keys) {
    screen.keys = screen.keys.filter((b) => {
      if ((b.action === 'widget' || b.action === 'animate') && b.target) {
        const next = fn(b.target.split('/'));
        if (!next) return false;
        b.target = next.join('/');
      }
      if (!b.event) return true;
      const next = fn(b.event.path.split('/'));
      if (next) b.event.path = next.join('/');
      return !!next;
    });
  }
}

/** The widget a path leads to on a screen (see the focus order), or null. */
export function widgetAt(doc: ParfaitDocument, s: Screen, path: string): ParfaitNode | null {
  const find = (roots: ParfaitNode[], id: string): ParfaitNode | null => {
    for (const r of roots) {
      if (r.id === id) return r;
      if (r.kind === 'instance') continue;
      const f = find(r.children ?? [], id);
      if (f) return f;
    }
    return null;
  };
  let roots: ParfaitNode[] = [s.root, ...(s.overlays ?? [])];
  const ids = path.split('/');
  for (let i = 0; i < ids.length; i++) {
    const n = find(roots, ids[i]);
    if (!n) return null;
    if (i === ids.length - 1) return n;
    if (n.kind !== 'instance') return null;
    const c = doc.components?.find((x) => x.id === n.props?.component);
    if (!c) return null;
    roots = [c.root];
  }
  return null;
}

/**
 * Drops the event bindings whose widget is gone, or no longer has the
 * event (hasEvent tells), and returns how many it dropped.
 */
export function pruneEvents(doc: ParfaitDocument, hasEvent: (kind: string, event: string) => boolean): number {
  let n = 0;
  for (const s of doc.screens) {
    if (!s.keys?.some((b) => b.event)) continue;
    s.keys = s.keys.filter((b) => {
      if (!b.event) return true;
      const w = widgetAt(doc, s, b.event.path);
      // "Came to rest" is the event of any block with motion.
      const ok = !!w && (b.event.name === 'rest' ? !!w.motion : hasEvent(w.kind, b.event.name));
      if (!ok) n++;
      return ok;
    });
    if (!s.keys.length) delete s.keys;
  }
  return n;
}

/**
 * Drops the bindings that animate a block when the block is gone or has no
 * motion any more, and returns how many.
 */
export function pruneAnimations(doc: ParfaitDocument): number {
  let n = 0;
  for (const s of doc.screens) {
    if (!s.keys?.some((b) => b.action === 'animate')) continue;
    s.keys = s.keys.filter((b) => {
      if (b.action !== 'animate') return true;
      const ok = !!widgetAt(doc, s, b.target ?? '')?.motion;
      if (!ok) n++;
      return ok;
    });
    if (!s.keys.length) delete s.keys;
  }
  return n;
}

/**
 * Drops the bindings that tell a widget something when the widget is gone,
 * or no longer takes that verb (hasVerb tells), and returns how many.
 */
export function pruneWidgetActions(doc: ParfaitDocument, hasVerb: (kind: string, verb: string) => boolean): number {
  let n = 0;
  for (const s of doc.screens) {
    if (!s.keys?.some((b) => b.action === 'widget')) continue;
    s.keys = s.keys.filter((b) => {
      if (b.action !== 'widget') return true;
      const w = widgetAt(doc, s, b.target ?? '');
      const ok = !!w && hasVerb(w.kind, b.verb ?? '');
      if (!ok) n++;
      return ok;
    });
    if (!s.keys.length) delete s.keys;
  }
  return n;
}

/** Drops the cells of a following list (rows) whose item (column) is gone. */
export function pruneFollowing(node: ParfaitNode, name: string, follows: string): void {
  const rows = node.props?.[name];
  if (!Array.isArray(rows)) return;
  const cols = node.props?.[follows];
  const ids = new Set(Array.isArray(cols) ? (cols as ListItem[]).map((c) => String(c.id)) : []);
  setProp(
    node,
    name,
    (rows as ListItem[]).map((r) => Object.fromEntries(Object.entries(r).filter(([k]) => ids.has(k)))),
  );
}

/**
 * Drops the focus paths that no longer lead to a widget that can take the
 * keyboard, and repeated ones: no dead path stays in a saved document.
 * focusable tells which kinds take the keyboard.
 */
export function pruneFocus(doc: ParfaitDocument, focusable: (kind: string) => boolean): void {
  for (const s of doc.screens) {
    if (!s.focus) continue;
    const seen = new Set<string>();
    const keep = s.focus.filter((path) => {
      if (seen.has(path)) return false;
      seen.add(path);
      const n = widgetAt(doc, s, path);
      return !!n && focusable(n.kind);
    });
    if (keep.length) s.focus = keep;
    else delete s.focus;
  }
}

/** Where a node lives. */
export interface Place {
  node: ParfaitNode;
  parent: ParfaitNode | null;
  /** The array holding the node: a parent's children or a screen's overlays. */
  list: ParfaitNode[] | null;
  index: number;
  screen?: Screen;
  component?: Component;
  root: boolean;
  overlay: boolean;
}

export function roots(doc: ParfaitDocument, target: Target): ParfaitNode[] {
  if (target.type === 'screen') {
    const s = doc.screens.find((x) => x.id === target.id);
    return s ? [s.root, ...(s.overlays ?? [])] : [];
  }
  const c = doc.components?.find((x) => x.id === target.id);
  return c ? [c.root] : [];
}

export function findNode(doc: ParfaitDocument, id: string): Place | null {
  const search = (n: ParfaitNode, parent: ParfaitNode | null, list: ParfaitNode[] | null, index: number): Omit<Place, 'root' | 'overlay'> | null => {
    if (n.id === id) return { node: n, parent, list, index };
    const kids = n.children ?? [];
    for (let i = 0; i < kids.length; i++) {
      const r = search(kids[i], n, kids, i);
      if (r) return r;
    }
    return null;
  };
  for (const s of doc.screens) {
    const r = search(s.root, null, null, 0);
    if (r) return { ...r, screen: s, root: r.node === s.root, overlay: false };
    const overlays = s.overlays ?? [];
    for (let i = 0; i < overlays.length; i++) {
      const o = search(overlays[i], null, overlays, i);
      if (o) return { ...o, screen: s, root: false, overlay: o.node === overlays[i] };
    }
  }
  for (const c of doc.components ?? []) {
    const r = search(c.root, null, null, 0);
    if (r) return { ...r, component: c, root: r.node === c.root, overlay: false };
  }
  return null;
}

export function isAncestor(ancestor: ParfaitNode, id: string): boolean {
  if (ancestor.id === id) return true;
  return (ancestor.children ?? []).some((c) => isAncestor(c, id));
}

/**
 * Creates a node of a kind with the props it starts with, and the children
 * of its template (a form starts with a group and a field). kindOf finds
 * the kinds of the template's children.
 */
export function createNode(
  doc: ParfaitDocument,
  kind: Kind,
  extra: Record<string, PropValue> = {},
  kindOf: (name: string) => Kind | undefined = () => undefined,
): ParfaitNode {
  const props = { ...(clone(kind.create ?? {}) as Record<string, PropValue>), ...extra };
  const n: ParfaitNode = { id: newId(doc), kind: kind.name };
  if (Object.keys(props).length) n.props = props;
  if (kind.container) n.children = [];
  const taken = allIds(doc);
  taken.add(n.id);
  const build = (ts: Template[]): ParfaitNode[] =>
    ts.map((t) => {
      const k = kindOf(t.kind);
      const c: ParfaitNode = { id: freshId(taken), kind: t.kind };
      const p = { ...(clone(k?.create ?? {}) as Record<string, PropValue>), ...(clone(t.props ?? {}) as Record<string, PropValue>) };
      if (Object.keys(p).length) c.props = p;
      const kids = t.children?.length ? build(t.children) : build(k?.template ?? []);
      if (kids.length) c.children = kids;
      return c;
    });
  if (kind.template?.length) n.children = build(kind.template);
  return n;
}

/** A new node ID, not in taken, which it joins. */
function freshId(taken: Set<string>): string {
  let id = randomId('n');
  while (taken.has(id)) id = randomId('n');
  taken.add(id);
  return id;
}

/**
 * Whether a node of kind child can sit in one of kind parent: a container
 * takes blocks, a kind that owns parts (a form) takes only its parts (its
 * groups), and a part goes nowhere else.
 */
export function canHold(parent: Kind | undefined, child: Kind | undefined): boolean {
  if (!parent || !child) return false;
  if (parent.owns) return !!child.parents?.includes(parent.name);
  return !!parent.container && !child.parents?.length;
}

/** The outermost node of a document that owns the node id as a part (the form of a field), or null. */
export function ownerOf(doc: ParfaitDocument, id: string, kindOf: (name: string) => Kind | undefined): ParfaitNode | null {
  let p = findNode(doc, id);
  let owner: ParfaitNode | null = null;
  while (p?.parent) {
    if (kindOf(p.parent.kind)?.owns) owner = p.parent;
    p = findNode(doc, p.parent.id);
  }
  return owner;
}

export function insertNode(doc: ParfaitDocument, parentId: string, index: number, node: ParfaitNode): void {
  const p = findNode(doc, parentId);
  if (!p) throw new Error('no parent ' + parentId);
  if (!p.node.children) p.node.children = [];
  const kids = p.node.children;
  kids.splice(Math.max(0, Math.min(index, kids.length)), 0, node);
}

/** Removes a node (not a root) and returns it. */
export function removeNode(doc: ParfaitDocument, id: string): ParfaitNode | null {
  const p = findNode(doc, id);
  if (!p || !p.list) return null;
  p.list.splice(p.index, 1);
  if (p.parent && p.parent.children?.length === 0) p.parent.children = [];
  return p.node;
}

/** Moves a node into a container at an index (counted before the move). */
export function moveNode(doc: ParfaitDocument, id: string, parentId: string, index: number): boolean {
  const from = findNode(doc, id);
  const to = findNode(doc, parentId);
  if (!from || !from.list || !to || isAncestor(from.node, parentId)) return false;
  let i = index;
  if (from.parent && from.parent.id === parentId && from.index < index) i--;
  from.list.splice(from.index, 1);
  if (!to.node.children) to.node.children = [];
  const kids = to.node.children;
  kids.splice(Math.max(0, Math.min(i, kids.length)), 0, from.node);
  return true;
}

export function setProp(node: ParfaitNode, name: string, value: PropValue | undefined): void {
  if (value === undefined) {
    if (node.props) delete node.props[name];
    if (node.props && Object.keys(node.props).length === 0) delete node.props;
    return;
  }
  // Assign, then read back: on Svelte state the stored value is a proxy.
  if (!node.props) node.props = {};
  node.props[name] = value;
}

/** Wraps a node in a new container that takes its place. */
export function wrapNode(doc: ParfaitDocument, id: string, direction: 'row' | 'column'): ParfaitNode | null {
  const p = findNode(doc, id);
  if (!p || !p.list) return null;
  const box: ParfaitNode = { id: newId(doc), kind: 'container', children: [p.node] };
  if (direction === 'row') box.props = { direction: 'row' };
  const w = p.node.props?.width;
  if (w) setProp(box, 'width', clone(w));
  if (p.overlay) {
    movePlacement(p.node, box);
    retarget(doc, p.node.id, box.id);
  }
  p.list[p.index] = box;
  return box;
}

/** Points the bindings that show or hide an overlay at its new root. */
export function retarget(doc: ParfaitDocument, from: string, to: string): void {
  for (const s of doc.screens) for (const b of s.keys ?? []) if (b.action === 'overlay' && b.target === from) b.target = to;
}

/**
 * Removes the bindings whose screen or overlay is gone and returns how many
 * it removed: deleting a screen or an overlay takes its bindings along.
 */
export function dropDanglingBindings(doc: ParfaitDocument): number {
  const screens = new Set(doc.screens.map((s) => s.id));
  let n = 0;
  const keep = (b: Binding, overlays?: Set<string>) => {
    const ok = b.action === 'screen' ? screens.has(b.target ?? '') : b.action === 'overlay' ? !!overlays?.has(b.target ?? '') : true;
    if (!ok) n++;
    return ok;
  };
  if (doc.keys) doc.keys = doc.keys.filter((b) => keep(b));
  for (const s of doc.screens) {
    const overlays = new Set((s.overlays ?? []).map((o) => o.id));
    if (s.keys) s.keys = s.keys.filter((b) => keep(b, overlays));
  }
  return n;
}

/** A new binding with a fresh ID. */
export function newBinding(doc: ParfaitDocument, name: string, keys: string[], action: Action, target?: string): Binding {
  const b: Binding = { id: newId(doc, 'k'), name, keys, action };
  if (target) b.target = target;
  return b;
}

/** The props that place the root of an overlay on the screen. */
export const PLACEMENT = ['anchor', 'offsetX', 'offsetY', 'hidden'] as const;

/** Moves an overlay's placement from one node to another. */
export function movePlacement(from: ParfaitNode, to: ParfaitNode, keep = false): void {
  for (const k of PLACEMENT) {
    const v = from.props?.[k];
    if (v === undefined) continue;
    setProp(to, k, v);
    if (!keep) setProp(from, k, undefined);
  }
}

/** Replaces a container by its children. */
export function unwrapNode(doc: ParfaitDocument, id: string): boolean {
  const p = findNode(doc, id);
  if (!p || !p.list || !p.node.children) return false;
  const kids = p.node.children ?? [];
  if (p.overlay) {
    for (const k of kids) movePlacement(p.node, k, true);
    if (kids.length) retarget(doc, p.node.id, kids[0].id);
  }
  p.list.splice(p.index, 1, ...kids);
  return true;
}

/** Turns a node into a component and leaves an instance in its place. */
export function makeComponent(doc: ParfaitDocument, id: string, name: string): Component | null {
  const p = findNode(doc, id);
  if (!p || !p.list) return null;
  const comp: Component = { id: newId(doc, 'c'), name, root: p.node };
  const inst: ParfaitNode = { id: newId(doc), kind: 'instance', props: { component: comp.id } };
  if (p.overlay) {
    movePlacement(p.node, inst);
    retarget(doc, p.node.id, inst.id);
  }
  // The widgets it holds keep their place in the focus order, now through
  // the instance.
  const moved = subtreeIds(p.node);
  rewriteFocus(p.screen, (parts) => (moved.has(parts[0]) ? [inst.id, ...parts] : parts));
  p.list[p.index] = inst;
  if (!doc.components) doc.components = [];
  doc.components.push(comp);
  return comp;
}

/** Replaces an instance with a copy of its component's tree. */
export function detachInstance(doc: ParfaitDocument, id: string): ParfaitNode | null {
  const p = findNode(doc, id);
  if (!p || !p.list || p.node.kind !== 'instance') return null;
  const comp = doc.components?.find((c) => c.id === p.node.props?.component);
  if (!comp) return null;
  const ids = new Map<string, string>();
  const copy = cloneNode(doc, comp.root, allIds(doc), ids);
  if (p.overlay) {
    for (const k of PLACEMENT) setProp(copy, k, undefined);
    movePlacement(p.node, copy);
    retarget(doc, p.node.id, copy.id);
  }
  // The widgets of the copy keep the place the instance's widgets had in
  // the focus order.
  rewriteFocus(p.screen, (parts) => {
    if (parts[0] !== p.node.id) return parts;
    const first = ids.get(parts[1]);
    return first ? [first, ...parts.slice(2)] : null;
  });
  p.list[p.index] = copy;
  return copy;
}

/** The IDs of the components a tree uses, directly or through others. */
export function usedComponents(nodes: ParfaitNode[], components: Component[]): Set<string> {
  const byId = new Map(components.map((c) => [c.id, c]));
  const used = new Set<string>();
  const walk = (n: ParfaitNode) => {
    const ref = n.kind === 'instance' ? n.props?.component : undefined;
    if (typeof ref === 'string' && !used.has(ref)) {
      used.add(ref);
      const c = byId.get(ref);
      if (c) walk(c.root);
    }
    n.children?.forEach(walk);
  };
  nodes.forEach(walk);
  return used;
}

/** A component as JSON without its node IDs, to compare two copies. */
function shape(c: Component): string {
  return JSON.stringify({ name: c.name, root: c.root }, (k, v) => (k === 'id' ? undefined : v));
}

function remapRefs(n: ParfaitNode, map: Map<string, string>) {
  const ref = n.kind === 'instance' ? n.props?.component : undefined;
  if (typeof ref === 'string' && map.has(ref)) setProp(n, 'component', map.get(ref)!);
  n.children?.forEach((c) => remapRefs(c, map));
}

/**
 * Brings blocks copied from any parfait document into this one. The
 * components they use, also through other components, come along; one
 * that this document already has unchanged is shared, and one whose ID is
 * taken here by something else gets a new ID. Returns the copies to insert.
 */
export function importNodes(doc: ParfaitDocument, nodes: ParfaitNode[], components: Component[]): ParfaitNode[] {
  const taken = allIds(doc);
  const map = new Map<string, string>();
  const incoming = components.filter((c) => usedComponents(nodes, components).has(c.id));
  const added: Component[] = [];
  for (const c of incoming) {
    const local = doc.components?.find((x) => x.id === c.id);
    if (local && shape(local) === shape(c)) continue;
    let id = c.id;
    if (taken.has(id)) {
      id = randomId('c');
      while (taken.has(id)) id = randomId('c');
      map.set(c.id, id);
    }
    taken.add(id);
    added.push({ id, name: c.name, root: cloneNode(doc, c.root, taken) });
  }
  for (const c of added) {
    remapRefs(c.root, map);
    if (!doc.components) doc.components = [];
    doc.components.push(c);
  }
  return nodes.map((n) => {
    const copy = cloneNode(doc, n, taken);
    remapRefs(copy, map);
    return copy;
  });
}

/** Instances of a component anywhere in the document. */
export function instancesOf(doc: ParfaitDocument, componentId: string): ParfaitNode[] {
  const out: ParfaitNode[] = [];
  const walk = (n: ParfaitNode) => {
    if (n.kind === 'instance' && n.props?.component === componentId) out.push(n);
    n.children?.forEach(walk);
  };
  for (const s of doc.screens) {
    walk(s.root);
    s.overlays?.forEach(walk);
  }
  for (const c of doc.components ?? []) walk(c.root);
  return out;
}

/** Whether placing an instance of componentId inside target would make a component contain itself. */
export function wouldCycle(doc: ParfaitDocument, target: Target, componentId: string): boolean {
  if (target.type !== 'component') return false;
  if (target.id === componentId) return true;
  const comp = doc.components?.find((c) => c.id === componentId);
  if (!comp) return false;
  let found = false;
  const walk = (n: ParfaitNode) => {
    if (found) return;
    if (n.kind === 'instance' && typeof n.props?.component === 'string') {
      if (wouldCycle(doc, target, n.props.component)) found = true;
    }
    n.children?.forEach(walk);
  };
  walk(comp.root);
  return found;
}

export function uniqueName(taken: string[], base: string): string {
  if (!taken.includes(base)) return base;
  for (let i = 2; ; i++) if (!taken.includes(`${base} ${i}`)) return `${base} ${i}`;
}

/** Empties a document object in place, keeping the same object. */
export function replaceDocument(target: ParfaitDocument, next: ParfaitDocument): void {
  for (const k of Object.keys(target)) delete (target as unknown as Record<string, unknown>)[k];
  Object.assign(target, clone(next));
}

export function newScreen(doc: ParfaitDocument, name: string): Screen {
  return {
    id: newId(doc, 's'),
    name,
    root: {
      id: newId(doc),
      kind: 'container',
      props: { width: { mode: 'fill' }, height: { mode: 'fill' } },
      children: [],
    },
  };
}

/** The document a new project starts with. */
export function starterDocument(): ParfaitDocument {
  return {
    format: FORMAT,
    version: VERSION,
    name: 'My app',
    keys: [{ id: 'k_quit', name: 'Quit', keys: ['q', 'ctrl+c'], help: 'quit', action: 'quit' }],
    screens: [
      {
        id: 's_main',
        name: 'Main',
        root: {
          id: 'n_root',
          kind: 'container',
          name: 'App',
          props: { width: { mode: 'fill' }, height: { mode: 'fill' }, padding: [1, 2, 1, 2] },
          children: [
            { id: 'n_title', kind: 'text', name: 'Title', props: { text: 'Hello from parfait', bold: true, foreground: '#c4b5fd' } },
            {
              id: 'n_intro',
              kind: 'text',
              name: 'Intro',
              props: {
                text: 'Drag blocks in from the left, size them on the canvas, then export the Go code.',
                width: { mode: 'fill' },
                margin: [1, 0, 0, 0],
              },
            },
            { id: 'n_space', kind: 'spacer' },
            { id: 'n_help', kind: 'text', name: 'Help', props: { text: 'q quit', faint: true } },
          ],
        },
      },
    ],
    components: [],
  };
}

/** A short label for a node in the layer tree, from its kind's metadata. */
export function nodeLabel(doc: ParfaitDocument, n: ParfaitNode, kind?: Kind): string {
  if (n.name) return n.name;
  if (!kind) return n.kind;
  const prop = kind.nameProp ? kind.props.find((p) => p.name === kind.nameProp) : undefined;
  if (prop) {
    const v = n.props?.[prop.name] ?? prop.default;
    if (prop.type === 'component') {
      const c = doc.components?.find((x) => x.id === v);
      return c ? c.name : 'Missing component';
    }
    if (typeof v === 'string') {
      const line = v.split('\n')[0].trim();
      if (line) return line.length > 28 ? line.slice(0, 27) + '…' : line;
    }
  }
  if (kind.variant) {
    const p = kind.props.find((x) => x.name === kind.variant!.prop);
    const v = String(n.props?.[kind.variant.prop] ?? p?.default ?? '');
    if (kind.variant.labels[v]) return kind.variant.labels[v];
  }
  return kind.label;
}
