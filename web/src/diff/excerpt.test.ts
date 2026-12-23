import { expect, test } from "vitest";
import type { DiffFile } from "~/api";
import { commonIndent, excerptHtml, hunkExcerptHtml } from "./excerpt";

const lines = [" a", " b", " c", " d", " e", " f", "-\told", "+\tnew", " g"];
const file = {
  path: "a.go",
  status: "modified",
  hunks: [{ oldStart: 10, oldLines: 8, newStart: 20, newLines: 8, section: "", lines }],
} as unknown as DiffFile;

/** The line numbers of an excerpt, with a star at the ones the comment is about. */
const numbers = (html: string | undefined) =>
  [...(html ?? "").matchAll(/<div class="([^"]*)"><span class="num">(\d+)/g)].map(
    ([, name, n]) => `${n}${name.includes("aimed") ? "*" : ""}`,
  );

test("shows a few lines before the commented ones and none after", () => {
  const one = excerptHtml(file, undefined, { side: "RIGHT", line: 26, startLine: 0 }, 4);
  expect(numbers(one)).toEqual(["23", "24", "25", "16", "26*"]);
  const several = excerptHtml(file, undefined, { side: "RIGHT", line: 22, startLine: 21 }, 4);
  expect(numbers(several)).toEqual(["20", "21*", "22*"]);
});

test("finds a removed line on the old side", () => {
  const html = excerptHtml(file, undefined, { side: "LEFT", line: 16, startLine: 0 }, 4);
  expect(numbers(html).at(-1)).toBe("16*");
  expect(excerptHtml(file, undefined, { side: "RIGHT", line: 99, startLine: 0 }, 4)).toBeUndefined();
});

test("takes the last line of the hunk that GitHub keeps", () => {
  expect(numbers(hunkExcerptHtml("@@ -1,2 +5,3 @@ func\n a\n+b\n c", 4))).toEqual(["5", "6", "7*"]);
  expect(hunkExcerptHtml("", 4)).toBeUndefined();
});

test("measures the indentation that all lines share", () => {
  expect(commonIndent([{ text: "\t\ta" }, { text: "" }, { text: "      b" }], 4)).toBe(6);
});
