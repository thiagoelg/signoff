import { type JSX, Show } from "solid-js";
import { Kbd } from "../action/kbd";
import { Count } from "../display/badge";
import s from "./tabs.module.css";

/** A bar with tabs on the left. `end` holds what belongs to the open tab. */
export function TabBar(props: { label: string; tabs: JSX.Element; end?: JSX.Element }) {
  return (
    <div class={s.bar}>
      <div class={s.tabs} role="tablist" aria-label={props.label}>
        {props.tabs}
      </div>
      <span class="spacer" />
      {props.end}
    </div>
  );
}

interface TabProps {
  active: boolean;
  count?: number;
  /** The shortcut that opens the tab. It is hidden while the tab is open. */
  keys?: string;
  onClick: () => void;
  children: JSX.Element;
}

export function Tab(props: TabProps) {
  return (
    <button
      type="button"
      role="tab"
      class={s.tab}
      aria-selected={props.active}
      onClick={() => props.onClick()}
    >
      {props.children}
      <Show when={props.count}>{(n) => <Count value={n()} />}</Show>
      <Show when={!props.active && props.keys}>{(keys) => <Kbd keys={keys()} />}</Show>
    </button>
  );
}
