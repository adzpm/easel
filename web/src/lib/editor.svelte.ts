// The editor state: the document, what the canvas shows, the selection, the
// undo history and the edit actions every part of the UI calls.

import { untrack } from 'svelte';
import { AssetError, Core, CoreError, Glamour } from './core';
import * as D from './doc';
import launch from './launch.json';
import { download, MOD as MOD_KEY } from './files';
import type {
  Action,
  Binding,
  Component,
  ParfaitDocument,
  ParfaitNode,
  ExternalRequest,
  Frame,
  Kind,
  Motion,
  PlayEvent,
  PropValue,
  RenderResult,
  Size,
  Target,
  VerbSpec,
} from './types';

/** How a binding's action leaves its screen, for the editor's messages ('' when it does not). */
export const LEAVES: Partial<Record<Action, string>> = { screen: 'shows another screen', back: 'goes back', quit: 'quits' };

export const STORAGE_KEY = 'parfait.document.v1';
/** Where a stored project that could not be opened is kept, untouched. */
export const BACKUP_PREFIX = 'parfait.document.v1.unreadable.';
/** Where a stored project of an earlier document version is kept, as it was, when it is first migrated. */
export const MIGRATED_PREFIX = 'parfait.document.v1.before-version-';
const CLIP_MARK = 'parfait-clipboard';
/**
 * Where the project was stored while parfait was called easel. It is read when
 * nothing is stored under STORAGE_KEY yet, and never written.
 */
const FORMER_STORAGE_KEY = 'easel.document.v1';

export interface SizePreset {
  label: string;
  w: number;
  h: number;
}

export const SIZE_PRESETS: SizePreset[] = [
  { label: '80×24', w: 80, h: 24 },
  { label: '100×30', w: 100, h: 30 },
  { label: '120×40', w: 120, h: 40 },
];

/** What is being dragged. */
export type DragItem =
  | { type: 'new'; kind: string }
  | { type: 'instance'; component: string }
  | { type: 'move'; id: string };

/** Where a drop would land. */
export interface DropTarget {
  zone: 'canvas' | 'layers';
  parentId: string;
  index: number;
  /** For the layer tree: the row the indicator is drawn at. */
  row?: { id: string; pos: 'before' | 'after' | 'inside'; depth: number };
  /** Set when what is dragged cannot go where the pointer is: why, for the status line. */
  refused?: string;
}

/** A step of the undo history: the document's JSON, and what the editor showed. */
interface Snapshot {
  doc: string;
  target: Target;
  selection: string | null;
}

/** The document in parsed JSON: a design, or the browser storage wrapper. */
export function documentOf(v: unknown): ParfaitDocument {
  if (v && typeof v === 'object' && !('format' in v) && 'doc' in v && v.doc && typeof v.doc === 'object') {
    return v.doc as ParfaitDocument;
  }
  return v as ParfaitDocument;
}

/**
 * The text to download from the recovery screen: the document alone when
 * the stored text holds one, so that Open reads it, and the raw text
 * otherwise.
 */
export function recoveryFile(raw: string): string {
  try {
    const doc = documentOf(JSON.parse(raw));
    if (doc && typeof doc === 'object') return JSON.stringify(doc, null, 2) + '\n';
  } catch {
    // not JSON: keep every byte
  }
  return raw;
}

/**
 * What changed for a document made with an earlier parfait: each note only
 * when the document has what it is about.
 */
export function migrationNote(version: number, backgrounds: boolean, progress = false, lists = false): string {
  const changes: string[] = [];
  if (version <= 1) changes.push('it now quits on q and ctrl+c through an app key binding');
  if (version <= 2 && backgrounds) changes.push('backgrounds now fill the gaps between blocks');
  if (version <= 4 && progress) changes.push('progress bars now fill to their percent with their own spring as their screen shows');
  if (version <= 4 && lists) changes.push('a list too short for its title, help and "No items." now draws only its height (its last lines go)');
  if (!changes.length) return 'It was made with an earlier parfait and opens as it was.';
  return `It was made with an earlier parfait: ${changes.join(', and ')}.`;
}

export class Editor {
  readonly core: Core;
  /**
   * The document. It is a plain object, not a deep reactive one: edits
   * change it in place, then replace it by a fresh copy (see commit), so
   * what reads it follows every edit without tracking each of its
   * thousands of values.
   */
  /** The first design a visitor sees: the six-module sample (core/testdata/samples/launch.json). */
  doc = $state.raw<ParfaitDocument>(D.clone(launch as unknown as ParfaitDocument));
  /** Counts the documents loaded into the core; the canvas follows it. */
  docVersion = $state(0);
  /** The JSON of the document the core holds. */
  private current = '';
  target = $state<Target>({ type: 'screen', id: 's_main' });
  selection = $state<string | null>(null);
  size = $state({ w: 80, h: 24 });
  /** The containers folded in the layer tree (replaced whole by fold). */
  collapsed = $state.raw<Record<string, boolean>>({});

  /** Folds or unfolds a container in the layer tree. */
  fold(id: string, on: boolean) {
    this.collapsed = { ...this.collapsed, [id]: on };
  }
  status = $state<{ text: string; tone: 'info' | 'error'; at: number } | null>(null);
  exportOpen = $state(false);
  zoom = $state(1);
  renaming = $state<string | null>(null);
  /** Asks the properties panel to focus a field ('content' for the main one). */
  focusProp = $state<string | null>(null);

  drag = $state<{ item: DragItem; x: number; y: number; label: string } | null>(null);
  drop = $state<DropTarget | null>(null);

  canUndo = $state(false);
  canRedo = $state(false);
  private past: Snapshot[] = [];
  private future: Snapshot[] = [];
  private lastKey = '';
  private lastTime = 0;
  private clipboard: string | null = null;
  private saveTimer: ReturnType<typeof setTimeout> | undefined;

  /**
   * Set when the project stored in this browser could not be opened. The
   * editor then shows a recovery screen and saves nothing until the user
   * chooses what to do; the stored text is kept under backupKey.
   */
  recovery = $state<{ message: string; raw: string; backupKey: string } | null>(null);
  /** Set when another tab saved the project: this tab stops saving. */
  conflict = $state(false);
  private lastWritten: string | null = null;
  private saveFailed = false;

  /**
   * The project as an earlier parfait stored it, when this browser had no
   * room to keep it beside the migrated one: the editor saves nothing here
   * (which would overwrite it) until the user downloads it or lets it go.
   */
  unsavedOriginal = $state<{ raw: string; version: number } | null>(null);

  /** Downloads the original the browser could not keep, then saves as usual. */
  downloadOriginal() {
    const o = this.unsavedOriginal;
    if (!o) return;
    download(`project-before-version-${o.version + 1}.parfait.json`, recoveryFile(o.raw), 'application/json');
    this.releaseOriginal();
  }

  /** Lets the original go: the project saves in this browser again. */
  releaseOriginal() {
    this.unsavedOriginal = null;
    this.flush();
  }

  /** The version of the stored project when it had to be migrated. */
  private savedVersion = 0;

