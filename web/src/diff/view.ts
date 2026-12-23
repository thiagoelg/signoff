import type { Diff, DiffFile, DiffTokens, FileText, MovedTo, Side } from "~/api";
import {
  type Matcher,
  type Metrics,
  OVERSCAN,
  type Pane,
  type Point,
  rowCount,
  type SurfaceEvents,
  TextSurface,
} from "~/text";
import { FileModel, type Gap, type Line, numberOf, splitRows, unifiedRows } from "./model";
import "./diff.css";
import {
  type DiffRow,
  type Geometry,
  gapHtml,
  type LineRow,
  splitHtml,
  unifiedHtml,
  type WidgetRow,
} from "./rows";

export interface Widget {
  key: string;
  side: Side;
  /** Line the widget belongs to, or 0 for the file itself. */
  line: number;
  /** Fills the element and returns a function that cleans up. */
  mount(el: HTMLElement): () => void;
}

export interface LineTarget {
  path: string;
  side: Side;
  line: number;
  startSide: Side;
  startLine: number;
  /** Text of the last line, to find it again after new pushes. */
  anchor: string;
}

export interface DiffMatch {
  path: string;
  side: Side;
  line: number;
  start: number;
}

export interface FileHeader {
  setCollapsed(collapsed: boolean): void;
  dispose(): void;
}

export interface DiffEvents extends SurfaceEvents<DiffRow> {
  /** Fills the header of a file when it comes near the screen. */
  header(file: DiffFile, el: HTMLElement, collapsed: boolean): FileHeader;
  comment(target: LineTarget): void;
  moved(to: MovedTo): void;
  needTokens(path: string): void;
  needText(path: string): Promise<FileText>;
  needOmitted(path: string): void;
  currentFile(path: string): void;
}

const HEADER = 30;
const GAP = 24;
const END = 6;
const NOTE = 40;
const WIDGET_GUESS = 120;
const TOKEN_DELAY = 40;

interface HeaderHost {
  /** As tall as the file, so that the header inside stays pinned until the file ends. */
  box: HTMLElement;
  header: FileHeader;
}

interface WidgetHost {
  row: WidgetRow;
  el: HTMLElement;
  dispose: () => void;
}

/** Shows all files of a diff as one continuous, virtualised document. */
export class DiffView extends TextSurface<DiffRow> {
  readonly element: HTMLElement;
  override readonly paneCount = 2;
  private readonly headers = new Map<FileModel, HeaderHost>();
  private files: FileModel[] = [];
  private fileRows = new Map<FileModel, DiffRow[]>();
  private widgets = new Map<string, Widget[]>();
  private targets: readonly LineTarget[] = [];
  private aimed = new Map<DiffRow, Side | "BOTH">();
  private ranges: [first: DiffRow, last: DiffRow][] = [];
  private hosts = new Map<string, WidgetHost>();
  private split = true;
  private geometry: Geometry = { split: true, width: 0, numberWidth: 0, signWidth: 0, charWidth: 0, tab: 4 };
  private current: FileModel | null = null;
  private tokenTimer = 0;
  private readonly asked = new Set<FileModel>();
  private readonly lineRows = new WeakMap<Line, LineRow>();

  constructor(
    metrics: Metrics,
    private readonly on: DiffEvents,
  ) {
    super(metrics, on);
    this.element = document.createElement("div");
    this.element.className = "diff-view";
    this.element.append(this.root);
    this.listen(this.element, "click", (e) => this.onClick(e));
  }

  override destroy(): void {
    clearTimeout(this.tokenTimer);
    for (const host of this.hosts.values()) {
      host.dispose();
    }
    for (const { header } of this.headers.values()) {
      header.dispose();
    }
    super.destroy();
    this.element.remove();
  }

  // Content.

  setDiff(diff: Diff, order: string[], collapsed: (f: DiffFile) => boolean): void {
    const position = new Map(order.map((p, i) => [p, i]));
    this.files = diff.files
      .map((f) => new FileModel(f))
      .sort((a, b) => (position.get(a.path) ?? 0) - (position.get(b.path) ?? 0));
    for (const f of this.files) {
      f.collapsed = collapsed(f.file);
    }
    this.fileRows.clear();
    this.asked.clear();
    this.cursor = null;
    this.current = null;
    this.root.scrollTop = 0;
    this.layout(this.root.clientWidth);
  }

