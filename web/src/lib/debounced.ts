import { type Accessor, createEffect, createSignal } from "solid-js";

/** Follows a text once it has not changed for `delay` milliseconds. Starts empty. */
export function createDebounced(text: Accessor<string>, delay: number): Accessor<string> {
  const [settled, setSettled] = createSignal("");
  createEffect(text, (value) => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  });
  return settled;
}
