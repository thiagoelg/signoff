import { For } from "solid-js";
import { keyLabels } from "~/lib/keys";
import s from "./kbd.module.css";

/** Prints a shortcut such as "mod+k" or "g h" on key caps. */
export function Kbd(props: { keys: string }) {
  return (
    <span class={s.keys}>
      <For each={keyLabels(props.keys)}>{(k) => <kbd class={s.key}>{k}</kbd>}</For>
    </span>
  );
}
