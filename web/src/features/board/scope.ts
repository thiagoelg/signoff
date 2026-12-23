import type { PRSummary } from "~/api";
import { cardKey } from "./columns";

/**
 * A scope limits the board to an organization ("host/owner") or a repository
 * ("host/owner/name"), in lower case like the keys of the cards. "" is everything.
 */
export type ScopeKind = "organization" | "repository";

const PARTS: Record<ScopeKind, number> = { organization: 2, repository: 3 };

export const inScope = (key: string, scope: string): boolean => scope === "" || key.startsWith(`${scope}/`);

/** The organization or the repository that a scope names, or "" if it names none. */
export function partOf(scope: string, kind: ScopeKind): string {
  const parts = scope.split("/");
  return parts.length < PARTS[kind] ? "" : parts.slice(0, PARTS[kind]).join("/");
}

export function qualifierOf(scope: string): string {
  const [, owner, name] = scope.split("/");
  return name ? `repo:${owner}/${name}` : owner ? `user:${owner}` : "";
}

export interface Choice {
  scope: string;
  label: string;
  host: string;
  count: number;
}

/** The organizations or repositories of some pull requests, by name. */
export function choices(pulls: readonly PRSummary[], kind: ScopeKind): Choice[] {
  const all = new Map<string, Choice>();
  for (const p of pulls) {
    const scope = partOf(cardKey(p), kind);
    const label = kind === "organization" ? p.owner : `${p.owner}/${p.repo}`;
    const known = all.get(scope) ?? { scope, label, host: p.host, count: 0 };
    all.set(scope, { ...known, count: known.count + 1 });
  }
  return [...all.values()].sort((a, b) => a.label.localeCompare(b.label) || a.host.localeCompare(b.host));
}
