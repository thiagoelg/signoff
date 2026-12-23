import { createDeferred, createMemo, createSignal, onCleanup, Show } from "solid-js";
import type { Symbol as CodeSymbol, Location } from "~/api";
import { fuzzyFilter } from "~/lib/fuzzy";
import { isMac } from "~/lib/keys";
import { Matched, Picker, Tag, toastError } from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";

export type FinderKind = "files" | "symbols" | "text";

const LIMIT = 200;
const TYPING_DELAY = 90;

interface Props {
  store: ReviewStore;
  nav: Navigator;
  onFile: (path: string) => void;
  onClose: () => void;
}

/** Finds any file of the repository. Files of the pull request come first and open in the diff. */
export function FileFinder(props: Props) {
  const [query, setQuery] = createSignal("");
  const paths = createDeferred<string[] | undefined>(() => props.store.api.paths().catch(() => []), {
    loadingValue: undefined,
  });
  const changed = createMemo(() => new Set(props.store.order()));
  const others = createMemo(() => (paths() ?? []).filter((p) => !changed().has(p)));
  const items = createMemo(() => {
    const q = query().trim();
    const first = fuzzyFilter(q, props.store.order(), (p) => p, LIMIT);
    return [...first, ...(q ? fuzzyFilter(q, others(), (p) => p, LIMIT) : [])];
  });
  return (
    <Picker
      label="Go to file"
      placeholder="Go to file"
      onQuery={setQuery}
      items={items()}
      busy={!paths()}
      empty="No file matches."
      onClose={props.onClose}
      onPick={({ item }, modified) => {
        if (changed().has(item) && !modified) {
          props.onFile(item);
        } else {
          props.nav.openCode(item, 1);
        }
      }}
    >
      {({ item, at }) => (
        <>
          <span class="clip">
            <Matched text={item} at={at} />
          </span>
          <span class="spacer" />
          <Show when={changed().has(item)}>
            <Tag>changed</Tag>
          </Show>
        </>
      )}
    </Picker>
  );
}

/** Asks the server while the user types. Only the last question gets shown. */
function createLiveSearch<T>(ask: (query: string, signal: AbortSignal) => Promise<T[]>, minimum: number) {
  const [items, setItems] = createSignal<T[]>([]);
  const [busy, setBusy] = createSignal(false);
  let timer = 0;
  let running: AbortController | undefined;
  const stop = () => {
    clearTimeout(timer);
    running?.abort();
  };
  onCleanup(stop);
  const search = (query: string) => {
    stop();
    if (query.trim().length < minimum) {
      setItems([]);
      setBusy(false);
      return;
    }
    setBusy(true);
    timer = window.setTimeout(async () => {
      const mine = new AbortController();
      running = mine;
      try {
        const found = await ask(query.trim(), mine.signal);
        if (!mine.signal.aborted) {
          setItems(() => found);
          setBusy(false);
        }
      } catch (e) {
        if (!mine.signal.aborted) {
          setBusy(false);
          toastError(e);
        }
      }
    }, TYPING_DELAY);
  };
  return { items, busy, search };
}

function Place(props: { location: Location }) {
  return (
    <span class="soft clip">
      {props.location.path}:{props.location.line}
    </span>
  );
}

export function SymbolFinder(props: Props) {
  const live = createLiveSearch<CodeSymbol>((q, signal) => props.store.api.symbols(q, signal), 1);
  return (
    <Picker
      label="Go to symbol"
      placeholder="Go to a function, type or constant"
      onQuery={live.search}
      items={live.items()}
      busy={live.busy()}
      empty="Type a name."
      onClose={props.onClose}
      onPick={(s) => props.nav.open(s)}
    >
      {(s) => (
        <>
          <Tag>{s.kind}</Tag>
          <strong>{s.name}</strong>
          <span class="spacer" />
          <Place location={s} />
        </>
      )}
    </Picker>
  );
}

export function TextFinder(props: Props) {
  const [query, setQuery] = createSignal("");
  const live = createLiveSearch<Location>(
    (q, signal) => props.store.api.search(q, signal).then((a) => a.locations),
    2,
  );
  return (
    <Picker
      label="Search the repository"
      placeholder={`Search the repository. ${isMac ? "⌘" : "Ctrl+"}Enter keeps the list open.`}
      onQuery={(q) => {
        setQuery(q);
        live.search(q);
      }}
      items={live.items()}
      busy={live.busy()}
      empty={query().trim().length < 2 ? "Type at least two characters." : "Nothing found."}
      onClose={props.onClose}
      onPick={(l, modified) => {
        if (modified) {
          void props.nav.search(query().trim());
        } else {
          props.nav.open(l);
        }
      }}
    >
      {(l) => (
        <>
          <code class="clip">{l.text}</code>
          <span class="spacer" />
          <Place location={l} />
        </>
      )}
    </Picker>
  );
}
