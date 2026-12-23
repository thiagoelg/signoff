import { onCleanup } from "solid-js";

const steps: (() => void)[] = [];

/** While the calling component exists, going back first runs `step`. The latest one runs first. */
export function onBack(step: () => void): void {
  steps.push(step);
  onCleanup(() => steps.splice(steps.indexOf(step), 1));
}

/** The same as a component, for markup that appears and disappears. */
export function OnBack(props: { run: () => void }): null {
  onBack(() => props.run());
  return null;
}

/** Closes what was opened last. Returns false if nothing is open. */
export function goBack(): boolean {
  const step = steps.at(-1);
  step?.();
  return step !== undefined;
}
