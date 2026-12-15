import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import EventSource from "react-native-sse";
import { authHeaders, url } from "./api";

// Live updates from GET /api/v1/events: the server names what changed
// ("pairs", "connections", "transfers", "users", "org"; "*" = everything) and
// the screens showing it reload. Work done on the website or another phone
// shows up here at once.

type Fn = () => void;
const listeners = new Map<string, Set<Fn>>();
let es: EventSource | null = null;
let appState: { remove: () => void } | null = null;

function fire(topic: string) {
  for (const [t, set] of listeners) if (topic === "*" || t === topic) set.forEach((f) => f());
}

export function startLive() {
  if (es) return;
  es = new EventSource(url("/events"), { headers: authHeaders(), pollingInterval: 3000 });
  let lost = false;
  es.addEventListener("message", (e) => { if (e.data) fire(String(e.data)); });
  es.addEventListener("error", () => { lost = true; });
  es.addEventListener("open", () => { if (lost) fire("*"); lost = false; });
  // Back from the background: catch up.
  appState = AppState.addEventListener("change", (s) => { if (s === "active") fire("*"); });
}

export function stopLive() {
  es?.removeAllEventListeners();
  es?.close();
  es = null;
  appState?.remove();
  appState = null;
}

export function useLive(topics: string[], fn: Fn) {
  const ref = useRef(fn);
  ref.current = fn;
  const key = topics.join(",");
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const run = () => { clearTimeout(timer); timer = setTimeout(() => ref.current(), 150); };
    const ts = key.split(",");
    for (const t of ts) {
      if (!listeners.has(t)) listeners.set(t, new Set());
      listeners.get(t)!.add(run);
    }
    return () => { clearTimeout(timer); for (const t of ts) listeners.get(t)?.delete(run); };
  }, [key]);
}
