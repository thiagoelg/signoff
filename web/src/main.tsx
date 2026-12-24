import "./theme";
import { render } from "@solidjs/web";
import { createSignal, Errored, Match, Show, Switch } from "solid-js";
import { AppBar } from "~/features/appbar";
import { BoardScreen } from "~/features/board";
import { Help } from "~/features/help";
import { Omnibar } from "~/features/omnibar";
import { ReviewScreen } from "~/features/review";
import { SettingsDialog } from "~/features/settings";
import { SetupWizard } from "~/features/setup";
import {
  boot,
  canGoBack,
  canGoForward,
  connected,
  listenForKeys,
  openOmnibar,
  registerCommands,
  route,
  startSession,
  stepBack,
  stepForward,
} from "~/state";
import { Banner, Button, Empty, HintHost, MenuHost, sendLinksToBrowser, Toasts } from "~/ui";
import s from "./crash.module.css";

type Overlay = "help" | "settings";

function App() {
  const [overlay, setOverlay] = createSignal<Overlay | null>(null);
  const close = () => setOverlay(null);
  const pull = () => {
    const r = route();
    return r.page === "pull" ? r.ref : undefined;
  };
  registerCommands(() => [
    {
      id: "app.omnibar",
      title: "Go to anything",
      group: "Application",
      keys: ["mod+k", "mod+p"],
      whileTyping: true,
      run: () => openOmnibar(""),
    },
    {
      id: "app.commands",
      title: "Run a command",
      group: "Application",
      keys: ["mod+shift+p"],
      whileTyping: true,
      run: () => openOmnibar(">"),
    },
    {
      id: "app.back",
      title: "Go back",
      group: "Move",
      keys: ["alt+ArrowLeft", "Backspace"],
      enabled: canGoBack,
      run: stepBack,
    },
    {
      id: "app.forward",
      title: "Go forward",
      group: "Move",
      keys: ["alt+ArrowRight"],
      enabled: canGoForward,
      run: stepForward,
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
        <Match when={overlay() === "help"}>
          <Help onClose={close} />
        </Match>
        <Match when={overlay() === "settings"}>
          <SettingsDialog onClose={close} />
        </Match>
      </Switch>
      <Omnibar />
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
          <Show when={!boot()?.needsSetup} fallback={<SetupWizard />}>
            <App />
          </Show>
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
