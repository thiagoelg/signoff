export interface FuzzyHit<T> {
  item: T;
  score: number;
  /** Positions of the matched characters. */
  at: number[];
}

const WHOLE_MATCH = 1000;
const BOUNDARY = /[/\\_\-.\s#]/;

/** Scores how well the characters of `query` appear, in order, in `text`. Returns null without a match. */
export function fuzzyMatch(query: string, text: string): { score: number; at: number[] } | null {
  if (!query) {
    return { score: 0, at: [] };
  }
  const q = query.toLowerCase();
  const t = text.toLowerCase();
  const whole = t.lastIndexOf(q);
  if (whole >= 0) {
    const atStart = whole === 0 || BOUNDARY.test(text[whole - 1]);
    const inName = whole > text.lastIndexOf("/");
    return {
      score: WHOLE_MATCH + (atStart ? 200 : 0) + (inName ? 300 : 0) - text.length,
      at: Array.from(q, (_, i) => whole + i),
    };
  }
  const at: number[] = [];
  let score = 0;
  let i = t.length - 1;
  // Matching from the end favors the file name over the folders.
  for (let j = q.length - 1; j >= 0; j--) {
    if (q[j] === " ") {
      continue;
    }
    while (i >= 0 && t[i] !== q[j]) {
      i--;
    }
    if (i < 0) {
      return null;
    }
    const previous = text[i - 1] ?? "/";
    score += BOUNDARY.test(previous) ? 30 : at[0] === i + 1 ? 20 : 0;
    at.unshift(i);
    i--;
  }
  return { score: score - text.length / 10, at };
}

export function fuzzyFilter<T>(
  query: string,
  items: readonly T[],
  text: (item: T) => string,
  limit: number,
): FuzzyHit<T>[] {
  const hits: FuzzyHit<T>[] = [];
  for (const item of items) {
    const m = fuzzyMatch(query, text(item));
    if (m) {
      hits.push({ item, ...m });
    }
  }
  if (!query) {
    return hits.slice(0, limit);
  }
  return byScore(hits).slice(0, limit);
}

/** Puts the best hits first. */
export function byScore<T extends { score: number }>(hits: readonly T[]): T[] {
  const sorted = hits.toSorted((a, b) => b.score - a.score);
  // Scattered letters are only noise next to results that contain the query.
  const threshold = sorted[0]?.score > WHOLE_MATCH / 2 ? WHOLE_MATCH / 2 : Number.NEGATIVE_INFINITY;
  return sorted.filter((h) => h.score > threshold);
}
