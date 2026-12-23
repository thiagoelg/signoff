import type { Diff, DiffFile, DiffTokens, FileText, MovedTo, Range, Side } from "~/api";

export interface Line {
  kind: "+" | "-" | " ";
  /** Line number in the old file, or 0. */
  old: number;
  /** Line number in the new file, or 0. */
  new: number;
  text: string;
  words?: Range[];
  moved?: MovedTo;
}

/** A row pairs the old and the new version of a line. Context lines are the same object on both sides. */
export const numberOf = (line: Line, side: Side): number => (side === "LEFT" ? line.old : line.new);

export interface LinePair {
  left: Line | null;
  right: Line | null;
}

interface HunkModel {
  oldStart: number;
  oldLines: number;
  newStart: number;
  newLines: number;
  section: string;
  lines: Line[];
  /** Index of the removed line that an added line replaces. */
  pairs: Map<Line, Line>;
}

/** Unchanged lines between two hunks. `above` and `below` count the lines already shown. */
export interface Gap {
  index: number;
  start: number;
  /** Last hidden line, or undefined when the length of the file is not known yet. */
  end: number | undefined;
  /** What to add to a new line number to get the old one. */
  toOld: number;
  above: number;
  below: number;
  section: string;
}

const EXPAND_STEP = 20;

export class FileModel {
  readonly hunks: HunkModel[];
  readonly gaps: Gap[];
  collapsed = false;
  tokens: DiffTokens | undefined;
  text: FileText | undefined;
  private textLines: string[] = [];

  constructor(readonly file: DiffFile) {
    this.hunks = file.hunks.map((h) => {
      let old = h.oldStart;
      let now = h.newStart;
      const lines = h.lines.map((raw, i): Line => {
        const kind = raw[0] as Line["kind"];
        return {
          kind,
          old: kind === "+" ? 0 : old++,
          new: kind === "-" ? 0 : now++,
          text: raw.slice(1),
          words: h.words?.[i],
          moved: h.moved?.[i],
        };
      });
      const pairs = new Map(
        Object.entries(h.pairs ?? {}).map(([added, removed]) => [lines[Number(added)], lines[removed]]),
      );
      return { ...h, lines, pairs };
    });
    this.gaps = this.findGaps();
  }

  private readonly contextLines = new Map<number, Line>();

  get path(): string {
    return this.file.path;
  }

  private findGaps(): Gap[] {
    if (this.file.status === "added" || this.file.status === "removed" || this.hunks.length === 0) {
      return [];
    }
    const gaps: Gap[] = [];
    let next = 1;
    let toOld = 0;
    this.hunks.forEach((h, index) => {
      gaps.push({ index, start: next, end: h.newStart - 1, toOld, above: 0, below: 0, section: h.section });
      next = h.newStart + h.newLines;
      toOld = h.oldStart + h.oldLines - next;
    });
    gaps.push({
      index: this.hunks.length,
      start: next,
      end: undefined,
      toOld,
      above: 0,
      below: 0,
      section: "",
    });
    return gaps;
  }

  setText(text: FileText): void {
    this.contextLines.clear();
    this.text = text;
    this.textLines = text.text.split("\n");
    if (this.textLines.at(-1) === "") {
      this.textLines.pop();
    }
    const last = this.gaps.at(-1);
    if (last) {
      last.end = this.textLines.length;
    }
  }

  hiddenIn(gap: Gap): number | undefined {
    return gap.end === undefined ? undefined : Math.max(0, gap.end - gap.start + 1 - gap.above - gap.below);
  }

  expand(gap: Gap, direction: "up" | "down" | "all"): void {
    const hidden = this.hiddenIn(gap) ?? 0;
    const count = direction === "all" ? hidden : Math.min(EXPAND_STEP, hidden);
    if (direction === "up") {
      gap.below += count;
    } else {
      gap.above += count;
    }
  }

  /** Expands until a line of the new file is visible. */
  revealLine(line: number): void {
    const gap = this.gaps.find(
      (g) => line >= g.start + g.above && g.end !== undefined && line <= g.end - g.below,
    );
    if (!gap?.end) {
      return;
    }
    if (line - gap.start < gap.end - line) {
      gap.above = Math.min(line - gap.start + 6, gap.end - gap.start + 1 - gap.below);
    } else {
      gap.below = Math.min(gap.end - line + 6, gap.end - gap.start + 1 - gap.above);
    }
  }

