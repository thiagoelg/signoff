import { For, Show } from "solid-js";
import { Count, IconButton, Link, Resizer } from "~/ui";
import { Card } from "./card";
import s from "./column.module.css";
import { nextOf, type ShownColumn } from "./columns";
import { dragged, endDrag, gap, setTarget, startDrag, target } from "./drag";
import { columnOf, columns, isSearchResult, moveCard, pullOf, reorderCard, resetColumnWidths } from "./store";

interface Props {
  column: ShownColumn;
  /** The cards that match the filter. */
  cards: string[];
  filtered: boolean;
  /** Stands out, because the work starts there. */
  first: boolean;
  /** The key of the selected card, if it is in this column. */
  selected?: string;
  onSelect: (key: string) => void;
  onOpen: (key: string) => void;
  onCardMenu: (key: string, at: { x: number; y: number }) => void;
  onColumnMenu: (at: { x: number; y: number }) => void;
  onTrack: () => void;
  /** Starts to move the border on the right. Left out when there is no column to share the space with. */
  onResize?: () => (distance: number) => void;
  onClose: () => void;
}

/** Finds the card below the pointer, which the dragged card would go before. */
function cardBelow(list: HTMLElement, y: number): string | undefined {
  for (const el of list.querySelectorAll<HTMLElement>("[data-card]")) {
    const box = el.getBoundingClientRect();
    if (y < box.top + box.height / 2) {
      return el.dataset.card;
    }
  }
  return undefined;
}

export function ColumnView(props: Props) {
  let list!: HTMLDivElement;
  const temporary = () => isSearchResult(props.column.id);
  const isTarget = () => dragged() !== null && target()?.column === props.column.id;
  const isDragged = () => {
    const d = dragged();
    return d?.type === "column" && d.id === props.column.id;
  };
  const isBesideGap = (side: 0 | 1) =>
    gap() !== null && columns().findIndex((c) => c.id === props.column.id) + side === gap();
  const isAtEnd = () => {
    const d = dragged();
    return isTarget() && !target()?.before && d?.type === "card" && props.column.cards.includes(d.key);
  };
  const hidden = () => (props.filtered ? 0 : props.column.total - props.cards.length);

  // A quick drop can come right after dragenter, without any dragover.
  const onDragOver = (e: DragEvent) => {
    const what = dragged();
    if (what?.type !== "card" || temporary()) {
      return;
    }
    e.preventDefault();
    setTarget({ column: props.column.id, before: cardBelow(list, e.clientY) });
  };
  const onDrop = (e: DragEvent) => {
    const what = dragged();
    if (what?.type !== "card") {
      return;
    }
    e.preventDefault();
    const before = cardBelow(list, e.clientY);
    endDrag();
    const pull = pullOf(what.key);
    if (before === what.key) {
      return;
    }
    if (columnOf(what.key)?.id === props.column.id) {
      reorderCard(what.key, before ?? nextOf(props.column.cards, props.cards.at(-1)!));
    } else if (pull) {
      moveCard(pull, props.column.id, before);
    }
    props.onSelect(what.key);
  };
  const openMenu = (e: MouseEvent) => {
    e.preventDefault();
    if (!temporary()) {
      props.onColumnMenu({ x: e.clientX, y: e.clientY });
    }
  };

  return (
    <section
      class={[
        s.column,
        {
          [s.first]: props.first,
          [s.target]: isTarget(),
          [s.dragged]: isDragged(),
          [s.gapBefore]: isBesideGap(0),
          // Only the last column shows the gap after it. The others leave that to their neighbor.
          [s.gapAfter]: gap() === columns().length && isBesideGap(1),
        },
      ]}
      style={{ "--width": props.column.width }}
      data-column={temporary() ? undefined : props.column.id}
      aria-label={props.column.title}
      onDragEnter={onDragOver}
      onDragOver={onDragOver}
      onDrop={onDrop}
    >
      {/* biome-ignore lint/a11y/noStaticElementInteractions: the menu button offers the same actions */}
      <header
        class={s.head}
        draggable={`${!temporary()}`}
        onDragStart={(e) => startDrag(e, { type: "column", id: props.column.id })}
        onDragEnd={endDrag}
        onContextMenu={openMenu}
      >
        <h2 class="clip">{props.column.title}</h2>
        <span class="spacer" />
        <Show
          when={!temporary()}
          fallback={
            <IconButton
              icon="close"
              size="small"
              label="Close the results"
              keys="Escape"
              onClick={props.onClose}
            />
          }
        >
          <span class={s.actions}>
            <IconButton
              icon="plus"
              size="small"
              label="Add pull requests to this column"
              onClick={props.onTrack}
            />
            <IconButton icon="more" size="small" label="Change this column" onClick={openMenu} />
          </span>
        </Show>
        <Count value={props.filtered ? props.cards.length : props.column.total} strong={props.first} />
      </header>
      <div class={s.cards} ref={list}>
        <For each={props.cards}>
          {(key) => (
            <Card
              id={key}
              column={props.column.id}
              active={props.selected === key}
              onSelect={() => props.onSelect(key)}
              onOpen={() => props.onOpen(key)}
              onMenu={(at) => props.onCardMenu(key, at)}
            />
          )}
        </For>
        <Show when={isAtEnd()}>
          <div class={s.dropEnd} />
        </Show>
        <Show when={props.column.problem}>
          <p class={`${s.note} ${s.problem}`}>{props.column.problem}</p>
        </Show>
        <Show when={props.cards.length === 0 && !props.filtered && !props.column.problem}>
          <p class={s.note}>
            <Show when={!props.column.query && !temporary()} fallback="Nothing here.">
              Drag pull requests here, or <Link onClick={props.onTrack}>pick some</Link>
            </Show>
          </p>
        </Show>
        <Show when={props.filtered && props.column.total > props.column.cards.length}>
          <p class={s.note}>
            Only the latest {props.column.cards.length} of {props.column.total} were filtered.
          </p>
        </Show>
        <Show when={hidden() > 0}>
          <p class={s.note}>{hidden()} older ones are not shown.</p>
        </Show>
      </div>
      <Show when={props.onResize}>
        {(start) => (
          <div class={s.border}>
            <Resizer onStart={() => start()()} onReset={resetColumnWidths} />
          </div>
        )}
      </Show>
    </section>
  );
}
