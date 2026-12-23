import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import s from "./form.module.css";

interface Props {
  label: JSX.Element;
  hint?: JSX.Element;
  /** Puts the control on a line of its own, where it takes the full width. */
  stacked?: boolean;
  children: JSX.Element;
}

export function Field(props: Props) {
  return (
    // biome-ignore lint/a11y/noLabelWithoutControl: the control is passed as a child
    <label class={props.stacked ? s.stacked : s.field}>
      <span class={s.name}>
        {props.label}
        <Show when={!props.stacked && props.hint}>
          <small>{props.hint}</small>
        </Show>
      </span>
      {props.children}
      <Show when={props.stacked && props.hint}>
        <small>{props.hint}</small>
      </Show>
    </label>
  );
}

/** A choice in a box: a checkbox or a radio button with a title and an explanation. */
export function Choice(props: {
  control: JSX.Element;
  title: JSX.Element;
  hint: JSX.Element;
  chosen?: boolean;
  disabled?: boolean;
  end?: JSX.Element;
}) {
  return (
    // biome-ignore lint/a11y/noLabelWithoutControl: the control is passed as a prop
    <label class={[s.choice, { [s.chosen]: props.chosen, [s.disabled]: props.disabled }]}>
      {props.control}
      <span class={s.name}>
        <strong>{props.title}</strong>
        <small>{props.hint}</small>
      </span>
      {props.end}
    </label>
  );
}
