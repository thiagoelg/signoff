import { expect, test } from "vitest";
import type { PullRequest } from "~/api";
import { mergeConditions, mergeState } from "./merge-conditions";

const check = (name: string, state: string) => ({ name, state, url: "", description: "" });
const reviewer = (login: string, state: string, more = {}) => ({
  login,
  state,
  avatar: "",
  sha: "",
  ...more,
});
const rules = {
  approvals: 1,
  approved: 1,
  codeOwners: false,
  lastPushApproval: false,
  conversations: false,
  upToDate: false,
  checks: [] as string[],
  others: [] as string[],
  canBypass: false,
};
const pull = (more: object) =>
  ({
    state: "OPEN",
    viewer: "ravi",
    mergeState: "BLOCKED",
    mergeable: "MERGEABLE",
    baseRef: "main",
    headSha: "b",
    reviewDecision: "",
    draft: false,
    reviewers: [],
    checks: [],
    rules,
    ...more,
  }) as unknown as PullRequest;
const lines = (pr: PullRequest, threads = 0) =>
  mergeConditions(pr, threads).map((c) => `${c.status} ${c.title}: ${c.detail}`);

test("names the required checks that failed, and ignores the others", () => {
  const pr = pull({
    rules: { ...rules, checks: ["ci/build", "ci/test", "ci/scan"] },
    checks: [check("ci/build", "FAILURE"), check("ci/test", "SUCCESS"), check("ci/spelling", "FAILURE")],
  });
  expect(lines(pr)).toEqual(["bad Required check failed: build", "wait Required check not started: scan"]);
});

test("says whose approval is missing", () => {
  const pr = pull({
    rules: { ...rules, approvals: 2, codeOwners: true, lastPushApproval: true, conversations: true },
    reviewers: [
      reviewer("ana", "REQUESTED", { codeOwner: true }),
      reviewer("ravi", "REQUESTED"),
      reviewer("mona", "APPROVED", { sha: "a" }),
      reviewer("omar", "CHANGES_REQUESTED"),
    ],
  });
  expect(lines(pr, 3)).toEqual([
    "asks Changes requested: by omar",
    "wait One more approval: waiting for ana, you",
    "wait Code owners: waiting for ana",
    "wait Approval of the latest commit: the last push came after the approvals",
    "wait 3 open threads: to resolve",
  ]);
});

test("admits what GitHub does not tell", () => {
  expect(lines(pull({ rules: { ...rules, others: ["Signed commits"] } }))).toEqual([
    "none Signed commits: required, but GitHub does not say if it is met",
  ]);
  expect(lines(pull({}))).toEqual(["bad Another rule: GitHub blocks the merge without saying why"]);
  expect(lines(pull({ rules: null }))).toEqual([
    "bad Another rule: GitHub does not share the rules of this branch",
  ]);
});

test("asks for nothing when the merge is possible", () => {
  const pr = pull({ rules: { ...rules, others: ["Signed commits"] }, mergeState: "CLEAN" });
  expect(lines(pr)).toEqual([]);
  expect(mergeState(pr)).toBe("ready");
});

test("tells apart why a merge is not possible", () => {
  expect(mergeState(pull({}))).toBe("blocked");
  expect(mergeState(pull({ mergeState: "DRAFT", draft: true }))).toBe("draft");
  expect(mergeState(pull({ mergeable: "CONFLICTING", mergeState: "DIRTY" }))).toBe("blocked");
  expect(mergeState(pull({ mergeState: "UNKNOWN" }))).toBe("checking");
  expect(mergeState(pull({ state: "MERGED" }))).toBe("merged");
  expect(mergeState(pull({ state: "CLOSED" }))).toBe("closed");
});