  setSplit(split: boolean): void {
    if (split === this.split) {
      return;
    }
    this.split = split;
    this.relayoutLines();
  }

  /** The line that stays in place when the layout changes: the one with the cursor, or the first on screen. */
  private anchorRow(): LineRow | undefined {
    const top = this.root.scrollTop + HEADER;
    const bottom = this.root.scrollTop + this.root.clientHeight;
    const row = this.cursor?.row;
    if (row?.type === "line" && row.top >= top && row.top < bottom) {
      return row;
    }
    for (let i = this.firstVisible(); i < this.rows.length && this.rows[i].top < bottom; i++) {
      const candidate = this.rows[i];
      if (candidate.type === "line") {
        return candidate;
      }
    }
  }

  /** Rebuilds every line row but keeps the place in the document. */
  private relayoutLines(): void {
    const anchor = this.anchorRow();
    const at = anchor && this.lineAt(anchor, anchor.right ? 1 : 0);
    const offset = anchor ? anchor.top - this.root.scrollTop : 0;
    const cursor = this.cursor && this.lineAt(this.cursor.row, this.cursor.pane);
    const unit = this.cursor?.unit ?? 0;
    this.unmountAll();
    this.fileRows.clear();
    this.cursor = null;
    this.layout(this.root.clientWidth);
    if (at) {
      this.root.scrollTop = (this.findRow(at.path, at.side, at.line)?.top ?? 0) - offset;
    }
    const row = cursor && this.findRow(cursor.path, cursor.side, cursor.line);
    if (row) {
      this.setCursor(this.pointIn(row, cursor.side === "LEFT" ? 0 : 1, unit));
    }
    this.renderVisible();
  }

  setTokens(path: string, tokens: DiffTokens): void {
    const file = this.file(path);
    if (file) {
      file.tokens = tokens;
      this.refresh(this.mountedLines(file));
    }
  }

  /** Asks for the colors of every file again, after better ones became available. */
  invalidateTokens(): void {
    this.asked.clear();
    this.requestTokens();
  }

  replaceFile(file: DiffFile): void {
    const i = this.files.findIndex((f) => f.path === file.path);
    if (i >= 0) {
      const collapsed = this.files[i].collapsed;
      this.fileRows.delete(this.files[i]);
      this.files[i] = new FileModel(file);
      this.files[i].collapsed = collapsed;
      this.keepPosition(() => this.assemble());
    }
  }

  setWidgets(widgets: Map<string, Widget[]>): void {
    const keys = (list: Widget[] = []) => list.map((w) => `${w.key}@${w.side}${w.line}`).join();
    const changed = this.files.filter((f) => keys(this.widgets.get(f.path)) !== keys(widgets.get(f.path)));
    const alive = new Set([...widgets.values()].flatMap((list) => list.map((w) => w.key)));
    this.widgets = widgets;
    if (changed.length === 0) {
      return;
    }
    for (const f of changed) {
      this.fileRows.delete(f);
    }
    this.keepPosition(() => this.assemble());
    for (const [key, host] of this.hosts) {
      if (!alive.has(key)) {
        host.dispose();
        this.hosts.delete(key);
      }
    }
  }

  /** Highlights the lines that the open comment boxes are about. */
  setTargets(targets: readonly LineTarget[]): void {
    this.targets = targets;
    this.findAimed();
    this.repaint();
  }

  private findAimed(): void {
    this.aimed.clear();
    this.ranges = [];
    for (const { path, side, line, startSide, startLine } of this.targets) {
      const file = this.file(path);
      const rows = (file && this.fileRows.get(file)) ?? [];
      const last = line > 0 ? this.findRow(path, side, line) : undefined;
      if (!last) {
        continue;
      }
      const first = (startLine > 0 && this.findRow(path, startSide, startLine)) || last;
      this.ranges.push([first, last]);
      for (const row of rows.slice(rows.indexOf(first), rows.indexOf(last) + 1)) {
        if (row.type !== "line") {
          continue;
        }
        if (startSide !== side) {
          this.aimed.set(row, "BOTH");
        } else if ([row.left, row.right].some((l) => l && numberOf(l, side) > 0)) {
          this.aimed.set(row, side);
        }
      }
    }
  }

