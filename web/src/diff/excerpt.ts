import type { DiffFile, DiffTokens, Side } from "~/api";
import { lineHtml } from "~/text";
import "./excerpt.css";
import { FileModel, type Line } from "./model";
import { lineClass } from "./rows";

export interface Aim {
  side: Side;
  line: number;
  /** The first of several lines, or 0. */
  startLine: number;
}

/** How many lines to show before the ones the comment is about. */
const BEFORE = 4;
const LONGEST = 14;

const numberOf = (line: Line, side: Side): number => (side === "LEFT" ? line.old : line.new);

/** The width of the space that every line starts with, in characters. */
export function commonIndent(lines: readonly { text: string }[], tab: number): number {
  const widths = lines
    .filter((l) => l.text.trim() !== "")
    .map((l) => [.../^\s*/.exec(l.text)![0]].reduce((w, c) => w + (c === "\t" ? tab - (w % tab) : 1), 0));
  return widths.length > 0 ? Math.min(...widths) : 0;
}

function html(model: FileModel, all: Line[], isAimed: (line: Line) => boolean, tab: number): string {
  const lines = all.slice(-LONGEST);
  const indent = commonIndent(lines, tab);
  const digits = Math.max(...lines.map((l) => String(l.new || l.old).length));
  const rows = lines.map((l) => {
    const sign = { "+": "+", "-": "−", " ": "" }[l.kind];
    const code = lineHtml(l.text, model.colorsOf(l), l.words, tab);
    return `<div class="${lineClass(l)}${isAimed(l) ? " aimed" : ""}"><span class="num">${l.new || l.old}</span><span class="sign">${sign}</span><div class="code">${code || " "}</div></div>`;
  });
  return `<div class="excerpt" style="--digits:${digits};--indent:${indent}">${rows.join("")}</div>`;
}

/** Renders the lines a comment is about and a few before them. Undefined when the diff does not hold them. */
export function excerptHtml(
  file: DiffFile,
  tokens: DiffTokens | undefined,
  aim: Aim,
  tab: number,
): string | undefined {
  const model = new FileModel(file);
  model.tokens = tokens;
  const start = aim.startLine || aim.line;
  const isAimed = (l: Line) => {
    const n = numberOf(l, aim.side);
    return n >= start && n <= aim.line && n > 0;
  };
  for (const { lines } of model.hunks) {
    const last = lines.findIndex((l) => numberOf(l, aim.side) === aim.line);
    if (last >= 0) {
      const first = lines.findIndex(isAimed);
      return html(model, lines.slice(Math.max(0, first - BEFORE), last + 1), isAimed, tab);
    }
  }
  return undefined;
}

/** The same from the text that GitHub keeps with a comment. Its last line is the commented one. */
export function hunkExcerptHtml(hunk: string, tab: number): string | undefined {
  const [header, ...lines] = hunk.split("\n");
  const [, old, now] = /^@@ -(\d+)(?:,\d+)? \+(\d+)/.exec(header) ?? [];
  if (!old || lines.length === 0) {
    return undefined;
  }
  const model = new FileModel({
    path: "",
    oldPath: "",
    status: "modified",
    generated: false,
    additions: 0,
    deletions: 0,
    sha: "",
    binary: false,
    omitted: false,
    hunks: [{ oldStart: Number(old), oldLines: 0, newStart: Number(now), newLines: 0, section: "", lines }],
  });
  const shown = model.hunks[0].lines.slice(-BEFORE - 1);
  return html(model, shown, (l) => l === shown.at(-1), tab);
}
