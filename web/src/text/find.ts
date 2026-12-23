export interface FindOptions {
  text: string;
  matchCase: boolean;
  regex: boolean;
  wholeWord: boolean;
}

export type Matcher = (line: string) => [number, number][];

const MAX_PER_LINE = 1000;

/** Returns an error message when the regular expression is invalid. */
export function createMatcher(o: FindOptions): Matcher | string {
  let source = o.regex ? o.text : o.text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  if (o.wholeWord) {
    source = `(?<![\\p{L}\\p{N}_])(?:${source})(?![\\p{L}\\p{N}_])`;
  }
  let pattern: RegExp;
  try {
    pattern = new RegExp(source, o.matchCase ? "gu" : "giu");
  } catch (e) {
    return e instanceof Error ? e.message : String(e);
  }
  return (line) => {
    const found: [number, number][] = [];
    for (const m of line.matchAll(pattern)) {
      if (m[0].length > 0) {
        found.push([m.index, m.index + m[0].length]);
      }
      if (found.length === MAX_PER_LINE) {
        break;
      }
    }
    return found;
  };
}
