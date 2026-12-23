import { createEffect, createResource, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import type { Column } from "~/api";
import { searchEverywhere } from "~/state";
import { Button, Dialog, Field } from "~/ui";
import s from "./column-dialog.module.css";
import { daysOfMerged, withDaysOfMerged } from "./columns";
import { defaultColumns, saveColumn } from "./store";

const COUNT_DELAY = 400;
const PAGE = 50;

const IDEAS = [
  { title: "Mentions me", query: "is:open mentions:@me archived:false sort:updated-desc" },
  { title: "My drafts", query: "is:open draft:true author:@me archived:false sort:updated-desc" },
  { title: "Failing checks", query: "is:open author:@me status:failure archived:false sort:updated-desc" },
  { title: "One repository", query: "is:open repo:owner/name sort:updated-desc" },
];

export function ColumnDialog(props: { column?: Column; onSaved: (id: string) => void; onClose: () => void }) {
  let first!: HTMLInputElement;
  const [title, setTitle] = createSignal(props.column?.title ?? "");
  const [query, setQuery] = createSignal(props.column?.query ?? "");
  const [counted, setCounted] = createSignal("");
  onMount(() => first.focus());
  createEffect(() => {
    const text = query().trim();
    const timer = setTimeout(() => setCounted(text), COUNT_DELAY);
    onCleanup(() => clearTimeout(timer));
  });
  const [count] = createResource(counted, async (text) => {
    const n = (await searchEverywhere(text, new AbortController().signal)).length;
    return n === 0
      ? "Finds nothing right now."
      : n === 1
        ? "Finds 1 pull request."
        : `Finds ${n >= PAGE ? "50 or more" : n} pull requests.`;
  });
  const hint = () => {
    if (!query().trim()) {
      return "Without a search, the column holds only the cards you put in it.";
    }
    if (count.loading || counted() !== query().trim()) {
      return "Searching…";
    }
    return count.error ? "GitHub did not accept this search." : (count.latest ?? "");
  };
  const ideas = () => [...defaultColumns().filter((c) => c.query), ...IDEAS];
  const save = () => {
    if (!title().trim()) {
      return;
    }
    const id = props.column?.id ?? crypto.randomUUID();
    saveColumn({ cards: [], ...props.column, id, title: title().trim(), query: query().trim() });
    props.onSaved(id);
    props.onClose();
  };
  const saveOnEnter = (e: KeyboardEvent) => {
    if (e.key === "Enter" && !e.isComposing) {
      e.preventDefault();
      save();
    }
  };
  return (
    <Dialog
      label={props.column ? "Edit the column" : "New column"}
      onClose={props.onClose}
      footer={
        <>
          <span class="spacer" />
          <Button keys="Escape" onClick={props.onClose}>
            Cancel
          </Button>
          <Button variant="solid" keys="Enter" disabled={!title().trim()} onClick={save}>
            {props.column ? "Save" : "Add the column"}
          </Button>
        </>
      }
    >
      <Field label="Name" stacked>
        <input
          ref={first}
          type="text"
          value={title()}
          placeholder="Waiting for the backend"
          onInput={(e) => setTitle(e.currentTarget.value)}
          onKeyDown={saveOnEnter}
        />
      </Field>
      <Field
        label={
          <>
            Fill it with a GitHub search <small>optional</small>
          </>
        }
        hint={hint()}
        stacked
      >
        <input
          type="text"
          class="mono"
          value={query()}
          placeholder="is:open repo:owner/name label:bug"
          spellcheck={false}
          onInput={(e) => setQuery(e.currentTarget.value)}
          onKeyDown={saveOnEnter}
        />
      </Field>
      <Show when={daysOfMerged(query()) !== undefined}>
        <label class="row">
          Show what was merged in the last
          <input
            type="number"
            class={s.days}
            min={1}
            max={365}
            value={daysOfMerged(query())}
            onInput={(e) => {
              const days = e.currentTarget.valueAsNumber;
              if (days >= 1) {
                setQuery(withDaysOfMerged(query(), Math.floor(days)));
              }
            }}
            onKeyDown={saveOnEnter}
          />
          days
        </label>
      </Show>
      <Show when={!props.column}>
        <div class={s.ideas}>
          <For each={ideas()}>
            {(idea) => (
              <Button
                size="small"
                onClick={() => {
                  setTitle(idea.title);
                  setQuery(idea.query);
                }}
              >
                {idea.title}
              </Button>
            )}
          </For>
        </div>
      </Show>
    </Dialog>
  );
}
