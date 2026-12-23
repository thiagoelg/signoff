import "./surface.css";
import { cellOfUnit, unitOfCell } from "./cells";
import type { Matcher } from "./find";
import { type Word, wordAt, wordsIn } from "./words";

export interface Row {
  top: number;
  height: number;
}

export interface Pane {
  /** Distance in pixels from the left edge of the content to the first character. */
  left: number;
  cols: number;
}

export interface Metrics {
  charWidth: number;
  lineHeight: number;
  tab: number;
}

export interface Point<R> {
  row: R;
  pane: number;
  unit: number;
}

interface Selection<R> {
  anchor: Point<R>;
  head: Point<R>;
}

export interface SurfaceEvents<R> {
  cursor?(at: Point<R>): void;
  follow?(at: Point<R>, word: Word): void;
  hover?(at: Point<R> | null, word?: Word): void;
  menu?(at: Point<R>, event: MouseEvent): void;
  scroll?(): void;
}

export const OVERSCAN = 500;
const HOVER_DELAY = 350;
const EDGE = 28;
const MULTI_CLICK = 450;

/**
 * A scrollable area that shows any number of text rows and keeps only the
 * visible ones in the DOM. Selecting, copying and searching work on the text
 * itself, so they do not depend on what is currently rendered.
 */
export abstract class TextSurface<R extends Row> {
  readonly root: HTMLElement;
  protected readonly content: HTMLElement;
  protected rows: R[] = [];
  protected metrics: Metrics;
  protected mounted = new Map<R, HTMLElement>();
  cursor: Point<R> | null = null;

  private readonly cursorMark: HTMLElement;
  private selection: Selection<R> | null = null;
  private matcher: Matcher | null = null;
  private currentMatch: Point<R> | null = null;
  private activeWord = "";
  private hoverTimer = 0;
  private lastClick = { x: 0, y: 0, time: 0, count: 0 };
  private hovered: string | null = null;
  private readonly cleanups: (() => void)[] = [];

  constructor(
    metrics: Metrics,
    protected readonly events: SurfaceEvents<R>,
  ) {
    this.metrics = metrics;
    this.root = document.createElement("div");
    this.root.className = "surface";
    this.root.tabIndex = 0;
    this.content = document.createElement("div");
    this.content.className = "surface-content";
    this.cursorMark = document.createElement("div");
    this.cursorMark.className = "cursor-mark";
    this.content.append(this.cursorMark);
    this.root.append(this.content);
    this.listen(this.root, "scroll", () => this.onScroll(), { passive: true });
    this.listen(this.content, "pointerdown", (e) => this.onPointerDown(e));
    this.listen(this.content, "pointermove", (e) => this.onPointerMove(e));
    this.listen(this.content, "pointerleave", () => this.endHover());
    this.listen(this.content, "contextmenu", (e) => this.onContextMenu(e));
    this.listen(document, "copy", (e) => this.onCopy(e));
    const observer = new ResizeObserver(() => this.onResize());
    observer.observe(this.root);
    this.cleanups.push(() => observer.disconnect());
  }

  readonly paneCount: number = 1;

  /** Where the text of a pane starts in this row. Called only for panes that have text. */
  protected abstract paneOf(row: R, pane: number): Pane;
  /** The text of a row in a pane, or null when there is none. */
  abstract textOf(row: R, pane: number): string | null;
  protected abstract createRow(row: R): HTMLElement;
  /** Recomputes panes and row heights for the current width. */
  protected abstract layout(width: number): void;

  protected listen<T extends EventTarget, K extends string>(
    target: T,
    type: K,
    fn: (e: K extends keyof DocumentEventMap ? DocumentEventMap[K] : Event) => void,
    options?: AddEventListenerOptions,
  ): void {
    const handler = fn as EventListener;
    target.addEventListener(type, handler, options);
    this.cleanups.push(() => target.removeEventListener(type, handler, options));
  }

  destroy(): void {
    clearTimeout(this.hoverTimer);
    for (const fn of this.cleanups) {
      fn();
    }
    this.root.remove();
  }

  setMetrics(metrics: Metrics): void {
    this.metrics = metrics;
    this.width = 0;
    this.onResize();
  }

  private width = 0;

  private onResize(): void {
    const width = this.root.clientWidth;
    if (width === 0 || width === this.width) {
      this.renderVisible();
      return;
    }
    this.width = width;
    this.keepPosition(() => {
      this.unmountAll();
      this.layout(width);
    });
  }

