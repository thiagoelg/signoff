import { createSignal, Show } from "solid-js";
import { type Actor, avatarSource } from "~/api";
import s from "./avatar.module.css";

/** The picture of a person, or the first letter of the name when there is none. */
export function Avatar(props: { actor: Actor; size?: number }) {
  const [failed, setFailed] = createSignal("");
  const size = () => props.size ?? 15;
  return (
    <Show
      when={props.actor.avatar && failed() !== props.actor.avatar}
      fallback={
        <span
          class={`${s.avatar} ${s.letter}`}
          title={props.actor.login}
          style={{ width: `${size()}px`, height: `${size()}px`, "font-size": `${size() * 0.55}px` }}
        >
          {props.actor.login.charAt(0).toUpperCase()}
        </span>
      }
    >
      <img
        class={s.avatar}
        src={avatarSource(props.actor.avatar)}
        alt=""
        title={props.actor.login}
        width={size()}
        height={size()}
        loading="lazy"
        onError={() => setFailed(props.actor.avatar)}
      />
    </Show>
  );
}
