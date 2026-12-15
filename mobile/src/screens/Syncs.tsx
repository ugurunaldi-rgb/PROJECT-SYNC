import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Alert, Pressable, RefreshControl, ScrollView, StyleSheet, Text, View } from "react-native";
import { api, browsable, can, type Connection, type Entry, type Pair, type Role } from "../api";
import { useLive } from "../live";
import { Badge, Button, Card, colors, Field, H2, Muted, Notice } from "../ui";

const every: [string, string][] = [["e:0", "Manual only"], ["e:3600", "Every hour"], ["e:21600", "Every 6 hours"], ["e:86400", "Every day"],
  ["c:0 2 * * *", "Nightly at 2:00 AM"], ["c:0 2 * * 1", "Mondays at 2:00 AM"], ["e:604800", "Every week"]];
const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
const stripTZ = (c: string) => c.replace(/^CRON_TZ=\S+\s+/, "");
const everyLabel = (p: Pair) => p.cron
  ? every.find(([v]) => v === "c:" + stripTZ(p.cron!))?.[1] ?? `schedule: ${stripTZ(p.cron)}`
  : every.find(([v]) => v === "e:" + p.every_seconds)?.[1] ?? `every ${Math.round(p.every_seconds / 60)} min`;

function status(p: Pair) {
  if (p.active === "running") return <Badge text="running" tone="running" />;
  if (p.active === "queued") return <Badge text="queued" tone="queued" />;
  if (p.last_status === "ok") return <Badge text="OK" tone="ok" />;
  if (p.last_status === "error") return <Badge text="error" tone="error" />;
  return <Badge text="never run" />;
}

function Chips<T extends string>({ options, value, onChange }: { options: [T, string][]; value: T; onChange: (v: T) => void }) {
  return (
    <View style={st.chips}>
      {options.map(([v, l]) => (
        <Pressable key={v} onPress={() => onChange(v)} style={[st.chip, value === v && st.chipOn]}><Text style={[st.chipText, value === v && { color: "#fff" }]}>{l}</Text></Pressable>
      ))}
    </View>
  );
}

function FolderPicker({ label, conns, conn, folder, onChange, onError }: {
  label: string; conns: Connection[]; conn: string; folder: string; onChange: (conn: string, folder: string) => void; onError: (e: unknown) => void;
}) {
  const [entries, setEntries] = useState<Entry[] | null>(null);
  useEffect(() => {
    if (!conn) return;
    setEntries(null);
    api.browse(conn, folder).then((r) => setEntries(r.entries.filter((e) => e.dir)), (e) => { onError(e); setEntries([]); });
  }, [conn, folder, onError]);
  const root = conns.find((c) => c.name === conn)?.root ?? "";
  return (
    <View style={{ gap: 8 }}>
      <Text style={st.label}>{label}</Text>
      <Chips options={conns.map((c) => [c.name, c.name] as [string, string])} value={conn} onChange={(c) => onChange(c, conns.find((x) => x.name === c)?.root ?? "")} />
      <Text style={st.path}>📂 {folder || "Home"}</Text>
      <View style={st.list}>
        {folder !== root && <Pressable style={st.row} onPress={() => onChange(conn, folder.includes("/") ? folder.slice(0, folder.lastIndexOf("/")) : "")}><Text>⬆  Parent folder</Text></Pressable>}
        {entries === null ? <ActivityIndicator style={{ margin: 12 }} /> : entries.length === 0 ? <Muted style={{ padding: 12 }}>No subfolders</Muted>
          : entries.slice(0, 50).map((e) => <Pressable key={e.path} style={st.row} onPress={() => onChange(conn, e.path)}><Text numberOfLines={1}>📁  {e.name}</Text></Pressable>)}
      </View>
    </View>
  );
}

function NewSync({ conns, onDone, onError }: { conns: Connection[]; onDone: (created: boolean) => void; onError: (e: unknown) => void }) {
  const first = conns[0], second = conns[Math.min(1, conns.length - 1)];
  const [src, setSrc] = useState({ conn: first.name, folder: first.root ?? "" });
  const [dst, setDst] = useState({ conn: second.name, folder: second.root ?? "" });
  const [when, setWhen] = useState("c:0 2 * * *");
  const [mode, setMode] = useState<"mirror" | "bisync">("mirror");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const dstWritable = conns.find((c) => c.name === dst.conn)?.access !== "read";
  const create = async () => {
    setBusy(true);
    try {
      const base = name.trim() || `${src.folder.split("/").pop() || src.conn} → ${dst.conn}`;
      await api.createPair({
        name: base.replace(/[^\p{L}\p{N} ._-]/gu, " ").replace(/\s+/g, " ").trim().slice(0, 100),
        source_connection: src.conn, source_folder: src.folder, destination_connection: dst.conn, destination_folder: dst.folder,
        source: "", destination: "", every_seconds: when.startsWith("e:") ? Number(when.slice(2)) : 0,
        cron: when.startsWith("c:") ? `CRON_TZ=${tz} ${when.slice(2)}` : undefined, enabled: true, max_delete: -1, delete_missing: false, mode,
      });
      onDone(true);
    } catch (e) { onError(e); } finally { setBusy(false); }
  };
  return (
    <Card>
      <H2>New sync</H2>
      <Muted>New and changed files in the source are copied to the destination on your schedule. Nothing is deleted at the destination.</Muted>
      <FolderPicker label="From" conns={conns} conn={src.conn} folder={src.folder} onChange={(c, f) => setSrc({ conn: c, folder: f })} onError={onError} />
      <FolderPicker label="To" conns={conns} conn={dst.conn} folder={dst.folder} onChange={(c, f) => setDst({ conn: c, folder: f })} onError={onError} />
      <Text style={st.label}>How often?</Text>
      <Chips options={every} value={when} onChange={setWhen} />
      <Text style={st.label}>Direction</Text>
      <Chips options={[["mirror", "One-way (backup)"], ["bisync", "Two-way"]]} value={mode} onChange={setMode} />
      <Field label="Name (optional)" value={name} onChangeText={setName} placeholder="e.g. Invoices backup" maxLength={100} />
      {!dstWritable && <Text style={{ color: colors.warn }}>You have view-only access to the destination. Choose another one.</Text>}
      <Button title="Create sync" onPress={create} busy={busy} disabled={!dstWritable || (src.conn === dst.conn && src.folder === dst.folder)} />
      <Button kind="secondary" title="Cancel" onPress={() => onDone(false)} />
    </Card>
  );
}

