import { useSwipeTick, type Swipe } from "../swipeTick";
import { thumb, useLook, ViewMenu, type Look } from "../view";
import { locale, tx } from "../i18n";
import { speedReport } from "../report";
import { plain } from "../plain";
import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, FlatList, Image, Pressable, ScrollView, StyleSheet, Text, useWindowDimensions, View } from "react-native";
import * as SecureStore from "expo-secure-store";
import { Directory, File } from "expo-file-system";
import { api, authHeaders, browsable, can, fmtBytes, type Connection, type Role } from "../api";
import { FolderRow, Glyph, st as bs, topOf, type Loc, BackArrow, useBack } from "../browse";
import { Button, colors, H1, Muted, Progress, s as ui } from "../ui";
import { Target } from "./Files";
import { notify } from "../notify";
import { fitting } from "../limits";
import { sendMany } from "../upload";
import { addJob, collect, label, runJob, type Every, type Item, type Mode } from "../phoneJobs";
import PhoneJobs from "../PhoneJobList";
import { loadPools } from "../OneSpace";
import { planFiles, type Room } from "../pool";

// Phone shows the folders the person has opened to the app, one by one. It can
// only see those; nothing is deleted or sent without a tap that says so.

const key = "phone-folders";

// Remembers a folder the person opened to FlingSync.
export async function addPhoneFolder(uri: string) {
  const list: string[] = JSON.parse((await SecureStore.getItemAsync(key)) || "[]");
  if (!list.includes(uri)) await SecureStore.setItemAsync(key, JSON.stringify([...list, uri]));
}
// Name and kind are read once: asking Android again for every row on every
// tick is what made ticking take seconds.
type Entry = { uri: string; name: string; dir: boolean; at: Directory | File };
const entry = (at: Directory | File): Entry => ({ uri: at.uri, name: label(at), dir: at instanceof Directory, at });