  constructor(core: Core) {
    this.core = core;
    let savedKey = STORAGE_KEY;
    let saved = typeof localStorage !== 'undefined' ? localStorage.getItem(STORAGE_KEY) : null;
    if (saved === null && typeof localStorage !== 'undefined') {
      savedKey = FORMER_STORAGE_KEY;
      saved = localStorage.getItem(FORMER_STORAGE_KEY);
    }
    let migrated = false;
    if (saved) {
      try {
        const parsed = JSON.parse(saved);
        const s = (parsed && typeof parsed === 'object' && 'format' in parsed ? { doc: parsed } : parsed) as {
          doc?: ParfaitDocument;
          target?: Target;
          size?: { w: number; h: number };
        };
        if (!s || typeof s !== 'object' || !s.doc) throw new Error('it holds no parfait document');
        const version = (s.doc as { version?: unknown }).version;
        const doc = core.migrate(s.doc);
        if (typeof version === 'number' && version < doc.version) {
          this.savedVersion = version;
          // Keep the stored text as it was: older versions of parfait open it.
          try {
            const key = MIGRATED_PREFIX + version;
            if (localStorage.getItem(key) === null) localStorage.setItem(key, saved);
            migrated = true;
          } catch {
            // Storage is full: the original cannot be kept beside the
            // project. Saving here would overwrite it, so nothing is saved
            // until the user has a copy (see unsavedOriginal).
            this.unsavedOriginal = { raw: saved, version };
          }
        }
        this.doc = doc;
        this.target = s.target ?? { type: 'screen', id: s.doc.screens[0].id };
        const size = s.size;
        if (size && Number.isInteger(size.w) && Number.isInteger(size.h) && size.w >= 1 && size.h >= 1 && size.w <= 1000 && size.h <= 1000) {
          this.size = { w: size.w, h: size.h };
        }
        this.lastWritten = saved;
      } catch (e) {
        // Never throw stored work away: keep the text, say so, save nothing.
        let backupKey = Object.keys(localStorage).find((k) => k.startsWith(BACKUP_PREFIX) && localStorage.getItem(k) === saved);
        try {
          if (!backupKey) {
            backupKey = BACKUP_PREFIX + new Date(Date.now()).toISOString(); // eslint-disable-line svelte/prefer-svelte-reactivity
            localStorage.setItem(backupKey, saved);
          }
        } catch {
          // storage full: the text is still under savedKey, which we do not touch
        }
        this.recovery = { message: e instanceof Error ? e.message : String(e), raw: saved, backupKey: backupKey ?? savedKey };
      }
    }
    if (!D.roots(this.doc, this.target).length) this.target = { type: 'screen', id: this.doc.screens[0].id };
    this.commit();
    this.draw();
    // The canvas follows what it shows.
    $effect.root(() => {
      $effect(() => {
        void this.docVersion;
        void this.target;
        void this.size;
        void this.revealed;
        void this.formSelect;
        untrack(() => this.drawSoon());
      });
    });
    // The original is kept: save the project in the current version.
    if (migrated) {
      this.persist();
      this.say(migrationNote(this.savedVersion, D.hasBackgrounds(this.doc), D.hasKind(this.doc, 'progress'), D.hasKind(this.doc, 'itemlist')) + ' The original is kept in this browser.');
    }
    if (typeof window !== 'undefined') {
      window.addEventListener('storage', (e) => {
        if (e.key === STORAGE_KEY && e.newValue !== null && e.newValue !== this.lastWritten && !this.recovery) {
          this.conflict = true;
        }
      });
      window.addEventListener('pagehide', () => this.flush());
    }
  }

  /** Leaves the recovery screen with a new project; the backup stays. */
  recoverWithNewProject() {
    this.recovery = null;
    this.doc = D.starterDocument();
    this.commit();
    this.show({ type: 'screen', id: this.doc.screens[0].id });
    this.flush();
  }

  /** Takes the version another tab saved. */
  loadOtherTab() {
    const saved = localStorage.getItem(STORAGE_KEY);
    this.conflict = false;
    if (!saved) return;
    try {
      const s = JSON.parse(saved) as { doc: unknown; target: Target };
      const doc = this.core.migrate(s.doc);
      this.past.push(this.snapshot());
      this.doc = doc;
      this.commit();
      this.target = D.roots(this.doc, s.target).length ? s.target : { type: 'screen', id: this.doc.screens[0].id };
      this.selection = null;
      this.lastWritten = saved;
      this.afterChange();
      this.say("Loaded the other tab's version. Undo brings yours back");
    } catch (e) {
      this.say('Cannot load the other version: ' + (e as Error).message, 'error');
    }
  }

  /** Keeps this tab's version, overwriting the other tab's. */
  keepThisTab() {
    this.conflict = false;
    this.flush();
  }

  // ----- rendering -----

  /**
   * The design on the canvas. The core draws it again at the next frame
   * after the document, the screen shown, the size or the overlay being
   * edited changed: an edit (a key typed in a field) shows at once, and a
   * large design's canvas follows a frame later, drawn once for all the
   * edits of that frame.
   */
  design = $state.raw<{ ok: RenderResult } | { error: string }>({ error: 'Loading the design' });
  /** Set while the canvas is behind the document: it draws at the next frame. */
  drawPending = $state(false);

  /** Draws the design now. */
  private draw() {
    const t = this.target;
    try {
      const target = t.type === 'screen' ? { screen: t.id } : { component: t.id };
      const select = this.formSelect;
      const replay = this.replaying ? { [this.replaying.id]: this.replaying.cells[this.replaying.frame] } : undefined;
      let r = this.core.renderLoaded(target, this.size.w, this.size.h, this.revealed, select, this.externalOf(this.drawnExternal), replay);
      if (r.missing?.length && r.missing.every((m) => this.external.has(m.key))) {
        // Rendered before (another width, an undone edit): draw it now.
        r = this.core.renderLoaded(
          target,
          this.size.w,
          this.size.h,
          this.revealed,
          select,
          this.externalOf([...(r.external ?? []), ...r.missing.map((m) => m.key)]),
          replay,
        );
      }
      this.drawnExternal = r.external ?? [];
      if (r.missing?.length) void this.renderExternal(r.missing, () => this.drawSoon());
      this.design = { ok: r };
    } catch (e) {
      this.design = { error: e instanceof CoreError ? e.message : String(e) };
    }
  }

  // ----- content of the second module (Markdown) -----

  /**
   * Content Glamour rendered, by the key the core made of what it is
   * rendered from (the text, the style, the width): content of an edited
   * text has another key, so this never shows stale Markdown. The oldest
   * entries go past a few hundred.
   */
  private external = new Map<string, string>(); // eslint-disable-line svelte/prefer-svelte-reactivity -- a cache, not state the UI shows
  /** The keys of external content the last design frame drew. */
  private drawnExternal: string[] = [];
  /** Keys being rendered. */
  private rendering = new Set<string>(); // eslint-disable-line svelte/prefer-svelte-reactivity -- bookkeeping, not state the UI shows
  private glamour: Promise<Glamour> | null = null;
  /** The Markdown renderer's state, while it is not simply ready: the canvas says it quietly. */
  markdown = $state<{ state: 'loading' } | { state: 'failed'; message: string } | null>(null);
  /**
   * Set when a file of this page is no longer on the server: parfait was
   * updated while the page stayed open. The project is saved; a reload gets
   * the new version.
   */
  updated = $state(false);

  private externalOf(keys: string[]): Record<string, string> | undefined {
    const out: Record<string, string> = {};
    let any = false;
    for (const k of keys) {
      const v = this.external.get(k);
      if (v !== undefined) {
        out[k] = v;
        any = true;
      }
    }
    return any ? out : undefined;
  }

  private remember(key: string, content: string) {
    this.external.delete(key);
    this.external.set(key, content);
    while (this.external.size > 400) this.external.delete(this.external.keys().next().value!);
  }

  /** Renders what a frame missed with Glamour (loading it the first time), then calls then. */
  private async renderExternal(missing: ExternalRequest[], then: () => void) {
    // Once the renderer failed, only Retry loads it again: a frame does not
    // download it anew.
    if (this.markdown?.state === 'failed') return;
    const todo = missing.filter((m) => !this.external.has(m.key) && !this.rendering.has(m.key));
    if (!todo.length) return;
    todo.forEach((m) => this.rendering.add(m.key));
    try {
      if (!this.glamour) {
        this.markdown = { state: 'loading' };
        this.glamour = Glamour.load();
      }
      const g = await this.glamour;
      for (const [k, v] of Object.entries(g.render(todo))) this.remember(k, v);
      this.markdown = null;
      then();
    } catch (e) {
      // A later frame asks again (Retry).
      this.glamour = null;
      if (e instanceof AssetError && e.updated) this.pageOutdated();
      this.markdown = { state: 'failed', message: (e as Error).message };
    } finally {
      todo.forEach((m) => this.rendering.delete(m.key));
    }
  }

  /** Tries the Markdown renderer again after it failed. */
  retryMarkdown() {
    this.markdown = null;
    if (this.play) this.fillPlay(this.play.frame);
    else this.drawSoon();
  }

  /** A file of this page is gone from the server: save, and ask for a reload. */
  pageOutdated() {
    this.flush();
    this.updated = true;
  }

  /**
   * The selected node, when it is a part of a form: the canvas shows the
   * form's group that holds it. Selecting another field of the same group
   * draws nothing new.
   */
  get formSelect(): string | undefined {
    const id = this.selection;
    if (!id) return undefined;
    let p = D.findNode(this.doc, id);
    let group: string | undefined;
    while (p) {
      if (p.node.kind === 'formgroup') group = p.node.id;
      if (!p.parent) break;
      p = D.findNode(this.doc, p.parent.id);
    }
    return group;
  }

  /** Draws the design once the browser has shown the edit (after the next frame). */
  private drawSoon() {
    if (this.drawPending) return;
    this.drawPending = true;
    const later = typeof requestAnimationFrame === 'function' ? requestAnimationFrame : (fn: () => void) => fn();
    later(() =>
      setTimeout(() => {
        this.drawPending = false;
        this.draw();
      }, 0),
    );
  }

  /** What the canvas shows: the design, or the running one while playing. */
  result = $derived.by((): { ok: RenderResult } | { error: string } => (this.play ? { ok: this.play.frame.result } : this.design));

