import { Show } from "solid-js";
import type { Tool } from "~/api";
import { copyText, IconButton, Link } from "~/ui";
import s from "./setup.module.css";

/** How to install a tool without the help of Signoff. */
export function Install(props: { tool: Tool; or?: boolean }) {
  return (
    <div class={s.install}>
      <Show
        when={props.tool.command}
        fallback={
          <p>
            {props.or ? "Or install it from " : "Install it from "}
            <Link href={props.tool.page}>{new URL(props.tool.page).host}</Link>.
          </p>
        }
      >
        {(command) => (
          <>
            <p>{props.or ? "Or install it in a terminal:" : "Install it in a terminal:"}</p>
            <div class={s.command}>
              <code>{command()}</code>
              <IconButton
                icon="copy"
                label="Copy the command"
                size="small"
                onClick={() => copyText(command())}
              />
            </div>
          </>
        )}
      </Show>
      <small>Signoff continues as soon as it is there.</small>
    </div>
  );
}
