import { useEffect, useState } from "react";
import { Pressable, Text, View } from "react-native";
import * as SecureStore from "expo-secure-store";
import { api, fmtBytes, type Connection, type Entry } from "./api";
import { tx } from "./i18n";
import { readPools } from "./pool";
import { ShareSheet } from "./Tools";
import { Button, Card, colors, H2, Muted } from "./ui";

// The spaces joined on the Files screen: each shown as one cloud until split
// apart, its clouds' room added up and their files in one list.
// They are kept with the account, so the site shows the same ones. What this
// phone saved on its own before is handed over once.
export async function loadPools(): Promise<string[][]> {
  const { spaces } = await api.spaces();
  if (spaces) return spaces;
  const own = readPools(await SecureStore.getItemAsync("pools"), await SecureStore.getItemAsync("pool"));
  if (own.length) await api.setSpaces(own);
  return own;
}
export const savePools = (v: string[][]) => api.setSpaces(v);

// OneSpaces is one card for each joined space.
export default function OneSpaces({ conns, onError }: { conns: Connection[]; onError: (e: unknown) => void }) {
  const [pools, setPools] = useState<string[][]>([]);
  useEffect(() => { loadPools().then(setPools, onError); }, []);
  return <>{pools.map((p) => <OneSpace key={p.join("\n")} pool={p} conns={conns} onError={onError} onSplit={() => { const next = pools.filter((x) => x !== p); savePools(next).catch(onError); setPools(next); }} />)}</>;
}

export function OneSpace({ pool, conns, onError, onSplit }: { pool: string[]; conns: Connection[]; onError: (e: unknown) => void; onSplit: () => void }) {
  const [path, setPath] = useState("");
  const [rows, setRows] = useState<(Entry & { conn: string })[] | null>(null);
  const [room, setRoom] = useState<{ free: number; total: number } | null>(null);
  const members = conns.filter((c) => pool.includes(c.name));
  // A folder of the joined space may sit on several clouds: each part gets a link.
  const [parts, setParts] = useState<Record<string, (Entry & { conn: string })[]>>({});
  const partsOf = (e: Entry & { conn: string }) => ((e.dir && parts[e.name]) || [e]).filter((p) => members.find((c) => c.name === p.conn)?.access !== "read");
  const [sharing, setSharing] = useState<(Entry & { conn: string })[] | null>(null);
  const key = members.length >= 2 ? members.map((c) => c.name).join("\n") : "";

  useEffect(() => {
    if (!key) return;
    Promise.all(members.map((c) => api.space(c.name).catch(() => undefined))).then((all) => {
      const known = all.filter((s) => s?.known && s.total);
      setRoom(known.length ? { total: known.reduce((n, s) => n + s!.total!, 0), free: known.reduce((n, s) => n + s!.total! - (s!.used ?? 0), 0) } : null);
    });
  }, [key]);
  useEffect(() => {
    if (!key) return;
    let gone = false;
    setRows(null);
    // A folder that one cloud does not have is simply empty there.
    Promise.all(members.map((c) => api.browse(c.name, [c.root, path].filter(Boolean).join("/")).then(
      (r) => r.entries.map((e) => ({ ...e, conn: c.name })), (e) => { if (!path) onError(e); return []; },
    ))).then((all) => {
      if (gone) return;
      const flat = all.flat();
      const folders = new Map(flat.filter((e) => e.dir).map((e) => [e.name, e]));
      const where: Record<string, (Entry & { conn: string })[]> = {};
      for (const e of flat) if (e.dir) (where[e.name] ??= []).push(e);
      setParts(where);
      setRows([...folders.values(), ...flat.filter((e) => !e.dir)].sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name)));
    });
    return () => { gone = true; };
  }, [key, path]);

  if (!key) return null;
  return (
    <Card>
      <H2>{tx("One space")}</H2>
      <Muted>{members.map((c) => c.name).join(" + ")}{room ? " · " + tx("{0} free of {1}", [fmtBytes(room.free), fmtBytes(room.total)]) : ""}</Muted>
      {path ? <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setPath(path.split("/").slice(0, -1).join("/"))}><Text style={{ color: colors.link }}>← {path}</Text></Pressable> : null}
      {rows === null ? <Muted>{tx("Loading…")}</Muted> : rows.length === 0 ? <Muted>{tx("Empty folder")}</Muted> : rows.slice(0, 100).map((e) => (
        <Pressable key={e.conn + e.path} disabled={!e.dir} accessibilityRole={e.dir ? "button" : "text"} onPress={() => setPath(path ? path + "/" + e.name : e.name)} style={{ flexDirection: "row", gap: 8, paddingVertical: 6 }}>
          <Text numberOfLines={1} style={{ flex: 1, color: colors.ink, fontWeight: e.dir ? "700" : "400" }}>{(e.dir ? "📁 " : "") + e.name}</Text>
          {!e.dir && <Muted style={{ fontSize: 12 }}>{e.conn} · {fmtBytes(e.size)}</Muted>}
          {partsOf(e).length > 0 && <Pressable accessibilityRole="button" hitSlop={10} onPress={() => setSharing(partsOf(e))}><Text style={{ color: colors.link }}>{tx("Share")}</Text></Pressable>}
        </Pressable>
      ))}
      {sharing && <ShareSheet conn={sharing[0].conn} items={sharing.map((p) => ({ path: p.path, dir: p.dir, conn: sharing.length > 1 ? p.conn : undefined }))} onClose={() => setSharing(null)} />}
      <Button kind="secondary" title={tx("Split apart")} onPress={onSplit} />
    </Card>
  );
}
