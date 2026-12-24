import { expect, test } from "vitest";
import type { Comment, Commit, Conversation, Review, Thread } from "~/api";
import { hasSummary, timelineOf } from "./timeline";

const at = (hour: number) => new Date(Date.UTC(2026, 0, 1, hour)).toISOString();
const commit = (sha: string, hour: number) => ({ sha, date: at(hour) }) as Commit;
const comment = (id: string, hour: number, body = "text") =>
  ({ id, createdAt: at(hour), body, author: { login: "ana", avatar: "" } }) as Comment;
const review = (id: string, hour: number, state: string, body = "") =>
  ({ ...comment(id, hour, body), state }) as Review;
const thread = (id: string, hour: number, reviewId: string) =>
  ({ id, reviewId, comments: [comment(`${id}-1`, hour)] }) as Thread;
const talk = (more: Partial<Conversation>): Conversation => ({
  threads: [],
  comments: [],
  reviews: [],
  ...more,
});
const ids = (commits: Commit[], conversation?: Conversation) =>
  timelineOf(commits, conversation).map((e) => e.id);

test("puts commits, reviews and comments in the order they happened", () => {
  const conversation = talk({
    comments: [comment("c", 4)],
    reviews: [review("r", 2, "APPROVED")],
  });
  expect(ids([commit("a", 1), commit("b", 3)], conversation)).toEqual(["a", "r", "b", "c"]);
});

test("keeps a thread inside of the review that started it", () => {
  const conversation = talk({
    threads: [thread("t1", 2, "r"), thread("t2", 5, ""), thread("t3", 2, "r")],
    reviews: [review("r", 2, "COMMENTED")],
  });
  const events = timelineOf([], conversation);
  expect(events.map((e) => e.id)).toEqual(["r", "thread:t2"]);
  expect(events[0].kind === "review" && events[0].threads.map((t) => t.id)).toEqual(["t1", "t3"]);
});

test("leaves out reviews that only hold a reply, and pending ones without threads", () => {
  const conversation = talk({
    reviews: [review("reply", 1, "COMMENTED"), review("pending", 2, "PENDING", "draft")],
  });
  expect(ids([], conversation)).toEqual([]);
});

test("finds the reviews that say more than their threads", () => {
  const says = (state: string, body = "") => hasSummary(review("r", 1, state, body));
  expect(says("APPROVED")).toBe(true);
  expect(says("COMMENTED", "text")).toBe(true);
  expect(says("COMMENTED")).toBe(false);
  expect(says("PENDING")).toBe(false);
});

test("folds a long run of commits and shows the last ones", () => {
  const commits = Array.from({ length: 8 }, (_, i) => commit(`c${i}`, i));
  const events = timelineOf(commits);
  expect(events.map((e) => e.id)).toEqual(["run:c0", "c6", "c7"]);
  expect(events[0].kind === "commits" && events[0].commits).toHaveLength(6);
  expect(ids(commits.slice(0, 5))).toHaveLength(5);
});
