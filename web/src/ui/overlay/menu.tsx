import { Portal } from "@solidjs/web";
import { createEffect, createSignal, For, onSettled, Show } from "solid-js";
import { Kbd } from "../action/kbd";
import s from "./menu.module.css";

export interface MenuItem {
  label: string;
  keys?: string;
  disabled?: boolean;
  danger?: boolean;
  run: () => void;
}

interface OpenMenu {
  x: number;
  y: number;
  items: (MenuItem | null)[];
}

const [menu, setMenu] = createSignal<OpenMenu | null>(null);

/** Opens a context menu. A null item draws a separator. */
export function openMenu(at: { x: number; y: number }, items: (MenuItem | null)[]): void {
  setMenu({ ...at, items });
}

export function MenuHost() {
  return <Show when={menu()}>{(m) => <Menu menu={m()} onClose={() => setMenu(null)} />}</Show>;
}

function Menu(props: { menu: OpenMenu; onClose: () => void }) {
  let el!: HTMLDivElement;
  const [active, setActive] = createSignal(-1);
  const usable = () => props.menu.items.flatMap((item, i) => (item && !item.disabled ? [i] : []));
  const before = document.activeElement as HTMLElement | null;
  const run = (item: MenuItem) => {
    props.onClose();
    before?.focus({ preventScroll: true });
    item.run();
  };
  const onKey = (e: KeyboardEvent) => {
    e.stopPropagation();
    e.preventDefault();
    const list = usable();
    const at = list.indexOf(active());
    if (e.key === "Escape") {
      props.onClose();
      before?.focus({ preventScroll: true });
    } else if (e.key === "ArrowDown" || e.key === "j") {
      setActive(list[(at + 1) % list.length]);
    } else if (e.key === "ArrowUp" || e.key === "k") {
      setActive(list[(at - 1 + list.length) % list.length]);
    } else if (e.key === "Enter" && at >= 0) {
      run(props.menu.items[active()]!);
    }
  };
  onSettled(() => {
    const close = () => props.onClose();
    const outside = (e: Event) => !el.contains(e.target as Node) && close();
    window.addEventListener("pointerdown", outside, true);
    window.addEventListener("blur", close);
    return () => {
      window.removeEventListener("pointerdown", outside, true);
      window.removeEventListener("blur", close);
    };
  });
  createEffect(
    () => props.menu,
    ({ x, y }) => {
      const box = el.getBoundingClientRect();
      el.style.left = `${Math.max(4, Math.min(x, window.innerWidth - box.width - 8))}px`;
      el.style.top = `${Math.max(4, Math.min(y, window.innerHeight - box.height - 8))}px`;
      el.focus();
    },
  );
  return (
    <Portal>
      <div
        class={s.menu}
        role="menu"
        tabindex={-1}
        ref={el}
        onKeyDown={onKey}
        onContextMenu={(e) => e.preventDefault()}
      >
        <For each={props.menu.items}>
          {(item, i) => (
            <Show when={item} fallback={<hr />}>
              {(it) => (
                <button
                  type="button"
                  role="menuitem"
                  disabled={it().disabled}
                  class={[s.item, { [s.active]: active() === i(), [s.danger]: it().danger }]}
                  onPointerEnter={() => setActive(i())}
                  onClick={() => run(it())}
                >
                  <span class="clip">{it().label}</span>
                  <Show when={it().keys}>{(k) => <Kbd keys={k()} />}</Show>
                </button>
              )}
            </Show>
          )}
        </For>
      </div>
    </Portal>
  );
}
