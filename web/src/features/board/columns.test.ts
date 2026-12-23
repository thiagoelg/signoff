import { describe, expect, it } from "vitest";
import type { Board, Column, PRSummary } from "~/api";
import {
  arrange,
  cardKey,
  compactWidths,
  daysOfMerged,
  dropOldMerged,
  indexInGap,
  moveBorder,
  moveColumn,
  nextOf,
  placeCard,
  rankCard,
  releaseCard,
  settleMerged,
  withDaysOfMerged,
} from "./columns";

const ref = (number: number, host = "github.com") => ({ host, owner: "Kite", repo: "kite", number });
const card = (number: number, afterMerge = false) => ({ ...ref(number), afterMerge });
const pull = (number: number, updatedAt: string, host?: string) =>
  ({ ...ref(number, host), updatedAt }) as PRSummary;
const key = (number: number, host?: string) => cardKey(ref(number, host));
const column = (id: string, query: string, ...cards: number[]): Column => ({
  id,
  title: id,
  query,
  cards: cards.map((n) => card(n)),
});
const board = (host: string, id: string, foundTotal: number, ...found: PRSummary[]): Board => ({
  host,
  columns: [{ id, title: id, placed: [], found, foundTotal, problem: "" }],
});

describe("arrange", () => {
  it("joins the hosts with the latest activity first", () => {
    const [shown] = arrange(
      [column("a", "is:open")],
      [
        board("github.com", "a", 1, pull(1, "2026-01-01")),
        board("ghe.example", "a", 1, pull(2, "2026-02-01", "ghe.example")),
      ],
    );
    expect(shown.cards).toEqual([key(2, "ghe.example"), key(1)]);
  });

  it("shows a placed card only where the user placed it", () => {
    const columns = [column("a", "is:open"), column("b", "", 1)];
    const boards = [board("github.com", "a", 80, pull(1, "2026-01-01"), pull(2, "2026-01-02"))];
    const [a, b] = arrange(columns, boards);
    expect(a.cards).toEqual([key(2)]);
    expect(a.total).toBe(79);
    expect(b.cards).toEqual([key(1)]);
    expect(b.total).toBe(1);
  });

  it("puts placed cards before what the search finds", () => {
    const [a] = arrange([column("a", "is:open", 5)], [board("github.com", "a", 1, pull(1, "2026-01-01"))]);
    expect(a.cards).toEqual([key(5), key(1)]);
    expect(a.placed).toEqual([key(5)]);
  });
});

describe("the order of a column", () => {
  const boards = [board("github.com", "a", 4, ...[1, 2, 3, 4].map((n) => pull(n, `2026-01-0${9 - n}`)))];
  const numbers = (keys: string[]) => keys.map((k) => Number(k.split("/").at(-1)));
  const shownAfter = (columns: Column[]) => numbers(arrange(columns, boards)[0].cards);
  const rank = (columns: Column[], n: number, before?: number) =>
    rankCard(columns, arrange(columns, boards)[0], key(n), before ? key(before) : undefined);
  const start = [column("a", "is:open")];

  it("moves a card up, down and to the end", () => {
    expect(shownAfter(start)).toEqual([1, 2, 3, 4]);
    expect(shownAfter(rank(start, 3, 1))).toEqual([3, 1, 2, 4]);
    expect(shownAfter(rank(start, 1, 4))).toEqual([2, 3, 1, 4]);
    expect(shownAfter(rank(start, 1))).toEqual([2, 3, 4, 1]);
  });

  it("orders a card that the search finds without placing it", () => {
    expect(rank(start, 3, 1)[0].cards).toEqual([]);
  });

  it("keeps the order that the user made before", () => {
    const first = rank(start, 4, 1);
    expect(shownAfter(rank(first, 3, 4))).toEqual([3, 4, 1, 2]);
    expect(shownAfter(rank(first, 4, 3))).toEqual([1, 2, 4, 3]);
  });

  it("shows new cards after the ones that the user ordered", () => {
    const columns = rank(start, 3, 1);
    const later = [board("github.com", "a", 5, pull(5, "2026-02-01"), ...boards[0].columns[0].found)];
    expect(numbers(arrange(columns, later)[0].cards)).toEqual([3, 5, 1, 2, 4]);
  });

  it("changes nothing when a card stays where it is", () => {
    expect(rank(start, 2, 3)).toEqual(start);
    expect(rank(start, 2, 2)).toEqual(start);
    expect(rank(start, 4)).toEqual(start);
  });

  it("orders cards that the user placed among those that the search finds", () => {
    const columns = [column("a", "is:open", 9)];
    expect(shownAfter(rank(columns, 9, 3))).toEqual([1, 2, 9, 3, 4]);
  });

  it("forgets the place of a card that moves to another column", () => {
    const columns = [...rank(start, 3, 1), column("b", "")];
    expect(placeCard(columns, card(3), "b")[0].order).toEqual([]);
  });

  it("finds the card after another one", () => {
    expect(nextOf(["x", "y"], "x")).toBe("y");
    expect(nextOf(["x", "y"], "y")).toBeUndefined();
  });
});

