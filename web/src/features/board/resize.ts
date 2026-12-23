import { compactWidths, moveBorder } from "./columns";
import { setColumnWidths } from "./store";

/** Starts to move the border on the right of a column. The result takes the distance from the start. */
export function startResize(board: HTMLElement, index: number): (distance: number) => void {
  const widths = [...board.querySelectorAll("[data-column]")].map((el) => el.getBoundingClientRect().width);
  const overflow = board.scrollWidth - board.clientWidth;
  const room = widths.reduce((sum, w) => sum + w, 0) - overflow;
  return (distance) => setColumnWidths(compactWidths(moveBorder(widths, index, distance, overflow), room));
}
