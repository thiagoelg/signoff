import { Show } from "solid-js";
import {
  canGoBack,
  canGoForward,
  openBoard,
  openedPull,
  openOmnibar,
  route,
  runCommand,
  stepBack,
  stepForward,
} from "~/state";
import { BarLink, Icon, IconButton, Kbd, Logo, Tag } from "~/ui";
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
  const fullName = () => {
    const r = ref();
    return r && `${r.host}/${r.owner}/${r.repo}#${r.number}`;
  };
  return (
    <header class={s.bar}>
      <div class={s.side}>
        <button type="button" class={s.brand} onClick={openBoard}>
          <Logo size={18} />
          Signoff
        </button>
      </div>
      <div class={s.center}>
        <IconButton
          icon="back"
          label="Go back"
          keys="alt+ArrowLeft"
          disabled={!canGoBack()}
          onClick={stepBack}
        />
        <IconButton
          icon="forward"
          label="Go forward"
          keys="alt+ArrowRight"
          disabled={!canGoForward()}
          onClick={stepForward}
        />
        <button
          type="button"
          class={s.search}
          aria-label="Go to anything"
          data-hint={fullName()}
          onClick={() => openOmnibar("")}
        >
          <Show
            when={ref()}
            fallback={
              <>
                <Icon name="search" />
                <span class="clip">Go to a pull request</span>
              </>
            }
          >
            {(r) => (
              <>
                <Icon name="pull" />
                <strong class="clip">{openedPull()?.title}</strong>
                <Show when={openedState()}>{(state) => <Tag>{state()}</Tag>}</Show>
                <span class="spacer" />
                <span class={s.place}>
                  <span class={`${s.repo} clip`}>{r().repo}</span>#{r().number}
                </span>
              </>
            )}
          </Show>
          <Show when={!ref()}>
            <span class="spacer" />
          </Show>
          <Kbd keys="mod+k" />
        </button>
      </div>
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