describe("moving", () => {
  const cards = (columns: Column[]) => columns.map((c) => c.cards.map((r) => r.number));

  it("places a card in one column at a time", () => {
    const columns = [column("a", "", 1, 2), column("b", "", 3)];
    expect(cards(placeCard(columns, card(1), "b"))).toEqual([[2], [3, 1]]);
    expect(cards(placeCard(columns, card(1), "b", key(3)))).toEqual([[2], [1, 3]]);
    expect(cards(placeCard(columns, card(2), "a", key(1)))).toEqual([[2, 1], [3]]);
  });

  it("releases a card, whatever the case of its repository", () => {
    expect(cards(releaseCard([column("a", "", 1, 2)], "github.com/kite/kite/1"))).toEqual([[2]]);
  });

  it("moves cards to the merged column once they are merged", () => {
    const columns = [column("tracked", "", 1, 2, 3), column("merged", "is:merged", 9)];
    const settled = settleMerged(
      columns,
      "merged",
      (k) => k !== key(1),
      (k) => k === key(3),
    );
    expect(cards(settled)).toEqual([[1], [2, 9]]);
  });

  it("leaves a card that the user placed after its merge", () => {
    const columns = [{ ...column("tracked", ""), cards: [card(1, true)] }, column("merged", "")];
    expect(
      cards(
        settleMerged(
          columns,
          "merged",
          () => true,
          () => false,
        ),
      ),
    ).toEqual([[1], []]);
  });

  it("moves a column to a position", () => {
    const columns = [column("a", ""), column("b", ""), column("c", "")];
    expect(moveColumn(columns, "a", 2).map((c) => c.id)).toEqual(["b", "c", "a"]);
    expect(moveColumn(columns, "c", 0).map((c) => c.id)).toEqual(["c", "a", "b"]);
  });

  it("moves a column into the gap between two others", () => {
    const columns = [column("a", ""), column("b", ""), column("c", "")];
    const drop = (from: number, gap: number) =>
      moveColumn(columns, columns[from].id, indexInGap(from, gap))
        .map((c) => c.id)
        .join("");
    expect([0, 1, 2, 3].map((gap) => drop(0, gap))).toEqual(["abc", "abc", "bac", "bca"]);
    expect([0, 1, 2, 3].map((gap) => drop(2, gap))).toEqual(["cab", "acb", "abc", "abc"]);
  });
});

describe("dropOldMerged", () => {
  it("keeps an old card only where the user moved it after the merge", () => {
    const columns = [
      { ...column("tracked", ""), cards: [card(1), card(2, true), card(3)] },
      { ...column("merged", ""), cards: [card(4, true), card(5)] },
    ];
    const old = new Set([1, 2, 4].map((n) => key(n)));
    const left = dropOldMerged(columns, "merged", (k) => old.has(k));
    expect(left.map((c) => c.cards.map((x) => x.number))).toEqual([[2, 3], [5]]);
  });

  it("reads the number of days from the search", () => {
    expect(daysOfMerged("is:merged merged:>=@today-15d involves:@me")).toBe(15);
    expect(daysOfMerged("is:merged involves:@me")).toBeUndefined();
  });

  it("changes only the number of days in the search", () => {
    const query = "is:merged merged:>=@today-7d updated:>=@today-30d involves:@me";
    expect(withDaysOfMerged(query, 21)).toBe(
      "is:merged merged:>=@today-21d updated:>=@today-30d involves:@me",
    );
    expect(withDaysOfMerged("is:open", 21)).toBe("is:open");
  });
});

describe("the width of a column", () => {
  it("shares the space with the next column", () => {
    expect(moveBorder([300, 300, 300], 0, 50, 0)).toEqual([350, 250, 300]);
    expect(moveBorder([300, 300, 300], 0, -50, 0)).toEqual([250, 350, 300]);
  });

  it("grows past the window when the next column cannot get narrower", () => {
    expect(moveBorder([300, 300, 300], 0, 200, 0)).toEqual([500, 206, 300]);
    expect(moveBorder([300, 300, 300], 0, -200, 0)).toEqual([206, 394, 300]);
  });

  it("changes only one column while the board scrolls", () => {
    expect(moveBorder([400, 300], 0, 50, 100)).toEqual([450, 300]);
    expect(moveBorder([400, 300], 0, -80, 100)).toEqual([320, 300]);
    expect(moveBorder([400, 300], 0, -150, 100)).toEqual([250, 350]);
  });

  it("saves widths that also fit into a smaller window", () => {
    expect(compactWidths([412, 824], 1236)).toEqual([206, 412]);
    expect(compactWidths([500, 206, 300], 900)).toEqual([500, 206, 300]);
  });
});
