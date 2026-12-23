import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import { Icon } from "../icon/icon";
import s from "./form.module.css";

interface Props {
  value: string;
  placeholder: string;
  icon?: boolean;
  ref?: (input: HTMLInputElement) => void;
  onInput: (text: string) => void;
  onKeyDown?: (e: KeyboardEvent & { currentTarget: HTMLInputElement }) => void;
  /** Goes after the text, such as the shortcut or a button. */
  children?: JSX.Element;
}

export function SearchField(props: Props) {
  return (
    <label class={s.search}>
      <Show when={props.icon}>
        <Icon name="search" size={13} />
      </Show>
      <input
        ref={(el) => props.ref?.(el)}
        type="text"
        value={props.value}
        placeholder={props.placeholder}
        aria-label={props.placeholder}
        spellcheck="false"
        onInput={(e) => props.onInput(e.currentTarget.value)}
        onKeyDown={(e) => props.onKeyDown?.(e)}
      />
      {props.children}
    </label>
  );
}
