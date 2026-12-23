import { createSignal, For, Show } from "solid-js";
import { Button } from "../action/button";
import s from "./toasts.module.css";

interface Toast {
  id: number;
  text: string;
  kind: "info" | "error";
  action?: { label: string; run: () => void };
}

const [toasts, setToasts] = createSignal<Toast[]>([]);
let nextId = 0;

const remove = (id: number) => setToasts((all) => all.filter((t) => t.id !== id));

export function toast(text: string, options: Partial<Omit<Toast, "id" | "text">> = {}): void {
  const id = nextId++;
  const kind = options.kind ?? "info";
  setToasts((all) =>
    [...all.filter((t) => t.action || t.text !== text), { id, text, kind, action: options.action }].slice(-4),
  );
  setTimeout(() => remove(id), kind === "error" ? 9000 : options.action ? 7000 : 3000);
}

/** Removes the offers to undo something, for when that is no longer possible. */
export function dropToastActions(): void {
  setToasts((all) => all.filter((t) => !t.action));
}

export function toastError(e: unknown): void {
  toast(e instanceof Error ? e.message : String(e), { kind: "error" });
}

export function Toasts() {
  return (
    <div class={s.toasts} role="status">
      <For each={toasts()}>
        {(t) => (
          <div class={s.toast} classList={{ [s.error]: t.kind === "error" }}>
            <span>{t.text}</span>
            <Show when={t.action}>
              {(a) => (
                <Button
                  size="small"
                  onClick={() => {
                    remove(t.id);
                    a().run();
                  }}
                >
                  {a().label}
                </Button>
              )}
            </Show>
          </div>
        )}
      </For>
    </div>
  );
}
