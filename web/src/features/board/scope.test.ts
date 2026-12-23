import { expect, it } from "vitest";
import type { PRSummary } from "~/api";
import { cardKey } from "./columns";
import { choices, inScope, partOf, qualifierOf } from "./scope";

const pull = (host: string, owner: string, repo: string, number: number) =>
  ({ host, owner, repo, number }) as PRSummary;
const pulls = [
  pull("github.com", "Kite", "kite", 1),
  pull("github.com", "Kite", "kite-docs", 2),
  pull("ghe.example", "kite", "kite", 3),
  pull("github.com", "Kite", "kite", 4),
];

it("keeps organizations with the same name on different hosts apart", () => {
  expect(choices(pulls, "organization")).toEqual([
    { scope: "ghe.example/kite", label: "kite", host: "ghe.example", count: 1 },
    { scope: "github.com/kite", label: "Kite", host: "github.com", count: 3 },
  ]);
});

it("does not mix up repositories whose names start the same", () => {
  const shown = pulls.filter((p) => inScope(cardKey(p), "github.com/kite/kite"));
  expect(shown.map((p) => p.number)).toEqual([1, 4]);
  expect(pulls.filter((p) => inScope(cardKey(p), ""))).toHaveLength(4);
});

it("splits a scope into its parts", () => {
  expect(partOf("github.com/kite/kite", "organization")).toBe("github.com/kite");
  expect(partOf("github.com/kite", "repository")).toBe("");
  expect(["", "github.com/kite", "github.com/kite/kite"].map(qualifierOf)).toEqual([
    "",
    "user:kite",
    "repo:kite/kite",
  ]);
});