export default function Syncs({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [pairs, setPairs] = useState<Pair[] | null>(null);
  const [conns, setConns] = useState<Connection[]>([]);
  const [adding, setAdding] = useState(false);
  const [notice, setNotice] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const operate = can.operate(role);
  const load = useCallback(() => api.pairs().then(setPairs, onError), [onError]);
  const loadConns = useCallback(() => api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError), [onError]);
  useEffect(() => { load(); loadConns(); }, [load, loadConns]);
  useLive(["pairs"], load);
  useLive(["connections"], loadConns);
  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try { await fn(); setNotice(msg); load(); } catch (e) { onError(e); }
  };
  const del = (p: Pair) => Alert.alert(`Delete "${p.name}"?`, "Your files won't be deleted.", [
    { text: "Cancel", style: "cancel" }, { text: "Delete", style: "destructive", onPress: () => act(() => api.removePair(p.name), "Sync deleted") },
  ]);
  return (
    <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }} keyboardShouldPersistTaps="handled"
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={async () => { setRefreshing(true); await load(); setRefreshing(false); }} />}>
      <Notice text={notice} />
      {adding ? <NewSync conns={conns} onDone={(c) => { setAdding(false); if (c) { setNotice("Sync created"); load(); } }} onError={onError} /> : (
        <Card>
          <H2>Syncs</H2>
          {pairs === null && <ActivityIndicator />}
          {pairs?.length === 0 && <Muted>No syncs yet. A sync keeps a folder copied to another cloud automatically.</Muted>}
          {pairs?.map((p) => (
            <View key={p.name} style={[st.pair, !p.enabled && { opacity: 0.6 }]}>
              <View style={{ flexDirection: "row", justifyContent: "space-between", gap: 8 }}>
                <Text style={st.name} numberOfLines={1}>{p.name}</Text>
                {status(p)}
              </View>
              <Muted style={{ fontSize: 12 }}>{p.source_connection ?? p.source} → {p.destination_connection ?? p.destination} · {p.mode === "bisync" ? "two-way" : "one-way"} · {p.enabled ? everyLabel(p) : "paused"}</Muted>
              {p.last_synced_at && <Muted style={{ fontSize: 12 }}>Last run {new Date(p.last_synced_at).toLocaleString("en-US")}</Muted>}
              {p.last_status === "error" && p.last_error ? <Text style={{ color: colors.err, fontSize: 12 }} numberOfLines={2}>{p.last_error}</Text> : null}
              {operate && (
                <View style={{ flexDirection: "row", gap: 8, flexWrap: "wrap" }}>
                  <Button small kind="secondary" title="Run now" onPress={() => act(() => api.runPair(p.name), "Sync queued")} />
                  <Button small kind="secondary" title={p.enabled ? "Pause" : "Resume"} onPress={() => act(() => api.updatePair({ ...p, enabled: !p.enabled }), p.enabled ? "Paused" : "Resumed")} />
                  {can.manage(role) && <Button small kind="danger" title="Delete" onPress={() => del(p)} />}
                </View>
              )}
            </View>
          ))}
          {operate && (conns.length ? <Button title="+  New sync" onPress={() => setAdding(true)} /> : <Muted>Connect a cloud first to create a sync.</Muted>)}
        </Card>
      )}
    </ScrollView>
  );
}

const st = StyleSheet.create({
  pair: { borderTopWidth: 1, borderTopColor: colors.line, paddingTop: 12, gap: 6 },
  name: { fontSize: 16, fontWeight: "700", color: colors.ink, flexShrink: 1 },
  label: { fontSize: 13, color: colors.muted, fontWeight: "700" },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  chip: { paddingHorizontal: 12, paddingVertical: 8, borderRadius: 18, borderWidth: 1, borderColor: colors.line, backgroundColor: "#fff" },
  chipOn: { backgroundColor: colors.brand, borderColor: colors.brand },
  chipText: { color: colors.ink, fontWeight: "600", fontSize: 13 },
  path: { fontSize: 13, color: colors.muted },
  list: { borderWidth: 1, borderColor: colors.line, borderRadius: 12, overflow: "hidden" },
  row: { paddingHorizontal: 12, paddingVertical: 11, borderBottomWidth: 1, borderBottomColor: "#eef1f5", backgroundColor: "#fff" },
});
