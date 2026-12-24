import type { Event as ServerEvent } from "./types.gen";

type Listener = (e: ServerEvent) => void;

const listeners = new Set<Listener>();

/** Calls `fn` for every event the server pushes. Returns a function that stops it. */
export function onServerEvent(fn: Listener): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/** The server runs for as long as a window is connected, so every window needs to connect at its start. */
export function connect(onChange: (connected: boolean) => void): void {
  const source = new EventSource("/api/events");
  source.onopen = () => onChange(true);
  source.onerror = () => onChange(false);
  source.onmessage = (m) => {
    const event = JSON.parse(m.data) as ServerEvent;
    for (const l of listeners) {
      l(event);
    }
  };
  // The browser keeps a page for its back button, and the connection with it.
  addEventListener("pagehide", () => source.close());
  addEventListener("pageshow", (e) => e.persisted && location.reload());
}
