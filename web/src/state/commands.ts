import { type Accessor, createMemo, createSignal, onCleanup } from "solid-js";
import { isTyping, keyName, writesText } from "~/lib/keys";

export interface Command {
  id: string;
  title: string;
  group: string;
  /** Every entry works on its own: "j", "mod+k" or a sequence such as "g i". */
  keys?: string[];
  /** Also react in a text field, except to keys that write a character there. */
  whileTyping?: boolean;
  enabled?: () => boolean;
  run: () => void;
}

export const isUsable = (c: Command): boolean => c.enabled?.() !== false;

const SEQUENCE_TIMEOUT = 900;

const [sources, setSources] = createSignal<Accessor<Command[]>[]>([], { ownedWrite: true });

/** All commands of the current screen. Later registrations win when keys collide. */
export const commands = createMemo(() => sources().flatMap((s) => s()));

/** Makes commands available while the calling component exists. */
export function registerCommands(list: Accessor<Command[]>): void {
  setSources((all) => [...all, list]);
  onCleanup(() => setSources((all) => all.filter((s) => s !== list)));
}

export function runCommand(id: string): void {
  const c = commands().findLast((x) => x.id === id);
  if (c && isUsable(c)) {
    c.run();
  }
}

let pending = "";
let pendingTimer = 0;

function onKeyDown(e: KeyboardEvent): void {
  if (e.defaultPrevented || e.isComposing || ["Control", "Shift", "Alt", "Meta"].includes(e.key)) {
    return;
  }
  const typing = isTyping(e.target);
  if (typing && writesText(e)) {
    return;
  }
  const available = commands().filter((c) => (!typing || c.whileTyping) && isUsable(c));
  const pressed = pending + keyName(e);
  clearTimeout(pendingTimer);
  pending = "";
  const match = available.findLast((c) => c.keys?.includes(pressed));
  if (match) {
    e.preventDefault();
    match.run();
    return;
  }
  if (available.some((c) => c.keys?.some((k) => k.startsWith(`${pressed} `)))) {
    e.preventDefault();
    pending = `${pressed} `;
    pendingTimer = window.setTimeout(() => {
      pending = "";
    }, SEQUENCE_TIMEOUT);
  }
}

export function listenForKeys(): void {
  window.addEventListener("keydown", onKeyDown);
}