  /** The overlay being edited, drawn even when it starts hidden. */
  get revealed(): string[] {
    const p = this.selection ? D.findNode(this.doc, this.selection) : null;
    if (!p?.screen) return [];
    const overlay = (p.screen.overlays ?? []).find((o) => D.isAncestor(o, p.node.id));
    return overlay ? [overlay.id] : [];
  }

  // ----- Play mode -----

  /** The running design, while Play mode is on. */
  play = $state<{ session: number; frame: Frame } | null>(null);
  /** The next step of Play's clock, while the program waits for time. */
  private playWake: { raf?: number; timeout?: ReturnType<typeof setTimeout> } = {};
  /** When Play's clock last moved (performance.now()). */
  private playAt = 0;

  /** Runs the screen on the canvas: keys go to it, spinners turn, springs move, screens switch. */
  startPlay() {
    this.settleTyping();
    const t = this.target;
    if (t.type !== 'screen') return this.say('Play runs a screen: open one first', 'error');
    this.stopPlay();
    try {
      const frame = this.core.playStart(this.doc, t.id, this.size.w, this.size.h, this.externalOf(this.drawnExternal));
      this.play = { session: frame.session, frame };
      this.playAt = performance.now();
      if (this.stopsOn(frame)) return;
      this.fillPlay(frame);
      this.wakeAt(frame.next);
    } catch (e) {
      return this.say('Cannot play: ' + (e as Error).message, 'error');
    }
  }
  /**
   * Stops Play, with a message, on a frame the program would not go past:
   * it quit or crashed, or the core met what it cannot follow faithfully.
   */
  private stopsOn(frame: Frame): boolean {
    let msg: string;
    let tone: 'info' | 'error' = 'error';
    if (frame.quit) {
      msg = 'The program quit: Play stopped';
      tone = 'info';
    } else if (frame.crash) {
      msg = `The program would crash here (${frame.crash}): Play stopped`;
    } else if (frame.unknown?.length) {
      msg = `The program gave a command parfait does not know (${frame.unknown.join(', ')}): Play stopped, since the canvas may no longer match the program. Please report it.`;
    } else if (frame.truncated) {
      msg = "The program's commands kept answering each other without end: Play stopped, since the canvas may no longer match the program.";
    } else {
      return false;
    }
    this.stopPlay();
    this.say(msg, tone);
    return true;
  }

  stopPlay() {
    this.sleep();
    if (this.play) this.core.playStop(this.play.session);
    this.play = null;
  }

  /**
   * Sends events to the running design. Time passes first: the core's
   * clock catches up with the time since it last moved, so that a key comes
   * between the frames it came between (see step).
   */
  sendPlay(events: PlayEvent[], external?: Record<string, string>) {
    if (!this.play || (!events.length && !external)) return;
    const time = events.length ? this.elapsed() : [];
    this.applyPlay([...time, ...events], external);
  }

  private applyPlay(events: PlayEvent[], external?: Record<string, string>) {
    if (!this.play) return;
    try {
      const frame = this.core.playSend(this.play.session, events, external);
      this.play = { session: frame.session, frame };
      if (!this.stopsOn(frame)) {
        this.fillPlay(frame);
        this.wakeAt(frame.next);
      }
    } catch (e) {
      this.stopPlay();
      this.say('Play stopped: ' + (e as Error).message, 'error');
    }
  }

  /**
   * The time since Play's clock last moved, as an event, and the clock
   * moved to now. A tab the browser throttled or put to sleep owes a long
   * time: past maxCatchUp ms the clock skips ahead instead, as if Play had
   * been paused (the program would have run on, but catching up that much
   * would freeze the editor).
   */
  private elapsed(): PlayEvent[] {
    const maxCatchUp = 2000;
    const now = performance.now();
    const ms = Math.floor(now - this.playAt);
    if (ms <= 0) return [];
    this.playAt = now - (now - this.playAt - ms);
    return [{ type: 'time', ms: ms > maxCatchUp ? 0 : ms }];
  }

  /**
   * Plans the next step of Play's clock: when the program next waits for
   * time (next ms from now; -1 for nothing). Frames come at the browser's
   * own (60 a second, while something moves); nothing runs on an idle
   * screen. One step at most is ever planned: a late browser catches up by
   * time in one step, it never queues frames.
   */
  private wakeAt(next: number) {
    this.sleep();
    if (!this.play || next < 0) return;
    const step = () => {
      this.playWake = {};
      if (!this.play) return;
      this.applyPlay(this.elapsed());
    };
    if (next <= 16 && typeof requestAnimationFrame === 'function') {
      this.playWake.raf = requestAnimationFrame(step);
    } else {
      this.playWake.timeout = setTimeout(step, Math.max(0, Math.ceil(next)));
    }
  }

  private sleep() {
    if (this.playWake.raf !== undefined) cancelAnimationFrame(this.playWake.raf);
    if (this.playWake.timeout !== undefined) clearTimeout(this.playWake.timeout);
    this.playWake = {};
  }

  /**
   * Gives a running design the content its frame missed (Markdown): at once
   * when it was rendered before, once Glamour renders it otherwise. The
   * design does not wait: its program had it from the start.
   */
  private fillPlay(frame: Frame) {
    const missing = frame.result.missing;
    if (!missing?.length) return;
    const session = frame.session;
    const give = () => {
      if (this.play?.session !== session) return;
      const ext = this.externalOf(missing.map((m) => m.key));
      if (ext) this.sendPlay([], ext);
    };
    if (missing.every((m) => this.external.has(m.key))) give();
    else void this.renderExternal(missing, give);
  }

  kind(name: string): Kind | undefined {
    return this.core.kind(name);
  }

  // ----- motion -----

  /** The block whose spring the canvas replays, with the cells of each frame. */
  replaying = $state<{ id: string; cells: number[]; frame: number } | null>(null);
  private replayTimer: ReturnType<typeof setTimeout> | undefined;

  /**
   * Gives a block a spring, or changes or takes it away (undefined). A
   * spring that moves a width or a height needs a fixed one: turned on, the
   * block gets its size as drawn, so that it draws at rest as before.
   */
  setMotion(id: string, motion: Motion | undefined, typing?: string) {
    this.stopReplay();
    const r = this.result;
    const box = 'ok' in r ? r.ok.boxes.find((b) => b.id === id) : undefined;
    this.edit(
      (doc) => {
        const p = D.findNode(doc, id);
        if (!p) return;
        if (!motion) {
          delete p.node.motion;
          return;
        }
        const m: Motion = { ...motion };
        if (m.prop === 'width' || m.prop === 'height') {
          delete m.value;
          const size = p.node.props?.[m.prop] as Size | undefined;
          // Turned on for this size, the spring rests at the size the block
          // is drawn at: a fixed height is a least height in Lip Gloss, and
          // a block taller than it would be cut at rest.
          const drawn = box ? (m.prop === 'width' ? box.w : box.h) : undefined;
          const turnedOn = p.node.motion?.prop !== m.prop;
          if (size?.mode !== 'fixed' || (turnedOn && drawn !== undefined && drawn !== size.value)) {
            if (!p.node.props) p.node.props = {};
            p.node.props[m.prop] = { mode: 'fixed', value: Math.max(1, box ? (m.prop === 'width' ? box.w : box.h) : 10) };
          }
        } else if (!m.value) {
          delete m.value;
        }
        if (m.from === undefined) delete m.from;
        p.node.motion = m;
      },
      typing ? `type:motion:${id}:${typing}` : undefined,
      'That motion',
    );
  }

  /** Whether a block is in the content of a viewport (laid out once for its width: it cannot move). */
  inViewportContent(id: string): boolean {
    let p = D.findNode(this.doc, id);
    while (p?.parent) {
      if (p.parent.kind === 'viewport') return true;
      p = D.findNode(this.doc, p.parent.id);
    }
    return false;
  }

  /** The spring a block starts with when motion is turned on. */
  newMotion(): Motion {
    const p = this.core.springs.presets[1] ?? this.core.springs.presets[0];
    return { prop: 'x', frequency: p.frequency, damping: p.damping };
  }

  /**
   * Where the replay of a block's spring starts: where it appears from,
   * else the value the first binding that moves it sends it to; undefined
   * when there is neither.
   */
  replayFrom(id: string): number | undefined {
    const p = D.findNode(this.doc, id);
    const m = p?.node.motion;
    if (!m) return undefined;
    if (m.from !== undefined) return m.from;
    for (const s of this.doc.screens) {
      for (const b of s.keys ?? []) {
        const last = b.target?.split('/').pop();
        if (b.action === 'animate' && last === id && b.value !== undefined) return b.value;
      }
    }
    return undefined;
  }

