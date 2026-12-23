import { createSignal } from "solid-js";

export type Dragged = { type: "card"; key: string } | { type: "column"; id: string };

interface Target {
  column: string;
  /** The card that the dragged one goes before. */
  before?: string;
}

const [dragged, setDragged] = createSignal<Dragged | null>(null);
const [target, setTarget] = createSignal<Target | null>(null, {
  equals: (a, b) => a?.column === b?.column && a?.before === b?.before,
});

/** The gap between columns where a dragged column would go: 0 is before the first one. */
const [gap, setGap] = createSignal<number | null>(null);

export { dragged, gap, setGap, setTarget, target };

export function startDrag(e: DragEvent, what: Dragged): void {
  e.stopPropagation();
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = "move";
    if (what.type === "column") {
      // Firefox starts a drag only if it carries data.
      e.dataTransfer.setData("text/plain", "");
    }
  }
  setDragged(what);
}

export function endDrag(): void {
  setDragged(null);
  setTarget(null);
  setGap(null);
}
