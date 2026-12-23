import { describe, expect, test } from "vitest";
import type { Diff, Draft } from "~/api";
import { CommentableLines } from "~/diff";
import { draftToSend, placeDraft, splitFences, suggestion } from "./drafts";

test("suggestion uses a longer fence than the code", () => {
  expect(suggestion("a\n```\nb").text).toBe("````suggestion\na\n```\nb\n````\n");
});

test("splitFences keeps the indentation of code", () => {
  expect(splitFences("Try this:\n\n```suggestion\n\ta := 1\n```\nThanks")).toEqual([
    { text: "Try this:" },
    { text: "\ta := 1", language: "suggestion" },
    { text: "Thanks" },
  ]);
  expect(splitFences("```suggestion\n\n```")).toEqual([{ text: "", language: "suggestion" }]);
});

describe("placeDraft", () => {
  const lines = new CommentableLines({
    files: [
      {
        path: "a.go",
        hunks: [
          { oldStart: 1, oldLines: 2, newStart: 1, newLines: 4, lines: [" one", "+new", "+two", " three"] },
        ],
      },
    ],
  } as unknown as Diff);
  const draft: Draft = {
    id: "1",
    path: "a.go",
    line: 2,
    startLine: 1,
    side: "RIGHT",
    startSide: "RIGHT",
    fileLevel: false,
    body: "Why?",
    anchor: "two",
    agent: "",
  };
  test("follows the code to its new line", () => {
    expect(placeDraft(draft, lines)).toMatchObject({ line: 3, startLine: 2, lost: false });
  });
  test("stays when nothing moved", () => {
    expect(placeDraft({ ...draft, anchor: "new" }, lines)).toMatchObject({
      line: 2,
      startLine: 1,
      lost: false,
    });
  });
  test("quotes code that is gone in a comment on the file", () => {
    const placed = placeDraft({ ...draft, anchor: "deleted()" }, lines);
    expect(placed.lost).toBe(true);
    expect(draftToSend(placed)).toMatchObject({ fileLevel: true, body: "> `deleted()`\n\nWhy?" });
  });
});
