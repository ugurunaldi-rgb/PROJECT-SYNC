import { useEffect, useRef } from "react";

// Live updates: one Server-Sent Events stream per tab (GET /api/v1/events).
// The server sends a topic ("pairs", "connections", "transfers", "users",
// "org") when anything changes for this account, from the website, the
// mobile app or a worker; views listening to that topic reload. "*" (after a
// reconnect, or when the app comes back to the foreground) reloads every view.

type Fn = () => void;
const listeners = new Map<string, Set<Fn>>();
let source: EventSource | null = null;

function fire(topic: string) {
  for (const [t, set] of listeners) {
    if (topic === "*" || t === topic) set.forEach((f) => f());
  }
}

const onVisible = () => { if (document.visibilityState === "visible") fire("*"); };

export function startLive() {
  if (source || typeof EventSource === "undefined") return;
  source = new EventSource("/api/v1/events");
  let lost = false;
  source.onmessage = (e) => fire(String(e.data));
  source.onerror = () => { lost = true; };
  source.onopen = () => { if (lost) fire("*"); lost = false; };
  document.addEventListener("visibilitychange", onVisible);
}

export function stopLive() {
  source?.close();
  source = null;
  document.removeEventListener("visibilitychange", onVisible);
}

// useLive calls fn whenever one of topics changes on the server.
export function useLive(topics: string[], fn: Fn) {
  const ref = useRef(fn);
  ref.current = fn;
  const key = topics.join(",");
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const run = () => { clearTimeout(timer); timer = setTimeout(() => ref.current(), 150); }; // coalesce bursts
    const ts = key.split(",");
    for (const t of ts) {
      if (!listeners.has(t)) listeners.set(t, new Set());
      listeners.get(t)!.add(run);
    }
    return () => { clearTimeout(timer); for (const t of ts) listeners.get(t)?.delete(run); };
  }, [key]);
}
