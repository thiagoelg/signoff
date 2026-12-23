import { createMemo, Show } from "solid-js";
import { boot } from "~/state";
import { StatusBar, StatusText, Tag } from "~/ui";
import { shownColumns, shownPulls, TO_REVIEW_COLUMN } from "./store";

const HINTS = [
  ["h j k l", "select"],
  ["Enter", "open"],
  ["J K", "prioritize"],
  ["m", "move to a column"],
  ["?", "all keys"],
] as const;

const FAILED = new Set(["FAILURE", "ERROR"]);

export function BoardFooter() {
  const toReview = () => shownColumns().find((c) => c.id === TO_REVIEW_COLUMN)?.total ?? 0;
  const open = createMemo(() => shownPulls().filter((p) => p.state === "OPEN"));
  const changed = () => open().filter((p) => p.changedSinceMyReview).length;
  const failed = () => open().filter((p) => FAILED.has(p.checkState)).length;
  return (
    <StatusBar hints={HINTS}>
      <Show when={toReview()}>{(n) => <strong>{n()} to review</strong>}</Show>
      <Show when={changed()}>{(n) => <StatusText status="new">{n()} with new commits</StatusText>}</Show>
      <Show when={failed()}>{(n) => <StatusText status="bad">{n()} with failed checks</StatusText>}</Show>
      <Show when={boot()?.readOnly}>
        <Tag hint="Nothing is sent to GitHub">Read-only</Tag>
      </Show>
    </StatusBar>
  );
}