  /** The designed value of a block's spring: its offset, or its fixed width or height. */
  motionHome(n: ParfaitNode): number {
    const m = n.motion;
    if (!m) return 0;
    if (m.prop === 'width' || m.prop === 'height') {
      const size = n.props?.[m.prop] as Size | undefined;
      return size?.mode === 'fixed' ? (size.value ?? 0) : 0;
    }
    return m.value ?? 0;
  }

  /**
   * Plays a block's spring on the canvas, without Play: from where its
   * replay starts to its designed value, at 60 frames a second.
   */
  replay(id: string) {
    this.settleTyping();
    this.stopReplay();
    const p = D.findNode(this.doc, id);
    const from = this.replayFrom(id);
    if (!p?.node.motion || from === undefined) return;
    const m = p.node.motion;
    let cells: number[];
    try {
      cells = this.core.springPath(from, this.motionHome(p.node), m.frequency, m.damping);
    } catch (e) {
      return this.say('Cannot replay: ' + (e as Error).message, 'error');
    }
    // The block starts where it appears from, then moves frame by frame.
    this.replaying = { id, cells: [from, ...cells], frame: 0 };
    const started = performance.now();
    const next = () => {
      if (!this.replaying || this.replaying.id !== id) return;
      const frame = Math.min(this.replaying.cells.length - 1, Math.floor(((performance.now() - started) * 60) / 1000));
      this.replaying = { ...this.replaying, frame };
      this.draw();
      if (frame >= this.replaying.cells.length - 1) {
        this.replayTimer = setTimeout(() => this.stopReplay(), 250);
        return;
      }
      this.replayTimer = setTimeout(next, 1000 / 60);
    };
    this.draw();
    this.replayTimer = setTimeout(next, 1000 / 60);
  }

  stopReplay() {
    clearTimeout(this.replayTimer);
    if (!this.replaying) return;
    this.replaying = null;
    this.drawSoon();
  }

  // ----- history -----

  private snapshot(): Snapshot {
    return { doc: this.current, target: this.target, selection: this.selection };
  }

  private restore(s: Snapshot) {
    this.commit(s.doc);
    this.target = D.roots(this.doc, s.target).length ? s.target : { type: 'screen', id: this.doc.screens[0].id };
    this.selection = s.selection && D.findNode(this.doc, s.selection) ? s.selection : null;
  }

  /**
   * Loads the document into the core (which checks it: this throws when
   * the core rejects it) and makes everything that shows it follow. json
   * is its JSON, when known.
   */
  private commit(json = JSON.stringify(this.doc)) {
    this.core.load(json);
    this.current = json;
    // A new copy, every object of it new: what shows a part of the
    // document (a binding, a component, a layer row) sees that it changed.
    this.doc = JSON.parse(json) as ParfaitDocument;
    this.docVersion++;
  }

  /**
   * Runs one edit of the document. Edits with the same coalesce key undo as
   * one step: text typed into one field in quick succession ("type:" keys),
   * or the moves of one drag ("drag:" keys, one per gesture). Every other
   * edit (a button, a choice, + Row, Remove) is a step of its own.
   */
  edit(fn: (doc: ParfaitDocument) => void, coalesce?: string, what = 'That change'): boolean {
    const before = this.snapshot();
    fn(this.doc);
    // Deleting a screen or an overlay takes the bindings that show it along,
    // and focus paths that lead nowhere go.
    const droppedKeys = D.dropDanglingBindings(this.doc);
    const droppedEvents = D.pruneEvents(this.doc, (k, ev) => !!this.kind(k)?.widget?.events?.some((e) => e.name === ev));
    const droppedTells = D.pruneWidgetActions(this.doc, (k, verb) => !!this.kind(k)?.widget?.verbs?.some((v) => v.name === verb));
    const droppedMoves = D.pruneAnimations(this.doc);
    D.pruneFocus(this.doc, (k) => !!this.kind(k)?.widget?.focusable);
    // Nothing the core rejects enters the history or the browser storage:
    // a document that does not validate could not be opened again.
    try {
      this.commit();
    } catch (e) {
      this.restore(before);
      this.say(`${what} was not made: ${(e as Error).message}`, 'error');
      return false;
    }
    const now = performance.now();
    const joins = !!coalesce && coalesce === this.lastKey && (coalesce.startsWith('drag:') || now - this.lastTime < 1200);
    if (!joins) {
      this.past.push(before);
      if (this.past.length > 300) this.past.shift();
    }
    this.lastKey = coalesce ?? '';
    this.lastTime = now;
    this.future = [];
    this.afterChange();
    const removed = [
      droppedKeys ? `${droppedKeys} key binding${droppedKeys > 1 ? 's' : ''} that showed what was deleted` : '',
      droppedEvents ? `${droppedEvents} event binding${droppedEvents > 1 ? 's' : ''} whose widget is gone` : '',
      droppedTells ? `${droppedTells} binding${droppedTells > 1 ? 's' : ''} that told a deleted widget what to do` : '',
      droppedMoves ? `${droppedMoves} binding${droppedMoves > 1 ? 's' : ''} that animated a block without motion` : '',
    ].filter(Boolean);
    if (removed.length) this.say(`Removed ${removed.join(' and ')}`);
    return true;
  }

  undo() {
    this.settleTyping();
    const prev = this.past.pop();
    if (!prev) return this.say('Nothing to undo');
    this.future.push(this.snapshot());
    this.restore(prev);
    this.lastKey = '';
    this.afterChange();
  }

  redo() {
    this.settleTyping();
    const next = this.future.pop();
    if (!next) return this.say('Nothing to redo');
    this.past.push(this.snapshot());
    this.restore(next);
    this.lastKey = '';
    this.afterChange();
  }

  private afterChange() {
    // Play runs the design as it was: a change ends it.
    if (this.play) this.stopPlay();
    this.canUndo = this.past.length > 0;
    this.canRedo = this.future.length > 0;
    this.persist();
  }

  /** Saves to this browser soon. */
  persist() {
    clearTimeout(this.saveTimer);
    this.saveTimer = setTimeout(() => this.flush(), 250);
  }

  /** Saves to this browser now, unless that would overwrite other work. */
  flush() {
    clearTimeout(this.saveTimer);
    if (this.recovery || this.conflict || this.unsavedOriginal) return;
    try {
      // The document's JSON is the one the core holds: it is not encoded
      // again.
      const text = '{"doc":' + this.current + ',"target":' + JSON.stringify(this.target) + ',"size":' + JSON.stringify(this.size) + '}';
      if (text === this.lastWritten) return;
      localStorage.setItem(STORAGE_KEY, text);
      this.lastWritten = text;
      this.saveFailed = false;
    } catch (e) {
      // Storage full or disabled: say so once; Save still writes a file.
      if (!this.saveFailed) {
        this.saveFailed = true;
        this.say(`This browser did not keep the project (${(e as Error).name}): save it to a file with ${MOD_KEY}S`, 'error');
      }
    }
  }

  say(text: string, tone: 'info' | 'error' = 'info') {
    // A value typed and refused as the command began stays in view.
    if (this.refused && text !== this.refused) {
      text = `${text}. ${this.refused}`;
      tone = 'error';
    }
    this.status = { text, tone, at: performance.now() };
  }

  /** Why a typed value was refused in the action under way ('' for none). */
  private refused = '';

  /**
   * Says why a value typed into a number field was not stored (see
   * NumberInput); what the same action goes on to say keeps it in view.
   */
  refuse(text: string) {
    this.say(text, 'error');
    this.refused = text;
  }

  /** A new action (a key pressed, a click) begins: the last one's message goes. */
  newAction() {
    this.status = null;
    this.refused = '';
  }

  /**
   * The one place that stores what is typed into a number field before a
   * command reads or replaces the document: save, open, new, export, Play,
   * Replay, undo, redo, another block or screen shown. A number field
   * stores as it is left (see NumberInput), and a shortcut leaves the focus
   * in it: the field is left here, so it stores what was typed into the
   * block it was typed for, or stores nothing and says why, and the command
   * then runs on what is stored, its own message keeping the refusal (see
   * refuse).
   */
  settleTyping() {
    if (typeof document === 'undefined') return;
    const a = document.activeElement;
    if (!(a instanceof HTMLInputElement) || !a.classList.contains('number')) return;
    a.blur();
  }

  /** Saves the design to a file. */
  save() {
    this.settleTyping();
    download(this.fileName(), this.serialize(), 'application/json');
    this.say('Saved ' + this.fileName());
  }

  /** Shows or hides the Go code. */
  toggleExport() {
    this.settleTyping();
    this.exportOpen = !this.exportOpen;
  }

  // ----- navigation -----

  get roots(): ParfaitNode[] {
    return D.roots(this.doc, this.target);
  }

  get selected(): D.Place | null {
    return this.selection ? D.findNode(this.doc, this.selection) : null;
  }

