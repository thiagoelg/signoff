import {
  type Accessor,
  createDeferred,
  createEffect,
  createMemo,
  createSignal,
  For,
  isPending,
  onCleanup,
  onSettled,
  Show,
} from "solid-js";
import { api, type FollowedRepo, type PRSummary, prKey } from "~/api";
import { createDebounced } from "~/lib/debounced";
import { fuzzyFilter } from "~/lib/fuzzy";
import { changeSettings, currentSettings, hostNames, parsePullLink, saveSettings } from "~/state";
import {
  Age,
  Avatar,
  BusyLine,
  CheckIcon,
  Dialog,
  HostTag,
  IconButton,
  Kbd,
  SearchField,
  StatusIcon,
  Tag,
  toast,
  toastError,
  VirtualList,
} from "~/ui";
import { cardKey } from "./columns";
import { columnOf, columns, moveCard, release, remember } from "./store";
import s from "./track-dialog.module.css";

const ROW = 46;
const SEARCH_DELAY = 300;
const SHORTEST_SEARCH = 3;
// GitHub sorts all repositories of one search together, so quiet ones at the end are left out.
const REPOS_PER_SEARCH = 60;

const repoKey = (r: { host: string; owner: string; repo: string }) => `${r.host}/${r.owner}/${r.repo}`;
const repoName = (key: string) =>
  key
    .split("/")
    .slice(hostNames().length > 1 ? 0 : 1)
    .join("/");

const [repos, setRepos] = createSignal<FollowedRepo[]>([]);
const [selectedRepo, setSelectedRepo] = createSignal<string>();

async function loadRepos(): Promise<FollowedRepo[]> {
  const answers = await Promise.allSettled(hostNames().map((h) => api.followedRepos(h)));
  const loaded = answers.flatMap((a) => (a.status === "fulfilled" ? a.value : []));
  const failed = answers.find((a) => a.status === "rejected");
  if (failed) {
    toastError(failed.reason);
  }
  return setRepos(loaded);
}

/** Finds open pull requests in the given repositories, with one search for each host. */
async function openPulls(list: FollowedRepo[], text: string, signal: AbortSignal): Promise<PRSummary[]> {
  const byHost = Map.groupBy(
    list.filter((r) => r.openPulls > 0),
    (r) => r.host,
  );
  const results = await Promise.all(
    [...byHost].map(([host, group]) => {
      const scope = group.slice(0, REPOS_PER_SEARCH).map((r) => `repo:${r.owner}/${r.repo}`);
      return api.searchPulls(host, `is:open ${scope.join(" ")} sort:updated-desc ${text}`, signal);
    }),
  );
  return results.flat().sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
}

/** Loads pull requests for the list. The calling computation stops that when it runs again. */
async function load(list: FollowedRepo[], text: string): Promise<{ text: string; pulls: PRSummary[] }> {
  const controller = new AbortController();
  onCleanup(() => controller.abort());
  try {
    const pulls = await openPulls(list, text, controller.signal);
    remember(pulls);
    return { text, pulls };
  } catch (e) {
    if (!controller.signal.aborted) {
      toastError(e);
    }
    return { text, pulls: [] };
  }
}

