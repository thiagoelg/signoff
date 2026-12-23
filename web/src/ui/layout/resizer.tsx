import s from "./resizer.module.css";

const NARROWEST = 180;
const WIDEST_SHARE = 0.6;

interface Props {
  /** Called when a drag starts. The result takes the distance from the start in pixels. */
  onStart: () => (distance: number) => void;
  /** Called for a double click. */
  onReset?: () => void;
}

/** The gap between two parts of the window, which the user can drag. */
export function Resizer(props: Props) {
  const start = (e: PointerEvent) => {
    if (e.button !== 0) {
      return;
    }
    e.preventDefault();
    const from = e.clientX;
    const resize = props.onStart();
    const move = (m: PointerEvent) => resize(m.clientX - from);
    const stop = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
    window.addEventListener("pointercancel", stop);
  };
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: shortcuts and settings change the same widths
    <div data-resizer class={s.resizer} onPointerDown={start} onDblClick={() => props.onReset?.()} />
  );
}

/** The gap next to a panel. Dragging it changes the width of that panel. */
export function PanelResizer(props: {
  side: "left" | "right";
  width: number;
  onChange: (width: number) => void;
}) {
  const start = () => {
    const width = props.width;
    const sign = props.side === "left" ? 1 : -1;
    return (distance: number) => {
      const limit = window.innerWidth * WIDEST_SHARE;
      props.onChange(Math.round(Math.min(limit, Math.max(NARROWEST, width + sign * distance))));
    };
  };
  return <Resizer onStart={start} />;
}
