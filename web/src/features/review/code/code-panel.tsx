import { createEffect, createMemo, createSignal, onSettled, Show, untrack } from "solid-js";
import type { FileText } from "~/api";
import { type CodeRow, CodeView } from "~/code";
import { currentSettings, stepBack } from "~/state";
import { type Metrics, type Point, qualifierOf, type Word } from "~/text";
import {
  copyText,
  IconButton,
  Link,
  type MenuItem,
  openInBrowser,
  openMenu,
  Panel,
  PanelHead,
  Tag,
  toastError,
} from "~/ui";
import type { Navigator } from "../navigator";
import type { ReviewStore } from "../store";
import s from "./code-panel.module.css";
import { createFinder, FindBar } from "./find-bar";
import { ResultList } from "./result-list";

interface Props {
  store: ReviewStore;
  nav: Navigator;
  metrics: Metrics;
  onHover: (
    query: { path: string; at: Point<CodeRow>; word: Word; text: string; rect: DOMRect } | null,
  ) => void;
  /** Hands out the view, so that shortcuts can reach it while it has the focus. */
  register: (access: CodeAccess | undefined) => void;
}

export interface CodeAccess {
  view: CodeView;
  path: () => string;
  find: () => void;
}

export function CodePanel(props: Props) {
  const [file, setFile] = createSignal<FileText>();
  const changedLines = createMemo(() => {
    const f = props.store.whole()?.files.find((x) => x.path === props.nav.code()?.path);
    const lines = new Set<number>();
    for (const h of f?.hunks ?? []) {
      let n = h.newStart;
      for (const l of h.lines) {
        if (l[0] === "+") {
          lines.add(n);
        }
        if (l[0] !== "-") {
          n++;
        }
      }
    }
    return lines;
  });
  const query = (at: Point<CodeRow>, word: Word) => ({
    path: file()!.path,
    line: at.row.line,
    column: word.start,
    word: word.text,
    qualifier: qualifierOf(at.row.text, word),
  });
  const metrics = untrack(() => props.metrics);
  const view = new CodeView(metrics, {
    follow: (at, word) => {
      props.nav.enter("code");
      void props.nav.definition(query(at, word));
    },
    hover: (at, word) =>
      props.onHover(
        at && word ? { path: file()!.path, at, word, text: at.row.text, rect: view.rectOf(at, word) } : null,
      ),
    menu: (at, e) => menu(at, e),
  });
  const finder = createFinder({
    search: (m) => view.search(m),
    show: (m, hit) => view.showMatch(m, hit),
    clear: () => view.setMatcher(null, null),
    selectedText: () => view.selectedText(),
    focus: () => view.root.focus(),
  });
  const menu = (at: Point<CodeRow>, e: MouseEvent) => {
    const word = view.cursorWord();
    const path = file()!.path;
    const url = `https://${props.store.ref.host}/${props.store.ref.owner}/${props.store.ref.repo}/blob/${props.store.whole()?.to}/${path}#L${at.row.line}`;
    const items: (MenuItem | null)[] = [
      {
        label: "Copy",
        keys: "mod+c",
        disabled: !view.hasSelection(),
        run: () => copyText(view.selectedText()),
      },
      { label: "Copy link to this line", run: () => copyText(url, "Link") },
      { label: "Copy path", run: () => copyText(path, "Path") },
      null,
      {
        label: "Go to definition",
        keys: "d",
        disabled: !word,
        run: () => word && props.nav.definition(query(word.at, word.word)),
      },
      {
        label: "Find usages",
        keys: "u",
        disabled: !word,
        run: () => word && props.nav.references(query(word.at, word.word)),
      },
      null,
      { label: "Open on GitHub", run: () => openInBrowser(url) },
    ];
    openMenu({ x: e.clientX, y: e.clientY }, items);
  };

  onSettled(() => {
    const { register } = props;
    view.root.addEventListener("focus", () => props.nav.enter("code"));
    register({ view, path: () => file()?.path ?? "", find: finder.open });
    return () => {
      register(undefined);
      view.destroy();
    };
  });
  createEffect(
    () => props.metrics,
    (m) => view.setMetrics(m),
    { defer: true },
  );

  const show = async (target: { path: string; line: number; unit: number }) => {
    try {
      if (file()?.path !== target.path) {
        const text = await props.store.file(target.path);
        if (props.nav.code()?.path !== target.path) {
          return;
        }
        finder.close();
        setFile(text);
        view.setFile(text, changedLines());
      }
      const now = props.nav.code()!;
      view.goTo(now.line, now.unit);
      view.root.focus({ preventScroll: true });
    } catch (e) {
      toastError(e);
    }
  };
  createEffect(
    () => props.nav.code(),
    (target) => {
      if (target) {
        void untrack(() => show(target));
      }
    },
  );

  const inDiff = (path: string) => props.store.whole()?.files.some((f) => f.path === path) ?? false;
  const shownPath = () => file()?.path ?? props.nav.code()?.path;

  return (
    <Panel label="Code" fill>
      <Show when={props.nav.results()}>
        {(r) => (
          <ResultList
            title={r().title}
            answer={r().answer}
            inDiff={inDiff}
            current={props.nav.code()}
            onFile={props.nav.openFile}
            onOpen={(l) => props.nav.openCode(l.path, l.line, l.column)}
            onOpenInDiff={props.nav.open}
            onClose={props.nav.clearResults}
          />
        )}
      </Show>
      <PanelHead
        end={
          <>
            <Show when={changedLines().size > 0}>
              <Tag>changed here</Tag>
            </Show>
            <IconButton icon="close" size="small" label="Close" keys="Escape" onClick={props.nav.closeCode} />
          </>
        }
      >
        <IconButton icon="back" size="small" label="Back" keys="alt+ArrowLeft" onClick={stepBack} />
        <Show when={shownPath()} fallback={<span class="soft">No file open</span>}>
          {(path) => (
            <Show when={inDiff(path())} fallback={<code class="clip">{path()}</code>}>
              <Link code hint="Show it in the changes" onClick={() => props.nav.openFile(path())}>
                {path()}
              </Link>
            </Show>
          )}
        </Show>
      </PanelHead>
      <FindBar finder={finder} />
      <div
        class={s.host}
        ref={(el) => el.append(view.root)}
        style={{ "font-size": `${currentSettings().fontSize}px` }}
      />
    </Panel>
  );
}
