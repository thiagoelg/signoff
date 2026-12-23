import type { JSX } from "@solidjs/web";
import s from "./timeline.module.css";

/** Events in the order they happened, joined by a line on the left. */
export function Timeline(props: { label: string; children: JSX.Element }) {
  return <section aria-label={props.label}>{props.children}</section>;
}

/** One event. `mark` sits on the line: a picture of a person, or a dot. */
export function TimelineItem(props: { mark: JSX.Element; dense?: boolean; children: JSX.Element }) {
  return (
    <div class={[s.item, { [s.dense]: props.dense }]}>
      <span class={s.mark}>{props.mark}</span>
      <div class={s.content}>{props.children}</div>
    </div>
  );
}

/** The mark of a commit. The newest one stands out. */
export function CommitDot(props: { latest?: boolean }) {
  return <span class={[s.dot, { [s.latest]: props.latest }]} />;
}
