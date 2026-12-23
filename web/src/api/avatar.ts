/**
 * An Enterprise server shows its avatars only to a browser that is signed in to it,
 * so the local server loads them with the login of gh.
 */
export function avatarSource(url: string): string {
  const [, host, path] = /^https:\/\/([^/]+)(\/[^?]*)/.exec(url) ?? [];
  const enterprise =
    host &&
    !host.endsWith(".githubusercontent.com") &&
    (host.startsWith("avatars.") || path.startsWith("/avatars/"));
  return enterprise ? `/api/avatar/${host.replace(/^avatars\./, "")}?url=${encodeURIComponent(url)}` : url;
}
