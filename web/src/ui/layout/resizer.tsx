import s from "./resizer.module.css";

const NARROWEST = 180;
const WIDEST_SHARE = 0.6;

/** The gap next to a panel. Dragging it changes the width of that panel. */
export function Resizer(props: { side: "left" | "right"; width: number; onChange: (width: number) => void }) {
  const start = (e: PointerEvent) => {
    e.preventDefault();
    const from = e.clientX;
    const width = props.width;
    const sign = props.side === "left" ? 1 : -1;
    const move = (m: PointerEvent) => {
      const limit = window.innerWidth * WIDEST_SHARE;
      const wanted = width + sign * (m.clientX - from);
      props.onChange(Math.round(Math.min(limit, Math.max(NARROWEST, wanted))));
    };
    const stop = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
  };
  return <div class={s.resizer} onPointerDown={start} />;
}
