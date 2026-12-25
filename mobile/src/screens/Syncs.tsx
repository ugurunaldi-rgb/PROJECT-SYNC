import OnlyPicker from "../OnlyPicker";
import { locale, tx } from "../i18n";
import { plain } from "../plain";
import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Alert, Pressable, RefreshControl, ScrollView, StyleSheet, Text, View } from "react-native";
import { api, browsable, can, type Connection, type Pair, type Role } from "../api";
import { Crumbs, FolderRow, useBack, parent, Tiles, topOf, useFolder, type Loc } from "../browse";
import { useLive } from "../live";
import { badRange, pastOnce, tomorrow2am, toCron, WhenPicker } from "../schedule";
import { Badge, Button, Card, colors, Field, H2, Muted, Notice, PrivacyNote, refreshColors, Progress } from "../ui";

const every: [string, string][] = [["e:0", "Manual only"], ["e:3600", "Every hour"], ["e:21600", "Every 6 hours"], ["e:86400", "Every day"],
  ["c:0 2 * * *", "Nightly at 2:00 AM"], ["c:0 2 * * 1", "Mondays at 2:00 AM"], ["e:604800", "Every week"]];
const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
const stripTZ = (c: string) => c.replace(/^@between \S+ \S+ /, "").replace(/^CRON_TZ=\S+\s+/, "");
// "30 14 * * 1" in words, and the first and last day when there are any.
function cronLabel(cron: string) {
  const [, first, last] = /^@between (\S+) (\S+) /.exec(cron) ?? [];
  const [m, h, dom, month, dow] = stripTZ(cron).split(" ");
  if (month !== "*" || !/^\d+$/.test(m + h)) return tx("schedule: {0}", [stripTZ(cron)]);
  const at = `${h.padStart(2, "0")}:${m.padStart(2, "0")}`;
  const when = dom === "*" && dow === "*" ? tx("Every day at {0}", [at])
    : /^\d$/.test(dow) && dom === "*" ? tx("Every {0} at {1}", [new Date(2024, 0, 7 + Number(dow)).toLocaleDateString(locale(), { weekday: "long" }), at])
    : /^\d+$/.test(dom) && dow === "*" ? tx("Every month, day {0} at {1}", [dom, at]) : tx("schedule: {0}", [stripTZ(cron)]);
  const date = (v: string) => (v && v !== "-" ? new Date(v).toLocaleDateString(locale()) : "…");
  return first === undefined ? when : `${when} (${date(first)} – ${date(last)})`;
}
const everyLabel = (p: Pair) => !p.cron && !p.every_seconds ? tx("Manual only")
  : p.cron?.startsWith("@once ") ? tx("Once, {0}", [new Date(p.cron.slice(6)).toLocaleString(locale())])
  : p.cron
  ? cronLabel(p.cron)
  : tx(every.find(([v]) => v === "e:" + p.every_seconds)?.[1] ?? tx("every {0} min", [Math.round(p.every_seconds! / 60)]));

function status(p: Pair) {
  if (p.active === "running") return <Badge text="running" tone="running" />;
  if (p.active === "queued") return <Badge text="queued" tone="queued" />;
  if (p.last_status === "ok") return <Badge text="OK" tone="ok" />;
  if (p.last_status === "error") return <Badge text="error" tone="error" />;
  return <Badge text={tx("never run")} />;
}

function Chips<T extends string>({ options, value, onChange }: { options: [T, string][]; value: T; onChange: (v: T) => void }) {
  return (
    <View style={st.chips}>
      {options.map(([v, l]) => (
        <Pressable key={v} accessibilityRole="radio" accessibilityState={{ checked: value === v }} onPress={() => onChange(v)} style={[st.chip, value === v && st.chipOn]}><Text style={[st.chipText, value === v && { color: colors.bg }]}>{l}</Text></Pressable>
      ))}
    </View>
  );
}

