import { createEffect, createMemo, createSignal, onCleanup, onSettled } from "solid-js";
import {
  type Comment,
  type Conversation,
  type Diff,
  type DiffTokens,
  type Draft,
  type FileText,
  onServerEvent,
  type PRRef,
  PullApi,
  type PullRequest,
  prKey,
  type RepoStatus,
  type ReviewDraft,
  type ReviewEvent,
  type Thread,
} from "~/api";
import { CommentableLines, type LineTarget } from "~/diff";
import { toast, toastError } from "~/ui";
import { buildTree, filesInOrder } from "./sidebar/order";
import { draftToSend, type PlacedDraft, placeDraft, type Suggestion, suggestion } from "./thread/drafts";

const POLL = 60_000;
const BODY_DELAY = 500;
const EMPTY_REVIEW: ReviewDraft = { body: "", bodyAgent: "", drafts: [] };

/** Which part of the pull request the diff shows. Commits are indexes into the commit list. */
export type Range = { kind: "all" } | { kind: "since" } | { kind: "commits"; from: number; to: number };

export interface OpenComposer {
  key: string;
  target: LineTarget;
  fileLevel: boolean;
  initial: string;
  /** The text the box had when the user opened it. */
  saved: string;
  select?: string;
  /** Set while an existing draft is being edited. */
  draft?: Draft;
}

/** All state and all actions of one open pull request. */
export type ReviewStore = ReturnType<typeof createReviewStore>;

