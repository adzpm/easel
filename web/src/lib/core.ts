// Loads the Go core (WebAssembly) and wraps its JSON API.

import type { Box, ParfaitDocument, Export, ExternalRequest, Frame, Kind, PlayEvent, RenderResult, Springs } from './types';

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
  springs(): string;
  springPath(req: string): string;
}

declare const __CORE_WASM__: string;
declare const __CORE_EXEC__: string;
declare const __GLAMOUR_WASM__: string;

interface GlamourAPI {
  version: string;
  render(requests: string): string;
}

declare global {
  interface Window {
    parfaitCore?: CoreAPI;
    parfaitCoreReady?: () => void;
    parfaitGlamour?: GlamourAPI;
    parfaitGlamourReady?: () => void;
    /** Milliseconds a WebAssembly program may take to say it is ready. */
    parfaitReadyTimeout?: number;
    Go?: new () => GoRuntime;
    /** Tells the core's runtime the clock of the app Play runs (see PlayClock). */
    parfaitPlayClock?: (ns: number) => void;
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

/**
 * A file of the site the editor could not load. updated is set when the
 * server no longer has it: its name holds a hash of its content, so a page
 * that stayed open across a deploy asks for files the deploy removed. The
 * editor then says parfait was updated and asks for a reload, with the
 * project kept in this browser.
 */
export class AssetError extends Error {
  updated: boolean;
  constructor(message: string, updated: boolean) {
    super(message);
    this.updated = updated;
  }
}

/** The error for a file that did not load: whether the server still has it. */
async function assetError(url: string, what: string, status?: number): Promise<AssetError> {
  if (status === undefined) {
    try {
      status = (await fetch(url, { method: 'HEAD', cache: 'no-store' })).status;
    } catch {
      // offline: not an update
    }
  }
  if (status === 404 || status === 410) return new AssetError(`${what} of this page is no longer on the server: parfait was updated`, true);
  return new AssetError(`cannot load ${what}${status ? ` (${status})` : ': the network may be down'}`, false);
}

function loadScript(src: string, what: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = src;
    s.onload = () => resolve();
    s.onerror = () => void assetError(src, what).then(reject);
    document.head.appendChild(s);
  });
}

/** What of Go's wasm_exec a page uses. */
interface GoRuntime {
  importObject: WebAssembly.Imports;
  mem?: DataView;
  run(instance: WebAssembly.Instance): Promise<void>;
}

/**
 * The clock of the core's WebAssembly runtime. Outside Play it is the
 * browser's. While Play runs it is the running app's: Play moves the app's
 * clock with real time (catching up in one step when the browser was slow),
 * and the app tells the runtime each time it moves (parfaitPlayClock), so
 * that a command a widget makes to wait for time (a tea.Tick) starts from
 * the app's time, not from the moment the browser got round to it. The
 * app's clock never runs ahead of real time, so the runtime's clock only
 * ever falls behind the browser's, and goes back to it when Play stops.
 */
class PlayClock {
  /** The runtime's last reading of the browser's clock, in ns. */
  private last = 0n;
  /** The runtime's clock when Play started, or null outside Play. */
  private base: bigint | null = null;
  /** The app's clock, in ns since it started. */
  private now = 0n;

  /** Makes the runtime read its clock here. */
  patch(go: GoRuntime) {
    const gojs = go.importObject.gojs as Record<string, (sp: number) => void>;
    const real = gojs['runtime.nanotime1'];
    gojs['runtime.nanotime1'] = (sp: number) => {
      sp >>>= 0;
      if (this.base === null) {
        real(sp);
        this.last = go.mem!.getBigInt64(sp + 8, true);
        return;
      }
      go.mem!.setBigInt64(sp + 8, this.base + this.now, true);
    };
    window.parfaitPlayClock = (ns: number) => {
      this.now = BigInt(Math.round(ns));
    };
  }

  start() {
    this.base = this.last;
    this.now = 0n;
  }

  stop() {
    if (this.base !== null) this.last = this.base + this.now;
    this.base = null;
  }
}

const playClock = new PlayClock();

