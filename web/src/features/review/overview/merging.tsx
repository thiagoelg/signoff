import { createMemo, createSignal, For, Show } from "solid-js";
import { Button, Fact, IconButton, Kbd, OnBack, openMenu, type Status, StatusIcon } from "~/ui";
import type { ReviewStore } from "../store";
import { type MergeState, mergeConditions, mergeState } from "./merge-conditions";
import s from "./merging.module.css";

const METHOD: Record<string, string> = {
  squash: "Squash and merge",
  merge: "Merge",
  rebase: "Rebase and merge",
};

export const MERGE_STATE: Record<MergeState, [Status, string]> = {
  merged: ["ok", "Merged"],
  closed: ["none", "Closed"],
  draft: ["wait", "Still a draft"],
  blocked: ["bad", "Merging is blocked"],
  checking: ["wait", "GitHub is still checking"],
  ready: ["ok", "Ready to merge"],
};

/** Says what keeps the pull request from being merged, and merges it. */
export function Merging(props: { store: ReviewStore }) {
  const pr = () => props.store.pull()!;
  const [confirming, setConfirming] = createSignal<string>();
  const state = createMemo(() => mergeState(pr()));
  const conditions = createMemo(() => mergeConditions(pr(), props.store.unresolved().length));
  const open = () => pr().state === "OPEN";
  const canBypass = () => pr().rules?.canBypass ?? false;
  const blocked = () => state() === "blocked";
  const canMerge = () => pr().mergeable !== "CONFLICTING" && !pr().draft && (!blocked() || canBypass());

  return (
    <section class={s.box} aria-label="Merging">
      <h2 class={s.title}>
        <StatusIcon status={MERGE_STATE[state()][0]} size={18} />
        {MERGE_STATE[state()][1]}
      </h2>
      <Show when={open()}>
        <For each={conditions()}>
          {(c) => (
            <Fact
              status={c.status}
              title={c.title}
              detail={c.detail}
              end={c.detail === "to resolve" ? <Kbd keys=", ." /> : undefined}
            />
          )}
        </For>
      </Show>
      <Show when={pr().viewerCanEdit && pr().state !== "MERGED"}>
        <footer class={s.actions}>
          <Show
            when={confirming()}
            fallback={
              <>
                <Show when={open() && pr().mergeMethods[0]}>
                  {(method) => (
                    <span class={s.merge}>
                      <Button
                        variant={!canMerge() ? undefined : blocked() ? "danger" : "solid"}
                        disabled={!canMerge()}
                        hint={
                          blocked() && canBypass() ? "You may merge without meeting the rules" : undefined
                        }
                        onClick={() => setConfirming(method())}
                      >
                        {METHOD[method()]}
                        {blocked() && canBypass() ? " anyway" : ""}
                      </Button>
                      <Show when={canMerge() && pr().mergeMethods.length > 1}>
                        <IconButton
                          icon="chevron"
                          framed
                          label="Merge in another way"
                          onClick={(e) => {
                            const box = e.currentTarget.getBoundingClientRect();
                            openMenu(
                              { x: box.left, y: box.bottom + 4 },
                              pr().mergeMethods.map((m) => ({
                                label: METHOD[m],
                                run: () => setConfirming(m),
                              })),
                            );
                          }}
                        />
                      </Show>
                    </span>
                  )}
                </Show>
                <span class="spacer" />
                <Show when={open()}>
                  <Button onClick={() => props.store.setDraft(!pr().draft)}>
                    {pr().draft ? "Ready for review" : "Convert to draft"}
                  </Button>
                </Show>
                <Button onClick={() => props.store.setOpen(!open())}>{open() ? "Close" : "Reopen"}</Button>
              </>
            }
          >
            {(method) => (
              <>
                <OnBack run={() => setConfirming(undefined)} />
                <span class="clip">
                  {METHOD[method()]} into <strong>{pr().baseRef}</strong>
                  {blocked() ? " without meeting the rules" : ""}?
                </span>
                <span class="spacer" />
                <Button keys="Escape" onClick={() => setConfirming(undefined)}>
                  Cancel
                </Button>
                <Button
                  variant={blocked() ? "danger" : "solid"}
                  onClick={() => {
                    void props.store.merge(method());
                    setConfirming(undefined);
                  }}
                >
                  Merge
                </Button>
              </>
            )}
          </Show>
        </footer>
      </Show>
    </section>
  );
}
