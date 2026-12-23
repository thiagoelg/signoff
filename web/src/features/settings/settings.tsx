import { For, Show } from "solid-js";
import type { Settings } from "~/api";
import { changeSettings, currentSettings } from "~/state";
import { Button, Dialog, Field } from "~/ui";
import s from "./settings.module.css";

export function SettingsDialog(props: { onClose: () => void }) {
  const settings = currentSettings;
  const number = (key: "fontSize" | "tabSize", min: number, max: number) => (
    <input
      type="number"
      min={min}
      max={max}
      value={settings()[key]}
      onChange={(e) => {
        const value = Math.round(Number(e.currentTarget.value));
        changeSettings({ [key]: Math.min(max, Math.max(min, value || settings()[key])) });
      }}
    />
  );
  return (
    <Dialog label="Settings" onClose={props.onClose}>
      <div>
        <Field label="Theme">
          <select
            value={settings().theme}
            onChange={(e) => changeSettings({ theme: e.currentTarget.value as Settings["theme"] })}
          >
            <option value="system">Same as the system</option>
            <option value="dark">Dark</option>
            <option value="light">Light</option>
          </select>
        </Field>
        <Field label="Font size">{number("fontSize", 9, 24)}</Field>
        <Field label="Tab size">{number("tabSize", 1, 8)}</Field>
        <Field
          label="Code font"
          hint="A monospace font installed on this machine. Leave it empty for JetBrains Mono."
        >
          <input
            type="text"
            value={settings().fontFamily}
            onChange={(e) => changeSettings({ fontFamily: e.currentTarget.value.replaceAll('"', "").trim() })}
          />
        </Field>
      </div>
      <Show when={settings().trustedRepos.length > 0}>
        <section>
          <h3>Trusted repositories</h3>
          <ul>
            <For each={settings().trustedRepos}>
              {(repo) => (
                <li class={s.repo}>
                  <span class="clip">{repo}</span>
                  <Button
                    size="small"
                    onClick={() =>
                      changeSettings({ trustedRepos: settings().trustedRepos.filter((r) => r !== repo) })
                    }
                  >
                    Stop trusting
                  </Button>
                </li>
              )}
            </For>
          </ul>
        </section>
      </Show>
    </Dialog>
  );
}
