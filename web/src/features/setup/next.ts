import type { Command } from "~/state";

/** Enter does the next step, except on a button that has the focus. */
export const nextStep = (title: string, run: () => void, possible = () => true): Command => ({
  id: "setup.next",
  title,
  group: "Setup",
  keys: ["Enter"],
  whileTyping: true,
  enabled: () => possible() && !(document.activeElement instanceof HTMLButtonElement),
  run,
});
