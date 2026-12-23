import { createMemo, createSignal } from "solid-js";
import type { Column, PRRef, PRSummary } from "~/api";
import {
  boardPulls,
  boot,
  changeSettings,
  currentSettings,
  loadedBoards,
  refreshBoards,
  saveSettings,
  setReviewQueue,
} from "~/state";
import { toast } from "~/ui";
import {
  arrange,
  cardKey,
  daysOfMerged,
  dropOldMerged,
  moveColumn,
  placeCard,
  rankCard,
  releaseCard,
  type ShownColumn,
  settleMerged,
} from "./columns";

const TRACKED = "tracked";
export const TO_REVIEW_COLUMN = "to-review";
export const MERGED_COLUMN = "merged";
const FOUND = "found";

// Pull requests that came from a search. The board shows them until its next refresh includes them.
const [picked, setPicked] = createSignal<ReadonlyMap<string, PRSummary>>(new Map());
const [found, setFound] = createSignal<PRSummary[]>();

const pulls = createMemo(() => {
  const all = new Map(picked());
  for (const p of boardPulls()) {
    all.set(cardKey(p), p);
  }
  return all;
});

export const pullOf = (key: string): PRSummary | undefined => pulls().get(key);

// Solid computes the memos of this module on import, before the settings have loaded.
export const columns = (): Column[] => currentSettings().columns ?? [];

const arranged = createMemo(() => arrange(columns(), loadedBoards()));

/** The columns, after the results of a GitHub search if there are any. */
export const shownColumns = createMemo((): ShownColumn[] => {
  const results = found();
  if (!results) {
    return arranged();
  }
  const cards = results.map(cardKey);
  return [
    {
      id: FOUND,
      title: "Found on GitHub",
      query: "",
      placed: [],
      ranked: [],
      cards,
      total: cards.length,
      problem: "",
    },
    ...arranged(),
  ];
});

/** Every pull request on the board, once. */
export const shownPulls = createMemo((): PRSummary[] =>
  [...new Set(shownColumns().flatMap((c) => c.cards))].flatMap((key) => pullOf(key) ?? []),
);

const ownersOfRepos = createMemo(() => {
  const owners = new Map<string, Set<string>>();
  for (const p of shownPulls()) {
    owners.set(p.repo, (owners.get(p.repo) ?? new Set()).add(p.owner));
  }
  return owners;
});

/** Tells whether the board also shows a repository of the same name that belongs to somebody else. */
export const isAmbiguous = (pull: PRSummary): boolean => (ownersOfRepos().get(pull.repo)?.size ?? 0) > 1;

export const isSearchResult = (columnId: string): boolean => columnId === FOUND;

/** The column in which the board shows a card now. */
export const columnOf = (key: string): ShownColumn | undefined =>
  arranged().find((c) => c.cards.includes(key));

/** The column whose search finds a card, wherever the user placed it. */
export const searchColumnOf = (key: string): string | undefined => {
  for (const board of loadedBoards()) {
    const column = board.columns.find((c) => c.found.some((p) => cardKey(p) === key));
    if (column) {
      return column.id;
    }
  }
  return undefined;
};

export function remember(list: readonly PRSummary[]): void {
  setPicked((all) => new Map([...all, ...list.map((p) => [cardKey(p), p] as const)]));
}

export function showSearchResults(results: PRSummary[] | undefined): void {
  remember(results ?? []);
  setFound(results);
}

export function saveColumns(next: Column[]): void {
  changeSettings({ columns: next });
}

async function changeAndRefresh(next: Column[]): Promise<void> {
  saveColumns(next);
  await saveSettings();
  await refreshBoards();
}

const isMerged = (key: string): boolean => pullOf(key)?.state === "MERGED";

const DAY = 86_400_000;

/** Merged cards leave the board when the search of the Merged column stops finding them. */
function isOldMerge(key: string): boolean {
  const column = [...columns(), ...defaultColumns()].find((c) => c.id === MERGED_COLUMN);
  const days = daysOfMerged(column?.query ?? "");
  const day = pullOf(key)?.mergedAt?.slice(0, 10);
  return days !== undefined && !!day && day < new Date(Date.now() - days * DAY).toISOString().slice(0, 10);
}

