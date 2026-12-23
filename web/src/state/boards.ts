import { createMemo, createSignal } from "solid-js";
import { api, type Board, type PRSummary, prKey } from "~/api";
import { hostNames } from "./session";

const [boards, setBoards] = createSignal<Record<string, Board>>({});
const [problems, setProblems] = createSignal<Record<string, string>>({});
const [loading, setLoading] = createSignal(false);

export { loading as boardsLoading, problems as boardProblems };

/** The board of every host that has answered, in the order of the hosts. */
export const loadedBoards = createMemo(() => hostNames().flatMap((h) => boards()[h] ?? []));

/** Every pull request on the board, once. */
export const boardPulls = createMemo((): PRSummary[] => {
  const all = loadedBoards()
    .flatMap((b) => b.columns.flatMap((c) => [...c.placed, ...c.found]))
    // The last one stays, so a complete pull request wins over a partial one.
    .sort((a, b) => Number(b.partial) - Number(a.partial));
  return [...new Map(all.map((p) => [prKey(p), p])).values()];
});

const show = (host: string, board: Board) => setBoards((all) => ({ ...all, [host]: board }));

/** Shows what the last session saw, until GitHub answers. */
export async function loadCachedBoards(): Promise<void> {
  await Promise.all(
    hostNames().map(async (host) => {
      if (!boards()[host]) {
        const cached = await api.cachedBoard(host).catch(() => undefined);
        if (cached && !boards()[host]) {
          show(host, cached);
        }
      }
    }),
  );
}

async function loadHost(host: string): Promise<void> {
  try {
    show(host, await api.board(host));
    setProblems(({ [host]: _, ...rest }) => rest);
  } catch (e) {
    setProblems((all) => ({ ...all, [host]: e instanceof Error ? e.message : String(e) }));
  }
}

let stale = false;

/** Asks GitHub again. A call during a running refresh starts another one after it. */
export async function refreshBoards(): Promise<void> {
  stale = true;
  if (loading()) {
    return;
  }
  setLoading(true);
  try {
    await loadCachedBoards();
    while (stale) {
      stale = false;
      await Promise.all(hostNames().map(loadHost));
    }
  } finally {
    setLoading(false);
  }
}

/** Searches some hosts, or all of them. A host that fails does not hide the results of the others. */
export async function searchEverywhere(
  query: string,
  signal: AbortSignal,
  hosts: readonly string[] = hostNames(),
): Promise<PRSummary[]> {
  const answers = await Promise.allSettled(hosts.map((h) => api.searchPulls(h, query, signal)));
  const found = answers.flatMap((a) => (a.status === "fulfilled" ? a.value : []));
  const failed = answers.find((a) => a.status === "rejected");
  if (found.length === 0 && failed) {
    throw failed.reason;
  }
  return found;
}