  setCollapsed(path: string, collapsed: boolean): void {
    const file = this.file(path);
    if (!file || file.collapsed === collapsed) {
      return;
    }
    const header = this.fileRows.get(file)?.[0];
    const hidden = header !== undefined && header.top < this.root.scrollTop;
    file.collapsed = collapsed;
    this.fileRows.delete(file);
    this.keepPosition(() => this.assemble());
    const row = this.fileRows.get(file)?.[0];
    if (hidden && collapsed && row) {
      this.root.scrollTop = row.top;
    }
    this.headers.get(file)?.header.setCollapsed(collapsed);
  }

  isCollapsed(path: string): boolean {
    return this.file(path)?.collapsed ?? false;
  }

  private file(path: string): FileModel | undefined {
    return this.files.find((f) => f.path === path);
  }

  // Layout.

  protected override layout(width: number): void {
    const { charWidth, tab } = this.metrics;
    let highest = 0;
    for (const f of this.files) {
      const last = f.hunks.at(-1);
      if (last) {
        highest = Math.max(highest, last.oldStart + last.oldLines, last.newStart + last.newLines);
      }
    }
    const digits = Math.max(4, String(highest + 200).length);
    this.geometry = {
      split: this.split,
      width,
      charWidth,
      tab,
      numberWidth: Math.ceil(digits * charWidth) + 12,
      signWidth: Math.ceil(charWidth * 2) + 4,
    };
    const gutter = this.geometry.numberWidth * (this.split ? 1 : 2) + this.geometry.signWidth;
    this.content.style.setProperty("--sign", `${this.geometry.signWidth}px`);
    this.content.style.setProperty("--gutter", `${gutter}px`);
    for (const rows of this.fileRows.values()) {
      for (const row of rows) {
        if (row.type === "line") {
          row.height = this.lineHeight(row);
        }
      }
    }
    this.assemble();
  }

  private isFull(file: FileModel): boolean {
    return !this.split || file.file.status === "added" || file.file.status === "removed";
  }

  protected override paneOf(row: DiffRow, pane: number): Pane {
    const g = this.geometry;
    const full = this.isFull(row.file);
    const start = pane === 1 && !full ? g.width / 2 : 0;
    const gutter = g.numberWidth * (this.split ? 1 : 2) + g.signWidth;
    const available = (full ? g.width : g.width / 2) - gutter - 8;
    return { left: start + gutter, cols: Math.max(10, Math.floor(available / g.charWidth)) };
  }

  protected override paneAt(row: DiffRow, x: number): number {
    if (row.type !== "line") {
      return 1;
    }
    if (this.isFull(row.file)) {
      return row.right ? 1 : 0;
    }
    return x < this.geometry.width / 2 ? 0 : 1;
  }

  private lineHeight(row: LineRow): number {
    const lines = (line: Line | null, pane: number) =>
      line ? rowCount(line.text, this.metrics.tab, this.paneOf(row, pane).cols) : 1;
    return Math.max(lines(row.left, 0), lines(row.right, 1)) * this.metrics.lineHeight;
  }

  private assemble(): void {
    const all: DiffRow[] = [];
    for (const f of this.files) {
      let rows = this.fileRows.get(f);
      if (!rows) {
        rows = this.buildRows(f);
        this.fileRows.set(f, rows);
      }
      for (const row of rows) {
        all.push(row);
      }
    }
    this.findAimed();
    this.setRows(all);
  }

