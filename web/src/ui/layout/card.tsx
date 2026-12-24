import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import s from "./card.module.css";

/** A box on a page that holds one thing, such as a comment. */
export function Card(props: { head?: JSX.Element; children: JSX.Element }) {
  return (
    <div class={s.card}>
      <Show when={props.head}>
        <div class={s.head}>{props.head}</div>
      </Show>
      <div class={s.body}>{props.children}</div>
    </div>
  );
}