  select(id: string | null) {
    // An edit that was refused leaves no node behind to select.
    if (id && !D.findNode(this.doc, id)) return;
    this.settleTyping();
    this.selection = id;
    this.renaming = null;
  }

  show(target: Target) {
    this.settleTyping();
    // Play runs one screen: moving to another one ends it.
    if (this.play) this.stopPlay();
    this.target = target;
    this.selection = null;
    this.persist();
  }

  setSize(w: number, h: number) {
    this.size = { w: Math.max(1, Math.min(1000, Math.round(w))), h: Math.max(1, Math.min(1000, Math.round(h))) };
    this.persist();
  }

  /** The visible layer rows, in order, for keyboard navigation. */
  /**
   * The rows of the layer tree, the collapsed ones left out: each with its
   * depth, and its place among its siblings (size, pos: 1-based), which the
   * tree tells assistive technology, as it draws only the rows in view.
   */
  visibleRows(): { node: ParfaitNode; depth: number; size: number; pos: number }[] {
    const out: { node: ParfaitNode; depth: number; size: number; pos: number }[] = [];
    const walk = (n: ParfaitNode, depth: number, size: number, pos: number) => {
      out.push({ node: n, depth, size, pos });
      const kids = n.children ?? [];
      if (!this.collapsed[n.id]) kids.forEach((c, i) => walk(c, depth + 1, kids.length, i + 1));
    };
    const roots = this.roots;
    roots.forEach((r, i) => walk(r, 0, roots.length, i + 1));
    return out;
  }

  moveSelection(dir: 'up' | 'down' | 'in' | 'out') {
    const rows = this.visibleRows();
    if (!rows.length) return;
    const i = rows.findIndex((r) => r.node.id === this.selection);
    if (i < 0) return this.select(rows[0].node.id);
    const cur = rows[i].node;
    switch (dir) {
      case 'up':
        if (i > 0) this.select(rows[i - 1].node.id);
        break;
      case 'down':
        if (i < rows.length - 1) this.select(rows[i + 1].node.id);
        break;
      case 'in':
        if (cur.children?.length) {
          if (this.collapsed[cur.id]) this.fold(cur.id, false);
          else this.select(cur.children[0].id);
        }
        break;
      case 'out': {
        if (cur.children?.length && !this.collapsed[cur.id]) {
          this.fold(cur.id, true);
          break;
        }
        const p = this.selected;
        if (p?.parent) this.select(p.parent.id);
        break;
      }
    }
  }

  // ----- drag and drop -----

  /** Functions that find a drop target under the pointer, one per zone. */
  dropZones: ((x: number, y: number, item: DragItem) => DropTarget | null)[] = [];

  startDrag(item: DragItem, label: string, x: number, y: number) {
    this.drag = { item, label, x, y };
    this.drop = this.findDrop(x, y);
  }

  findDrop(x: number, y: number): DropTarget | null {
    if (!this.drag) return null;
    for (const zone of this.dropZones) {
      const t = zone(x, y, this.drag.item);
      if (t) return t;
    }
    return null;
  }

  // ----- edits -----

  /**
   * Where new content goes: into the selected container, or after the
   * selected node. A block added while a part of a form is selected goes
   * after the form: a form holds only its groups and fields.
   */
  insertionPoint(): { parentId: string; index: number } {
    let p = this.selected;
    const owner = p ? D.ownerOf(this.doc, p.node.id, (k) => this.kind(k)) : null;
    if (owner) p = D.findNode(this.doc, owner.id);
    if (p) {
      const k = this.kind(p.node.kind);
      if (k?.container) return { parentId: p.node.id, index: p.node.children?.length ?? 0 };
      if (p.parent) return { parentId: p.parent.id, index: p.index + 1 };
    }
    const root = this.roots[0];
    if (root && this.kind(root.kind)?.container) return { parentId: root.id, index: root.children?.length ?? 0 };
    return { parentId: '', index: 0 };
  }

  /**
   * Where pasted blocks go: into the selection when it can hold every one
   * of them (fields into a group, a group into a form, blocks into a
   * container), after it when its parent can, else where new blocks go.
   */
  private pastePoint(nodes: ParfaitNode[]): { parentId: string; index: number } {
    const p = this.selected;
    const fits = (parent: ParfaitNode) => nodes.length > 0 && nodes.every((n) => D.canHold(this.kind(parent.kind), this.kind(n.kind)));
    if (p && fits(p.node)) return { parentId: p.node.id, index: p.node.children?.length ?? 0 };
    if (p?.parent && fits(p.parent)) return { parentId: p.parent.id, index: p.index + 1 };
    return this.insertionPoint();
  }

  /** The parts a node can hold (a form's groups, a group's fields), for its + menu. */
  partsOf(kindName: string): Kind[] {
    return this.core.kinds.filter((k) => k.parents?.includes(kindName));
  }

  /**
   * Adds a part to a node that owns its parts: a group to a form, a field to
   * a group (after the selected field, when one of its group's is).
   */
  addPart(ownerId: string, kindName: string) {
    const owner = D.findNode(this.doc, ownerId);
    const kind = this.kind(kindName);
    if (!owner || !kind || !D.canHold(this.kind(owner.node.kind), kind)) return;
    const sel = this.selected;
    const index = sel?.parent?.id === ownerId ? sel.index + 1 : (owner.node.children?.length ?? 0);
    let node: ParfaitNode | undefined;
    this.edit((doc) => {
      node = D.createNode(doc, kind, {}, (k) => this.kind(k));
      D.insertNode(doc, ownerId, index, node);
    });
    if (node) this.select(node.id);
  }

  /**
   * A drop target that refuses what is dragged, over the row or block overId:
   * the status line says why when it is dropped there.
   */
  refusedDrop(item: DragItem, overId: string, zone: DropTarget['zone']): DropTarget {
    return { zone, parentId: '', index: 0, refused: this.dropRefusal(item, overId) };
  }

  private dropRefusal(item: DragItem, overId: string): string {
    const moving = item.type === 'move' ? D.findNode(this.doc, item.id)?.node : undefined;
    const kind = this.kind(item.type === 'new' ? item.kind : item.type === 'instance' ? 'instance' : (moving?.kind ?? ''));
    const over = D.findNode(this.doc, overId);
    if (!kind || !over) return 'It cannot go there';
    if (moving && (moving.id === overId || D.isAncestor(moving, overId))) return 'A block cannot go inside itself';
    if (kind.parents?.length) {
      const where = kind.parents.map((p) => this.kind(p)?.label.toLowerCase() ?? p).join(' or ');
      return `${kind.label} goes only in a ${where}`;
    }
    const holder = this.kind(over.node.kind)?.owns ? over.node : over.parent;
    const owns = holder ? this.kind(holder.kind) : undefined;
    if (owns?.owns) {
      const parts = this.partsOf(owns.name);
      const what = parts.length === 1 ? parts[0].label.toLowerCase() + 's' : 'fields';
      return `A ${owns.label.toLowerCase()} holds only ${what}: a ${kind.label.toLowerCase()} goes outside the form`;
    }
    // A container that does not take it (a viewport's content holds no
    // widget), or a place with no container at all.
    const into = this.kind(over.node.kind)?.container ? over.node : over.parent;
    const label = into ? this.kind(into.kind)?.label.toLowerCase() : undefined;
    return label ? `A ${label} here cannot hold a ${kind.label.toLowerCase()}` : `A ${kind.label.toLowerCase()} cannot go there: drop it into a container`;
  }

  /** Why a kind cannot go into a parent, or "". */
  private refusal(parentId: string, kind: Kind | undefined): string {
    const parent = this.kind(D.findNode(this.doc, parentId)?.node.kind ?? '');
    if (D.canHold(parent, kind)) return '';
    if (kind?.parents?.length) {
      const where = kind.parents.map((p) => this.kind(p)?.label.toLowerCase() ?? p).join(' or ');
      return `${kind.label} goes in a ${where}: add it from the ${where}'s properties`;
    }
    if (parent?.owns) return `A ${parent.label.toLowerCase()} holds only its ${this.partsOf(parent.name)
      .map((k) => k.label.toLowerCase())
      .join(', ')}`;
    return 'Select a container to add to';
  }

