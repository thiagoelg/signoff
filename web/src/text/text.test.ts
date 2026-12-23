import { describe, expect, test } from "vitest";
import { cellCount, cellOfUnit, rowCount, unitOfCell } from "./cells";
import { createMatcher } from "./find";
import { lineHtml } from "./html";
import { qualifierOf, wordAt } from "./words";

describe("cells", () => {
  test("tabs advance to the next stop", () => {
    expect(cellCount("\ta\tb", 4, 80)).toBe(9);
    expect(cellOfUnit("\ta\tb", 3, 4, 80)).toBe(8);
    expect(unitOfCell("\ta\tb", 8, 4, 80)).toBe(3);
  });
  test("emoji and CJK take two cells and never straddle a row", () => {
    expect(cellCount("a😀b", 4, 80)).toBe(4);
    expect(cellCount("abc漢", 4, 4)).toBe(6);
    expect(rowCount("abc漢", 4, 4)).toBe(2);
    expect(cellCount("\ta\tb", 4, 80)).toBe(9);
    expect(cellOfUnit("\ta\tb", 3, 4, 80)).toBe(8);
  });
  test("every position survives a round trip", () => {
    for (const text of ["plain text", "\tif (x) {", "é 漢字 👩‍👩‍👧 z", "a\u202eb"]) {
      for (let u = 0; u <= text.length; u++) {
        const cell = cellOfUnit(text, u, 4, 20);
        expect(cellOfUnit(text, unitOfCell(text, cell, 4, 20), 4, 20)).toBe(cell);
      }
    }
  });
  test("a trailing carriage return is not shown", () => {
    expect(cellCount("a\tb\r", 4, 80)).toBe(5);
  });
});

describe("lineHtml", () => {
  test("splits where colors and changes overlap", () => {
    expect(lineHtml("let a = 1", [3, 1, 6, 0], [[2, 5]], 4)).toBe(
      '<span class="t1">le</span><span class="t1 w">t</span><span class=" w"> a</span> = 1',
    );
  });
  test("escapes markup", () => {
    expect(lineHtml('<a href="x">&', undefined, undefined, 4)).toBe("&lt;a href=&quot;x&quot;&gt;&amp;");
  });
  test("expands tabs and exposes invisible characters", () => {
    expect(lineHtml("\ta", undefined, undefined, 4)).toBe("    a");
    expect(lineHtml("a\u202eb", undefined, undefined, 4)).toContain("U+202E");
  });
  test("renders text beyond the last token", () => {
    expect(lineHtml("ab cd", [2, 1], undefined, 4)).toBe('<span class="t1">ab</span> cd');
  });
});

describe("words", () => {
  test("finds the word and its qualifier", () => {
    const text = "x := http.Get(url)";
    const word = wordAt(text, 11)!;
    expect(word.text).toBe("Get");
    expect(qualifierOf(text, word)).toBe("http");
  });
});

describe("createMatcher", () => {
  const base = { text: "a.c", matchCase: false, regex: false, wholeWord: false };
  test("treats plain text literally", () => {
    const m = createMatcher(base);
    expect(typeof m === "function" && m("abc A.C")).toEqual([[4, 7]]);
  });
  test("reports a broken expression", () => {
    expect(typeof createMatcher({ ...base, text: "(", regex: true })).toBe("string");
  });
  test("empty matches do not loop", () => {
    const m = createMatcher({ ...base, text: "x*", regex: true });
    expect(typeof m === "function" && m("abc")).toEqual([]);
  });
});
