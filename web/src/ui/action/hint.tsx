import { Portal } from "@solidjs/web";
import { createSignal, flush, onSettled, Show } from "solid-js";
import s from "./hint.module.css";
import { Kbd } from "./kbd";

interface Shown {
  text: string;
  keys: string | undefined;
}

const DELAY = 300;
/** How long the next hint appears at once after one was visible. */
const WARM = 400;
const MARGIN = 6;

/**
 * Shows the hint of the element below the pointer: its data-hint, and the
 * shortcut in data-keys. One host serves the whole page, so hints also work in
 * markup without components, and no panel can cut them off.
 */
export function HintHost() {
  let el: HTMLDivElement | undefined;
  const [shown, setShown] = createSignal<Shown | null>(null);
  let owner: HTMLElement | null = null;
  let timer = 0;
  let hiddenAt = 0;

  const hide = () => {
    clearTimeout(timer);
    owner = null;
    if (shown()) {
      hiddenAt = performance.now();
      setShown(null);
    }
  };
  const show = (target: HTMLElement) => {
    const text = target.dataset.hint;
    if (!text || !target.isConnected) {
      return;
    }
    flush(() => setShown({ text, keys: target.dataset.keys }));
    if (el) {
      const { width, height } = el.getBoundingClientRect();
      const { left, bottom, top } = target.getBoundingClientRect();
      const below = bottom + MARGIN + height < window.innerHeight;
      el.style.left = `${Math.max(MARGIN, Math.min(left, window.innerWidth - width - MARGIN))}px`;
      el.style.top = `${below ? bottom + MARGIN : top - MARGIN - height}px`;
    }
  };
  const onOver = (e: Event) => {
    const target = (e.target as Element).closest<HTMLElement>("[data-hint]");
    if (target === owner) {
      return;
    }
    const warm = shown() !== null || performance.now() - hiddenAt < WARM;
    hide();
    if (target) {
      owner = target;
      timer = window.setTimeout(() => show(target), warm ? 0 : DELAY);
    }
  };
  const onFocus = (e: FocusEvent) => {
    if ((e.target as Element).matches(":focus-visible")) {
      onOver(e);
    }
  };
  onSettled(() => {
    const events = [
      ["pointerover", onOver],
      ["focusin", onFocus],
      ["focusout", hide],
      ["pointerdown", hide],
      ["keydown", hide],
      ["wheel", hide],
    ] as const;
    for (const [name, listener] of events) {
      document.addEventListener(name, listener as EventListener, { capture: true, passive: true });
    }
    return () => {
      clearTimeout(timer);
      for (const [name, listener] of events) {
        document.removeEventListener(name, listener as EventListener, { capture: true });
      }
    };
  });
  return (
    <Show when={shown()}>
      {(hint) => (
        <Portal>
          <div class={s.hint} role="tooltip" ref={el}>
            {hint().text}
            <Show when={hint().keys}>{(keys) => <Kbd keys={keys()} />}</Show>
          </div>
        </Portal>
      )}
    </Show>
  );
}
