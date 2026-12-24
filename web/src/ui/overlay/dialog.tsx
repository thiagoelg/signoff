import { type JSX, Portal } from "@solidjs/web";
import { onCleanup, onSettled, Show } from "solid-js";
import { IconButton } from "../action/button";
import s from "./dialog.module.css";

interface Props {
  label: string;
  /** Leave out the heading when the content brings its own first line, such as a search field. */
  bare?: boolean;
  /** Covers the bar at the top of the window. */
  onBar?: boolean;
  size?: "wide" | "widest";
  /** Goes below the content and stays visible while that scrolls. */
  footer?: JSX.Element;
  onClose: () => void;
  children: JSX.Element;
}

/** A modal window. Keys pressed inside do not reach the global shortcuts. */
export function Dialog(props: Props) {
  let el!: HTMLDivElement;
  const before = document.activeElement as HTMLElement | null;
  onSettled(() => {
    if (!el.contains(document.activeElement)) {
      el.focus({ preventScroll: true });
    }
  });
  onCleanup(() => before?.focus({ preventScroll: true }));
  return (
    <Portal>
      {/* biome-ignore lint/a11y/noStaticElementInteractions: the dialog inside is the accessible element */}
      <div
        class={[s.backdrop, { [s.onBar]: props.onBar }]}
        onPointerDown={(e) => e.target === e.currentTarget && props.onClose()}
        onKeyDown={(e) => {
          e.stopPropagation();
          if (e.key === "Escape") {
            e.preventDefault();
            props.onClose();
          }
        }}
      >
        <div
          class={`${s.dialog} ${props.size ? s[props.size] : ""}`}
          ref={el}
          role="dialog"
          tabindex={-1}
          aria-modal="true"
          aria-label={props.label}
        >
          <Show when={!props.bare} fallback={props.children}>
            <header class={s.head}>
              <h2>{props.label}</h2>
              <IconButton icon="close" label="Close" keys="Escape" onClick={props.onClose} />
            </header>
            <div class={s.body}>{props.children}</div>
          </Show>
          <Show when={props.footer}>
            <footer class={s.foot}>{props.footer}</footer>
          </Show>
        </div>
      </div>
    </Portal>
  );
}
