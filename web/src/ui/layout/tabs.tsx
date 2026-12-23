import type { JSX } from "@solidjs/web";
import { Show } from "solid-js";
import { KeyButton } from "../action/button";
import { Count } from "../display/badge";
import s from "./tabs.module.css";

interface TabBarProps {
  label: string;
  tabs: JSX.Element;
  /** The shortcut that opens the next tab. */
  nextKey: string;
  onNext: () => void;
  /** Goes to the right, for what belongs to the open tab. */
  end?: JSX.Element;
}

export function TabBar(props: TabBarProps) {
  return (
    <div class={s.bar}>
      <div class={s.tabs} role="tablist" aria-label={props.label}>
        {props.tabs}
      </div>
      <KeyButton keys={props.nextKey} label="Next tab" onClick={props.onNext} />
      <span class="spacer" />
      {props.end}
    </div>
  );
}

interface TabProps {
  active: boolean;
  count?: number;
  /** Fits into a bar inside of a panel. */
  size?: "small";
  /** Shown together with the shortcut when the pointer rests on the tab. */
  hint?: string;
  keys?: string;
  onClick: () => void;
  children: JSX.Element;
}

export function Tab(props: TabProps) {
  return (
    <button
      type="button"
      role="tab"
      class={[s.tab, { [s.small]: props.size === "small" }]}
      aria-selected={`${props.active}`}
      data-hint={props.hint}
      data-keys={props.keys}
      onClick={() => props.onClick()}
    >
      {props.children}
      <Show when={props.count}>{(n) => <Count value={n()} />}</Show>
    </button>
  );
}
