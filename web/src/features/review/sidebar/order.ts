import type { DiffFile } from "~/api";

interface Row {
  key: string;
  path: string;
  label: string;
  depth: number;
}

export interface FileRow extends Row {
  type: "file";
  file: DiffFile;
}

export interface FolderRow extends Row {
  type: "folder";
  /** All files inside, at any depth. */
  files: string[];
}

export type TreeRow = FileRow | FolderRow;

interface Folder {
  folders: Map<string, Folder>;
  files: DiffFile[];
}

const byName = (a: string, b: string) => a.localeCompare(b, "en", { numeric: true });

function nest(files: DiffFile[]): Folder {
  const root: Folder = { folders: new Map(), files: [] };
  for (const f of files) {
    let folder = root;
    for (const part of f.path.split("/").slice(0, -1)) {
      let next = folder.folders.get(part);
      if (!next) {
        next = { folders: new Map(), files: [] };
        folder.folders.set(part, next);
      }
      folder = next;
    }
    folder.files.push(f);
  }
  return root;
}

/** Lists the files as a tree, with folders before files. */
export function buildTree(files: DiffFile[]): TreeRow[] {
  const rows: TreeRow[] = [];
  const walk = (folder: Folder, prefix: string, depth: number): string[] => {
    const inside: string[] = [];
    for (const name of [...folder.folders.keys()].sort(byName)) {
      let child = folder.folders.get(name)!;
      let label = name;
      // A folder that only holds another folder shares its row.
      while (child.files.length === 0 && child.folders.size === 1) {
        const [only] = child.folders.keys();
        label += `/${only}`;
        child = child.folders.get(only)!;
      }
      const path = prefix + label;
      const row: FolderRow = { type: "folder", key: `${path}/`, path, label, depth, files: [] };
      rows.push(row);
      row.files = walk(child, row.key, depth + 1);
      inside.push(...row.files);
    }
    for (const f of [...folder.files].sort((x, y) => byName(x.path, y.path))) {
      const label = f.path.slice(f.path.lastIndexOf("/") + 1);
      rows.push({ type: "file", key: f.path, path: f.path, label, depth, file: f });
      inside.push(f.path);
    }
    return inside;
  };
  walk(nest(files), "", 0);
  return rows;
}

export const filesInOrder = (rows: TreeRow[]): string[] =>
  rows.flatMap((r) => (r.type === "file" ? [r.path] : []));

/** Leaves out what is inside of collapsed folders. */
export function visibleRows(rows: TreeRow[], collapsed: ReadonlySet<string>): TreeRow[] {
  const visible: TreeRow[] = [];
  let closed: TreeRow | undefined;
  for (const row of rows) {
    if (closed && row.depth > closed.depth) {
      continue;
    }
    closed = collapsed.has(row.key) ? row : undefined;
    visible.push(row);
  }
  return visible;
}