  protected unmountAll(): void {
    for (const [row, el] of this.mounted) {
      this.removeRow(row, el);
    }
    this.mounted.clear();
  }

  protected removeRow(_row: R, el: HTMLElement): void {
    el.remove();
  }

  /** Replaces the rows. Rows that are the same object keep their element. */
  protected setRows(rows: R[]): void {
    let top = 0;
    for (const row of rows) {
      row.top = top;
      top += row.height;
    }
    this.rows = rows;
    this.content.style.height = `${top}px`;
    const alive = new Set(rows);
    for (const [row, el] of this.mounted) {
      if (alive.has(row)) {
        el.style.top = `${row.top}px`;
      } else {
        this.removeRow(row, el);
        this.mounted.delete(row);
      }
    }
    if (this.selection && !(alive.has(this.selection.anchor.row) && alive.has(this.selection.head.row))) {
      this.selection = null;
    }
    if (this.cursor && !alive.has(this.cursor.row)) {
      this.cursor = this.replaceLostCursor(this.cursor);
    }
    this.renderVisible();
  }

  /** Finds a new place for the cursor when its row is gone. */
  protected replaceLostCursor(lost: Point<R>): Point<R> | null {
    const row = this.rows[Math.min(this.indexAt(lost.row.top), this.rows.length - 1)];
    return row ? { ...lost, row } : null;
  }

  /** Runs a change to the rows so that the text on screen does not jump. */
  protected keepPosition(change: () => void): void {
    const y = this.root.scrollTop;
    const start = this.indexAt(y);
    const candidates = this.rows.slice(start, start + 60);
    const offsets = candidates.map((r) => r.top - y);
    change();
    const alive = new Set(this.rows);
    const i = candidates.findIndex((r) => alive.has(r));
    if (i >= 0) {
      this.root.scrollTop = candidates[i].top - offsets[i];
    }
    this.renderVisible();
  }

  /** Index of the row at a vertical position. */
  protected indexAt(y: number): number {
    let low = 0;
    let high = this.rows.length - 1;
    while (low < high) {
      const mid = (low + high + 1) >> 1;
      if (this.rows[mid].top <= y) {
        low = mid;
      } else {
        high = mid - 1;
      }
    }
    return Math.max(0, low);
  }

  private onScroll(): void {
    this.endHover();
    this.renderVisible();
    this.events.scroll?.();
  }

  protected renderVisible(): void {
    if (this.rows.length === 0 || this.root.clientHeight === 0) {
      return;
    }
    const from = this.root.scrollTop - OVERSCAN;
    const to = this.root.scrollTop + this.root.clientHeight + OVERSCAN;
    for (const [row, el] of this.mounted) {
      if ((row.top + row.height < from || row.top > to) && !el.contains(document.activeElement)) {
        this.removeRow(row, el);
        this.mounted.delete(row);
      }
    }
    const added = document.createDocumentFragment();
    for (let i = this.indexAt(from); i < this.rows.length && this.rows[i].top <= to; i++) {
      const row = this.rows[i];
      if (!this.mounted.has(row)) {
        const el = this.createRow(row);
        el.style.top = `${row.top}px`;
        el.style.height = `${row.height}px`;
        this.mounted.set(row, el);
        this.decorate(row, el);
        added.append(el);
      }
    }
    this.content.append(added);
    this.placeCursor();
  }

  /** Renders a row again after its content changed. */
  protected refresh(rows: Iterable<R>): void {
    for (const row of rows) {
      const old = this.mounted.get(row);
      if (old) {
        const el = this.createRow(row);
        el.style.top = `${row.top}px`;
        el.style.height = `${row.height}px`;
        this.mounted.set(row, el);
        this.decorate(row, el);
        old.replaceWith(el);
      }
    }
  }

  // Decorations: selection, search matches and occurrences of the current word.

  protected repaint(): void {
    for (const [row, el] of this.mounted) {
      this.decorate(row, el);
    }
    this.placeCursor();
  }

