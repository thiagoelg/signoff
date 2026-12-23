import { createEffect, createMemo, createSignal, For, onSettled, Show } from "solid-js";
import type { Column, PRRef, PRSummary } from "~/api";
import { fuzzyMatch } from "~/lib/fuzzy";
import {
  boardProblems,
  boardsLoading,
  changeSettings,
  currentSettings,
  hostNames,
  loadedBoards,
  openPull,
  parsePullLink,
  refreshBoards,
  registerCommands,
  searchEverywhere,
} from "~/state";
import {
  Banner,
  BusyLine,
  Button,
  copyText,
  Empty,
  IconButton,
  Kbd,
  type MenuItem,
  openMenu,
  SearchField,
  toast,
  toastError,
} from "~/ui";
import { ColumnView } from "./column";
import { ColumnDialog } from "./column-dialog";
import { cardKey, indexInGap, nextOf } from "./columns";
import { dragged, endDrag, setGap, setTarget, target } from "./drag";
import { BoardFooter } from "./footer";
import { startResize } from "./resize";
import { inScope, partOf, qualifierOf, type ScopeKind } from "./scope";
import { ScopeButton, ScopePicker } from "./scope-picker";
import s from "./screen.module.css";
import {
  columnOf,
  columns,
  deleteColumn,
  hasColumnWidths,
  isDone,
  isSearchResult,
  missingColumns,
  moveCard,
  pullOf,
  release,
  releaseDone,
  reorderCard,
  reorderColumn,
  resetColumnWidths,
  resetOrder,
  restoreColumns,
  saveColumns,
  settledColumns,
  shownColumns,
  showSearchResults,
  trackedColumn,
  useAsQueue,
} from "./store";
import { TrackDialog } from "./track-dialog";

const REFRESH = 120_000;
const NEW_COLUMN = "new";
const RESIZE_STEP = 40;

interface Selection {
  column: string;
  key: string;
}

type Overlay =
  | { type: "scope"; kind: ScopeKind }
  | { type: "track"; column: string }
  | { type: "column"; column?: Column; card?: PRRef };

const matches = (query: string, p: PRSummary): boolean =>
  fuzzyMatch(query, `${p.owner}/${p.repo}#${p.number} ${p.author.login} ${p.title}`) !== null ||
  p.labels.some((l) => l.name.toLowerCase().includes(query.toLowerCase()));

const filter = () => currentSettings().boardFilter;
const setFilter = (boardFilter: string) => changeSettings({ boardFilter });
const scope = () => currentSettings().boardScope;
const setScope = (boardScope: string) => changeSettings({ boardScope });
const [selected, setSelected] = createSignal<Selection>();

