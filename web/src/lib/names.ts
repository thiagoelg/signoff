const GENERIC = new Set(["github", "ghe", "git", "www"]);

function shorten(host: string): string {
  const labels = host.split(".").slice(0, -1);
  return labels.find((label) => !GENERIC.has(label)) ?? labels[0] ?? host;
}

/** "github.com" is "github" and "github.acme.com" is "acme", unless another host has the same short name. */
export function shortHost(host: string, hosts: readonly string[]): string {
  const short = shorten(host);
  return hosts.some((other) => other !== host && shorten(other) === short) ? host : short;
}

const COMPACT = new Intl.NumberFormat("en", { notation: "compact" });

/** 950 stays "950", and 36000 is "36K". */
export const shortCount = (count: number): string => COMPACT.format(count);