  protected decorate(row: R, el: HTMLElement): void {
    let html = "";
    for (let pane = 0; pane < this.paneCount; pane++) {
      const text = this.textOf(row, pane);
      if (text === null) {
        continue;
      }
      if (this.activeWord && text.includes(this.activeWord)) {
        for (const w of wordsIn(text)) {
          if (w.text === this.activeWord) {
            html += this.boxes(row, text, pane, w.start, w.end, "word");
          }
        }
      }
      if (this.matcher) {
        const current = this.currentMatch;
        for (const [start, end] of this.matcher(text)) {
          const isCurrent = current?.row === row && current.pane === pane && current.unit === start;
          html += this.boxes(row, text, pane, start, end, isCurrent ? "match current" : "match");
        }
      }
      const selected = this.selectedPart(row, pane, text);
      if (selected) {
        html += this.boxes(row, text, pane, selected[0], selected[1], "selected", selected[2]);
      }
    }
    const old = el.querySelector(":scope > .marks");
    if (!html) {
      old?.remove();
      return;
    }
    const marks = old ?? document.createElement("div");
    marks.className = "marks";
    marks.innerHTML = html;
    if (!old) {
      el.append(marks);
    }
  }

  private boxes(
    row: R,
    text: string,
    pane: number,
    start: number,
    end: number,
    name: string,
    withBreak = false,
  ): string {
    const { left, cols } = this.paneOf(row, pane);
    const { charWidth, lineHeight, tab } = this.metrics;
    const from = cellOfUnit(text, start, tab, cols);
    const to = cellOfUnit(text, end, tab, cols) + (withBreak ? 1 : 0);
    let html = "";
    for (let line = Math.floor(from / cols); line * cols < to; line++) {
      const a = Math.max(from - line * cols, 0);
      const b = Math.min(to - line * cols, cols);
      html += `<div class="${name}" style="left:${left + a * charWidth}px;top:${line * lineHeight}px;width:${(b - a) * charWidth}px;height:${lineHeight}px"></div>`;
    }
    return html;
  }

  setMatcher(matcher: Matcher | null, current: Point<R> | null): void {
    this.matcher = matcher;
    this.currentMatch = current;
    this.repaint();
  }

  // Cursor.

  setCursor(at: Point<R> | null): void {
    this.cursor = at;
    const text = at && this.textOf(at.row, at.pane);
    this.activeWord = (text && wordAt(text, at.unit)?.text) || "";
    if (this.activeWord.length < 2) {
      this.activeWord = "";
    }
    this.repaint();
    if (at) {
      this.events.cursor?.(at);
    }
  }

  /** The first and last row that the border of the cursor goes around. */
  protected rowsAround(cursor: Point<R>): [first: R, last: R] {
    return [cursor.row, cursor.row];
  }

  private placeCursor(): void {
    const at = this.cursor;
    const text = at && this.textOf(at.row, at.pane);
    this.cursorMark.hidden = !at;
    if (!at) {
      return;
    }
    const [first, last] = this.rowsAround(at);
    this.cursorMark.style.top = `${first.top}px`;
    this.cursorMark.style.height = `${last.top + last.height - first.top}px`;
    this.cursorMark.style.setProperty("--word-top", `${at.row.top - first.top}px`);
    const word = text ? wordAt(text, at.unit) : undefined;
    this.cursorMark.innerHTML =
      word && text ? this.boxes(at.row, text, at.pane, word.start, word.end, "caret-word") : "";
  }

  cursorWord(): { word: Word; text: string; at: Point<R> } | null {
    const text = this.cursor && this.textOf(this.cursor.row, this.cursor.pane);
    const word = this.cursor && text ? wordAt(text, this.cursor.unit) : undefined;
    return word && text && this.cursor ? { word, text, at: this.cursor } : null;
  }

  private findPane(row: R): number {
    for (let pane = 0; pane < this.paneCount; pane++) {
      if (this.textOf(row, pane) !== null) {
        return pane;
      }
    }
    return -1;
  }

  protected hasText(row: R): boolean {
    return this.findPane(row) >= 0;
  }

  /** Keeps the preferred pane when it has text in this row and uses another one otherwise. */
  protected pointIn(row: R, pane: number, unit = 0): Point<R> {
    if (this.textOf(row, pane) === null) {
      return { row, pane: Math.max(this.findPane(row), 0), unit };
    }
    return { row, pane, unit };
  }

  moveCursor(delta: number): void {
    const step = Math.sign(delta);
    let index = this.cursor ? this.indexAt(this.cursor.row.top) : this.firstVisible() - step;
    let left = Math.abs(delta);
    let target: R | undefined;
    for (index += step; index >= 0 && index < this.rows.length && left > 0; index += step) {
      if (this.hasText(this.rows[index])) {
        target = this.rows[index];
        left--;
      }
    }
    if (target) {
      this.setCursor(this.pointIn(target, this.cursor?.pane ?? this.paneCount - 1, this.cursor?.unit));
      this.reveal(target, "nearest");
    }
  }

