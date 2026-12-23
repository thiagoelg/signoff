import { createEffect, createRoot, createSignal } from "solid-js";
import { createStore } from "solid-js/store";
import { api, type Boot, type PRSummary, type Settings } from "~/api";
import { toastError } from "~/ui";

const SAVE_DELAY = 400;

const [boot, setBoot] = createSignal<Boot>();
// A store, so that a change re-runs only what uses that one setting.
const [settings, setSettings] = createStore({} as Settings);
let saveTimer = 0;

export { boot };

/** The settings. Call only after startSession() has finished. */
export const currentSettings = (): Settings => settings;

export const hostNames = (): string[] => boot()?.hosts.map((h) => h.name) ?? [];

export async function startSession(): Promise<void> {
  const b = await api.boot();
  setSettings(b.settings);
  setBoot(b);
  createRoot(() => {
    const dark = matchMedia("(prefers-color-scheme: dark)");
    const [systemDark, setSystemDark] = createSignal(dark.matches);
    dark.addEventListener("change", () => setSystemDark(dark.matches));
    createEffect(() => {
      const { theme } = currentSettings();
      document.documentElement.dataset.theme = theme === "system" ? (systemDark() ? "dark" : "light") : theme;
    });
  });
}

export function changeSettings(change: Partial<Settings>): void {
  setSettings(change);
  clearTimeout(saveTimer);
  saveTimer = window.setTimeout(saveSettings, SAVE_DELAY);
}

/** Saves at once, for callers that need the server to know the change. */
export async function saveSettings(): Promise<void> {
  clearTimeout(saveTimer);
  await api.saveSettings(currentSettings()).catch(toastError);
}

/** The pull request on the screen, once it has loaded. */
export const [openedPull, setOpenedPull] = createSignal<PRSummary>();

/** The open pull requests of the column the user works on. "Submit and open the next" walks through them. */
export const [reviewQueue, setReviewQueue] = createSignal<PRSummary[]>([]);
