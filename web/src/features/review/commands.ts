import type { CodeQuery, ReviewEvent, Thread } from "~/api";
import type { DiffRow, DiffView } from "~/diff";
import { type Command, changeSettings, currentSettings, openBoard } from "~/state";
import { type Point, qualifierOf, type Word } from "~/text";
import { goBack, toast } from "~/ui";
import type { CodeAccess } from "./code/code-panel";
import type { Finder } from "./code/find-bar";
import type { FinderKind } from "./code/finders";
import type { HoverCard } from "./code/hover";
import type { Navigator } from "./navigator";
import type { OverviewState } from "./overview/state";
import type { ReviewStore } from "./store";
import type { ThreadHandle, ThreadHandles } from "./thread/thread";

interface Context {
  store: ReviewStore;
  view: DiffView;
  nav: Navigator;
  finder: Finder;
  /** The code panel, while it has the focus. */
  code: () => CodeAccess | undefined;
  query: (at: Point<DiffRow>, word: Word, text: string) => CodeQuery;
  compose: (options?: { suggest?: boolean }) => void;
  commentOnFile: (path: string) => void;
  toggleViewed: (path: string, advance?: boolean) => void;
  copyLink: () => void;
  finish: (event: ReviewEvent) => void;
  find: (what: FinderKind) => void;
  toggleTree: () => void;
  showServers: () => void;
  card: HoverCard;
  overview: OverviewState;
  /** The threads that stand in the diff. */
  diffThreads: ThreadHandles;
  cursorThread: () => string | undefined;
}

const NO_THREAD = "No thread is selected. The . key goes to the next one.";

/** The commands of the lists below that need the diff on the screen. */
const FILES_ONLY = new Set([
  "review.comment",
  "review.suggest",
  "review.comment-file",
  "review.extend",
  "review.extend-back",
  "review.delete-draft",
  "review.viewed",
  "code.definition",
  "code.usages",
  "code.hover",
  "code.open",
  "view.layout",
  "view.whitespace",
  "view.fold",
  "view.expand",
  "view.expand-all",
  "view.select-all",
  "pull.copy-link",
]);

/** Turns commands off while another page is open: all of a list, or the ones in `ids`. */
function only(isOpen: () => boolean, list: Command[], ids?: ReadonlySet<string>): Command[] {
  return list.map((c) =>
    ids && !ids.has(c.id) ? c : { ...c, enabled: () => isOpen() && c.enabled?.() !== false },
  );
}

