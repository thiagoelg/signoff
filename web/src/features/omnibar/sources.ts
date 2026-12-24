import { createDeferred, createMemo, isPending, onCleanup, onSettled } from "solid-js";
import { type PRRef, type PRSummary, prKey } from "~/api";
import { createDebounced } from "~/lib/debounced";
import { fuzzyFilter } from "~/lib/fuzzy";
import {
  boardPulls,
  commands,
  hostNames,
  isUsable,
  loadCachedBoards,
  openPull,
  parsePullLink,
  type Result,
  route,
  type Source,
  searchEverywhere,
} from "~/state";

const LIMIT = 80;
const SEARCH_DELAY = 250;
const SHORTEST_SEARCH = 3;
const OWN_COMMANDS = new Set(["app.omnibar", "app.commands"]);

const pullText = (p: PRSummary): string => `${p.owner}/${p.repo}#${p.number} ${p.title}`;

const pullResult = (pull: PRSummary): Result => ({
  text: pullText(pull),
  icon: "pull",
  host: pull.host,
  run: () => openPull(pull),
});

/** Understands links, "owner/repo#1", and "#1" while a pull request is open. */
function pullNamed(text: string): PRRef | null {
  const opened = route();
  const number = /^#?(\d+)$/.exec(text)?.[1];
  return number && opened.page === "pull"
    ? { ...opened.ref, number: Number(number) }
    : parsePullLink(text, hostNames());
}

/** Asks GitHub. The calling computation stops the search when it runs again. */
async function searchGitHub(text: string): Promise<{ text: string; pulls: PRSummary[] }> {
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const pulls = await searchEverywhere(`${text} sort:updated-desc`, controller.signal).catch(() => []);
  return { text, pulls };
}

const pulls: Source = {
  prefix: "",
  label: "Pull requests",
  search: (query) => {
    const typed = createDebounced(query, SEARCH_DELAY);
    const searched = createMemo(() =>
      typed().length < SHORTEST_SEARCH || pullNamed(typed()) ? "" : typed(),
    );
    onSettled(() => void loadCachedBoards());
    const found = createDeferred(() => (searched() ? searchGitHub(searched()) : undefined), {
      loadingValue: undefined,
    });
    const results = createMemo((): Result[] => {
      const named = pullNamed(query());
      if (named) {
        const known = boardPulls().find((p) => prKey(p) === prKey(named));
        const text = `${named.owner}/${named.repo}#${named.number}`;
        const result = known
          ? pullResult(known)
          : { text, icon: "pull" as const, host: named.host, run: () => openPull(named) };
        return [{ ...result, score: Number.MAX_VALUE }];
      }
      const known = fuzzyFilter(query(), boardPulls(), pullText, LIMIT);
      const shown = new Set(known.map(({ item }) => prKey(item)));
      const remote = found()?.text === query() ? found()!.pulls : [];
      // GitHub also searches descriptions and comments, so these need not contain the text.
      const more = remote.filter((p) => !shown.has(prKey(p)));
      return [
        ...known.map(({ item, at, score }) => ({ ...pullResult(item), at, score })),
        ...more.map(pullResult),
      ];
    });
    return {
      results,
      busy: () => isPending(found) || (searched() !== "" && !found()),
      empty: () => "No pull request matches.",
    };
  },
};

const findCommands: Source["search"] = (query) => ({
  results: createMemo(() =>
    fuzzyFilter(
      query(),
      commands().filter((c) => !OWN_COMMANDS.has(c.id) && isUsable(c)),
      (c) => `${c.group}: ${c.title}`,
      LIMIT,
    ).map(
      ({ item, at, score }): Result => ({
        text: `${item.group}: ${item.title}`,
        at,
        score,
        icon: "command",
        keys: item.keys?.[0],
        // The omnibar gives the focus back first, because commands act on the focused view.
        run: () => queueMicrotask(item.run),
      }),
    ),
  ),
  empty: () => "No command matches.",
});

export const appSources: Source[] = [
  pulls,
  { prefix: ">", label: "Commands", search: findCommands },
  {
    prefix: "",
    label: "Commands",
    search: (query) => {
      const found = findCommands(query);
      return { ...found, results: () => (query() ? found.results() : []) };
    },
  },
];
