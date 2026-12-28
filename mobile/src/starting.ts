import { useSyncExternalStore } from "react";

// One copy is started at a time. The lock lives outside the screen: a tab
// change draws a new Files screen while the old one's request is still under
// way, and that one must not be started a second time.
let on = false;
const listeners = new Set<() => void>();
const set = (v: boolean) => { on = v; listeners.forEach((f) => f()); };

// take says false when a start is already under way.
export function take() {
  if (on) return false;
  set(true);
  return true;
}
export const give = () => set(false);
export const useStarting = () => useSyncExternalStore((f) => { listeners.add(f); return () => { listeners.delete(f); }; }, () => on);
