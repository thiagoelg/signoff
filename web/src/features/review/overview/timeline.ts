import type { Actor, Comment, Commit, Conversation, Review, Thread } from "~/api";

interface Base {
  id: string;
  at: string;
}

export interface CommitEvent extends Base {
  kind: "commit";
  commit: Commit;
}
/** Several commits in a row. */
export interface CommitsEvent extends Base {
  kind: "commits";
  commits: Commit[];
}
export interface CommentEvent extends Base {
  kind: "comment";
  comment: Comment;
}
/** A review with the threads it started. */
export interface ReviewEvent extends Base {
  kind: "review";
  review: Review;
  threads: Thread[];
}
/** A thread for which GitHub names no review. */
export interface ThreadEvent extends Base {
  kind: "thread";
  author: Actor;
  threads: Thread[];
}

export type TimelineEvent = CommitEvent | CommitsEvent | CommentEvent | ReviewEvent | ThreadEvent;

/** A run of more commits than this is folded, except for its last ones. */
const LONGEST_RUN = 5;
const KEPT = 2;

const NO_CONVERSATION: Conversation = { threads: [], comments: [], reviews: [] };

/** Whether a review has a text or a verdict, and not only threads. */
export const hasSummary = (r: Pick<Review, "state" | "body">): boolean =>
  r.body.trim() !== "" || (r.state !== "COMMENTED" && r.state !== "PENDING");

/** A reply to a thread also creates a review on GitHub, which has nothing of its own to show. */
const saysSomething = (r: Review, threads: Thread[]): boolean =>
  threads.length > 0 || (r.state !== "PENDING" && hasSummary(r));

function foldRuns(events: TimelineEvent[]): TimelineEvent[] {
  const out: TimelineEvent[] = [];
  let run: CommitEvent[] = [];
  const flush = () => {
    if (run.length > LONGEST_RUN) {
      const early = run.slice(0, -KEPT);
      out.push({
        kind: "commits",
        id: `run:${early[0].id}`,
        at: early[0].at,
        commits: early.map((e) => e.commit),
      });
      run = run.slice(-KEPT);
    }
    out.push(...run);
    run = [];
  };
  for (const e of events) {
    if (e.kind === "commit") {
      run.push(e);
    } else {
      flush();
      out.push(e);
    }
  }
  flush();
  return out;
}

/** Everything that happened to a pull request, with the oldest first. */
export function timelineOf(commits: readonly Commit[], conversation = NO_CONVERSATION): TimelineEvent[] {
  const byReview = Map.groupBy(conversation.threads, (t) => t.reviewId);
  const events: TimelineEvent[] = commits.map((commit) => ({
    kind: "commit",
    id: commit.sha,
    at: commit.date,
    commit,
  }));
  for (const comment of conversation.comments) {
    events.push({ kind: "comment", id: comment.id, at: comment.createdAt, comment });
  }
  const shown = new Set<string>();
  for (const review of conversation.reviews) {
    const threads = byReview.get(review.id) ?? [];
    if (saysSomething(review, threads)) {
      shown.add(review.id);
      events.push({ kind: "review", id: review.id, at: review.createdAt, review, threads });
    }
  }
  for (const thread of conversation.threads) {
    const [first] = thread.comments;
    if (!shown.has(thread.reviewId) && first) {
      events.push({
        kind: "thread",
        id: `thread:${thread.id}`,
        at: first.createdAt,
        author: first.author,
        threads: [thread],
      });
    }
  }
  return foldRuns(events.sort((a, b) => Date.parse(a.at) - Date.parse(b.at)));
}
