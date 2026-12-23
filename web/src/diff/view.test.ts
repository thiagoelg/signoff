// @vitest-environment happy-dom
import { beforeEach, describe, expect, test } from "vitest";
import type { Diff } from "~/api";
import { createMatcher, type Matcher } from "~/text";
import { type DiffEvents, DiffView, type LineTarget, type Widget } from "./view";

const WIDTH = 1200;
const HEIGHT = 600;
const LINE = 20;

const patch = (count: number) => Array.from({ length: count }, (_, i) => ` line ${i + 1}`);

const diff = {
  id: "d",
  from: "a",
  to: "b",
  files: [
    {
      path: "a.go",
      oldPath: "a.go",
      status: "modified",
      generated: false,
      additions: 1,
      deletions: 1,
      sha: "1",
      binary: false,
      omitted: false,
      hunks: [
        {
          oldStart: 1,
          oldLines: 3,
          newStart: 1,
          newLines: 3,
          section: "",
          lines: [" func a() {", "-\treturn 1", "+\treturn 2", " }"],
          pairs: { 2: 1 },
        },
      ],
    },
    {
      path: "b.go",
      oldPath: "b.go",
      status: "modified",
      generated: false,
      additions: 0,
      deletions: 0,
      sha: "2",
      binary: false,
      omitted: false,
      hunks: [{ oldStart: 1, oldLines: 5000, newStart: 1, newLines: 5000, section: "", lines: patch(5000) }],
    },
  ],
} as unknown as Diff;

let commented: LineTarget[] = [];
const header: DiffEvents["header"] = (file, el) => {
  el.textContent = file.path;
  return { setCollapsed: () => {}, dispose: () => {} };
};
const events = new Proxy({} as DiffEvents, {
  get: (_, name) =>
    name === "comment"
      ? (t: LineTarget) => commented.push(t)
      : name === "header"
        ? header
        : () => new Promise(() => {}),
});

let view: DiffView;

beforeEach(() => {
  Object.defineProperty(HTMLElement.prototype, "clientWidth", { configurable: true, get: () => WIDTH });
  Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => HEIGHT });
  document.body.replaceChildren();
  commented = [];
  view = new DiffView({ charWidth: 8, lineHeight: LINE, tab: 4 }, events);
  document.body.append(view.element);
  view.setDiff(diff, ["a.go", "b.go"], () => false);
});

const mountedLines = () => view.element.querySelectorAll(".row.line").length;

describe("DiffView", () => {
  test("mounts only what is near the screen", () => {
    expect(mountedLines()).toBeGreaterThan(20);
    expect(mountedLines()).toBeLessThan(200);
  });

  test("pins one header for each file near the screen", () => {
    const boxes = () => [...view.element.querySelectorAll<HTMLElement>(".file-box")];
    const names = () => boxes().map((b) => b.firstElementChild?.textContent);
    expect(names()).toEqual(["a.go", "b.go"]);
    const [a, b] = boxes();
    expect(Number.parseInt(a.style.top, 10) + Number.parseInt(a.style.height, 10)).toBe(
      Number.parseInt(b.style.top, 10),
    );
    view.goTo("b.go", "RIGHT", 4000);
    expect(names()).toEqual(["b.go"]);
  });

  test("shows the start of a file although its rows were rebuilt", () => {
    const widget: Widget = { key: "w", side: "RIGHT", line: 0, mount: () => () => {} };
    view.goTo("b.go", "RIGHT", 100);
    view.setWidgets(new Map([["b.go", [widget]]]));
    view.showFileStart("b.go");
    const boxes = [...view.element.querySelectorAll<HTMLElement>(".file-box")];
    const box = boxes.find((b) => b.textContent?.includes("b.go"));
    expect(`${view.root.scrollTop}px`).toBe(box?.style.top);
  });

  test("copies everything, also what is not mounted", () => {
    view.setSplit(false);
    view.selectAll();
    const text = view.selectedText();
    expect(text.startsWith("func a() {\n\treturn 1\n\treturn 2\n}\nline 1\nline 2\n")).toBe(true);
    expect(text.trimEnd().endsWith("line 5000")).toBe(true);
    expect(view.selectedNewText()).not.toContain("return 1");
  });

  test("finds text outside of the screen and scrolls to it", () => {
    const matcher = createMatcher({ text: "line 4321", matchCase: false, regex: false, wholeWord: false });
    const [match, ...rest] = view.search(matcher as Matcher, false);
    expect(rest).toHaveLength(0);
    expect(match).toMatchObject({ path: "b.go", line: 4321 });
    view.showMatch(matcher as Matcher, match);
    expect(view.element.querySelector(".match.current")).not.toBeNull();
    expect(view.root.scrollTop).toBeGreaterThan(4000 * LINE);
  });

  test("keeps cursor and selection when a comment opens", () => {
    view.goTo("b.go", "RIGHT", 10);
    view.extendSelection(1);
    const before = view.target();
    const widget: Widget = { key: "w", side: "RIGHT", line: 11, mount: () => () => {} };
    view.setWidgets(new Map([["b.go", [widget]]]));
    expect(view.target()).toEqual(before);
    expect(before).toMatchObject({ path: "b.go", startLine: 10, line: 11 });
    expect(view.element.querySelector(".row.widget")).not.toBeNull();
  });

  test("keeps the line in place when the layout changes", () => {
    view.goTo("b.go", "RIGHT", 3000);
    const offset = () => view.cursor!.row.top - view.root.scrollTop;
    const before = offset();
    view.setSplit(false);
    expect(view.lineAt(view.cursor!.row)).toMatchObject({ path: "b.go", line: 3000 });
    expect(offset()).toBe(before);
  });
});

