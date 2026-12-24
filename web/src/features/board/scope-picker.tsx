import { createMemo, createSignal, Show } from "solid-js";
import { fuzzyFilter } from "~/lib/fuzzy";
import { hostNames } from "~/state";
import { Button, HostTag, Icon, Matched, Picker } from "~/ui";
import { cardKey } from "./columns";
import { type Choice, choices, inScope, partOf, type ScopeKind } from "./scope";
import s from "./scope-picker.module.css";
import { shownPulls } from "./store";

const LIMIT = 500;

const TEXT = {
  organization: { all: "All organizations", icon: "people", find: "Show only one organization" },
  repository: { all: "All repositories", icon: "folder", find: "Show only one repository" },
} as const;

interface Props {
  kind: ScopeKind;
  scope: string;
}

/** Shows what the board is limited to, and opens the picker. */
export function ScopeButton(props: Props & { keys: string; onOpen: () => void }) {
  const part = () => partOf(props.scope, props.kind);
  const name = () => {
    const pull = shownPulls().find((p) => inScope(cardKey(p), part()));
    return (props.kind === "organization" ? pull?.owner : pull?.repo) ?? part().split("/").at(-1);
  };
  return (
    <Button pressed={part() !== ""} hint={TEXT[props.kind].find} keys={props.keys} onClick={props.onOpen}>
      <span class={`${s.name} clip`}>{part() ? name() : TEXT[props.kind].all}</span>
    </Button>
  );
}

export function ScopePicker(props: Props & { onPick: (scope: string) => void; onClose: () => void }) {
  const [query, setQuery] = createSignal("");
  // A repository belongs to the chosen organization, so leaving it goes back to that organization.
  const around = () => (props.kind === "repository" ? partOf(props.scope, "organization") : "");
  const all = createMemo((): Choice[] => {
    const pulls = shownPulls().filter((p) => inScope(cardKey(p), around()));
    const everything = { scope: around(), label: TEXT[props.kind].all, host: "", count: pulls.length };
    return [everything, ...choices(pulls, props.kind)];
  });
  return (
    <Picker
      label={TEXT[props.kind].find}
      placeholder={TEXT[props.kind].find}
      text={query()}
      onQuery={setQuery}
      items={fuzzyFilter(query().trim(), all(), (c) => c.label, LIMIT)}
      empty="Nothing on the board matches."
      onClose={props.onClose}
      onPick={({ item }) => props.onPick(item.scope)}
    >
      {({ item, at }) => (
        <>
          <Icon name={TEXT[props.kind].icon} />
          <span class="clip">
            <Matched text={item.label} at={at} />
          </span>
          <span class="soft">{item.count}</span>
          <span class="spacer" />
          <Show when={item.host}>{(host) => <HostTag host={host()} hosts={hostNames()} />}</Show>
        </>
      )}
    </Picker>
  );
}
