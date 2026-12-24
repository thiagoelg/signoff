import "./theme";
import { render } from "@solidjs/web";
import { createSignal, Errored, Match, Show, Switch } from "solid-js";
import { AppBar } from "~/features/appbar";
import { BoardScreen } from "~/features/board";
import { Help } from "~/features/help";
import { Palette } from "~/features/palette";
import { ReviewScreen } from "~/features/review";
import { SettingsDialog } from "~/features/settings";
import { connected, listenForKeys, registerCommands, route, startSession } from "~/state";
import { Banner, Button, Empty, HintHost, MenuHost, sendLinksToBrowser, Toasts } from "~/ui";
import s from "./crash.module.css";

type Overlay = "palette" | "help" | "settings";

function App() {
  const [overlay, setOverlay] = createSignal<Overlay | null>(null);
  const close = () => setOverlay(null);
  const pull = () => {
    const r = route();
    return r.page === "pull" ? r.ref : undefined;
  };
  registerCommands(() => [
    {
      id: "app.palette",
      title: "Commands",
      group: "Application",
      keys: ["mod+k"],
      whileTyping: true,
      run: () => setOverlay("palette"),
    },
    {
      id: "app.help",
      title: "Keyboard shortcuts",
      group: "Application",
      keys: ["?"],
      run: () => setOverlay("help"),
    },
    {
      id: "app.settings",
      title: "Settings",
      group: "Application",
      keys: ["mod+,"],
      run: () => setOverlay("settings"),
    },
  ]);
  return (
    <>
      <Show when={!connected()}>
        <Banner bad>Signoff has stopped. Close this window and start it again.</Banner>
      </Show>
      <AppBar />
      <Show when={pull()} keyed fallback={<BoardScreen />}>
        {(ref) => <ReviewScreen pull={ref} />}
      </Show>
      <Switch>
        <Match when={overlay() === "palette"}>
          <Palette onClose={close} />
        </Match>
        <Match when={overlay() === "help"}>
          <Help onClose={close} />
        </Match>
        <Match when={overlay() === "settings"}>
          <SettingsDialog onClose={close} />
        </Match>
      </Switch>
      <MenuHost />
      <Toasts />
      <HintHost />
    </>
  );
}

/** An uncaught error stops all updates, so the window has to load again. */
function Crash(props: { error: unknown }) {
  return (
    <div class={s.crash}>
      <Empty title="Something went wrong">
        <p>{props.error instanceof Error ? props.error.message : String(props.error)}</p>
        <Button onClick={() => location.reload()}>Reload</Button>
      </Empty>
    </div>
  );
}

const root = document.getElementById("app")!;

startSession().then(
  () => {
    listenForKeys();
    sendLinksToBrowser();
    render(
      () => (
        <Errored fallback={(error) => <Crash error={error()} />}>
          <App />
        </Errored>
      ),
      root,
    );
  },
  (e: Error) => {
    root.className = "empty-state";
    root.textContent = e.message;
  },
);
