import { For, Show } from "solid-js";
import { currentSettings } from "~/state";
import { Composer, IconButton, Tag } from "~/ui";
import type { OpenComposer, ReviewStore } from "../store";
import { previewOf } from "./comment";
import s from "./draft.module.css";
import { splitFences } from "./drafts";

/** A comment that only the user sees until the review is finished. */
export function DraftCard(props: { store: ReviewStore; id: string }) {
  const placed = () => props.store.placed().find((p) => p.draft.id === props.id);
  return (
    <Show when={placed()}>
      {(p) => {
        const edit = () => props.store.editDraft(p().draft);
        return (
          <section class={s.card} aria-label="Draft">
            <header class={s.head}>
              <Tag tone="new">{p().draft.agent ? `Drafted by ${p().draft.agent}` : "Draft"}</Tag>
              <Show when={p().lost}>
                <Tag tone="bad">The code is gone, so this goes to the file</Tag>
              </Show>
              <Show
                when={!p().lost && !p().draft.fileLevel && p().startLine > 0 && p().startLine !== p().line}
              >
                <span class="small soft">
                  Lines {p().startLine}–{p().line}
                </span>
              </Show>
              <Show when={!p().lost && p().line !== p().draft.line}>
                <span class="small soft">Moved from line {p().draft.line}</span>
              </Show>
              <span class="spacer" />
              <IconButton icon="edit" size="small" label="Edit the draft" keys="Enter" onClick={edit} />
              <IconButton
                icon="trash"
                size="small"
                label="Delete the draft"
                keys="Delete"
                onClick={() => props.store.deleteDraft(p().draft)}
              />
            </header>
            <div class={s.body} role="note" onDblClick={edit}>
              <For each={splitFences(p().draft.body)}>
                {(part) => (
                  <Show when={part.language !== undefined} fallback={part.text}>
                    <pre style={{ "tab-size": currentSettings().tabSize }}>{part.text}</pre>
                  </Show>
                )}
              </For>
            </div>
          </section>
        );
      }}
    </Show>
  );
}

function describeTarget({ target: t, fileLevel }: OpenComposer): string {
  if (fileLevel) {
    return "Whole file";
  }
  const lines =
    t.startLine > 0 && t.startLine !== t.line ? `Lines ${t.startLine}–${t.line}` : `Line ${t.line}`;
  return t.side === "LEFT" ? `${lines} of the old version` : lines;
}

/** Writes a comment for the lines above it. */
export function LineComposer(props: { store: ReviewStore; composer: OpenComposer }) {
  const { composer } = props;
  const insert = () => {
    const code = composer.fileLevel ? undefined : props.store.suggestionFor(composer.target);
    return (
      code && {
        label: "Suggest a change",
        title: "Insert the commented code to edit it. The author can apply it with one click.",
        text: code.text,
        select: code.code,
      }
    );
  };
  return (
    <section class={`${s.card} ${s.compose}`} data-composer={composer.key}>
      <p class="small soft">{describeTarget(composer)}</p>
      <Composer
        initial={composer.initial}
        select={composer.select}
        placeholder="Only you see drafts until you finish the review"
        autofocus
        people={props.store.people()}
        preview={previewOf(props.store)}
        insert={insert()}
        saved={composer.saved}
        onCancel={() => props.store.closeComposer(composer.key)}
        onRestore={(text) => props.store.restoreComposer(composer, text)}
        primary={{
          label: composer.draft ? "Save draft" : "Add to review",
          run: (body) => props.store.saveDraft(composer, body),
        }}
        secondary={{ label: "Comment now", run: (body) => props.store.commentNow(composer, body) }}
      />
    </section>
  );
}
