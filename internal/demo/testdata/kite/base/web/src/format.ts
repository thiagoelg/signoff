export type Unit = "knots" | "kmh" | "beaufort";

const KNOTS_TO_KMH = 1.852;

export function formatWind(knots: number, unit: Unit): string {
  if (unit === "kmh") {
    return `${(knots * KNOTS_TO_KMH).toFixed(1)} km/h`;
  }
  return `${knots.toFixed(1)} kn`;
}