export function BoardScreen() {
  let input!: HTMLInputElement;
  let board!: HTMLDivElement;
  const [inFilter, setInFilter] = createSignal(false);
  const [searching, setSearching] = createSignal(false);
  const [searchedFor, setSearchedFor] = createSignal("");
  const [overlay, setOverlay] = createSignal<Overlay | null>(null);
  let search: AbortController | undefined;

  onSettled(() => {
    document.title = "Signoff";
    // The board handles the keys, so the page itself must not keep an old focus.
    (document.activeElement as HTMLElement | null)?.blur();
    void refreshBoards();
    const timer = setInterval(() => !document.hidden && refreshBoards(), REFRESH);
    return () => {
      clearInterval(timer);
      search?.abort();
      showSearchResults(undefined);
    };
  });

  createEffect(settledColumns, (settled) => {
    if (settled) {
      saveColumns(settled);
    }
  });

  const visible = createMemo(() => {
    const q = filter().trim();
    return shownColumns().map((column) => {
      const keepAll = !q || (isSearchResult(column.id) && searchedFor() === q);
      const near = column.cards.filter((key) => inScope(key, scope()));
      const cards = keepAll
        ? near
        : near.filter((key) => {
            const p = pullOf(key);
            return p && matches(q, p);
          });
      return { column, cards, filtered: !keepAll || scope() !== "" };
    });
  });
  const firstCard = (): Selection | undefined => {
    const first = visible().find((v) => v.cards.length > 0);
    return first && { column: first.column.id, key: first.cards[0] };
  };
  /** The selected card. While the user types a filter, it is the first match until they select another one. */
  const current = createMemo((): Selection | undefined => {
    const chosen = selected();
    if (chosen && visible().some((v) => v.column.id === chosen.column && v.cards.includes(chosen.key))) {
      return chosen;
    }
    return inFilter() && filter().trim() ? firstCard() : undefined;
  });
  const currentPull = () => {
    const c = current();
    return c && pullOf(c.key);
  };
  const cardElement = (key: string) => board?.querySelector<HTMLElement>(`[data-card="${CSS.escape(key)}"]`);
  createEffect(
    selected,
    (c) => {
      if (c) {
        cardElement(c.key)?.scrollIntoView({ block: "nearest", inline: "nearest" });
      }
    },
    { defer: true },
  );

  const unselect = () => {
    setSelected(undefined);
    // A card that keeps the focus would still react to Enter.
    (document.activeElement as HTMLElement | null)?.blur();
  };

  const move = (delta: number) => () => {
    const from = current();
    const c = from ?? firstCard();
    const cards = visible().find((v) => v.column.id === c?.column)?.cards;
    if (c && cards) {
      const start = from ? cards.indexOf(from.key) : -1;
      const at = Math.max(0, Math.min(cards.length - 1, start + delta));
      setSelected({ column: c.column, key: cards[at] });
    }
  };
  const moveSideways = (delta: 1 | -1) => () => {
    const c = current();
    const list = visible();
    if (!c) {
      setSelected(firstCard());
      return;
    }
    const from = list.findIndex((v) => v.column.id === c.column);
    const row = list[from].cards.indexOf(c.key);
    for (let i = from + delta; i >= 0 && i < list.length; i += delta) {
      const { cards, column } = list[i];
      if (cards.length > 0) {
        setSelected({ column: column.id, key: cards[Math.min(row, cards.length - 1)] });
        return;
      }
    }
  };
  const carry = (delta: 1 | -1) => () => {
    const c = current();
    const pull = currentPull();
    const all = columns();
    const to = all[all.findIndex((x) => x.id === c?.column) + delta];
    if (pull && c && to && !isSearchResult(c.column)) {
      moveCard(pull, to.id);
      setSelected({ column: to.id, key: c.key });
    }
  };
  const shift = (delta: 1 | -1) => () => {
    const c = current();
    const shown = visible().find((v) => v.column.id === c?.column);
    const neighbor = shown?.cards[shown.cards.indexOf(c!.key) + delta];
    if (c && shown && neighbor && !isSearchResult(c.column)) {
      reorderCard(c.key, delta < 0 ? neighbor : nextOf(shown.column.cards, neighbor));
      setSelected({ ...c });
    }
  };
  const canResize = () => columns().length > 1 && visible().length === columns().length;
  /** The last column has no border on its right, so its left one moves the other way. */
  const resizeCurrent = (distance: number) => () => {
    const index = columns().findIndex((c) => c.id === current()?.column);
    const isLast = index === columns().length - 1;
    if (index >= 0) {
      startResize(board, isLast ? index - 1 : index)(isLast ? -distance : distance);
    }
  };
  const openCard = (column: string, key: string) => {
    setSelected({ column, key });
    useAsQueue(visible().find((v) => v.column.id === column)?.cards ?? []);
  };
  const open = () => {
    const link = parsePullLink(filter(), hostNames());
    const c = current();
    const pull = currentPull();
    if (link) {
      setFilter("");
      openPull(link);
    } else if (c && pull) {
      openCard(c.column, c.key);
      openPull(pull);
    }
  };
  const searchGitHub = async () => {
    const query = filter().trim();
    if (!query) {
      return;
    }
    search?.abort();
    const mine = new AbortController();
    search = mine;
    setSearching(true);
    try {
      const hosts = scope() ? [scope().split("/")[0]] : undefined;
      const results = await searchEverywhere(`${query} ${qualifierOf(scope())}`, mine.signal, hosts);
      setSearchedFor(query);
      showSearchResults(results);
      setSelected(undefined);
      board?.scrollTo({ left: 0 });
    } catch (e) {
      if (!mine.signal.aborted) {
        toastError(e);
      }
    } finally {
      if (search === mine) {
        setSearching(false);
      }
    }
  };
  const clear = () => {
    setFilter("");
    showSearchResults(undefined);
  };

  const goBack = () => {
    if (filter() || shownColumns().some((c) => isSearchResult(c.id))) {
      clear();
    } else {
      unselect();
    }
  };
  const pickScope = (kind: ScopeKind) => () => setOverlay({ type: "scope", kind });

  const moveItems = (key: string): MenuItem[] => {
    const pull = pullOf(key);
    const from = columnOf(key)?.id;
    return columns().map((c) => ({
      label: `Move to "${c.title}"`,
      disabled: !pull || c.id === from,
      run: () => {
        moveCard(pull!, c.id);
        setSelected({ column: c.id, key });
      },
    }));
  };
  const releaseItem = (key: string): MenuItem[] =>
    columnOf(key)?.placed.includes(key)
      ? [{ label: "Remove from this column", keys: "Delete", run: () => release(key) }]
      : [];
  const cardMenu = (column: string, key: string, at: { x: number; y: number }) => {
    setSelected({ column, key });
    const pull = pullOf(key);
    openMenu(at, [
      ...(pull
        ? [
            { label: "Review", keys: "Enter", run: open },
            {
              label: "Open on GitHub",
              keys: "g h",
              run: () => void window.open(pull.url, "_blank", "noopener"),
            },
            { label: "Copy link", keys: "y", run: () => void copyText(pull.url) },
            { label: "Copy branch name", run: () => void copyText(pull.headRef) },
            {
              label: `Only show ${pull.owner}/${pull.repo}`,
              run: () => setScope(partOf(cardKey(pull), "repository")),
            },
            null,
            {
              label: "Move to the top",
              disabled: columnOf(key)?.cards[0] === key,
              run: () => reorderCard(key, columnOf(key)?.cards[0]),
            },
            ...moveItems(key),
          ]
        : []),
      ...releaseItem(key),
    ]);
  };
  const columnMenu = (id: string, at: { x: number; y: number }) => {
    const index = columns().findIndex((c) => c.id === id);
    const column = columns()[index];
    openMenu(at, [
      { label: "Edit…", run: () => setOverlay({ type: "column", column }) },
      { label: "Pick pull requests…", run: () => setOverlay({ type: "track", column: id }) },
      {
        label: "Remove merged and closed ones you moved here",
        disabled: !shownColumns().some((c) => c.id === id && c.placed.some(isDone)),
        run: () => releaseDone(id),
      },
      {
        label: "Sort by the latest activity again",
        disabled: !shownColumns().some((c) => c.id === id && c.ranked.length > 0),
        run: () => resetOrder(id),
      },
      null,
      { label: "Move left", disabled: index === 0, run: () => reorderColumn(id, index - 1) },
      {
        label: "Move right",
        disabled: index === columns().length - 1,
        run: () => reorderColumn(id, index + 1),
      },
      { label: "Reset the width of all columns", disabled: !hasColumnWidths(), run: resetColumnWidths },
      null,
      { label: "Delete the column", danger: true, run: () => deleteColumn(id) },
    ]);
  };
  const draggedColumn = () => {
    const what = dragged();
    return what?.type === "column" ? columns().findIndex((c) => c.id === what.id) : -1;
  };
  const gapAt = (from: number, x: number): number | null => {
    const boxes = [...board.querySelectorAll("[data-column]")].map((el) => el.getBoundingClientRect());
    const at = boxes.filter((box) => box.left + box.width / 2 < x).length;
    return indexInGap(from, at) === from ? null : at;
  };
  const onColumnDragOver = (e: DragEvent) => {
    const from = draggedColumn();
    if (from < 0) {
      return;
    }
    e.preventDefault();
    setGap(gapAt(from, e.clientX));
  };
  const onNewColumnDragOver = (e: DragEvent) => {
    if (dragged()?.type === "card") {
      e.preventDefault();
      setTarget({ column: NEW_COLUMN });
    }
  };
  const onColumnDrop = (e: DragEvent) => {
    const from = draggedColumn();
    if (from < 0) {
      return;
    }
    e.preventDefault();
    const at = gapAt(from, e.clientX);
    endDrag();
    if (at !== null) {
      reorderColumn(columns()[from].id, indexInGap(from, at));
    }
  };
  const track = () => setOverlay({ type: "track", column: trackedColumn() });
  const newColumn = () => setOverlay({ type: "column" });
  const onCurrent = (run: (key: string) => void) => () => {
    const c = current();
    if (c) {
      run(c.key);
    } else {
      toast("Select a card first.");
    }
  };

  registerCommands(() => [
    { id: "board.down", title: "Next card", group: "Board", keys: ["j", "ArrowDown"], run: move(1) },
    { id: "board.up", title: "Previous card", group: "Board", keys: ["k", "ArrowUp"], run: move(-1) },
    {
      id: "board.left",
      title: "Column to the left",
      group: "Board",
      keys: ["h", "ArrowLeft"],
      run: moveSideways(-1),
    },
    {
      id: "board.right",
      title: "Column to the right",
      group: "Board",
      keys: ["l", "ArrowRight"],
      run: moveSideways(1),
    },
    { id: "board.top", title: "First card", group: "Board", keys: ["g g", "Home"], run: move(-1e6) },
    { id: "board.end", title: "Last card", group: "Board", keys: ["G", "End"], run: move(1e6) },
    { id: "board.open", title: "Review it", group: "Board", keys: ["Enter"], run: onCurrent(open) },
    {
      id: "board.shift-down",
      title: "Move the card down",
      group: "Board",
      keys: ["J", "shift+ArrowDown"],
      run: onCurrent(shift(1)),
    },
    {
      id: "board.shift-up",
      title: "Move the card up",
      group: "Board",
      keys: ["K", "shift+ArrowUp"],
      run: onCurrent(shift(-1)),
    },
    {
      id: "board.carry-left",
      title: "Move the card to the left",
      group: "Board",
      keys: ["H", "shift+ArrowLeft"],
      run: onCurrent(carry(-1)),
    },
    {
      id: "board.carry-right",
      title: "Move the card to the right",
      group: "Board",
      keys: ["L", "shift+ArrowRight"],
      run: onCurrent(carry(1)),
    },
    {
      id: "board.move",
      title: "Move the card to…",
      group: "Board",
      keys: ["m"],
      run: onCurrent((key) => {
        const box = cardElement(key)?.getBoundingClientRect();
        openMenu({ x: (box?.left ?? 0) + 12, y: (box?.top ?? 0) + 24 }, moveItems(key));
      }),
    },
    {
      id: "board.release",
      title: "Remove the card from its column",
      group: "Board",
      keys: ["Delete"],
      enabled: () => {
        const c = current();
        return c !== undefined && columnOf(c.key)?.placed.includes(c.key) === true;
      },
      run: onCurrent(release),
    },
    {
      id: "board.wider",
      title: "Make the column wider",
      group: "Board",
      keys: [">"],
      enabled: canResize,
      run: onCurrent(resizeCurrent(RESIZE_STEP)),
    },
    {
      id: "board.narrower",
      title: "Make the column narrower",
      group: "Board",
      keys: ["<"],
      enabled: canResize,
      run: onCurrent(resizeCurrent(-RESIZE_STEP)),
    },
    { id: "board.track", title: "Track pull requests", group: "Board", keys: ["t"], run: track },
    { id: "board.new-column", title: "New column", group: "Board", keys: ["N"], run: newColumn },
    {
      id: "board.restore",
      title: "Bring back the default columns",
      group: "Board",
      enabled: () => missingColumns().length > 0,
      run: restoreColumns,
    },
    {
      id: "board.filter",
      title: "Filter, search GitHub, or paste a link",
      group: "Board",
      keys: ["/", "mod+f"],
      whileTyping: true,
      run: () => {
        input.focus();
        input.select();
      },
    },
    {
      id: "board.organization",
      title: "Show only one organization",
      group: "Board",
      keys: ["o"],
      run: pickScope("organization"),
    },
    {
      id: "board.repository",
      title: "Show only one repository",
      group: "Board",
      keys: ["r"],
      run: pickScope("repository"),
    },
    { id: "board.refresh", title: "Refresh", group: "Board", keys: ["R"], run: () => void refreshBoards() },
    {
      id: "board.github",
      title: "Open on GitHub",
      group: "Board",
      keys: ["g h"],
      run: onCurrent(() => {
        const pull = currentPull();
        if (pull) {
          window.open(pull.url, "_blank", "noopener");
        }
      }),
    },
    {
      id: "board.copy-link",
      title: "Copy the link",
      group: "Board",
      keys: ["y"],
      run: onCurrent(() => {
        const pull = currentPull();
        if (pull) {
          void copyText(pull.url);
        }
      }),
    },
    {
      id: "board.clear",
      title: "Clear the filter or the selection",
      group: "Board",
      keys: ["Escape"],
      run: goBack,
    },
  ]);

  return (
    <div class={s.screen}>
      <header class={s.bar}>
        <div class={s.filter} onFocusIn={() => setInFilter(true)} onFocusOut={() => setInFilter(false)}>
          <SearchField
            icon
            ref={(el) => {
              input = el;
            }}
            value={filter()}
            placeholder="Filter the board, or paste a link"
            onInput={setFilter}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                e.preventDefault();
                move(e.key === "ArrowDown" ? 1 : -1)();
              } else if (e.key === "Enter") {
                e.preventDefault();
                const nothing = !current() && !parsePullLink(filter(), hostNames());
                if (e.ctrlKey || e.metaKey || nothing) {
                  void searchGitHub();
                } else {
                  open();
                }
              } else if (e.key === "Escape") {
                clear();
                input.blur();
              }
            }}
          >
            <Show when={filter()} fallback={<Kbd keys="/" />}>
              <Button size="small" keys="mod+Enter" onClick={searchGitHub}>
                Search GitHub
              </Button>
            </Show>
          </SearchField>
        </div>
        <ScopeButton kind="organization" scope={scope()} keys="o" onOpen={pickScope("organization")} />
        <ScopeButton kind="repository" scope={scope()} keys="r" onOpen={pickScope("repository")} />
        <span class="spacer" />
        <Button icon="plus" keys="t" onClick={track}>
          Track pull requests
        </Button>
      </header>
      <BusyLine busy={boardsLoading() || searching()} />
      <For each={Object.entries(boardProblems())}>
        {([host, message]) => (
          <Banner bad>
            <strong>{host}</strong> {message}
          </Banner>
        )}
      </For>
      <Show
        when={hostNames().length > 0}
        fallback={
          <Empty title="Sign in to GitHub first">
            <p>Signoff uses the login of the GitHub CLI. Run this command and reload the window:</p>
            <pre>gh auth login</pre>
            <p class="soft">
              For GitHub Enterprise, add <code>--hostname github.example.com</code>.
            </p>
          </Empty>
        }
      >
        <Show
          when={loadedBoards().length > 0 || !boardsLoading()}
          fallback={<p class={s.loading}>Loading your pull requests…</p>}
        >
          {/* biome-ignore lint/a11y/noStaticElementInteractions: the menu of a column moves it, too */}
          {/* biome-ignore lint/a11y/useKeyWithClickEvents: Escape unselects a card, too */}
          <div
            class={s.board}
            ref={board}
            onDragEnter={onColumnDragOver}
            onDragOver={onColumnDragOver}
            onDrop={onColumnDrop}
            onClick={(e) => {
              if (!(e.target as Element).closest("[data-card], button, a, [data-resizer]")) {
                unselect();
              }
            }}
            onDragLeave={(e) => {
              if (!board.contains(e.relatedTarget as Node | null)) {
                setTarget(null);
                setGap(null);
              }
            }}
          >
            <For each={visible()} keyed={(v) => v.column.id}>
              {(shown, index) => (
                <ColumnView
                  column={shown().column}
                  cards={shown().cards}
                  filtered={shown().filtered}
                  first={index() === 0}
                  selected={current()?.column === shown().column.id ? current()?.key : undefined}
                  onSelect={(key) => setSelected({ column: shown().column.id, key })}
                  onOpen={(key) => openCard(shown().column.id, key)}
                  onCardMenu={(key, at) => cardMenu(shown().column.id, key, at)}
                  onColumnMenu={(at) => columnMenu(shown().column.id, at)}
                  onTrack={() => setOverlay({ type: "track", column: shown().column.id })}
                  onResize={
                    canResize() && index() < columns().length - 1
                      ? () => startResize(board, index())
                      : undefined
                  }
                  onClose={clear}
                />
              )}
            </For>
            {/* biome-ignore lint/a11y/noStaticElementInteractions: the button inside does the same */}
            <div
              class={[s.add, { [s.target]: target()?.column === NEW_COLUMN }]}
              onDragEnter={onNewColumnDragOver}
              onDragOver={onNewColumnDragOver}
              onDrop={(e) => {
                e.preventDefault();
                const what = dragged();
                endDrag();
                if (what?.type === "card") {
                  setOverlay({ type: "column", card: pullOf(what.key) });
                }
              }}
            >
              <IconButton icon="plus" label="New column" keys="N" onClick={newColumn} />
              <Show when={columns().length === 0}>
                <Button onClick={restoreColumns}>Bring back the default columns</Button>
              </Show>
            </div>
          </div>
        </Show>
      </Show>
      <BoardFooter />
      <Show when={overlay()} keyed>
        {(o) =>
          o.type === "scope" ? (
            <ScopePicker kind={o.kind} scope={scope()} onPick={setScope} onClose={() => setOverlay(null)} />
          ) : o.type === "track" ? (
            <TrackDialog column={o.column} onClose={() => setOverlay(null)} />
          ) : (
            <ColumnDialog
              column={o.column}
              onSaved={(id) => o.card && moveCard(o.card, id)}
              onClose={() => setOverlay(null)}
            />
          )
        }
      </Show>
    </div>
  );
}
