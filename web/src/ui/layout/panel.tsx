import { type JSX, Show } from "solid-js";
import s from "./panel.module.css";

interface Props {
  label: string;
  /** Steps back behind the panel with the main content. */
  quiet?: boolean;
  /** Takes the free space, instead of the height of the content. */
  fill?: boolean;
  children: JSX.Element;
}

export function Panel(props: Props) {
  return (
    <section
      class={s.panel}
      classList={{ [s.quiet]: props.quiet, [s.fill]: props.fill }}
      aria-label={props.label}
    >
      {props.children}
    </section>
  );
}

/** The bar with the title of a panel. `end` goes to the right. */
export function PanelHead(props: { end?: JSX.Element; children: JSX.Element }) {
  return (
    <header class={s.head}>
      {props.children}
      <Show when={props.end}>
        <span class="spacer" />
        {props.end}
      </Show>
    </header>
  );
}