  moveWord(delta: 1 | -1): void {
    const at = this.cursor;
    const text = at && this.textOf(at.row, at.pane);
    if (!at || !text) {
      this.moveCursor(1);
      return;
    }
    const words = wordsIn(text);
    const current = words.findIndex((w) => at.unit >= w.start && at.unit <= w.end);
    let next: Word | undefined;
    if (current >= 0) {
      next = words[current + delta];
    } else {
      next = delta > 0 ? words.find((w) => w.start > at.unit) : words.findLast((w) => w.end < at.unit);
    }
    if (next) {
      this.setCursor({ ...at, unit: next.start });
    }
  }

  protected firstVisible(): number {
    const top = this.root.scrollTop + this.stickyHeight();
    const i = this.indexAt(top);
    return this.rows[i]?.top < top ? i + 1 : i;
  }

  /** Height at the top of the viewport that something covers. */
  protected stickyHeight(): number {
    return 0;
  }

  reveal(row: R, mode: "nearest" | "center" | "top"): void {
    const view = this.root.clientHeight;
    const top = this.root.scrollTop + this.stickyHeight();
    const bottom = this.root.scrollTop + view;
    if (mode === "top") {
      this.root.scrollTop = row.top - this.stickyHeight();
    } else if (row.top < top || row.top + row.height > bottom) {
      if (mode === "center") {
        this.root.scrollTop = row.top - view / 3;
      } else if (row.top < top) {
        this.root.scrollTop = row.top - this.stickyHeight() - 3 * this.metrics.lineHeight;
      } else {
        this.root.scrollTop = row.top + row.height - view + 3 * this.metrics.lineHeight;
      }
    }
    this.renderVisible();
  }

  scrollPage(pages: number): void {
    this.root.scrollTop += pages * (this.root.clientHeight - this.stickyHeight() - 40);
    this.renderVisible();
    const row = this.rows[this.firstVisible()];
    if (row) {
      this.setCursor(this.pointIn(row, this.cursor?.pane ?? this.paneCount - 1));
    }
  }

  scrollToEdge(edge: "top" | "bottom"): void {
    this.root.scrollTop = edge === "top" ? 0 : this.root.scrollHeight;
    this.renderVisible();
    const row =
      edge === "top" ? this.rows.find((r) => this.hasText(r)) : this.rows.findLast((r) => this.hasText(r));
    if (row) {
      this.setCursor(this.pointIn(row, this.cursor?.pane ?? this.paneCount - 1));
    }
  }

  // Mouse.

  pointAt(clientX: number, clientY: number, forPane?: number): Point<R> | null {
    const box = this.content.getBoundingClientRect();
    const x = clientX - box.left;
    const y = clientY - box.top;
    const row = this.rows[this.indexAt(y)];
    if (!row) {
      return null;
    }
    const pane = forPane ?? this.paneAt(row, x);
    const text = this.textOf(row, pane);
    if (text === null) {
      return { row, pane, unit: 0 };
    }
    const { left, cols } = this.paneOf(row, pane);
    const { charWidth, lineHeight, tab } = this.metrics;
    const line = Math.min(
      Math.max(0, Math.floor((y - row.top) / lineHeight)),
      Math.ceil(row.height / lineHeight) - 1,
    );
    const col = Math.min(Math.max(0, (x - left) / charWidth), cols);
    return { row, pane, unit: unitOfCell(text, line * cols + col, tab, cols) };
  }

  protected paneAt(_row: R, _x: number): number {
    return 0;
  }

  /** Returns true when the subclass handles the event itself. */
  protected onGutterDown(_e: PointerEvent): boolean {
    return false;
  }

