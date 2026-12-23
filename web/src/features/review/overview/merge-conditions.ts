import type { Check, PullRequest } from "~/api";
import type { Status } from "~/ui";
import { statusOfCheck } from "./checks";

/** Something that has to happen before the merge. */
export interface Condition {
  /** "none" marks a rule for which GitHub does not say whether it is met. */
  status: Extract<Status, "bad" | "asks" | "wait" | "none">;
  title: string;
  detail: string;
}

export type MergeState = "merged" | "closed" | "draft" | "blocked" | "checking" | "ready";

const ORDER: Condition["status"][] = ["asks", "bad", "wait", "none"];

/** "jenkins/pr-build/unit-tests" is "unit-tests". */
const shortName = (check: string): string => check.slice(check.lastIndexOf("/") + 1).trim();

const list = (names: string[]): string => names.map(shortName).join(", ");

const count = (n: number, one: string, many: string): string => (n === 1 ? one : `${n} ${many}`);

export function mergeState(pr: PullRequest): MergeState {
  if (pr.state !== "OPEN") {
    return pr.state === "MERGED" ? "merged" : "closed";
  }
  if (pr.mergeable === "CONFLICTING") {
    return "blocked";
  }
  if (pr.draft) {
    return "draft";
  }
  if (pr.mergeState === "BLOCKED" || pr.mergeState === "BEHIND") {
    return "blocked";
  }
  return pr.mergeState === "UNKNOWN" ? "checking" : "ready";
}

function approvals(pr: PullRequest): Condition[] {
  const rules = pr.rules;
  const out: Condition[] = [];
  const awaited = pr.reviewers.filter((r) => r.state === "REQUESTED");
  const rejecting = pr.reviewers.filter((r) => r.state === "CHANGES_REQUESTED").map((r) => r.login);
  const waitingFor = (who: typeof awaited) =>
    who.length > 0
      ? `waiting for ${who.map((r) => (r.login === pr.viewer ? "you" : r.login)).join(", ")}`
      : "nobody was asked";
  if (rejecting.length > 0) {
    out.push({ status: "asks", title: "Changes requested", detail: `by ${rejecting.join(", ")}` });
  }
  const missing = rules ? rules.approvals - rules.approved : 0;
  if (missing > 0) {
    out.push({
      status: "wait",
      title: count(missing, "One more approval", "more approvals"),
      detail: waitingFor(awaited),
    });
  }
  if (rules?.codeOwners && pr.reviewDecision !== "APPROVED") {
    out.push({
      status: "wait",
      title: "Code owners",
      detail: waitingFor(awaited.filter((r) => r.codeOwner)),
    });
  }
  if (rules?.lastPushApproval && !pr.reviewers.some((r) => r.state === "APPROVED" && r.sha === pr.headSha)) {
    out.push({
      status: "wait",
      title: "Approval of the latest commit",
      detail: "the last push came after the approvals",
    });
  }
  return out;
}

function checks(pr: PullRequest): Condition[] {
  const byName = new Map<string, Check>(pr.checks.map((c) => [c.name, c]));
  const required = pr.rules?.checks ?? [];
  const withStatus = (status: Status) =>
    required.filter((name) => {
      const check = byName.get(name);
      return check !== undefined && statusOfCheck(check) === status;
    });
  const failed = withStatus("bad");
  const running = withStatus("wait");
  const missing = required.filter((name) => !byName.has(name));
  const out: Condition[] = [];
  if (failed.length > 0) {
    out.push({
      status: "bad",
      title: count(failed.length, "Required check failed", "required checks failed"),
      detail: list(failed),
    });
  }
  if (running.length > 0) {
    out.push({
      status: "wait",
      title: count(running.length, "Required check running", "required checks running"),
      detail: list(running),
    });
  }
  if (missing.length > 0) {
    out.push({
      status: "wait",
      title: count(missing.length, "Required check not started", "required checks not started"),
      detail: list(missing),
    });
  }
  return out;
}

function branch(pr: PullRequest): Condition[] {
  const out: Condition[] = [];
  if (pr.mergeable === "CONFLICTING") {
    out.push({ status: "bad", title: "Conflicts", detail: `with ${pr.baseRef}` });
  }
  if (pr.mergeState === "BEHIND") {
    out.push({ status: "bad", title: "Out of date", detail: `update the branch from ${pr.baseRef} first` });
  }
  return out;
}

/** Everything that GitHub still requires before a merge, with the most pressing first. */
export function mergeConditions(pr: PullRequest, openThreads: number): Condition[] {
  const out = [...approvals(pr), ...checks(pr), ...branch(pr)];
  const { rules } = pr;
  if (pr.draft) {
    out.push({ status: "wait", title: "Draft", detail: "has to be marked as ready for review" });
  }
  if (rules?.conversations && openThreads > 0) {
    out.push({
      status: "wait",
      title: count(openThreads, "One open thread", "open threads"),
      detail: "to resolve",
    });
  }
  if (pr.mergeState !== "CLEAN") {
    const unclear = [...(rules?.others ?? [])];
    if (rules?.upToDate && pr.mergeState === "BLOCKED") {
      unclear.push(`Up to date with ${pr.baseRef}`);
    }
    for (const title of unclear) {
      out.push({ status: "none", title, detail: "required, but GitHub does not say if it is met" });
    }
  }
  if (pr.mergeState === "BLOCKED" && out.length === 0) {
    out.push({
      status: "bad",
      title: "Another rule",
      detail: rules
        ? "GitHub blocks the merge without saying why"
        : "GitHub does not share the rules of this branch",
    });
  }
  return out.sort((a, b) => ORDER.indexOf(a.status) - ORDER.indexOf(b.status));
}
