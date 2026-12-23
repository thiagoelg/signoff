import { createMemo, For, Show } from "solid-js";
import type { CodeAnswer, Location } from "~/api";
import { IconButton, Link, PanelHead, Tag } from "~/ui";
import s from "./result-list.module.css";

interface Props {
  title: string;
  answer: CodeAnswer;
  /** Tells whether the pull request changes a file. */
  inDiff: (path: string) => boolean;
  current?: { path: string; line: number };
  onFile: (path: string) => void;
  onOpen: (l: Location) => void;
  onOpenInDiff: (l: Location) => void;
  onClose: () => void;
}

/** Search results by file, with the files of the pull request first. */
export function ResultList(props: Props) {
  const groups = createMemo(() =>
    [...Map.groupBy(props.answer.locations, (l) => l.path)]
      .map(([path, items]) => ({ path, items, changed: props.inDiff(path) }))
      .sort((a, b) => Number(b.changed) - Number(a.changed)),
  );
  return (
    <section class={s.results} aria-label={props.title}>
      <PanelHead
        end={<IconButton icon="close" size="small" label="Close the results" onClick={props.onClose} />}
      >
        <span class="clip">{props.title}</span>
        <small class="nowrap">
          {props.answer.locations.length}
          {props.answer.truncated ? "+" : ""}, by {props.answer.provider}
        </small>
      </PanelHead>
      <div class={s.list}>
        <For each={groups()}>
          {(g) => (
            <>
              <div class={s.file}>
                <span class="clip">
                  <Link hint={g.path} onClick={() => props.onFile(g.path)}>
                    {g.path}
                  </Link>
                </span>
                <Show when={g.changed}>
                  <Tag>in this PR</Tag>
                </Show>
              </div>
              <For each={g.items}>
                {(l) => (
                  <button
                    type="button"
                    class={s.place}
                    aria-current={`${props.current?.path === l.path && props.current.line === l.line}`}
                    title="Double-click to show it in the changes"
                    onClick={() => props.onOpen(l)}
                    onDblClick={() => props.onOpenInDiff(l)}
                  >
                    <span class={s.line}>{l.line}</span>
                    <code class="clip">{l.text}</code>
                    <Show when={l.kind}>
                      <span class="spacer" />
                      <Tag>{l.kind}</Tag>
                    </Show>
                  </button>
                )}
              </For>
            </>
          )}
        </For>
      </div>
    </section>
  );
}
