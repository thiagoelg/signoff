export type Unit = "knots" | "kmh" | "beaufort";

const KNOTS_TO_KMH = 1.852;
const BEAUFORT_LIMITS = [1, 4, 7, 11, 17, 22, 28, 34, 41, 48, 56, 64];

export function toBeaufort(knots: number): number {
  const force = BEAUFORT_LIMITS.findIndex((limit) => knots < limit);
  return force === -1 ? BEAUFORT_LIMITS.length : force;
}

export function formatWind(knots: number, unit: Unit): string {
  if (unit === "kmh") {
    return `${(knots * KNOTS_TO_KMH).toFixed(1)} km/h`;
  }
  if (unit === "beaufort") {
    return `${toBeaufort(knots)} Bft`;
  }
  return `${knots.toFixed(1)} kn`;
}
