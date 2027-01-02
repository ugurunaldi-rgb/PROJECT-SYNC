import { locale, tx } from "../i18n";
import { plain } from "../plain";
import { useCallback, useEffect, useRef, useState } from "react";
import { ActivityIndicator, Alert, FlatList, Modal, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import * as Sharing from "expo-sharing";
import { File, Paths } from "expo-file-system";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, authHeaders, fmtBytes, type LogEntry, type LogPage } from "../api";
import { Badge, Button, colors, H1, Muted, s as ui } from "../ui";
import { bounds, Calendar, type Days } from "../Calendar";

// What this person moved in the last 90 days (web/src/History.tsx).

const kind: Record<LogEntry["kind"], string> = { copy: "Transfer", upload: "Uploaded", download: "Downloaded", sync: "Sync" };
const place = (conn: string, path = "") => [conn, ...path.split("/")].filter(Boolean).join(" / ");
const fromOf = (x: LogEntry) => (x.kind === "upload" ? tx("your device") : x.request.source_connection);
const toOf = (x: LogEntry) => (x.kind === "download" ? tx("your device") : place(x.request.destination_connection, x.request.destination_path));
const state: Record<LogEntry["state"], [string, string]> = { listing: ["running", "running"], copying: ["running", "running"], done: ["done", "ok"], held: ["not sent", "warn"], partial: ["partially done", "warn"], failed: ["failed", "error"], canceled: ["stopped", "none"] };

