import type { JSX } from "@solidjs/web";
import { Match, Show, Switch } from "solid-js";
import type { PRSummary } from "~/api";
import { hostNames, routeTo } from "~/state";
import {
  Age,
  Avatar,
  CheckIcon,
  HostTag,
  Icon,
  IconButton,
  LineCount,
  MiddleClip,
  openInBrowser,
  StatusText,
} from "~/ui";
import s from "./card.module.css";
import { dragged, endDrag, startDrag, target } from "./drag";
import { columns, isAmbiguous, MERGED_COLUMN, pullOf, searchColumnOf } from "./store";

interface Props {
  id: string;
  column: string;
  active: boolean;
  onSelect: () => void;
  onOpen: () => void;
  onMenu: (at: { x: number; y: number }) => void;
}

export function Card(props: Props) {
  const isDragged = () => {
    const d = dragged();
    return d?.type === "card" && d.key === props.id;
  };
  const onMenu = (e: MouseEvent) => {
    e.preventDefault();
    props.onMenu({ x: e.clientX, y: e.clientY });
  };
  return (
    <Show
      when={pullOf(props.id)}
      fallback={
        <button
          type="button"
          class={[s.card, { [s.active]: props.active }]}
          data-card={props.id}
          onFocus={props.onSelect}
          onContextMenu={onMenu}
        >
          <span class={s.title}>{props.id.split("/").slice(1).join("/")}</span>
          <span>Not loaded. It may have moved, or your login cannot see it.</span>
        </button>
      }
    >
      {(pull) => (
        <a
          class={[
            s.card,
            {
              [s.active]: props.active,
              [s.dragged]: isDragged(),
              [s.dropBefore]: target()?.before === props.id,
              [s.done]: pull().state !== "OPEN",
            },
          ]}
          href={routeTo(pull())}
          data-card={props.id}
          draggable={`${true}`}
          onDragStart={(e) => startDrag(e, { type: "card", key: props.id })}
          onDragEnd={endDrag}
          onFocus={props.onSelect}
          onClick={(e) => {
            if (!(e.ctrlKey || e.metaKey || e.shiftKey)) {
              props.onOpen();
            }
          }}
          onContextMenu={onMenu}
        >
          <States pull={pull()} id={props.id} column={props.column} />
          <span class={s.title}>{pull().title}</span>
          <span class={s.line}>
            <span class={s.repo} title={`${pull().host}/${pull().owner}/${pull().repo}#${pull().number}`}>
              <MiddleClip
                text={isAmbiguous(pull()) ? `${pull().owner}/${pull().repo}` : pull().repo}
                tail={8}
              />
            </span>
            <span class="nowrap">#{pull().number}</span>
            <HostTag host={pull().host} hosts={hostNames()} />
            <span class="spacer" />
            <span class={s.corner}>
              <Age at={pull().updatedAt} />
              <IconButton
                icon="external"
                size="small"
                label="Open on GitHub"
                keys="g h"
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  openInBrowser(pull().url);
                }}
              />
            </span>
          </span>
          <span class={s.line}>
            <Avatar actor={pull().author} size={15} />
            <span class="clip">{pull().author.login}</span>
            <span class="spacer" />
            <Show when={pull().comments > 0}>
              <span class={s.comments} title={`Comments: ${pull().comments}`}>
                <Icon name="comment" size={12} />
                {pull().comments}
              </span>
            </Show>
            <Show when={!pull().partial}>
              <LineCount added={pull().additions} removed={pull().deletions} />
              <CheckIcon state={pull().checkState} />
            </Show>
          </span>
        </a>
      )}
    </Show>
  );
}

/** What is special about a pull request, or nothing at all. */
function States(props: { pull: PRSummary; id: string; column: string }): JSX.Element {
  const cameFrom = () => {
    const id = searchColumnOf(props.id);
    return id === props.column ? undefined : columns().find((c) => c.id === id)?.title;
  };
  return (
    <span class={s.states}>
      <Show when={props.pull.changedSinceMyReview}>
        <StatusText status="new" hint="The code changed since your review">
          New commits
        </StatusText>
      </Show>
      <Switch>
        <Match when={props.pull.state === "MERGED" && props.column !== MERGED_COLUMN}>
          <StatusText status="ok">Merged</StatusText>
        </Match>
        <Match when={props.pull.state === "CLOSED"}>
          <StatusText status="none">Closed</StatusText>
        </Match>
        <Match when={props.pull.state === "OPEN" && props.pull.reviewDecision === "APPROVED"}>
          <StatusText status="ok">Approved</StatusText>
        </Match>
        <Match when={props.pull.state === "OPEN" && props.pull.reviewDecision === "CHANGES_REQUESTED"}>
          <StatusText status="asks">Needs changes</StatusText>
        </Match>
      </Switch>
      <Show when={props.pull.draft}>
        <span>Draft</span>
      </Show>
      <Show when={cameFrom()}>
        {(title) => (
          <span title={`The search of "${title()}" finds it, but you moved it here.`}>from {title()}</span>
        )}
      </Show>
    </span>
  );
}
