import { createMemo, For, Show } from "solid-js";
import { byScore } from "~/lib/fuzzy";
import {
  closeOmnibar,
  hostNames,
  omnibarText,
  type Result,
  registerSources,
  setOmnibarText,
  sources,
} from "~/state";
import { HostTag, Icon, Kbd, Matched, Picker, Tag } from "~/ui";
import s from "./omnibar.module.css";
import { appSources } from "./sources";

const isScored = (r: Result): r is Result & { score: number } => r.score !== undefined;

/** One field to go anywhere: to files, pull requests, symbols, text, lines and commands. */
export function Omnibar() {
  registerSources(appSources);
  return (
    <Show when={omnibarText() !== undefined}>
      <OpenOmnibar />
    </Show>
  );
}

function OpenOmnibar() {
  const text = () => omnibarText() ?? "";
  const prefixes = createMemo(() => new Set(sources().map((x) => x.prefix)));
  const prefix = createMemo(() => {
    const first = text().trimStart().charAt(0);
    // "#12" is a pull request, because no symbol starts with a digit.
    return prefixes().has(first) && !/^\s*#\d/.test(text()) ? first : "";
  });
  const query = createMemo(() => text().trimStart().slice(prefix().length).trim());
  const active = createMemo(() => sources().filter((x) => x.prefix === prefix()));
  const searches = createMemo(() => active().map((source) => source.search(query)));
  const results = createMemo(() => {
    const all = searches().flatMap((x) => x.results());
    return query() ? [...byScore(all.filter(isScored)), ...all.filter((r) => !isScored(r))] : all;
  });
  const modes = createMemo(() => [
    { prefix: "", label: "Anything" },
    ...sources().filter((x) => x.prefix !== ""),
  ]);
  const modified = () => active().find((x) => x.modified)?.modified;
  return (
    <Picker
      label="Go to"
      placeholder={prefixes().has(":") ? "Go to a file or a pull request" : "Go to a pull request"}
      text={text()}
      onQuery={setOmnibarText}
      onBar
      items={results()}
      busy={searches().some((x) => x.busy?.())}
      empty={searches().length === 1 ? searches()[0].empty() : "Nothing matches."}
      onClose={closeOmnibar}
      onPick={(r, isModified) => r.run(isModified)}
      footer={
        <>
          <For each={modes()}>
            {(m) => (
              <button
                type="button"
                class={[s.mode, { [s.active]: m.prefix === prefix() }]}
                aria-pressed={m.prefix === prefix() ? "true" : "false"}
                onClick={() => setOmnibarText(m.prefix + query())}
              >
                <Show when={m.prefix}>{(p) => <Kbd keys={p()} />}</Show>
                {m.label}
              </button>
            )}
          </For>
          <span class="spacer" />
          <Show when={modified()}>
            {(what) => (
              <span class={s.modified}>
                <Kbd keys="mod+Enter" /> {what()}
              </span>
            )}
          </Show>
        </>
      }
    >
      {(r) => (
        <>
          <Show when={r.icon}>{(icon) => <Icon name={icon()} />}</Show>
          <Show when={r.isCode} fallback={<ResultText result={r} />}>
            <code class="clip">{r.text}</code>
          </Show>
          <Show when={r.tag}>{(tag) => <Tag>{tag()}</Tag>}</Show>
          <span class="spacer" />
          <Show when={r.detail}>{(detail) => <span class="soft clip">{detail()}</span>}</Show>
          <Show when={r.host}>{(host) => <HostTag host={host()} hosts={hostNames()} />}</Show>
          <Show when={r.keys}>{(keys) => <Kbd keys={keys()} />}</Show>
        </>
      )}
    </Picker>
  );
}

function ResultText(props: { result: Result }) {
  return (
    <span class="clip" title={props.result.text}>
      <Matched text={props.result.text} at={props.result.at ?? []} />
    </span>
  );
}
