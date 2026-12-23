import type { CodeQuery } from "~/api";
import type { DiffRow, DiffView } from "~/diff";
import type { Point, Word } from "~/text";
import { type MenuItem, toast, toastError } from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";

interface Context {
  store: ReviewStore;
  view: DiffView;
  nav: Navigator;
  query: (at: Point<DiffRow>, word: Word, text: string) => CodeQuery;
  compose: (options?: { suggest?: boolean }) => void;
  commentOnFile: (path: string) => void;
  toggleViewed: (path: string, advance?: boolean) => void;
}

type Items = (MenuItem | null)[];

function copy(text: string, what: string): void {
  navigator.clipboard.writeText(text).then(() => toast(`${what} copied.`), toastError);
}

/** The context menus of files and lines. */
export function createMenus({ store, view, nav, query, compose, commentOnFile, toggleViewed }: Context) {
  const permalink = (): string | undefined => {
    const t = view.target();
    if (!t) {
      return undefined;
    }
    const { host, owner, repo } = store.ref;
    const sha = t.side === "LEFT" ? store.diff()?.from : store.diff()?.to;
    const lines = t.startLine && t.startLine !== t.line ? `L${t.startLine}-L${t.line}` : `L${t.line}`;
    return `https://${host}/${owner}/${repo}/blob/${sha}/${t.path}#${lines}`;
  };
  const copyLink = () => {
    const link = permalink();
    if (link) {
      copy(link, "Link");
    }
  };
  const viewedLabel = (path: string) => (store.viewed().has(path) ? "Mark as not viewed" : "Mark as viewed");

  const file = (path: string): Items => [
    { label: "Open the whole file", run: () => nav.openCode(path, 1) },
    { label: "Comment on the file", run: () => commentOnFile(path) },
    { label: "Copy path", run: () => copy(path, "Path") },
    { label: viewedLabel(path), run: () => toggleViewed(path) },
  ];

  const line = (): Items => {
    const word = view.cursorWord();
    const target = view.target();
    const path = target?.path ?? view.currentPath ?? "";
    const q = word && query(word.at, word.word, word.text);
    const selected = view.hasSelection();
    return [
      { label: "Comment", keys: "c", disabled: !target, run: () => compose() },
      { label: "Suggest a change", keys: "s", disabled: !target, run: () => compose({ suggest: true }) },
      null,
      { label: "Go to definition", keys: "d", disabled: !q, run: () => q && nav.definition(q) },
      { label: "Find usages", keys: "u", disabled: !q, run: () => q && nav.references(q) },
      {
        label: "Open the whole file",
        keys: "f",
        run: () => nav.openCode(path, target?.side === "RIGHT" ? target.line : 1),
      },
      null,
      { label: "Copy", keys: "mod+c", disabled: !selected, run: () => copy(view.selectedText(), "Text") },
      {
        label: "Copy without removed lines",
        disabled: !selected,
        run: () => copy(view.selectedNewText(), "Text"),
      },
      { label: "Copy link to this line", keys: "y", disabled: !target, run: copyLink },
      { label: "Copy path", run: () => copy(path, "Path") },
      null,
      { label: viewedLabel(path), keys: "v", run: () => toggleViewed(path, true) },
      { label: "Fold the file", keys: "z", run: () => view.setCollapsed(path, true) },
    ];
  };

  return { file, line, copyLink };
}
