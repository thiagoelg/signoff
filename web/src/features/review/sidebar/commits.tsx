import { createMemo, For, Show } from "solid-js";
import { Age, CodeName, CommitDot, Kbd, KeyButton, Panel, PanelHead, StatusIcon } from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";
import s from "./commits.module.css";

/** The commits with the newest first. A click shows only what one of them changed. */
export function Commits(props: { store: ReviewStore; nav: Navigator }) {
  const commits = createMemo(() => {
    const all = props.store.pull()?.commits ?? [];
    return all.map((commit, index) => ({ commit, index })).reverse();
  });
  const isShown = (index: number) => {
    const r = props.store.range();
    return r.kind === "commits" && index >= r.from && index <= r.to;
  };
  const isSince = () => props.store.range().kind === "since";
  return (
    <Panel label="Commits" quiet>
      <PanelHead
        end={
          <>
            <KeyButton keys="{" label="Previous commit" onClick={() => props.nav.stepCommit(-1)} />
            <KeyButton keys="}" label="Next commit" onClick={() => props.nav.stepCommit(1)} />
          </>
        }
      >
        {commits().length} commit{commits().length === 1 ? "" : "s"}
      </PanelHead>
      <Show when={props.store.canShowSince()}>
        <button
          type="button"
          class={s.since}
          aria-pressed={`${isSince()}`}
          onClick={() => props.nav.showRange({ kind: isSince() ? "all" : "since" })}
        >
          <StatusIcon status="new" size={12} />
          <span class="clip">New since your review</span>
          <span class="spacer" />
          <Kbd keys="2" />
        </button>
      </Show>
      <div class={s.list}>
        <For each={commits()}>
          {({ commit, index }) => (
            <button
              type="button"
              class={s.commit}
              aria-pressed={`${isShown(index)}`}
              title={commit.headline}
              onClick={() =>
                props.nav.showRange(
                  isShown(index) ? { kind: "all" } : { kind: "commits", from: index, to: index },
                )
              }
            >
              <CommitDot latest={index === commits().length - 1} />
              <span class="clip">{commit.headline}</span>
              <span class="spacer" />
              <Age at={commit.date} />
            </button>
          )}
        </For>
        <div class={s.base}>
          <span class={s.start} />
          <CodeName text={props.store.pull()?.baseRef ?? ""} />
        </div>
      </div>
    </Panel>
  );
}
