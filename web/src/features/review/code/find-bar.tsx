import { createEffect, createSignal, on, Show } from "solid-js";
import { createMatcher, type FindOptions, type Matcher } from "~/text";
import { Button, IconButton, SearchField } from "~/ui";
import s from "./find-bar.module.css";

interface Target<M> {
  search: (matcher: Matcher, changedOnly: boolean) => M[];
  show: (matcher: Matcher, match: M) => void;
  clear: () => void;
  selectedText: () => string;
  focus: () => void;
  /** Index of the match to start with, such as the first one below the cursor. */
  startAt?: (matches: M[]) => number;
}

export type Finder = ReturnType<typeof createFinder>;

/** Finds text in everything a view holds, also in folded files and far outside the screen. */
export function createFinder<M>(target: Target<M>) {
  const [isOpen, setOpen] = createSignal(false);
  const [options, setOptions] = createSignal<FindOptions>({
    text: "",
    matchCase: false,
    regex: false,
    wholeWord: false,
  });
  const [changedOnly, setChangedOnly] = createSignal(false);
  const [matches, setMatches] = createSignal<M[]>([]);
  const [index, setIndex] = createSignal(0);
  const [problem, setProblem] = createSignal("");
  const [focusRequest, setFocusRequest] = createSignal(0);
  let matcher: Matcher | undefined;

  const showCurrent = () => {
    const m = matches()[index()];
    if (matcher && m !== undefined) {
      target.show(matcher, m);
    } else {
      target.clear();
    }
  };
  const run = () => {
    const made = options().text ? createMatcher(options()) : undefined;
    setProblem(typeof made === "string" ? made : "");
    matcher = typeof made === "function" ? made : undefined;
    const found = matcher ? target.search(matcher, changedOnly()) : [];
    setMatches(() => found);
    setIndex(Math.max(0, target.startAt?.(found) ?? 0));
    showCurrent();
  };
  const step = (delta: 1 | -1) => {
    const n = matches().length;
    if (n > 0) {
      setIndex((i) => (i + delta + n) % n);
      showCurrent();
    }
  };
  return {
    isOpen,
    options,
    changedOnly,
    matches,
    index,
    problem,
    focusRequest,
    step,
    change: (o: Partial<FindOptions>) => {
      setOptions((old) => ({ ...old, ...o }));
      run();
    },
    toggleChangedOnly: () => {
      setChangedOnly((v) => !v);
      run();
    },
    open: () => {
      const selected = target.selectedText();
      setOpen(true);
      setFocusRequest((n) => n + 1);
      if (selected && !selected.includes("\n")) {
        setOptions((o) => ({ ...o, text: selected }));
      }
      if (options().text) {
        run();
      }
    },
    close: () => {
      if (isOpen()) {
        setOpen(false);
        target.clear();
        target.focus();
      }
    },
  };
}

export function FindBar(props: {
  finder: Finder;
  canLimit?: boolean;
  onSearchRepo?: (text: string) => void;
}) {
  return (
    <Show when={props.finder.isOpen()}>
      <Bar {...props} />
    </Show>
  );
}

function Bar(props: { finder: Finder; canLimit?: boolean; onSearchRepo?: (text: string) => void }) {
  let input!: HTMLInputElement;
  const f = () => props.finder;
  // Pressing the shortcut again while the bar is open focuses it again.
  createEffect(
    on(f().focusRequest, () => {
      input.focus();
      input.select();
    }),
  );
  const toggle = (key: "matchCase" | "wholeWord" | "regex", label: string, hint: string) => (
    <button
      type="button"
      class={s.option}
      aria-pressed={f().options()[key]}
      aria-label={hint}
      data-hint={hint}
      onClick={() => f().change({ [key]: !f().options()[key] })}
    >
      {label}
    </button>
  );
  const count = () => {
    if (f().problem()) {
      return "Invalid";
    }
    const total = f().matches().length;
    return f().options().text ? `${total ? f().index() + 1 : 0} of ${total}` : "";
  };
  return (
    <search class={s.bar}>
      <SearchField
        icon
        ref={(el) => {
          input = el;
        }}
        value={f().options().text}
        placeholder="Find"
        onInput={(text) => f().change({ text })}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            f().step(e.shiftKey ? -1 : 1);
          } else if (e.key === "Escape") {
            e.preventDefault();
            f().close();
          }
        }}
      >
        <span class={s.count} classList={{ [s.bad]: Boolean(f().problem()) }} title={f().problem()}>
          {count()}
        </span>
        {toggle("matchCase", "Aa", "Match case")}
        {toggle("wholeWord", "ab", "Whole word")}
        {toggle("regex", ".*", "Regular expression")}
        <Show when={props.canLimit}>
          <button
            type="button"
            class={s.option}
            aria-pressed={f().changedOnly()}
            aria-label="Only in changed lines"
            data-hint="Only in changed lines"
            onClick={() => f().toggleChangedOnly()}
          >
            ±
          </button>
        </Show>
      </SearchField>
      <IconButton icon="up" label="Previous" keys="shift+Enter" onClick={() => f().step(-1)} />
      <IconButton icon="down" label="Next" keys="Enter" onClick={() => f().step(1)} />
      <Show when={props.onSearchRepo && f().options().text}>
        <Button onClick={() => props.onSearchRepo?.(f().options().text)}>Search repository</Button>
      </Show>
      <IconButton icon="close" label="Close" keys="Escape" onClick={() => f().close()} />
    </search>
  );
}
