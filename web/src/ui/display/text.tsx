import { Show } from "solid-js";
import { shortCount, shortHost } from "~/lib/names";
import { fullDate, shortAge } from "~/lib/time";
import s from "./text.module.css";

export function Age(props: { at: string }) {
  return (
    <time class={s.age} title={fullDate(props.at)}>
      {shortAge(props.at)}
    </time>
  );
}

/** How many lines something adds and removes. `quiet` drops the colors. */
export function LineCount(props: { added: number; removed: number; quiet?: boolean }) {
  return (
    <span
      class={[s.lines, { [s.quiet]: props.quiet }]}
      title={`${props.added.toLocaleString("en")} lines added, ${props.removed.toLocaleString("en")} removed`}
    >
      <span class={s.added}>+{shortCount(props.added)}</span>
      <span class={s.removed}>−{shortCount(props.removed)}</span>
    </span>
  );
}

/** A name from the code, such as a branch. */
export function CodeName(props: { text: string; onClick?: () => void; hint?: string }) {
  return (
    <Show
      when={props.onClick}
      fallback={
        <code class={s.code} title={props.text}>
          <MiddleClip text={props.text} tail={14} />
        </code>
      }
    >
      {(run) => (
        <button type="button" class={s.code} data-hint={props.hint} onClick={() => run()()}>
          <MiddleClip text={props.text} tail={14} />
        </button>
      )}
    </Show>
  );
}

/** Shortens a name in the middle, because its end often tells it apart from similar ones. */
export function MiddleClip(props: { text: string; tail: number }) {
  return (
    <span class={s.middle}>
      <span class="clip">{props.text.slice(0, -props.tail)}</span>
      <span>{props.text.slice(-props.tail)}</span>
    </span>
  );
}

/** Names the GitHub instance something comes from, if there is more than one. */
export function HostTag(props: { host: string; hosts: readonly string[] }) {
  return (
    <Show when={props.hosts.length > 1}>
      <span class={s.host} title={props.host}>
        {shortHost(props.host, props.hosts)}
      </span>
    </Show>
  );
}
