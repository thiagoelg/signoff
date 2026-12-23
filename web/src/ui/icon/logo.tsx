import s from "./icon.module.css";

/** A tick that ends in a commit. */
export function Logo(props: { size: number }) {
  return (
    <svg class={s.logo} viewBox="0 0 64 64" width={props.size} height={props.size} aria-hidden="true">
      <path class={s.tick} d="M7 34l16 16 23-29" />
      <circle class={s.commit} cx="50" cy="16" r="11.5" />
    </svg>
  );
}