  /** Adds a new node of a kind (or an instance of a component). */
  add(item: DragItem, at = this.insertionPoint()) {
    if (!at.parentId) return this.say('Select a container to add to', 'error');
    if (item.type === 'move') return this.move(item.id, at);
    const why = this.refusal(at.parentId, this.kind(item.type === 'new' ? item.kind : 'instance'));
    if (why) return this.say(why, 'error');
    if (item.type === 'instance' && D.wouldCycle(this.doc, this.target, item.component)) {
      return this.say('A component cannot contain itself', 'error');
    }
    let node: ParfaitNode | undefined;
    this.edit((doc) => {
      if (item.type === 'new') {
        const kind = this.kind(item.kind)!;
        const parent = D.findNode(doc, at.parentId)?.node;
        // Each kind says what it starts with in a row or a column: text takes
        // the full width of a column, a divider stands up in a row.
        const dir = parent?.props?.direction === 'row' ? 'row' : 'column';
        node = D.createNode(doc, kind, D.clone(kind.createIn?.[dir] ?? {}), (k) => this.kind(k));
      } else {
        node = { id: D.newId(doc), kind: 'instance', props: { component: item.component } };
      }
      D.insertNode(doc, at.parentId, at.index, node);
    });
    if (node) this.select(node.id);
  }

  move(id: string, at: { parentId: string; index: number }) {
    const p = D.findNode(this.doc, id);
    if (!p || !p.list) return;
    if (D.isAncestor(p.node, at.parentId)) return this.say('A block cannot go inside itself', 'error');
    const target = D.findNode(this.doc, at.parentId);
    if (!target) return;
    const why = this.refusal(at.parentId, this.kind(p.node.kind));
    if (why) return this.say(why, 'error');
    this.edit((doc) => {
      D.moveNode(doc, id, at.parentId, at.index);
    });
    this.select(id);
  }

  /**
   * Sets a prop. typing names the text field the value was typed into (a
   * cell of a list has its own): typing there in quick succession undoes as
   * one step. Without it, the change is a step of its own.
   */
  setProp(id: string, name: string, value: PropValue | undefined, typing?: string) {
    this.edit((doc) => {
      const p = D.findNode(doc, id);
      if (!p) return;
      D.setProp(p.node, name, value);
      // The lists that follow this one (a table's rows and its columns)
      // drop the cells of the items it no longer has.
      for (const spec of this.kind(p.node.kind)?.props ?? []) {
        if (spec.follows === name) D.pruneFollowing(p.node, spec.name, name);
      }
    }, typing === undefined ? undefined : `type:prop:${id}:${name}:${typing}`);
  }

  /** Renames a block; typed says it is typed into the name field as it goes. */
  rename(id: string, name: string, typed = false) {
    this.edit((doc) => {
      const p = D.findNode(doc, id);
      if (!p) return;
      if (name.trim()) p.node.name = name.trim();
      else delete p.node.name;
    }, typed ? `type:name:${id}` : undefined);
  }

  /** Sets fixed sizes in whole cells; the moves of one drag (gesture) undo as one step. */
  resize(id: string, w: number | null, h: number | null, gesture = 0) {
    this.edit((doc) => {
      const p = D.findNode(doc, id);
      if (!p) return;
      if (w !== null) D.setProp(p.node, 'width', { mode: 'fixed', value: Math.max(0, Math.round(w)) });
      if (h !== null) D.setProp(p.node, 'height', { mode: 'fixed', value: Math.max(0, Math.round(h)) });
    }, `drag:resize:${id}:${gesture}`);
  }

  /** Deletes the selected block; it reports whether it did. */
  deleteSelection(): boolean {
    const p = this.selected;
    if (!p) return false;
    if (!p.list) {
      this.say('The root of a screen cannot be deleted', 'error');
      return false;
    }
    const next = p.list[p.index + 1] ?? p.list[p.index - 1] ?? p.parent;
    if (!this.edit((doc) => D.removeNode(doc, p.node.id), undefined, 'The delete')) return false;
    this.select(next?.id ?? null);
    return true;
  }

  private clipText(node: ParfaitNode): string {
    const used = D.usedComponents([node], this.doc.components ?? []);
    const components = (this.doc.components ?? []).filter((c) => used.has(c.id));
    return JSON.stringify({ [CLIP_MARK]: 1, nodes: [node], components });
  }

