import { createDeferred, createMemo, createSignal, isPending, onCleanup, onSettled, Show } from "solid-js";
import { type PRRef, type PRSummary, prKey } from "~/api";
import { createDebounced } from "~/lib/debounced";
import { fuzzyFilter } from "~/lib/fuzzy";
import {
  boardPulls,
  type Command,
  commands,
  hostNames,
  loadCachedBoards,
  openPull,
  parsePullLink,
  searchEverywhere,
} from "~/state";
import { HostTag, Icon, Kbd, Matched, Picker } from "~/ui";

const LIMIT = 80;
const SEARCH_DELAY = 250;
const SHORTEST_SEARCH = 3;

type Entry =
  | { type: "command"; text: string; command: Command }
  | { type: "pull"; text: string; pull: PRSummary }
  | { type: "link"; text: string; ref: PRRef };

const pullEntry = (pull: PRSummary): Entry => ({
  type: "pull",
  text: `${pull.owner}/${pull.repo}#${pull.number} ${pull.title}`,
  pull,
});

/** Asks GitHub. The calling computation stops the search when it runs again. */
async function search(text: string): Promise<{ text: string; pulls: PRSummary[] }> {
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  const pulls = await searchEverywhere(`${text} sort:updated-desc`, controller.signal).catch(() => []);
  return { text, pulls };
}

/** Runs any command by name, and opens any pull request on the board or on GitHub. */
export function Palette(props: { onClose: () => void }) {
  const [query, setQuery] = createSignal("");
  const typed = createDebounced(() => query().trim(), SEARCH_DELAY);
  const searched = createMemo(() => (typed().length < SHORTEST_SEARCH ? "" : typed()));
  onSettled(() => void loadCachedBoards());
  const found = createDeferred(() => (searched() ? search(searched()) : undefined), {
    loadingValue: undefined,
  });
  const all = createMemo((): Entry[] => [
    ...commands()
      .filter((c) => c.id !== "app.palette" && c.enabled?.() !== false)
      .map((command) => ({ type: "command" as const, text: `${command.group}: ${command.title}`, command })),
    ...boardPulls().map(pullEntry),
  ]);
  const items = createMemo(() => {
    const link = parsePullLink(query(), hostNames());
    if (link) {
      const text = `Open ${link.owner}/${link.repo}#${link.number}`;
      return [{ item: { type: "link", text, ref: link } as Entry, score: 0, at: [] }];
    }
    const text = query().trim();
    const known = fuzzyFilter(text, all(), (e) => e.text, LIMIT);
    const shown = new Set(known.map(({ item }) => item.type === "pull" && prKey(item.pull)));
    const remote = found()?.text === text ? found()!.pulls : [];
    // GitHub also searches descriptions and comments, so these need not contain the text.
    const more = remote.filter((p) => !shown.has(prKey(p)));
    return [...known, ...more.map((pull) => ({ item: pullEntry(pull), score: 0, at: [] }))];
  });
  return (
    <Picker
      label="Commands"
      placeholder="Run a command, find a pull request, or paste its link"
      onQuery={setQuery}
      items={items()}
      busy={isPending(found) || (searched() !== "" && !found())}
      empty="No command and no pull request matches."
      onClose={props.onClose}
      onPick={({ item }) => {
        if (item.type === "command") {
          // The palette gives the focus back first, because commands act on the focused view.
          queueMicrotask(item.command.run);
        } else {
          openPull(item.type === "pull" ? item.pull : item.ref);
        }
      }}
    >
      {({ item, at }) => (
        <>
          <Show when={item.type !== "command"}>
            <Icon name="pull" />
          </Show>
          <span class="clip" title={item.type === "pull" ? prKey(item.pull) : undefined}>
            <Matched text={item.text} at={at} />
          </span>
          <span class="spacer" />
          <Show when={item.type === "pull" ? item.pull : item.type === "link" && item.ref}>
            {(ref) => <HostTag host={ref().host} hosts={hostNames()} />}
          </Show>
          <Show when={item.type === "command" && item.command.keys?.[0]}>{(k) => <Kbd keys={k()} />}</Show>
        </>
      )}
    </Picker>
  );
}
