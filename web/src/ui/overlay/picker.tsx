import type { JSX } from "@solidjs/web";
import { createEffect, createSignal, For, flush, onSettled, Show } from "solid-js";
import { VirtualList } from "../content/virtual-list";
import { Dialog } from "./dialog";
import s from "./picker.module.css";

interface Props<T> {
  label: string;
  placeholder: string;
  text: string;
  /** Called for every change of the query. */
  onQuery: (query: string) => void;
  items: readonly T[];
  busy?: boolean;
  empty?: string;
  footer?: JSX.Element;
  /** Covers the bar at the top of the window, as if that opened. */
  onBar?: boolean;
  onPick: (item: T, modified: boolean) => void;
  onClose: () => void;
  children: (item: T) => JSX.Element;
}

const ROW = 34;

/** A search box with a list below, driven by the keyboard. */
export function Picker<T>(props: Props<T>) {
  let input!: HTMLInputElement;
  const [active, setActive] = createSignal(0);
  onSettled(() => {
    input.focus();
  });
  createEffect(
    () => props.text,
    () => {
      setActive(0);
    },
    { defer: true },
  );
  createEffect(
    () => props.items.length,
    (n) => {
      setActive((a) => Math.min(a, Math.max(0, n - 1)));
    },
  );
  const pick = (index: number, modified: boolean) => {
    const item = props.items[index];
    if (item !== undefined) {
      // The closing dialog gives the focus back, and the action may move it again after that.
      flush(props.onClose);
      props.onPick(item, modified);
    }
  };
  const move = (delta: number) => {
    const n = props.items.length;
    setActive((a) => (n ? (a + delta + n) % n : 0));
  };
  const onKey = (e: KeyboardEvent) => {
    const down = e.key === "ArrowDown" || (e.ctrlKey && (e.key === "n" || e.key === "j"));
    const up = e.key === "ArrowUp" || (e.ctrlKey && (e.key === "p" || e.key === "k"));
    if (down || up) {
      e.preventDefault();
      move(down ? 1 : -1);
    } else if (e.key === "Enter") {
      e.preventDefault();
      pick(active(), e.ctrlKey || e.metaKey);
    }
  };
  return (
    <Dialog label={props.label} bare onBar={props.onBar} footer={props.footer} onClose={props.onClose}>
      <input
        ref={input}
        type="text"
        class={s.input}
        placeholder={props.placeholder}
        value={props.text}
        onInput={(e) => props.onQuery(e.currentTarget.value)}
        onKeyDown={onKey}
        spellcheck="false"
      />
      <div class={[s.line, { [s.busy]: props.busy }]} />
      <Show
        when={props.items.length > 0}
        fallback={<p class={s.empty}>{props.busy ? "Searching…" : props.empty}</p>}
      >
        <VirtualList items={props.items} rowHeight={ROW} active={active()} class={s.list}>
          {(item, index) => (
            <button
              type="button"
              class={[s.row, { [s.active]: active() === index }]}
              onPointerMove={() => setActive(index)}
              onClick={(e) => pick(index, e.ctrlKey || e.metaKey)}
            >
              {props.children(item)}
            </button>
          )}
        </VirtualList>
      </Show>
    </Dialog>
  );
}

/** Marks the matched characters of a fuzzy search. */
export function Matched(props: { text: string; at: readonly number[] }) {
  const parts = () => {
    const hit = new Set(props.at);
    const out: { text: string; hit: boolean }[] = [];
    for (let i = 0; i < props.text.length; i++) {
      const last = out.at(-1);
      if (last && last.hit === hit.has(i)) {
        last.text += props.text[i];
      } else {
        out.push({ text: props.text[i], hit: hit.has(i) });
      }
    }
    return out;
  };
  return <For each={parts()}>{(p) => (p.hit ? <mark>{p.text}</mark> : p.text)}</For>;
}
