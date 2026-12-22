import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, FlatList, Modal, Pressable, RefreshControl, ScrollView, StyleSheet, Text, View } from "react-native";
import * as DocumentPicker from "expo-document-picker";
import * as Sharing from "expo-sharing";
import { Directory, File, Paths } from "expo-file-system";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, authHeaders, browsable, can, fmtBytes, connLabel, type Connection, type Entry, type Role, type Transfer } from "../api";
import { useLive } from "../live";
import { Badge, Button, colors, H2, Muted, Progress, s as ui } from "../ui";

const icon: Record<string, string> = { onedrive_oauth: "☁️", gdrive_oauth: "🟢", dropbox_oauth: "📦", box_oauth: "🗃️", ftp_login: "🖥️", sftp_login: "🖥️", webdav_login: "🖥️" };
const parent = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");

// Folder browser for one cloud: tap a folder to open it.
function useFolder(conn: Connection | undefined, onError: (e: unknown) => void) {
  const [path, setPath] = useState("");
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const load = useCallback(async (quiet = false) => {
    if (!conn) return;
    if (!quiet) setEntries(null);
    try { setEntries((await api.browse(conn.name, path)).entries); } catch (e) { onError(e); setEntries([]); }
  }, [conn, path, onError]);
  useEffect(() => { setPath(conn?.root ?? ""); }, [conn?.name]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { load(); }, [load]);
  const refresh = async () => { setRefreshing(true); await load(true); setRefreshing(false); };
  return { path, setPath, entries, load, refresh, refreshing };
}

function CloudChips({ conns, value, onChange }: { conns: Connection[]; value: string; onChange: (n: string) => void }) {
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 8, paddingVertical: 4 }}>
      {conns.map((c) => (
        <Pressable key={c.name} onPress={() => onChange(c.name)} style={[st.chip, value === c.name && st.chipOn]}>
          <Text style={[st.chipText, value === c.name && st.chipTextOn]}>{icon[c.kind] ?? "☁️"} {c.name}</Text>
        </Pressable>
      ))}
    </ScrollView>
  );
}

function Crumbs({ path, root, onOpen }: { path: string; root: string; onOpen: (p: string) => void }) {
  const segs = path ? path.split("/") : [];
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={st.crumbs}>
      <Pressable onPress={() => onOpen(root)}><Text style={st.crumb}>{root ? root.split("/").pop() : "Home"}</Text></Pressable>
      {segs.map((n, i) => {
        const p = segs.slice(0, i + 1).join("/");
        return p.length > root.length ? (
          <View key={p} style={ui.row}><Text style={st.sep}>›</Text><Pressable onPress={() => onOpen(p)}><Text style={st.crumb}>{n}</Text></Pressable></View>
        ) : null;
      })}
    </ScrollView>
  );
}

// "Send to…": pick the destination cloud and folder.
function SendTo({ conns, from, count, onClose, onPick, onError }: {
  conns: Connection[]; from: string; count: number; onClose: () => void; onPick: (conn: string, path: string) => void; onError: (e: unknown) => void;
}) {
  const writable = conns.filter((c) => c.access !== "read");
  const [conn, setConn] = useState(writable.find((c) => c.name !== from)?.name ?? writable[0]?.name ?? "");
  const cur = writable.find((c) => c.name === conn);
  const f = useFolder(cur, onError);
  return (
    <Modal animationType="slide" presentationStyle="pageSheet" onRequestClose={onClose}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
        <View style={st.sheetHead}>
          <Text style={st.sheetTitle}>Send {count} item{count === 1 ? "" : "s"} to…</Text>
          <Pressable onPress={onClose}><Text style={st.close}>Cancel</Text></Pressable>
        </View>
        <View style={{ paddingHorizontal: 16, gap: 8 }}>
          <CloudChips conns={writable} value={conn} onChange={setConn} />
          {cur && <Crumbs path={f.path} root={cur.root ?? ""} onOpen={f.setPath} />}
        </View>
        <FlatList style={{ flex: 1 }} contentContainerStyle={{ padding: 16, gap: 1 }}
          data={(f.entries ?? []).filter((e) => e.dir)}
          keyExtractor={(e) => e.path}
          ListHeaderComponent={f.path && f.path !== (cur?.root ?? "") ? <Row title="⬆  Parent folder" onPress={() => f.setPath(parent(f.path))} /> : undefined}
          ListEmptyComponent={f.entries === null ? <ActivityIndicator style={{ margin: 24 }} /> : <Muted style={{ padding: 16 }}>No subfolders here.</Muted>}
          renderItem={({ item }) => <Row title={`📁  ${item.name}`} onPress={() => f.setPath(item.path)} />} />
        <View style={st.footer}>
          <Muted>To: {conn}{f.path ? " / " + f.path.split("/").join(" / ") : ""}</Muted>
          <Button title="Copy here" onPress={() => onPick(conn, f.path)} disabled={!conn} />
        </View>
      </SafeAreaView>
    </Modal>
  );
}