// One side of a sync: its cloud and folder. Blue is the side files go to, as in Files.
function FolderPicker({ to, conns, at, onChange, onError }: { to?: boolean; conns: Connection[]; at: Loc; onChange: (l: Loc) => void; onError: (e: unknown) => void }) {
  const { entries, error } = useFolder(at, onError);
  const root = conns.find((c) => c.name === at.conn)?.root ?? "";
  const dirs = (entries ?? []).filter((e) => e.dir);
  const open = (path: string) => onChange({ conn: at.conn, path });
  useBack(() => { if (at.path === root) return false; open(parent(at.path)); return true; }, [at.conn, at.path, root]);
  return (
    <View style={[st.side, { backgroundColor: to ? colors.blue : colors.soft }]}>
      <Text style={[st.label, st.pad]}>{to ? tx("To here") : tx("From here")}</Text>
      <Tiles conns={conns} value={at.conn} onChange={(c) => onChange(topOf(c))} />
      <Text style={[st.name, st.pad]}>{at.conn}</Text>
      <Crumbs path={at.path} root={root} onOpen={open} />
      <View>
        {at.path !== root && <FolderRow up name={tx("Parent folder")} onPress={() => open(parent(at.path))} />}
        {entries === null ? <ActivityIndicator color={colors.ink} style={{ margin: 12 }} /> : dirs.length === 0 ? <Text style={[st.pad, st.none]}>{error || (entries.length ? tx("No folders in here, only files ({0}). They are all included.", [entries.length]) : tx("Empty folder"))}</Text>
          : dirs.slice(0, 50).map((e) => <FolderRow key={e.path} name={e.name} color={to ? "#fff" : undefined} onPress={() => open(e.path)} />)}
      </View>
    </View>
  );
}

function NewSync({ conns, onDone, onError }: { conns: Connection[]; onDone: (created: boolean) => void; onError: (e: unknown) => void }) {
  const [src, setSrc] = useState(topOf(conns[0]));
  const [dst, setDst] = useState(topOf(conns[Math.min(1, conns.length - 1)]));
  const [when, setWhen] = useState(tomorrow2am);
  const [mode, setMode] = useState<"mirror" | "bisync">("mirror");
  const [name, setName] = useState("");
  const [only, setOnly] = useState<string[]>([]);
  const [picking, setPicking] = useState(false);
  useEffect(() => setOnly([]), [src.conn, src.path]); // the choice belongs to one folder
  const [busy, setBusy] = useState(false);
  const dstWritable = conns.find((c) => c.name === dst.conn)?.access !== "read";
  // A folder is copied as a folder: its own name is made at the destination,
  // so its files are not poured into what is already there.
  const cloud = conns.find((c) => c.name === src.conn);
  const folder = src.path === (cloud?.root ?? "") ? "" : src.path.split("/").pop() ?? "";
  // Not for two-way (the two chosen folders are the ones kept the same), nor
  // when a folder of that name was chosen at the destination.
  const into = mode === "bisync" || dst.path.split("/").pop() === folder ? dst.path : [dst.path, folder].filter(Boolean).join("/");
  // S3, Azure and Google Cloud Storage: files cannot land beside the buckets.
  const noBucket = !dst.path && ["s3_keys", "s3_role", "azblob_connstr", "gcs_service_account"].includes(conns.find((c) => c.name === dst.conn)?.kind ?? "");
  const create = async () => {
    setBusy(true);
    try {
      const end = (l: Loc) => [l.conn, l.path.split("/").pop()].filter(Boolean).join(" ");
      const base = name.trim() || tx("{0} to {1}", [end(src), end(dst)]);
      await api.createPair({
        name: base.replace(/[^\p{L}\p{N} ._-]/gu, " ").replace(/\s+/g, " ").trim().slice(0, 100),
        source_connection: src.conn, source_folder: src.path, destination_connection: dst.conn, destination_folder: into,
        source: "", destination: "", every_seconds: 0, cron: toCron(when, tz), enabled: true, max_delete: -1, delete_missing: false, mode, only: only.length ? only : undefined,
        conflict_policy: mode === "bisync" ? "keep_both" : undefined, // changed on both sides: keep both
      });
      onDone(true);
    } catch (e) { onError(e); } finally { setBusy(false); }
  };
  return (
    <Card>
      <H2>{tx("New sync")}</H2>
      <Muted>{mode === "bisync" ? tx("Both folders are kept the same on your schedule.") : tx("New and changed files in the source are copied to the destination on your schedule. Nothing is deleted at the destination.")}</Muted>
      <View style={{ marginHorizontal: -16 }}>
        <FolderPicker conns={conns} at={src} onChange={setSrc} onError={onError} />
        <Pressable accessibilityRole="button" style={{ paddingHorizontal: 16, paddingVertical: 10 }} onPress={() => setPicking(true)}><Text style={[st.label, { textDecorationLine: "underline" }]}>{only.length ? tx("Only {0} chosen items. Change", [only.length]) : tx("Everything in this folder. Choose only some")}</Text></Pressable>
        {picking && <OnlyPicker from={src} value={only} onDone={(o) => { setOnly(o); setPicking(false); }} onError={onError} />}
        <FolderPicker to conns={conns} at={dst} onChange={setDst} onError={onError} />
      </View>
      <Muted>{noBucket ? tx("Open a bucket or folder at the destination first.") : tx("Files will be in {0}", [[dst.conn, ...into.split("/")].filter(Boolean).join(" › ")])}</Muted>
      <Text style={st.label}>{tx("How often?")}</Text>
      <WhenPicker value={when} onChange={setWhen} />
      <Pressable accessibilityRole="button" hitSlop={8} onPress={() => Alert.alert(tx("Direction"), tx("One-way example: photos from your phone folder are copied to a backup. You delete one at the source; the backup still has it.\n\nTwo-way example: a work folder on two clouds. You add or delete a file in one; the same happens in the other."))}><Text style={st.label}>{tx("Direction")}  ⓘ</Text></Pressable>
      <Chips options={[["mirror", tx("One-way (backup)")], ["bisync", tx("Two-way")]]} value={mode} onChange={setMode} />
      <Muted>{mode === "mirror"
        ? tx("One-way: new and changed files go from the source to the destination. What you delete in the source stays at the destination.")
        : tx("Two-way: both folders are kept the same. A file you add on either side appears on the other.")}</Muted>
      {mode === "bisync" && <Text style={{ color: colors.warn }}>{tx("Careful: deleting a file on one side deletes it on the other too.")}</Text>}
      <Field label={tx("Give this sync a name (optional)")} value={name} onChangeText={setName} placeholder={tx("e.g. Invoices backup")} maxLength={100} />
      {!dstWritable && <Text style={{ color: colors.warn }}>{tx("You have view-only access to the destination. Choose another one.")}</Text>}
      <Button title={tx("Create sync")} onPress={create} busy={busy} disabled={pastOnce(when) || badRange(when) || !dstWritable || noBucket || (src.conn === dst.conn && src.path === into)} />
      <Button kind="secondary" title={tx("Cancel")} onPress={() => onDone(false)} />
    </Card>
  );
}

