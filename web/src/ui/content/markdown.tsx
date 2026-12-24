import { createEffect } from "solid-js";
import { openInBrowser } from "../action/browser";
import { linkClass } from "../action/link";
import s from "./markdown.module.css";

const FILE_NAME = /[\w@.+/-]*\w\.\w+(?::\d+)?/g;

function linkFiles(root: HTMLElement, find: (text: string) => (() => void) | undefined): void {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const texts: Text[] = [];
  while (walker.nextNode()) {
    const text = walker.currentNode as Text;
    if (!text.parentElement?.closest("pre, a, button")) {
      texts.push(text);
    }
  }
  for (const text of texts) {
    // From the last one, because splitting keeps the text before it in place.
    for (const match of [...text.data.matchAll(FILE_NAME)].reverse()) {
      const open = find(match[0]);
      if (open) {
        const name = text.splitText(match.index);
        name.splitText(match[0].length);
        const button = document.createElement("button");
        button.type = "button";
        button.className = linkClass;
        button.addEventListener("click", open);
        name.replaceWith(button);
        button.append(name);
      }
    }
  }
}

/** GitHub renders and sanitizes this HTML. The content security policy blocks scripts in any case. */
export function Markdown(props: {
  html: string;
  /** Starts on the line of the text before it. */
  inline?: boolean;
  onLink?: (url: string) => boolean;
  /** Tells how to open the file that a piece of text names. */
  findFile?: (text: string) => (() => void) | undefined;
}) {
  let root!: HTMLDivElement;
  createEffect(
    () => ({ html: props.html, findFile: props.findFile }),
    ({ html, findFile }) => {
      if (html && findFile) {
        linkFiles(root, findFile);
      }
    },
  );
  const onClick = (e: MouseEvent) => {
    const link = (e.target as Element).closest("a");
    if (!link?.href) {
      return;
    }
    e.preventDefault();
    if (!/^https?:/.test(link.href)) {
      return;
    }
    if (e.ctrlKey || e.metaKey || !props.onLink?.(link.href)) {
      openInBrowser(link.href);
    }
  };
  return (
    // biome-ignore lint/a11y: the links inside handle the keyboard themselves
    <div
      class={[s.markdown, { [s.inline]: props.inline }]}
      ref={root}
      onClick={onClick}
      innerHTML={props.html}
    />
  );
}
