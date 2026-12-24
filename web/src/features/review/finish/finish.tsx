import { createSignal, For, Show, untrack } from "solid-js";
import type { ReviewEvent } from "~/api";
import { isMac } from "~/lib/keys";
import { reviewQueue } from "~/state";
import { Button, Choice, Composer, Dialog, IconButton, Kbd, type Status, StatusIcon, Tag } from "~/ui";
import type { ReviewStore } from "../store";
import { previewOf } from "../thread/comment";
import s from "./finish.module.css";

const CHOICES: { event: ReviewEvent; status: Status; label: string; hint: string }[] = [
  { event: "COMMENT", status: "said", label: "Comment", hint: "Send feedback without a verdict" },
  { event: "APPROVE", status: "ok", label: "Approve", hint: "It can be merged" },
  {
    event: "REQUEST_CHANGES",
    status: "asks",
    label: "Request changes",
    hint: "Something has to change first",
  },
];

interface Props {
  store: ReviewStore;
  event: ReviewEvent;
  onDraft: (id: string) => void;
  onDone: (next: boolean) => void;
  onClose: () => void;
}

export function FinishDialog(props: Props) {
  const own = () => props.store.pull()?.viewerIsAuthor ?? false;
  const [event, setEvent] = createSignal<ReviewEvent>(untrack(() => (own() ? "COMMENT" : props.event)));
  const drafts = () => props.store.placed();
  const canSend = () =>
    event() === "APPROVE" || drafts().length > 0 || props.store.reviewDraft().body.trim() !== "";
  const unviewed = () => (props.store.whole()?.files.length ?? 0) - props.store.viewed().size;

  const send = async (next: boolean) => {
    if (
      canSend() &&
      !props.store.busy() &&
      (await props.store.submit(event(), props.store.reviewDraft().body.trim()))
    ) {
      props.onDone(next);
    }
  };
  const onKey = (e: KeyboardEvent) => {
    const choice = CHOICES[Number(e.key) - 1];
    if (e.altKey && choice && !own()) {
      e.preventDefault();
      setEvent(choice.event);
    } else if ((isMac ? e.metaKey : e.ctrlKey) && e.key === "Enter") {
      e.preventDefault();
      e.stopPropagation();
      void send(e.shiftKey);
    }
  };
  // The words stay the same while the user types a summary.
  const title = untrack(() => (props.store.reviewStarted() ? "Finish the review" : "Add a review"));
  const label = () => CHOICES.find((c) => c.event === event())!.label;
  return (
    <Dialog
      label={title}
      size="wide"
      onClose={props.onClose}
      footer={
        <>
          <Show when={unviewed() > 0}>
            <span>{unviewed()} files not marked as viewed</span>
          </Show>
          <span class="spacer" />
          <Show when={reviewQueue().length > 1}>
            <Button
              keys="mod+shift+Enter"
              disabled={!canSend() || props.store.busy()}
              onClick={() => send(true)}
            >
              Submit and open the next
            </Button>
          </Show>
          <Button
            variant="main"
            keys="mod+Enter"
            disabled={!canSend() || props.store.busy()}
            onClick={() => send(false)}
          >
            {props.store.busy() ? "Submitting…" : label()}
          </Button>
        </>
      }
    >
      <div class={s.form} ref={(el) => el.addEventListener("keydown", onKey, { capture: true })}>
        <div class={s.choices} role="radiogroup" aria-label="Verdict">
          <For each={CHOICES}>
            {(c, i) => {
              const impossible = () => own() && c.event !== "COMMENT";
              return (
                <Choice
                  control={
                    <input
                      type="radio"
                      name="event"
                      checked={event() === c.event}
                      disabled={impossible()}
                      onChange={() => setEvent(c.event)}
                    />
                  }
                  title={
                    <span class={s.verdict}>
                      <StatusIcon status={c.status} /> {c.label}
                    </span>
                  }
                  hint={impossible() ? "Not possible on your own pull request" : c.hint}
                  chosen={event() === c.event}
                  disabled={impossible()}
                  end={<Kbd keys={`alt+${i() + 1}`} />}
                />
              );
            }}
          </For>
        </div>
        <Composer
          initial={props.store.reviewDraft().body}
          placeholder="Summary (optional)"
          autofocus
          people={props.store.people()}
          preview={previewOf(props.store)}
          onInput={props.store.setReviewBody}
        />
        <Show when={props.store.reviewDraft().bodyAgent}>
          {(agent) => <p class="soft">Summary drafted by {agent()}. Edit it as you like.</p>}
        </Show>
        <Show when={drafts().length > 0}>
          <div>
            <h3 class={s.count}>
              {drafts().length} comment{drafts().length === 1 ? "" : "s"} will be published
            </h3>
            <ul>
              <For each={drafts()}>
                {(p) => (
                  <li class={s.draft}>
                    <button type="button" class={s.open} onClick={() => props.onDraft(p.draft.id)}>
                      <code>
                        {p.draft.path.slice(p.draft.path.lastIndexOf("/") + 1)}
                        {p.draft.fileLevel || p.lost ? "" : `:${p.line}`}
                      </code>
                      <span class="clip">{p.draft.body}</span>
                    </button>
                    <Show when={p.draft.agent}>{(agent) => <Tag tone="new">{agent()}</Tag>}</Show>
                    <Show when={p.lost}>
                      <Tag tone="bad">code is gone</Tag>
                    </Show>
                    <IconButton
                      icon="trash"
                      size="small"
                      label="Delete the draft"
                      onClick={() => props.store.deleteDraft(p.draft)}
                    />
                  </li>
                )}
              </For>
            </ul>
          </div>
        </Show>
      </div>
    </Dialog>
  );
}
