// @vitest-environment happy-dom
import { createRoot, flush } from "solid-js";
import { beforeAll, expect, test, vi } from "vitest";
import { listenForKeys, registerCommands } from "./commands";

const run = vi.fn();
const press = (target: Element, init: KeyboardEventInit): boolean =>
  target.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init }));

beforeAll(() => {
  listenForKeys();
  createRoot(() =>
    registerCommands(() => [
      { id: "find", title: "Find", group: "", keys: ["/", "mod+f"], whileTyping: true, run },
    ]),
  );
  flush();
});

test("a shortcut that is a character does not get in the way of typing", () => {
  const input = document.body.appendChild(document.createElement("input"));
  expect(press(input, { key: "/" })).toBe(true);
  expect(run).not.toHaveBeenCalled();
  expect(press(input, { key: "f", ctrlKey: true })).toBe(false);
  expect(press(document.body, { key: "/" })).toBe(false);
  expect(run).toHaveBeenCalledTimes(2);
});