/** Every action of the review screen. The help screen and the palette list them too. */
export function reviewCommands(x: Context): Command[] {
  const { store, view, nav, overview } = x;
  const onFiles = () => nav.page() === "files";
  const onOverview = () => nav.page() === "overview";
  const active = () => x.code()?.view ?? view;
  const withWord = (run: (q: CodeQuery, rect: DOMRect) => void) => () => {
    const code = x.code();
    if (code) {
      const w = code.view.cursorWord();
      if (w) {
        const query = { path: code.path(), line: w.at.row.line, column: w.word.start, word: w.word.text };
        run({ ...query, qualifier: qualifierOf(w.text, w.word) }, code.view.rectOf(w.at, w.word));
        return;
      }
    } else {
      const w = view.cursorWord();
      if (w) {
        run(x.query(w.at, w.word, w.text), view.rectOf(w.at, w.word));
        return;
      }
    }
    toast("Move the cursor to a name first, with H and L.");
  };
  const onPath = (run: (path: string) => void) => () => {
    if (view.currentPath) {
      run(view.currentPath);
    }
  };
  const line = (delta: number) => () => {
    active().clearSelection();
    active().moveCursor(delta);
  };
  const draftAtCursor = () => {
    const key = view.widgetsAtCursor().find((k) => k.startsWith("draft:"));
    return store.reviewDraft().drafts.find((d) => `draft:${d.id}` === key);
  };
  const selectedThread = () => {
    const id = onFiles() ? x.cursorThread() : overview.selected();
    return store.conversation()?.threads.find((t) => t.id === id);
  };
  const withThread = (run: (thread: Thread, handle: ThreadHandle) => void) => () => {
    const thread = selectedThread();
    const handle = thread && (onFiles() ? x.diffThreads : overview.handles).get(thread.id);
    if (handle) {
      run(thread, handle);
    } else {
      toast(NO_THREAD);
    }
  };
  const editComment = withThread((_, handle) => {
    if (!handle.editLatest()) {
      toast("None of the comments in this thread are yours.");
    }
  });

  const move: Command[] = [
    { id: "move.down", title: "Next line", group: "Move", keys: ["j", "ArrowDown"], run: line(1) },
    { id: "move.up", title: "Previous line", group: "Move", keys: ["k", "ArrowUp"], run: line(-1) },
    {
      id: "move.change",
      title: "Next change",
      group: "Move",
      keys: ["n"],
      run: () => view.stepChange(1),
    },
    {
      id: "move.change-back",
      title: "Previous change",
      group: "Move",
      keys: ["p"],
      run: () => view.stepChange(-1),
    },
    {
      id: "move.file",
      title: "Next file",
      group: "Move",
      keys: ["]", "mod+ArrowDown"],
      run: () => view.stepFile(1),
    },
    {
      id: "move.file-back",
      title: "Previous file",
      group: "Move",
      keys: ["[", "mod+ArrowUp"],
      run: () => view.stepFile(-1),
    },
    {
      id: "move.thread",
      title: "Next comment",
      group: "Move",
      keys: ["."],
      run: () => view.stepWidget(1, (k) => !k.startsWith("compose:")),
    },
    {
      id: "move.thread-back",
      title: "Previous comment",
      group: "Move",
      keys: [","],
      run: () => view.stepWidget(-1, (k) => !k.startsWith("compose:")),
    },
    {
      id: "move.word",
      title: "Next name in the line",
      group: "Move",
      keys: ["l", "ArrowRight"],
      run: () => active().moveWord(1),
    },
    {
      id: "move.word-back",
      title: "Previous name in the line",
      group: "Move",
      keys: ["h", "ArrowLeft"],
      run: () => active().moveWord(-1),
    },
    {
      id: "move.page",
      title: "Page down",
      group: "Move",
      keys: ["Space", "PageDown"],
      run: () => active().scrollPage(1),
    },
    {
      id: "move.page-back",
      title: "Page up",
      group: "Move",
      keys: ["shift+Space", "PageUp"],
      run: () => active().scrollPage(-1),
    },
    {
      id: "move.top",
      title: "Start",
      group: "Move",
      keys: ["g g", "Home"],
      run: () => active().scrollToEdge("top"),
    },
    {
      id: "move.end",
      title: "End",
      group: "Move",
      keys: ["G", "End"],
      run: () => active().scrollToEdge("bottom"),
    },
  ];

  const talk: Command[] = [
    {
      id: "talk.down",
      title: "Scroll the overview",
      group: "Move",
      keys: ["j", "ArrowDown"],
      run: () => overview.scrollBy(1),
    },
    {
      id: "talk.up",
      title: "Scroll the overview up",
      group: "Move",
      keys: ["k", "ArrowUp"],
      run: () => overview.scrollBy(-1),
    },
    {
      id: "talk.page",
      title: "Page down in the overview",
      group: "Move",
      keys: ["Space", "PageDown"],
      run: () => overview.scrollPage(1),
    },
    {
      id: "talk.page-back",
      title: "Page up in the overview",
      group: "Move",
      keys: ["shift+Space", "PageUp"],
      run: () => overview.scrollPage(-1),
    },
    {
      id: "talk.top",
      title: "Start of the overview",
      group: "Move",
      keys: ["g g", "Home"],
      run: () => overview.scrollToEdge("top"),
    },
    {
      id: "talk.end",
      title: "End of the overview",
      group: "Move",
      keys: ["G", "End"],
      run: () => overview.scrollToEdge("bottom"),
    },
    {
      id: "talk.thread",
      title: "Next open thread",
      group: "Move",
      keys: ["."],
      run: () => overview.step(1),
    },
    {
      id: "talk.thread-back",
      title: "Previous open thread",
      group: "Move",
      keys: [","],
      run: () => overview.step(-1),
    },
    {
      id: "talk.comment",
      title: "Comment on the pull request",
      group: "Review",
      keys: ["c"],
      run: overview.focusComment,
    },
  ];

  const history: Command[] = [
    { id: "move.back", title: "Go back", group: "Move", keys: ["alt+ArrowLeft", "Backspace"], run: nav.back },
    { id: "move.forward", title: "Go forward", group: "Move", keys: ["alt+ArrowRight"], run: nav.forward },
  ];

  const review: Command[] = [
    {
      id: "review.comment",
      title: "Comment on the line or selection",
      group: "Review",
      keys: ["c"],
      run: () => x.compose(),
    },
    {
      id: "review.suggest",
      title: "Suggest a change",
      group: "Review",
      keys: ["s"],
      run: () => x.compose({ suggest: true }),
    },
    {
      id: "review.comment-file",
      title: "Comment on the file",
      group: "Review",
      keys: ["C"],
      run: onPath(x.commentOnFile),
    },
    {
      id: "review.extend",
      title: "Select one more line",
      group: "Review",
      keys: ["J", "shift+ArrowDown"],
      run: () => view.extendSelection(1),
    },
    {
      id: "review.extend-back",
      title: "Select one line up",
      group: "Review",
      keys: ["K", "shift+ArrowUp"],
      run: () => view.extendSelection(-1),
    },
    {
      id: "review.reply",
      title: "Reply to the thread",
      group: "Review",
      keys: ["r"],
      run: withThread((_, handle) => handle.reply()),
    },
    {
      id: "review.resolve",
      title: "Resolve or reopen the thread",
      group: "Review",
      keys: ["x"],
      run: withThread((thread) => {
        if (thread.canResolve) {
          void store.resolve(thread, !thread.resolved);
        }
      }),
    },
    {
      id: "review.edit-draft",
      title: "Edit your comment",
      group: "Review",
      keys: ["Enter"],
      run: () => {
        const draft = onFiles() ? draftAtCursor() : undefined;
        if (draft) {
          store.editDraft(draft);
        } else {
          editComment();
        }
      },
    },
    {
      id: "review.delete-draft",
      title: "Delete the draft",
      group: "Review",
      keys: ["Delete"],
      run: () => {
        const draft = draftAtCursor();
        if (draft) {
          void store.deleteDraft(draft);
        }
      },
    },
    {
      id: "review.viewed",
      title: "Mark the file as viewed and go on",
      group: "Review",
      keys: ["v"],
      run: onPath((p) => x.toggleViewed(p, true)),
    },
    {
      id: "review.finish",
      title: "Finish the review",
      group: "Review",
      keys: ["mod+Enter"],
      run: () => x.finish("COMMENT"),
    },
    {
      id: "review.delete-agent-drafts",
      title: "Delete all drafts written by agents",
      group: "Review",
      enabled: () => store.reviewDraft().drafts.some((d) => d.agent),
      run: () => void store.deleteAgentDrafts(),
    },
    { id: "review.approve", title: "Approve", group: "Review", keys: ["a"], run: () => x.finish("APPROVE") },
    {
      id: "review.request-changes",
      title: "Request changes",
      group: "Review",
      keys: ["A"],
      run: () => x.finish("REQUEST_CHANGES"),
    },
  ];

  const code: Command[] = [
    {
      id: "code.definition",
      title: "Go to definition",
      group: "Code",
      keys: ["d", "F12"],
      run: withWord((q) => void nav.definition(q)),
    },
    {
      id: "code.usages",
      title: "Find usages",
      group: "Code",
      keys: ["u", "shift+F12"],
      run: withWord((q) => void nav.references(q)),
    },
    {
      id: "code.hover",
      title: "Show the signature",
      group: "Code",
      keys: ["i"],
      run: withWord((q, rect) => void x.card.show(q, rect)),
    },
    {
      id: "code.open",
      title: "Open the whole file",
      group: "Code",
      keys: ["f"],
      run: () => {
        const at = view.cursor && view.lineAt(view.cursor.row, view.cursor.pane);
        if (view.currentPath) {
          nav.openCode(view.currentPath, at?.path === view.currentPath && at.side === "RIGHT" ? at.line : 1);
        }
      },
    },
    {
      id: "code.files",
      title: "Go to file",
      group: "Code",
      keys: ["t", "mod+p"],
      run: () => x.find("files"),
    },
    { id: "code.symbols", title: "Go to symbol", group: "Code", keys: ["T"], run: () => x.find("symbols") },
    {
      id: "code.search",
      title: "Search the repository",
      group: "Code",
      keys: ["mod+shift+f"],
      run: () => x.find("text"),
    },
    { id: "code.servers", title: "Language servers", group: "Code", run: x.showServers },
  ];

  const show: Command[] = [
    {
      id: "view.find",
      title: "Find in the diff",
      group: "View",
      keys: ["/", "mod+f"],
      whileTyping: true,
      run: () => {
        const panel = x.code();
        if (panel) {
          panel.find();
        } else {
          nav.showFiles();
          x.finder.open();
        }
      },
    },
    { id: "view.tree", title: "Show or hide the files", group: "View", keys: ["b"], run: x.toggleTree },
    {
      id: "view.overview",
      title: "Switch between the overview and the files",
      group: "View",
      keys: ["o"],
      run: () => (onFiles() ? nav.setPage("overview") : nav.showFiles()),
    },
    {
      id: "view.layout",
      title: "Switch between split and unified",
      group: "View",
      keys: ["m"],
      run: () => changeSettings({ layout: currentSettings().layout === "split" ? "unified" : "split" }),
    },
    {
      id: "view.whitespace",
      title: "Show or hide whitespace changes",
      group: "View",
      keys: ["w"],
      run: () => void store.toggleWhitespace(),
    },
    {
      id: "view.fold",
      title: "Fold or unfold the file",
      group: "View",
      keys: ["z"],
      run: onPath((p) => view.setCollapsed(p, !view.isCollapsed(p))),
    },
    {
      id: "view.expand",
      title: "Show more context",
      group: "View",
      keys: ["e"],
      run: () => view.expandAtCursor(false),
    },
    {
      id: "view.expand-all",
      title: "Show all context here",
      group: "View",
      keys: ["E"],
      run: () => view.expandAtCursor(true),
    },
    {
      id: "view.all",
      title: "Show all changes",
      group: "View",
      keys: ["1"],
      run: () => nav.showRange({ kind: "all" }),
    },
    {
      id: "view.since",
      title: "Show changes since your last review",
      group: "View",
      keys: ["2"],
      enabled: store.canShowSince,
      run: () => nav.showRange({ kind: "since" }),
    },
    { id: "view.commit", title: "Next commit", group: "View", keys: ["}"], run: () => nav.stepCommit(1) },
    {
      id: "view.commit-back",
      title: "Previous commit",
      group: "View",
      keys: ["{"],
      run: () => nav.stepCommit(-1),
    },
    {
      id: "view.select-all",
      title: "Select everything",
      group: "View",
      keys: ["mod+a"],
      run: () => active().selectAll(),
    },
    {
      id: "pull.refresh",
      title: "Refresh",
      group: "Pull request",
      keys: ["R"],
      run: () => void store.refresh(),
    },
    {
      id: "pull.copy-link",
      title: "Copy link to the line",
      group: "Pull request",
      keys: ["y"],
      run: x.copyLink,
    },
    {
      id: "pull.github",
      title: "Open on GitHub",
      group: "Pull request",
      keys: ["g h"],
      run: () => window.open(store.pull()?.url, "_blank", "noopener"),
    },
    {
      id: "pull.escape",
      title: "Go back one step",
      group: "View",
      keys: ["Escape"],
      whileTyping: true,
      run: () => {
        if (x.card.shown()) {
          x.card.hide();
        } else if (goBack()) {
          return;
        } else if (onOverview()) {
          openBoard();
        } else if (active().hasSelection()) {
          active().clearSelection();
        } else if (x.finder.isOpen()) {
          x.finder.close();
        } else if (nav.codeOpen()) {
          nav.closeCode();
        } else {
          nav.setPage("overview");
        }
      },
    },
    {
      id: "pull.board",
      title: "Back to the board",
      group: "Pull request",
      keys: ["g b", "q"],
      run: openBoard,
    },
  ];

  return [
    ...only(onFiles, move),
    ...only(onOverview, talk),
    ...history,
    ...only(onFiles, review, FILES_ONLY),
    ...only(onFiles, code, FILES_ONLY),
    ...only(onFiles, show, FILES_ONLY),
  ];
}
