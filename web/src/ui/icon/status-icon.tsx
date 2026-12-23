import type { JSX } from "@solidjs/web";
import { Match, Show, Switch } from "solid-js";
import s from "./icon.module.css";

/** How something is going. "asks" is a request for changes, and "said" a comment without a verdict. */
export type Status = "ok" | "bad" | "asks" | "said" | "wait" | "new" | "none";

const LABEL: Record<Status, string> = {
  ok: "Done",
  bad: "Failed",
  asks: "Changes requested",
  said: "Commented",
  wait: "Waiting",
  new: "New",
  none: "No result",
};

/** Every status has a shape of its own, so that the color is never the only difference. */
export function StatusIcon(props: { status: Status; size?: number; label?: string }): JSX.Element {
  return (
    <svg
      class={s.status}
      viewBox="0 0 16 16"
      width={props.size ?? 14}
      height={props.size ?? 14}
      role="img"
      aria-label={props.label ?? LABEL[props.status]}
    >
      <Switch>
        <Match when={props.status === "ok"}>
          <path class={s.ok} d="M3 8.5l3.3 3.3L13 4.8" />
        </Match>
        <Match when={props.status === "bad"}>
          <circle class={s.badShape} cx="8" cy="8" r="7" />
          <path class={s.onBad} d="M5.4 5.4l5.2 5.2M10.6 5.4l-5.2 5.2" />
        </Match>
        <Match when={props.status === "asks"}>
          <path class={s.badShape} d="M1.5 2h13v9.5h-6L5 14.8v-3.3H1.5z" />
          <path class={s.onBad} d="M8 4.4v2.7M8 9.3v.1" />
        </Match>
        <Match when={props.status === "said"}>
          <path class={s.quiet} d="M2 2.7h12V11H8.3l-3.1 2.8V11H2zM5 6.8h6" />
        </Match>
        <Match when={props.status === "wait"}>
          <path class={s.quiet} d="M8 2a6 6 0 100 12A6 6 0 008 2zM8 4.9V8l2 1.5" />
        </Match>
        <Match when={props.status === "new"}>
          <circle class={s.newShape} cx="8" cy="8" r="4" />
        </Match>
        <Match when={props.status === "none"}>
          <path class={s.quiet} d="M4 8h8" />
        </Match>
      </Switch>
    </svg>
  );
}

const CHECKS: Record<string, [Status, string]> = {
  SUCCESS: ["ok", "Checks passed"],
  FAILURE: ["bad", "Checks failed"],
  ERROR: ["bad", "Checks failed"],
  PENDING: ["wait", "Checks are running"],
  EXPECTED: ["wait", "Checks are running"],
};

/** How the checks of a pull request are going, or nothing when it has none. */
export function CheckIcon(props: { state: string }) {
  return (
    <Show when={CHECKS[props.state]}>
      {(check) => <StatusIcon status={check()[0]} label={check()[1]} size={13} />}
    </Show>
  );
}
