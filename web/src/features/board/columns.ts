import { type Board, type Card, type Column, type PRRef, type PRSummary, prKey } from "~/api";

/** GitHub ignores the case of owners and repositories, and a pasted link can have any. */
export const cardKey = (ref: PRRef): string => prKey(ref).toLowerCase();

export interface ShownColumn {
  id: string;
  title: string;
  query: string;
  /** The keys of the cards the user placed here. */
  placed: string[];
  /** The keys of the cards the user put in order. They come first in `cards`. */
  ranked: string[];
  width?: number;
  cards: string[];
  total: number;
  problem: string;
}

const newestFirst = (a: PRSummary, b: PRSummary) => b.updatedAt.localeCompare(a.updatedAt);

/** Decides which cards each column shows. A card the user placed appears only there. */
export function arrange(columns: readonly Column[], boards: readonly Board[]): ShownColumn[] {
  const placed = new Set(columns.flatMap((c) => c.cards.map(cardKey)));
  return columns.map(({ id, title, query, cards, order, width }) => {
    const results = boards.flatMap((b) => b.columns.filter((c) => c.id === id));
    const found = results
      .flatMap((r) => r.found)
      .sort(newestFirst)
      .map(cardKey);
    const free = found.filter((key) => !placed.has(key));
    const own = cards.map(cardKey);
    const all = [...own, ...free];
    const ranked = (order ?? []).filter((key) => all.includes(key));
    const foundTotal = results.reduce((sum, r) => sum + r.foundTotal, 0);
    return {
      id,
      title,
      query,
      placed: own,
      ranked,
      width,
      cards: [...ranked, ...all.filter((key) => !ranked.includes(key))],
      total: own.length + foundTotal - (found.length - free.length),
      problem: results.find((r) => r.problem)?.problem ?? "",
    };
  });
}

/** Takes a card out of the column it was placed in, so that only the searches decide where it goes. */
export function releaseCard(columns: readonly Column[], key: string): Column[] {
  return columns.map((c) => ({
    ...c,
    cards: c.cards.filter((ref) => cardKey(ref) !== key),
    order: c.order?.filter((k) => k !== key),
  }));
}

export const nextOf = (cards: readonly string[], key: string): string | undefined =>
  cards[cards.indexOf(key) + 1];

/**
 * Puts a card before another one in the column `shown`, or at its end. The cards above it
 * keep their place from then on, because new activity would otherwise change what is above it.
 */
export function rankCard(
  columns: readonly Column[],
  shown: ShownColumn,
  key: string,
  before?: string,
): Column[] {
  const others = shown.cards.filter((k) => k !== key);
  const at = before === undefined ? others.length : others.indexOf(before);
  const cards = others.toSpliced(at, 0, key);
  if (at < 0 || cards.every((k, i) => k === shown.cards[i])) {
    return [...columns];
  }
  const rankedOthers = shown.ranked.filter((k) => k !== key).length;
  const order = cards.slice(0, Math.max(at, rankedOthers) + 1);
  return columns.map((c) => (c.id === shown.id ? { ...c, order } : c));
}

/** Places a card before another placed card, or after all of them. */
export function placeCard(columns: readonly Column[], card: Card, to: string, before?: string): Column[] {
  const { host, owner, repo, number, afterMerge } = card;
  return releaseCard(columns, cardKey(card)).map((c) => {
    if (c.id !== to) {
      return c;
    }
    const at = c.cards.findIndex((r) => cardKey(r) === before);
    const placed = { host, owner, repo, number, afterMerge };
    return { ...c, cards: c.cards.toSpliced(at < 0 ? c.cards.length : at, 0, placed) };
  });
}

/**
 * Moves the cards that were merged after the user placed them to the column `to`,
 * the latest first. A card that the search of that column finds needs no place there.
 */
export function settleMerged(
  columns: readonly Column[],
  to: string,
  isMerged: (key: string) => boolean,
  isFound: (key: string) => boolean,
): Column[] {
  const merged = columns
    .filter((c) => c.id !== to)
    .flatMap((c) => c.cards.filter((card) => !card.afterMerge && isMerged(cardKey(card))));
  return merged.reduce<Column[]>(
    (all, card) => {
      const key = cardKey(card);
      const first = all.find((c) => c.id === to)?.cards[0];
      return isFound(key) ? releaseCard(all, key) : placeCard(all, card, to, first && cardKey(first));
    },
    [...columns],
  );
}

/** The number of days that a search such as "merged:>=@today-15d" looks back. */
export function daysOfMerged(query: string): number | undefined {
  const days = /\bmerged:>=@today-(\d+)d\b/.exec(query)?.[1];
  return days === undefined ? undefined : Number(days);
}

export const withDaysOfMerged = (query: string, days: number): string =>
  query.replace(/\bmerged:>=@today-\d+d\b/, `merged:>=@today-${days}d`);

/** Removes old merged cards, except those the user moved out of the column `merged` after the merge. */
export function dropOldMerged(
  columns: readonly Column[],
  merged: string,
  isOld: (key: string) => boolean,
): Column[] {
  return columns.map((c) => ({
    ...c,
    cards: c.cards.filter((card) => !isOld(cardKey(card)) || (card.afterMerge && c.id !== merged)),
  }));
}

/** The position of a column after it moved from `from` to a gap, counted before the move. */
export const indexInGap = (from: number, gap: number): number => (gap > from ? gap - 1 : gap);

export function moveColumn(columns: readonly Column[], id: string, to: number): Column[] {
  const from = columns.findIndex((c) => c.id === id);
  return columns.toSpliced(from, 1).toSpliced(to, 0, columns[from]);
}

export const NARROWEST_COLUMN = 206;

/**
 * Moves the border on the right of the column at `index`. The next column gives and takes the
 * space, until it is as narrow as possible. After that the board grows and scrolls.
 * `overflow` is how much wider than the window the board already is.
 */
export function moveBorder(
  widths: readonly number[],
  index: number,
  distance: number,
  overflow: number,
): number[] {
  const [left, right] = [widths[index], widths[index + 1]];
  const moved = Math.max(distance, NARROWEST_COLUMN - left);
  const taken = overflow > 0 ? Math.min(0, moved + overflow) : moved;
  const next = [...widths];
  next[index] = left + moved;
  next[index + 1] = Math.max(Math.min(right, NARROWEST_COLUMN), right - taken);
  return next;
}

/**
 * Turns widths on the screen into widths to save. Columns that fit are scaled down in proportion,
 * so that they also fit into a smaller window.
 */
export function compactWidths(widths: readonly number[], room: number): number[] {
  const total = widths.reduce((sum, w) => sum + w, 0);
  const scale = total > room + 1 ? 1 : Math.min(1, NARROWEST_COLUMN / Math.min(...widths));
  return widths.map((w) => Math.round(w * scale * 10) / 10);
}
