import s from "./icon.module.css";

const PATHS = {
  back: "M10 3L5 8l5 5",
  check: "M3 8.5l3.2 3L13 5",
  chevron: "M5 6l3 3 3-3",
  down: "M8 3v10M4 9l4 4 4-4",
  edit: "M3 13l.7-3L10.5 3.2l2.3 2.3L6 12.3zM9 4.7L11.3 7",
  closed: "M6 5l3 3-3 3",
  close: "M4 4l8 8M12 4l-8 8",
  command: "M3 4l4 4-4 4M8.5 12.5H13",
  comment: "M2.5 3.5h11v7.5h-6l-3 2.5v-2.5h-2z",
  copy: "M6 5.5h7.5V14H6zM10.5 5.5V2.5H3V11h3",
  up: "M8 13V3M4 7l4-4 4 4",
  external: "M6.5 3.5h-3v9h9v-3M9 3h4v4M13 3L7.5 8.5",
  fold: "M5 2.5l3 3 3-3M5 13.5l3-3 3 3M2 8h12",
  folder: "M2 4.5h4l1.5 1.5H14v7H2z",
  forward: "M6 3l5 5-5 5",
  file: "M4 2h5l3 3v9H4zM9 2v3h3",
  help: "M8 1.8a6.2 6.2 0 100 12.4A6.2 6.2 0 008 1.8zM6.2 6.3a1.8 1.8 0 113 1.4c-.7.5-1.2.8-1.2 1.6M8 11.3v.01",
  people:
    "M6 7.5a2.5 2.5 0 100-5 2.5 2.5 0 000 5zM1.5 13.5c0-2.5 2-4 4.5-4s4.5 1.5 4.5 4M11 3a2.3 2.3 0 010 4.4M12.5 9.8c1.3.6 2 1.9 2 3.7",
  plus: "M8 3v10M3 8h10",
  pull: "M4 5v6M4 3a1.5 1.5 0 100 .01M4 13a1.5 1.5 0 100 .01M12 13a1.5 1.5 0 100 .01M12 11V6.5c0-1.5-1-2-2-2H8M9.5 2.5l-2 2 2 2",
  refresh: "M13 8a5 5 0 11-1.5-3.6M13 2.5V5h-2.5",
  more: "M3.5 8h.01M8 8h.01M12.5 8h.01",
  search: "M7 2.5a4.5 4.5 0 100 9 4.5 4.5 0 000-9zM10.5 10.5l3 3",
  settings:
    "M2 4.5h6M12 4.5h2M2 11.5h2M8 11.5h6M10 2.7a1.8 1.8 0 100 3.6 1.8 1.8 0 000-3.6zM6 9.7a1.8 1.8 0 100 3.6 1.8 1.8 0 000-3.6z",
  trash: "M3 4.5h10M6 4.5V3h4v1.5M4.5 4.5l.6 8.5h5.8l.6-8.5",
  unfold: "M5 5l3-3 3 3M5 11l3 3 3-3M2 8h12",
} as const;

export type IconName = keyof typeof PATHS;

export function Icon(props: { name: IconName; size?: number }) {
  return (
    <svg
      class={s.icon}
      viewBox="0 0 16 16"
      width={props.size ?? 14}
      height={props.size ?? 14}
      aria-hidden="true"
    >
      <path d={PATHS[props.name]} />
    </svg>
  );
}