export default function History({ onClose, onError }: { onClose: () => void; onError: (e: unknown) => void }) {
  const [page, setPage] = useState<LogPage | null>(null);
  const [typed, setTyped] = useState("");
  const [q, setQ] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [openId, setOpenId] = useState("");
  const [days, setDays] = useState<Days>(null);
  const [from, end] = bounds(days);
  const latest = useRef(0); // answers to older questions are dropped
  // Errors show here: the app's own line is behind this window.
  const failed = useCallback((e: unknown) => { setError(plain((e as Error).message)); onError(e); }, [onError]);
  useEffect(() => {
    const n = ++latest.current;
    setPage(null);
    setError("");
    api.record(q, end, from).then((r) => { if (n === latest.current) setPage(r); }, failed);
  }, [q, from, end, failed]);
  const more = async () => {
    const n = latest.current;
    setBusy(true);
    try {
      const r = await api.record(q, page!.transfers[page!.transfers.length - 1].started, from);
      if (n === latest.current) setPage((p) => ({ transfers: [...p!.transfers, ...r.transfers], more: r.more }));
    } catch (e) { failed(e); } finally { setBusy(false); }
  };

  // Support sees names only when the person says so, for one operation.
  const share = (x: LogEntry) => {
    const go = () => api.shareSupport(x.id, !x.shared_until).then(
      (r) => setPage((p) => p && { ...p, transfers: p.transfers.map((y) => (y.id === x.id ? { ...y, shared_until: r.shared_until ?? undefined } : y)) }), failed);
    if (x.shared_until) return go();
    Alert.alert(tx("Share with support"), tx("Share operation {0} with support? For 3 days our team can see the file and folder names in it. It never sees what is in the files.", [x.id.slice(0, 8)]), [{ text: tx("Cancel"), style: "cancel" }, { text: tx("Share with support"), onPress: go }]);
  };

  // The PDF about one transfer, to save or send on.
  const report = async (x: LogEntry) => {
    try {
      const out = new File(Paths.cache, `flingsync-${x.id.slice(0, 8)}.pdf`);
      if (out.exists) out.delete();
      const file = await File.downloadFileAsync(api.reportURL(x.id, locale().slice(0, 2)), out, { headers: authHeaders() });
      await Sharing.shareAsync(file.uri, { mimeType: "application/pdf", dialogTitle: tx("Download report (PDF)") });
    } catch (e) { failed(e); }
  };

  // 14: the listed records as a table (CSV) that can be saved or sent.
  const save = async () => {
    try {
      let all = page!.transfers, older = page!.more;
      for (let i = 0; older && i < 40; i++) {
        const r = await api.record(q, all[all.length - 1].started, from);
        all = [...all, ...r.transfers];
        older = r.more;
      }
      // A name starting with = + - @ would run as a formula in a spreadsheet.
      const cell = (v: string | number) => `"${String(v).replace(/^([=+\-@])/, "'$1").replace(/"/g, '""')}"`;
      const rows = [[tx("When"), tx("Kind"), tx("What"), tx("From"), tx("To"), tx("Files"), tx("Bytes"), tx("Result")],
        ...all.map((x) => [new Date(x.started).toISOString(), kind[x.kind], x.request.items.map((i) => i.path).join("; "), fromOf(x), toOf(x), x.files_done, x.bytes_done, state[x.state][0]])];
      const out = new File(Paths.cache, "flingsync-history.csv");
      if (out.exists) out.delete();
      out.create();
      out.write("\ufeff" + rows.map((r) => r.map(cell).join(",")).join("\r\n"));
      await Sharing.shareAsync(out.uri, { mimeType: "text/csv", dialogTitle: tx("FlingSync history") });
    } catch (e) { failed(e); }
  };

  return (
    <Modal animationType="slide" onRequestClose={onClose}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
        <View style={st.head}>
          <View style={[ui.row, { justifyContent: "space-between" }]}>
            <H1>{tx("History")}</H1>
            <Pressable accessibilityRole="button" hitSlop={12} onPress={onClose}><Text style={st.link}>{tx("Close")}</Text></Pressable>
          </View>
          <Muted>{tx("What you moved in the last 90 days. Only you see this list here; the files themselves are not kept.")}</Muted>
          <TextInput style={ui.input} value={typed} placeholder={tx("File or folder name")} placeholderTextColor={colors.muted} returnKeyType="search"
            onChangeText={(v) => { setTyped(v); if (!v) setQ(""); }} onSubmitEditing={() => setQ(typed.trim())} />
          <Calendar days={days} onChange={setDays} />
          {!!page?.transfers.length && <Button small kind="secondary" title={tx("Save or share this list")} onPress={save} />}
          {error ? <Muted style={{ color: colors.err }}>{error}</Muted> : null}
        </View>
        <FlatList removeClippedSubviews={false}
          data={page?.transfers ?? []}
          keyExtractor={(x) => x.id}
          contentContainerStyle={{ paddingHorizontal: 16, paddingBottom: 24, gap: 14 }}
          ListEmptyComponent={!page ? (error ? undefined : <ActivityIndicator color={colors.sun} style={{ margin: 24 }} />) : <Muted>{q ? tx("Nothing found for {0}.", [q]) : days ? tx("Nothing on these days.") : tx("Nothing has been moved yet.")}</Muted>}
          renderItem={({ item: x }) => {
            const names = x.request.items.map((i) => i.path.split("/").pop() || i.path);
            const total = Math.max(x.kind === "sync" ? x.files_done : 0, names.length);
            const open = openId === x.id;
            return (
              <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setOpenId(open ? "" : x.id)} style={{ gap: 3 }}>
                <Text style={st.names}>{names.slice(0, 3).join(", ")}{total > 3 ? tx(" and {0} more", [total - 3]) : ""}</Text>
                <Muted style={st.small}>{tx(kind[x.kind])}: {fromOf(x)} → {toOf(x)}</Muted>
                <View style={ui.row}>
                  <Muted style={[st.small, { flex: 1 }]}>{new Date(x.started).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })} · {x.files_done === 0 && x.skipped > 0 ? tx("Already there") : fmtBytes(x.bytes_done)}</Muted>
                  <Badge text={tx(state[x.state][0])} tone={state[x.state][1]} />
                </View>
                <Muted style={st.small}>{tx("Operation {0}", [x.id.slice(0, 8)])}{x.shared_until ? " · " + tx("shared with support until {0}", [new Date(x.shared_until).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })]) : ""}</Muted>
                {open && !!x.finished && <Button small kind="secondary" title={tx("Download report (PDF)")} onPress={() => report(x)} />}
                {open && <Button small kind="secondary" title={tx(x.shared_until ? "Stop sharing" : "Share with support")} onPress={() => share(x)} />}
                {open && x.request.items.map((i) => <Muted key={i.path} style={st.small}>{i.dir ? tx("Folder: ") : ""}{i.path}</Muted>)}
                {open && x.files_done > x.request.items.length && <Muted style={st.small}>{tx("{0} files were copied.", [x.files_done])}</Muted>}
                {open && x.request.items.some((i) => i.dir) && x.names?.map((n) => <Muted key={"n:" + n} style={st.small}>• {n}</Muted>)}
                {open && !!x.names && x.files_done > x.names.length && <Muted style={st.small}>{tx("and {0} more", [x.files_done - x.names.length])}</Muted>}
              </Pressable>
            );
          }}
          extraData={openId}
          ListFooterComponent={page?.more ? <Button kind="secondary" title={tx("Show older ones")} onPress={more} busy={busy} /> : undefined}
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
