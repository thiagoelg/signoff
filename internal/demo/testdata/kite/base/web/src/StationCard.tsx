import { formatWind, type Unit } from "./format";

interface StationCardProps {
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

export function StationCard({ name, wind, gusts, unit, history }: StationCardProps) {
  return (
    <article className="station">
      <h2>{name}</h2>
      <p>{formatWind(wind, unit)}</p>
      <p>Gusts: {formatWind(gusts, unit)}</p>
      <Sparkline values={history} width={120} height={24} />
    </article>
  );
}
