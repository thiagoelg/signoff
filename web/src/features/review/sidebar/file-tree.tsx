import { createMemo, createSignal, Show } from "solid-js";
import { fuzzyMatch } from "~/lib/fuzzy";
import {
  Icon,
  IconButton,
  LineCount,
  type MenuItem,
  openMenu,
  Panel,
  PanelHead,
  ProgressLine,
  SearchField,
  VirtualList,
} from "~/ui";
import type { ReviewStore } from "../store";
import s from "./file-tree.module.css";
import { buildTree, type FileRow, type FolderRow, type TreeRow, visibleRows } from "./order";

const ROW = 22;
const INDENT = 12;

interface Props {
  store: ReviewStore;
  /** The file the user is reading, or an empty string. */
  current: string;
  onOpen: (path: string) => void;
  fileMenu: (path: string) => (MenuItem | null)[];
}

export function FileTree(props: Props) {
  const [filter, setFilter] = createSignal("");
  const [collapsed, setCollapsed] = createSignal<ReadonlySet<string>>(new Set());
  const files = () => props.store.diff()?.files ?? [];
  const isViewed = (path: string) => props.store.viewed().has(path);
  const viewedCount = () => files().filter((f) => isViewed(f.path)).length;
  const rows = createMemo(() => {
    const q = filter().trim();
    return q
      ? buildTree(files().filter((f) => fuzzyMatch(q, f.path)))
      : visibleRows(props.store.tree(), collapsed());
  });
  const comments = createMemo(() => {
    const counts = new Map<string, number>();
    const add = (path: string) => counts.set(path, (counts.get(path) ?? 0) + 1);
    for (const t of props.store.unresolved()) {
      add(t.path);
    }
    for (const p of props.store.placed()) {
      add(p.draft.path);
    }
    return counts;
  });
  const holdsCurrent = (row: TreeRow) =>
    row.type === "file"
      ? row.path === props.current
      : collapsed().has(row.key) && row.files.includes(props.current);
  const active = createMemo(() => rows().findIndex(holdsCurrent));

  const toggle = (key: string) => {
    const next = new Set(collapsed());
    if (!next.delete(key)) {
      next.add(key);
    }
    setCollapsed(next);
  };
  const folders = () => props.store.tree().filter((r): r is FolderRow => r.type === "folder");
  const allCollapsed = () => folders().every((r) => collapsed().has(r.key));
  const toggleAll = () =>
    setCollapsed(allCollapsed() ? new Set<string>() : new Set(folders().map((r) => r.key)));

  const folderMenu = (row: FolderRow): MenuItem[] => [
    { label: collapsed().has(row.key) ? "Expand" : "Collapse", run: () => toggle(row.key) },
    { label: allCollapsed() ? "Expand all" : "Collapse all", run: toggleAll },
  ];
  const onMenu = (e: MouseEvent, row: TreeRow) => {
    e.preventDefault();
    openMenu(
      { x: e.clientX, y: e.clientY },
      row.type === "file" ? props.fileMenu(row.path) : folderMenu(row),
    );
  };

  const commentCount = (paths: string[]) => paths.reduce((sum, f) => sum + (comments().get(f) ?? 0), 0);
  const Comments = (p: { paths: string[] }) => (
    <Show when={commentCount(p.paths)}>
      {(n) => (
        <span class={s.comments} title={`${n()} open comments`}>
          <Icon name="comment" size={12} />
          {n()}
        </span>
      )}
    </Show>
  );

  const folder = (row: FolderRow) => (
    <button
      type="button"
      class={[
        `${s.row} ${s.folder}`,
        { [s.active]: holdsCurrent(row), [s.viewed]: row.files.every(isViewed) },
      ]}
      style={{ "padding-left": `${row.depth * INDENT + 8}px` }}
      aria-expanded={`${!collapsed().has(row.key)}`}
      title={row.path}
      onClick={() => toggle(row.key)}
      onContextMenu={(e) => onMenu(e, row)}
    >
      <Icon name={collapsed().has(row.key) ? "closed" : "chevron"} size={12} />
      <span class="clip">{row.label}</span>
      <span class="spacer" />
      <Show when={collapsed().has(row.key)}>
        <Comments paths={row.files} />
        <small>{row.files.length}</small>
      </Show>
    </button>
  );
  const file = (row: FileRow) => (
    <button
      type="button"
      class={[
        s.row,
        {
          [s.active]: holdsCurrent(row),
          [s.viewed]: isViewed(row.path),
          [s.removed]: row.file.status === "removed",
        },
      ]}
      style={{ "padding-left": `${row.depth * INDENT + 8}px` }}
      title={`${row.path} (${row.file.status})`}
      onClick={() => props.onOpen(row.path)}
      onContextMenu={(e) => onMenu(e, row)}
    >
      <span class={s.mark}>
        <Show when={isViewed(row.path)}>
          <Icon name="check" size={12} />
        </Show>
      </span>
      <span class="clip">{row.label}</span>
      <span class="spacer" />
      <Comments paths={[row.path]} />
      <LineCount added={row.file.additions} removed={row.file.deletions} quiet={isViewed(row.path)} />
    </button>
  );

  return (
    <Panel label="Changed files" quiet fill>
      <PanelHead
        end={
          <Show when={folders().length > 0 && !filter()}>
            <IconButton
              icon={allCollapsed() ? "unfold" : "fold"}
              size="small"
              label={allCollapsed() ? "Unfold all folders" : "Fold all folders"}
              onClick={toggleAll}
            />
          </Show>
        }
      >
        {viewedCount()} of {files().length} files viewed
      </PanelHead>
      <ProgressLine done={viewedCount()} total={files().length} />
      <div class={s.filter}>
        <SearchField
          value={filter()}
          placeholder="Filter files"
          onInput={setFilter}
          onKeyDown={(e) => {
            const first = rows().find((r) => r.type === "file");
            if (e.key === "Escape") {
              e.preventDefault();
              setFilter("");
              e.currentTarget.blur();
            } else if (e.key === "Enter" && first) {
              e.currentTarget.blur();
              props.onOpen(first.path);
            }
          }}
        />
      </div>
      <VirtualList items={rows()} rowHeight={ROW} active={active()} class={s.list}>
        {(row) => (row.type === "file" ? file(row) : folder(row))}
      </VirtualList>
    </Panel>
  );
}
