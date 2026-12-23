import { DISPLAY_LIMIT, INVISIBLE, isSimple, walk } from "./cells";

const ESCAPES: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };

export function escapeHtml(text: string): string {
  return /[&<>"]/.test(text) ? text.replace(/[&<>"]/g, (c) => ESCAPES[c]) : text;
}

type Span = readonly number[];

/**
 * Renders one line. `tokens` alternates length and color class, and `marks`
 * lists the ranges that changed inside the line.
 */
export function lineHtml(
  text: string,
  tokens: readonly number[] | undefined,
  marks: readonly Span[] | undefined,
  tab: number,
): string {
  const simple = isSimple(text);
  const pieces = simple ? undefined : gridPieces(text, tab);
  const end = Math.min(text.length, DISPLAY_LIMIT);
  let html = "";
  let pos = 0;
  let token = 0;
  let tokenEnd = tokens?.length ? tokens[0] : end;
  let mark = 0;
  while (pos < end) {
    while (tokens && pos >= tokenEnd && token + 2 < tokens.length) {
      token += 2;
      tokenEnd += tokens[token];
    }
    while (marks && mark < marks.length && pos >= marks[mark][1]) {
      mark++;
    }
    const next = marks?.[mark];
    const marked = next !== undefined && pos >= next[0];
    let stop = Math.min(end, tokenEnd > pos ? tokenEnd : end);
    if (next) {
      stop = Math.min(stop, marked ? next[1] : next[0]);
    }
    const color = tokens && tokenEnd > pos ? tokens[token + 1] : 0;
    const body = pieces ? pieces.slice(pos, stop).join("") : escapeHtml(text.slice(pos, stop));
    if (color || marked) {
      html += `<span class="${color ? `t${color}` : ""}${marked ? " w" : ""}">${body}</span>`;
    } else {
      html += body;
    }
    pos = stop;
  }
  if (text.length > DISPLAY_LIMIT) {
    html += `<span class="cut"> … ${text.length - DISPLAY_LIMIT} more characters</span>`;
  }
  return html;
}

/** Returns the HTML of each character at its UTF-16 position, with fixed boxes for characters off the grid. */
function gridPieces(text: string, tab: number): string[] {
  const pieces = new Array<string>(text.length).fill("");
  for (const c of walk(text, tab)) {
    if (c.text === "\t") {
      pieces[c.unit] = " ".repeat(c.width);
    } else if (isSimple(c.text)) {
      pieces[c.unit] = escapeHtml(c.text);
    } else if (INVISIBLE.test(c.text)) {
      const code = c.text.charCodeAt(0).toString(16).toUpperCase().padStart(4, "0");
      pieces[c.unit] = `<b class="invisible" title="Invisible character U+${code}">·</b>`;
    } else {
      pieces[c.unit] = `<i class="c${c.width}">${escapeHtml(c.text)}</i>`;
    }
  }
  return pieces;
}
