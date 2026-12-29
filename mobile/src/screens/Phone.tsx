import { useSwipeTick, type Swipe } from "../swipeTick";
import { thumb, useLook, ViewMenu, type Look } from "../view";
import { locale, tx } from "../i18n";
import { speedReport } from "../report";
import { plain } from "../plain";
import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, FlatList, Image, Pressable, StyleSheet, Text, View } from "react-native";
import * as SecureStore from "expo-secure-store";
import { Directory, File } from "expo-file-system";
import { api, authHeaders, browsable, can, fmtBytes, type Connection, type Role } from "../api";
import { FolderRow, Glyph, st as bs, topOf, type Loc, BackArrow, useBack } from "../browse";
import { Button, colors, H1, Muted, Progress, s as ui } from "../ui";
import { Target } from "./Files";
import { notify } from "../notify";
import { fitting } from "../limits";
import { sendMany } from "../upload";

// Phone shows the folders the person has opened to the app, one by one. It can
// only see those; nothing is deleted or sent without a tap that says so.

const key = "phone-folders";

// Remembers a folder the person opened to FlingSync.
export async function addPhoneFolder(uri: string) {
  const list: string[] = JSON.parse((await SecureStore.getItemAsync(key)) || "[]");
  if (!list.includes(uri)) await SecureStore.setItemAsync(key, JSON.stringify([...list, uri]));
}
// A picked folder's files have names like "primary%3ADCIM%2Fa.jpg".
const label = (d: Directory | File) => {
  let n = d.name;
  try { n = decodeURIComponent(n); } catch { /* a "%" in a real name */ }
  return n.split(/[/:]/).filter(Boolean).pop() ?? n;
};
// Name and kind are read once: asking Android again for every row on every
// tick is what made ticking take seconds.
type Entry = { uri: string; name: string; dir: boolean; at: Directory | File };
const entry = (at: Directory | File): Entry => ({ uri: at.uri, name: label(at), dir: at instanceof Directory, at });

// The files to send, each with its path below the folder it is sent from.
type Item = { file: File; rel: string };
function collect(e: Entry, under = ""): Item[] {
  if (!e.dir) return [{ file: e.at as File, rel: under + e.name }];
  return (e.at as Directory).list().map(entry).filter((x) => !x.name.startsWith(".")).flatMap((x) => collect(x, `${under}${e.name}/`));
}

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

export default function Phone({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const look = useLook();
  const [roots, setRoots] = useState<string[]>([]);
  const [path, setPath] = useState<Directory[]>([]);
  const [entries, setEntries] = useState<Entry[]>([]);
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [conns, setConns] = useState<Connection[]>([]);
  const [choosing, setChoosing] = useState(false);
  const [sending, setSending] = useState<{ done: number; of: number; pct: number } | null>(null);
  const [news, setNews] = useState("");
  const here = path[path.length - 1];

  useEffect(() => {
    SecureStore.getItemAsync(key).then((v) => v && setRoots(JSON.parse(v)), onError);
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
  const start = (to: Loc) => {
    setChoosing(false);
    let files: Item[];
    try { files = picked.flatMap((e) => collect(e)); }
    catch { onError(new Error(tx("A folder could not be read. Nothing was sent."))); return; }
    if (!files.length) { onError(new Error(tx("There are no files in what you chose."))); return; }
    send(to, files);
  };

  const send = async (to: Loc, chosen: Item[]) => {
    setNews("");
    const fit = await fitting(to.conn, chosen, (x) => x.file.size ?? 0, (x) => x.rel);
    if (!fit) return;
    const { items: files, split } = fit;
    setSending({ done: 0, of: files.length, pct: 0 });
    const began = Date.now();
    const { done, failed } = await sendMany(files, (x) => x.file.size ?? 0,
      (x, progress) => x.file.upload(api.uploadURL(to.conn, to.path, x.rel, split), {
        httpMethod: "PUT", headers: { ...authHeaders(), "Content-Type": "application/octet-stream" },
        onProgress: ({ bytesSent }) => progress(bytesSent),
      }),
      (pct, done) => setSending({ done, of: files.length, pct }),
      // inside folders one at a time: two uploads making one new folder could make two of it
      files.some((x) => x.rel.includes("/")) ? 1 : 3, (x) => x.rel);
    if (failed.length) {
      const why = failed.slice(0, 3).map((x) => `${x.item.rel}: ${plain(x.error.message)}`).join("\n");
      Alert.alert(tx("Sending stopped"), tx("{0} of {1} sent.\n{2}", [done, files.length, why]), [
        { text: tx("Close"), style: "cancel" }, { text: tx("Retry"), onPress: () => send(to, failed.map((x) => x.item)) },
      ]);
      notify(tx("Sending stopped"), why, true);
    }
    setSending(null);
    // what did not go stays ticked
    setSel(new Set(failed.map((x) => x.item.file.uri)));
    if (done === files.length) {
      const report = speedReport(done, files.reduce((n, x) => n + (x.file.size ?? 0), 0), Date.now() - began);
      Alert.alert(tx("Sent ✓"), tx("{0} file(s) sent to {1}. They are still on this phone.", [done, to.conn]) + "\n\n" + report);
      notify(tx("Sent"), tx("{0} file(s) sent to {1}.", [done, to.conn]) + "\n" + report);
    }
    if (done) setNews(tx("Sent {0} of {1} to {2}. The files are still on this phone.", [done, files.length, to.conn]));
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
        <View style={st.bar}>
          {conns.length > 0 && <Button style={{ flex: 1 }} lines={1} title={tx("Send {0}", [what])} onPress={() => setChoosing(true)} />}
          {!folders && <Button kind="danger" title={tx("Delete")} onPress={remove} />}
        </View>
      )}
      {choosing && conns.length > 0 && <Target conns={conns} at={topOf(conns[0])} onClose={() => setChoosing(false)} onPick={start} onError={onError} />}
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
  bar: { flexDirection: "row", gap: 10, padding: 12, backgroundColor: colors.card },
});
