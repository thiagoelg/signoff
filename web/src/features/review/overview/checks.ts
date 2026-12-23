import type { Check } from "~/api";
import type { Status } from "~/ui";

const PASSED = new Set(["SUCCESS", "NEUTRAL"]);
const RUNNING = new Set(["PENDING", "EXPECTED"]);

export function statusOfCheck(check: Check): Status {
  if (PASSED.has(check.state)) {
    return "ok";
  }
  if (check.state === "SKIPPED") {
    return "none";
  }
  return RUNNING.has(check.state) ? "wait" : "bad";
}

export interface CheckGroups {
  failed: Check[];
  running: Check[];
  passed: Check[];
  skipped: Check[];
}

export function groupChecks(checks: readonly Check[]): CheckGroups {
  const withStatus = (status: Status) => checks.filter((c) => statusOfCheck(c) === status);
  return {
    failed: withStatus("bad"),
    running: withStatus("wait"),
    passed: withStatus("ok"),
    skipped: withStatus("none"),
  };
}

/** Says how the checks are going in a few words, such as "1 of 6 checks failed". */
export function describeChecks(g: CheckGroups): string {
  const total = g.failed.length + g.running.length + g.passed.length + g.skipped.length;
  const checks = total === 1 ? "check" : "checks";
  if (total === 0) {
    return "No checks";
  }
  if (g.failed.length > 0) {
    return `${g.failed.length} of ${total} ${checks} failed`;
  }
  if (g.running.length > 0) {
    return `${g.running.length} of ${total} ${checks} running`;
  }
  return g.passed.length === total
    ? `${total} ${checks} passed`
    : `${g.passed.length} of ${total} ${checks} passed`;
}