/** Lists the open pull requests of the repositories the user follows, to put them in a column. */
export function TrackDialog(props: { column: string; onClose: () => void }) {
  let input!: HTMLInputElement;
  let repoInput!: HTMLInputElement;
  const [query, setQuery] = createSignal("");
  const [active, setActive] = createSignal(0);
  const [reposLoading, setReposLoading] = createSignal(true);
  const refreshRepos = () => loadRepos().finally(() => setReposLoading(false));
  onSettled(() => {
    void refreshRepos();
    input.focus();
  });

  const scope = createMemo(() => {
    const key = selectedRepo();
    return key ? repos().filter((r) => repoKey(r) === key) : repos();
  });
  const typed = createDebounced(() => query().trim(), SEARCH_DELAY);
  const searched = createMemo(() =>
    typed().length < SHORTEST_SEARCH || parsePullLink(typed(), hostNames()) ? "" : typed(),
  );
  const latest = createDeferred(() => (scope().length > 0 ? load(scope(), "") : undefined), {
    loadingValue: undefined,
  });
  const matching = createDeferred(() => (searched() ? load(scope(), searched()) : undefined), {
    loadingValue: undefined,
  });
  const isLoading = (answer: Accessor<unknown>, wanted: boolean) =>
    isPending(answer) || (wanted && !answer());
  const busy = () =>
    reposLoading() || isLoading(latest, scope().length > 0) || isLoading(matching, searched() !== "");
  const rows = createMemo(() => {
    const text = query().trim();
    const known = fuzzyFilter(
      text,
      latest()?.pulls ?? [],
      (p) => `${p.owner}/${p.repo}#${p.number} ${p.author.login} ${p.title}`,
      200,
    ).map((h) => h.item);
    const seen = new Set(known.map(prKey));
    const more = text && matching()?.text === text ? matching()!.pulls : [];
    return [...known, ...more.filter((p) => !seen.has(prKey(p)))];
  });
  createEffect(
    () => [query(), selectedRepo()],
    () => {
      setActive(0);
    },
  );

  const title = () => columns().find((c) => c.id === props.column)?.title;
  const isHere = (key: string) => columnOf(key)?.id === props.column;
  const toggle = (pull: PRSummary) => {
    const key = cardKey(pull);
    if (isHere(key)) {
      release(key);
    } else {
      moveCard(pull, props.column);
    }
  };
  const onKey = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const delta = e.key === "ArrowDown" ? 1 : -1;
      setActive((a) => Math.max(0, Math.min(rows().length - 1, a + delta)));
    } else if (e.key === "Enter") {
      e.preventDefault();
      const link = parsePullLink(query(), hostNames());
      const pull = rows()[active()];
      if (link) {
        moveCard(link, props.column);
        toast(`${link.owner}/${link.repo}#${link.number} added.`);
        setQuery("");
      } else if (pull) {
        toggle(pull);
      }
    }
  };
  const addRepo = async (e: Event) => {
    e.preventDefault();
    const text = repoInput.value
      .trim()
      .replace(/^https?:\/\//, "")
      .replace(/\/$/, "");
    const parts = text.split("/");
    const key = parts.length === 2 ? `${hostNames()[0]}/${text}` : text;
    if (key.split("/").length !== 3 || !hostNames().includes(key.split("/")[0])) {
      toast("Write the repository as owner/name.", { kind: "error" });
      return;
    }
    const before = currentSettings().followedRepos;
    changeSettings({ followedRepos: [...before.filter((r) => r !== key), key] });
    await saveSettings();
    const added = (await loadRepos()).find((r) => repoKey(r).toLowerCase() === key.toLowerCase());
    if (added) {
      repoInput.value = "";
      setSelectedRepo(repoKey(added));
    } else {
      changeSettings({ followedRepos: before });
      toast(`${key} was not found, or your login cannot see it.`, { kind: "error" });
    }
  };
  const removeRepo = (key: string) => {
    const kept = currentSettings().followedRepos.filter((r) => r.toLowerCase() !== key.toLowerCase());
    changeSettings({ followedRepos: kept });
    if (selectedRepo() === key) {
      setSelectedRepo(undefined);
    }
    void saveSettings().then(refreshRepos);
  };

  return (
    <Dialog
      label="Track pull requests"
      bare
      size="widest"
      onClose={props.onClose}
      footer={
        <>
          <Kbd keys="Enter" /> adds or removes
          <span class="spacer" />
          Repositories you watch on GitHub, and those you add here
        </>
      }
    >
      <header class={s.head}>
        <SearchField
          icon
          ref={(el) => {
            input = el;
          }}
          value={query()}
          placeholder={`Find open pull requests for "${title()}", or paste a link`}
          onInput={setQuery}
          onKeyDown={onKey}
        />
        <IconButton icon="close" label="Close" keys="Escape" onClick={props.onClose} />
      </header>
      <BusyLine busy={busy()} />
      <div class={s.body}>
        <nav class={s.repos} aria-label="Repositories">
          <button
            type="button"
            class={s.repo}
            aria-pressed={`${!selectedRepo()}`}
            onClick={() => setSelectedRepo(undefined)}
          >
            <span class="clip">All repositories you follow</span>
          </button>
          <For each={repos()}>
            {(r) => {
              const key = repoKey(r);
              return (
                <div class={s.followed}>
                  <button
                    type="button"
                    class={s.repo}
                    aria-pressed={`${selectedRepo() === key}`}
                    title={key}
                    onClick={() => setSelectedRepo(key)}
                  >
                    <span class="clip">
                      {r.owner}/{r.repo}
                    </span>
                    <HostTag host={r.host} hosts={hostNames()} />
                    <span class="spacer" />
                    <small>{r.openPulls || ""}</small>
                  </button>
                  <Show when={r.added}>
                    <IconButton
                      icon="close"
                      size="small"
                      label={`Stop following ${repoName(key)} here`}
                      onClick={() => removeRepo(key)}
                    />
                  </Show>
                </div>
              );
            }}
          </For>
          <form class={s.add} onSubmit={addRepo}>
            <input ref={repoInput} type="text" placeholder="Add owner/name" spellcheck="false" />
          </form>
        </nav>
        <Show
          when={rows().length > 0}
          fallback={
            <p class={s.empty}>
              {busy()
                ? "Loading…"
                : repos().length === 0
                  ? "You do not watch any repository on GitHub. Add one on the left."
                  : "No open pull request matches."}
            </p>
          }
        >
          <VirtualList items={rows()} rowHeight={ROW} active={active()} class={s.list}>
            {(pull, index) => {
              const key = cardKey(pull);
              return (
                <button
                  type="button"
                  class={[s.pull, { [s.active]: active() === index }]}
                  aria-pressed={`${isHere(key)}`}
                  onPointerMove={() => setActive(index)}
                  onClick={() => toggle(pull)}
                >
                  <span class={s.tick}>
                    <Show when={isHere(key)}>
                      <StatusIcon status="ok" label="In this column" />
                    </Show>
                  </span>
                  <Avatar actor={pull.author} size={20} />
                  <span class={s.what}>
                    <strong class="clip">{pull.title}</strong>
                    <span class="row small soft">
                      <span class="clip">
                        {pull.owner}/{pull.repo} #{pull.number}
                      </span>
                      <HostTag host={pull.host} hosts={hostNames()} />
                      <span class="nowrap">{pull.author.login}</span>
                    </span>
                  </span>
                  <Show when={!isHere(key) && columnOf(key)}>{(c) => <Tag>{c().title}</Tag>}</Show>
                  <Show when={pull.draft}>
                    <Tag>draft</Tag>
                  </Show>
                  <Age at={pull.updatedAt} />
                  <CheckIcon state={pull.checkState} />
                </button>
              );
            }}
          </VirtualList>
        </Show>
      </div>
    </Dialog>
  );
}
