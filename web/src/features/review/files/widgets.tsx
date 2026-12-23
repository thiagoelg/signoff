import { type Accessor, createMemo, Show } from "solid-js";
import type { Side, Thread } from "~/api";
import type { Widget } from "~/diff";
import { createMount } from "~/lib/mount";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";
import { DraftCard, LineComposer } from "../thread/draft";
import { DiffThread, type ThreadHandles } from "../thread/thread";

interface Context {
  store: ReviewStore;
  nav: Navigator;
  handles: ThreadHandles;
  /** The thread below the cursor. */
  selected: Accessor<string | undefined>;
}

/** What stands between the lines of the diff, by file: threads, drafts and open comment boxes. */
export function createWidgets({ store, nav, handles, selected }: Context) {
  const mount = createMount();
  const fits = (side: Side) => (side === "LEFT" ? store.startsAtBase() : store.endsAtHead());
  const mountThread = (id: string) => (el: HTMLElement) =>
    mount(() => {
      const thread = () => store.conversation()?.threads.find((t: Thread) => t.id === id);
      return (
        <Show when={thread()}>
          {(t) => (
            <DiffThread store={store} nav={nav} thread={t()} handles={handles} selected={selected() === id} />
          )}
        </Show>
      );
    }, el);

  return createMemo(() => {
    const widgets = new Map<string, Widget[]>();
    const add = (path: string, w: Widget) => widgets.set(path, [...(widgets.get(path) ?? []), w]);
    for (const t of store.conversation()?.threads ?? []) {
      if (!t.outdated && fits(t.side)) {
        add(t.path, {
          key: `thread:${t.id}`,
          side: t.side,
          line: t.fileLevel ? 0 : t.line,
          mount: mountThread(t.id),
        });
      }
    }
    const editing = new Set(store.composers().map((c) => c.draft?.id));
    for (const { draft, line, lost } of store.placed()) {
      if (!editing.has(draft.id)) {
        add(draft.path, {
          key: `draft:${draft.id}`,
          side: draft.side,
          line: draft.fileLevel || lost || !fits(draft.side) ? 0 : line,
          mount: (el) => mount(() => <DraftCard store={store} id={draft.id} />, el),
        });
      }
    }
    for (const c of store.composers()) {
      add(c.target.path, {
        key: c.key,
        side: c.target.side,
        line: c.fileLevel ? 0 : c.target.line,
        mount: (el) => mount(() => <LineComposer store={store} composer={c} />, el),
      });
    }
    return widgets;
  });
}
