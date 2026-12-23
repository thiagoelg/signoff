import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import { Icon } from "../icon/icon";
import { type Status, StatusIcon } from "../icon/status-icon";
import s from "./fact.module.css";

interface Props {
  status: Status;
  title: JSX.Element;
  detail?: JSX.Element;
  end?: JSX.Element;
}

/** One line about something that passed, failed or is still open. What is fine steps back. */
export function Fact(props: Props) {
  const quiet = () => props.status === "ok" || props.status === "none";
  return (
    <div class={[s.fact, { [s.quiet]: quiet() }]}>
      <StatusIcon status={props.status} />
      <span class={s.title}>{props.title}</span>
      <span class={s.detail}>{props.detail}</span>
      <Show when={props.end}>{props.end}</Show>
    </div>
  );
}

/** Stands for several lines that need no attention, and shows them after a click. */
export function FactFold(props: {
  status: Status;
  title: string;
  detail: string;
  open: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      class={`${s.fact} ${s.quiet} ${s.fold}`}
      aria-expanded={`${props.open}`}
      onClick={() => props.onToggle()}
    >
      <StatusIcon status={props.status} />
      <span class={s.title}>{props.title}</span>
      <span class={`${s.detail} clip`}>{props.open ? "" : props.detail}</span>
      <Icon name="chevron" size={12} />
    </button>
  );
}