  async copy(cut = false) {
    const p = this.selected;
    if (!p) return;
    const text = this.clipText($state.snapshot(p.node) as ParfaitNode);
    this.clipboard = text;
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      // No clipboard permission: paste still works inside this window.
    }
    if (cut) {
      if (!p.list) return this.say('The root of a screen cannot be cut', 'error');
      if (this.deleteSelection()) this.say('Cut: paste it with ⌘V');
    } else {
      this.say('Copied: paste it with ⌘V, here or in another parfait window');
    }
  }

  async paste() {
    let text = this.clipboard;
    try {
      const t = await navigator.clipboard.readText();
      if (t.includes(CLIP_MARK)) text = t;
    } catch {
      // fall back to this window's clipboard
    }
    if (!text) return this.say('Nothing to paste');
    let data: { nodes: ParfaitNode[]; components?: Component[] };
    try {
      data = JSON.parse(text);
      if (!Array.isArray(data.nodes)) throw new Error();
    } catch {
      return this.say('The clipboard holds no parfait blocks', 'error');
    }
    const at = this.pastePoint(data.nodes);
    if (!at.parentId) return this.say('Select a container to paste into', 'error');
    let last: ParfaitNode | null = null;
    const ok = this.edit((doc) => {
      // The components the blocks use come along (from another project).
      const copies = D.importNodes(doc, data.nodes, (data.components ?? []).filter(Boolean));
      let i = at.index;
      for (const copy of copies) {
        D.insertNode(doc, at.parentId, i++, copy);
        last = copy;
      }
    }, undefined, 'The paste');
    if (!ok) return;
    if (last) this.select((last as ParfaitNode).id);
    this.say('Pasted');
  }

  duplicate() {
    const p = this.selected;
    if (!p || !p.list) return;
    let copy: ParfaitNode | null = null;
    this.edit((doc) => {
      const q = D.findNode(doc, p.node.id)!;
      copy = D.cloneNode(doc, q.node);
      q.list!.splice(q.index + 1, 0, copy);
    });
    if (copy) this.select((copy as ParfaitNode).id);
  }

  /** Moves the selected node one place up or down among its siblings. */
  reorder(delta: -1 | 1) {
    const p = this.selected;
    if (!p || !p.list) return;
    const j = p.index + delta;
    if (j < 0 || j >= p.list.length) return;
    this.edit((doc) => {
      const q = D.findNode(doc, p.node.id)!;
      const [n] = q.list!.splice(q.index, 1);
      q.list!.splice(j, 0, n);
    });
  }

  wrap(direction: 'row' | 'column') {
    const p = this.selected;
    if (!p || !p.list) return this.say('Select a block inside a container to wrap it', 'error');
    let box: ParfaitNode | null = null;
    const ok = this.edit((doc) => {
      box = D.wrapNode(doc, p.node.id, direction);
    }, undefined, 'The wrap');
    if (ok && box) this.select((box as ParfaitNode).id);
  }

  unwrap() {
    const p = this.selected;
    if (!p || !this.kind(p.node.kind)?.container || !p.list) return this.say('Select a container inside another to unwrap it', 'error');
    const first = p.node.children?.[0];
    const ok = this.edit((doc) => {
      D.unwrapNode(doc, p.node.id);
    }, undefined, 'The unwrap');
    if (ok) this.select(first?.id ?? p.parent?.id ?? null);
  }

  makeComponent() {
    const p = this.selected;
    if (!p || !p.list) return this.say('Select a block inside a container to make a component of it', 'error');
    if (p.component) return this.say('Components cannot be made inside a component yet', 'error');
    const owner = D.ownerOf(this.doc, p.node.id, (k) => this.kind(k));
    if (owner) {
      const word = (this.kind(owner.kind)?.label ?? 'block').toLowerCase();
      return this.say(`A part of a ${word} cannot be a component: make one of the whole ${word}`, 'error');
    }
    const taken = (this.doc.components ?? []).map((c) => c.name);
    const name = D.uniqueName(taken, p.node.name || D.nodeLabel(this.doc, p.node, this.kind(p.node.kind)) || 'Component');
    let instanceId: string | null = null;
    const ok = this.edit((doc) => {
      const comp = D.makeComponent(doc, p.node.id, name);
      if (comp) instanceId = this.findInstanceId(doc, comp.id);
    }, undefined, 'The component');
    // Only an edit that was made says so.
    if (!ok || !instanceId) return;
    this.select(instanceId);
    this.say(`Made the component ${name}: edit it from Components and every copy follows`);
  }

  private findInstanceId(doc: ParfaitDocument, compId: string): string | null {
    return D.instancesOf(doc, compId)[0]?.id ?? null;
  }

  detach() {
    const p = this.selected;
    if (!p || p.node.kind !== 'instance') return this.say('Select an instance to detach it', 'error');
    let copy: ParfaitNode | null = null;
    const ok = this.edit((doc) => {
      copy = D.detachInstance(doc, p.node.id);
    }, undefined, 'The detach');
    if (!ok || !copy) return;
    this.select((copy as ParfaitNode).id);
    this.say('Detached: it no longer follows the component');
  }

  // ----- screens and components -----

  addScreen() {
    const name = D.uniqueName(this.doc.screens.map((s) => s.name), 'Screen');
    let id = '';
    this.edit((doc) => {
      const s = D.newScreen(doc, name);
      doc.screens.push(s);
      id = s.id;
    });
    this.show({ type: 'screen', id });
    this.renaming = id;
  }

  deleteTarget() {
    const t = this.target;
    if (t.type === 'screen') {
      if (this.doc.screens.length === 1) return this.say('A project needs at least one screen', 'error');
      const i = this.doc.screens.findIndex((s) => s.id === t.id);
      this.edit((doc) => {
        doc.screens.splice(i, 1);
      });
      this.show({ type: 'screen', id: this.doc.screens[Math.max(0, i - 1)].id });
    } else {
      const uses = D.instancesOf(this.doc, t.id).length;
      if (uses > 0) return this.say(`The component is used ${uses} time${uses > 1 ? 's' : ''}: detach those copies first`, 'error');
      this.edit((doc) => {
        doc.components = (doc.components ?? []).filter((c) => c.id !== t.id);
      });
      this.show({ type: 'screen', id: this.doc.screens[0].id });
    }
  }

  renameTarget(id: string, name: string) {
    if (!name.trim()) return;
    this.edit((doc) => {
      const s = doc.screens.find((x) => x.id === id) ?? doc.components?.find((x) => x.id === id);
      if (s) s.name = name.trim();
    });
  }

  addOverlay() {
    const t = this.target;
    if (t.type !== 'screen') return;
    const kind = this.kind('container')!;
    let id = '';
    this.edit((doc) => {
      const s = doc.screens.find((x) => x.id === t.id)!;
      const n = D.createNode(doc, kind, {
        width: { mode: 'hug' },
        border: 'rounded',
        padding: [1, 2, 1, 2],
        anchor: 'center',
      });
      n.name = D.uniqueName((s.overlays ?? []).map((o) => o.name ?? ''), 'Overlay');
      if (!s.overlays) s.overlays = [];
      s.overlays.push(n);
      id = n.id;
    });
    this.select(id);
  }

  // ----- key bindings and focus -----

  /** The bindings of the app ('app') or of a screen. */
  bindingsOf(doc: ParfaitDocument, scope: string): Binding[] | undefined {
    if (scope === 'app') return doc.keys;
    return doc.screens.find((s) => s.id === scope)?.keys;
  }

  /** The binding open for editing in the properties panel. */
  openBinding = $state<string | null>(null);

  /**
   * Keys a new binding can start with: function keys that terminals and
   * desktops leave alone (f1 is often help, f10 a menu, f11 full screen),
   * then ctrl with letters that no terminal remaps (ctrl+i is tab, ctrl+m
   * and ctrl+j enter, ctrl+h backspace in some) and that no Bubbles widget
   * uses. Never alt: macOS terminals type a character with Option unless
   * told otherwise.
   */
  safeKeys(): string[] {
    const widgetKeys = this.core.kinds.flatMap((k) => k.widget?.keys ?? []);
    const letters = 'abcdefghijklmnopqrstuvwxyz'.split('').filter((c) => !'cijmh'.includes(c));
    const pool = [...['f2', 'f3', 'f4', 'f5', 'f6', 'f7', 'f8', 'f9', 'f12'], ...letters.map((c) => 'ctrl+' + c)];
    return pool.filter((k) => !widgetKeys.includes(k));
  }

  addBinding(scope: string) {
    let id = '';
    this.edit((doc) => {
      const all = [...(doc.keys ?? []), ...doc.screens.flatMap((s) => s.keys ?? [])];
      const b = D.newBinding(doc, D.uniqueName(all.map((x) => x.name ?? ''), 'Key'), [], 'none');
      // A binding needs a key: the first free one of the safe pool.
      const used = all.flatMap((x) => x.keys ?? []);
      b.keys = [this.safeKeys().find((k) => !used.includes(k)) ?? 'f1'];
      id = b.id;
      if (scope === 'app') {
        if (!doc.keys) doc.keys = [];
        doc.keys.push(b);
      } else {
        const s = doc.screens.find((x) => x.id === scope);
        if (!s) return;
        if (!s.keys) s.keys = [];
        s.keys.push(b);
      }
    }, undefined, 'The new binding');
    if (id) this.openBinding = id;
  }

  /**
   * Adds an event binding on a screen: the first event of its widgets
   * that has none yet, or, when each has one, the first event (an event
   * may have several bindings: they run in order).
   */
  addEvent(scope: string) {
    const r = this.design;
    const s = this.doc.screens.find((x) => x.id === scope);
    if (!s || !('ok' in r)) return;
    const taken = (s.keys ?? []).filter((b) => b.event).map((b) => b.event!.path + ' ' + b.event!.name);
    let free: { path: string; name: string; label: string } | undefined;
    let first: typeof free;
    for (const src of r.ok.events ?? []) {
      for (const ev of this.kind(src.kind)?.widget?.events ?? []) {
        first ??= { path: src.path, name: ev.name, label: ev.label };
        if (!free && !taken.includes(src.path + ' ' + ev.name)) free = { path: src.path, name: ev.name, label: ev.label };
      }
      if (src.motion) first ??= { path: src.path, name: 'rest', label: 'Came to rest' };
      if (!free && src.motion && !taken.includes(src.path + ' rest')) free = { path: src.path, name: 'rest', label: 'Came to rest' };
    }
    free ??= first;
    if (!free) return this.say('No widget on this screen has an event, and no block has motion', 'error');
    let id = '';
    const event = { path: free.path, name: free.name };
    this.edit(
      (doc) => {
        const sc = doc.screens.find((x) => x.id === scope);
        if (!sc) return;
        const all = [...(doc.keys ?? []), ...doc.screens.flatMap((x) => x.keys ?? [])];
        const b = D.newBinding(doc, D.uniqueName(all.map((x) => x.name ?? ''), free.label), [], 'none');
        delete b.keys;
        b.event = event;
        id = b.id;
        if (!sc.keys) sc.keys = [];
        sc.keys.push(b);
      },
      undefined,
      'The new event binding',
    );
    if (id) this.openBinding = id;
  }

  /**
   * Why binding id of a screen, changed by patch, cannot sit on its event
   * next to the event's other bindings ('' when it can). The program runs
   * an event's commands together, in any order: so an event leaves its
   * screen (shows another, goes back, quits) by one binding at most, and
   * starts, stops or toggles a timer or a stopwatch by one at most. The
   * core refuses the same (eventRace in core/registry.go).
   */
  eventRace(scope: string, id: string, patch: Partial<Binding> = {}): string {
    const list = this.bindingsOf(this.doc, scope) ?? [];
    const old = list.find((x) => x.id === id);
    if (!old) return '';
    const b = { ...old, ...patch };
    if (!b.event) return '';
    // Events that can fire in one message, their commands going out
    // together: the same event, or a block's came-to-rest anywhere and its
    // came-to-rest at home or away (fireTogether in core/registry.go).
    const at = (o: Binding) => o.event?.at ?? '';
    const same = (o: Binding) =>
      o.event && o.event.path === b.event!.path && o.event.name === b.event!.name && (at(o) === at(b) || (b.event!.name === 'rest' && (at(o) === '' || at(b) === '')));
    const where = (o: Binding) => (at(o) === at(b) ? 'on this event' : 'on a came-to-rest of this block, which fires with it,');
    const runs = (x: Binding) => x.action === 'widget' && ['start', 'stop', 'toggle'].includes(x.verb ?? '');
    for (const o of list) {
      if (o.id === id || !same(o)) continue;
      if (LEAVES[b.action] && LEAVES[o.action]) {
        return `“${o.name || 'Event'}” ${where(o)} already ${LEAVES[o.action]}: an event leaves its screen by one binding only, since the program runs their commands in any order`;
      }
      if (runs(b) && runs(o) && b.target === o.target) {
        return `“${o.name || 'Event'}” ${where(o)} already starts or stops that widget: an event does that by one binding only, since the program runs their commands in any order`;
      }
    }
    return '';
  }

  updateBinding(scope: string, id: string, patch: Partial<Binding>, coalesce = true) {
    this.edit(
      (doc) => {
        const b = this.bindingsOf(doc, scope)?.find((x) => x.id === id);
        if (!b) return;
        Object.assign(b, patch);
        if (patch.action && patch.action !== 'screen' && patch.action !== 'overlay' && patch.action !== 'widget' && patch.action !== 'animate') delete b.target;
        if (patch.action && patch.action !== 'widget' && patch.action !== 'animate') delete b.verb;
        if (b.value === undefined || !this.takesValue(scope, b)) delete b.value;
        if (b.event && !b.event.at) delete b.event.at;
        if (b.help === '') delete b.help;
      },
      coalesce ? `type:binding:${id}:${Object.keys(patch).join()}` : undefined,
      'That key binding',
    );
  }

  /** The widgets of a screen a binding can tell something, with each verb. */
  verbSources(scope: string): { path: string; label: string; verb: VerbSpec }[] {
    // The design's frame: Play's does not list them.
    const r = this.design;
    if (scope === 'app' || !('ok' in r) || this.target.type !== 'screen' || this.target.id !== scope) return [];
    return (r.ok.events ?? []).flatMap((src) => (this.kind(src.kind)?.widget?.verbs ?? []).map((verb) => ({ path: src.path, label: src.label, verb })));
  }

  /**
   * Points an event binding at another event. A binding still named after
   * its event, as it was made ("Item chosen", or "Item chosen 2"), takes the
   * name of the new one; a name the user chose stays.
   */
  setBindingEvent(scope: string, id: string, event: { path: string; name: string; at?: 'home' | 'away' }) {
    const sc = this.doc.screens.find((s) => s.id === scope);
    const b = this.bindingsOf(this.doc, scope)?.find((x) => x.id === id);
    if (!sc || !b?.event) return;
    const labelOf = (ev: { path: string; name: string }) => {
      if (ev.name === 'rest') return 'Came to rest';
      const w = D.widgetAt(this.doc, sc, ev.path);
      return (w && this.kind(w.kind)?.widget?.events?.find((e) => e.name === ev.name)?.label) ?? '';
    };
    const old = labelOf(b.event);
    const patch: Partial<Binding> = { event };
    const name = b.name ?? '';
    if (old && (name === old || (name.startsWith(old + ' ') && /^\d+$/.test(name.slice(old.length + 1))))) {
      const all = [...(this.doc.keys ?? []), ...this.doc.screens.flatMap((x) => x.keys ?? [])].filter((x) => x.id !== id);
      const label = labelOf(event);
      if (label) patch.name = D.uniqueName(all.map((x) => x.name ?? ''), label);
    }
    const race = this.eventRace(scope, id, patch);
    if (race) return this.say(race, 'error');
    this.updateBinding(scope, id, patch, false);
  }

  /** Whether a binding's action and verb take a value (animate to 24, set a bar to 80%). */
  takesValue(scope: string, b: Binding): boolean {
    if (b.action === 'animate') return b.verb === 'to' || b.verb === 'toggle';
    if (b.action !== 'widget') return false;
    const w = this.verbSources(scope).find((x) => x.path === b.target && x.verb.name === b.verb);
    // On a screen the canvas does not show, the value stays as it is.
    return w ? !!w.verb.value : b.value !== undefined;
  }

  /** The blocks with motion of a screen: what animate moves, what comes to rest. */
  motionSources(scope: string): { path: string; label: string }[] {
    const r = this.design;
    if (scope === 'app' || !('ok' in r) || this.target.type !== 'screen' || this.target.id !== scope) return [];
    return (r.ok.events ?? []).filter((src) => src.motion).map((src) => ({ path: src.path, label: src.label }));
  }

  /** Sets what a 'widget' binding tells its widget, with the value its verb takes. */
  setBindingVerb(scope: string, id: string, target: string, verb: string) {
    const w = this.verbSources(scope).find((x) => x.path === target && x.verb.name === verb);
    const b = this.bindingsOf(this.doc, scope)?.find((x) => x.id === id);
    const value = w?.verb.value ? (b?.value ?? w.verb.value.default) : undefined;
    const race = this.eventRace(scope, id, { action: 'widget', target, verb });
    if (race) return this.say(race, 'error');
    this.updateBinding(scope, id, { target, verb, value }, false);
  }

  /** Sets how an 'animate' binding moves its block, with a value when it takes one. */
  setAnimateVerb(scope: string, id: string, verb: string) {
    const b = this.bindingsOf(this.doc, scope)?.find((x) => x.id === id);
    const value = verb === 'back' ? undefined : (b?.value ?? 0);
    this.updateBinding(scope, id, { verb, value }, false);
  }

  /** Sets the action of a binding, with a target it can take. */
  setBindingAction(scope: string, id: string, action: Action) {
    if (LEAVES[action]) {
      const race = this.eventRace(scope, id, { action });
      if (race) return this.say(race, 'error');
    }
    if (action === 'widget') {
      // The first thing a widget does that does not race the event's other bindings.
      const all = this.verbSources(scope);
      const races = all.map((x) => this.eventRace(scope, id, { action, target: x.path, verb: x.verb.name }));
      const w = all.find((_, i) => !races[i]);
      if (!w) return this.say(races[0] ?? 'No widget on the screen takes an action (a timer, a stopwatch)', 'error');
      return this.updateBinding(scope, id, { action, target: w.path, verb: w.verb.name, value: w.verb.value?.default }, false);
    }
    if (action === 'animate') {
      const m = this.motionSources(scope)[0];
      if (!m) return this.say('No block on the screen has motion: give one motion in its properties', 'error');
      return this.updateBinding(scope, id, { action, target: m.path, verb: 'toggle', value: 0 }, false);
    }
    let target: string | undefined;
    if (action === 'screen') target = this.doc.screens.find((s) => s.id !== scope)?.id ?? this.doc.screens[0].id;
    if (action === 'overlay') target = this.doc.screens.find((s) => s.id === scope)?.overlays?.[0]?.id;
    if (action === 'overlay' && !target) return this.say('The screen has no overlay to show', 'error');
    this.updateBinding(scope, id, target ? { action, target } : { action }, false);
  }

  removeBinding(scope: string, id: string) {
    this.edit((doc) => {
      const list = this.bindingsOf(doc, scope);
      const i = list?.findIndex((b) => b.id === id) ?? -1;
      if (list && i >= 0) list.splice(i, 1);
      if (scope === 'app' && doc.keys?.length === 0) delete doc.keys;
      const s = doc.screens.find((x) => x.id === scope);
      if (s && s.keys?.length === 0) delete s.keys;
    });
  }

  /** Moves a widget one place up or down the focus order of the screen on the canvas. */
  moveFocus(path: string, delta: -1 | 1) {
    const t = this.target;
    const r = this.design;
    if (t.type !== 'screen' || !('ok' in r)) return;
    const order = (r.ok.focus ?? []).map((f) => f.path);
    const i = order.indexOf(path);
    const j = i + delta;
    if (i < 0 || j < 0 || j >= order.length) return;
    [order[i], order[j]] = [order[j], order[i]];
    this.edit((doc) => {
      const s = doc.screens.find((x) => x.id === t.id);
      if (s) s.focus = order;
    });
  }

  setDocName(name: string) {
    this.edit((doc) => {
      doc.name = name;
    });
  }

  /** Why a Go module path cannot be used, or "" when it can. */
  checkModule(module: string): string {
    // Empty means: derive the module from the project name.
    const m = module.trim();
    return m === '' ? '' : this.core.checkModule(m);
  }

  setModule(module: string) {
    if (this.checkModule(module)) return;
    this.edit((doc) => {
      if (module.trim()) doc.module = module.trim();
      else delete doc.module;
    });
  }

  // ----- files -----

  newProject() {
    this.settleTyping();
    if (!this.edit((doc) => D.replaceDocument(doc, D.starterDocument()), undefined, 'The new project')) return;
    this.show({ type: 'screen', id: this.doc.screens[0].id });
    this.say('New project. Undo brings the previous one back');
  }

  /**
   * Opens a document from JSON text: a saved design, or the text parfait keeps
   * in browser storage ({doc, target, size}).
   */
  open(text: string, fileName = 'the file') {
    this.settleTyping();
    let doc: ParfaitDocument;
    let version: number;
    try {
      const raw = documentOf(JSON.parse(text));
      version = Number((raw as { version?: unknown })?.version) || 0;
      doc = this.core.migrate(raw);
    } catch (e) {
      return this.say(`Cannot open ${fileName}: ${(e as Error).message}`, 'error');
    }
    if (!this.edit((d) => D.replaceDocument(d, doc), undefined, `Opening ${fileName}`)) return;
    this.recovery = null;
    this.show({ type: 'screen', id: doc.screens[0].id });
    this.say(version && version < doc.version ? `Opened ${fileName}. ${migrationNote(version, D.hasBackgrounds(doc), D.hasKind(doc, 'progress'), D.hasKind(doc, 'itemlist'))} The file is unchanged.` : `Opened ${fileName}`);
  }

  fileName(): string {
    const base = this.doc.name.trim().toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'design';
    return base + '.parfait.json';
  }

  serialize(): string {
    return JSON.stringify(this.doc, null, 2) + '\n';
  }
}
