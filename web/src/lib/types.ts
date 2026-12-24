// Types of the parfait document and of the core API. They mirror core/doc and
// the JSON the Go core returns.

export type SizeMode = 'hug' | 'fixed' | 'fill';
export interface Size {
  mode: SizeMode;
  value?: number;
}

export type ListItem = Record<string, string | number | boolean>;

export type PropValue = string | number | boolean | number[] | boolean[] | Size | ListItem[];

export interface ParfaitNode {
  id: string;
  kind: string;
  name?: string;
  props?: Record<string, PropValue>;
  children?: ParfaitNode[];
  /** A spring that moves one of the block's numbers (core/doc.Motion). */
  motion?: Motion;
}

/** The springs the editor offers (core.Springs). */
export interface Springs {
  presets: { name: string; label: string; frequency: number; damping: number }[];
  minFrequency: number;
  maxFrequency: number;
  minDamping: number;
  maxDamping: number;
}

/** What a spring moves: the offset across or down, the fixed width or height. */
export type MoveProp = 'x' | 'y' | 'width' | 'height';

/** A spring (Harmonica) on a block (core/doc.Motion). */
export interface Motion {
  prop: MoveProp;
  /** The designed offset of x and y, in cells. */
  value?: number;
  /** Where the block appears from each time its screen or overlay shows. */
  from?: number;
  frequency: number;
  damping: number;
}

export type Action = 'none' | 'screen' | 'back' | 'quit' | 'focusNext' | 'focusPrev' | 'overlay' | 'widget' | 'animate';

/** How the animate action moves a block's spring. */
export type AnimateVerb = 'to' | 'back' | 'toggle';

/** The event of a widget an event binding runs on (core/doc.Event). */
export interface EventRef {
  /** The widget, or the block with motion: the instances that lead to it, then its own ID, joined by /. */
  path: string;
  name: string;
  /** Where a block's spring came to rest ("rest"): at its designed value, away from it; anywhere when left out. */
  at?: 'home' | 'away';
}

/** A key binding (keys that run an action) or, on a screen, an event binding (core/doc.Binding). */
export interface Binding {
  id: string;
  name?: string;
  /** The keys of a key binding; an event binding has none. */
  keys?: string[];
  event?: EventRef;
  help?: string;
  action: Action;
  /** The screen of 'screen', the overlay root of 'overlay', the widget path of 'widget'. */
  target?: string;
  /** What a 'widget' binding tells its widget to do (one of its kind's verbs), how 'animate' moves the block. */
  verb?: string;
  /** The number a verb takes: the cells 'animate' moves to, a progress bar's percent. */
  value?: number;
}

export interface Screen {
  id: string;
  name: string;
  root: ParfaitNode;
  overlays?: ParfaitNode[];
  keys?: Binding[];
  focus?: string[];
}

export interface Component {
  id: string;
  name: string;
  root: ParfaitNode;
}

export interface ParfaitDocument {
  format: 'parfait';
  version: number;
  name: string;
  module?: string;
  screens: Screen[];
  components?: Component[];
  keys?: Binding[];
}

export type PropType = 'string' | 'text' | 'int' | 'bool' | 'enum' | 'color' | 'sides' | 'edges' | 'size' | 'component' | 'list';

export interface PropSpec {
  name: string;
  label: string;
  type: PropType;
  group: string;
  default: PropValue;
  options?: { value: string; label: string }[];
  min?: number;
  max?: number;
  help?: string;
  scope?: 'overlay';
  /** The fields of each item of a list prop. */
  fields?: PropSpec[];
  maxItems?: number;
  /** The name of one item of a list prop ("Column"). */
  item?: string;
  /** A list whose items hold a text for each item (by its id) of this other list prop: table rows and their columns. */
  follows?: string;
  /** The prop does anything only while another prop has one of these values (a form's columns, for its columns and grid layouts). */
  when?: { prop: string; values: string[] };
}

/** An event of a widget kind (core.EventSpec). */
/** What a binding can tell a widget of a kind to do (core.VerbSpec). */
export interface VerbSpec {
  name: string;
  label: string;
  help?: string;
  /** The number it takes (a percent), with its unit and range. */
  value?: { unit: string; min: number; max: number; default: number };
}

export interface EventSpec {
  name: string;
  label: string;
  help?: string;
  /** The keys that fire it while the widget has the keyboard. */
  keys?: string[];
  value?: string;
}

