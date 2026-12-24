import { createDeferred, createEffect, createMemo, createSignal, For, onSettled, Show } from "solid-js";
import type { Thread } from "~/api";
import { excerptHtml, hunkExcerptHtml } from "~/diff";
import { currentSettings } from "~/state";
import { Age, Button, Composer, IconButton, Link, StatusText } from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";
import { CommentView, isEditable, previewOf } from "./comment";
import s from "./thread.module.css";

/** What the keyboard can do with a thread that is on the screen. */
export interface ThreadHandle {
  reply(): void;
  /** Edits the user's latest comment. Returns false when there is none. */
  editLatest(): boolean;
  reveal(): void;
}

export type ThreadHandles = Map<string, ThreadHandle>;

interface Props {
  store: ReviewStore;
  nav: Navigator;
  thread: Thread;
  handles: ThreadHandles;
  selected: boolean;
}

const fileName = (path: string): string => path.slice(path.lastIndexOf("/") + 1);

const replies = (t: Thread): string => {
  const count = t.comments.length - 1;
  return count === 0 ? "" : `, ${count} ${count === 1 ? "reply" : "replies"}`;
};

function createThread(props: Props) {
  let el!: HTMLElement;
  const [unfolded, setUnfolded] = createSignal<boolean>();
  const [replying, setReplying] = createSignal(false);
  const [editing, setEditing] = createSignal<string>();
  const resolved = createMemo(() => props.thread.resolved);
  const open = () => unfolded() ?? !resolved();
  createEffect(
    resolved,
    () => {
      setUnfolded(undefined);
    },
    { defer: true },
  );
  onSettled(() => {
    const { handles } = props;
    const { id } = props.thread;
    const handle: ThreadHandle = {
      reply: () => {
        setUnfolded(true);
        setReplying(true);
      },
      editLatest: () => {
        const own = props.thread.comments.findLast(isEditable);
        if (own) {
          setUnfolded(true);
          setEditing(own.id);
        }
        return own !== undefined;
      },
      reveal: () => el.scrollIntoView({ block: "nearest" }),
    };
    handles.set(id, handle);
    return () => {
      if (handles.get(id) === handle) {
        handles.delete(id);
      }
    };
  });
  return {
    ref: (element: HTMLElement) => {
      el = element;
    },
    open,
    toggle: () => setUnfolded(!open()),
    replying,
    setReplying,
    editing,
    setEditing,
  };
}

type State = ReturnType<typeof createThread>;

function ResolveButton(props: Props) {
  return (
    <Show when={props.thread.canResolve}>
      <Button
        size="small"
        keys={props.selected ? "x" : undefined}
        onClick={() => props.store.resolve(props.thread, !props.thread.resolved)}
      >
        {props.thread.resolved ? "Reopen" : "Resolve"}
      </Button>
    </Show>
  );
}

function Reply(props: Props & { state: State }) {
  const [restored, setRestored] = createSignal<string>();
  const close = () => {
    setRestored(undefined);
    props.state.setReplying(false);
  };
  const send = (body: string) => props.store.reply(props.thread, body).then(close, () => {});
  return (
    <Show
      when={props.state.replying()}
      fallback={
        <div class={s.actions}>
          <Button
            variant="solid"
            keys={props.selected ? "r" : undefined}
            onClick={() => props.state.setReplying(true)}
          >
            Reply
          </Button>
        </div>
      }
    >
      <Composer
        initial={restored()}
        placeholder="Reply"
        rows={2}
        autofocus
        people={props.store.people()}
        preview={previewOf(props.store)}
        onCancel={close}
        onRestore={(text) => {
          setRestored(text);
          props.state.setReplying(true);
        }}
        primary={{ label: "Reply", run: send }}
        secondary={
          props.thread.canResolve && !props.thread.resolved
            ? {
                label: "Reply and resolve",
                run: async (body) => {
                  await send(body);
                  await props.store.resolve(props.thread, true);
                },
              }
            : undefined
        }
      />
    </Show>
  );
}