function Row({ title, onPress }: { title: string; onPress: () => void }) {
  return <Pressable onPress={onPress} style={({ pressed }) => [st.item, pressed && { backgroundColor: "#f1f5f9" }]}><Text style={st.itemName} numberOfLines={1}>{title}</Text></Pressable>;
}

const stateLabel: Record<Transfer["state"], [string, "info" | "ok" | "err" | "warn"]> = {
  listing: ["preparing", "info"], copying: ["copying", "info"], done: ["done", "ok"], partial: ["partly done", "warn"], failed: ["failed", "err"], canceled: ["stopped", "warn"],
};

function Transfers({ list, operate, onError }: { list: Transfer[]; operate: boolean; onError: (e: unknown) => void }) {
  if (!list.length) return null;
  return (
    <View style={{ gap: 10 }}>
      <H2>Transfers</H2>
      {list.slice(0, 10).map((t) => {
        const pct = t.bytes > 0 ? (t.bytes_done / t.bytes) * 100 : t.files > 0 ? ((t.files_done + t.skipped) / t.files) * 100 : t.finished ? 100 : 0;
        const [label, tone] = stateLabel[t.state];
        return (
          <View key={t.id} style={st.transfer}>
            <View style={[ui.row, { justifyContent: "space-between" }]}>
              <Text style={st.itemName} numberOfLines={1}>{t.request.items.map((i) => i.path.split("/").pop()).join(", ")}</Text>
              <Badge text={label} tone={tone === "info" ? "running" : tone === "err" ? "error" : tone} />
            </View>
            <Muted style={{ fontSize: 12 }}>{t.request.source_connection} → {t.request.destination_connection}{t.request.destination_path ? " / " + t.request.destination_path : ""}</Muted>
            <Progress pct={t.state === "done" ? 100 : pct} tone={tone} />
            <View style={[ui.row, { justifyContent: "space-between" }]}>
              <Muted style={{ fontSize: 12 }}>{t.files_done + t.skipped} / {t.files} files · {fmtBytes(t.bytes_done)}{t.bytes ? ` / ${fmtBytes(t.bytes)}` : ""}</Muted>
              {!t.finished && operate && <Button small kind="danger" title="Stop" onPress={() => api.cancelTransfer(t.id).catch(onError)} />}
            </View>
          </View>
        );
      })}
    </View>
  );
}

