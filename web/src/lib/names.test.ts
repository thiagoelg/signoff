import { expect, test } from "vitest";
import { shortCount, shortHost } from "./names";

test("shortens the names of hosts", () => {
  const short = (host: string) => shortHost(host, [host]);
  expect(short("github.com")).toBe("github");
  expect(short("github.acme.com")).toBe("acme");
  expect(short("acme.ghe.com")).toBe("acme");
  expect(short("git.acme.co.uk")).toBe("acme");
  expect(short("localhost")).toBe("localhost");
});

test("keeps the full names of hosts that would look the same", () => {
  const hosts = ["github.acme.com", "acme.ghe.com", "github.com"];
  expect(hosts.map((h) => shortHost(h, hosts))).toEqual(["github.acme.com", "acme.ghe.com", "github"]);
});

test("shortens large counts", () => {
  expect([0, 950, 1234, 36000].map(shortCount)).toEqual(["0", "950", "1.2K", "36K"]);
});
