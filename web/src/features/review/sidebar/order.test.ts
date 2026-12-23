import { describe, expect, test } from "vitest";
import type { DiffFile } from "~/api";
import { buildTree, filesInOrder, visibleRows } from "./order";

const file = (path: string) => ({ path }) as DiffFile;

test("buildTree joins folders with a single child and lists folders first", () => {
  const rows = buildTree(["a10.go", "go.sum", "a/b/c/x_test.go", "a/b/c/x.go", "a9.go"].map(file));
  expect(rows.map((r) => `${r.type}:${r.label}`)).toEqual([
    "folder:a/b/c",
    "file:x_test.go",
    "file:x.go",
    "file:a9.go",
    "file:a10.go",
    "file:go.sum",
  ]);
  expect(filesInOrder(rows)[0]).toBe("a/b/c/x_test.go");
});

describe("visibleRows", () => {
  const rows = buildTree(["api/v1/a.go", "api/b.go", "web/c.ts", "d.md"].map(file));
  const labels = (...collapsed: string[]) => visibleRows(rows, new Set(collapsed)).map((r) => r.label);

  test("shows everything when nothing is collapsed", () => {
    expect(labels()).toHaveLength(rows.length);
  });

  test("hides the content of a folder at any depth", () => {
    expect(labels("api/")).toEqual(["api", "web", "c.ts", "d.md"]);
    expect(labels("api/v1/")).toEqual(["api", "v1", "b.go", "web", "c.ts", "d.md"]);
  });

  test("folders know all files inside", () => {
    expect(rows[0]).toMatchObject({ key: "api/", files: ["api/v1/a.go", "api/b.go"] });
  });
});
