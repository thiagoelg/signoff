import type { JSX } from "@solidjs/web";
import { createEffect, createMemo, createSignal, For, onSettled } from "solid-js";
import s from "./virtual-list.module.css";

interface Props<T> {
  items: readonly T[];
  rowHeight: number;
  active?: number;
  class?: string;
  children: (item: T, index: number) => JSX.Element;
}

const OVERSCAN = 8;

/** A list of rows with a fixed height that renders only what is visible. */
export function VirtualList<T>(props: Props<T>) {
  let el!: HTMLDivElement;
  const [top, setTop] = createSignal(0);
  const [height, setHeight] = createSignal(600);
  onSettled(() => {
    const observer = new ResizeObserver(() => setHeight(el.clientHeight));
    observer.observe(el);
    return () => observer.disconnect();
  });
  const visible = createMemo(() => {
    const first = Math.max(0, Math.floor(top() / props.rowHeight) - OVERSCAN);
    const count = Math.ceil(height() / props.rowHeight) + 2 * OVERSCAN;
    return props.items.slice(first, first + count).map((item, i) => ({ item, index: first + i }));
  });
  createEffect(
    () => ({ active: props.active, rowHeight: props.rowHeight }),
    ({ active, rowHeight }) => {
      if (active === undefined || active < 0) {
        return;
      }
      const y = active * rowHeight;
      if (y < el.scrollTop) {
        el.scrollTop = y;
      } else if (y + rowHeight > el.scrollTop + el.clientHeight) {
        el.scrollTop = y + rowHeight - el.clientHeight;
      }
    },
  );
  return (
    <div class={`${s.list} ${props.class ?? ""}`} ref={el} onScroll={() => setTop(el.scrollTop)}>
      <div style={{ height: `${props.items.length * props.rowHeight}px`, position: "relative" }}>
        <For each={visible()}>
          {(v) => (
            <div
              class={s.row}
              style={{ top: `${v.index * props.rowHeight}px`, height: `${props.rowHeight}px` }}
            >
              {props.children(v.item, v.index)}
            </div>
          )}
        </For>
      </div>
    </div>
  );
}
