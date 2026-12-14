// Types of the easel document and of the core API. They mirror core/doc and
// the JSON the Go core returns.

export type SizeMode = 'hug' | 'fixed' | 'fill';
export interface Size {
  mode: SizeMode;
  value?: number;
}

export type PropValue = string | number | boolean | number[] | boolean[] | Size;

export interface EaselNode {
  id: string;
  kind: string;
  name?: string;
  props?: Record<string, PropValue>;
  children?: EaselNode[];
}

export interface Screen {
  id: string;
  name: string;
  root: EaselNode;
  overlays?: EaselNode[];
}

export interface Component {
  id: string;
  name: string;
  root: EaselNode;
}

export interface EaselDocument {
  format: 'easel';
  version: number;
  name: string;
  module?: string;
  screens: Screen[];
  components?: Component[];
}

export type PropType = 'string' | 'text' | 'int' | 'bool' | 'enum' | 'color' | 'sides' | 'edges' | 'size' | 'component';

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
}

export interface Kind {
  name: string;
  label: string;
  description: string;
  category: string;
  icon: string;
  module?: string;
  container?: boolean;
  palette: boolean;
  props: PropSpec[];
  create?: Record<string, PropValue>;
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
  warnings: { id: string; message: string }[] | null;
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
