import { useMemo, useRef, useState } from "react";
import type { ComponentRef } from "react";
import { PanResponder, View } from "react-native";

export interface Swipe { swiping: boolean; row: (key: string) => (v: ComponentRef<typeof View> | null) => void; from: (key: string) => object }

// Drag a finger down (or up) the tick boxes: every row it passes is ticked.
export function useSwipeTick(keys: string[], tick: (keys: string[]) => void): Swipe {
  const [swiping, setSwiping] = useState(false);
  const now = useRef({ keys, tick });
  now.current = { keys, tick };
  const fixed = useMemo(() => {
    const views = new Map<string, ComponentRef<typeof View>>(), at = new Map<string, [number, number]>(), rows = new Map<string, (v: ComponentRef<typeof View> | null) => void>(), pans = new Map<string, object>();
    const end = () => setSwiping(false);
    return {
      row: (key: string) => {
        if (!rows.has(key)) rows.set(key, (v) => { if (v) views.set(key, v); else views.delete(key); });
        return rows.get(key)!;
      },
      from: (key: string) => {
        if (!pans.has(key)) {
          pans.set(key, PanResponder.create({
            onMoveShouldSetPanResponderCapture: (_, g) => Math.abs(g.dy) > 6 && Math.abs(g.dy) > Math.abs(g.dx),
            onPanResponderGrant: () => {
              setSwiping(true);
              at.clear();
              for (const [k, v] of views) v.measureInWindow((_x: number, y: number, _w: number, h: number) => at.set(k, [y, y + h]));
            },
            onPanResponderMove: (_, g) => {
              const list = now.current.keys, a = list.indexOf(key);
              let b = -1;
              for (const [k, [top, bottom]] of at) if (g.moveY >= top && g.moveY < bottom) b = list.indexOf(k);
              if (a >= 0 && b >= 0) now.current.tick(list.slice(Math.min(a, b), Math.max(a, b) + 1));
            },
            onPanResponderRelease: end,
            onPanResponderTerminate: end,
            onPanResponderTerminationRequest: () => false,
          }).panHandlers);
        }
        return pans.get(key)!;
      },
    };
  }, []);
  return useMemo(() => ({ swiping, ...fixed }), [swiping, fixed]);
}
