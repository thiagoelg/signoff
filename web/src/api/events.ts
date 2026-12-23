import type { Event as ServerEvent } from "./types.gen";

type Listener = (e: ServerEvent) => void;

const listeners = new Set<Listener>();
let source: EventSource | undefined;

/** Calls `fn` for every event the server pushes. Returns a function that stops it. */
export function onServerEvent(fn: Listener): () => void {
  listeners.add(fn);
  if (!source) {
    source = new EventSource("/api/events");
    source.onmessage = (m) => {
      const event = JSON.parse(m.data) as ServerEvent;
      for (const l of listeners) {
        l(event);
      }
    };
  }
  return () => listeners.delete(fn);
}
