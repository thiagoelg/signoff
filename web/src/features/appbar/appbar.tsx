import { Show } from "solid-js";
import { hostNames, openBoard, openedPull, route, runCommand } from "~/state";
import { BarLink, HostTag, Icon, IconButton, Kbd, Logo, Tag } from "~/ui";
import s from "./appbar.module.css";

/** Names the state of the opened pull request, unless it is simply open. */
function openedState(): string | undefined {
  const pull = openedPull();
  if (pull?.state === "MERGED") {
    return "merged";
  }
  if (pull?.state === "CLOSED") {
    return "closed";
  }
  return pull?.draft ? "draft" : undefined;
}

/** The bar on top of every page. Its parts stay in the same place on all of them. */
export function AppBar() {
  const ref = () => {
    const r = route();
    return r.page === "pull" ? r.ref : undefined;
  };
  return (
    <header class={s.bar}>
      <div class={s.side}>
        <IconButton icon="back" label="Back to the board" keys="g b" disabled={!ref()} onClick={openBoard} />
        <button type="button" class={s.brand} onClick={openBoard}>
          <Logo size={18} />
          Signoff
        </button>
      </div>
      <button
        type="button"
        class={s.search}
        aria-label="Search pull requests and commands"
        onClick={() => runCommand("app.palette")}
      >
        <Icon name="search" />
        <Show when={ref()} fallback={<span class="clip">Search pull requests and commands</span>}>
          {(r) => (
            <>
              <Show when={openedPull()}>{(p) => <strong class="clip">{p().title}</strong>}</Show>
              <Show when={openedState()}>{(state) => <Tag>{state()}</Tag>}</Show>
              <HostTag host={r().host} hosts={hostNames()} />
              <span class="nowrap">
                {r().owner}/{r().repo}#{r().number}
              </span>
            </>
          )}
        </Show>
        <span class="spacer" />
        <Kbd keys="mod+k" />
      </button>
      <div class={`${s.side} ${s.end}`}>
        <Show when={ref()}>
          {(r) => (
            <BarLink
              href={`https://${r().host}/${r().owner}/${r().repo}/pull/${r().number}`}
              icon="external"
              keys="g h"
            >
              Open on GitHub
            </BarLink>
          )}
        </Show>
        <IconButton
          icon="refresh"
          label="Refresh"
          keys="R"
          onClick={() => runCommand(ref() ? "pull.refresh" : "board.refresh")}
        />
        <IconButton icon="help" label="Keyboard shortcuts" keys="?" onClick={() => runCommand("app.help")} />
        <IconButton
          icon="settings"
          label="Settings"
          keys="mod+,"
          onClick={() => runCommand("app.settings")}
        />
      </div>
    </header>
  );
}
