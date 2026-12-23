import { describe, expect, test } from "vitest";
import type { Diff, DiffFile, Hunk } from "~/api";
import { CommentableLines, FileModel, splitRows } from "./model";

function file(hunk: Partial<Hunk> & { lines: string[] }, over: Partial<DiffFile> = {}): DiffFile {
  const count = (skip: string) => hunk.lines.filter((l) => l[0] !== skip).length;
  return {
    path: "a.ts",
    oldPath: "a.ts",
    status: "modified",
    generated: false,
    additions: 0,
    deletions: 0,
    sha: "",
    binary: false,
    omitted: false,
    hunks: [{ oldStart: 10, newStart: 12, oldLines: count("+"), newLines: count("-"), section: "", ...hunk }],
    ...over,
  };
}

describe("splitRows", () => {
  test("aligns pairs and fills the rest in order", () => {
    const m = new FileModel(file({ lines: ["-a", "-b", "+x", "+y", "+B", " c"], pairs: { 4: 1 } }));
    const rows = splitRows(m.hunks[0]).map((r) => [r.left?.text ?? null, r.right?.text ?? null]);
    expect(rows).toEqual([
      ["a", "x"],
      [null, "y"],
      ["b", "B"],
      ["c", "c"],
    ]);
  });
});

describe("FileModel", () => {
  test("numbers lines and expands context on both sides", () => {
    const m = new FileModel(file({ lines: [" a", "-b", "+B", " c"] }));
    expect(m.hunks[0].lines.map((l) => [l.old, l.new])).toEqual([
      [10, 12],
      [11, 0],
      [0, 13],
      [12, 14],
    ]);
    const text = Array.from({ length: 40 }, (_, i) => `line ${i + 1}`).join("\n");
    m.setText({ path: "a.ts", sha: "", text: `${text}\n`, tokens: [] });
    const [first, last] = m.gaps;
    expect(m.hiddenIn(first)).toBe(11);
    expect(m.hiddenIn(last)).toBe(26);
    m.expand(last, "down");
    expect(m.shownAbove(last)[0].left).toMatchObject({ old: 13, new: 15, text: "line 15" });
    m.revealLine(39);
    expect(m.hiddenIn(last)).toBe(0);
  });
});

describe("CommentableLines", () => {
  const lines = new CommentableLines({
    files: [file({ lines: [" a", "-b", "+B", " c"] })],
  } as unknown as Diff);
  test("knows both sides", () => {
    expect(lines.textOf("a.ts", "LEFT", 11)).toBe("b");
    expect(lines.textOf("a.ts", "RIGHT", 13)).toBe("B");
    expect(lines.hunkOf("a.ts", "RIGHT", 15)).toBe(-1);
  });
  test("relocates a line by its text", () => {
    expect(lines.findText("a.ts", "RIGHT", "c", 99)).toBe(14);
    expect(lines.findText("a.ts", "RIGHT", "gone", 99)).toBeUndefined();
  });
});
