/**
 * Lays text out on a grid of equally wide character cells. The renderer forces
 * every character onto this grid, so positions can be computed without
 * measuring the DOM.
 */

/** Longer lines are cut on screen. Copying and searching still use the full text. */
export const DISPLAY_LIMIT = 5000;

const SIMPLE = /^[\x20-\x7e\u00a1-\u00ac\u00ae-\u017f]*$/;
const SIMPLE_OR_TAB = /^[\t\x20-\x7e\u00a1-\u00ac\u00ae-\u017f]*$/;
const WIDE =
  /^[\p{Emoji_Presentation}\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}\p{sc=Hangul}\uff01-\uff60]|\ufe0f/u;
export const INVISIBLE = /^[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\u00a0]$/u;

const graphemes = new Intl.Segmenter("en", { granularity: "grapheme" });

export interface Cell {
  text: string;
  unit: number;
  cell: number;
  width: number;
}

export function isSimple(text: string): boolean {
  return SIMPLE.test(text);
}

/** The cell of a position in text without wide characters. Most indented code takes this fast path. */
function tabbedCell(text: string, unit: number, tab: number): number {
  const end = Math.min(unit, text.length, DISPLAY_LIMIT);
  let cell = 0;
  for (let i = 0; i < end; i++) {
    cell += text.charCodeAt(i) === 9 ? tab - (cell % tab) : 1;
  }
  return cell;
}

/** Walks the characters of a line. `cols` matters because a wide character never straddles two rows. */
export function* walk(text: string, tab: number, cols = Number.POSITIVE_INFINITY): Generator<Cell> {
  let cell = 0;
  for (const { segment, index } of graphemes.segment(text.slice(0, DISPLAY_LIMIT))) {
    if (segment === "\r" && index === text.length - 1) {
      return;
    }
    let width = 1;
    if (segment === "\t") {
      width = tab - (cell % tab);
    } else if (WIDE.test(segment)) {
      width = 2;
      if (cols > 1 && cell % cols === cols - 1) {
        cell++;
      }
    }
    yield { text: segment, unit: index, cell, width };
    cell += width;
  }
}

export function cellCount(text: string, tab: number, cols: number): number {
  if (isSimple(text)) {
    return Math.min(text.length, DISPLAY_LIMIT);
  }
  if (SIMPLE_OR_TAB.test(text)) {
    return tabbedCell(text, text.length, tab);
  }
  let end = 0;
  for (const c of walk(text, tab, cols)) {
    end = c.cell + c.width;
  }
  return end;
}

export function rowCount(text: string, tab: number, cols: number): number {
  return Math.max(1, Math.ceil(cellCount(text, tab, cols) / cols));
}

export function cellOfUnit(text: string, unit: number, tab: number, cols: number): number {
  if (isSimple(text)) {
    return Math.min(unit, text.length, DISPLAY_LIMIT);
  }
  if (SIMPLE_OR_TAB.test(text)) {
    return tabbedCell(text, unit, tab);
  }
  let end = 0;
  for (const c of walk(text, tab, cols)) {
    if (c.unit + c.text.length > unit) {
      return c.cell;
    }
    end = c.cell + c.width;
  }
  return end;
}

/** Finds the character boundary nearest to a fractional cell, as a click between two characters does. */
export function unitOfCell(text: string, cell: number, tab: number, cols: number): number {
  if (isSimple(text)) {
    return Math.max(0, Math.min(Math.round(cell), text.length));
  }
  for (const c of walk(text, tab, cols)) {
    if (cell < c.cell + c.width / 2) {
      return c.unit;
    }
  }
  return text.length;
}
