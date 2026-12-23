import { formatWind, toBeaufort, type Unit } from "./format";

interface WindCardProps {
  name: string;
  wind: number;
  gusts: number;
  unit: Unit;
  history: number[];
}

interface SparklineProps {
  values: number[];
  width: number;
  height: number;
}

function Sparkline({ values, width, height }: SparklineProps) {
  const highest = Math.max(...values, 1);
  const step = width / Math.max(values.length - 1, 1);
  const points = values
    .map((value, index) => `${index * step},${height - (value / highest) * height}`)
    .join(" ");
  return (
    <svg width={width} height={height} aria-hidden="true">
      <polyline points={points} fill="none" stroke="currentColor" />
    </svg>
  );
}

export function WindCard({ name, wind, gusts, unit, history }: WindCardProps) {
  const dangerous = toBeaufort(gusts) >= 8;
  return (
    <article className={dangerous ? "station station--danger" : "station"}>
      <h2>{name}</h2>
      {dangerous && <strong role="alert">Do not fly</strong>}
      <p>{formatWind(wind, unit)}</p>
      <p>Gusts: {formatWind(gusts, unit)}</p>
      <Sparkline values={history} width={120} height={24} />
    </article>
  );
}
