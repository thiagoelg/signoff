import {
  createDeferred,
  createEffect,
  createMemo,
  createSignal,
  Match,
  onSettled,
  Show,
  Switch,
  untrack,
} from "solid-js";
import type { CodeQuery, Diff, DiffFile, PRRef, ReviewEvent, Thread } from "~/api";
import { type DiffMatch, type DiffRow, DiffView } from "~/diff";
import { createMount } from "~/lib/mount";
import {
  changeSettings,
  currentSettings,
  openBoard,
  openPull,
  registerCommands,
  reviewQueue,
  setOpenedPull,
} from "~/state";
import { type Metrics, measureFont, type Point, qualifierOf, type Word } from "~/text";
import {
  Banner,
  BusyLine,
  Button,
  Count,
  dropToastActions,
  Empty,
  openMenu,
  Panel,
  PanelResizer,
  Tab,
  TabBar,
  toast,
  toastError,
} from "~/ui";
import { type CodeAccess, CodePanel } from "./code/code-panel";
import { createFinder, FindBar } from "./code/find-bar";
import { FileFinder, type FinderKind, SymbolFinder, TextFinder } from "./code/finders";
import { createHover, HoverView } from "./code/hover";
import { ServersDialog } from "./code/servers";
import { reviewCommands } from "./commands";
import { FileHeader } from "./files/file-header";
import { createMenus } from "./files/menus";
import { createWidgets } from "./files/widgets";
import { FinishDialog } from "./finish/finish";
import { Footer } from "./footer";
import { createNavigator } from "./navigator";
import { Overview } from "./overview/overview";
import { createOverviewState } from "./overview/state";
import s from "./screen.module.css";
import { Commits } from "./sidebar/commits";
import { FileTree } from "./sidebar/file-tree";
import { createReviewStore, type ReviewStore } from "./store";
import type { ThreadHandles } from "./thread/thread";

const codeFont = (): string => {
  const mono = getComputedStyle(document.documentElement).getPropertyValue("--mono").trim();
  const chosen = currentSettings().fontFamily;
  return chosen ? `"${chosen}", ${mono}` : mono;
};

/** Narrower than this, two columns are too small to read. */
const MIN_SPLIT_WIDTH = 860;

export function ReviewScreen(props: { pull: PRRef }) {
  const font = createMemo(() => ({
    size: currentSettings().fontSize,
    family: codeFont(),
    tab: currentSettings().tabSize,
  }));
  const metrics = createDeferred<Metrics | undefined>(
    () => measureFont(font().family, font().size, font().tab),
    { loadingValue: undefined },
  );
  return <Show when={metrics()}>{(m) => <Screen pull={props.pull} metrics={m()} />}</Show>;
}