/** Fetches a gzip-compressed WebAssembly file of the site and runs it with Go's wasm_exec. */
async function runWasm(base: string, file: string, what: string, ready: (resolve: () => void) => void, patch?: (go: GoRuntime) => void): Promise<void> {
  if (!window.Go) await loadScript(base + 'core/' + __CORE_EXEC__, what);
  const url = base + 'core/' + file;
  let res: Response;
  try {
    res = await fetch(url);
  } catch {
    throw await assetError(url, what, 0);
  }
  if (!res.ok) throw await assetError(url, what, res.status);
  let bytes: ArrayBuffer;
  try {
    bytes = await res.arrayBuffer();
    // Some servers send .gz files with Content-Encoding: gzip, and the
    // browser has already inflated them.
    const head = new Uint8Array(bytes, 0, 2);
    if (head[0] === 0x1f && head[1] === 0x8b) {
      bytes = await new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
    }
  } catch (e) {
    console.error(`${what}:`, e);
    throw new AssetError(`${what} did not arrive whole (the download may have been cut short)`, false);
  }
  const go = new window.Go!();
  patch?.(go);
  const started = new Promise<void>((resolve) => ready(resolve));
  let instance: WebAssembly.Instance;
  try {
    ({ instance } = await WebAssembly.instantiate(bytes, go.importObject));
  } catch (e) {
    // A file cut short, or not a program at all: WebAssembly's own message
    // says where its bytes went wrong, which no one can act on.
    console.error(`${what}:`, e);
    throw new AssetError(`${what} did not arrive whole (the download may have been cut short)`, false);
  }
  // A program that ends, or panics, before it says it is ready never will
  // (another build under its name, from a cache); one that says nothing
  // for long is as good as stuck. Either way the page says so, and can try
  // again.
  const ended = go.run(instance).then(
    () => Promise.reject(new AssetError(`${what} stopped before it was ready`, false)),
    (e: unknown) => {
      console.error(`${what}:`, e);
      return Promise.reject(new AssetError(`${what} stopped before it was ready`, false));
    },
  );
  let timer = 0;
  const late = new Promise<never>((_, reject) => {
    timer = window.setTimeout(() => reject(new AssetError(`${what} did not start within ${readyTimeout() / 1000} seconds`, false)), readyTimeout());
  });
  try {
    await Promise.race([started, ended, late]);
  } finally {
    window.clearTimeout(timer);
  }
}

/** How long a program may take to say it is ready (the browser tests shorten it). */
function readyTimeout(): number {
  return window.parfaitReadyTimeout ?? 20000;
}

/**
 * Glamour, which renders Markdown blocks: a second WebAssembly binary, many
 * times the size of the core, that the editor loads only once a design has
 * a Markdown block.
 */
export class Glamour {
  private api: GlamourAPI;

  private constructor(api: GlamourAPI) {
    this.api = api;
  }

  /** Loads core/glamour.<hash>.wasm.gz. */
  static async load(base = import.meta.env.BASE_URL): Promise<Glamour> {
    await runWasm(base, __GLAMOUR_WASM__, 'the Markdown renderer', (resolve) => (window.parfaitGlamourReady = resolve));
    return new Glamour(window.parfaitGlamour!);
  }

  /** Renders what a frame missed: the content of each request, by its key. */
  render(requests: ExternalRequest[]): Record<string, string> {
    const out = JSON.parse(this.api.render(JSON.stringify(requests)));
    if (out && typeof out === 'object' && 'error' in out) throw new Error(out.error);
    return out.content as Record<string, string>;
  }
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

  /** Loads core/parfait.<hash>.wasm.gz, decompressing it in the browser. */
  static async load(base = import.meta.env.BASE_URL): Promise<Core> {
    await runWasm(base, __CORE_WASM__, 'the parfait core', (resolve) => (window.parfaitCoreReady = resolve), (go) => playClock.patch(go));
    return new Core(window.parfaitCore!);
  }

  kind(name: string): Kind | undefined {
    return this.byName.get(name);
  }

  private call<T>(fn: (arg: string) => string, arg: unknown): T {
    const out = JSON.parse(fn(JSON.stringify(arg)));
    if (out && typeof out === 'object' && 'error' in out) throw new CoreError(out.error, out.problems ?? []);
    return out as T;
  }

  render(doc: ParfaitDocument, target: { screen?: string; component?: string }, width: number, height: number, show?: string[]): RenderResult {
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

  /**
   * Renders the document load kept. select is the selected node (a form
   * shows the group that holds it); external is content other modules
   * rendered (see RenderResult.missing).
   */
  renderLoaded(
    target: { screen?: string; component?: string },
    width: number,
    height: number,
    show?: string[],
    select?: string,
    external?: Record<string, string>,
    replay?: Record<string, number>,
  ): RenderResult {
    return readBoxes(this.call<RenderResult>((s) => this.api.renderLoaded(s), { ...target, width, height, show, select, external, replay }));
  }

  /** The spring presets and the ranges of frequency and damping. */
  get springs(): Springs {
    this.springInfo ??= JSON.parse(this.api.springs()) as Springs;
    return this.springInfo;
  }
  private springInfo?: Springs;

  /** Where a spring puts a block frame by frame, in cells, as it moves from from to to. */
  springPath(from: number, to: number, frequency: number, damping: number): number[] {
    return this.call<number[]>((s) => this.api.springPath(s), { from, to, frequency, damping });
  }

  /** The document in the current version: earlier versions are migrated. Throws when the core rejects it. */
  migrate(doc: unknown): ParfaitDocument {
    return this.call<ParfaitDocument>((s) => this.api.migrate(s), doc);
  }

  /** Starts running a screen of the design (Play mode). */
  playStart(doc: ParfaitDocument, screen: string, width: number, height: number, external?: Record<string, string>): Frame {
    playClock.start();
    let f: Frame;
    try {
      f = this.call<Frame>((s) => this.api.playStart(s), { doc, screen, width, height, external });
    } catch (e) {
      playClock.stop();
      throw e;
    }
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
    playClock.stop();
  }

  generate(doc: ParfaitDocument): Export {
    return this.call<Export>((s) => this.api.generate(s), doc);
  }

  /** Why path cannot be the Go module of an export, or "". */
  checkModule(path: string): string {
    return this.api.checkModule(path);
  }

  validate(doc: ParfaitDocument): void {
    this.call((s) => this.api.validate(s), doc);
  }
}
