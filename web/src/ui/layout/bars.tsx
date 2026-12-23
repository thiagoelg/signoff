import type { JSX } from "@solidjs/web";
import { For, Show } from "solid-js";
import { Kbd } from "../action/kbd";
import s from "./bars.module.css";

/** The bar at the bottom of a page, with the most useful shortcuts on the right. */
export function StatusBar(props: {
  hints: readonly (readonly [keys: string, what: string])[];
  children: JSX.Element;
}) {
  return (
    <footer class={s.status}>
      {props.children}
      <span class={s.hints}>
        <For each={props.hints}>
          {([keys, what]) => (
            <span class={s.hint}>
              <Kbd keys={keys} />
              {what}
            </span>
          )}
        </For>
      </span>
    </footer>
  );
}

/** A message across the page that stays until its cause is gone. */
export function Banner(props: { bad?: boolean; action?: JSX.Element; children: JSX.Element }) {
  return (
    <div class={[s.banner, { [s.bad]: props.bad }]} role="status">
      <span class="clip">{props.children}</span>
      <Show when={props.action}>{props.action}</Show>
    </div>
  );
}

/** Runs along the top of the window while something loads. */
export function BusyLine(props: { busy: boolean }) {
  return <div class={[s.busy, { [s.on]: props.busy }]} />;
}

/** How much of something is done, as a thin line. */
export function ProgressLine(props: { done: number; total: number }) {
  return (
    <div class={s.progress}>
      <span style={{ width: `${props.total ? (props.done / props.total) * 100 : 0}%` }} />
    </div>
  );
}
