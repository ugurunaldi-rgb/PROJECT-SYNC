// Cloud pooling: several clouds used as one space. Each file or folder goes
// whole to the cloud with the most room left; nothing is ever split.

export interface PoolItem { path: string; dir: boolean; bytes: number | null } // null = size unknown
export interface Room { conn: string; path: string; free: number }

export function planPool(items: PoolItem[], rooms: Room[]) {
  const left: PoolItem[] = [];
  const free = rooms.map((r) => r.free);
  const groups = rooms.map((r) => ({ to: { conn: r.conn, path: r.path }, items: [] as PoolItem[] }));
  // Biggest first, so a large file is not locked out by small ones placed before it.
  for (const item of [...items].sort((a, b) => (b.bytes ?? 0) - (a.bytes ?? 0))) {
    const best = free.reduce((top, f, i) => (f > free[top] ? i : top), 0);
    if (item.bytes === null || !rooms.length || item.bytes > free[best]) { left.push(item); continue; }
    free[best] -= item.bytes;
    groups[best].items.push(item);
  }
  return { groups: groups.filter((g) => g.items.length), left };
}

// planFiles places files picked on a phone: each picked folder or file goes
// whole to the roomiest cloud; a folder too big for any one cloud is divided
// file by file. What fits nowhere is in left.
export function planFiles<T>(files: T[], size: (f: T) => number, rel: (f: T) => string, rooms: Room[]) {
  const tops = new Map<string, T[]>();
  for (const f of files) {
    const top = rel(f).split("/")[0]!;
    tops.set(top, [...(tops.get(top) ?? []), f]);
  }
  const sum = (list: T[]) => list.reduce((n, f) => n + size(f), 0);
  const whole = planPool([...tops].map(([path, list]) => ({ path, dir: true, bytes: sum(list) })), rooms);
  const groups = rooms.map((r) => ({ to: { conn: r.conn, path: r.path }, items: whole.groups.filter((g) => g.to.conn === r.conn).flatMap((g) => g.items.flatMap((i) => tops.get(i.path)!)) }));
  const free = rooms.map((r, n) => r.free - sum(groups[n]!.items));
  const left: T[] = [];
  for (const f of whole.left.flatMap((i) => tops.get(i.path)!).sort((a, b) => size(b) - size(a))) {
    const best = free.reduce((top, x, n) => (x > free[top]! ? n : top), 0);
    if (!rooms.length || size(f) > free[best]!) { left.push(f); continue; }
    free[best]! -= size(f);
    groups[best]!.items.push(f);
  }
  return { groups: groups.filter((g) => g.items.length), left };
}

// readPools reads the joined spaces: each a list of clouds, a cloud in one
// only. old is what was saved when there could be just one.
export function readPools(saved: string | null, old: string | null): string[][] {
  try {
    const v = JSON.parse(saved ?? "null");
    if (Array.isArray(v)) return v.filter(Array.isArray);
    const one = JSON.parse(old ?? "null");
    return Array.isArray(one) ? [one] : [];
  } catch {
    return [];
  }
}

// toggleIn ticks or unticks a cloud in space i.
export function toggleIn(pools: string[][], i: number, name: string): string[][] {
  return pools.map((p, n) => (n !== i ? p : p.includes(name) ? p.filter((x) => x !== name) : [...p, name]));
}
