import type { Settings } from "~/api";
import { changeSettings, currentSettings } from "~/state";
import { Dialog, Field } from "~/ui";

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
        <Field label="Notifications" hint="When someone asks for your review, or pushes commits after it.">
          <input
            type="checkbox"
            checked={settings().notifications}
            onChange={(e) => changeSettings({ notifications: e.currentTarget.checked })}
          />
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
    </Dialog>
  );
}
