import type { JSX } from "@solidjs/web";
import s from "./timeline.module.css";

/** Events in the order they happened, joined by a line on the left. */
export function Timeline(props: { label: string; children: JSX.Element }) {
  return <section aria-label={props.label}>{props.children}</section>;
}

interface ItemProps {
  /** Sits on the line: a picture of a person, or a dot. */
  mark: JSX.Element;
  /** One of many small events, such as a commit. */
  dense?: boolean;
  /** The event starts with the bar of a card, so the mark moves down to its middle. */
  card?: boolean;
  children: JSX.Element;
}

export function TimelineItem(props: ItemProps) {
  return (
    <div class={[s.item, { [s.dense]: props.dense, [s.card]: props.card }]}>
      <span class={s.mark}>{props.mark}</span>
      <div class={s.content}>{props.children}</div>
    </div>
  );
}

/** The mark of a commit. The newest one stands out. */
export function CommitDot(props: { latest?: boolean }) {
  return <span class={[s.dot, { [s.latest]: props.latest }]} />;
}