  private buildRows(file: FileModel): DiffRow[] {
    const base = { file, top: 0 };
    const rows: DiffRow[] = [{ ...base, type: "file", height: HEADER }];
    const end: DiffRow = { ...base, type: "end", height: END };
    if (file.collapsed) {
      return [...rows, end];
    }
    const widgets = this.widgets.get(file.path) ?? [];
    const placed = new Set<Widget>();
    const place = (list: Widget[]) => {
      for (const w of list) {
        placed.add(w);
        rows.push(this.widgetRow(file, w));
      }
    };
    place(widgets.filter((w) => w.line === 0));
    const note = this.noteFor(file);
    if (note) {
      rows.push({ ...base, type: "note", height: NOTE, ...note });
    }
    const addLines = (pairs: { left: Line | null; right: Line | null }[]) => {
      for (const { left, right } of pairs) {
        const row = this.lineRow(file, left, right);
        rows.push(row);
        if (widgets.length > placed.size) {
          place(
            widgets.filter((w) => !placed.has(w) && w.line === (w.side === "LEFT" ? left?.old : right?.new)),
          );
        }
      }
    };
    const addGap = (gap: Gap) => {
      addLines(file.shownAbove(gap));
      if (file.hiddenIn(gap) !== 0) {
        rows.push({ ...base, type: "gap", gap, height: GAP });
      }
      addLines(file.shownBelow(gap));
    };
    file.hunks.forEach((hunk, i) => {
      const gap = file.gaps[i];
      if (gap) {
        addGap(gap);
      }
      addLines(this.split ? splitRows(hunk) : unifiedRows(hunk));
    });
    const lastGap = file.gaps.at(-1);
    if (lastGap) {
      addGap(lastGap);
    }
    place(widgets.filter((w) => !placed.has(w)));
    return [...rows, end];
  }

  /** Reuses the row of the same lines, so that selection, cursor and elements survive a rebuild. */
  private lineRow(file: FileModel, left: Line | null, right: Line | null): LineRow {
    const key = (right ?? left)!;
    let row = this.lineRows.get(key);
    if (row?.left !== left || row.right !== right) {
      row = { type: "line", file, left, right, top: 0, height: 0 };
      this.lineRows.set(key, row);
    }
    row.height = this.lineHeight(row);
    return row;
  }

  private noteFor(file: FileModel): { text: string; action?: { name: string; label: string } } | null {
    const f = file.file;
    if (f.omitted && f.hunks.length === 0) {
      return {
        text: `GitHub does not include this diff because it is large (${f.additions + f.deletions} lines).`,
        action: { name: "load-omitted", label: "Load it" },
      };
    }
    if (f.hunks.length > 0) {
      return null;
    }
    if (f.binary) {
      return { text: "Binary file changed." };
    }
    return { text: f.status === "renamed" ? "Renamed without changes." : "No text changes to show." };
  }

  // Rendering.

  protected override createRow(row: DiffRow): HTMLElement {
    if (row.type === "widget") {
      return this.hosts.get(row.key)!.el;
    }
    const el = document.createElement("div");
    switch (row.type) {
      case "file":
      case "end":
        el.className = `row ${row.type}`;
        break;
      case "gap":
        el.className = "row gap";
        el.innerHTML = gapHtml(row.file, row.gap);
        break;
      case "note":
        el.className = "row note";
        el.textContent = row.text;
        if (row.action) {
          const button = document.createElement("button");
          button.dataset.action = row.action.name;
          button.textContent = row.action.label;
          el.append(button);
        }
        break;
      case "line":
        el.className = "row line";
        el.innerHTML = this.split ? splitHtml(row, this.geometry) : unifiedHtml(row, this.geometry);
    }
    return el;
  }

  private widgetRow(file: FileModel, w: Widget): WidgetRow {
    const existing = this.hosts.get(w.key);
    if (existing) {
      existing.row.file = file;
      existing.row.side = w.side;
      existing.el.classList.toggle("on-right", w.line > 0 && w.side === "RIGHT" && !this.isFull(file));
      return existing.row;
    }
    const row: WidgetRow = { type: "widget", key: w.key, side: w.side, file, top: 0, height: WIDGET_GUESS };
    const el = document.createElement("div");
    el.className = "row widget";
    el.classList.toggle("on-right", w.line > 0 && w.side === "RIGHT" && !this.isFull(file));
    el.dataset.native = "";
    const inner = document.createElement("div");
    inner.className = "widget-inner";
    el.append(inner);
    // The border shows which lines the comment in progress is about.
    el.addEventListener("focusin", () => {
      const above = this.rows.slice(0, this.rows.indexOf(row)).findLast((r) => r.type === "line");
      const side = above && this.aimed.get(above);
      if (above && side && above !== this.cursor?.row) {
        this.setCursor(this.pointIn(above, side === "LEFT" ? 0 : 1));
      }
    });
    const unmount = w.mount(inner);
    const observer = new ResizeObserver(() => {
      const height = inner.offsetHeight;
      if (height > 0 && height !== row.height) {
        row.height = height;
        el.style.height = `${height}px`;
        this.keepPosition(() => this.setRows(this.rows));
      }
    });
    observer.observe(inner);
    const dispose = () => {
      observer.disconnect();
      unmount();
      el.remove();
    };
    this.hosts.set(w.key, { row, el, dispose });
    return row;
  }

