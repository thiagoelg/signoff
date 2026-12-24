import { createEffect, createRoot, createSignal, createStore, flush, snapshot } from "solid-js";
import { api, type Boot, connect, type PRSummary, type Settings } from "~/api";
import { toastError } from "~/ui";

const SAVE_DELAY = 400;

const [boot, setBoot] = createSignal<Boot>();
// A store, so that a change re-runs only what uses that one setting.
const [settings, setSettings] = createStore({} as Settings);
const [connected, setConnected] = createSignal(true);
let saveTimer = 0;

const changeStore = (change: Partial<Settings>) =>
  setSettings((all) => {
    Object.assign(all, change);
  });

export { boot, connected };

/** The settings. Call only after startSession() has finished. */
export const currentSettings = (): Settings => settings;

export const hostNames = (): string[] => boot()?.hosts.map((h) => h.name) ?? [];

export async function startSession(): Promise<void> {
  const b = await api.boot();
  connect(setConnected);
  flush(() => {
    changeStore(b.settings);
    setBoot(b);
  });
  addEventListener("pagehide", () => {
    if (saveTimer) {
      void saveSettings(true);
    }
  });
  createRoot(() => {
    const dark = matchMedia("(prefers-color-scheme: dark)");
    const [systemDark, setSystemDark] = createSignal(dark.matches);
    dark.addEventListener("change", () => setSystemDark(dark.matches));
    createEffect(
      () => (settings.theme === "system" ? (systemDark() ? "dark" : "light") : settings.theme),
      (theme) => {
        document.documentElement.dataset.theme = theme;
      },
    );
  });
}

export function changeSettings(change: Partial<Settings>): void {
  changeStore(change);
  clearTimeout(saveTimer);
  saveTimer = window.setTimeout(() => void saveSettings(), SAVE_DELAY);
}

/** Saves at once, for callers that need the server to know the change. */
export async function saveSettings(keepalive = false): Promise<void> {
  clearTimeout(saveTimer);
  saveTimer = 0;
  // Without this, a change from the same moment is not in the store yet.
  flush();
  await api.saveSettings(snapshot(settings), keepalive).catch(toastError);
}

/** The pull request on the screen, once it has loaded. */
export const [openedPull, setOpenedPull] = createSignal<PRSummary>();

/** The open pull requests of the column the user works on. "Submit and open the next" walks through them. */
export const [reviewQueue, setReviewQueue] = createSignal<PRSummary[]>([]);