function Screen(props: { pull: PRRef; metrics: Metrics }) {
  // Another pull request gets a screen of its own.
  const store = createReviewStore(untrack(() => props.pull));
  const mount = createMount();
  let host!: HTMLDivElement;
  let codeAccess: CodeAccess | undefined;
  const [treeOpen, setTreeOpen] = createSignal(true);
  const [current, setCurrent] = createSignal("");
  const [finishing, setFinishing] = createSignal<ReviewEvent | null>(null);
  const [finding, setFinding] = createSignal<FinderKind | null>(null);
  const [showServers, setShowServers] = createSignal(false);
  const [cursorThread, setCursorThread] = createSignal<string>();
  const card = createHover(store);
  const overview = createOverviewState(store);
  const diffThreads: ThreadHandles = new Map();
  const [width, setWidth] = createSignal(1200);

  // Code questions.

  const queryAt = (at: Point<DiffRow>, word: Word, text: string): CodeQuery => {
    const line = view.lineAt(at.row, at.pane);
    const inHead = line?.side === "RIGHT" && store.endsAtHead();
    return {
      path: at.row.file.path,
      line: inHead ? line.line : 0,
      column: word.start,
      word: word.text,
      qualifier: qualifierOf(text, word),
    };
  };

  // The diff.

  const metrics = untrack(() => props.metrics);
  const view: DiffView = new DiffView(metrics, {
    cursor: (at) => {
      setCurrent(at.row.file.path);
      const key = view.widgetsAtCursor().find((k) => k.startsWith("thread:"));
      setCursorThread(key?.slice("thread:".length));
    },
    follow: (at, word) => {
      nav.enter("diff");
      void nav.definition(queryAt(at, word, view.textOf(at.row, at.pane) ?? ""));
    },
    hover: (at, word) => {
      const text = at && view.textOf(at.row, at.pane);
      if (at && word && text) {
        void card.show(queryAt(at, word, text), view.rectOf(at, word));
      } else {
        card.hide();
      }
    },
    menu: (_at, e) => openMenu({ x: e.clientX, y: e.clientY }, menus.line()),
    header: (file, el, collapsed) => mountHeader(file, el, collapsed),
    comment: (target) => store.openComposer(target),
    moved: (to) => nav.moved(to),
    needTokens: (path) => loadTokens(path),
    needText: (path) =>
      store.file(path, store.diff()?.to).catch((e) => {
        toastError(e);
        throw e;
      }),
    needOmitted: (path) => {
      toast("Computing the diff on this machine…");
      store.api
        .omitted(path)
        .then((f) => view.replaceFile(f))
        .catch(toastError);
    },
    currentFile: (path) => setCurrent(path),
  });

  let roughTokens = false;
  const loadTokens = async (path: string) => {
    const diff = store.diff();
    if (!diff) {
      return;
    }
    try {
      const tokens = await store.api.tokens(diff.id, path);
      if (store.diff()?.id === diff.id) {
        roughTokens = roughTokens || !tokens.exact;
        view.setTokens(path, tokens);
      }
    } catch {
      // Without colors the diff is still readable.
    }
  };

  const nav = createNavigator(store, {
    goTo: (path, side, line, unit) => view.goTo(path, side, line, unit, true),
    goToFile: (path) => {
      view.goToFile(path);
      return view.has(path);
    },
    place: () => {
      const at = view.cursor && view.lineAt(view.cursor.row, view.cursor.pane);
      return at
        ? { view: "diff", path: at.path, side: at.side, line: at.line, unit: view.cursor?.unit ?? 0 }
        : null;
    },
    focus: () => view.root.focus({ preventScroll: true }),
  });

  const finder = createFinder<DiffMatch>({
    search: (m, changedOnly) => view.search(m, changedOnly),
    show: (m, hit) => view.showMatch(m, hit),
    clear: () => view.setMatcher(null, null),
    selectedText: () => view.selectedText(),
    focus: () => view.root.focus({ preventScroll: true }),
    startAt: (matches) => {
      const at = view.cursor && view.lineAt(view.cursor.row, view.cursor.pane);
      const order = store.order();
      const from = order.indexOf(at?.path ?? "");
      const i = matches.findIndex(
        (m) => order.indexOf(m.path) > from || (m.path === at?.path && m.line >= (at?.line ?? 0)),
      );
      return Math.max(0, i);
    },
  });

  const commentOnFile = (path: string) => {
    view.setCollapsed(path, false);
    store.openComposer(
      { path, side: "RIGHT", line: 0, startSide: "RIGHT", startLine: 0, anchor: "" },
      { fileLevel: true },
    );
    view.showFileStart(path);
  };

  const toggleViewed = (path: string, advance = false) => {
    const value = !store.viewed().has(path);
    store.setFileViewed(path, value);
    view.setCollapsed(path, value);
    if (advance && value) {
      const order = store.order();
      const rest = [...order.slice(order.indexOf(path) + 1), ...order.slice(0, order.indexOf(path))];
      const next = rest.find((p) => !store.viewed().has(p));
      if (next) {
        view.goToFile(next);
      } else {
        toast("All files viewed.", {
          action: { label: "Finish review", run: () => setFinishing("APPROVE") },
        });
      }
    }
  };

  const compose = (options: { suggest?: boolean } = {}) => {
    const target = view.target(options.suggest);
    if (target) {
      store.openComposer(target, options);
    } else {
      toast(
        options.suggest && view.target()
          ? "A suggestion needs lines that still exist in the new version."
          : "Move the cursor to a line first.",
      );
    }
  };

  const mountHeader = (file: DiffFile, el: HTMLElement, startsCollapsed: boolean) => {
    const [collapsed, setCollapsed] = createSignal(startsCollapsed);
    const dispose = mount(
      () => (
        <FileHeader
          store={store}
          file={file}
          collapsed={collapsed()}
          onFold={() => view.setCollapsed(file.path, !collapsed())}
          onOpen={() => nav.openCode(file.path, 1)}
          onComment={() => commentOnFile(file.path)}
          onViewed={() => toggleViewed(file.path)}
        />
      ),
      el,
    );
    return { setCollapsed, dispose };
  };

  const menus = createMenus({ store, view, nav, query: queryAt, compose, commentOnFile, toggleViewed });

  registerCommands(() =>
    reviewCommands({
      store,
      view,
      nav,
      finder,
      code: () => (codeAccess?.view.root.contains(document.activeElement) ? codeAccess : undefined),
      query: queryAt,
      compose,
      commentOnFile,
      toggleViewed,
      copyLink: menus.copyLink,
      finish: setFinishing,
      find: setFinding,
      toggleTree: () => setTreeOpen((v) => !v),
      showServers: () => setShowServers(true),
      card,
      overview,
      diffThreads,
      cursorThread,
    }),
  );

  onSettled(() => {
    const observer = new ResizeObserver(() => setWidth(host.clientWidth));
    observer.observe(host);
    view.root.addEventListener("focus", () => nav.enter("diff"));
    return () => {
      observer.disconnect();
      view.destroy();
      setOpenedPull(undefined);
      dropToastActions();
    };
  });
  createEffect(
    () => store.pull(),
    (pull) => {
      setOpenedPull(pull);
    },
  );

  createEffect(
    () => props.metrics,
    (m) => view.setMetrics(m),
    { defer: true },
  );
  createEffect(
    () => currentSettings().layout === "split" && width() >= MIN_SPLIT_WIDTH,
    (split) => view.setSplit(split),
  );

  const showDiff = (diff: Diff, order: string[]) => {
    const at = view.cursor && view.lineAt(view.cursor.row, view.cursor.pane);
    roughTokens = false;
    view.setDiff(diff, order, (f) => store.viewed().has(f.path) || f.generated);
    if (at && view.has(at.path)) {
      if (!view.goTo(at.path, at.side, at.line)) {
        view.goToFile(at.path);
      }
    } else if (order[0]) {
      setCurrent(order[0]);
    }
  };
  const widgets = createWidgets({ store, nav, handles: diffThreads, selected: cursorThread });
  createEffect(
    () => ({ diff: store.diff(), order: store.order(), widgets: widgets() }),
    // The view asks for the current state while it renders, and gets later changes from other effects.
    (now, before) =>
      untrack(() => {
        if (now.diff && (now.diff !== before?.diff || now.order !== before.order)) {
          showDiff(now.diff, now.order);
        }
        view.setWidgets(now.widgets);
      }),
  );

  createEffect(
    () => store.viewed(),
    (now, before) => {
      for (const path of now) {
        if (!before?.has(path)) {
          view.setCollapsed(path, true);
        }
      }
    },
  );

  createEffect(
    () => nav.page(),
    (page) => {
      card.hide();
      if (page === "overview") {
        overview.focus();
      }
    },
  );

  createEffect(
    () => store.arrivedDrafts(),
    (added) => {
      const count = added.length === 1 ? "a comment" : `${added.length} comments`;
      toast(`${added[0].agent} drafted ${count}.`, {
        action: { label: "Show", run: () => showDraft(added[0].id) },
      });
    },
    { defer: true },
  );

  createEffect(
    () => store.composers().length,
    (now, before = 0) => {
      if (now < before) {
        view.clearSelection();
        view.root.focus({ preventScroll: true });
      }
    },
  );

  // The mirror allows exact colors, which the first ones were not.
  createEffect(
    () => store.repo(),
    (r) => {
      if (roughTokens && (r?.state === "mirrored" || r?.state === "ready")) {
        roughTokens = false;
        view.invalidateTokens();
      }
    },
  );

  const showDraft = (id: string) => {
    nav.showFiles();
    view.revealWidget(`draft:${id}`);
  };
  const finderProps = { store, nav, onFile: nav.openFile, onClose: () => setFinding(null) };

  const showThread = (t: Thread) => {
    if (!t.outdated && view.revealWidget(`thread:${t.id}`)) {
      nav.showFiles();
    } else {
      nav.openFile(t.path);
    }
  };

  const finished = (next: boolean) => {
    setFinishing(null);
    if (next) {
      const queue = reviewQueue();
      const i = queue.findIndex((p) => p.url === store.pull()?.url);
      const target = queue[(i + 1) % queue.length];
      if (target && target.url !== store.pull()?.url) {
        openPull(target);
      } else {
        openBoard();
      }
    }
  };

  const talkCount = () => store.unresolved().length + (store.conversation()?.comments.length ?? 0);

  return (
    <div
      class={s.screen}
      style={{
        "--line-height": `${props.metrics.lineHeight}px`,
        "--char": `${props.metrics.charWidth}px`,
        "--code-font": codeFont(),
        "tab-size": currentSettings().tabSize,
      }}
    >
      <BusyLine busy={store.busy() || nav.searching()} />
      <Show when={store.newerHead()}>
        <Banner
          action={
            <Button size="small" keys="R" onClick={store.refresh}>
              Show them
            </Button>
          }
        >
          New commits were pushed.
        </Banner>
      </Show>
      <div class={s.panels}>
        <Show when={treeOpen()}>
          <aside class={s.sidebar} style={{ width: `${currentSettings().treeWidth}px` }}>
            <FileTree
              store={store}
              current={nav.page() === "files" ? current() : ""}
              onOpen={nav.openFile}
              fileMenu={menus.file}
            />
            <Commits store={store} nav={nav} />
          </aside>
          <PanelResizer
            side="left"
            width={currentSettings().treeWidth}
            onChange={(treeWidth) => changeSettings({ treeWidth })}
          />
        </Show>
        <Panel label="Pull request" fill>
          <TabBar
            label="Pages"
            nextKey="o"
            onNext={nav.switchPage}
            tabs={
              <>
                <Tab
                  active={nav.page() === "overview"}
                  count={talkCount()}
                  onClick={() => nav.setPage("overview")}
                >
                  Overview
                </Tab>
                <Tab
                  active={nav.page() === "files"}
                  count={store.diff()?.files.length}
                  onClick={nav.showFiles}
                >
                  Files
                </Tab>
              </>
            }
            end={
              <>
                <Show when={nav.page() === "files"}>
                  <ShownRange store={store} />
                  <Button
                    keys="w"
                    pressed={store.ignoreWhitespace()}
                    hint="Leaves out changes that only touch whitespace"
                    onClick={store.toggleWhitespace}
                  >
                    {store.ignoreWhitespace() ? "Whitespace hidden" : "Whitespace"}
                  </Button>
                  <Button
                    keys="m"
                    hint="Switches between one and two columns"
                    onClick={() =>
                      changeSettings({ layout: currentSettings().layout === "split" ? "unified" : "split" })
                    }
                  >
                    {currentSettings().layout === "split" ? "Unified" : "Split"}
                  </Button>
                </Show>
                <Button variant="main" keys="mod+Enter" onClick={() => setFinishing("COMMENT")}>
                  Finish review
                  <Show when={store.reviewDraft().drafts.length}>{(n) => <Count value={n()} strong />}</Show>
                </Button>
              </>
            }
          />
          <div class={s.pages}>
            <div class={[s.page, { [s.away]: nav.page() !== "files" }]}>
              <FindBar finder={finder} canLimit onSearchRepo={(text) => nav.search(text)} />
              <div
                class={s.diff}
                ref={(el) => {
                  host = el;
                  el.append(view.element);
                }}
                style={{ "font-size": `${currentSettings().fontSize}px` }}
              />
              <Show when={store.diff()?.files.length === 0}>
                <div class={s.cover}>
                  <Empty title="No changes to show">
                    <p>This range contains no changes to the files of the pull request.</p>
                  </Empty>
                </div>
              </Show>
              <Show when={!store.diff() && !store.error()}>
                <p class={s.loading}>Loading the diff…</p>
              </Show>
            </div>
            <div class={[s.page, { [s.away]: nav.page() !== "overview" }]}>
              <Overview store={store} nav={nav} state={overview} onThread={showThread} />
              <Show when={!store.pull() && !store.error()}>
                <p class={s.loading}>Loading the pull request…</p>
              </Show>
            </div>
            <Show when={store.error()}>
              {(message) => (
                <div class={s.cover}>
                  <Empty title="This pull request could not be loaded">
                    <p>{message()}</p>
                    <Button variant="solid" keys="R" onClick={store.refresh}>
                      Try again
                    </Button>
                  </Empty>
                </div>
              )}
            </Show>
          </div>
        </Panel>
        <Show when={nav.codeOpen() && nav.page() === "files"}>
          <PanelResizer
            side="right"
            width={currentSettings().panelWidth}
            onChange={(panelWidth) => changeSettings({ panelWidth })}
          />
          <aside class={s.sidebar} style={{ width: `${currentSettings().panelWidth}px` }}>
            <CodePanel
              store={store}
              nav={nav}
              metrics={props.metrics}
              register={(a) => {
                codeAccess = a;
              }}
              onHover={(h) => {
                if (h) {
                  void card.show(
                    {
                      path: h.path,
                      line: h.at.row.line,
                      column: h.word.start,
                      word: h.word.text,
                      qualifier: qualifierOf(h.text, h.word),
                    },
                    h.rect,
                  );
                } else {
                  card.hide();
                }
              }}
            />
          </aside>
        </Show>
      </div>
      <Footer store={store} nav={nav} onServers={() => setShowServers(true)} />
      <HoverView card={card} />
      <Show when={finishing()}>
        {(event) => (
          <FinishDialog
            store={store}
            event={event()}
            onDraft={(id) => {
              setFinishing(null);
              showDraft(id);
            }}
            onDone={finished}
            onClose={() => setFinishing(null)}
          />
        )}
      </Show>
      <Switch>
        <Match when={finding() === "files"}>
          <FileFinder {...finderProps} />
        </Match>
        <Match when={finding() === "symbols"}>
          <SymbolFinder {...finderProps} />
        </Match>
        <Match when={finding() === "text"}>
          <TextFinder {...finderProps} />
        </Match>
      </Switch>
      <Show when={showServers()}>
        <ServersDialog store={store} onClose={() => setShowServers(false)} />
      </Show>
    </div>
  );
}

/** Reminds the user that the diff does not show the whole pull request. */
function ShownRange(props: { store: ReviewStore }) {
  const label = () => {
    const r = props.store.range();
    if (r.kind === "since") {
      return "New since your review";
    }
    return r.kind === "commits" ? (props.store.pull()?.commits[r.to]?.headline ?? "") : "";
  };
  return (
    <Show when={label()}>
      <span class={s.range}>
        <span class="clip" title={label()}>
          {label()}
        </span>
      </span>
      <Button keys="1" onClick={() => props.store.setRange({ kind: "all" })}>
        All changes
      </Button>
    </Show>
  );
}
