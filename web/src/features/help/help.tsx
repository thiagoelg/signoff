import type { JSX } from "@solidjs/web";
import { For } from "solid-js";
import { type Command, commands } from "~/state";
import { Dialog, Kbd } from "~/ui";
import s from "./help.module.css";

function Row(props: { what: string; children: JSX.Element }) {
  return (
    <div class={s.row}>
      <span>{props.what}</span>
      <span class={s.keys}>{props.children}</span>
    </div>
  );
}

/** Lists every shortcut that works on the current page. */
export function Help(props: { onClose: () => void }) {
  const groups = () =>
    Map.groupBy(
      commands().filter((c): c is Command & { keys: string[] } =>
        Boolean(c.keys?.length && c.enabled?.() !== false),
      ),
      (c) => c.group,
    );
  return (
    <Dialog label="Keyboard shortcuts" size="widest" onClose={props.onClose}>
      <div class={s.groups}>
        <For each={[...groups()]}>
          {([title, list]) => (
            <section>
              <h3>{title}</h3>
              <For each={list}>
                {(c) => (
                  <Row what={c.title}>
                    <For each={c.keys}>{(k) => <Kbd keys={k} />}</For>
                  </Row>
                )}
              </For>
            </section>
          )}
        </For>
        <section>
          <h3>Mouse</h3>
          <Row what="Go to definition">
            <Kbd keys="mod+Click" />
          </Row>
          <Row what="Show the signature">rest on a name</Row>
          <Row what="Comment on several lines">select them, then press C</Row>
          <Row what="All actions for a line">right-click</Row>
        </section>
      </div>
    </Dialog>
  );
}
