import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";

/** Finds the file that a text such as "client.go:12" names, unless several files could be meant. */
export function findFile(
  text: string,
  paths: readonly string[],
): { path: string; line: number | undefined } | undefined {
  const [, name, line] = /^\.?\/?(.+?)(?::(\d+))?$/.exec(text) ?? [];
  const found = paths.filter((p) => p === name || p.endsWith(`/${name}`));
  const path = found.includes(name) ? name : found.length === 1 ? found[0] : undefined;
  return path === undefined ? undefined : { path, line: line ? Number(line) : undefined };
}

/** Lets comments link to the changed files they name. */
export function fileLinks(store: ReviewStore, nav: Navigator) {
  const paths = store.whole()?.files.map((f) => f.path) ?? [];
  return (text: string) => {
    const file = findFile(text, paths);
    return file && (() => nav.openFile(file.path, file.line));
  };
}
