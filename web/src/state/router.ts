import { createSignal, onCleanup } from "solid-js";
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

/** What the browser keeps with each entry of its history. */
interface Entry {
  index: number;
  /** The pull requests that led to this one, with the latest one last. */
  trail: PRRef[];
}

/** The way back and forward inside of a page. */
export interface Steps {
  canGoBack: () => boolean;
  canGoForward: () => boolean;
  back: () => void;
  forward: () => void;
}

if (!history.state) {
  history.replaceState({ index: 0, trail: [] } satisfies Entry, "");
}

const here = () => ({ route: parseRoute(location.hash), entry: history.state as Entry });

const [place, setPlace] = createSignal(here());
const [newest, setNewest] = createSignal(place().entry.index);
const [steps, setSteps] = createSignal<Steps | undefined>(undefined, { ownedWrite: true });

window.addEventListener("popstate", () => {
  // A click on a link makes an entry without a state.
  if (!history.state) {
    const index = place().entry.index + 1;
    history.replaceState({ index, trail: [] } satisfies Entry, "");
    setNewest(index);
  }
  setPlace(here());
});

export const route = (): Route => place().route;

export const routeTo = (ref: PRRef): string => `#/pr/${ref.host}/${ref.owner}/${ref.repo}/${ref.number}`;

function go(hash: string, trail: PRRef[]): void {
  if (location.hash !== hash) {
    const index = place().entry.index + 1;
    history.pushState({ index, trail } satisfies Entry, "", hash);
    setNewest(index);
    setPlace(here());
  }
}

export function openPull(ref: PRRef): void {
  const from = route();
  go(routeTo(ref), from.page === "pull" ? [...place().entry.trail, from.ref] : []);
}

/** Opens the next pull request to review. Leaving it returns to the board, not to the finished one. */
export function openNextPull(ref: PRRef): void {
  go(routeTo(ref), []);
}

export function openBoard(): void {
  go("#/", []);
}

/** Returns to the pull request that led to this one, or to the board. */
export function leavePull(): void {
  const { trail } = place().entry;
  const previous = trail.at(-1);
  if (previous) {
    go(routeTo(previous), trail.slice(0, -1));
  } else {
    openBoard();
  }
}

/** Going back first takes these steps while the calling component exists. */
export function registerSteps(own: Steps): void {
  setSteps(() => own);
  onCleanup(() => setSteps((current) => (current === own ? undefined : current)));
}

export const canGoBack = (): boolean => steps()?.canGoBack() || place().entry.index > 0;
export const canGoForward = (): boolean => steps()?.canGoForward() || place().entry.index < newest();

export function stepBack(): void {
  if (steps()?.canGoBack()) {
    steps()?.back();
  } else {
    history.back();
  }
}

export function stepForward(): void {
  if (steps()?.canGoForward()) {
    steps()?.forward();
  } else {
    history.forward();
  }
}
