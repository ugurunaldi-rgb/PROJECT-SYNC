import { plain } from "../plain";
import { useCallback, useEffect, useRef, useState } from "react";
import { ActivityIndicator, FlatList, Modal, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import * as Sharing from "expo-sharing";
import { File, Paths } from "expo-file-system";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, fmtBytes, type LogEntry, type LogPage } from "../api";
import { Badge, Button, colors, H1, Muted, s as ui } from "../ui";

// What this person moved in the last 90 days (web/src/History.tsx).

const kind: Record<LogEntry["kind"], string> = { copy: "Transfer", upload: "Uploaded", download: "Downloaded", sync: "Sync" };
const place = (conn: string, path = "") => [conn, ...path.split("/")].filter(Boolean).join(" / ");
const fromOf = (x: LogEntry) => (x.kind === "upload" ? "your device" : x.request.source_connection);
const toOf = (x: LogEntry) => (x.kind === "download" ? "your device" : place(x.request.destination_connection, x.request.destination_path));
const state: Record<LogEntry["state"], [string, string]> = { listing: ["running", "running"], copying: ["running", "running"], done: ["done", "ok"], partial: ["partially done", "warn"], failed: ["failed", "error"], canceled: ["stopped", "none"] };

export default function History({ onClose, onError }: { onClose: () => void; onError: (e: unknown) => void }) {
  const [page, setPage] = useState<LogPage | null>(null);
  const [typed, setTyped] = useState("");
  const [q, setQ] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [openId, setOpenId] = useState("");
  const latest = useRef(0); // answers to older questions are dropped
  // Errors show here: the app's own line is behind this window.
  const failed = useCallback((e: unknown) => { setError(plain((e as Error).message)); onError(e); }, [onError]);
  useEffect(() => {
    const n = ++latest.current;
    setPage(null);
    setError("");
    api.record(q).then((r) => { if (n === latest.current) setPage(r); }, failed);
  }, [q, failed]);
  const more = async () => {
    const n = latest.current;
    setBusy(true);
    try {
      const r = await api.record(q, page!.transfers[page!.transfers.length - 1].started);
      if (n === latest.current) setPage((p) => ({ transfers: [...p!.transfers, ...r.transfers], more: r.more }));
    } catch (e) { failed(e); } finally { setBusy(false); }
  };

  // 14: the listed records as a table (CSV) that can be saved or sent.
  const save = async () => {
    try {
      // A name starting with = + - @ would run as a formula in a spreadsheet.
      const cell = (v: string | number) => `"${String(v).replace(/^([=+\-@])/, "'$1").replace(/"/g, '""')}"`;
      const rows = [["When", "Kind", "What", "From", "To", "Files", "Bytes", "Result"],
        ...page!.transfers.map((x) => [new Date(x.started).toISOString(), kind[x.kind], x.request.items.map((i) => i.path).join("; "), fromOf(x), toOf(x), x.files_done, x.bytes_done, state[x.state][0]])];
      const out = new File(Paths.cache, "flingsync-history.csv");
      if (out.exists) out.delete();
      out.create();
      out.write("\ufeff" + rows.map((r) => r.map(cell).join(",")).join("\r\n"));
      await Sharing.shareAsync(out.uri, { mimeType: "text/csv", dialogTitle: "FlingSync history" });
    } catch (e) { failed(e); }
  };

  return (
    <Modal animationType="slide" onRequestClose={onClose}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
        <View style={st.head}>
          <View style={[ui.row, { justifyContent: "space-between" }]}>
            <H1>History</H1>
            <Pressable accessibilityRole="button" hitSlop={12} onPress={onClose}><Text style={st.link}>Close</Text></Pressable>
          </View>
          <Muted>What you moved in the last 90 days. Only you see this list here; the files themselves are not kept.</Muted>
          <TextInput style={ui.input} value={typed} placeholder="File or folder name" placeholderTextColor={colors.muted} returnKeyType="search"
            onChangeText={(v) => { setTyped(v); if (!v) setQ(""); }} onSubmitEditing={() => setQ(typed.trim())} />
          {!!page?.transfers.length && <Button small kind="secondary" title="Save or share this list" onPress={save} />}
          {error ? <Muted style={{ color: colors.err }}>{error}</Muted> : null}
        </View>
        <FlatList removeClippedSubviews={false}
          data={page?.transfers ?? []}
          keyExtractor={(x) => x.id}
          contentContainerStyle={{ paddingHorizontal: 16, paddingBottom: 24, gap: 14 }}
          ListEmptyComponent={!page ? (error ? undefined : <ActivityIndicator color={colors.sun} style={{ margin: 24 }} />) : <Muted>{q ? `Nothing found for ${q}.` : "Nothing has been moved yet."}</Muted>}
          renderItem={({ item: x }) => {
            const names = x.request.items.map((i) => i.path.split("/").pop() || i.path);
            const total = Math.max(x.kind === "sync" ? x.files_done : 0, names.length);
            const open = openId === x.id;
            return (
              <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setOpenId(open ? "" : x.id)} style={{ gap: 3 }}>
                <Text style={st.names}>{names.slice(0, 3).join(", ")}{total > 3 ? ` and ${total - 3} more` : ""}</Text>
                <Muted style={st.small}>{kind[x.kind]}: {fromOf(x)} → {toOf(x)}</Muted>
                <View style={ui.row}>
                  <Muted style={[st.small, { flex: 1 }]}>{new Date(x.started).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })} · {fmtBytes(x.bytes_done)}</Muted>
                  <Badge text={state[x.state][0]} tone={state[x.state][1]} />
                </View>
                {open && x.request.items.map((i) => <Muted key={i.path} style={st.small}>{i.dir ? "Folder: " : ""}{i.path}</Muted>)}
                {open && x.files_done > x.request.items.length && <Muted style={st.small}>{x.files_done} files were copied.</Muted>}
              </Pressable>
            );
          }}
          extraData={openId}
          ListFooterComponent={page?.more ? <Button kind="secondary" title="Show older ones" onPress={more} busy={busy} /> : undefined}
        />
      </SafeAreaView>
    </Modal>
  );
}

const st = StyleSheet.create({
  head: { padding: 16, gap: 10 },
  link: { color: colors.ink, fontSize: 15, fontWeight: "600", textDecorationLine: "underline" },
  names: { color: colors.ink, fontSize: 15, fontWeight: "700" },
  small: { fontSize: 13 },
});
