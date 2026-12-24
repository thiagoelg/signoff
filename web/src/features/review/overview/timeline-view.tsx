import type { JSX } from "@solidjs/web";
import { createSignal, For, Match, Show, Switch } from "solid-js";
import type { Comment, Commit, Thread } from "~/api";
import { Age, Avatar, Button, CommitDot, Composer, StatusText, Timeline, TimelineItem } from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";
import { CommentView, hasText, previewOf } from "../thread/comment";
import { ThreadCard } from "../thread/thread";
import type { OverviewState } from "./state";
import { type CommitsEvent, hasSummary, type TimelineEvent } from "./timeline";
import s from "./timeline-view.module.css";

interface Props {
  store: ReviewStore;
  nav: Navigator;
  state: OverviewState;
  onThread: (t: Thread) => void;
}

export function TimelineView(props: Props) {
  // A new value replaces the comment box with an empty one.
  const [newComment, setNewComment] = createSignal({});
  const viewer = () => props.store.pull()?.viewer ?? "";
  const avatar = () =>
    props.store.pull()?.reviewers.find((r) => r.login === viewer()) ?? { login: viewer(), avatar: "" };
  return (
    <Timeline label="Timeline">
      <For each={props.state.events()} keyed={(x) => x.id}>
        {(event) => <Event {...props} event={event()} />}
      </For>
      <TimelineItem card mark={<Avatar actor={avatar()} size={20} />}>
        <div ref={props.state.setCommentBox}>
          <Show when={newComment()} keyed>
            <Composer
              placeholder="Add a comment"
              rows={2}
              people={props.store.people()}
              preview={previewOf(props.store)}
              primary={{
                label: "Comment",
                quiet: true,
                run: (body) =>
                  props.store.addComment(body).then(
                    () => setNewComment({}),
                    () => {},
                  ),
              }}
            />
          </Show>
        </div>
      </TimelineItem>
    </Timeline>
  );
}

function Event(props: Props & { event: TimelineEvent }) {
  const as = <K extends TimelineEvent["kind"]>(kind: K) =>
    props.event.kind === kind ? (props.event as Extract<TimelineEvent, { kind: K }>) : undefined;
  return (
    <Switch>
      <Match when={as("commit")}>{(e) => <CommitLine {...props} commit={e().commit} />}</Match>
      <Match when={as("commits")}>{(e) => <CommitRun {...props} event={e()} />}</Match>
      <Match when={as("comment")}>
        {(e) => (
          <TimelineItem card mark={<Avatar actor={e().comment.author} size={20} />}>
            <Remark {...props} comment={e().comment} />
          </TimelineItem>
        )}
      </Match>
      <Match when={as("review")}>
        {(e) => (
          <TimelineItem
            card={hasText(e().review) || !hasSummary(e().review)}
            mark={<Avatar actor={e().review.author} size={20} />}
          >
            <Show when={hasSummary(e().review)}>
              {/* GitHub edits and deletes reviews in another way than comments. */}
              <Remark
                {...props}
                comment={{ ...e().review, restId: 0 }}
                note={<Verdict state={e().review.state} />}
              />
            </Show>
            <Threads {...props} threads={e().threads} />
          </TimelineItem>
        )}
      </Match>
      <Match when={as("thread")}>
        {(e) => (
          <TimelineItem card mark={<Avatar actor={e().author} size={20} />}>
            <Threads {...props} threads={e().threads} />
          </TimelineItem>
        )}
      </Match>
    </Switch>
  );
}

function Verdict(props: { state: string }): JSX.Element {
  return (
    <Switch>
      <Match when={props.state === "APPROVED"}>
        <StatusText status="ok">Approved</StatusText>
      </Match>
      <Match when={props.state === "CHANGES_REQUESTED"}>
        <StatusText status="asks">Requested changes</StatusText>
      </Match>
      <Match when={props.state === "DISMISSED"}>
        <StatusText status="none">Review dismissed</StatusText>
      </Match>
    </Switch>
  );
}

function Remark(props: Props & { comment: Comment; note?: JSX.Element }) {
  const [editing, setEditing] = createSignal(false);
  return (
    <CommentView
      store={props.store}
      nav={props.nav}
      comment={props.comment}
      card
      note={props.note}
      editing={editing()}
      onEdit={setEditing}
    />
  );
}

function Threads(props: Props & { threads: Thread[] }) {
  return (
    <Show when={props.threads.length > 0}>
      <div class={s.threads}>
        <For each={props.threads} keyed={(x) => x.id}>
          {(t) => (
            <ThreadCard
              store={props.store}
              nav={props.nav}
              thread={t()}
              handles={props.state.handles}
              selected={props.state.selected() === t().id}
              onSelect={() => props.state.select(t().id)}
              onShow={() => props.onThread(t())}
            />
          )}
        </For>
      </div>
    </Show>
  );
}

function CommitLine(props: { store: ReviewStore; nav: Navigator; commit: Commit }) {
  const show = () => {
    const at = props.store.pull()?.commits.findIndex((c) => c.sha === props.commit.sha) ?? -1;
    if (at >= 0) {
      props.nav.showRange({ kind: "commits", from: at, to: at });
    }
  };
  return (
    <TimelineItem dense mark={<CommitDot latest={props.commit.sha === props.store.pull()?.headSha} />}>
      <div class={s.line}>
        <span class="soft">{props.commit.author.login} pushed</span>
        <button
          type="button"
          class={`${s.commit} clip`}
          title={`Show only ${props.commit.sha.slice(0, 7)}`}
          onClick={show}
        >
          {props.commit.headline}
        </button>
        <span class="spacer" />
        <Age at={props.commit.date} />
      </div>
    </TimelineItem>
  );
}

function CommitRun(props: { store: ReviewStore; nav: Navigator; event: CommitsEvent }) {
  const [open, setOpen] = createSignal(false);
  return (
    <Show
      when={open()}
      fallback={
        <TimelineItem dense mark={<CommitDot />}>
          <div class={s.line}>
            <Button size="small" onClick={() => setOpen(true)}>
              Show {props.event.commits.length} earlier commits
            </Button>
            <span class="spacer" />
            <Age at={props.event.at} />
          </div>
        </TimelineItem>
      }
    >
      <For each={props.event.commits}>
        {(c) => <CommitLine store={props.store} nav={props.nav} commit={c} />}
      </For>
    </Show>
  );
}