export default function Files({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const operate = can.operate(role);
  const [conns, setConns] = useState<Connection[] | null>(null);
  const [conn, setConn] = useState("");
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [sending, setSending] = useState(false);
  const [transfers, setTransfers] = useState<Transfer[]>([]);
  const [upload, setUpload] = useState<{ name: string; pct: number } | null>(null);
  const cur = conns?.find((c) => c.name === conn);
  const f = useFolder(cur, onError);

  const loadConns = useCallback(() => api.connections().then((r) => {
    const cs = r.connections.filter((c) => browsable(c.kind));
    setConns(cs);
    setConn((x) => (cs.some((c) => c.name === x) ? x : cs[0]?.name ?? ""));
  }, onError), [onError]);
  const poll = useCallback(() => api.transfers().then((r) => setTransfers(r.transfers), () => undefined), []);
  useEffect(() => { loadConns(); poll(); }, [loadConns, poll]);
  useLive(["connections"], loadConns);
  useLive(["transfers"], () => { poll(); f.load(true); });
  const active = transfers.some((t) => !t.finished);
  useEffect(() => {
    if (!active) return;
    const id = setInterval(poll, 1500);
    return () => clearInterval(id);
  }, [active, poll]);
  useEffect(() => setSel(new Set()), [conn, f.path]);

  const toggle = (p: string) => setSel((x) => { const n = new Set(x); if (n.has(p)) n.delete(p); else n.add(p); return n; });
  const picked = (f.entries ?? []).filter((e) => sel.has(e.path));
  const writable = cur?.access !== "read";

  const send = async (to: string, path: string) => {
    setSending(false);
    try {
      await api.startTransfer(conn, picked.map((e) => ({ path: e.path, dir: e.dir })), to, path);
      setSel(new Set());
      poll();
    } catch (e) { onError(e); }
  };

  const doUpload = async () => {
    const res = await DocumentPicker.getDocumentAsync({ multiple: true, copyToCacheDirectory: true });
    if (res.canceled || !cur) return;
    for (const a of res.assets) {
      setUpload({ name: a.name, pct: 0 });
      try {
        const r = await new File(a.uri).upload(api.uploadURL(cur.name, f.path, a.name), {
          httpMethod: "PUT", headers: { ...authHeaders(), "Content-Type": "application/octet-stream" },
          onProgress: ({ bytesSent }) => setUpload({ name: a.name, pct: a.size ? (bytesSent / a.size) * 100 : 50 }),
        });
        if (r.status >= 300) {
          let msg = `Upload failed (HTTP ${r.status})`;
          try { msg = JSON.parse(r.body).error ?? msg; } catch { /* not JSON */ }
          throw new Error(msg);
        }
      } catch (e) { onError(e); break; }
    }
    setUpload(null);
    f.load(true);
  };

  const download = async (e: Entry) => {
    if (!cur) return;
    try {
      const dir = new Directory(Paths.cache, "downloads");
      if (!dir.exists) dir.create();
      const out = new File(dir, e.dir ? `${e.name}.zip` : e.name);
      if (out.exists) out.delete();
      const file = await File.downloadFileAsync(api.downloadURL(cur.name, e.path), out, { headers: authHeaders() });
      await Sharing.shareAsync(file.uri, { dialogTitle: e.name });
    } catch (err) { onError(err); }
  };

  if (conns === null) return <ActivityIndicator style={{ marginTop: 48 }} />;
  if (!conns.length) {
    return (
      <View style={{ padding: 16 }}>
        <View style={st.empty}><Text style={{ fontSize: 40 }}>☁️</Text><H2>No clouds yet</H2><Muted style={{ textAlign: "center" }}>Connect OneDrive, Google Drive, Dropbox or Box in “Clouds” to see your files here.</Muted></View>
      </View>
    );
  }

  return (
    <View style={{ flex: 1 }}>
      <View style={{ paddingHorizontal: 16, paddingTop: 8, gap: 6 }}>
        <CloudChips conns={conns} value={conn} onChange={setConn} />
        {cur && <Muted style={{ fontSize: 12 }}>{connLabel(cur)}{!writable ? " · view only" : ""}</Muted>}
        {cur && <Crumbs path={f.path} root={cur.root ?? ""} onOpen={f.setPath} />}
      </View>
      <FlatList
        style={{ flex: 1 }}
        contentContainerStyle={{ padding: 16, gap: 1, paddingBottom: sel.size ? 120 : 24 }}
        data={f.entries ?? []}
        keyExtractor={(e) => e.path}
        refreshControl={<RefreshControl refreshing={f.refreshing} onRefresh={f.refresh} />}
        ListHeaderComponent={f.path && f.path !== (cur?.root ?? "") ? <Row title="⬆  Parent folder" onPress={() => f.setPath(parent(f.path))} /> : undefined}
        ListEmptyComponent={f.entries === null ? <ActivityIndicator style={{ margin: 24 }} /> : <Muted style={{ padding: 16, textAlign: "center" }}>This folder is empty.</Muted>}
        renderItem={({ item }) => {
          const on = sel.has(item.path);
          return (
            <Pressable onPress={() => (sel.size ? toggle(item.path) : item.dir ? f.setPath(item.path) : operate ? toggle(item.path) : undefined)}
              onLongPress={() => operate && toggle(item.path)}
              style={({ pressed }) => [st.item, on && st.itemOn, pressed && { backgroundColor: "#f1f5f9" }]}>
              {operate && <Pressable hitSlop={10} onPress={() => toggle(item.path)} style={[st.check, on && st.checkOn]}>{on && <Text style={st.checkMark}>✓</Text>}</Pressable>}
              <Text style={{ fontSize: 20 }}>{item.dir ? "📁" : "📄"}</Text>
              <Text style={[st.itemName, item.dir && { color: colors.info }]} numberOfLines={1}>{item.name}</Text>
              {!item.dir && item.size > 0 && <Text style={st.size}>{fmtBytes(item.size)}</Text>}
              <Pressable hitSlop={8} onPress={() => download(item)}><Text style={st.dl}>⬇</Text></Pressable>
            </Pressable>
          );
        }}
        ListFooterComponent={
          <View style={{ gap: 16, marginTop: 16 }}>
            {upload && <View style={st.transfer}><Muted>Uploading {upload.name}…</Muted><Progress pct={upload.pct} /></View>}
            {operate && writable && !sel.size && <Button kind="secondary" title="⬆  Upload from this phone" onPress={doUpload} disabled={!!upload} />}
            <Transfers list={transfers} operate={operate} onError={onError} />
          </View>
        }
      />
      {sel.size > 0 && (
        <View style={st.bar}>
          <Text style={st.barText}>{sel.size} selected</Text>
          <View style={ui.row}>
            <Button small kind="secondary" title="Clear" onPress={() => setSel(new Set())} />
            <Button small title="Send to…" onPress={() => setSending(true)} />
          </View>
        </View>
      )}
      {sending && <SendTo conns={conns} from={conn} count={sel.size} onClose={() => setSending(false)} onPick={send} onError={onError} />}
    </View>
  );
}

const st = StyleSheet.create({
  chip: { paddingHorizontal: 14, paddingVertical: 8, borderRadius: 20, backgroundColor: "#fff", borderWidth: 1, borderColor: colors.line },
  chipOn: { backgroundColor: colors.brand, borderColor: colors.brand },
  chipText: { fontWeight: "600", color: colors.ink },
  chipTextOn: { color: "#fff" },
  crumbs: { alignItems: "center", gap: 4, paddingVertical: 4 },
  crumb: { color: colors.brand, fontWeight: "600", fontSize: 14 },
  sep: { color: colors.muted, marginHorizontal: 2 },
  item: { flexDirection: "row", alignItems: "center", gap: 12, backgroundColor: "#fff", paddingHorizontal: 14, paddingVertical: 14, borderBottomWidth: 1, borderBottomColor: "#eef1f5" },
  itemOn: { backgroundColor: colors.infoBg },
  itemName: { flex: 1, fontSize: 15, color: colors.ink },
  size: { color: colors.muted, fontSize: 12 },
  dl: { color: colors.muted, fontSize: 18, paddingHorizontal: 4 },
  check: { width: 22, height: 22, borderRadius: 6, borderWidth: 2, borderColor: "#c4cbd4", alignItems: "center", justifyContent: "center" },
  checkOn: { backgroundColor: colors.brand, borderColor: colors.brand },
  checkMark: { color: "#fff", fontWeight: "800", fontSize: 13 },
  bar: { position: "absolute", left: 12, right: 12, bottom: 12, backgroundColor: colors.ink, borderRadius: 16, padding: 12, flexDirection: "row", alignItems: "center", justifyContent: "space-between",
    shadowColor: "#000", shadowOpacity: 0.2, shadowRadius: 12, elevation: 6 },
  barText: { color: "#fff", fontWeight: "700", fontSize: 15 },
  transfer: { backgroundColor: "#fff", borderRadius: 14, borderWidth: 1, borderColor: colors.line, padding: 12, gap: 6 },
  empty: { backgroundColor: "#fff", borderRadius: 16, padding: 24, alignItems: "center", gap: 8, borderWidth: 1, borderColor: colors.line },
  sheetHead: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", padding: 16 },
  sheetTitle: { fontSize: 18, fontWeight: "800", color: colors.ink },
  close: { color: colors.brand, fontWeight: "600", fontSize: 16 },
  footer: { padding: 16, gap: 10, borderTopWidth: 1, borderTopColor: colors.line, backgroundColor: "#fff" },
});