  private context(gap: Gap, from: number, to: number): LinePair[] {
    const out: LinePair[] = [];
    for (let n = from; n <= to; n++) {
      let line = this.contextLines.get(n);
      if (!line) {
        line = { kind: " ", old: n + gap.toOld, new: n, text: this.textLines[n - 1] ?? "" };
        this.contextLines.set(n, line);
      }
      out.push({ left: line, right: line });
    }
    return out;
  }

  shownAbove(gap: Gap): LinePair[] {
    return this.context(gap, gap.start, gap.start + gap.above - 1);
  }

  shownBelow(gap: Gap): LinePair[] {
    return gap.end === undefined ? [] : this.context(gap, gap.end - gap.below + 1, gap.end);
  }

  colorsOf(line: Line): readonly number[] | undefined {
    const tokens = line.kind === "-" ? this.tokens?.old[line.old] : this.tokens?.new[line.new];
    return tokens ?? (line.kind === " " ? (this.text?.tokens?.[line.new - 1] ?? undefined) : undefined);
  }
}

export function unifiedRows(h: { lines: Line[] }): LinePair[] {
  return h.lines.map((l) => ({ left: l.kind === "+" ? null : l, right: l.kind === "-" ? null : l }));
}

/** Puts replaced lines side by side. Lines without a counterpart fill up in order. */
export function splitRows(h: { lines: Line[]; pairs: Map<Line, Line> }): LinePair[] {
  const out: LinePair[] = [];
  let removed: Line[] = [];
  let added: Line[] = [];
  const flush = () => {
    let r = 0;
    let a = 0;
    const zip = (toRemoved: number, toAdded: number) => {
      while (r < toRemoved || a < toAdded) {
        out.push({ left: r < toRemoved ? removed[r++] : null, right: a < toAdded ? added[a++] : null });
      }
    };
    added.forEach((line, i) => {
      const partner = h.pairs.get(line);
      if (partner) {
        zip(removed.indexOf(partner), i);
        out.push({ left: removed[r++], right: added[a++] });
      }
    });
    zip(removed.length, added.length);
    removed = [];
    added = [];
  };
  for (const line of h.lines) {
    if (line.kind === "-") {
      if (added.length > 0) {
        flush();
      }
      removed.push(line);
    } else if (line.kind === "+") {
      added.push(line);
    } else {
      flush();
      out.push({ left: line, right: line });
    }
  }
  flush();
  return out;
}

/** Tells which lines GitHub accepts comments on: only those inside a hunk of the whole diff. */
export class CommentableLines {
  private readonly hunks = new Map<string, DiffFile["hunks"]>();

  constructor(diff: Diff) {
    for (const f of diff.files) {
      this.hunks.set(f.path, f.hunks);
    }
  }

  hasFile(path: string): boolean {
    return this.hunks.has(path);
  }

  hunkOf(path: string, side: Side, line: number): number {
    const hunks = this.hunks.get(path) ?? [];
    return hunks.findIndex((h) =>
      side === "LEFT"
        ? line >= h.oldStart && line < h.oldStart + h.oldLines
        : line >= h.newStart && line < h.newStart + h.newLines,
    );
  }

  /** The text of a commentable line. */
  textOf(path: string, side: Side, line: number): string | undefined {
    const hunk = this.hunks.get(path)?.[this.hunkOf(path, side, line)];
    if (!hunk) {
      return undefined;
    }
    let n = side === "LEFT" ? hunk.oldStart : hunk.newStart;
    const skip = side === "LEFT" ? "+" : "-";
    for (const raw of hunk.lines) {
      if (raw[0] === skip) {
        continue;
      }
      if (n === line) {
        return raw.slice(1);
      }
      n++;
    }
    return undefined;
  }

  /** Finds the commentable line with this text that is closest to where it used to be. */
  findText(path: string, side: Side, text: string, near: number): number | undefined {
    let best: number | undefined;
    const skip = side === "LEFT" ? "+" : "-";
    for (const hunk of this.hunks.get(path) ?? []) {
      let n = side === "LEFT" ? hunk.oldStart : hunk.newStart;
      for (const raw of hunk.lines) {
        if (raw[0] === skip) {
          continue;
        }
        if (raw.slice(1) === text && (best === undefined || Math.abs(n - near) < Math.abs(best - near))) {
          best = n;
        }
        n++;
      }
    }
    return best;
  }
}