  private onPointerDown(e: PointerEvent): void {
    const target = e.target as Element;
    if (target.closest("[data-native]")) {
      this.clearSelection();
      return;
    }
    if (e.button !== 0) {
      return;
    }
    const handled = this.onGutterDown(e);
    if (!handled && target.closest("button, a, input, [data-action]")) {
      return;
    }
    e.preventDefault();
    this.root.focus({ preventScroll: true });
    document.getSelection()?.empty();
    if (handled) {
      return;
    }
    const at = this.pointAt(e.clientX, e.clientY);
    const text = at && this.textOf(at.row, at.pane);
    if (!at || text === null) {
      this.clearSelection();
      return;
    }
    if (e.ctrlKey || e.metaKey) {
      const word = wordAt(text, at.unit);
      this.setCursor(at);
      if (word) {
        this.events.follow?.(at, word);
      }
      return;
    }
    const clicks = this.countClicks(e);
    if (e.shiftKey && (this.selection || this.cursor)) {
      const anchor = this.selection?.anchor ?? this.cursor!;
      this.select(anchor, this.pointAt(e.clientX, e.clientY, anchor.pane)!);
    } else if (clicks === 2) {
      const word = wordAt(text, at.unit);
      this.select({ ...at, unit: word?.start ?? at.unit }, { ...at, unit: word?.end ?? at.unit });
    } else if (clicks >= 3) {
      this.select({ ...at, unit: 0 }, { ...at, unit: text.length });
    } else {
      this.selection = null;
      this.setCursor(at);
    }
    this.trackDrag(e, this.selection?.anchor ?? at);
  }

  /** Pointer events do not count clicks the way mouse events do. */
  private countClicks(e: PointerEvent): number {
    const last = this.lastClick;
    const near = Math.abs(e.clientX - last.x) + Math.abs(e.clientY - last.y) < 6;
    const count = near && e.timeStamp - last.time < MULTI_CLICK ? last.count + 1 : 1;
    this.lastClick = { x: e.clientX, y: e.clientY, time: e.timeStamp, count };
    return count;
  }

  private trackDrag(start: PointerEvent, anchor: Point<R>): void {
    this.drag(start, (x, y) => {
      const head = this.pointAt(x, y, anchor.pane);
      if (head && (this.selection || head.row !== anchor.row || head.unit !== anchor.unit)) {
        this.select(anchor, head);
      }
    });
  }

