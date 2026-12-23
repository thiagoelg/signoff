import { describe, expect, test } from "vitest";
import { fuzzyFilter } from "./fuzzy";
import { shortAge } from "./time";

describe("fuzzyFilter", () => {
  const paths = ["internal/server/routes.go", "web/src/router.ts", "docs/routes/readme.md", "main.go"];
  const names = (q: string) => fuzzyFilter(q, paths, (p) => p, 10).map((h) => h.item);
  test("prefers matches in the file name", () => {
    expect(names("routes")[0]).toBe("internal/server/routes.go");
  });
  test("matches characters across folders", () => {
    expect(names("isrgo")).toEqual(["internal/server/routes.go"]);
  });
  test("keeps the order without a query", () => {
    expect(names("")).toEqual(paths);
  });
});

test("shortAge", () => {
  const now = Date.parse("2026-01-10T00:00:00Z");
  expect(shortAge("2026-01-09T23:59:50Z", now)).toBe("now");
  expect(shortAge("2026-01-09T21:00:00Z", now)).toBe("3h");
  expect(shortAge("2025-12-20T00:00:00Z", now)).toBe("3w");
  expect(shortAge("2023-01-10T00:00:00Z", now)).toBe("3y");
});
