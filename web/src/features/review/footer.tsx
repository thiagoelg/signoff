import { createMemo, Show } from "solid-js";
import { boot } from "~/state";
import { LineCount, type Status, StatusBar, StatusText, Tag } from "~/ui";
import type { Navigator } from "./navigator";
import { mergeState } from "./overview/merge-conditions";
import { MERGE_STATE } from "./overview/merging";
import type { ReviewStore } from "./store";

/** What the code index is busy with. There is nothing to say once it is ready. */
const INDEX_STATE: Record<string, [Status, string]> = {
  fetching: ["wait", "Fetching code…"],
  mirrored: ["wait", "Reading code…"],
  indexing: ["wait", "Indexing code…"],
  failed: ["bad", "Code navigation failed"],
};

const OVERVIEW_HINTS = [
  ["a", "approve"],
  ["A", "request changes"],
  [", .", "threads"],
  ["1", "all changes"],
  ["?", "all keys"],
] as const;
const FILES_HINTS = [
  ["j k", "line"],
  ["n p", "change"],
  ["[ ]", "file"],
  ["c", "comment"],
  ["s", "suggest"],
  ["d", "definition"],
  ["?", "all keys"],
] as const;

/** How many commits came after the last review of the user, if that commit still exists. */
function newCommits(store: ReviewStore): number | undefined {
  const pr = store.pull();
  if (!pr || !store.canShowSince()) {
    return 0;
  }
  const seen = pr.commits.findIndex((c) => c.sha === pr.lastReviewedSha);
  return seen < 0 ? undefined : pr.commits.length - 1 - seen;
}

export function Footer(props: { store: ReviewStore; nav: Navigator }) {
  const fresh = createMemo(() => newCommits(props.store));
  const files = () => props.store.diff()?.files ?? [];
  const sum = (key: "additions" | "deletions") => files().reduce((n, f) => n + f[key], 0);
  return (
    <StatusBar hints={props.nav.page() === "overview" ? OVERVIEW_HINTS : FILES_HINTS}>
      <Show when={props.store.pull()}>
        {(pr) => {
          const state = () => MERGE_STATE[mergeState(pr())];
          return <StatusText status={state()[0]}>{state()[1]}</StatusText>;
        }}
      </Show>
      <Show when={fresh() !== 0}>
        <StatusText status="new">
          {fresh() === undefined ? "New commits" : `${fresh()} new commit${fresh() === 1 ? "" : "s"}`}
        </StatusText>
      </Show>
      <LineCount added={sum("additions")} removed={sum("deletions")} />
      <Show when={boot()?.readOnly}>
        <Tag hint="Nothing is sent to GitHub">Read-only</Tag>
      </Show>
      <Show when={INDEX_STATE[props.store.repo()?.state ?? ""]}>
        {(state) => (
          <StatusText status={state()[0]} hint={props.store.repo()?.error}>
            {state()[1]}
          </StatusText>
        )}
      </Show>
    </StatusBar>
  );
}
