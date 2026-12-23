import type { FileText } from "~/api";
import "./code.css";
import {
  lineHtml,
  type Matcher,
  type Metrics,
  type Pane,
  rowCount,
  type SurfaceEvents,
  TextSurface,
} from "~/text";

export interface CodeRow {
  top: number;
  height: number;
  line: number;
  text: string;
}

/** Shows one whole file, with the changed lines in the color of added code. */
export class CodeView extends TextSurface<CodeRow> {
  private tokens: FileText["tokens"] | null = null;
  private changed: ReadonlySet<number> = new Set();
  private pane: Pane = { left: 0, cols: 80 };

  constructor(metrics: Metrics, events: SurfaceEvents<CodeRow>) {
    super(metrics, events);
    this.root.classList.add("code-view");
  }

  setFile(file: FileText, changed: ReadonlySet<number>): void {
    this.tokens = file.tokens;
    this.changed = changed;
    this.cursor = null;
    const lines = file.text.split("\n");
    if (lines.at(-1) === "" && lines.length > 1) {
      lines.pop();
    }
    this.rows = lines.map((text, i) => ({ top: 0, height: 0, line: i + 1, text }));
    this.layout(this.root.clientWidth);
  }

  protected override layout(width: number): void {
    const { charWidth, lineHeight, tab } = this.metrics;
    const left = Math.ceil(Math.max(4, String(this.rows.length).length) * charWidth) + 24;
    this.pane = { left, cols: Math.max(10, Math.floor((width - left - 8) / charWidth)) };
    for (const row of this.rows) {
      row.height = rowCount(row.text, tab, this.pane.cols) * lineHeight;
    }
    this.setRows(this.rows);
  }

  protected override paneOf(): Pane {
    return this.pane;
  }

  override textOf(row: CodeRow): string {
    return row.text;
  }

  protected override createRow(row: CodeRow): HTMLElement {
    const el = document.createElement("div");
    el.className = `row line${this.changed.has(row.line) ? " is-changed" : ""}`;
    const tokens = this.tokens?.[row.line - 1] ?? undefined;
    el.innerHTML = `<div class="half"><span class="num" style="width:${this.pane.left - 12}px">${row.line}</span><div class="code" style="margin-left:12px">${lineHtml(row.text, tokens, undefined, this.metrics.tab)}</div></div>`;
    return el;
  }

  goTo(line: number, unit = 0): void {
    const row = this.rows[Math.min(line, this.rows.length) - 1];
    if (row) {
      this.setCursor({ row, pane: 0, unit });
      this.reveal(row, "center");
    }
  }

  search(matcher: Matcher): { line: number; start: number }[] {
    return this.rows.flatMap((r) => matcher(r.text).map(([start]) => ({ line: r.line, start })));
  }

  showMatch(matcher: Matcher, match: { line: number; start: number }): void {
    const row = this.rows[match.line - 1];
    this.setMatcher(matcher, { row, pane: 0, unit: match.start });
    this.reveal(row, "center");
  }
}
