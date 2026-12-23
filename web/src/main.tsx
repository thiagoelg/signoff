import "./theme";
import { createSignal, Match, Show, Switch } from "solid-js";
import { render } from "solid-js/web";
import { AppBar } from "~/features/appbar";
import { BoardScreen } from "~/features/board";
import { Help } from "~/features/help";
import { Palette } from "~/features/palette";
import { ReviewScreen } from "~/features/review";
import { SettingsDialog } from "~/features/settings";
import { listenForKeys, registerCommands, route, startSession } from "~/state";
import { HintHost, MenuHost, Toasts } from "~/ui";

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

const root = document.getElementById("app")!;

startSession().then(
  () => {
    listenForKeys();
    render(() => <App />, root);
  },
  (e: Error) => {
    root.className = "empty-state";
    root.textContent = e.message;
  },
);
