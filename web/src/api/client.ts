import type {
  Board,
  Boot,
  Bundle,
  CodeAnswer,
  CodeQuery,
  Symbol as CodeSymbol,
  Conversation,
  Diff,
  DiffFile,
  DiffTokens,
  Draft,
  FileText,
  FollowedRepo,
  Hover,
  LoginRequest,
  PRRef,
  PRSummary,
  PullRequest,
  RepoRef,
  ReviewDraft,
  Settings,
  Setup,
  Submission,
  ViewedFiles,
} from "./types.gen";
import { ClientHeader } from "./types.gen";

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

type Query = Record<string, string | number | undefined>;

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  { signal, keepalive }: Pick<RequestInit, "signal" | "keepalive"> = {},
): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      signal,
      keepalive,
      headers: { [ClientHeader]: "1", ...(body === undefined ? {} : { "Content-Type": "application/json" }) },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (e) {
    if (signal?.aborted) {
      throw e;
    }
    throw new ApiError("Signoff has stopped. Close this window and start it again.", 0);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  const text = await res.text();
  if (!res.ok) {
    let message = text;
    try {
      message = JSON.parse(text).error;
    } catch {}
    throw new ApiError(message || res.statusText, res.status);
  }
  return JSON.parse(text) as T;
}

function get<T>(path: string, query: Query = {}, signal?: AbortSignal): Promise<T> {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined) {
      params.set(key, String(value));
    }
  }
  const search = params.toString();
  return request("GET", search ? `${path}?${search}` : path, undefined, { signal });
}

const repoPath = (r: RepoRef) => [r.host, r.owner, r.repo].map(encodeURIComponent).join("/");

export const prKey = (r: PRRef) => `${r.host}/${r.owner}/${r.repo}/${r.number}`;

export const api = {
  boot: () => get<Boot>("/api/boot"),
  setup: () => get<Setup>("/api/setup"),
  downloadGH: () => request<void>("POST", "/api/setup/download"),
  logIn: (host: string) => request<void>("POST", "/api/setup/login", { host } satisfies LoginRequest),
  cancelLogin: () => request<void>("DELETE", "/api/setup/login"),
  /** Lets Signoff use the logins of the setup. */
  finishSetup: () => request<void>("POST", "/api/setup/finish"),
  /** `keepalive` lets the request finish after the window has closed. */
  saveSettings: (s: Settings, keepalive = false) => request<void>("PUT", "/api/settings", s, { keepalive }),
  /** Shows a web page in the default browser, where the user is signed in to GitHub. */
  openLink: (url: string) => request<void>("POST", "/api/open", { url }),
  cachedBoard: (host: string) =>
    get<Board | undefined>(`/api/board/${encodeURIComponent(host)}`, { cached: 1 }),
  board: (host: string) => get<Board>(`/api/board/${encodeURIComponent(host)}`),
  followedRepos: (host: string) => get<FollowedRepo[]>(`/api/repos/${encodeURIComponent(host)}`),
  searchPulls: (host: string, q: string, signal?: AbortSignal) =>
    get<PRSummary[]>(`/api/search/${encodeURIComponent(host)}`, { q }, signal),
  markdown: (repo: RepoRef, text: string) =>
    request<{ html: string }>("POST", `/api/markdown/${repoPath(repo)}`, { text }),
  pull: (ref: PRRef) => new PullApi(ref),
};

/** All requests about one pull request. */
export class PullApi {
  private readonly base: string;

  constructor(readonly ref: PRRef) {
    this.base = `/api/pulls/${repoPath(ref)}/${ref.number}`;
  }

  cached = () => get<Bundle | undefined>(`${this.base}/cached`);
  load = () => get<PullRequest>(this.base);
  conversation = () => get<Conversation>(`${this.base}/conversation`);
  diff = () => get<Diff>(`${this.base}/diff`);
  range = (from: string, to: string, ignoreWhitespace: boolean) =>
    get<Diff>(`${this.base}/range`, { from, to, w: ignoreWhitespace ? 1 : 0 });
  omitted = (path: string) => get<DiffFile>(`${this.base}/omitted`, { path });
  tokens = (diff: string, path: string) => get<DiffTokens>(`${this.base}/tokens`, { diff, path });
  viewed = () => get<ViewedFiles>(`${this.base}/viewed`);

  prepare = () => request<void>("POST", `${this.base}/prepare`);
  definition = (q: CodeQuery, signal?: AbortSignal) =>
    get<CodeAnswer>(`${this.base}/definition`, { ...q }, signal);
  references = (q: CodeQuery, signal?: AbortSignal) =>
    get<CodeAnswer>(`${this.base}/references`, { ...q }, signal);
  hover = (q: CodeQuery, signal?: AbortSignal) => get<Hover>(`${this.base}/hover`, { ...q }, signal);
  symbols = (q: string, signal?: AbortSignal) => get<CodeSymbol[]>(`${this.base}/symbols`, { q }, signal);
  search = (q: string, signal?: AbortSignal) => get<CodeAnswer>(`${this.base}/search`, { q }, signal);
  paths = () => get<string[]>(`${this.base}/paths`);
  file = (path: string, sha = "") => get<FileText>(`${this.base}/file`, { path, sha });

  drafts = () => get<ReviewDraft>(`${this.base}/drafts`);
  saveDraft = (d: Draft) => request<Draft>("PUT", `${this.base}/drafts`, d);
  deleteDraft = (id: string) => request<void>("DELETE", `${this.base}/drafts/${encodeURIComponent(id)}`);
  setReviewBody = (body: string) => request<void>("PUT", `${this.base}/draft-body`, { body });

  submit = (s: Submission) => request<void>("POST", `${this.base}/submit`, s);
  setViewed = (id: string, path: string, sha: string, viewed: boolean) =>
    request<void>("PUT", `${this.base}/viewed`, { id, path, sha, viewed });
  commentNow = (sha: string, draft: Draft) =>
    request<void>("POST", `${this.base}/comment-now`, { sha, draft });
  comment = (body: string) => request<void>("POST", `${this.base}/comments`, { body });
  reply = (id: number, body: string) => request<void>("POST", `${this.base}/reply`, { id, body });
  editComment = (id: number, onCode: boolean, body: string) =>
    request<void>("PATCH", `${this.base}/comments`, { id, onCode, body });
  deleteComment = (id: number, onCode: boolean) =>
    request<void>("DELETE", `${this.base}/comments`, { id, onCode });
  resolve = (id: string, resolved: boolean) => request<void>("PUT", `${this.base}/resolve`, { id, resolved });
  merge = (method: string, sha: string) => request<void>("POST", `${this.base}/merge`, { method, sha });
  setOpen = (open: boolean) => request<void>("PUT", `${this.base}/state`, { open });
  setDraft = (id: string, draft: boolean) => request<void>("PUT", `${this.base}/state`, { id, draft });
}
