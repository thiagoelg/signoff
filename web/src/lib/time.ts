const UNITS: [number, string][] = [
  [60, "s"],
  [60, "m"],
  [24, "h"],
  [7, "d"],
  [4.345, "w"],
  [12, "mo"],
  [Number.POSITIVE_INFINITY, "y"],
];

/** "5m", "3h", "2d": short enough for dense lists. */
export function shortAge(iso: string, now = Date.now()): string {
  let value = Math.max(0, (now - new Date(iso).getTime()) / 1000);
  for (const [size, unit] of UNITS) {
    if (value < size) {
      return unit === "s" ? "now" : `${Math.floor(value)}${unit}`;
    }
    value /= size;
  }
  return "";
}

export function fullDate(iso: string): string {
  return new Date(iso).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}
