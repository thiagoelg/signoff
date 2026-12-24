import { createSignal, flush } from "solid-js";
import type { CodeAnswer, CodeQuery, Location, MovedTo, Side } from "~/api";
import { registerSteps } from "~/state";
import { toast, toastError } from "~/ui";
import type { Range, ReviewStore } from "./store";

export type Page = "overview" | "files";

type Place =
  | { view: "overview" }
  | { view: "diff"; path: string; side: Side; line: number; unit: number }
  | { view: "code"; path: string; line: number; unit: number };

export interface Results {
  title: string;
  answer: CodeAnswer;
}

interface DiffAccess {
  goTo(path: string, side: Side, line: number, unit?: number): boolean;
  goToFile(path: string): boolean;
  place(): Place | null;
  focus(): void;
}

export type Navigator = ReturnType<typeof createNavigator>;

/** Moves between the overview, the diff and the code panel, and remembers the way back. */
export function createNavigator(store: ReviewStore, diff: DiffAccess) {
  const [page, setPage] = createSignal<Page>("overview");
  const [codeOpen, setCodeOpen] = createSignal(false);
  const [code, setCode] = createSignal<{ path: string; line: number; unit: number }>();
  const [results, setResults] = createSignal<Results>();
  const [searching, setSearching] = createSignal(false);
  const [places, setPlaces] = createSignal<{ back: Place[]; forward: Place[] }>({ back: [], forward: [] });
  let inCode = false;
  let running: AbortController | undefined;

  const here = (): Place | null => {
    if (page() === "overview") {
      return { view: "overview" };
    }
    const c = code();
    return inCode && codeOpen() && c ? { view: "code", ...c } : diff.place();
  };
  const remember = (from = here()) => {
    if (from) {
      setPlaces(({ back }) => ({ back: [...back.slice(-99), from], forward: [] }));
    }
  };

  const enterDiff = () => {
    inCode = false;
    // The diff cannot take the focus while it is hidden.
    flush(() => setPage("files"));
    diff.focus();
  };

  const openCode = (path: string, line: number, unit = 0) => {
    remember();
    showCode(path, line, unit);
  };
  const showCode = (path: string, line: number, unit: number) => {
    inCode = true;
    setCode({ path, line, unit });
    setCodeOpen(true);
    setPage("files");
  };

  const show = (p: Place) => {
    if (p.view === "overview") {
      setPage("overview");
    } else if (p.view === "code") {
      showCode(p.path, p.line, p.unit);
    } else if (diff.goTo(p.path, p.side, p.line, p.unit)) {
      enterDiff();
    }
  };
  const travel = (from: "back" | "forward", to: "back" | "forward") => {
    const target = places()[from].at(-1);
    const p = here();
    if (target) {
      setPlaces((all) => ({ ...all, [from]: all[from].slice(0, -1), [to]: p ? [...all[to], p] : all[to] }));
      show(target);
    }
  };
  registerSteps({
    canGoBack: () => places().back.length > 0,
    canGoForward: () => places().forward.length > 0,
    back: () => travel("back", "forward"),
    forward: () => travel("forward", "back"),
  });

  /** Prefers the diff, so that comments stay one key away. */
  const open = (l: Pick<Location, "path" | "line" | "column">) => {
    if (store.endsAtHead()) {
      const from = here();
      if (diff.goTo(l.path, "RIGHT", l.line, l.column)) {
        remember(from);
        enterDiff();
        return;
      }
    }
    openCode(l.path, l.line, l.column);
  };

  const openFile = (path: string, line?: number) => {
    if (line) {
      open({ path, line, column: 0 });
      return;
    }
    remember();
    if (diff.goToFile(path)) {
      enterDiff();
    } else {
      showCode(path, 1, 0);
    }
  };

  const currentFile = (): string | undefined => {
    const p = here();
    return p && p.view !== "overview" ? p.path : undefined;
  };
  const goToLine = (path: string, line: number) => {
    if (inCode) {
      openCode(path, line);
    } else {
      open({ path, line, column: 0 });
    }
  };

  const ask = async (
    title: string,
    run: (signal: AbortSignal) => Promise<CodeAnswer>,
  ): Promise<CodeAnswer | null> => {
    running?.abort();
    const mine = new AbortController();
    running = mine;
    setSearching(true);
    try {
      const answer = await run(mine.signal);
      if (answer.locations.length === 0) {
        toast(`Nothing found for ${title}.`);
        return null;
      }
      return answer;
    } catch (e) {
      if (!mine.signal.aborted) {
        toastError(e);
      }
      return null;
    } finally {
      if (running === mine) {
        setSearching(false);
      }
    }
  };

  const definition = async (q: CodeQuery) => {
    const answer = await ask(`the definition of ${q.word}`, (signal) => store.api.definition(q, signal));
    if (!answer) {
      return;
    }
    const first = answer.locations[0];
    if (first.path === q.path && first.line === q.line) {
      // The user is already there, so the useful question is who uses it.
      await references(q);
      return;
    }
    setResults(answer.locations.length > 1 ? { title: `Definitions of ${q.word}`, answer } : undefined);
    open(first);
  };

  const references = async (q: CodeQuery) => {
    const answer = await ask(`usages of ${q.word}`, (signal) => store.api.references(q, signal));
    if (answer) {
      const elsewhere = answer.locations.find((l) => l.path !== q.path || l.line !== q.line);
      showResults({ title: `Usages of ${q.word}`, answer }, elsewhere);
    }
  };

  const search = async (text: string) => {
    const answer = await ask(`“${text}”`, (signal) => store.api.search(text, signal));
    if (answer) {
      showResults({ title: `“${text}” in the repository`, answer });
    }
  };

  const showResults = (r: Results, preview = r.answer.locations[0]) => {
    setResults(r);
    if (!code()) {
      setCode({ path: preview.path, line: preview.line, unit: preview.column });
    }
    setCodeOpen(true);
    setPage("files");
  };

  return {
    page,
    setPage,
    /** Shows the diff, at the place where the user left it. */
    showFiles: enterDiff,
    switchPage: () => (page() === "files" ? setPage("overview") : enterDiff()),
    showRange: (range: Range) => {
      remember();
      enterDiff();
      void store.setRange(range);
    },
    stepCommit: (delta: 1 | -1) => {
      enterDiff();
      store.stepCommit(delta);
    },
    codeOpen,
    closeCode: () => {
      setCodeOpen(false);
      enterDiff();
    },
    code,
    results,
    searching,
    clearResults: () => setResults(undefined),
    open,
    openFile,
    openCode,
    currentFile,
    goToLine,
    definition,
    references,
    search,
    moved: (to: MovedTo) => {
      remember();
      diff.goTo(to.path, to.side, to.line);
    },
    remember,
    /** Tells the navigator which view the user works in. */
    enter: (view: "diff" | "code") => {
      inCode = view === "code";
    },
  };
}
