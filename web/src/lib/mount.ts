import { type JSX, render } from "@solidjs/web";
import { getOwner, runWithOwner } from "solid-js";

/**
 * Renders components into elements that code outside of Solid made. They belong to the calling
 * component, also when that code asks for them later or from inside an effect.
 */
export function createMount(): (code: () => JSX.Element, el: HTMLElement) => () => void {
  const owner = getOwner();
  return (code, el) => runWithOwner(owner, () => render(code, el));
}