const changed = (f: File) => (f.modificationTime ? new Date(f.modificationTime).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" }) : "");

const Row = memo(function Row({ item, on, onTick, onOpen, look, swipe }: { item: Entry; on: boolean; onTick: (u: string) => void; onOpen: (d: Directory) => void; look: Look; swipe: Pick<Swipe, "row" | "from"> }) {
  const size = useMemo(() => (item.dir ? 0 : (item.at as File).size ?? 0), [item]);
  return (
    <View ref={swipe.row(item.uri)} collapsable={false} style={[bs.item, on && bs.itemOn, st.file]}>
      <View style={{ padding: 10, margin: -10 }} {...swipe.from(item.uri, () => onTick(item.uri))}><Pressable accessibilityRole="checkbox" accessibilityLabel={tx("Tick {0}", [item.name])} accessibilityState={{ checked: on }} hitSlop={14} onPress={() => onTick(item.uri)} style={[st.check, on && st.checkOn]}>
        {on && <Text style={st.mark}>✓</Text>}
      </Pressable></View>
      <Pressable accessibilityRole="button" style={st.entry} onPress={() => (item.dir ? onOpen(item.at as Directory) : onTick(item.uri))}>
        {!item.dir && /\.(jpe?g|png|gif|webp|heic|bmp)$/i.test(item.name)
          ? <Image source={{ uri: item.uri }} resizeMethod="resize" style={{ width: thumb[look], height: thumb[look], borderRadius: 6 }} />
          : <Glyph dir={item.dir} />}
        <View style={{ flex: 1 }}>
          <Text style={bs.itemName} numberOfLines={look === "small" ? 1 : 2}>{item.name}</Text>
          {look === "detail" && !item.dir && <Text style={st.size}>{changed(item.at as File)}</Text>}
        </View>
        {!item.dir && look !== "small" && <Text style={st.size}>{fmtBytes(size)}</Text>}
      </Pressable>
    </View>
  );
});

// top: what stands above, where the phone is one of the sources of Files.
export default function Phone({ role, onError, top }: { role: Role; onError: (e: unknown) => void; top?: React.ReactNode }) {
  const look = useLook();
  const [roots, setRoots] = useState<string[]>([]);
  const [path, setPath] = useState<Directory[]>([]);
  const [entries, setEntries] = useState<Entry[]>([]);
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [conns, setConns] = useState<Connection[]>([]);
  const [choosing, setChoosing] = useState(false);
  const [pools, setPools] = useState<string[][]>([]); // the spaces joined on the Files screen
  const [space, setSpace] = useState<string[] | null>(null); // the one chosen as the destination
  const [targets, setTargets] = useState<Loc[]>([]);
  const [mode, setMode] = useState<Mode>("copy");
  const [every, setEvery] = useState<Every>("");
  const tall = useWindowDimensions().height;
  const [sending, setSending] = useState<{ done: number; of: number; pct: number } | null>(null);
  const [news, setNews] = useState("");
  const here = path[path.length - 1];

  useEffect(() => {
    SecureStore.getItemAsync(key).then((v) => v && setRoots(JSON.parse(v)), onError);
    loadPools().then((v) => setPools(v.filter((p) => p.length >= 2)), () => undefined);
    if (can.operate(role)) api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind) && c.access !== "read")), onError);
  }, [role, onError]);
  const keep = (list: string[]) => { setRoots(list); SecureStore.setItemAsync(key, JSON.stringify(list)).catch(onError); };

  const load = useCallback((d: Directory) => {
    try {
      setEntries(d.list().map(entry).filter((e) => !e.name.startsWith("."))
        .sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name)));
    } catch {
      setEntries([]);
      onError(new Error(tx("This folder can no longer be opened. Remove it and add it again.")));
    }
  }, [onError]);
  useEffect(() => { setSel(new Set()); setNews(""); if (here) load(here); }, [here, load]);
  useBack(() => {
    if (sel.size) setSel(new Set()); else if (path.length) setPath(path.slice(0, -1)); else return false;
    return true;
  }, [sel, path]);

  const add = async () => {
    try {
      const d = await Directory.pickDirectoryAsync();
      if (!roots.includes(d.uri)) keep([...roots, d.uri]);
      setPath([d]);
    } catch { /* the person closed the picker */ }
  };

  const picked = entries.filter((e) => sel.has(e.uri));
  const folders = picked.some((e) => e.dir);
  const busy = useRef(false);
  busy.current = !!sending;
  const toggle = useCallback((u: string) => { if (busy.current) return; setSel((x) => { const n = new Set(x); if (n.has(u)) n.delete(u); else n.add(u); return n; }); }, []);
  const openDir = useCallback((d: Directory) => setPath((p) => [...p, d]), []);
  const swipe = useSwipeTick(entries.map((e) => e.uri), (keys) => { if (!busy.current) setSel((x) => (keys.every((k) => x.has(k)) ? x : new Set([...x, ...keys]))); });
  const what = picked.length === 1 ? picked[0].name : tx(folders ? "{0} items" : "{0} files", [picked.length]);

  const remove = () => Alert.alert(tx("Delete {0} from this phone?", [what]), tx("This cannot be undone."), [
    { text: tx("Cancel"), style: "cancel" },
    { text: tx("Delete"), style: "destructive", onPress: () => {
      try { for (const e of picked) (e.at as File).delete(); setNews(tx("Deleted {0}.", [what])); }
      catch (e) { onError(e); }
      setSel(new Set());
      if (here) load(here);
    } },
  ]);

  // Folders go as folders, with everything in them; a single file goes alone.
  const sources = () => picked.map((e) => ({ uri: e.uri, name: e.name, dir: e.dir }));
  const start = async () => {
    // A sync, or anything with a time, is kept and run from what it remembers.
    if (mode === "sync" || every) {
      const job = { id: String(Date.now()), root: here!.uri, sources: sources(), to: targets, mode, every };
      try {
        await addJob(job);
        setSel(new Set());
        setSending({ done: 0, of: 0, pct: 0 });
        await runJob(job, conns, (done, of, pct) => setSending({ done, of, pct }));
        setNews(tx("Saved. You can follow it on the Syncs tab."));
      } catch (e) { onError(e); }
      setSending(null);
      if (here) load(here);
      return;
    }
    let files: Item[];
    try { files = sources().flatMap(collect); }
    catch { onError(new Error(tx("A folder could not be read. Nothing was sent."))); return; }
    if (!files.length) { onError(new Error(tx("There are no files in what you chose."))); return; }
    if (space) return void sendSpace(files);
    sendTo(targets, files);
  };
  const sendTo = (to: Loc[], files: Item[]) => send(to.map((t) => ({ to: t, files })), files, (again) => sendTo(to, again));
  // Into a joined space: the room is asked again, and each folder goes where
  // there is most of it. What fits nowhere stays on the phone.
  const sendSpace = async (files: Item[]) => {
    try {
      const rooms: Room[] = [];
      for (const c of conns.filter((x) => space!.includes(x.name))) {
        const sp = await api.space(c.name);
        if (sp.known && sp.total) rooms.push({ conn: c.name, path: c.root ?? "", free: sp.total - (sp.used ?? 0) });
      }
      const plan = planFiles(files, (x) => x.file.size ?? 0, (x) => x.rel, rooms);
      await send(plan.groups.map((g) => ({ to: g.to, files: g.items })), files, (again) => sendSpace(again));
    } catch (e) { onError(e); }
  };
  const press = () => {
    if (!targets.length && !space) return setChoosing(true);
    if (mode !== "move") return void start();
    Alert.alert(tx("Move {0} to the cloud?", [what]), tx("Each file is deleted from this phone only after it has arrived. This cannot be undone on the phone."), [
      { text: tx("Cancel"), style: "cancel" }, { text: tx("Move"), style: "destructive", onPress: () => { void start(); } },
    ]);
  };

  const send = async (parts: { to: Loc; files: Item[] }[], chosen: Item[], again: (files: Item[]) => void) => {
    setNews("");
    const began = Date.now();
    const lost = new Map<string, Item>(); // not arrived at every destination
    const why: string[] = [];
    // A file with nowhere to go has not arrived: a move must leave it.
    const placed = new Set(parts.flatMap((p) => p.files));
    for (const x of chosen) if (!placed.has(x)) { lost.set(x.rel, x); why.push(`${x.rel}: ${tx("no cloud in this space has room for it")}`); }
    for (const { to: t, files: mine } of parts) {
      // Into a space, one cloud saying no must not hide what went to the others.
      let fit: Awaited<ReturnType<typeof fitting<Item>>> = null;
      try { fit = await fitting(t.conn, mine, (x) => x.file.size ?? 0, (x) => x.rel); }
      catch (e) { why.push(`${t.conn}: ${plain((e as Error).message)}`); }
      if (!fit) {
        if (parts.length === 1 && !why.length) { setSending(null); return; } // the person said no
        for (const x of mine) lost.set(x.rel, x);
        continue;
      }
      const { items: files, split } = fit;
      for (const x of mine) if (!files.includes(x)) lost.set(x.rel, x);
      setSending({ done: 0, of: files.length, pct: 0 });
      const { failed } = await sendMany(files, (x) => x.file.size ?? 0,
        (x, progress) => x.file.upload(api.uploadURL(t.conn, t.path, x.rel, split), {
          httpMethod: "PUT", headers: { ...authHeaders(), "Content-Type": "application/octet-stream" },
          onProgress: ({ bytesSent }) => progress(bytesSent),
        }),
        (pct, done) => setSending({ done, of: files.length, pct }),
        // inside folders one at a time: two uploads making one new folder could make two of it
        files.some((x) => x.rel.includes("/")) ? 1 : 3, (x) => x.rel);
      for (const f of failed) { lost.set(f.item.rel, f.item); why.push(`${f.item.rel}: ${plain(f.error.message)}`); }
    }
    const arrived = chosen.filter((x) => !lost.has(x.rel));
    const names = parts.map((p) => p.to.conn).join(", ");
    const report = speedReport(arrived.length, arrived.reduce((n, x) => n + (x.file.size ?? 0), 0), Date.now() - began);
    if (mode === "move") {
      try { for (const x of arrived) x.file.delete(); } catch (e) { onError(e); }
    }
    setSending(null);
    // what did not go stays ticked
    setSel(new Set([...lost.values()].map((x) => x.file.uri)));
    if (why.length) {
      const text = why.slice(0, 3).join("\n");
      Alert.alert(tx("Sending stopped"), tx("{0} of {1} sent.\n{2}", [arrived.length, chosen.length, text]), [
        { text: tx("Close"), style: "cancel" }, { text: tx("Retry"), onPress: () => again([...lost.values()]) },
      ]);
      notify(tx("Sending stopped"), text, true);
    } else if (arrived.length === chosen.length) {
      const done = mode === "move" ? tx("{0} file(s) moved to {1}.", [arrived.length, names]) : tx("{0} file(s) sent to {1}. They are still on this phone.", [arrived.length, names]);
      Alert.alert(tx("Sent ✓"), done + "\n\n" + report);
      notify(tx("Sent"), done + "\n" + report);
    }
    if (arrived.length) setNews(mode === "move" ? tx("{0} file(s) moved to {1}.", [arrived.length, names]) : tx("Sent {0} of {1} to {2}. The files are still on this phone.", [arrived.length, chosen.length, names]));
    if (mode === "move" && here) load(here);
  };

  return (
    <View style={{ flex: 1 }}>
      <FlatList removeClippedSubviews={false}
        scrollEnabled={!swipe.swiping}
        style={{ flex: 1 }}
        contentContainerStyle={{ paddingBottom: 16 }}
        data={here ? entries : []}
        extraData={[sel, look]}
        keyExtractor={(e) => e.uri}
        ListHeaderComponent={
          <View style={st.head}>
            {top}
            <View style={ui.row}>
              {here && <BackArrow onPress={() => setPath(path.slice(0, -1))} />}
              <H1>{here ? label(here) : tx("This phone")}</H1>
            </View>
            {here ? <FolderRow up name={path.length > 1 ? tx("Parent folder") : tx("All folders")} onPress={() => setPath(path.slice(0, -1))} /> : (
              <>
                <Muted>{tx("Add the folders you want to tidy up. FlingSync sees only those.")}</Muted>
                <Muted>{tx("For WhatsApp files, choose Android › media › com.whatsapp.")}</Muted>
                {roots.map((u) => (
                  <View key={u} style={ui.row}>
                    <View style={{ flex: 1 }}><FolderRow name={label(new Directory(u))} onPress={() => setPath([new Directory(u)])} /></View>
                    <Pressable accessibilityRole="button" accessibilityLabel={tx("Remove this folder from the list")} hitSlop={10} onPress={() => keep(roots.filter((x) => x !== u))}><Text style={st.x}>✕</Text></Pressable>
                  </View>
                ))}
                <Button title={tx("Add a folder")} onPress={add} />
                <PhoneJobs onError={onError} />
              </>
            )}
            {here && entries.length > 0 && <ViewMenu look={look} />}
            {here && entries.length > 0 && (
              <Pressable accessibilityRole="button" hitSlop={8} onPress={() => !sending && setSel(picked.length === entries.length ? new Set() : new Set(entries.map((e) => e.uri)))}>
                <Text style={st.all}>{picked.length === entries.length ? tx("Clear all") : tx("Select all")}</Text>
              </Pressable>
            )}
            {news ? <Muted style={{ color: colors.ok }}>{news}</Muted> : null}
            {sending && <View style={{ gap: 8 }}><Muted>{tx("{0} of {1} sent. Keep the app open.", [sending.done, sending.of])}</Muted><Progress pct={sending.pct} /></View>}
          </View>
        }
        ListEmptyComponent={here ? <Muted style={{ padding: 16 }}>{tx("Empty folder")}</Muted> : undefined}
        renderItem={({ item }) => <Row swipe={swipe} look={look} item={item} on={sel.has(item.uri)} onTick={toggle} onOpen={openDir} />}
      />
      {picked.length > 0 && !sending && (
        <ScrollView style={{ maxHeight: tall * 0.42, flexGrow: 0 }} contentContainerStyle={st.bar} persistentScrollbar>
          {conns.length > 0 && (
            <>
              <View style={st.chips}>
                {(space ? (["copy", "move"] as const) : (["copy", "move", "sync"] as const)).map((v) => <Button key={v} small kind={mode === v ? "primary" : "secondary"} title={tx(v === "copy" ? "Copy" : v === "move" ? "Move" : "Synchronize")} onPress={() => setMode(v)} />)}
              </View>
              {!space && <View style={st.chips}>
                {([["", "Once"], ["hour", "Every hour"], ["night", "Every day at 00:00"]] as const).map(([v, text]) => <Button key={v} small kind={every === v ? "primary" : "secondary"} title={tx(text)} onPress={() => setEvery(v)} />)}
              </View>}
              {pools.map((p) => {
                const on = space?.join("\n") === p.join("\n");
                return <Button key={p.join("\n")} small kind={on ? "primary" : "secondary"} title={(on ? "✓ " : "→ ") + p.join(" + ")} onPress={() => { setSpace(on ? null : p); setTargets([]); setEvery(""); if (mode === "sync") setMode("copy"); }} />;
              })}
              {!!space && <Muted>{tx("Each folder goes to the cloud with the most room. A folder too big for any one cloud is divided file by file.")}</Muted>}
              {targets.map((t) => (
                <View key={t.conn} style={ui.row}>
                  <Text style={[bs.itemName, { flex: 1 }]} numberOfLines={1}>→ {[t.conn, ...t.path.split("/")].filter(Boolean).join(" › ")}</Text>
                  <Pressable accessibilityRole="button" accessibilityLabel={tx("Remove")} hitSlop={10} onPress={() => setTargets(targets.filter((x) => x !== t))}><Text style={st.x}>✕</Text></Pressable>
                </View>
              ))}
              {targets.length > 0 && targets.length < conns.length && <Pressable accessibilityRole="button" hitSlop={8} onPress={() => setChoosing(true)}><Text style={st.all}>{tx("+ Send to another cloud too")}</Text></Pressable>}
              {mode === "sync" && <Muted>{tx("Sync: copies now, then only what changes. What you delete on the phone goes to the destination's recycle bin.")}</Muted>}
            </>
          )}
          <View style={st.chips}>
            {conns.length > 0 && <Button style={{ flex: 1 }} lines={1} title={!targets.length && !space ? tx("Choose where to") : tx(mode === "copy" ? "Copy {0}" : mode === "move" ? "Move {0}" : "Sync {0}", [what])} onPress={press} />}
            {!folders && <Button kind="danger" title={tx("Delete")} onPress={remove} />}
          </View>
        </ScrollView>
      )}
      {choosing && conns.length > 0 && (() => {
        const free = conns.filter((c) => !targets.some((t) => t.conn === c.name));
        return free.length ? <Target conns={free} at={topOf(free[0]!)} onClose={() => setChoosing(false)} onPick={(to) => { setSpace(null); setTargets([...targets, to]); setChoosing(false); }} onError={onError} /> : null;
      })()}
    </View>
  );
}

const st = StyleSheet.create({
  head: { paddingHorizontal: 16, gap: 10, paddingBottom: 8 },
  all: { color: colors.ink, fontSize: 15, fontWeight: "600", textDecorationLine: "underline" },
  x: { color: colors.muted, fontSize: 18 },
  file: { paddingHorizontal: 16, gap: 10 },
  entry: { flex: 1, flexDirection: "row", alignItems: "center", gap: 10, minHeight: 44 },
  check: { width: 24, height: 24, borderRadius: 6, borderWidth: 1.5, borderColor: colors.field, alignItems: "center", justifyContent: "center" },
  checkOn: { backgroundColor: colors.sun, borderColor: colors.sun },
  mark: { color: colors.bg, fontWeight: "800" },
  size: { color: colors.muted, fontSize: 12 },
  bar: { gap: 8, padding: 12, backgroundColor: colors.card },
  chips: { flexDirection: "row", gap: 8, flexWrap: "wrap" },
});
