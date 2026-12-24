import type { JSX } from "@solidjs/web";
import { createEffect, createSignal, Show } from "solid-js";
import { api, type Comment } from "~/api";
import { hostNames, openPull, parsePullLink } from "~/state";
import {
  Age,
  Avatar,
  Button,
  Card,
  Composer,
  copyText,
  IconButton,
  Markdown,
  type MenuItem,
  OnBack,
  openInBrowser,
  openMenu,
  Tag,
} from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";
import s from "./comment.module.css";
import { fileLinks } from "./file-links";

/** Renders Markdown the way GitHub does. */
export const previewOf = (store: ReviewStore) => (text: string) =>
  api.markdown(store.ref, text).then((r) => r.html);

/** Opens a link to a pull request in the app. */
export function openLink(url: string): boolean {
  const ref = parsePullLink(url, hostNames());
  if (ref) {
    openPull(ref);
  }
  return ref !== null;
}

export const hasText = (c: Pick<Comment, "body">): boolean => c.body.trim() !== "";

export const isEditable = (c: Comment): boolean => c.mine && !c.pending && c.restId !== 0;

interface Props {
  store: ReviewStore;
  nav: Navigator;
  comment: Comment;
  /** Starts the text on the line of the name. Without it, the text goes below. */
  inline?: boolean;
  /** Puts the text into a card. The surrounding element shows the picture of the author. */
  card?: boolean;
  /** Follows the name, such as a verdict. */
  note?: JSX.Element;
  /** Goes to the end of the first line. */
  end?: JSX.Element;
  editing: boolean;
  onEdit: (editing: boolean) => void;
}

export function CommentView(props: Props) {
  const [restored, setRestored] = createSignal<string>();
  const [deleting, setDeleting] = createSignal(false);
  createEffect(
    () => props.editing,
    (editing) => {
      if (!editing) {
        setRestored(undefined);
      }
    },
  );
  const change = (body: string | null) =>
    props.store.changeComment(props.comment, body).then(
      () => props.onEdit(false),
      () => {},
    );
  const openActions = (e: MouseEvent) => {
    const c = props.comment;
    const own: (MenuItem | null)[] = isEditable(c)
      ? [
          { label: "Edit", keys: "Enter", run: () => props.onEdit(true) },
          { label: "Delete…", danger: true, run: () => setDeleting(true) },
          null,
        ]
      : [];
    openMenu({ x: e.clientX, y: e.clientY }, [
      ...own,
      { label: "Copy text", run: () => copyText(c.body, "Text") },
      { label: "Copy link", run: () => copyText(c.url, "Link") },
      { label: "Open on GitHub", run: () => openInBrowser(c.url) },
    ]);
  };
  const text = () => (
    <Show when={props.comment.bodyHtml} fallback={<span class={s.plain}>{props.comment.body}</span>}>
      <Markdown
        html={props.comment.bodyHtml}
        inline={props.inline}
        onLink={openLink}
        findFile={fileLinks(props.store, props.nav)}
      />
    </Show>
  );
  const name = () => (
    <>
      <strong>{props.comment.author.login}</strong>
      {props.note}
      <Show when={props.comment.pending}>
        <Tag hint="Started on GitHub. It gets published with your review.">pending on GitHub</Tag>
      </Show>
    </>
  );
  const first = () => (
    <div class={s.first}>
      <div class={s.lead}>
        <span class={s.name}>{name()}</span>
        <Show when={props.inline && !props.editing}> {text()}</Show>
      </div>
      <Show when={props.comment.url && !props.editing}>
        <span class={s.more}>
          <IconButton icon="more" size="small" label="More actions" onClick={openActions} />
        </span>
      </Show>
      <Age at={props.comment.createdAt} />
      {props.end}
    </div>
  );
  const rest = () => (
    <>
      <Show when={!props.inline && !props.editing && hasText(props.comment)}>{text()}</Show>
      <Show when={props.editing}>
        <Composer
          initial={restored() ?? props.comment.body}
          saved={props.comment.body}
          placeholder="Edit the comment"
          autofocus
          people={props.store.people()}
          preview={previewOf(props.store)}
          onCancel={() => props.onEdit(false)}
          onRestore={(body) => {
            props.onEdit(true);
            setRestored(body);
          }}
          primary={{ label: "Update", run: change }}
        />
      </Show>
      <Show when={deleting()}>
        <OnBack run={() => setDeleting(false)} />
        <div class={s.confirm}>
          <span>Delete this comment from GitHub? This cannot be undone.</span>
          <span class="spacer" />
          <Button keys="Escape" onClick={() => setDeleting(false)}>
            Keep
          </Button>
          <Button variant="danger" onClick={() => change(null)}>
            Delete
          </Button>
        </div>
      </Show>
    </>
  );
  return (
    <article class={s.comment}>
      <Show when={!props.card}>
        <Avatar actor={props.comment.author} size={16} />
      </Show>
      <div class={s.main}>
        <Show
          when={props.card && hasText(props.comment)}
          fallback={
            <>
              {first()}
              {rest()}
            </>
          }
        >
          <Card head={first()}>{rest()}</Card>
        </Show>
      </div>
    </article>
  );
}
