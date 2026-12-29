import { useEffect, useRef } from "react";

// 19: the end of a transfer can ask the Files screen to show something, also
// when that screen has not been drawn yet.
export type Ask = { open: { conn: string; path: string } } | { records: true };
let waiting: Ask | undefined;
const listeners = new Set<() => void>();
export function show(a: Ask) { waiting = a; listeners.forEach((f) => f()); }
export function useShow(handle: (a: Ask) => void) {
  const h = useRef(handle);
  h.current = handle;
  useEffect(() => {
    const f = () => { if (waiting) { const a = waiting; waiting = undefined; h.current(a); } };
    listeners.add(f);
    f();
    return () => { listeners.delete(f); };
  }, []);
}
