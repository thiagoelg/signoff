import { createSignal, For, onSettled, Show, untrack } from "solid-js";
import { isMac } from "~/lib/keys";
import { Button } from "../action/button";
import { onBack } from "../overlay/back";
import { toast } from "../overlay/toasts";
import s from "./composer.module.css";
import { Markdown } from "./markdown";

interface Action {
  label: string;
  run: (body: string) => unknown;
}

interface Props {
  initial?: string;
  placeholder: string;
  /** Leave out when the surrounding form has its own submit button. */
  primary?: Action & { quiet?: boolean };
  secondary?: Action;
  /** Offers to insert a block of text at the caret. `select` is the part to edit. */
  insert?: { label: string; title: string; text: string; select: string };
  /** Logins to offer after "@". */
  people: readonly string[];
  preview: (body: string) => Promise<string>;
  /** Closes the box. The text is lost, unless `onRestore` can open the box with it again. */
  onCancel?: () => void;
  onRestore?: (body: string) => void;
  /** The text that needs no warning when it is discarded, such as the published comment. */
  saved?: string;
  /** Called with every change, to keep unfinished text. */
  onInput?: (body: string) => void;
  autofocus?: boolean;
  /** The lines that the empty box shows. */
  rows?: number;
  /** Text to select after opening, such as the code inside a suggestion. */
  select?: string;
}

const WRAPS: Record<string, [string, string]> = { b: ["**", "**"], i: ["_", "_"], e: ["`", "`"] };

