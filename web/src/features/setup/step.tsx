import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import { StatusIcon } from "~/ui";
import s from "./setup.module.css";

/** One thing the user needs. It shows what to do about it only when it is its turn. */
export function Step(props: { title: string; done: boolean; current: boolean; children: JSX.Element }) {
  return (
    <li class={[s.step, { [s.current]: props.current }]} aria-current={props.current ? "step" : undefined}>
      <div class={s.name}>
        <StatusIcon status={props.done ? "ok" : props.current ? "new" : "none"} />
        <strong>{props.title}</strong>
      </div>
      <Show when={props.current}>
        <div class={s.content}>{props.children}</div>
      </Show>
    </li>
  );
}