export interface Kind {
  name: string;
  label: string;
  description: string;
  category: string;
  icon: string;
  module?: string;
  container?: boolean;
  /** Its children are parts of its widget (a form's groups, a group's fields), not blocks of the layout. */
  owns?: boolean;
  /** The kinds a part sits in (a field sits in a group). */
  parents?: string[];
  /** The children a new node of the kind starts with. */
  template?: Template[];
  palette: boolean;
  props: PropSpec[];
  create?: Record<string, PropValue>;
  /** Props added when the node is created in a row or a column. */
  createIn?: Partial<Record<'row' | 'column', Record<string, PropValue>>>;
  word: string;
  /** Names nodes by the value of an enum prop (a container is a Row or a Column). */
  variant?: { prop: string; labels: Record<string, string>; words: Record<string, string> };
  /** The prop whose value names an unnamed node. */
  nameProp?: string;
  /** Set on stateful kinds (Bubbles widgets). */
  widget?: { focusable?: boolean; text?: boolean; keys?: string[]; events?: EventSpec[]; verbs?: VerbSpec[] };
}

/** A child a new node starts with (core.Template). */
export interface Template {
  kind: string;
  props?: Record<string, PropValue>;
  children?: Template[];
}

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface Box extends Rect {
  id: string;
  parent?: string;
  kind: string;
  depth: number;
  outer: Rect;
  inner: Rect;
  dir?: 'row' | 'column';
  overlay?: boolean;
  /** Set on the widget that has the keyboard. */
  focus?: boolean;
}

export interface Run {
  x: number;
  w: number;
  t: string;
  fg: number;
  bg: number;
  ul: number;
  a?: number;
  l?: string;
}

export interface Grid {
  width: number;
  height: number;
  rows: (Run[] | null)[];
}

export interface RenderResult {
  view: string;
  width: number;
  height: number;
  contentWidth: number;
  contentHeight: number;
  grid: Grid;
  boxes: Box[];
  /** prop names the prop a warning is about (shown under its field). */
  warnings: { id: string; prop?: string; message: string }[] | null;
  /** The focus order of the screen. */
  focus?: FocusEntry[];
  /** The widgets of the screen that have events or verbs, and the blocks with motion (motion set). */
  events?: { path: string; label: string; kind: string; motion?: boolean }[];
  /** Content another module renders (Markdown), still to be sent: the host renders it from args and gives it back under key. */
  missing?: ExternalRequest[];
  /** The keys of the external content the frame drew: give them again with the next render. */
  external?: string[];
  /** The Go names the export gives the fields of the frame's forms (their values), by node ID. */
  goNames?: Record<string, string>;
}

/** Content the core asks another module for (core.ExternalRequest). */
export interface ExternalRequest {
  key: string;
  module: string;
  kind: string;
  args: Record<string, unknown>;
}

/** One place of a screen's focus order (core.FocusEntry). */
export interface FocusEntry {
  path: string;
  label: string;
  kind: string;
  /** The overlay the widget is in, and whether it starts hidden. */
  overlay?: string;
  overlayId?: string;
  hidden?: boolean;
}

/** An event for a running design (core.Event). */
export type PlayEvent =
  | { type: 'resize'; width: number; height: number }
  | { type: 'key'; key: string }
  | { type: 'paste'; text: string }
  | { type: 'time'; ms: number }
  | { type: 'tick' }
  | { type: 'wheel'; dir: 'up' | 'down' };

/** What Play mode shows after each step. */
export interface Frame {
  session: number;
  result: RenderResult;
  screen: string;
  focus: string;
  focusLabel: string;
  quit: boolean;
  /** Why the program would crash here (a Bubbles panic), if it would. */
  crash?: string;
  /** Commands the core does not know (a Bubbles release added one): Play stops. */
  unknown?: string[];
  /** A chain of commands answering each other was cut: Play stops. */
  truncated?: boolean;
  /** When the next thing the program waits for time for is due (a spinner's next frame, a spring's), in ms from now; -1 for nothing. */
  next: number;
}

export interface ExportFile {
  path: string;
  content: string;
}

export interface Export {
  module: string;
  files: ExportFile[];
  screens: { id: string; name: string; flag: string; type: string; new: string; file: string }[];
}

/** What the canvas shows: a screen or a component. */
export type Target = { type: 'screen'; id: string } | { type: 'component'; id: string };
