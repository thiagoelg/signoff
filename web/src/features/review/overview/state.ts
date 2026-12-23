import { createMemo, createSignal } from "solid-js";
import type { Thread } from "~/api";
import type { ReviewStore } from "../store";
import type { ThreadHandles } from "../thread/thread";
import { timelineOf } from "./timeline";

export type OverviewState = ReturnType<typeof createOverviewState>;

/** What the overview shows, and which thread the keyboard acts on. */
export function createOverviewState(store: ReviewStore) {
  const [selected, setSelected] = createSignal<string>();
  const handles: ThreadHandles = new Map();
  const events = createMemo(() => timelineOf(store.pull()?.commits ?? [], store.conversation()));
  const threads = createMemo(() =>
    events().flatMap((e): Thread[] => (e.kind === "review" || e.kind === "thread" ? e.threads : [])),
  );
  let scroller: HTMLElement | undefined;
  let commentBox: HTMLElement | undefined;
  return {
    events,
    selected,
    select: setSelected,
    handles,
    selectedThread: () => threads().find((t) => t.id === selected()),
    /** Selects the next open thread. */
    step: (delta: 1 | -1) => {
      const open = threads().filter((t) => !t.resolved || t.id === selected());
      const at = open.findIndex((t) => t.id === selected());
      const next = at < 0 ? open.at(delta > 0 ? 0 : -1) : open[at + delta];
      if (next) {
        setSelected(next.id);
        handles.get(next.id)?.reveal();
      }
    },
    setScroller: (el: HTMLElement) => {
      scroller = el;
    },
    setCommentBox: (el: HTMLElement) => {
      commentBox = el;
    },
    focus: () => scroller?.focus({ preventScroll: true }),
    focusComment: () => {
      commentBox?.scrollIntoView({ block: "nearest" });
      commentBox?.querySelector("textarea")?.focus({ preventScroll: true });
    },
    scrollBy: (lines: number) => scroller?.scrollBy({ top: lines * 40 }),
    scrollPage: (delta: 1 | -1) => scroller?.scrollBy({ top: delta * scroller.clientHeight * 0.9 }),
    scrollToEdge: (edge: "top" | "bottom") =>
      scroller?.scrollTo({ top: edge === "top" ? 0 : scroller.scrollHeight }),
  };
}
