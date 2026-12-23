import type { JSX } from "solid-js";
import { type Status, StatusIcon } from "../icon/status-icon";
import s from "./badge.module.css";

export function Count(props: { value: number; strong?: boolean; hint?: string }) {
  return (
    <span class={s.count} classList={{ [s.strong]: props.strong }} title={props.hint}>
      {props.value}
    </span>
  );
}

/** A short remark such as "draft" or "generated". */
export function Tag(props: { tone?: "bad" | "new"; hint?: string; children: JSX.Element }) {
  return (
    <span class={`${s.tag} ${props.tone ? s[props.tone] : ""}`} title={props.hint}>
      {props.children}
    </span>
  );
}

/** A label from GitHub. The square has the color that the label has there. */
export function Label(props: { name: string; color: string }) {
  return (
    <span class={s.label}>
      <span class={s.swatch} style={{ background: `#${props.color}` }} />
      {props.name}
    </span>
  );
}

/** A status in words, after its icon. */
export function StatusText(props: { status: Status; hint?: string; children: JSX.Element }) {
  return (
    <span class={`${s.status} ${s[props.status] ?? ""}`} title={props.hint}>
      <StatusIcon status={props.status} size={12} />
      {props.children}
    </span>
  );
}
