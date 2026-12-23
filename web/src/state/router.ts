import { createSignal } from "solid-js";
import type { PRRef } from "~/api";

export type Route = { page: "board" } | { page: "pull"; ref: PRRef };

export function parseRoute(hash: string): Route {
  const [page, host, owner, repo, number] = hash
    .replace(/^#?\/?/, "")
    .split("/")
    .map(decodeURIComponent);
  if (page === "pr" && Number(number) > 0) {
    return { page: "pull", ref: { host, owner, repo, number: Number(number) } };
  }
  return { page: "board" };
}

/** Understands pull request URLs and "owner/repo#1". */
export function parsePullLink(text: string, hosts: readonly string[]): PRRef | null {
  const url = /^(?:https?:\/\/)?([\w.-]+)\/([\w.-]+)\/([\w.-]+)\/pull\/(\d+)/.exec(text.trim());
  if (url && hosts.includes(url[1])) {
    return { host: url[1], owner: url[2], repo: url[3], number: Number(url[4]) };
  }
  const short = /^([\w.-]+)\/([\w.-]+)#(\d+)$/.exec(text.trim());
  return short && hosts[0]
    ? { host: hosts[0], owner: short[1], repo: short[2], number: Number(short[3]) }
    : null;
}

const [route, setRoute] = createSignal<Route>(parseRoute(location.hash));
window.addEventListener("hashchange", () => setRoute(parseRoute(location.hash)));

export { route };

export const routeTo = (ref: PRRef): string => `#/pr/${ref.host}/${ref.owner}/${ref.repo}/${ref.number}`;

export function openPull(ref: PRRef): void {
  location.hash = routeTo(ref);
}

export function openBoard(): void {
  location.hash = "/";
}
