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