  protected override renderVisible(): void {
    super.renderVisible();
    this.renderHeaders();
    this.reportCurrentFile();
    clearTimeout(this.tokenTimer);
    this.tokenTimer = window.setTimeout(() => this.requestTokens(), TOKEN_DELAY);
  }

  private requestTokens(): void {
    const top = this.root.scrollTop;
    const bottom = top + this.root.clientHeight * 3;
    for (let i = this.indexAt(top); i < this.rows.length && this.rows[i].top < bottom; i++) {
      const { file } = this.rows[i];
      if (!this.asked.has(file) && !file.collapsed && file.hunks.length > 0) {
        this.asked.add(file);
        this.on.needTokens(file.path);
      }
    }
  }

  private *mountedLines(file: FileModel): Generator<DiffRow> {
    for (const row of this.mounted.keys()) {
      if (row.file === file && row.type === "line") {
        yield row;
      }
    }
  }

  protected override stickyHeight(): number {
    return HEADER;
  }

  private renderHeaders(): void {
    const from = this.root.scrollTop - OVERSCAN;
    const to = this.root.scrollTop + this.root.clientHeight + OVERSCAN;
    const extent = (file: FileModel) => {
      const rows = this.fileRows.get(file);
      const last = rows?.at(-1);
      return rows && last && { top: rows[0].top, bottom: last.top + last.height };
    };
    for (const [file, { box, header }] of this.headers) {
      const at = extent(file);
      if (!at || ((at.bottom < from || at.top > to) && !box.contains(document.activeElement))) {
        header.dispose();
        box.remove();
        this.headers.delete(file);
      }
    }
    const first = this.rows[this.indexAt(from)]?.file;
    for (let i = first ? this.files.indexOf(first) : this.files.length; i < this.files.length; i++) {
      const file = this.files[i];
      const at = extent(file)!;
      if (at.top > to) {
        break;
      }
      let host = this.headers.get(file);
      if (!host) {
        const box = document.createElement("div");
        box.className = "file-box";
        const el = document.createElement("div");
        el.className = "file-header";
        el.dataset.native = "";
        box.append(el);
        host = { box, header: this.on.header(file.file, el, file.collapsed) };
        this.headers.set(file, host);
        this.content.append(box);
      }
      const { box } = host;
      box.style.top = `${at.top}px`;
      box.style.height = `${at.bottom - at.top}px`;
    }
  }

  private reportCurrentFile(): void {
    const file = this.rows[this.indexAt(this.root.scrollTop)]?.file;
    if (file && file !== this.current) {
      this.current = file;
      this.on.currentFile(this.currentPath ?? file.path);
    }
  }

  // Text.

  override textOf(row: DiffRow, pane: number): string | null {
    if (row.type !== "line") {
      return null;
    }
    if (this.split) {
      return (pane === 0 ? row.left : row.right)?.text ?? null;
    }
    return pane === 1 ? (row.right ?? row.left)!.text : null;
  }

  private lineOf(row: LineRow, pane: number): Line | null {
    return this.split && pane === 0 ? row.left : (row.right ?? row.left);
  }

  lineAt(
    row: DiffRow | undefined,
    pane = 1,
  ): { path: string; side: Side; line: number; text: string } | null {
    if (row?.type !== "line") {
      return row ? { path: row.file.path, side: "RIGHT", line: 0, text: "" } : null;
    }
    const line = this.lineOf(row, pane) ?? row.left!;
    const left = line.kind === "-" || (this.split && pane === 0);
    return {
      path: row.file.path,
      side: left ? "LEFT" : "RIGHT",
      line: left ? line.old : line.new,
      text: line.text,
    };
  }