/** A thread below its line in the diff. */
export function DiffThread(props: Props) {
  const state = createThread(props);
  const first = () => props.thread.comments[0];
  return (
    <section class={s.thread} ref={state.ref} aria-label="Thread">
      <Show
        when={state.open()}
        fallback={
          <button type="button" class={s.resolved} onClick={state.toggle}>
            <StatusText status="ok">Resolved{replies(props.thread)}</StatusText>
            <span class="clip">
              <strong>{first()?.author.login}</strong> {first()?.body}
            </span>
          </button>
        }
      >
        <div class={s.comments}>
          <For each={props.thread.comments} keyed={(x) => x.id}>
            {(c) => (
              <CommentView
                store={props.store}
                nav={props.nav}
                comment={c()}
                end={
                  <Show when={c().id === first()?.id}>
                    <ResolveButton {...props} />
                    <Show when={props.thread.resolved}>
                      <IconButton icon="fold" size="small" label="Fold the thread" onClick={state.toggle} />
                    </Show>
                  </Show>
                }
                editing={state.editing() === c().id}
                onEdit={(on) => state.setEditing(on ? c().id : undefined)}
              />
            )}
          </For>
          <Reply {...props} state={state} />
        </div>
      </Show>
    </section>
  );
}

function Excerpt(props: { store: ReviewStore; thread: Thread }) {
  const path = createMemo(() => (props.thread.outdated ? undefined : props.thread.path));
  const tokens = createDeferred(() => (path() ? props.store.tokensOf(path()!) : undefined), {
    loadingValue: undefined,
  });
  const html = createMemo(() => {
    const { path, side, line, startLine, outdated, diffHunk } = props.thread;
    const tab = currentSettings().tabSize;
    const file = outdated ? undefined : props.store.whole()?.files.find((f) => f.path === path);
    return (
      (file && excerptHtml(file, tokens(), { side, line, startLine }, tab)) ?? hunkExcerptHtml(diffHunk, tab)
    );
  });
  return (
    <Show when={!props.thread.fileLevel && html()}>
      {(code) => <div class={s.excerpt} innerHTML={code()} />}
    </Show>
  );
}

/** A thread away from its code, which it therefore brings along. */
export function ThreadCard(props: Props & { onSelect: () => void; onShow: () => void }) {
  const state = createThread(props);
  const first = () => props.thread.comments[0];
  const place = () => {
    const { path, line, fileLevel, outdated } = props.thread;
    return fileLevel || outdated || !line ? fileName(path) : `${fileName(path)}:${line}`;
  };
  return (
    <section
      class={[s.thread, { [s.selected]: props.selected }]}
      ref={state.ref}
      aria-label={`Thread on ${place()}`}
      onPointerDown={() => props.onSelect()}
    >
      <header class={[s.head, { [s.closed]: !state.open() }]}>
        <IconButton
          icon={state.open() ? "chevron" : "closed"}
          size="small"
          label={state.open() ? "Fold the thread" : "Show the thread"}
          onClick={state.toggle}
        />
        <Link code hint={`Show ${props.thread.path} in the changes`} onClick={props.onShow}>
          {place()}
        </Link>
        <Show when={!state.open()}>
          <strong class="clip">{first()?.author.login}</strong>
        </Show>
        <Show when={props.thread.outdated}>
          <span class="small soft">on an older version</span>
        </Show>
        <span class="spacer" />
        <Show when={props.thread.resolved}>
          <StatusText status="ok">Resolved{replies(props.thread)}</StatusText>
        </Show>
        <Show when={state.open()} fallback={<Show when={first()}>{(c) => <Age at={c().createdAt} />}</Show>}>
          <ResolveButton {...props} />
        </Show>
      </header>
      <Show when={state.open()}>
        <Excerpt store={props.store} thread={props.thread} />
        <div class={s.comments}>
          <For each={props.thread.comments} keyed={(x) => x.id}>
            {(c) => (
              <CommentView
                store={props.store}
                nav={props.nav}
                comment={c()}
                inline
                editing={state.editing() === c().id}
                onEdit={(on) => state.setEditing(on ? c().id : undefined)}
              />
            )}
          </For>
          <Reply {...props} state={state} />
        </div>
      </Show>
    </section>
  );
}
