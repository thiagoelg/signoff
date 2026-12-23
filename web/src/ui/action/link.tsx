import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import { Icon, type IconName } from "../icon/icon";
import { Kbd } from "./kbd";
import s from "./link.module.css";

interface Props {
  /** An address outside of the app. Without one, `onClick` moves inside of it. */
  href?: string;
  /** Shows the text as code, such as for a file. */
  code?: boolean;
  hint?: string;
  onClick?: () => void;
  children: JSX.Element;
}

/** Text that leads somewhere. An action is a button instead. */
export function Link(props: Props) {
  const look = () => ({ class: [s.link, { mono: props.code }] });
  return (
    <Show
      when={props.href}
      fallback={
        <button type="button" {...look()} title={props.hint} onClick={() => props.onClick?.()}>
          {props.children}
        </button>
      }
    >
      <a {...look()} href={props.href} target="_blank" rel="noopener" title={props.hint}>
        {props.children}
      </a>
    </Show>
  );
}

/** A link in a bar, with an icon and its shortcut. */
export function BarLink(props: { href: string; icon: IconName; keys: string; children: JSX.Element }) {
  return (
    <a class={s.bar} href={props.href} target="_blank" rel="noopener">
      <Icon name={props.icon} size={13} />
      {props.children}
      <Kbd keys={props.keys} />
    </a>
  );
}

/** Turns an element that was not made by a component into a link. */
export const linkClass = s.link;