  // Actions.

  private onClick(e: Event): void {
    const button = (e.target as Element).closest<HTMLElement>("[data-action]");
    if (!button || button.closest(".widget")) {
      return;
    }
    const holder = button.closest(".row");
    const row = [...this.mounted].find(([, el]) => el === holder)?.[0];
    if (!row) {
      return;
    }
    const { path } = row.file;
    const action = button.dataset.action;
    switch (action) {
      case "load-omitted":
        this.on.needOmitted(path);
        break;
      case "expand-up":
      case "expand-down":
      case "expand-all":
        if (row.type === "gap") {
          void this.expand(row.file, row.gap, action.slice(7) as "up" | "down" | "all");
        }
        break;
      case "moved":
        if (row.type === "line") {
          const to = (button.closest(".half")?.classList.contains("del") ? row.left : row.right)?.moved;
          if (to) {
            this.on.moved(to);
          }
        }
    }
  }

  private async ensureText(file: FileModel): Promise<void> {
    if (!file.text) {
      file.setText(await this.on.needText(file.path));
    }
  }

  private async expand(file: FileModel, gap: Gap, direction: "up" | "down" | "all"): Promise<void> {
    await this.ensureText(file);
    file.expand(gap, direction);
    this.fileRows.delete(file);
    this.keepPosition(() => this.assemble());
  }

  /** Expands the hidden lines closest to the cursor. */
  expandAtCursor(all: boolean): void {
    const start = this.cursor ? this.indexAt(this.cursor.row.top) : this.firstVisible();
    for (let d = 0; d < this.rows.length; d++) {
      for (const row of [this.rows[start + d], this.rows[start - d]]) {
        if (row?.type === "gap" && row.file === this.rows[start].file) {
          void this.expand(row.file, row.gap, all ? "all" : row === this.rows[start - d] ? "up" : "down");
          return;
        }
      }
    }
  }

  /** The border shows what a comment covers: the selected lines, or those of the open comment box at the cursor. */
  protected override rowsAround(cursor: Point<DiffRow>): [first: DiffRow, last: DiffRow] {
    const selected = this.ordered();
    if (selected && selected[0].row.file === selected[1].row.file) {
      return [selected[0].row, selected[1].row];
    }
    const { top } = cursor.row;
    return (
      this.ranges.find(([, last]) => last === cursor.row) ??
      this.ranges.find(([first, last]) => first.top <= top && top <= last.top) ?? [cursor.row, cursor.row]
    );
  }

  protected override decorate(row: DiffRow, el: HTMLElement): void {
    super.decorate(row, el);
    const aimed = this.aimed.get(row);
    const halves = el.querySelectorAll(":scope > .half");
    for (const [i, half] of halves.entries()) {
      const side = halves.length === 1 ? aimed : i === 0 ? "LEFT" : "RIGHT";
      half.classList.toggle("aimed", aimed !== undefined && (aimed === "BOTH" || aimed === side));
    }
    // Keeps the comment button in view at the end of a selection.
    const end = this.selectionEnd();
    if (row === end?.row) {
      el.dataset.selectionEnd = String(end.pane);
    } else {
      delete el.dataset.selectionEnd;
    }
  }

  protected override onGutterDown(e: PointerEvent): boolean {
    const target = e.target as Element;
    const plus = target.closest(".add-comment") !== null;
    if (!plus && !target.closest(".num, .sign:not([data-action])")) {
      return false;
    }
    const at = this.pointAt(e.clientX, e.clientY);
    if (at?.row.type !== "line") {
      return false;
    }
    const selected = this.selectedRows();
    const inSelection = plus && selected?.pane === at.pane && selected.rows.includes(at.row);
    const start = e.shiftKey ? (selected?.rows[0] ?? this.cursor?.row ?? at.row) : at.row;
    const from = this.indexAt(start.file === at.row.file ? start.top : at.row.top);
    const update = (y: number) => {
      const head = this.pointAt(e.clientX, y, at.pane);
      if (head) {
        const to = this.indexAt(head.row.top);
        const rows = this.rows.slice(Math.min(from, to), Math.max(from, to) + 1);
        this.selectRows(
          rows.filter((r) => r.file === at.row.file),
          at.pane,
        );
      }
    };
    // The button comments on the lines that are selected already.
    if (!inSelection) {
      update(e.clientY);
    }
    this.drag(
      e,
      (_x, y) => update(y),
      () => {
        const target = plus ? this.target() : null;
        if (target) {
          this.on.comment(target);
        }
      },
    );
    return true;
  }

