export interface Word {
  text: string;
  start: number;
  end: number;
}

const IDENTIFIER = /[\p{L}_$][\p{L}\p{N}_$]*/gu;

export function wordsIn(text: string): Word[] {
  return Array.from(text.matchAll(IDENTIFIER), (m) => ({
    text: m[0],
    start: m.index,
    end: m.index + m[0].length,
  }));
}

export function wordAt(text: string, unit: number): Word | undefined {
  return wordsIn(text).find((w) => unit >= w.start && unit <= w.end);
}

/** Returns "http" for the word "Get" in "http.Get", "http::Get" or "http->Get". */
export function qualifierOf(text: string, word: Word): string {
  return /([\p{L}\p{N}_$]+)(?:\.|::|->|\?\.)$/u.exec(text.slice(0, word.start))?.[1] ?? "";
}
