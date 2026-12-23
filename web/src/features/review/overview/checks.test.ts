import { expect, test } from "vitest";
import { describeChecks, groupChecks } from "./checks";

const describe = (...states: string[]) =>
  describeChecks(groupChecks(states.map((state) => ({ name: state, state, url: "", description: "" }))));

test("checks that are neither done nor passed count as failed", () => {
  expect(describe("SUCCESS", "SKIPPED", "PENDING", "CANCELLED")).toBe("1 of 4 checks failed");
});

test("names what is still running, and then what was skipped", () => {
  expect(describe("SUCCESS", "PENDING")).toBe("1 of 2 checks running");
  expect(describe("SUCCESS", "SKIPPED")).toBe("1 of 2 checks passed");
  expect(describe("SUCCESS")).toBe("1 check passed");
  expect(describe()).toBe("No checks");
});