  /** The selected lines, or the line of the cursor. With `onlyNew`, removed lines are left out. */
  target(onlyNew = false): LineTarget | null {
    const selected = this.selectedRows();
    const pane = onlyNew ? 1 : (selected?.pane ?? this.cursor?.pane ?? 1);
    let rows = selected?.rows ?? (this.cursor ? [this.cursor.row] : []);
    rows = rows.filter((r) => r.type === "line" && r.file === rows[0].file && (!onlyNew || r.right !== null));
    const first = this.lineAt(rows[0], pane);
    const last = this.lineAt(rows.at(-1), pane);
    if (!first || !last || last.line === 0) {
      return null;
    }
    return {
      path: last.path,
      side: last.side,
      line: last.line,
      startSide: first.side,
      startLine: first.line,
      anchor: last.text,
    };
  }

  extendSelection(delta: 1 | -1): void {
    if (!this.cursor) {
      this.moveCursor(delta);
      return;
    }
    const selected = this.selectedRows();
    const anchor =
      this.extendFrom && selected?.rows.includes(this.extendFrom) ? this.extendFrom : this.cursor.row;
    this.extendFrom = anchor;
    const { pane } = this.cursor;
    this.moveCursor(delta);
    const [a, b] = [this.indexAt(anchor.top), this.indexAt(this.cursor.row.top)];
    const head = this.cursor;
    this.selectRows(this.rows.slice(Math.min(a, b), Math.max(a, b) + 1), pane);
    this.cursor = head;
    this.repaint();
  }

  private extendFrom: DiffRow | null = null;

  /** Selects the lines a selection spans, without those that were removed. */
  selectedNewText(): string {
    return this.selectedText((row) => row.type === "line" && row.right !== null);
  }

  // Navigation.

  private findRow(path: string, side: Side, line: number): DiffRow | undefined {
    const file = this.file(path);
    const rows = (file && this.fileRows.get(file)) ?? [];
    if (line === 0) {
      return rows[0];
    }
    return rows.find((r) => r.type === "line" && (side === "LEFT" ? r.left?.old : r.right?.new) === line);
  }

  has(path: string): boolean {
    return this.file(path) !== undefined;
  }

  /** Shows a line of the diff. Returns false when the diff does not contain it. */
  goTo(path: string, side: Side, line: number, unit = 0, expand = false): boolean {
    this.setCollapsed(path, false);
    let row = this.findRow(path, side, line);
    const file = this.file(path);
    if (!row && expand && file?.text && side === "RIGHT") {
      file.revealLine(line);
      this.fileRows.delete(file);
      this.assemble();
      row = this.findRow(path, side, line);
    }
    if (!row) {
      return false;
    }
    if (row.type === "file") {
      this.goToFile(path);
      return true;
    }
    this.clearSelection();
    this.setCursor(this.pointIn(row, side === "LEFT" && this.split ? 0 : 1, unit));
    this.reveal(row, "center");
    return true;
  }

  /** Scrolls to the header of a file, without moving the cursor. */
  showFileStart(path: string): void {
    const file = this.file(path);
    const header = file && this.fileRows.get(file)?.[0];
    if (header) {
      this.root.scrollTop = header.top;
      this.renderVisible();
    }
  }

  goToFile(path: string): void {
    const file = this.file(path);
    const rows = file && this.fileRows.get(file);
    if (!rows) {
      return;
    }
    this.root.scrollTop = rows[0].top;
    const line =
      rows.find((r) => r.type === "line" && this.isChange(r)) ?? rows.find((r) => r.type === "line");
    this.clearSelection();
    if (line) {
      this.setCursor(this.pointIn(line, 1));
    }
    this.renderVisible();
  }