export default function Syncs({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [pairs, setPairs] = useState<Pair[] | null>(null);
  const [conns, setConns] = useState<Connection[]>([]);
  const [adding, setAdding] = useState(false);
  const [notice, setNotice] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  // Added before the folder pickers go anywhere, so their steps back come first.
  useBack(() => { if (!adding) return false; setAdding(false); return true; }, [adding]);
  const operate = can.operate(role);
  const load = useCallback(() => api.pairs().then(setPairs, onError), [onError]);
  const loadConns = useCallback(() => api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError), [onError]);
  useEffect(() => { load(); loadConns(); }, [load, loadConns]);
  useLive(["pairs"], load);
  useLive(["connections"], loadConns);
  // the percent of a running sync moves while it is looked at
  const going = pairs?.some((p) => p.active);
  useEffect(() => { if (!going) return; const id = setInterval(load, 3000); return () => clearInterval(id); }, [going, load]);
  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try { await fn(); setNotice(msg); load(); } catch (e) { onError(e); }
  };
  const approve = (p: Pair) => Alert.alert(tx("Many files would be deleted"), tx("This sync stopped because it would delete an unusual number of files. Run it only if you deleted them on purpose."), [
    { text: tx("Cancel"), style: "cancel" }, { text: tx("Delete them and continue"), style: "destructive", onPress: () => act(() => api.runPair(p.name, true), tx("Sync queued")) },
  ]);
  const del = (p: Pair) => Alert.alert(tx("Delete \"{0}\"?", [p.name]), tx("Your files won't be deleted."), [
    { text: tx("Cancel"), style: "cancel" }, { text: tx("Delete"), style: "destructive", onPress: () => act(() => api.removePair(p.name), tx("Sync deleted")) },
  ]);
  return (
    <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }} keyboardShouldPersistTaps="handled"
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={async () => { setRefreshing(true); await load(); setRefreshing(false); }} {...refreshColors} />}>
      <Notice text={notice} />
      {adding ? <NewSync conns={conns} onDone={(c) => { setAdding(false); if (c) { setNotice(tx("Sync created")); load(); } }} onError={onError} /> : (
        <Card>
          <H2>{tx("Syncs")}</H2>
          {pairs === null && <ActivityIndicator color={colors.sun} />}
          {pairs?.length === 0 && <Muted>{tx("No syncs yet. A sync keeps a folder copied to another cloud automatically.")}</Muted>}
          {pairs?.some((p) => p.enabled && p.next_run_at) && <View style={{ gap: 2 }}>
            <Text style={st.label}>{tx("Coming up")}</Text>
            {pairs.filter((p) => p.enabled && p.next_run_at).sort((a, b) => a.next_run_at!.localeCompare(b.next_run_at!)).slice(0, 5).map((p) => (
              <Muted key={"next:" + p.name} style={{ fontSize: 12 }}>{new Date(p.next_run_at!).toLocaleString(locale(), { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })} · {p.name}</Muted>
            ))}
          </View>}
          {pairs?.map((p) => (
            <View key={p.name} style={[st.pair, !p.enabled && { opacity: 0.6 }]}>
              <View style={{ flexDirection: "row", justifyContent: "space-between", gap: 8 }}>
                <Text style={st.name} numberOfLines={1}>{p.name}</Text>
                {status(p)}
              </View>
              <Muted style={{ fontSize: 12 }}>{p.source_connection ?? p.source} → {p.destination_connection ?? p.destination} · {tx(p.mode === "bisync" ? "two-way" : "one-way")} · {p.enabled ? everyLabel(p) : tx("paused")}{p.enabled && p.next_run_at ? tx(" · next: {0}", [new Date(p.next_run_at).toLocaleString(locale(), { dateStyle: "short", timeStyle: "short" })]) : ""}</Muted>
              {p.active === "running" && p.progress !== undefined && <View style={{ gap: 4 }}><Progress pct={p.progress} /><Muted style={{ fontSize: 12 }}>{p.progress}%</Muted></View>}
              {p.last_synced_at && <Muted style={{ fontSize: 12 }}>{tx("Last run {0}", [new Date(p.last_synced_at).toLocaleString(locale())])}</Muted>}
              {p.last_status === "error" && p.last_error ? <Text style={{ color: colors.err, fontSize: 12 }} numberOfLines={2}>{plain(p.last_error)}</Text> : null}
              {operate && (
                <View style={{ flexDirection: "row", gap: 8, flexWrap: "wrap" }}>
                  {can.manage(role) && /too many deletes/i.test(p.last_error ?? "") && <Button small kind="danger" title={tx("Check deletions")} onPress={() => approve(p)} />}
                  <Button small kind="secondary" title={tx("Run now")} onPress={() => act(() => api.runPair(p.name), tx("Sync queued"))} />
                  {(!!p.cron || p.every_seconds > 0) && <Button small kind="secondary" title={tx("Cancel schedule")} onPress={() => act(() => api.updatePair({ ...p, cron: "", every_seconds: 0 }), tx("Schedule cancelled"))} />}
                  <Button small kind="secondary" title={p.enabled ? tx("Pause") : tx("Resume")} onPress={() => act(() => api.updatePair({ ...p, enabled: !p.enabled }), p.enabled ? tx("Paused") : tx("Resumed"))} />
                  {can.manage(role) && <Button small kind="danger" title={tx("Delete")} onPress={() => del(p)} />}
                </View>
              )}
            </View>
          ))}
          {operate && (conns.length ? <Button title={tx("New sync")} onPress={() => setAdding(true)} /> : <Muted>{tx("Connect a cloud first to create a sync.")}</Muted>)}
        </Card>
      )}
      <PrivacyNote style={{ textAlign: "center" }} />
    </ScrollView>
  );
}

const st = StyleSheet.create({
  pair: { borderTopWidth: 1, borderTopColor: colors.line, paddingTop: 12, gap: 6 },
  name: { fontSize: 17, fontWeight: "700", color: colors.ink, flexShrink: 1 },
  label: { fontSize: 14, color: colors.ink, fontWeight: "600" },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  chip: { paddingHorizontal: 14, minHeight: 40, justifyContent: "center", borderRadius: 20, borderWidth: 1, borderColor: colors.edge },
  chipOn: { backgroundColor: "#fff", borderColor: "#fff" },
  chipText: { color: colors.ink, fontWeight: "600", fontSize: 14 },
  side: { paddingVertical: 14, gap: 8 },
  pad: { paddingHorizontal: 16 },
  none: { color: colors.ink, fontSize: 14, paddingVertical: 12 },
});
