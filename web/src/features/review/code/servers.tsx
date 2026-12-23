import { createSignal, For, onSettled, Show } from "solid-js";
import type { ServerStatus } from "~/api";
import { changeSettings, currentSettings, saveSettings } from "~/state";
import { Button, Choice, Dialog, Fact, type Status, toastError } from "~/ui";
import type { ReviewStore } from "../store";

const REFRESH_INTERVAL = 1000;

const STATES: Record<string, [Status, string]> = {
  ready: ["ok", "Running"],
  starting: ["wait", "Starting"],
  available: ["none", "Installed, not running"],
  missing: ["none", "Not installed"],
  untrusted: ["wait", "Installed, needs your trust"],
  failed: ["bad", "Failed"],
};

/** Shows which language servers help with this repository and lets the user trust it. */
export function ServersDialog(props: { store: ReviewStore; onClose: () => void }) {
  const [servers, setServers] = createSignal<ServerStatus[]>();
  const key = () => `${props.store.ref.host}/${props.store.ref.owner}/${props.store.ref.repo}`;
  const trusted = () => currentSettings().trustedRepos.includes(key());
  const refresh = () => props.store.api.servers().then(setServers, () => {});
  onSettled(() => {
    void refresh();
    const timer = setInterval(refresh, REFRESH_INTERVAL);
    return () => clearInterval(timer);
  });
  const setTrust = async (trust: boolean) => {
    const others = currentSettings().trustedRepos.filter((r) => r !== key());
    changeSettings({ trustedRepos: trust ? [...others, key()] : others });
    await saveSettings();
    await props.store.api.prepare().catch(toastError);
    await refresh();
  };
  const needsTrust = () => (servers() ?? []).some((s) => s.state === "untrusted") || trusted();
  return (
    <Dialog
      label="Code navigation"
      onClose={props.onClose}
      footer={
        <>
          <span class="spacer" />
          <Button icon="refresh" onClick={refresh}>
            Refresh
          </Button>
          <Button variant="solid" onClick={props.onClose}>
            Done
          </Button>
        </>
      }
    >
      <p>
        The built-in index covers all languages at once. An installed language server gives exact answers for
        its language, and Signoff uses it as soon as it is ready.
      </p>
      <Show when={props.store.repo()}>
        {(r) => (
          <p class="soft">
            Index: {r().state}
            {r().files ? `, ${r().files} files, ${r().symbols} symbols` : ""} {r().error}
          </p>
        )}
      </Show>
      <div>
        <For each={servers()} fallback={<p class="soft">No language server matches the changed files.</p>}>
          {(server) => {
            const state = () => STATES[server.state] ?? STATES.available;
            return (
              <Fact
                status={state()[0]}
                title={server.name}
                detail={server.languages.join(", ")}
                end={
                  <Show
                    when={server.state === "missing"}
                    fallback={<small title={server.error}>{server.error || state()[1]}</small>}
                  >
                    <code>{server.install}</code>
                  </Show>
                }
              />
            );
          }}
        </For>
      </div>
      <Show when={needsTrust()}>
        <Choice
          control={
            <input type="checkbox" checked={trusted()} onChange={(e) => setTrust(e.currentTarget.checked)} />
          }
          title={`Trust ${props.store.ref.owner}/${props.store.ref.repo}`}
          hint="Some language servers run build scripts from the repository, including changes made in the pull request. Allow this only when you would also build the code on this machine."
        />
      </Show>
    </Dialog>
  );
}