describe("commenting with the mouse", () => {
  const rowOf = (line: number) => {
    view.goTo("b.go", "RIGHT", line);
    return view.cursor!.row;
  };
  const press = (selector: string, line: number, options: PointerEventInit = {}) => {
    const row = rowOf(line);
    const el = [...view.element.querySelectorAll<HTMLElement>(".row.line")].find(
      (e) => e.style.top === `${row.top}px`,
    )!;
    const halves = el.querySelectorAll(selector);
    halves[halves.length - 1].dispatchEvent(
      new PointerEvent("pointerdown", {
        bubbles: true,
        button: 0,
        clientX: 900,
        clientY: row.top + 5,
        ...options,
      }),
    );
  };
  const moveTo = (line: number) =>
    window.dispatchEvent(new PointerEvent("pointermove", { clientX: 900, clientY: rowOf(line).top + 5 }));
  const release = () => window.dispatchEvent(new PointerEvent("pointerup"));

  test("a click on + comments on that line", () => {
    press(".add-comment", 5);
    release();
    expect(commented).toMatchObject([{ path: "b.go", side: "RIGHT", startLine: 5, line: 5 }]);
  });

  test("dragging + covers several lines, in both directions", () => {
    press(".add-comment", 5);
    moveTo(8);
    release();
    press(".add-comment", 9);
    moveTo(7);
    release();
    expect(commented).toMatchObject([
      { startLine: 5, line: 8 },
      { startLine: 7, line: 9 },
    ]);
  });

  test("a selection made before is kept by + inside of it", () => {
    press(".num", 5);
    moveTo(7);
    release();
    expect(commented).toHaveLength(0);
    const row = view.selectedRows()!.rows.at(-1)!;
    const el = view.element.querySelector<HTMLElement>("[data-selection-end]")!;
    expect(el.style.top).toBe(`${row.top}px`);
    [...el.querySelectorAll(".add-comment")]
      .at(-1)!
      .dispatchEvent(
        new PointerEvent("pointerdown", { bubbles: true, button: 0, clientX: 900, clientY: row.top + 5 }),
      );
    release();
    expect(commented).toMatchObject([{ startLine: 5, line: 7 }]);
  });

  test("suggestions leave out removed lines", () => {
    view.setSplit(false);
    view.goTo("a.go", "LEFT", 2);
    view.extendSelection(1);
    expect(view.target()).toMatchObject({ startSide: "LEFT", startLine: 2, line: 2 });
    expect(view.target(true)).toMatchObject({ startSide: "RIGHT", startLine: 2, line: 2 });
  });
});

describe("lines with an open comment box", () => {
  const target = (side: "LEFT" | "RIGHT", line: number, startSide = side, startLine = line): LineTarget => ({
    path: "a.go",
    side,
    line,
    startSide,
    startLine,
    anchor: "",
  });
  const aimed = () => [...view.element.querySelectorAll(".aimed > .code")].map((e) => e.textContent?.trim());

  test("are highlighted on the commented side only", () => {
    view.setTargets([target("RIGHT", 3, "RIGHT", 1)]);
    expect(aimed()).toEqual(["func a() {", "return 2", "}"]);
    view.setTargets([target("LEFT", 2)]);
    expect(aimed()).toEqual(["return 1"]);
    view.setTargets([]);
    expect(aimed()).toEqual([]);
  });

  test("have one border around all of them while the cursor is inside", () => {
    const border = () => {
      const { top, height } = view.element.querySelector<HTMLElement>(".cursor-mark")!.style;
      return [Number.parseInt(top, 10), Number.parseInt(height, 10)];
    };
    view.setTargets([target("RIGHT", 3, "RIGHT", 1)]);
    view.goTo("a.go", "RIGHT", 2);
    const [top, height] = border();
    expect(height).toBe(3 * LINE);
    view.goTo("b.go", "RIGHT", 1);
    expect(border()[1]).toBe(LINE);
    view.setTargets([]);
    view.goTo("a.go", "RIGHT", 1);
    expect(border()).toEqual([top, LINE]);
    view.extendSelection(1);
    expect(border()).toEqual([top, height - LINE]);
  });

  test("stay highlighted after a click elsewhere and in the other layout", () => {
    view.setTargets([target("RIGHT", 2, "LEFT", 2)]);
    expect(aimed()).toEqual(["return 1", "return 2"]);
    view.setSplit(false);
    view.clearSelection();
    view.goTo("a.go", "RIGHT", 3);
    expect(aimed()).toEqual(["return 1", "return 2"]);
    view.setTargets([target("RIGHT", 2, "RIGHT", 1)]);
    expect(aimed()).toEqual(["func a() {", "return 2"]);
  });
});
