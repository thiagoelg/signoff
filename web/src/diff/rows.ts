import { escapeHtml, lineHtml } from "~/text";
import type { FileModel, Gap, Line, LinePair } from "./model";

interface Base {
  file: FileModel;
  top: number;
  height: number;
}

export interface FileRow extends Base {
  type: "file";
}
export interface GapRow extends Base {
  type: "gap";
  gap: Gap;
}
export interface LineRow extends Base, LinePair {
  type: "line";
}
export interface NoteRow extends Base {
  type: "note";
  text: string;
  action?: { name: string; label: string };
}
export interface WidgetRow extends Base {
  type: "widget";
  key: string;
  side: "LEFT" | "RIGHT";
}
export interface EndRow extends Base {
  type: "end";
}

export type DiffRow = FileRow | GapRow | LineRow | NoteRow | WidgetRow | EndRow;

export function gapHtml(model: FileModel, gap: Gap): string {
  const hidden = model.hiddenIn(gap);
  const first = gap.index === 0;
  const last = gap.end === undefined || gap.index === model.hunks.length;
  const label = hidden === undefined ? "" : `${hidden} unchanged line${hidden === 1 ? "" : "s"}`;
  const all = hidden === undefined || hidden > 20;
  const button = (action: string, hint: string, sign: string, keys = "") =>
    `<button data-action="${action}" aria-label="${hint}" data-hint="${hint}" data-keys="${keys}">${sign}</button>`;
  return `
    ${first ? "" : button("expand-down", "Show more below", "↓", "e")}
    ${last ? "" : button("expand-up", "Show more above", "↑", first ? "e" : "")}
    ${all ? button("expand-all", "Show all hidden lines", "↕", "E") : ""}
    <span class="hidden-count">${label}</span><span class="section">${escapeHtml(gap.section)}</span>`;
}

export function lineClass(line: Line | null): string {
  if (!line) {
    return "empty";
  }
  const kind = { "+": "add", "-": "del", " ": "ctx" }[line.kind];
  return line.moved ? `${kind} moved` : kind;
}

export interface Geometry {
  split: boolean;
  width: number;
  numberWidth: number;
  signWidth: number;
  charWidth: number;
  tab: number;
}

function number(n: number): string {
  return n > 0 ? String(n) : "";
}

function code(model: FileModel, line: Line, tab: number): string {
  return lineHtml(line.text, model.colorsOf(line), line.words, tab);
}

function sign(line: Line): string {
  if (line.moved) {
    const where = `${line.moved.path}:${line.moved.line}`;
    const text = line.kind === "-" ? `Moved to ${where}` : `Moved from ${where}`;
    return `<span class="sign" data-action="moved" title="${escapeHtml(text)}">${line.kind === "-" ? "»" : "«"}</span>`;
  }
  return `<span class="sign">${{ "+": "+", "-": "−", " ": "" }[line.kind]}</span>`;
}

const PLUS =
  '<button class="add-comment" data-action="add-comment" aria-label="Comment" data-hint="Comment on the line. Drag to pick several." data-keys="c">+</button>';

/** Renders one side, or the whole row when the file has only one side to show. */
function half(
  model: FileModel,
  line: Line | null,
  side: "left" | "right",
  g: Geometry,
  full: boolean,
): string {
  const width = full ? g.width : g.width / 2;
  const left = side === "right" && !full ? g.width / 2 : 0;
  if (!line) {
    return `<div class="half empty" style="left:${left}px;width:${width}px"></div>`;
  }
  const n = side === "left" ? line.old : line.new;
  return `<div class="half ${lineClass(line)}" style="left:${left}px;width:${width}px"><span class="num" style="width:${g.numberWidth}px">${number(n)}</span>${PLUS}${sign(line)}<div class="code">${code(model, line, g.tab)}</div></div>`;
}

export function splitHtml(row: LineRow, g: Geometry): string {
  const { status } = row.file.file;
  if (status === "added") {
    return half(row.file, row.right, "right", g, true);
  }
  if (status === "removed") {
    return half(row.file, row.left, "left", g, true);
  }
  return half(row.file, row.left, "left", g, false) + half(row.file, row.right, "right", g, false);
}

export function unifiedHtml(row: LineRow, g: Geometry): string {
  const line = row.right ?? row.left!;
  return `<div class="half ${lineClass(line)}" style="left:0;width:${g.width}px"><span class="num" style="width:${g.numberWidth}px">${number(line.old)}</span><span class="num" style="width:${g.numberWidth}px">${number(line.new)}</span>${PLUS}${sign(line)}<div class="code">${code(row.file, line, g.tab)}</div></div>`;
}
