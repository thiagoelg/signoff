import { type Accessor, createDeferred, createEffect, createMemo, createSignal } from "solid-js";
import type { Symbol as CodeSymbol, Location } from "~/api";
import { fuzzyFilter } from "~/lib/fuzzy";
import type { Result, Source } from "~/state";
import { toastError } from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";

const LIMIT = 200;
const TYPING_DELAY = 90;
/** How much better a changed file fits than another file with the same match. */
const CHANGED = 1.3;

const placeOf = (l: Location): string => `${l.path}:${l.line}`;

/** Asks the server while the user types. Only the last question gets shown. */
function createLiveSearch<T>(
  query: Accessor<string>,
  ask: (query: string, signal: AbortSignal) => Promise<T[]>,
  minimum: number,
) {
  const [found, setFound] = createSignal<T[]>([]);
  const [busy, setBusy] = createSignal(false);
  createEffect(query, (text) => {
    if (text.length < minimum) {
      setFound([]);
      setBusy(false);
      return;
    }
    const mine = new AbortController();
    setBusy(true);
    const timer = setTimeout(async () => {
      try {
        const answer = await ask(text, mine.signal);
        if (!mine.signal.aborted) {
          setFound(() => answer);
        }
      } catch (e) {
        if (!mine.signal.aborted) {
          toastError(e);
        }
      } finally {
        if (!mine.signal.aborted) {
          setBusy(false);
        }
      }
    }, TYPING_DELAY);
    return () => {
      clearTimeout(timer);
      mine.abort();
    };
  });
  return { found, busy };
}

/** What the omnibar finds in the repository of a pull request. */
export function codeSources(store: ReviewStore, nav: Navigator): Source[] {
  const files: Source = {
    prefix: "",
    label: "Files",
    modified: "whole file",
    search: (query) => {
      const paths = createDeferred<string[] | undefined>(() => store.api.paths().catch(() => []), {
        loadingValue: undefined,
      });
      const changed = createMemo(() => new Set(store.order()));
      const all = createMemo(() => [...changed(), ...(paths() ?? []).filter((p) => !changed().has(p))]);
      const results = createMemo(() => {
        const [, name, line] = /^(.*?)(?::(\d+))?$/.exec(query())!;
        const hits = fuzzyFilter(name, name ? all() : store.order(), (p) => p, LIMIT);
        return hits.map(({ item, at, score }): Result => {
          const isChanged = changed().has(item);
          return {
            text: item,
            at,
            score: isChanged ? score * CHANGED : score,
            icon: "file",
            tag: isChanged ? "changed" : undefined,
            detail: line && `line ${line}`,
            run: (modified) => {
              if (modified || !isChanged) {
                nav.openCode(item, Number(line ?? 1));
              } else {
                nav.openFile(item, Number(line ?? 0));
              }
            },
          };
        });
      });
      return { results, busy: () => !paths(), empty: () => "No file matches." };
    },
  };
  const symbols: Source = {
    prefix: "#",
    label: "Symbols",
    search: (query) => {
      const live = createLiveSearch<CodeSymbol>(query, (q, signal) => store.api.symbols(q, signal), 1);
      return {
        results: () =>
          live
            .found()
            .map((x) => ({ text: x.name, tag: x.kind, detail: placeOf(x), run: () => nav.open(x) })),
        busy: live.busy,
        empty: () => (query() ? "No symbol matches." : "Type the name of a function, type or constant."),
      };
    },
  };
  const text: Source = {
    prefix: "%",
    label: "Text",
    modified: "keep the list",
    search: (query) => {
      const live = createLiveSearch<Location>(
        query,
        (q, signal) => store.api.search(q, signal).then((a) => a.locations),
        2,
      );
      return {
        results: () =>
          live.found().map((l) => ({
            text: l.text,
            isCode: true,
            detail: placeOf(l),
            run: (modified) => (modified ? void nav.search(query()) : nav.open(l)),
          })),
        busy: live.busy,
        empty: () => (query().length < 2 ? "Type at least two characters." : "Nothing found."),
      };
    },
  };
  const lines: Source = {
    prefix: ":",
    label: "Line",
    search: (query) => {
      const path = nav.currentFile();
      const line = () => Number(query());
      return {
        results: () =>
          path && line() > 0
            ? [{ text: `Go to line ${line()}`, detail: path, run: () => nav.goToLine(path, line()) }]
            : [],
        empty: () => (path ? `Type a line number of ${path}.` : "Open a file first."),
      };
    },
  };
  return [files, symbols, text, lines];
}