export function createReviewStore(ref: PRRef) {
  const api = new PullApi(ref);
  const [pull, setPull] = createSignal<PullRequest>();
  const [conversation, setConversation] = createSignal<Conversation>();
  const [whole, setWhole] = createSignal<Diff>();
  const [partial, setPartial] = createSignal<Diff>();
  const [range, setRangeSignal] = createSignal<Range>({ kind: "all" });
  const [ignoreWhitespace, setIgnoreWhitespace] = createSignal(false);
  const [viewed, setViewed] = createSignal<ReadonlySet<string>>(new Set());
  const [changedSinceViewed, setChangedSinceViewed] = createSignal<ReadonlySet<string>>(new Set());
  const [reviewDraft, setReviewDraft] = createSignal<ReviewDraft>(EMPTY_REVIEW);
  const [arrivedDrafts, setArrivedDrafts] = createSignal<Draft[]>([]);
  const [composers, setComposers] = createSignal<OpenComposer[]>([]);
  const [error, setError] = createSignal<string>();
  const [busy, setBusy] = createSignal(false);
  const [newerHead, setNewerHead] = createSignal(false);
  const [repo, setRepo] = createSignal<RepoStatus>();
  let ownViews = 0;

  // Loading.

  const showPull = (pr: PullRequest) => {
    setPull(pr);
    document.title = `${pr.title} · ${ref.repo}#${ref.number}`;
  };

  const showWhole = (diff: Diff) => {
    if (whole()?.id !== diff.id) {
      setWhole(diff);
    }
    setNewerHead(false);
  };

  const loadConversation = async () => {
    setConversation(await api.conversation());
  };

  const loadViewed = async () => {
    const before = ownViews;
    const files = await api.viewed();
    // An answer that was on its way while the user marked a file is outdated.
    if (before === ownViews) {
      setViewed(new Set(files.viewed));
      setChangedSinceViewed(new Set(files.changed));
    }
  };

  let unsavedBody = false;
  const loadDrafts = async () => {
    const latest = await api.drafts();
    setReviewDraft((r) => (unsavedBody ? { ...latest, body: r.body, bodyAgent: "" } : latest));
    return latest.drafts;
  };

  /** Loads the drafts after a change that may come from an agent, and reports what is new. */
  const receiveDrafts = async () => {
    const known = new Set(reviewDraft().drafts.map((d) => d.id));
    const added = (await loadDrafts()).filter((d) => d.agent && !known.has(d.id));
    if (added.length > 0) {
      setArrivedDrafts(added);
    }
  };

  const refresh = async () => {
    setBusy(true);
    setError(undefined);
    try {
      await Promise.all([
        api.load().then(showPull),
        api.diff().then((d) => {
          showWhole(d);
          void loadViewed().catch(() => {});
          void api.prepare().catch(() => {});
        }),
        loadConversation(),
      ]);
      if (range().kind !== "all" || ignoreWhitespace()) {
        await loadPartial(range(), ignoreWhitespace());
      }
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e);
      if (whole()) {
        toast(message, { kind: "error" });
      } else {
        setError(message);
      }
    } finally {
      setBusy(false);
    }
  };

  const start = async () => {
    void loadDrafts().catch(toastError);
    const refreshed = refresh();
    const cached = await api.cached().catch(() => undefined);
    if (cached?.pull && !pull()) {
      showPull(cached.pull);
    }
    if (cached?.conversation && !conversation()) {
      setConversation(cached.conversation);
    }
    if (cached?.diff && !whole()) {
      setWhole(cached.diff);
    }
    await refreshed;
  };

  /** Looks for changes on GitHub without touching the diff the user is reading. */
  const poll = async () => {
    if (document.hidden || busy()) {
      return;
    }
    try {
      const pr = await api.load();
      if (pr.headSha !== whole()?.to) {
        setNewerHead(true);
      } else if (pr.updatedAt !== pull()?.updatedAt) {
        await loadConversation();
      }
      showPull(pr);
    } catch {
      // The next poll tries again.
    }
  };
  onSettled(() => {
    void start();
    const timer = setInterval(poll, POLL);
    window.addEventListener("focus", poll);
    return () => {
      clearInterval(timer);
      window.removeEventListener("focus", poll);
    };
  });
  onCleanup(
    onServerEvent((e) => {
      if (e.type === "repo" && e.repo?.repo === `${ref.host}/${ref.owner}/${ref.repo}`) {
        setRepo(e.repo);
      } else if (e.type === "drafts" && e.pr === prKey(ref)) {
        void receiveDrafts().catch(toastError);
      }
    }),
  );

  // Ranges.

  const rangeCommits = (r: Range): { from: string; to: string } => {
    const pr = pull()!;
    if (r.kind === "since") {
      return { from: pr.lastReviewedSha, to: pr.headSha };
    }
    if (r.kind === "commits") {
      return { from: pr.commits[r.from].parent, to: pr.commits[r.to].sha };
    }
    return { from: "", to: "" };
  };

  const loadPartial = async (r: Range, ignore: boolean) => {
    const { from, to } = rangeCommits(r);
    const diff = await api.range(from, to, ignore);
    if (range() === r && ignoreWhitespace() === ignore) {
      setPartial(diff);
    }
  };

  const applyRange = async (r: Range, ignore: boolean) => {
    const before = [range(), ignoreWhitespace()] as const;
    setRangeSignal(r);
    setIgnoreWhitespace(ignore);
    if (r.kind === "all" && !ignore) {
      setPartial(undefined);
      return;
    }
    setBusy(true);
    try {
      await loadPartial(r, ignore);
    } catch (e) {
      setRangeSignal(before[0]);
      setIgnoreWhitespace(before[1]);
      toastError(e);
    } finally {
      setBusy(false);
    }
  };

  const setRange = (r: Range) => applyRange(r, ignoreWhitespace());
  const toggleWhitespace = () => applyRange(range(), !ignoreWhitespace());

  const canShowSince = () => {
    const pr = pull();
    return Boolean(pr?.lastReviewedSha && pr.lastReviewedSha !== pr.headSha);
  };

  const stepCommit = (delta: 1 | -1) => {
    const count = pull()?.commits.length ?? 0;
    const r = range();
    const at = r.kind === "commits" ? r.to + delta : delta > 0 ? 0 : count - 1;
    if (at >= 0 && at < count) {
      void setRange({ kind: "commits", from: at, to: at });
    }
  };

  const diff = createMemo(() => partial() ?? whole());
  const tree = createMemo(() => buildTree(diff()?.files ?? []));
  const order = createMemo(() => filesInOrder(tree()));
  const commentable = createMemo(() => {
    const d = whole();
    return d && new CommentableLines(d);
  });
  /** The new side has the line numbers of the head only when the range ends there. */
  const endsAtHead = () => diff()?.to === whole()?.to;
  const startsAtBase = () => range().kind === "all";

  // Comments.

  const placed = createMemo((): PlacedDraft[] => {
    const lines = commentable();
    return lines ? reviewDraft().drafts.map((d) => placeDraft(d, lines)) : [];
  });

  /** The user has written something that a review will publish. */
  const reviewStarted = (): boolean => reviewDraft().drafts.length > 0 || reviewDraft().body.trim() !== "";

  const canComment = (t: LineTarget): boolean => {
    const lines = commentable();
    if (!lines || (t.side === "RIGHT" ? !endsAtHead() : !startsAtBase())) {
      return false;
    }
    return lines.hunkOf(t.path, t.side, t.line) >= 0;
  };

  /** Shortens a selection that GitHub would refuse because it spans two hunks. */
  const fitTarget = (t: LineTarget): LineTarget => {
    const lines = commentable()!;
    const same = lines.hunkOf(t.path, t.startSide, t.startLine) === lines.hunkOf(t.path, t.side, t.line);
    return same ? t : { ...t, startLine: t.line, startSide: t.side };
  };

  /** The commented lines as a suggestion to edit. Only lines of the new version can get one. */
  const suggestionFor = (t: LineTarget): Suggestion | undefined => {
    const lines = commentable();
    if (!lines || t.line === 0 || t.side === "LEFT" || t.startSide === "LEFT") {
      return undefined;
    }
    const code: string[] = [];
    for (let n = t.startLine || t.line; n <= t.line; n++) {
      code.push(lines.textOf(t.path, "RIGHT", n) ?? "");
    }
    return suggestion(code.join("\n"));
  };

  const composerKey = (t: LineTarget, fileLevel: boolean) =>
    fileLevel ? `compose:${t.path}` : `compose:${t.path}:${t.side}:${t.line}`;

  const openComposer = (target: LineTarget, options: { fileLevel?: boolean; suggest?: boolean } = {}) => {
    let fileLevel = options.fileLevel ?? false;
    let initial = "";
    let select: string | undefined;
    if (!fileLevel && !canComment(target)) {
      toast("GitHub accepts comments only on lines of the full diff, so this one goes to the file.");
      fileLevel = true;
      initial = `> \`${target.anchor.trim()}\` (line ${target.line})\n\n`;
    }
    const fitted = fileLevel ? target : fitTarget(target);
    const suggested = options.suggest && !fileLevel ? suggestionFor(fitted) : undefined;
    if (suggested) {
      initial = suggested.text;
      select = suggested.code;
    }
    const key = composerKey(fitted, fileLevel);
    if (composers().some((c) => c.key === key)) {
      document.querySelector<HTMLElement>(`[data-composer="${CSS.escape(key)}"] textarea`)?.focus();
    } else {
      setComposers((all) => [...all, { key, target: fitted, fileLevel, initial, saved: initial, select }]);
    }
  };

  const editDraft = (draft: Draft) => {
    const p = placed().find((x) => x.draft.id === draft.id);
    const target: LineTarget = {
      path: draft.path,
      side: draft.side,
      line: p?.line ?? draft.line,
      startSide: draft.startSide,
      startLine: p?.startLine ?? draft.startLine,
      anchor: draft.anchor,
    };
    const key = `edit:${draft.id}`;
    setComposers((all) => [
      ...all.filter((c) => c.key !== key),
      {
        key,
        target,
        fileLevel: draft.fileLevel || Boolean(p?.lost),
        initial: draft.body,
        saved: draft.body,
        draft,
      },
    ]);
  };

  const restoreComposer = (composer: OpenComposer, body: string) =>
    setComposers((all) => [
      ...all.filter((c) => c.key !== composer.key),
      { ...composer, initial: body, select: undefined },
    ]);

  const closeComposer = (key: string) => setComposers((all) => all.filter((c) => c.key !== key));

  const draftFrom = (c: OpenComposer, body: string): Draft => ({
    id: c.draft?.id ?? crypto.randomUUID(),
    path: c.target.path,
    line: c.fileLevel ? 0 : c.target.line,
    startLine: c.fileLevel || c.target.startLine === c.target.line ? 0 : c.target.startLine,
    side: c.target.side,
    startSide: c.target.startSide,
    fileLevel: c.fileLevel,
    body,
    anchor: c.fileLevel ? "" : c.target.anchor,
    // An edited draft belongs to the user, also when an agent wrote it first.
    agent: "",
  });

  const putDraft = (d: Draft) =>
    setReviewDraft((r) => ({
      ...r,
      drafts: r.drafts.some((x) => x.id === d.id)
        ? r.drafts.map((x) => (x.id === d.id ? d : x))
        : [...r.drafts, d],
    }));

  const saveDraft = async (c: OpenComposer, body: string) => {
    const draft = draftFrom(c, body);
    const before = reviewDraft();
    putDraft(draft);
    closeComposer(c.key);
    try {
      await api.saveDraft(draft);
    } catch (e) {
      setReviewDraft(before);
      setComposers((all) => [...all, { ...c, initial: body }]);
      toastError(e);
    }
  };

  const deleteDraft = async (draft: Draft) => {
    setReviewDraft((r) => ({ ...r, drafts: r.drafts.filter((d) => d.id !== draft.id) }));
    toast("Draft deleted.", {
      action: {
        label: "Undo",
        run: () => {
          putDraft(draft);
          void api.saveDraft(draft).catch(toastError);
        },
      },
    });
    await api.deleteDraft(draft.id).catch(toastError);
  };

  /** Publishes one comment at once. The composer stays open when that fails. */
  const commentNow = async (c: OpenComposer, body: string) => {
    try {
      await api.commentNow(whole()!.to, draftFrom(c, body));
      closeComposer(c.key);
      if (c.draft) {
        setReviewDraft((r) => ({ ...r, drafts: r.drafts.filter((d) => d.id !== c.draft!.id) }));
        await api.deleteDraft(c.draft.id);
      }
      await loadConversation();
    } catch (e) {
      toastError(e);
    }
  };

  let bodyTimer = 0;
  const setReviewBody = (body: string) => {
    unsavedBody = true;
    setReviewDraft((r) => ({ ...r, body, bodyAgent: "" }));
    clearTimeout(bodyTimer);
    bodyTimer = window.setTimeout(async () => {
      await api.setReviewBody(body).catch(toastError);
      unsavedBody = reviewDraft().body !== body;
    }, BODY_DELAY);
  };

  const deleteAgentDrafts = async () => {
    const theirs = reviewDraft().drafts.filter((d) => d.agent);
    setReviewDraft((r) => ({ ...r, drafts: r.drafts.filter((d) => !d.agent) }));
    await Promise.all(theirs.map((d) => api.deleteDraft(d.id))).catch(toastError);
    toast(theirs.length === 1 ? "Deleted 1 draft." : `Deleted ${theirs.length} drafts.`);
  };

  // Conversation.

  const updateThread = (id: string, change: (t: Thread) => Thread) =>
    setConversation((c) => c && { ...c, threads: c.threads.map((t) => (t.id === id ? change(t) : t)) });

  /** Shows a change right away and takes it back when GitHub refuses it. */
  const optimistic = async (show: () => void, send: () => Promise<void>, reload = true) => {
    const before = conversation();
    show();
    try {
      await send();
      if (reload) {
        await loadConversation();
      }
    } catch (e) {
      setConversation(before);
      toastError(e);
      throw e;
    }
  };

  const ownComment = (body: string): Comment => ({
    id: `sending-${crypto.randomUUID()}`,
    restId: 0,
    author: { login: pull()?.viewer ?? "", avatar: "" },
    body,
    bodyHtml: "",
    createdAt: new Date().toISOString(),
    url: "",
    mine: true,
    pending: false,
  });

  const reply = (thread: Thread, body: string) =>
    optimistic(
      () => updateThread(thread.id, (t) => ({ ...t, comments: [...t.comments, ownComment(body)] })),
      () => api.reply(thread.comments[0].restId, body),
    );

  const resolve = (thread: Thread, resolved: boolean) =>
    optimistic(
      () => updateThread(thread.id, (t) => ({ ...t, resolved })),
      () => api.resolve(thread.id, resolved),
      false,
    ).catch(() => {});

  const addComment = (body: string) =>
    optimistic(
      () => setConversation((c) => c && { ...c, comments: [...c.comments, ownComment(body)] }),
      () => api.comment(body),
    );

  const changeComment = (comment: Comment, body: string | null) => {
    const change = (list: Comment[]) =>
      list.flatMap((c) => (c.id !== comment.id ? [c] : body === null ? [] : [{ ...c, body, bodyHtml: "" }]));
    const onCode = Boolean(conversation()?.threads.some((t) => t.comments.some((c) => c.id === comment.id)));
    return optimistic(
      () =>
        setConversation(
          (c) =>
            c && {
              ...c,
              comments: change(c.comments),
              threads: c.threads
                .map((t) => ({ ...t, comments: change(t.comments) }))
                .filter((t) => t.comments.length > 0),
            },
        ),
      () =>
        body === null
          ? api.deleteComment(comment.restId, onCode)
          : api.editComment(comment.restId, onCode, body),
    );
  };

  const people = createMemo(() => {
    const c = conversation();
    const pr = pull();
    const all = [
      pr?.author.login,
      ...(pr?.reviewers.filter((r) => !r.team).map((r) => r.login) ?? []),
      ...(c?.threads.flatMap((t) => t.comments.map((x) => x.author.login)) ?? []),
      ...(c?.comments.map((x) => x.author.login) ?? []),
    ];
    return [...new Set(all)].filter((p): p is string => Boolean(p) && p !== pr?.viewer);
  });

  const unresolved = createMemo(() => conversation()?.threads.filter((t) => !t.resolved) ?? []);

  // Viewed files.

  const setFileViewed = (path: string, value: boolean) => {
    ownViews++;
    setViewed((v) => {
      const next = new Set(v);
      if (value) {
        next.add(path);
      } else {
        next.delete(path);
      }
      return next;
    });
    const sha = whole()?.files.find((f) => f.path === path)?.sha ?? "";
    void api.setViewed(pull()?.id ?? "", path, sha, value).catch(toastError);
  };

  // Finishing.

  const submit = async (event: ReviewEvent, body: string): Promise<boolean> => {
    clearTimeout(bodyTimer);
    setBusy(true);
    try {
      await api.submit({ event, body, sha: whole()?.to ?? "", drafts: placed().map(draftToSend) });
      unsavedBody = false;
      setReviewDraft(EMPTY_REVIEW);
      const done = {
        APPROVE: "Approved.",
        REQUEST_CHANGES: "Changes requested.",
        COMMENT: "Review submitted.",
      };
      toast(done[event]);
      void refresh();
      return true;
    } catch (e) {
      // GitHub may have accepted a part of the comments.
      void loadDrafts().catch(() => {});
      toastError(e);
      return false;
    } finally {
      setBusy(false);
    }
  };

  const act = async (run: () => Promise<void>, done: string) => {
    setBusy(true);
    try {
      await run();
      toast(done);
      await refresh();
    } catch (e) {
      toastError(e);
    } finally {
      setBusy(false);
    }
  };

  const files = new Map<string, Promise<FileText>>();
  /** Loads a file once per commit. An empty sha means the head. */
  const file = (path: string, sha = whole()?.to ?? ""): Promise<FileText> => {
    const key = `${sha}:${path}`;
    let found = files.get(key);
    if (!found) {
      found = api.file(path, sha);
      files.set(key, found);
      found.catch(() => files.delete(key));
    }
    return found;
  };

  createEffect(
    () => whole()?.to,
    () => files.clear(),
    { defer: true },
  );

  const colors = new Map<string, Promise<DiffTokens | undefined>>();
  /** Loads the colors of a file in the full diff once. Code without them is still readable. */
  const tokensOf = (path: string): Promise<DiffTokens | undefined> => {
    const id = whole()?.id;
    if (!id) {
      return Promise.resolve(undefined);
    }
    const key = `${id}:${path}`;
    let found = colors.get(key);
    if (!found) {
      found = api.tokens(id, path).catch(() => undefined);
      colors.set(key, found);
    }
    return found;
  };

  return {
    ref,
    api,
    pull,
    conversation,
    whole,
    diff,
    range,
    ignoreWhitespace,
    viewed,
    changedSinceViewed,
    reviewDraft,
    reviewStarted,
    placed,
    arrivedDrafts,
    composers,
    error,
    busy,
    newerHead,
    repo,
    tree,
    order,
    people,
    unresolved,
    endsAtHead,
    startsAtBase,
    canShowSince,
    refresh,
    setRange,
    toggleWhitespace,
    stepCommit,
    openComposer,
    suggestionFor,
    editDraft,
    closeComposer,
    restoreComposer,
    saveDraft,
    deleteDraft,
    deleteAgentDrafts,
    commentNow,
    setReviewBody,
    reply,
    resolve,
    addComment,
    changeComment,
    setFileViewed,
    submit,
    merge: (method: string) => act(() => api.merge(method, whole()!.to), "Merged."),
    setOpen: (open: boolean) => act(() => api.setOpen(open), open ? "Reopened." : "Closed."),
    setDraft: (draft: boolean) =>
      act(() => api.setDraft(pull()!.id, draft), draft ? "Converted to draft." : "Ready for review."),
    file,
    tokensOf,
  };
}
