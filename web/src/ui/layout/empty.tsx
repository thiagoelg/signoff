import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import s from "./empty.module.css";

/** Fills an area that has nothing to show, and says why. */
export function Empty(props: { title: string; children?: JSX.Element }) {
  return (
    <div class={s.empty}>
      <h2>{props.title}</h2>
      <Show when={props.children}>{props.children}</Show>
    </div>
  );
}
