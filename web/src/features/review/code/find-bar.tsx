import { createEffect, createSignal, Show } from "solid-js";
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

  const show = (match: M | undefined) => {
    if (matcher && match !== undefined) {
      target.show(matcher, match);
    } else {
      target.clear();
    }
  };
  const run = (wanted: FindOptions, onlyChanged: boolean) => {
    setOptions(wanted);
    setChangedOnly(onlyChanged);
    const made = wanted.text ? createMatcher(wanted) : undefined;
    setProblem(typeof made === "string" ? made : "");
    matcher = typeof made === "function" ? made : undefined;
    const found = matcher ? target.search(matcher, onlyChanged) : [];
    const first = Math.max(0, target.startAt?.(found) ?? 0);
    setMatches(() => found);
    setIndex(first);
    show(found[first]);
  };
  const step = (delta: 1 | -1) => {
    const n = matches().length;
    if (n > 0) {
      const next = (index() + delta + n) % n;
      setIndex(next);
      show(matches()[next]);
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
    change: (o: Partial<FindOptions>) => run({ ...options(), ...o }, changedOnly()),
    toggleChangedOnly: () => run(options(), !changedOnly()),
    open: () => {
      const selected = target.selectedText();
      setOpen(true);
      setFocusRequest((n) => n + 1);
      const text = selected && !selected.includes("\n") ? selected : options().text;
      if (text) {
        run({ ...options(), text }, changedOnly());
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
    () => f().focusRequest(),
    () => {
      input.focus();
      input.select();
    },
  );
  const toggle = (key: "matchCase" | "wholeWord" | "regex", label: string, hint: string) => (
    <button
      type="button"
      class={s.option}
      aria-pressed={`${f().options()[key]}`}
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
        <span class={[s.count, { [s.bad]: Boolean(f().problem()) }]} title={f().problem()}>
          {count()}
        </span>
        {toggle("matchCase", "Aa", "Match case")}
        {toggle("wholeWord", "ab", "Whole word")}
        {toggle("regex", ".*", "Regular expression")}
        <Show when={props.canLimit}>
          <button
            type="button"
            class={s.option}
            aria-pressed={`${f().changedOnly()}`}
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