  /** Calls `move` while the button is down and scrolls when the pointer leaves the viewport. */
  protected drag(start: PointerEvent, move: (x: number, y: number) => void, done?: () => void): void {
    let { clientX: x, clientY: y } = start;
    let moved = false;
    let frame = 0;
    const box = this.root.getBoundingClientRect();
    const scroll = () => {
      const over = y < box.top + EDGE ? y - box.top - EDGE : Math.max(0, y - box.bottom + EDGE);
      if (moved && over !== 0) {
        this.root.scrollTop += Math.sign(over) * Math.min(60, 2 + Math.abs(over) / 3);
        this.renderVisible();
        move(x, y);
      }
      frame = requestAnimationFrame(scroll);
    };
    const onMove = (e: PointerEvent) => {
      moved = moved || Math.abs(e.clientX - x) + Math.abs(e.clientY - y) > 2;
      if (moved) {
        x = e.clientX;
        y = e.clientY;
        move(x, y);
      }
    };
    const stop = () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
      done?.();
    };
    frame = requestAnimationFrame(scroll);
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", stop);
    window.addEventListener("pointercancel", stop);
  }

  private onPointerMove(e: PointerEvent): void {
    if (e.buttons !== 0 || (e.target as Element).closest("[data-native]")) {
      this.endHover();
      return;
    }
    const at = this.pointAt(e.clientX, e.clientY);
    const text = at && this.textOf(at.row, at.pane);
    const word = at && text ? wordAt(text, at.unit) : undefined;
    this.root.classList.toggle("can-follow", Boolean(word) && (e.ctrlKey || e.metaKey));
    const key = at && word ? `${at.row.top}:${at.pane}:${word.start}` : null;
    if (key === this.hovered) {
      return;
    }
    this.endHover();
    this.hovered = key;
    if (at && word) {
      this.hoverTimer = window.setTimeout(() => this.events.hover?.(at, word), HOVER_DELAY);
    }
  }

  private endHover(): void {
    clearTimeout(this.hoverTimer);
    if (this.hovered !== null) {
      this.hovered = null;
      this.events.hover?.(null);
    }
  }

  private onContextMenu(e: MouseEvent): void {
    if ((e.target as Element).closest("[data-native]")) {
      return;
    }
    const at = this.pointAt(e.clientX, e.clientY);
    if (!at) {
      return;
    }
    e.preventDefault();
    if (this.textOf(at.row, at.pane) !== null && !this.isSelected(at)) {
      this.selection = null;
      this.setCursor(at);
    }
    this.events.menu?.(at, e);
  }

  /** Screen rectangle of a word, for placing popups. */
  rectOf(at: Point<R>, word: Word): DOMRect {
    const text = this.textOf(at.row, at.pane) ?? "";
    const { left, cols } = this.paneOf(at.row, at.pane);
    const { charWidth, lineHeight, tab } = this.metrics;
    const cell = cellOfUnit(text, word.start, tab, cols);
    const box = this.content.getBoundingClientRect();
    return new DOMRect(
      box.left + left + (cell % cols) * charWidth,
      box.top + at.row.top + Math.floor(cell / cols) * lineHeight,
      (word.end - word.start) * charWidth,
      lineHeight,
    );
  }

  // Selection.

  protected ordered(): [Point<R>, Point<R>] | null {
    if (!this.selection) {
      return null;
    }
    const { anchor, head } = this.selection;
    const forward = anchor.row === head.row ? anchor.unit <= head.unit : anchor.row.top < head.row.top;
    return forward ? [anchor, head] : [head, anchor];
  }

  select(anchor: Point<R>, head: Point<R>): void {
    this.selection = { anchor, head };
    this.cursor = this.textOf(head.row, head.pane) === null ? this.cursor : head;
    this.activeWord = "";
    this.repaint();
  }

  clearSelection(): void {
    if (this.selection) {
      this.selection = null;
      this.repaint();
    }
  }

  protected selectionEnd(): Point<R> | null {
    return this.ordered()?.[1] ?? null;
  }

  hasSelection(): boolean {
    return this.selection !== null;
  }

  private isSelected(at: Point<R>): boolean {
    const text = this.textOf(at.row, at.pane);
    const part = text === null ? null : this.selectedPart(at.row, at.pane, text);
    return part !== null && at.unit >= part[0] && at.unit <= part[1];
  }

  /** The selected range of a row, and whether its line break is selected too. */
  private selectedPart(row: R, pane: number, text: string): [number, number, boolean] | null {
    const range = this.ordered();
    if (!range || range[0].pane !== pane || row.top < range[0].row.top || row.top > range[1].row.top) {
      return null;
    }
    const start = row === range[0].row ? range[0].unit : 0;
    const last = row === range[1].row;
    return [start, last ? range[1].unit : text.length, !last];
  }

  /** Rows with text between the ends of the selection. */
  selectedRows(): { rows: R[]; pane: number } | null {
    const range = this.ordered();
    if (!range) {
      return null;
    }
    const pane = range[0].pane;
    const from = this.indexAt(range[0].row.top);
    const to = this.indexAt(range[1].row.top);
    return { pane, rows: this.rows.slice(from, to + 1).filter((r) => this.textOf(r, pane) !== null) };
  }

  selectedText(include: (row: R) => boolean = () => true): string {
    const found = this.selectedRows();
    if (!found) {
      return "";
    }
    return found.rows
      .filter(include)
      .map((row) => {
        const text = this.textOf(row, found.pane)!;
        const [start, end] = this.selectedPart(row, found.pane, text)!;
        return text.slice(start, end);
      })
      .join("\n");
  }

  protected selectRows(rows: R[], pane: number): void {
    const usable = rows.filter((r) => this.textOf(r, pane) !== null);
    const last = usable.at(-1);
    if (last) {
      this.select(
        { row: usable[0], pane, unit: 0 },
        { row: last, pane, unit: this.textOf(last, pane)!.length },
      );
    }
  }

  selectAll(): void {
    this.selectRows(this.rows, this.cursor?.pane ?? this.paneCount - 1);
  }

  private onCopy(e: ClipboardEvent): void {
    const active = document.activeElement;
    const inField = active instanceof HTMLTextAreaElement || active instanceof HTMLInputElement;
    if (
      !this.selection ||
      inField ||
      document.getSelection()?.isCollapsed === false ||
      !this.root.isConnected
    ) {
      return;
    }
    if (active !== this.root && active !== document.body) {
      return;
    }
    e.preventDefault();
    e.clipboardData?.setData("text/plain", this.selectedText());
  }
}

/** Measures the character width once the font has loaded. */
export async function measureFont(family: string, size: number, tab: number): Promise<Metrics> {
  await document.fonts.load(`${size}px ${family}`).catch(() => []);
  const probe = document.createElement("span");
  probe.style.cssText = `position:absolute;visibility:hidden;white-space:pre;font:${size}px ${family}`;
  probe.textContent = "0".repeat(200);
  document.body.append(probe);
  const charWidth = probe.getBoundingClientRect().width / 200;
  probe.remove();
  return { charWidth, lineHeight: Math.round(size * 1.5), tab };
}
