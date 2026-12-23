export const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

/**
 * Names a key press the way commands declare it: "j", "J", "mod+k",
 * "alt+ArrowLeft". "mod" is Command on macOS and Control elsewhere. Shift is
 * named only for keys whose character does not show it.
 */
export function keyName(e: KeyboardEvent): string {
  const mod = isMac ? e.metaKey : e.ctrlKey;
  const other = isMac ? e.ctrlKey : e.metaKey;
  const printable = e.key.length === 1;
  const key = printable && (mod || e.altKey) ? e.key.toLowerCase() : e.key === " " ? "Space" : e.key;
  const shift = e.shiftKey && (!printable || mod || e.altKey || e.key === " ");
  return [mod && "mod", other && "ctrl", e.altKey && "alt", shift && "shift", key].filter(Boolean).join("+");
}

/** Tells whether a key press writes a character when a text field has the focus. */
export const writesText = (e: KeyboardEvent): boolean =>
  e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey;

const LABELS: Record<string, string> = {
  mod: isMac ? "⌘" : "Ctrl",
  alt: isMac ? "⌥" : "Alt",
  shift: "⇧",
  ctrl: "Ctrl",
  ArrowUp: "↑",
  ArrowDown: "↓",
  ArrowLeft: "←",
  ArrowRight: "→",
  Enter: "↵",
  Escape: "Esc",
};

/** Splits "mod+shift+f" or "g i" into the labels to print on keycaps. */
export function keyLabels(keys: string): string[] {
  return keys.split(" ").flatMap((k) => {
    if (/^[A-Z]$/.test(k)) {
      return [LABELS.shift + k];
    }
    return k.split("+").map((part) => LABELS[part] ?? (part.length === 1 ? part.toUpperCase() : part));
  });
}

export function isTyping(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName))
  );
}
