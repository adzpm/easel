// Loads the Go core (WebAssembly) and wraps its JSON API.

import type { Box, EaselDocument, Export, Frame, Kind, PlayEvent, RenderResult } from './types';

interface CoreAPI {
  version: string;
  registry(): string;
  validate(doc: string): string;
  render(req: string): string;
  load(doc: string): string;
  renderLoaded(req: string): string;
  generate(doc: string): string;
  checkModule(path: string): string;
  migrate(doc: string): string;
  playStart(req: string): string;
  playSend(req: string): string;
  playStop(session: number): void;
}

declare const __CORE_WASM__: string;
declare const __CORE_EXEC__: string;

declare global {
  interface Window {
    easelCore?: CoreAPI;
    easelCoreReady?: () => void;
    Go?: new () => { importObject: WebAssembly.Imports; run(instance: WebAssembly.Instance): Promise<void> };
  }
}

/** A box as the core writes it: an array (see core.Box.MarshalJSON). */
type BoxTuple = [string, string, string, number, number, number, number, number, number, number, number, number, number, number, number, number, string, number];

/** Reads the boxes of a render result the core wrote as arrays. */
function readBoxes(r: RenderResult): RenderResult {
  r.boxes = (r.boxes as unknown as BoxTuple[]).map((t) => {
    const b: Box = {
      id: t[0],
      kind: t[2],
      depth: t[3],
      x: t[4],
      y: t[5],
      w: t[6],
      h: t[7],
      outer: { x: t[8], y: t[9], w: t[10], h: t[11] },
      inner: { x: t[12], y: t[13], w: t[14], h: t[15] },
    };
    if (t[1]) b.parent = t[1];
    if (t[16]) b.dir = t[16] as 'row' | 'column';
    if (t[17] & 1) b.overlay = true;
    if (t[17] & 2) b.focus = true;
    return b;
  });
  return r;
}

export class CoreError extends Error {
  problems: string[];
  constructor(message: string, problems: string[] = []) {
    super(message);
    this.problems = problems;
  }
}

function loadScript(src: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = src;
    s.onload = () => resolve();
    s.onerror = () => reject(new Error(`cannot load ${src}`));
    document.head.appendChild(s);
  });
}

/** Core is the loaded Go core. */
export class Core {
  readonly version: string;
  readonly kinds: Kind[];
  private api: CoreAPI;
  private byName: Map<string, Kind>;

  private constructor(api: CoreAPI) {
    this.api = api;
    this.version = api.version;
    this.kinds = JSON.parse(api.registry()) as Kind[];
    this.byName = new Map(this.kinds.map((k) => [k.name, k]));
  }

  /** Loads core/easel.<hash>.wasm.gz, decompressing it in the browser. */
  static async load(base = import.meta.env.BASE_URL): Promise<Core> {
    if (!window.Go) await loadScript(base + 'core/' + __CORE_EXEC__);
    const res = await fetch(base + 'core/' + __CORE_WASM__);
    if (!res.ok) throw new Error(`cannot load the easel core (${res.status})`);
    let bytes = await res.arrayBuffer();
    // Some servers send .gz files with Content-Encoding: gzip, and the
    // browser has already inflated them.
    const head = new Uint8Array(bytes, 0, 2);
    if (head[0] === 0x1f && head[1] === 0x8b) {
      bytes = await new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
    }
    const go = new window.Go!();
    const ready = new Promise<void>((resolve) => (window.easelCoreReady = resolve));
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    void go.run(instance);
    await ready;
    return new Core(window.easelCore!);
  }

  kind(name: string): Kind | undefined {
    return this.byName.get(name);
  }

  private call<T>(fn: (arg: string) => string, arg: unknown): T {
    const out = JSON.parse(fn(JSON.stringify(arg)));
    if (out && typeof out === 'object' && 'error' in out) throw new CoreError(out.error, out.problems ?? []);
    return out as T;
  }

  render(doc: EaselDocument, target: { screen?: string; component?: string }, width: number, height: number, show?: string[]): RenderResult {
    return readBoxes(this.call<RenderResult>((s) => this.api.render(s), { doc, ...target, width, height, show }));
  }

  /**
   * Validates a document (its JSON) and keeps it for renderLoaded. Throws
   * when the core rejects it: the editor loads every edit before it keeps
   * it.
   */
  load(docJSON: string): void {
    const out = JSON.parse(this.api.load(docJSON));
    if (out && typeof out === 'object' && 'error' in out) throw new CoreError(out.error, out.problems ?? []);
  }

  /** Renders the document load kept. */
  renderLoaded(target: { screen?: string; component?: string }, width: number, height: number, show?: string[]): RenderResult {
    return readBoxes(this.call<RenderResult>((s) => this.api.renderLoaded(s), { ...target, width, height, show }));
  }

  /** The document in the current version: earlier versions are migrated. Throws when the core rejects it. */
  migrate(doc: unknown): EaselDocument {
    return this.call<EaselDocument>((s) => this.api.migrate(s), doc);
  }

  /** Starts running a screen of the design (Play mode). */
  playStart(doc: EaselDocument, screen: string, width: number, height: number): Frame {
    const f = this.call<Frame>((s) => this.api.playStart(s), { doc, screen, width, height });
    readBoxes(f.result);
    return f;
  }

  /** Sends events to a running design; external is content another module rendered (see RenderResult.missing). */
  playSend(session: number, events: PlayEvent[], external?: Record<string, string>): Frame {
    const f = this.call<Frame>((s) => this.api.playSend(s), { session, events, external });
    readBoxes(f.result);
    return f;
  }

  playStop(session: number): void {
    this.api.playStop(session);
  }

  generate(doc: EaselDocument): Export {
    return this.call<Export>((s) => this.api.generate(s), doc);
  }

  /** Why path cannot be the Go module of an export, or "". */
  checkModule(path: string): string {
    return this.api.checkModule(path);
  }

  validate(doc: EaselDocument): void {
    this.call((s) => this.api.validate(s), doc);
  }
}