export function Composer(props: Props) {
  let box!: HTMLDivElement;
  let area!: HTMLTextAreaElement;
  // The user edits the text from here on, so a later value must not replace it.
  const initial = untrack(() => props.initial ?? "");
  const [body, setBody] = createSignal(initial);
  const [html, setHtml] = createSignal<string | null>(null);
  const [busy, setBusy] = createSignal(false);
  const [mention, setMention] = createSignal<{ start: number; query: string } | null>(null);
  const [choice, setChoice] = createSignal(0);

  let fitted = "";
  /** Fits the box to its text, until the user drags it to another height. */
  const grow = () => {
    // The browser writes the height that the user drags to into the same style.
    if (area.style.height !== fitted) {
      return;
    }
    area.style.height = "auto";
    fitted = `${Math.round(Math.min(area.scrollHeight + 2, window.innerHeight * 0.6))}px`;
    area.style.height = fitted;
  };
  const update = () => {
    setBody(area.value);
    props.onInput?.(area.value);
    grow();
    const before = area.value.slice(0, area.selectionStart);
    const m = /(?:^|[\s(])@([\w-]*)$/.exec(before);
    setMention(m ? { start: before.length - m[1].length, query: m[1].toLowerCase() } : null);
    setChoice(0);
  };
  onSettled(() => {
    // The element gets its size only after it was added to the page.
    requestAnimationFrame(() => {
      grow();
      if (!props.autofocus) {
        return;
      }
      area.focus({ preventScroll: true });
      box.scrollIntoView({ block: "nearest" });
      const at = props.select ? area.value.indexOf(props.select) : -1;
      if (props.select && at >= 0) {
        area.setSelectionRange(at, at + props.select.length);
      } else {
        area.setSelectionRange(area.value.length, area.value.length);
      }
    });
  });

  const cancel = () => {
    const text = body();
    const restore = props.onRestore;
    const changed = text.trim() !== "" && text.trim() !== (props.saved ?? "").trim();
    props.onCancel?.();
    if (changed && restore) {
      toast("Comment discarded.", { action: { label: "Undo", run: () => restore(text) } });
    }
  };
  if (props.onCancel) {
    onBack(cancel);
  }

  const people = () => {
    const m = mention();
    return m ? props.people.filter((p) => p.toLowerCase().includes(m.query)).slice(0, 6) : [];
  };
  const insertMention = (login: string) => {
    const m = mention();
    if (m) {
      area.setRangeText(`${login} `, m.start, area.selectionStart, "end");
      update();
      setMention(null);
      area.focus();
    }
  };
  const insertBlock = () => {
    const block = props.insert;
    if (!block) {
      return;
    }
    const at = area.selectionEnd;
    const gap = at > 0 && area.value[at - 1] !== "\n" ? "\n" : "";
    area.setRangeText(gap + block.text, at, at, "end");
    update();
    const start = at + gap.length + block.text.indexOf(`\n${block.select}\n`) + 1;
    area.focus();
    area.setSelectionRange(start, start + block.select.length);
  };
  const send = async (action: Action | undefined) => {
    if (!action || busy() || !body().trim()) {
      return;
    }
    setBusy(true);
    try {
      await action.run(body().trim());
    } finally {
      setBusy(false);
    }
  };
  const togglePreview = async () => {
    if (html() !== null) {
      setHtml(null);
      requestAnimationFrame(() => {
        grow();
        area.focus();
      });
      return;
    }
    setHtml("");
    setHtml(await props.preview(body()).catch((e: Error) => e.message));
  };
  const onKey = (e: KeyboardEvent) => {
    // While an IME is composing, its keys must not send or discard the comment.
    if (e.isComposing) {
      return;
    }
    const mod = isMac ? e.metaKey : e.ctrlKey;
    const list = people();
    if (list.length > 0 && ["ArrowDown", "ArrowUp", "Enter", "Tab"].includes(e.key) && !mod) {
      e.preventDefault();
      if (e.key.startsWith("Arrow")) {
        setChoice((c) => (c + (e.key === "ArrowDown" ? 1 : -1) + list.length) % list.length);
      } else {
        insertMention(list[choice()]);
      }
    } else if (e.key === "Escape" && list.length > 0) {
      e.preventDefault();
      setMention(null);
    } else if (e.key === "Escape" && props.onCancel) {
      e.preventDefault();
      cancel();
    } else if (mod && e.key === "Enter") {
      e.preventDefault();
      void send(e.shiftKey ? props.secondary : props.primary);
    } else if (mod && e.key === "g" && props.insert) {
      e.preventDefault();
      insertBlock();
    } else if (mod && !e.shiftKey && WRAPS[e.key]) {
      e.preventDefault();
      const [open, close] = WRAPS[e.key];
      const { selectionStart: a, selectionEnd: b } = area;
      area.setRangeText(open + area.value.slice(a, b) + close, a, b, "end");
      area.setSelectionRange(a + open.length, b + open.length);
      update();
    } else {
      return;
    }
    e.stopPropagation();
  };

  return (
    <div class={s.composer} ref={box}>
      <textarea
        ref={(el) => {
          area = el;
          el.value = initial;
        }}
        rows={props.rows ?? 3}
        class={[s.text, { [s.code]: /^`{3,}suggestion/m.test(body()) }]}
        hidden={html() !== null}
        placeholder={props.placeholder}
        aria-label={props.placeholder}
        onInput={update}
        onKeyDown={onKey}
        onBlur={() => setTimeout(() => setMention(null), 150)}
      />
      <Show when={people().length > 0}>
        <div class={s.mentions}>
          <For each={people()}>
            {(p, i) => (
              <button
                type="button"
                class={{ [s.active]: i() === choice() }}
                onPointerDown={(e) => {
                  e.preventDefault();
                  insertMention(p);
                }}
              >
                @{p}
              </button>
            )}
          </For>
        </div>
      </Show>
      <Show when={html() !== null}>
        <div class={s.preview}>
          <Markdown html={html() || "<p>Nothing to preview.</p>"} />
        </div>
      </Show>
      <div class={s.actions}>
        <Button disabled={!body().trim()} pressed={html() !== null} onClick={togglePreview}>
          Preview
        </Button>
        <Show when={html() === null && props.insert}>
          {(block) => (
            <Button hint={block().title} keys="mod+g" onClick={insertBlock}>
              {block().label}
            </Button>
          )}
        </Show>
        <span class="spacer" />
        <Show when={props.onCancel}>
          <Button keys="Escape" onClick={cancel}>
            Cancel
          </Button>
        </Show>
        <Show when={props.secondary}>
          {(action) => (
            <Button disabled={!body().trim() || busy()} onClick={() => send(action())}>
              {action().label}
            </Button>
          )}
        </Show>
        <Show when={props.primary}>
          {(action) => (
            <Button
              variant={action().quiet ? undefined : "solid"}
              keys="mod+Enter"
              disabled={!body().trim() || busy()}
              onClick={() => send(action())}
            >
              {action().label}
            </Button>
          )}
        </Show>
      </div>
    </div>
  );
}
