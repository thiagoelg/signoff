import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import { Icon, type IconName } from "../icon/icon";
import s from "./button.module.css";
import { Kbd } from "./kbd";

interface Shared {
  /** The shortcut that does the same, such as "mod+Enter". */
  keys?: string;
  size?: "small";
  pressed?: boolean;
  disabled?: boolean;
  onClick?: (e: MouseEvent & { currentTarget: HTMLButtonElement }) => void;
}

interface ButtonProps extends Shared {
  /** "main" is the one action a screen is about, and "solid" the next step inside of a box. */
  variant?: "main" | "solid" | "danger";
  type?: "submit";
  icon?: IconName;
  /** Shows that the button opens a menu. */
  menu?: boolean;
  /** Explains the button when the pointer rests on it. */
  hint?: string;
  children: JSX.Element;
}

export function Button(props: ButtonProps) {
  return (
    <button
      type={props.type ?? "button"}
      class={[s.button, { [s[props.variant ?? "plain"]]: true, [s.small]: props.size === "small" }]}
      aria-pressed={props.pressed === undefined ? undefined : `${props.pressed}`}
      disabled={props.disabled}
      data-hint={props.hint}
      onClick={(e) => props.onClick?.(e)}
    >
      <Show when={props.icon}>{(name) => <Icon name={name()} size={13} />}</Show>
      {props.children}
      <Show when={props.keys}>{(keys) => <Kbd keys={keys()} />}</Show>
      <Show when={props.menu}>
        <Icon name="chevron" size={12} />
      </Show>
    </button>
  );
}

/** A key cap that can also be clicked, for places where the key says enough. */
export function KeyButton(props: { keys: string; label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      class={s.cap}
      aria-label={props.label}
      data-hint={props.label}
      onClick={() => props.onClick()}
    >
      <Kbd keys={props.keys} />
    </button>
  );
}

interface IconButtonProps extends Shared {
  icon: IconName;
  /** Names the button. The pointer shows it together with the shortcut. */
  label: string;
  /** Draws a border, for buttons next to others that have one. */
  framed?: boolean;
}

export function IconButton(props: IconButtonProps) {
  return (
    <button
      type="button"
      class={[
        props.framed ? s.button : s.bare,
        { [s.icon]: true, [s.small]: props.size === "small", [s.plain]: props.framed },
      ]}
      aria-label={props.label}
      aria-pressed={props.pressed === undefined ? undefined : `${props.pressed}`}
      disabled={props.disabled}
      data-hint={props.label}
      data-keys={props.keys}
      onClick={(e) => props.onClick?.(e)}
    >
      <Icon name={props.icon} size={props.framed || props.size === "small" ? 14 : 15} />
    </button>
  );
}