  get currentPath(): string | undefined {
    return this.cursorInView()?.row.file.path ?? this.current?.path;
  }

  private cursorInView(): Point<DiffRow> | null {
    const at = this.cursor;
    const top = this.root.scrollTop;
    return at && at.row.top + at.row.height > top && at.row.top < top + this.root.clientHeight ? at : null;
  }

  stepFile(delta: 1 | -1): void {
    const i = this.files.findIndex((f) => f.path === this.currentPath);
    const next = this.files[i + delta];
    if (next) {
      this.goToFile(next.path);
    }
  }

  private isChange(row: DiffRow | undefined): boolean {
    return row?.type === "line" && (row.left?.kind ?? "+") + (row.right?.kind ?? "-") !== "  ";
  }

  /** Moves to the next block of changed lines. */
  stepChange(delta: 1 | -1): void {
    const from = this.cursorInView() ? this.indexAt(this.cursor!.row.top) : this.firstVisible() - 1;
    const isStart = (i: number) => this.isChange(this.rows[i]) && !this.isChange(this.rows[i - 1]);
    for (let i = from + delta; i >= 0 && i < this.rows.length; i += delta) {
      if (isStart(i)) {
        const row = this.rows[i];
        this.clearSelection();
        this.setCursor(this.pointIn(row, 1));
        this.reveal(row, "center");
        return;
      }
    }
  }

  /** Moves to the next comment and returns its key. */
  stepWidget(delta: 1 | -1, accept: (key: string) => boolean): string | undefined {
    const from = this.cursorInView() ? this.indexAt(this.cursor!.row.top) : this.firstVisible();
    for (let i = from + delta; i >= 0 && i < this.rows.length; i += delta) {
      const row = this.rows[i];
      if (row.type === "widget" && accept(row.key) && !(delta < 0 && this.widgetsAbove(from, i))) {
        this.focusWidget(row);
        return row.key;
      }
    }
    return undefined;
  }

  private widgetsAbove(from: number, i: number): boolean {
    return this.rows.slice(i + 1, from + 1).every((r) => r.type === "widget");
  }

  private focusWidget(row: WidgetRow): void {
    const lines = this.rows.slice(0, this.indexAt(row.top)).findLast((r) => r.type === "line");
    if (lines && lines.file === row.file) {
      this.setCursor(this.pointIn(lines, row.side === "LEFT" ? 0 : 1));
    }
    this.root.scrollTop = row.top - this.root.clientHeight / 3;
    this.renderVisible();
  }

  revealWidget(key: string): boolean {
    const host = this.hosts.get(key);
    if (!host) {
      return false;
    }
    this.setCollapsed(host.row.file.path, false);
    this.focusWidget(host.row);
    return true;
  }

  /** The widgets below the line of the cursor. */
  widgetsAtCursor(): string[] {
    const keys: string[] = [];
    if (this.cursor) {
      for (let i = this.indexAt(this.cursor.row.top) + 1; this.rows[i]?.type === "widget"; i++) {
        keys.push((this.rows[i] as WidgetRow).key);
      }
    }
    return keys;
  }

  // Search.

  search(matcher: Matcher, changedOnly: boolean): DiffMatch[] {
    const out: DiffMatch[] = [];
    for (const file of this.files) {
      const add = (line: Line, side: Side, n: number) => {
        for (const [start] of matcher(line.text)) {
          out.push({ path: file.path, side, line: n, start });
        }
      };
      for (const hunk of file.hunks) {
        for (const line of hunk.lines) {
          if (line.kind === "-") {
            add(line, "LEFT", line.old);
          } else if (line.kind === "+" || !changedOnly) {
            add(line, "RIGHT", line.new);
          }
        }
      }
    }
    return out;
  }

  showMatch(matcher: Matcher, match: DiffMatch): void {
    this.setCollapsed(match.path, false);
    const row = this.findRow(match.path, match.side, match.line);
    if (row) {
      const point = this.pointIn(row, match.side === "LEFT" && this.split ? 0 : 1, match.start);
      this.setMatcher(matcher, point);
      this.cursor = point;
      this.reveal(row, "center");
    }
  }
}