/**
 * Moves the cards that were merged since the user placed them, and removes them after a while.
 * Returns nothing when all cards are where they belong.
 */
export function settledColumns(): Column[] | undefined {
  const before = columns();
  let next = dropOldMerged(before, MERGED_COLUMN, isOldMerge);
  if (next.some((c) => c.id === MERGED_COLUMN)) {
    next = settleMerged(next, MERGED_COLUMN, isMerged, (key) => searchColumnOf(key) === MERGED_COLUMN);
  }
  const places = (all: Column[]) => all.map((c) => c.cards.map(cardKey).join()).join("|");
  return places(next) === places(before) ? undefined : next;
}

/** Moves a card to a column. A card that the column finds by itself needs no place there. */
export function moveCard(ref: PRRef, to: string, before?: string): void {
  const key = cardKey(ref);
  const card = { ...ref, afterMerge: isMerged(key) };
  const shown = arranged().find((c) => c.id === to);
  let next = searchColumnOf(key) === to ? releaseCard(columns(), key) : placeCard(columns(), card, to);
  if (shown && before) {
    next = rankCard(next, shown, key, before);
  }
  if (pullOf(key)) {
    saveColumns(next);
  } else {
    void changeAndRefresh(next);
  }
}

/** Puts a card before another one in its column, or at the end. */
export function reorderCard(key: string, before?: string): void {
  const shown = columnOf(key);
  if (shown) {
    saveColumns(rankCard(columns(), shown, key, before));
  }
}

export function resetOrder(columnId: string): void {
  const before = columns();
  saveColumns(before.map((c) => (c.id === columnId ? { ...c, order: undefined } : c)));
  toast("The order is back to the latest activity first.", {
    action: { label: "Undo", run: () => saveColumns(before) },
  });
}

export function release(key: string): void {
  saveColumns(releaseCard(columns(), key));
}

export const isDone = (key: string): boolean => {
  const pull = pullOf(key);
  return pull !== undefined && pull.state !== "OPEN";
};

export function releaseDone(columnId: string): void {
  const before = columns();
  const done = (ref: PRRef) => isDone(cardKey(ref));
  saveColumns(before.map((c) => (c.id === columnId ? { ...c, cards: c.cards.filter((r) => !done(r)) } : c)));
  toast("Merged and closed pull requests removed.", {
    action: { label: "Undo", run: () => saveColumns(before) },
  });
}

export function reorderColumn(id: string, to: number): void {
  saveColumns(moveColumn(columns(), id, to));
}

/** Saves the widths of all columns, in their order. */
export function setColumnWidths(widths: readonly number[]): void {
  saveColumns(columns().map((c, i) => ({ ...c, width: widths[i] })));
}

export const hasColumnWidths = (): boolean => columns().some((c) => c.width);

export function resetColumnWidths(): void {
  saveColumns(columns().map((c) => ({ ...c, width: undefined })));
}

export function deleteColumn(id: string): void {
  const index = columns().findIndex((c) => c.id === id);
  const column = columns()[index];
  saveColumns(columns().toSpliced(index, 1));
  toast(`"${column.title}" deleted.`, {
    action: {
      label: "Undo",
      run: () => void changeAndRefresh(columns().toSpliced(index, 0, column)),
    },
  });
}

/** Adds a column, or changes the one with the same ID. */
export function saveColumn(column: Column): void {
  const exists = columns().some((c) => c.id === column.id);
  void changeAndRefresh(
    exists ? columns().map((c) => (c.id === column.id ? column : c)) : [...columns(), column],
  );
}

export const defaultColumns = (): Column[] => boot()?.defaultColumns ?? [];

export const missingColumns = (): Column[] =>
  defaultColumns().filter((d) => !columns().some((c) => c.id === d.id));

export function restoreColumns(): void {
  void changeAndRefresh([...columns(), ...missingColumns()]);
}

/** The column for pull requests the user picks. It comes back if the user deleted it. */
export function trackedColumn(): string {
  const tracked = missingColumns().find((c) => c.id === TRACKED);
  if (tracked) {
    saveColumns([...columns(), tracked]);
  }
  return TRACKED;
}

export function useAsQueue(keys: readonly string[]): void {
  setReviewQueue(keys.flatMap((key) => (isDone(key) ? [] : (pullOf(key) ?? []))));
}
