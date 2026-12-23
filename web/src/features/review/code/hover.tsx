import { createSignal, onCleanup, Show } from "solid-js";
import type { CodeQuery, Hover } from "~/api";
import type { ReviewStore } from "../store";
import s from "./hover.module.css";

/** Below this distance from the top, the card opens below the name instead of above. */
const ROOM_ABOVE = 180;
const WIDTH = 560;
const GAP = 4;

export type HoverCard = ReturnType<typeof createHover>;

/** Asks for the signature of a name and keeps the answer until the pointer leaves. */
export function createHover(store: ReviewStore) {
  const [shown, setShown] = createSignal<{ hover: Hover; rect: DOMRect }>();
  let running: AbortController | undefined;
  const hide = () => {
    running?.abort();
    setShown(undefined);
  };
  onCleanup(() => running?.abort());
  return {
    shown,
    hide,
    show: async (q: CodeQuery, rect: DOMRect) => {
      hide();
      const mine = new AbortController();
      running = mine;
      try {
        const hover = await store.api.hover(q, mine.signal);
        if (!mine.signal.aborted && hover.signature) {
          setShown({ hover, rect });
        }
      } catch {
        // A missing hover needs no message.
      }
    },
  };
}

export function HoverView(props: { card: HoverCard }) {
  return (
    <Show when={props.card.shown()}>
      {(c) => (
        <div
          class={s.card}
          style={{
            left: `${Math.max(GAP, Math.min(c().rect.left, window.innerWidth - WIDTH))}px`,
            ...(c().rect.top < ROOM_ABOVE
              ? { top: `${c().rect.bottom + GAP}px` }
              : { bottom: `${window.innerHeight - c().rect.top + GAP}px` }),
          }}
        >
          <pre>{c().hover.signature}</pre>
          <Show when={c().hover.docs}>
            <p>{c().hover.docs}</p>
          </Show>
        </div>
      )}
    </Show>
  );
}
