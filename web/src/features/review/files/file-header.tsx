import { createMemo, Show } from "solid-js";
import type { DiffFile } from "~/api";
import { Button, Icon, IconButton, LineCount, Tag } from "~/ui";
import type { ReviewStore } from "../store";
import s from "./file-header.module.css";

interface Props {
  store: ReviewStore;
  file: DiffFile;
  collapsed: boolean;
  onFold: () => void;
  onOpen: () => void;
  onComment: () => void;
  onViewed: () => void;
}

const KIND: Partial<Record<DiffFile["status"], string>> = { added: "new", removed: "deleted" };

/** The bar above the changes of a file. It stays in view until the file ends. */
export function FileHeader(props: Props) {
  const viewed = () => props.store.viewed().has(props.file.path);
  const comments = createMemo(
    () =>
      props.store.unresolved().filter((t) => t.path === props.file.path).length +
      props.store.placed().filter((p) => p.draft.path === props.file.path).length,
  );
  const cut = () => props.file.path.lastIndexOf("/") + 1;
  return (
    <div class={s.header}>
      <button
        type="button"
        class={s.name}
        aria-expanded={`${!props.collapsed}`}
        data-hint={props.collapsed ? "Unfold the file" : "Fold the file"}
        data-keys="z"
        onClick={() => props.onFold()}
      >
        <Icon name={props.collapsed ? "closed" : "chevron"} size={12} />
        <span class="clip">
          <Show when={props.file.oldPath && props.file.oldPath !== props.file.path}>
            {props.file.oldPath} →{" "}
          </Show>
          {props.file.path.slice(0, cut())}
          <strong>{props.file.path.slice(cut())}</strong>
        </span>
      </button>
      <LineCount added={props.file.additions} removed={props.file.deletions} />
      <Show when={KIND[props.file.status]}>{(kind) => <Tag>{kind()}</Tag>}</Show>
      <Show when={props.file.generated}>
        <Tag>generated</Tag>
      </Show>
      <Show when={props.store.changedSinceViewed().has(props.file.path) && !viewed()}>
        <Tag tone="new">changed since you viewed it</Tag>
      </Show>
      <Show when={comments()}>
        {(n) => (
          <span class="small soft nowrap">
            {n()} comment{n() === 1 ? "" : "s"}
          </span>
        )}
      </Show>
      <span class="spacer" />
      <IconButton icon="file" size="small" label="Open the whole file" keys="f" onClick={props.onOpen} />
      <IconButton
        icon="comment"
        size="small"
        label="Comment on the file"
        keys="C"
        onClick={props.onComment}
      />
      <Button
        size="small"
        icon={viewed() ? "check" : undefined}
        keys="v"
        pressed={viewed()}
        onClick={props.onViewed}
      >
        Viewed
      </Button>
    </div>
  );
}
