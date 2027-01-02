import { useSwipeTick, type Swipe } from "../swipeTick";
import { SameNames } from "../SameNames";
import { thumb, useLook, ViewMenu, type Look } from "../view";
import { locale, tx } from "../i18n";
import { speedReport, transferSpeed } from "../report";
import { plain } from "../plain";
import { memo, useCallback, useEffect, useMemo, useRef, useState, type ComponentRef } from "react";
import { ActivityIndicator, Alert, Animated, FlatList, Image, Modal, PanResponder, Pressable, RefreshControl, ScrollView, StyleSheet, Text, useWindowDimensions, View } from "react-native";
import * as SecureStore from "expo-secure-store";
import * as Sharing from "expo-sharing";
import { Directory, File, Paths } from "expo-file-system";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, authHeaders, browsable, can, fmtBytes, type Connection, type Entry, type Pair, type Role, type Transfer, type TransferOptions } from "../api";
import { Crumbs, FolderRow, useBack, Glyph, parent, st as bs, Tile, Tiles, topOf, useFolder, type Loc } from "../browse";
import { useLive } from "../live";
import Search from "./Search";
import { notify } from "../notify";
import { pickFiles, sendMany, type Picked } from "../upload";
import History from "./History";
import { useShow } from "../nav";
import NewFolder from "../NewFolder";
import Tools, { ShareSheet } from "../Tools";
import Phone from "./Phone";
import { inOrder, PickPhotos, SiteLink, useCloudOrder, useSizes, useSpaces } from "../extras";
import { planPool, toggleIn } from "../pool";
import { loadPools, OneSpace, savePools } from "../OneSpace";
import { serviceOf } from "../services";
import { give, take, useStarting, watch } from "../starting";
import { fitting, showHeld } from "../limits";
import { Badge, Button, colors, H1, H2, Muted, PrivacyNote, Progress, refreshColors, s as ui } from "../ui";
import { quickSchedule, type Quick } from "../quickSchedule";

// The Files screen has two sides, as on the website: the cloud files come from
// on top, the cloud they go to in blue below, and the "Copy" button where the
// two meet. Files are copied: the originals stay where they are.

// On S3, Azure and Google Cloud Storage the top level lists buckets; files cannot land there.
const bucketKinds = ["s3_keys", "s3_role", "azblob_connstr", "gcs_service_account"];
const canLand = (l: Loc, c?: Connection) => !!c && c.access !== "read" && !(l.path === "" && bucketKinds.includes(c.kind));
// An item cannot go into itself or to where it already is.
const isMove = (items: Entry[], from: Loc, to: Loc) =>
  from.conn !== to.conn || !items.some((e) => to.path === parent(e.path) || to.path === e.path || (e.dir && to.path.startsWith(e.path + "/")));

// target suggests where files go: prefer, else another cloud, else the same one.
function target(conns: Connection[], from: string, prefer = ""): Loc | null {
  const free = conns.filter((c) => c.access !== "read");
  const c = free.find((x) => x.name === prefer) ?? free.find((x) => x.name !== from) ?? free[0];
  return c ? topOf(c) : null;
}

// The blue side, opened: choose the cloud and the folder files go to.
export function Target({ conns, at, onClose, onPick, onError }: { conns: Connection[]; at: Loc; onClose: () => void; onPick: (l: Loc) => void; onError: (e: unknown) => void }) {
  const [loc, setLoc] = useState(at);
  const cur = conns.find((c) => c.name === loc.conn);
  const root = cur?.root ?? "";
  const f = useFolder(loc, onError);
  const open = (path: string) => setLoc({ conn: loc.conn, path });
  return (
    <Modal animationType="slide" presentationStyle="pageSheet" backdropColor={colors.blue} onRequestClose={() => (loc.path !== root ? open(parent(loc.path)) : onClose())}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.blue }}>
        <View style={st.sheetHead}>
          <Text style={st.sideLabel}>{tx("To here")}</Text>
          <Pressable accessibilityRole="button" hitSlop={12} onPress={onClose}><Text style={st.link}>{tx("Cancel")}</Text></Pressable>
        </View>
        <Tiles room conns={conns} value={loc.conn} onChange={(c) => setLoc(topOf(c))} />
        <View style={st.head}><H1>{loc.conn}</H1></View>
        <Crumbs path={loc.path} root={root} onOpen={open} />
        {cur?.trash && <View style={{ paddingHorizontal: 16, paddingTop: 8 }}><NewFolder conn={loc.conn} path={loc.path} onDone={() => f.load(true)} /></View>}
        <FlatList removeClippedSubviews={false} style={{ flex: 1 }} contentContainerStyle={{ paddingVertical: 10 }}
          data={[...(f.entries ?? []).filter((e) => e.dir), ...(f.entries ?? []).filter((e) => !e.dir)]}
          keyExtractor={(e) => e.path}
          ListHeaderComponent={loc.path !== root ? <FolderRow up name={tx("Parent folder")} onPress={() => open(parent(loc.path))} /> : undefined}
          ListEmptyComponent={f.entries === null ? <ActivityIndicator color={colors.ink} style={{ margin: 24 }} /> : <Muted style={st.msgBlue}>{f.error || tx("No folders in here.")}</Muted>}
          renderItem={({ item }) => item.dir ? <FolderRow name={item.name} color="#fff" onPress={() => open(item.path)} />
            : <View style={[bs.item, { opacity: 0.55 }]}><Glyph dir={false} /><Text style={bs.itemName} numberOfLines={1}>{item.name}</Text></View>} />
        <View style={{ padding: 16, gap: 10 }}>
          {!canLand(loc, cur) && <Text style={st.small}>{tx("Open a bucket or folder first")}</Text>}
          <Button title={tx("Choose this folder")} onPress={() => onPick(loc)} disabled={!canLand(loc, cur)} />
        </View>
      </SafeAreaView>
    </Modal>
  );
}

// ---- transfers ----

const names = (t: Transfer) => t.request.items.map((i) => i.path.split("/").pop()).join(", ");
const percent = (t: Transfer) => (t.state === "done" ? 100 : t.bytes > 0 ? Math.min(100, (t.bytes_done / t.bytes) * 100) : t.files > 0 ? ((t.files_done + t.skipped) / t.files) * 100 : 0);
// nothing was sent because every file was at the destination: "0 B" would read as a failure
const sent = (t: Transfer) => (t.files_done === 0 && t.skipped > 0 ? tx("Already there") : fmtBytes(t.bytes_done));
const amount = (t: Transfer) => tx("{0} of {1} files · {2}{3}", [t.files_done + t.skipped, t.files, fmtBytes(t.bytes_done), !t.finished && t.bytes > 0 ? ` / ${fmtBytes(t.bytes)}` : ""]) + (t.skipped > 0 ? " · " + tx("{0} already existed", [t.skipped]) : "") + (transferSpeed(t) && "\n" + transferSpeed(t));
const lineColor: Record<Transfer["state"], string> = { listing: colors.green, copying: colors.green, done: colors.green, held: colors.warn, partial: colors.warn, failed: colors.err, canceled: colors.muted };
const ended: Partial<Record<Transfer["state"], [string, string]>> = { held: ["not sent", "warn"], partial: ["partially done", "warn"], failed: ["failed", "error"], canceled: ["stopped", "none"] };

// Source logo, a thin line that fills up, target logo.
function Line({ t, conns, size }: { t: Transfer; conns: Connection[]; size: number }) {
  const tile = (name: string) => <Tile conn={conns.find((c) => c.name === name)} size={size} />;
  const pct = percent(t);
  return (
    <View style={ui.row}>
      {tile(t.request.source_connection)}
      <View style={{ flex: 1 }} accessible accessibilityRole="progressbar" accessibilityLabel={tx("{0} to {1}", [t.request.source_connection, t.request.destination_connection])} accessibilityValue={{ min: 0, max: 100, now: Math.round(pct) }}><Progress pct={pct} color={lineColor[t.state]} /></View>
      {tile(t.request.destination_connection)}
    </View>
  );
}

// Transfers of the same files from the same cloud belong together.
function groups(list: Transfer[]) {
  const by = new Map<string, Transfer[]>();
  for (const t of list) {
    const k = JSON.stringify([t.request.source_connection, t.request.items.map((i) => i.path)]);
    by.set(k, [...(by.get(k) ?? []), t]);
  }
  return [...by.values()];
}

function Running({ list, conns, operate, onError }: { list: Transfer[]; conns: Connection[]; operate: boolean; onError: (e: unknown) => void }) {
  if (!list.length) return null;
  return (
    <View style={st.runs}>
      {groups(list).map((g) => (
        <View key={g[0].id} style={{ gap: 8 }}>
          <Text style={st.runTitle} numberOfLines={2}>{g.every((t) => t.state === "listing") ? tx("Preparing") : tx("Copying")} {names(g[0])}</Text>
          {g.map((t) => (
            <View key={t.id} style={{ gap: 8 }}>
              <Line t={t} conns={conns} size={44} />
              {g.length > 1 && <Muted style={{ fontSize: 13 }}>{tx("To {0}", [t.request.destination_connection])}</Muted>}
              <View style={ui.row}>
                <Text style={st.pct}>{Math.floor(percent(t))}%</Text>
                <Muted style={{ flex: 1, fontSize: 13 }}>{amount(t)}</Muted>
                {operate && <Button small kind="secondary" title={tx("Stop")} onPress={() => api.cancelTransfer(t.id).catch(onError)} />}
              </View>
            </View>
          ))}
        </View>
      ))}
      <Muted style={ui.note}>{tx("You can close the app, it goes on.")}</Muted>
      <PrivacyNote />
    </View>
  );
}

function Finished({ list, synced, conns, onContinue, onError }: { list: Transfer[]; synced: Set<string>; conns: Connection[]; onContinue?: (t: Transfer, fresh?: boolean) => void; onError: (e: unknown) => void }) {
  const [all, setAll] = useState(false);
  const [most, setMost] = useState(20);
  const [open, setOpen] = useState("");
  if (!list.length) return null;
  return (
    <View style={{ gap: 16 }}>
      <H2>{tx("Finished")}</H2>
      {list.slice(0, all ? most : 3).map((t) => (
        <View key={t.id} style={{ gap: 4 }}>
          <Pressable accessibilityRole="button" accessibilityState={{ expanded: open === t.id }} hitSlop={6} style={ui.row} onPress={() => setOpen(open === t.id ? "" : t.id)}>
            <Text style={st.finName} numberOfLines={1}>{names(t)}</Text>
            {ended[t.state] ? <Badge text={tx(ended[t.state]![0])} tone={ended[t.state]![1]} /> : <Muted style={{ fontSize: 13 }}>{sent(t)}</Muted>}
          </Pressable>
          {open === t.id && (<>
          <Badge text={synced.has(t.id) ? "sync" : "manual"} />
          <Muted style={{ fontSize: 13 }}>{amount(t)}</Muted>
          <Line t={t} conns={conns} size={28} />
          {t.state === "held" && onContinue && <Button small kind="secondary" title={tx("See why and choose")} onPress={() => showHeld(t, onError)} />}
          {ended[t.state] && t.state !== "held" && (
            <>
              <Muted style={{ fontSize: 13, color: colors.err }}>{t.errors?.slice(0, 3).map((x) => plain(x.replace(/^: /, ""))).join("\n") || (t.state === "canceled" ? tx("Stopped by you.") : tx("It stopped before all files were copied."))}</Muted>
              <Muted style={{ fontSize: 13 }}>{tx("Your files are safe: nothing leaves the source before its copy has arrived.")}</Muted>
              {onContinue && !synced.has(t.id) && <Button small kind="secondary" title={tx("Continue where it stopped")} onPress={() => onContinue(t)} />}
              {onContinue && !synced.has(t.id) && <Button small kind="secondary" title={tx("Start over")} onPress={() => Alert.alert(tx("Start over"), tx("Every file is sent again. Files of the same name at the destination are replaced, also ones that were there before."), [{ text: tx("Cancel"), style: "cancel" }, { text: tx("Start over"), style: "destructive", onPress: () => onContinue(t, true) }])} />}
            </>
          )}
          </>)}
        </View>
      ))}
      {!all && list.length > 3 && <Button small kind="secondary" title={tx("Show all")} onPress={() => setAll(true)} />}
      {all && list.length > most && <Button small kind="secondary" title={tx("Show more")} onPress={() => setMost(most + 20)} />}
    </View>
  );
}

// ---- order (39) ----

type Order = "name" | "new" | "big" | "type" | "sent";
const orders: [Order, string][] = [["name", "Name"], ["new", "Newest"], ["big", "Largest"], ["type", "Type"], ["sent", "Last sent"]];
const ext = (e: Entry) => (e.dir ? "" : e.name.slice(e.name.lastIndexOf(".") + 1).toLowerCase());
// Folders stay on top.
function sorted(list: Entry[], by: Order, sent: (e: Entry) => string) {
  const name = (a: Entry, b: Entry) => a.name.localeCompare(b.name);
  const rest = { name, new: (a: Entry, b: Entry) => (b.modified ?? "").localeCompare(a.modified ?? "") || name(a, b),
    big: (a: Entry, b: Entry) => b.size - a.size || name(a, b), type: (a: Entry, b: Entry) => ext(a).localeCompare(ext(b)) || name(a, b),
    sent: (a: Entry, b: Entry) => sent(b).localeCompare(sent(a)) || name(a, b) }[by];
  return [...list].sort((a, b) => Number(b.dir) - Number(a.dir) || rest(a, b));
}

// ---- one file or folder ----

interface RowActions { press: (e: Entry) => void; toggle: (p: string) => void; hold: (e: Entry, x: number, y: number) => void; letGo: () => void; download: (e: Entry) => void; erase: () => void; share: () => void }

const Row = memo(function Row({ item, on, operate, on_, look, conn, swipe, size, shares, deletes }: { deletes: number; shares: number; size: string; item: Entry; on: boolean; operate: boolean; on_: RowActions; look: Look; conn: string; swipe: Pick<Swipe, "row" | "from"> }) {
  const [broken, setBroken] = useState(false);
  return (
    <View ref={swipe.row(item.path)} collapsable={false} style={st.fill}>
      <View style={[bs.item, on && bs.itemOn, on && { flexWrap: "wrap" }]}>
        {operate && (
          <View style={{ padding: 10, margin: -10 }} {...swipe.from(item.path, () => on_.toggle(item.path))}><Pressable accessibilityRole="checkbox" accessibilityLabel={tx("Tick {0}", [item.name])} accessibilityState={{ checked: on }} hitSlop={14} onPress={() => on_.toggle(item.path)} style={[st.check, on && st.checkOn]}>
            {on && <Text style={st.checkMark}>✓</Text>}
          </Pressable></View>
        )}
        <Pressable accessibilityRole="button" onPress={() => on_.press(item)} onLongPress={(e) => on_.hold(item, e.nativeEvent.pageX, e.nativeEvent.pageY)} onPressOut={on_.letGo}
          style={({ pressed }) => [st.entry, pressed && ui.pressed]}>
          {!broken && !item.dir && look !== "small" && /\.(jpe?g|png|gif)$/i.test(item.name) && item.size <= 12 * 1024 * 1024
            ? <Image onError={() => setBroken(true)} source={{ uri: api.thumbURL(conn, item.path), headers: authHeaders() }} style={{ width: thumb[look], height: thumb[look], borderRadius: 6 }} />
            : <Glyph dir={item.dir} />}
          <View style={{ flex: 1, paddingVertical: look === "large" ? 18 : 0 }}>
            <Text style={[bs.itemName, look === "large" && { fontSize: 18 }]} numberOfLines={look === "small" ? 1 : 2}>{item.name}</Text>
            {look === "detail" && !!item.modified && <Text style={st.size}>{new Date(item.modified).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })}</Text>}
          </View>
          {size !== "" && <Text style={st.size}>{size}</Text>}
        </Pressable>
        <Pressable accessibilityRole="button" accessibilityLabel={tx("Download {0}", [item.name])} hitSlop={10} onPress={() => on_.download(item)}><Text style={st.down}>↓</Text></Pressable>
        {/* a line of their own: beside the name they would squeeze it away */}
        {(shares > 0 || deletes > 0) && <View style={{ width: "100%", flexDirection: "row", justifyContent: "flex-end", gap: 10, paddingBottom: 6 }}>
          {shares > 0 && <Pressable accessibilityRole="button" hitSlop={10} onPress={on_.share} style={st.share}><Text style={st.shareText}>{tx("Share") + (shares > 1 ? ` (${shares})` : "")}</Text></Pressable>}
          {on && deletes > 0 && <Pressable accessibilityRole="button" hitSlop={10} onPress={on_.erase} style={st.share}><Text style={st.shareText}>{tx("Delete") + (deletes > 1 ? ` (${deletes})` : "")}</Text></Pressable>}
        </View>}
      </View>
    </View>
  );
}, (a, b) => a.shares === b.shares && a.deletes === b.deletes && a.size === b.size && a.look === b.look && a.conn === b.conn && a.on === b.on && a.operate === b.operate && a.item.path === b.item.path && a.item.size === b.item.size && a.item.dir === b.item.dir);

// ---- the screen ----

const dragging: boolean = false;

export default function Files({ role, onConnect, onError }: { role: Role; onConnect: () => void; onError: (e: unknown) => void }) {
  const operate = can.operate(role);
  const tall = useWindowDimensions().height;
  const [conns, setConns] = useState<Connection[] | null>(null);
  const [side, setSide] = useState<{ from: Loc; to: Loc | null }>({ from: { conn: "", path: "" }, to: null });
  // 23: what is ticked stays ticked from folder to folder, within one cloud.
  const [ticked, setTicked] = useState<Map<string, Entry>>(new Map());
  const look = useLook();
  const [order, setOrder] = useState<Order>("name");
  const [back, setBack] = useState(false); // the same order, the other way round
  useEffect(() => { SecureStore.getItemAsync("order").then((v) => { if (!v) return; setOrder(v.replace("-", "") as Order); setBack(v.startsWith("-")); }); }, []);
  const [also, setAlso] = useState<Loc | null>(null); // a second place for the same files
  const [choosing, setChoosing] = useState<false | "to" | "also">(false);
  const [history, setHistory] = useState(false);
  const [searching, setSearching] = useState(false);
  // What is not needed to pick files and send them waits behind these two.
  const [more, setMore] = useState(false);
  const [options, setOptions] = useState(false);
  const [drag, setDrag] = useState(false);
  const [over, setOver] = useState(false); // the dragged files are above "To here"
  const starting = useStarting();
  const [transfers, setTransfers] = useState<Transfer[]>([]);
  const [upload, setUpload] = useState<{ name: string; pct: number } | null>(null);
  const list = useRef<FlatList<Entry>>(null);
  const { from, to } = side;
  const connOf = (name?: string) => conns?.find((c) => c.name === name);
  const cur = connOf(from.conn), dst = connOf(to?.conn);
  const root = cur?.root ?? "";
  const f = useFolder(from, onError);

  const { order: cloudOrder, move: moveCloud } = useCloudOrder();
  const spaces = useSpaces((conns ?? []).map((c) => c.name), fmtBytes);
  const sizes = useSizes(from.conn, (f.entries ?? []).filter((e) => e.dir && e.size <= 0).map((e) => e.path));
  const sizeOf = (e: Entry) => (e.dir && e.size <= 0 ? sizes.text(e.path, fmtBytes) : e.size > 0 ? fmtBytes(e.size) : "");
  const [sharing, setSharing] = useState<{ conn: string; items: { path: string; dir: boolean }[] } | null>(null);
  const [pools, setPools] = useState<string[][]>([]); // the spaces joined from ticked clouds (none = off)
  const [poolAt, setPoolAt] = useState(0); // which joined space is the destination (-1 = a single cloud)
  const pool = pools[poolAt];
  const toPool = (pool?.length ?? 0) >= 2;
  useEffect(() => { loadPools().then(setPools, () => undefined); }, []);
  const [pairs, setPairs] = useState<Pair[]>([]);
  const loadPairs = useCallback(() => api.pairs().then(setPairs, () => undefined), []);
  useEffect(() => { loadPairs(); }, [loadPairs]);
  useLive(["pairs"], loadPairs);
  const loadConns = useCallback(() => api.connections().then((r) => {
    const cs = r.connections.filter((c) => browsable(c.kind));
    setConns(cs);
    setSide((s) => {
      const src = cs.some((c) => c.name === s.from.conn) ? s.from : cs[0] ? topOf(cs[0]) : { conn: "", path: "" };
      const c = cs.find((x) => x.name === s.to?.conn && x.access !== "read");
      // The source's own top was only suggested because there was no other cloud yet.
      return { from: src, to: s.to && c && !(c.name === src.conn && s.to.path === topOf(c).path) ? s.to : target(cs, src.conn) };
    });
  }, onError), [onError]);
  const poll = useCallback(() => api.transfers().then((r) => setTransfers(r.transfers), () => undefined), []);
  useEffect(() => { loadConns(); poll(); }, [loadConns, poll]);
  useLive(["connections"], loadConns);
  // 29: what syncs copied belongs in the same list.
  const [synced, setSynced] = useState<Transfer[]>([]);
  const [sentAt, setSentAt] = useState(new Map<string, string>()); // 39: when each item was last moved
  const loadSynced = useCallback(() => api.record("").then((r) => {
    setSynced(r.transfers.filter((t) => t.kind === "sync" && t.finished));
    const at = new Map<string, string>(); // newest first, so the first one seen wins
    for (const t of r.transfers) for (const i of t.request.items) { const k = `${t.request.source_connection}/${i.path}`; if (!at.has(k)) at.set(k, t.started); }
    setSentAt(at);
  }, () => undefined), []);
  useEffect(() => { loadSynced(); }, [loadSynced]);
  useLive(["pairs"], loadSynced);
  useLive(["transfers"], () => { poll(); f.load(true); loadSynced(); });
  // Sizes and used space change when a transfer ends, not while it runs.
  const ended_ = transfers.filter((t) => t.finished).length;
  useEffect(() => { sizes.forget(); for (const c of conns ?? []) spaces.reload(c.name); }, [ended_]);
  useShow((a) => {
    if ("records" in a) setHistory(true);
    else setSide((s) => ({ ...s, from: a.open }));
  });
  const running = transfers.filter((t) => !t.finished);
  const active = running.length > 0;
  // As on the website: idle too, for a copy started elsewhere whose live word is lost.
  useEffect(() => {
    const id = setInterval(poll, active ? 1500 : 10000);
    return () => clearInterval(id);
  }, [active, poll]);
  useEffect(() => setTicked(new Map()), [from.conn]);
  const shown = useMemo(() => { const l = sorted((f.entries ?? []).map((e) => (order === "big" && e.dir && e.size <= 0 ? { ...e, size: sizes.bytes(e.path) } : e)), order, (e) => sentAt.get(`${from.conn}/${e.path}`) ?? ""); return back ? [...l.filter((e) => e.dir).reverse(), ...l.filter((e) => !e.dir).reverse()] : l; }, [f.entries, order, back, sentAt, from.conn, order === "big" && f.entries?.map((e) => sizes.bytes(e.path)).join()]);
  // Each folder starts at its top, not where the one before was scrolled to.
  useEffect(() => list.current?.scrollToOffset({ offset: 0, animated: false }), [from.conn, from.path]);

  const open = (path: string) => setSide((s) => ({ ...s, from: { conn: s.from.conn, path } }));
  // Back: clear the ticks, then up a folder, then the screen before.
  useBack(() => {
    if (from.path !== root) open(parent(from.path));
    else if (ticked.size) setTicked(new Map());
    else return false;
    return true;
  }, [ticked, from.path, root]);
  // Picking the target cloud as the source swaps the two sides.
  const show = (c: Connection) => setSide((s) => (s.from.conn === c.name ? s : { from: topOf(c), to: s.to?.conn === c.name ? target(conns!, c.name, s.from.conn) : s.to }));
  // the row ticked last: holding another one ticks everything between them
  const anchor = useRef("");
  const toggle = (p: string) => (anchor.current = p, setTicked((x) => { const n = new Map(x), e = f.entries?.find((y) => y.path === p); if (!n.delete(p) && e) n.set(p, e); return n; }));
  // What is inside a ticked folder goes with the folder, not a second time.
  const picked = useMemo(() => {
    const folders = [...ticked.values()].filter((d) => d.dir).map((d) => d.path + "/"); // few, so ticking stays instant
    return [...ticked.values()].filter((e) => !folders.some((d) => e.path.startsWith(d)));
  }, [ticked]);
  // Two with one name would be written over each other at the destination.
  const twins = new Set(picked.map((e) => e.name.toLowerCase())).size < picked.length;
  const here = (f.entries ?? []).filter((e) => ticked.has(e.path)).length;
  const targets = [to, also].filter((l): l is Loc => !!l);
  const same = !!also && !!to && also.conn === to.conn && also.path === to.path;
  const ready = picked.length > 0 && !twins && !!to && !same && targets.every((l) => canLand(l, connOf(l.conn)) && isMove(picked, from, l));
  // A second place goes away when its cloud does, or becomes the source's.
  useEffect(() => { if (also && conns && (also.conn === from.conn || !conns.some((c) => c.name === also.conn))) setAlso(null); }, [also, conns, from.conn]);

  const [phone, setPhone] = useState(false); // this phone is the source
  const [mail, setMail] = useState(false); // 20: off until asked for
  const [mailChosen, setMailChosen] = useState(false); // a choice made under Account
  useEffect(() => { api.me().then((m) => setMailChosen(!!m.mail_tell), () => undefined); }, []);
  // 38: names already taken at the destination are asked about, when the
  // server can do what is chosen.
  // Move is offered only where the original can go to a recycle bin; every new selection starts as Copy
  const [mode, setMode] = useState<"copy" | "move" | "sync">("copy");
  const [every, setEvery] = useState<Quick>("night");
  const canMove = !!cur?.trash && cur.access !== "read" && ready && !also && !toPool;
  const moving = mode === "move" && canMove;
  // A sync needs one folder to look into: everything ticked has to lie side by side
  const parent = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
  const canSync = picked.length > 0 && ready && !also && !toPool && picked.every((e) => parent(e.path) === parent(picked[0].path));
  const syncing = mode === "sync" && canSync;
  useEffect(() => { if (!picked.length) setMode("copy"); }, [picked.length]);
  const syncNow = async () => {
    if (!to) return;
    const one = picked.length === 1 && picked[0].dir ? picked[0] : null; // a single folder is synced as a folder
    const base = `${one || picked.length === 1 ? picked[0].name : from.conn} - ${to.conn}`.replace(/[^\p{L}\p{N} ._-]/gu, " ").replace(/\s+/g, " ").trim().slice(0, 90);
    let name = base;
    for (let i = 2; pairs.some((p) => p.name === name); i++) name = `${base} ${i}`;
    try {
      await api.createPair({ name, source: "", destination: "", source_connection: from.conn, source_folder: one ? one.path : parent(picked[0].path),
        destination_connection: to.conn, destination_folder: one && to.path.split("/").pop() !== one.name ? [to.path, one.name].filter(Boolean).join("/") : to.path,
        only: one ? undefined : picked.map((e) => e.path.slice(e.path.lastIndexOf("/") + 1)),
        ...quickSchedule(every, Intl.DateTimeFormat().resolvedOptions().timeZone),
        // Deleted at the source: to the destination's recycle bin, where it has
        // one. Changed on both sides: the newer stays, the older beside it.
        enabled: true, max_delete: -1, delete_missing: !!dst?.trash, conflict_policy: "keep_both", mode: "mirror" });
      setTicked(new Map());
      await api.runPair(name); // the first copy does not wait for the schedule
      Alert.alert(tx("Sync queued"), tx("You can see it on the Syncs tab."));
      loadPairs();
    } catch (e) { onError(e); }
  };
  const move = async (options: TransferOptions = {}) => {
    if (!to || !take()) return;
    await start(options);
  };
  // start is called with the lock taken and gives it back.
  const start = async (options: TransferOptions) => {
    if (!to) return give();
    let started = 0;
    try {
      for (const l of targets) {
        watch((await api.startTransfer(from.conn, picked.map((e) => ({ path: e.path, dir: e.dir })), l.conn, l.path, { mail: mail ? true : mailChosen ? undefined : false, check: true, ...options })).id);
        started++;
      }
      setTicked(new Map());
      list.current?.scrollToOffset({ offset: 0, animated: true }); // where the transfer shows
      await poll();
    } catch (e) {
      if (started) { setTicked(new Map()); await poll(); }
      onError(started ? new Error(tx("The copy to {0} is running. The second one did not start: {1}", [targets[0].conn, (e as Error).message])) : e);
    } finally { give(); }
  };
  // The same items to the same place while the first copy still runs would
  // only make " (2)" files.
  const twice = () => targets.some((l) => running.some((t) => t.request.source_connection === from.conn && t.request.destination_connection === l.conn && t.request.destination_path === l.path
    && t.request.items.length === picked.length && picked.every((e) => t.request.items.some((i) => i.path === e.path))));

  const [clash, setClash] = useState<{ names: string[]; options: TransferOptions } | null>(null);
  // false once a tab change has thrown this screen away
  const alive = useRef(true);
  useEffect(() => { alive.current = true; return () => { alive.current = false; }; }, []);
  const ask = async (options: TransferOptions = {}) => {
    if (!to) return;
    if (twice()) return Alert.alert(tx("Already running"), tx("This copy is already running. You can follow it at the top."));
    if (!take()) return;
    const taken = new Set<string>();
    try {
      for (const l of targets) { // "Replace" acts on every target, so each is looked at
        // Listing everything under a folder takes long. A name can only be
        // taken inside an item whose own name is already there, so one look at
        // the destination folder usually answers it.
        const there = new Set((await api.browse(l.conn, l.path)).entries.map((e) => e.name.toLowerCase()));
        if (!picked.some((e) => there.has(e.name.toLowerCase()))) continue;
        for (const n of (await api.clashes(from.conn, picked.map((e) => ({ path: e.path, dir: e.dir })), l.conn, l.path)).names) taken.add(n);
      }
    } catch (e) { give(); onError(e); return; } // never copy without asking
    if (!taken.size) return start(options);
    give();
    // the question cannot be shown by a screen that is gone, so it is said instead
    if (!alive.current) return Alert.alert(tx("Nothing has been copied yet."), tx("Some of these names are already at the destination. Tick them and press Copy again to choose what to do."));
    setClash({ names: [...taken], options });
  };
  const moveAway = () => Alert.alert(tx("Move {0} item(s)?", [picked.length]), tx("Each file leaves {0} only after it has arrived. It goes to the recycle bin there.", [from.conn]), [
    { text: tx("Cancel"), style: "cancel" }, { text: tx("Move"), style: "destructive", onPress: () => ask({ move: true }) },
  ]);
  // Delete stands beside the side it deletes from: ticked items above, the chosen folder below.
  const mayErase = (c?: Connection) => !!c && c.kind !== "gphotos_oauth" && c.access !== "read";
  const erase = (conn: string, cur: Connection | undefined, picked: { path: string; name: string; dir: boolean }[], done: () => void) => Alert.alert(tx("Delete {0} item(s) from {1}?", [picked.length, conn]),
    picked.slice(0, 5).map((e) => e.name).join(", ") + (picked.length > 5 ? "…" : "") + "\n\n" + (!cur?.trash ? (picked.some((e) => e.dir) ? tx("Folders are deleted with everything in them. They are deleted for good and cannot be undone.") : tx("They are deleted for good and cannot be undone.")) : picked.some((e) => e.dir) ? tx("Folders are deleted with everything in them. They go to that cloud's recycle bin.") : tx("They go to that cloud's recycle bin.")), [
    { text: tx("Cancel"), style: "cancel" }, { text: tx("Delete"), style: "destructive", onPress: async () => {
      try {
        for (let i = 0; i < picked.length; i += 100) {
          const part = picked.slice(i, i + 100);
          await api.deleteFiles(conn, part.filter((e) => !e.dir).map((e) => e.path), part.filter((e) => e.dir).map((e) => e.path), !cur?.trash);
        }
        done();
      }
      catch (e) { onError(e); }
      sizes.forget();
      spaces.reload(conn);
      f.load(true);
    } },
  ]);

  // Several clouds as one space: each file or folder goes whole to the cloud
  // with the most room left.
  const poolable = (conns ?? []).filter((c) => c.access !== "read" && (spaces.spaces[c.name]?.total ?? 0) > 0);
  const members = pool ? poolable.filter((c) => pool.includes(c.name) && c.name !== from.conn) : [];
  const pooled = !!pool && poolable.filter((c) => pool.includes(c.name)).length >= 2;
  const keepPools = (v: string[][]) => { setPools(v); savePools(v).catch(onError); };
  const unjoined = poolable.filter((c) => !pools.some((p) => p.includes(c.name)));
  const sendPooled = async () => {
    if (!take()) return;
    try {
      const items = await Promise.all(picked.map(async (e) => {
        if (!e.dir) return { path: e.path, dir: false, bytes: e.size };
        const s = await api.size(from.conn, e.path);
        return { path: e.path, dir: true, bytes: s.partial ? null : s.bytes };
      }));
      const rooms = [];
      for (const c of members) {
        const sp = await api.space(c.name);
        if (sp.known && sp.total) rooms.push({ conn: c.name, path: c.root ?? "", free: sp.total - (sp.used ?? 0) });
      }
      const plan = planPool(items.filter((i) => i.bytes !== null), rooms);
      for (const g of plan.groups) await api.startTransfer(from.conn, g.items.map(({ path, dir }) => ({ path, dir })), g.to.conn, g.to.path, { conflict: "both", check: true }).then((x) => watch(x.id));
      const left = [...items.filter((i) => i.bytes === null), ...plan.left];
      if (left.length) onError(new Error(tx("Not sent, no cloud has room or the size could not be measured: {0}", [left.map((i) => i.path.split("/").pop()).join(", ")])));
      // Which cloud each one went to.
      if (plan.groups.length) Alert.alert(pool!.join(" + "), plan.groups.map((g) => g.items.map((i) => i.path.split("/").pop()).join(", ") + " → " + g.to.conn).join("\n"));
      setTicked(new Map());
      await poll();
    } catch (e) { onError(e); } finally { give(); }
  };

  // Automatic backup: a nightly one-way sync of the ticked folder into the
  // chosen one. Off until it is turned on; nothing is deleted there.
  const folder = picked.length === 1 && picked[0]!.dir ? picked[0]!.path : null;
  const backupTo = folder !== null && to ? [to.path, folder.split("/").pop()].filter(Boolean).join("/") : "";
  const tail = (uri: string) => uri.replace(/^[a-z0-9]+:\/\/[^/]*\//i, "").replace(/\/$/, "");
  const backup = folder === null || !to ? undefined : pairs.find((p) => p.source_connection === from.conn && p.destination_connection === to.conn && tail(p.source) === folder && tail(p.destination) === backupTo);
  const toggleBackup = async () => {
    if (folder === null || !to) return;
    try {
      if (backup) await api.updatePair({ ...backup, enabled: !backup.enabled });
      else {
        const base = tx("Backup of {0}", [folder.split("/").pop()]).replace(/[^\p{L}\p{N} ._-]/gu, " ").replace(/\s+/g, " ").trim().slice(0, 90);
        let name = base;
        for (let i = 2; pairs.some((p) => p.name === name); i++) name = `${base} ${i}`;
        await api.createPair({ name, source: "", destination: "", source_connection: from.conn, source_folder: folder, destination_connection: to.conn, destination_folder: backupTo,
          every_seconds: 0, cron: `CRON_TZ=${Intl.DateTimeFormat().resolvedOptions().timeZone} 0 2 * * *`, enabled: true, max_delete: -1, delete_missing: false, mode: "mirror" });
      }
      loadPairs();
    } catch (e) { onError(e); }
  };

  // The same copy again: files already there are skipped, so it goes on from
  // where it stopped.
  const resume = (t: Transfer, fresh?: boolean) => {
    const r = t.request;
    if (!take()) return;
    api.startTransfer(r.source_connection, r.items, r.destination_connection, r.destination_path, { move: r.move, conflict: fresh ? "overwrite" : r.conflict, each: fresh ? undefined : r.each, mail: r.mail, split: r.split }).then(async () => { list.current?.scrollToOffset({ offset: 0, animated: true }); await poll(); }, onError).finally(give);
  };

  // Press and hold a row, then drag it down onto "To here".
  const ghost = useRef(new Animated.ValueXY()).current;
  const screen = useRef<ComponentRef<typeof View>>(null), drop = useRef<ComponentRef<typeof View>>(null);
  const origin = useRef({ x: 0, y: 0 }), box = useRef({ x: 0, y: 0, w: 0, h: 0 });
  const held = useRef(false), taken = useRef(false);
  const release = useRef(() => undefined as void);
  release.current = () => {
    if (ready) ask();
    else onError(new Error(tx("Choose another folder to put them in.")));
  };
  const endDrag = () => { held.current = false; taken.current = false; setDrag(false); setOver(false); };
  const inside = (x: number, y: number) => { const b = box.current; return x >= b.x && x <= b.x + b.w && y >= b.y && y <= b.y + b.h; };
  const startDrag = (item: Entry, x: number, y: number) => {
    if (!operate) return;
    const a = shown.findIndex((e) => e.path === anchor.current), b = shown.findIndex((e) => e.path === item.path);
    const range = a >= 0 && b >= 0 && ticked.has(anchor.current) ? shown.slice(Math.min(a, b), Math.max(a, b) + 1) : [item];
    anchor.current = item.path;
    setTicked((s) => { const n = new Map(s); for (const e of range) n.set(e.path, e); return n; });
    // Dragging is off: the app closed on a long press (not reproduced here yet).
    // Holding only ticks until it is found and tried on a phone.
    if (!dragging || !to) return;
    held.current = true;
    screen.current?.measureInWindow((ox, oy) => { if (!held.current) return; origin.current = { x: ox, y: oy }; ghost.setValue({ x: x - ox - 70, y: y - oy - 60 }); setDrag(true); });
  };
  const pan = useRef(PanResponder.create({
    onMoveShouldSetPanResponderCapture: () => held.current,
    onPanResponderGrant: () => {
      taken.current = true;
      drop.current?.measureInWindow((x, y, w, h) => { box.current = { x, y, w, h }; });
    },
    onPanResponderMove: (_, g) => {
      ghost.setValue({ x: g.moveX - origin.current.x - 70, y: g.moveY - origin.current.y - 60 });
      setOver(inside(g.moveX, g.moveY));
    },
    onPanResponderRelease: (_, g) => { const hit = inside(g.moveX, g.moveY); endDrag(); if (hit) release.current(); },
    onPanResponderTerminate: endDrag,
    onPanResponderTerminationRequest: () => false,
  })).current;

  const sendFiles = async (conn: string, folder: string, chosen: Picked[]) => {
    const fit = await fitting(conn, chosen, (a) => a.size, (a) => a.name);
    if (!fit) return;
    const { items: files, split } = fit;
    const name = files.length === 1 ? files[0]!.name : tx("{0} items", [files.length]);
    setUpload({ name, pct: 0 });
    const began = Date.now();
    const { done, failed } = await sendMany(files, (a) => a.size,
      (a, progress) => new File(a.uri).upload(api.uploadURL(conn, folder, a.name, split), {
        httpMethod: "PUT", headers: { ...authHeaders(), "Content-Type": "application/octet-stream" },
        onProgress: ({ bytesSent }) => progress(bytesSent),
      }),
      (pct) => setUpload({ name, pct }), 3, (a) => a.name);
    if (failed.length) {
      // Which and why, and only those are sent again.
      const why = failed.slice(0, 3).map((x) => `${x.item.name}: ${plain(x.error.message)}`).join("\n");
      Alert.alert(tx("Upload stopped"), tx("{0} of {1} sent.\n{2}", [done, files.length, why]), [
        { text: tx("Close"), style: "cancel" }, { text: tx("Retry"), onPress: () => sendFiles(conn, folder, failed.map((x) => x.item)) },
      ]);
      notify(tx("Upload stopped"), why, true);
    }
    setUpload(null);
    f.load(true);
    if (done === files.length) {
      const told = tx("{0} file(s) sent to {1}.", [done, conn]) + "\n\n" + speedReport(done, files.reduce((n, a) => n + a.size, 0), Date.now() - began);
      Alert.alert(tx("Sent ✓"), told);
      notify(tx("Sent"), told);
    }
  };
  const doUpload = async () => {
    if (!cur) return;
    try {
      const files = await pickFiles();
      if (files.length) await sendFiles(cur.name, from.path, files);
    } catch (e) { onError(e); }
  };

  // The folder is asked for once: Android gives no right to Downloads itself,
  // so the person picks or makes one inside it.
  const save = async (file: File) => {
    try {
      const kept = await SecureStore.getItemAsync("saveTo");
      let folder = kept ? new Directory(kept) : null;
      if (!folder?.exists) {
        folder = await Directory.pickDirectoryAsync();
        await SecureStore.setItemAsync("saveTo", folder.uri);
      }
      await file.copy(folder);
      Alert.alert(tx("Saved ✓"), tx("{0} is in the folder you chose.", [file.name]));
    } catch (err) {
      onError(/already exists/i.test((err as Error).message) ? new Error(tx("A file with this name is already in that folder.")) : err);
    }
  };
  const fetching = useRef(false); // Android refuses a second share while one is open
  const download = async (e: Entry) => {
    if (!cur || fetching.current) return;
    fetching.current = true;
    try {
      const dir = new Directory(Paths.cache, "downloads");
      if (!dir.exists) dir.create();
      const out = new File(dir, e.dir ? `${e.name}.zip` : e.name);
      if (out.exists) out.delete();
      // Not downloadFileAsync: that one gives up after 10 quiet seconds, and a
      // cloud can take longer to hand over a folder's first file.
      const file = await File.createDownloadTask(api.downloadURL(cur.name, e.path), out, { headers: authHeaders() }).downloadAsync();
      if (!file) return;
      Alert.alert(e.name, tx("Downloaded."), [
        { text: tx("Save to phone"), onPress: () => save(file) },
        { text: tx("Share"), onPress: () => Sharing.shareAsync(file.uri, { dialogTitle: e.name }).catch(onError) },
        { text: tx("Close"), style: "cancel" },
      ], { cancelable: true });
    } catch (err) { onError(err); } finally { fetching.current = false; }
  };

  // The rows are redrawn only when they change, so what they call is kept in
  // one place that stays the same between drawings.
  const eraseTicked = () => erase(from.conn, cur, picked, () => setTicked(new Map()));
  const shareTicked = () => setSharing({ conn: from.conn, items: picked });
  const act = useRef({ open, toggle, startDrag, endDrag, download, erase: eraseTicked, share: shareTicked });
  act.current = { open, toggle, startDrag, endDrag, download, erase: eraseTicked, share: shareTicked };
  const rows = useRef<RowActions>({
    press: (e) => (e.dir ? act.current.open(e.path) : operate ? act.current.toggle(e.path) : undefined),
    toggle: (p) => act.current.toggle(p), download: (e) => act.current.download(e),
    erase: () => act.current.erase(), share: () => act.current.share(),
    hold: (e, x, y) => act.current.startDrag(e, x, y), letGo: () => { if (held.current && !taken.current) act.current.endDrag(); },
  }).current;

  const swipe = useSwipeTick(shown.map((e) => e.path), (keys) => setTicked((x) => {
    if (keys.every((k) => x.has(k))) return x;
    const n = new Map(x);
    for (const e of shown) if (keys.includes(e.path)) n.set(e.path, e);
    return n;
  }));
  const count = picked.length;
  if (conns === null) return <ActivityIndicator color={colors.sun} style={{ marginTop: 48 }} />;
  if (phone) return <Phone role={role} onError={onError} top={<View style={{ marginHorizontal: -16, gap: 6 }}><Text style={[st.sideLabel, { paddingHorizontal: 16 }]}>{tx("From here")}</Text><Tiles conns={conns} value="" onChange={(c) => { setPhone(false); show(c); }} phone={{ on: true, pick: () => undefined }} /></View>} />;
  if (!conns.length) {
    return operate ? (
      <View style={{ flex: 1 }}>
        <View style={[st.empty, { backgroundColor: colors.card }]}><Text style={st.sideLabel}>{tx("From here")}</Text><Text style={st.emptyText}>{tx("Connect the cloud your files are in.")}</Text><Button title={tx("Choose a cloud")} onPress={onConnect} /></View>
        <View style={[st.empty, { backgroundColor: colors.blue }]}><Text style={st.sideLabel}>{tx("To here")}</Text><Text style={st.emptyText}>{tx("Connect the cloud your files should go to.")}</Text></View>
      </View>
    ) : <Muted style={{ padding: 24, fontSize: 16, lineHeight: 24 }}>{tx("No clouds have been assigned to you yet. Ask your admin for access.")}</Muted>;
  }

  return (
    <View ref={screen} collapsable={false} style={{ flex: 1 }} {...pan.panHandlers}>
      <FlatList removeClippedSubviews={false}
        ref={list}
        scrollEnabled={!drag && !swipe.swiping}
        style={{ flex: 1 }}
        contentContainerStyle={{ paddingBottom: count ? 44 : 16 }}
        data={shown}
        keyExtractor={(e) => e.path}
        extraData={[ticked, look, sizes]}
        refreshControl={<RefreshControl enabled={!drag} refreshing={f.refreshing} onRefresh={f.refresh} {...refreshColors} />}
        ListHeaderComponent={
          <>
            {cur?.kind === "gphotos_oauth" && operate ? <Muted style={{ paddingHorizontal: 16, fontSize: 12 }}>{tx("Google Photos does not let other apps delete. Delete it in Google Photos.")}</Muted> : null}
            <Running list={running} conns={conns} operate={operate} onError={onError} />
            <View style={st.source}>
              <Text style={[st.sideLabel, { paddingHorizontal: 16 }]}>{tx("From here")}</Text>
              <Tiles conns={conns} value={from.conn} onChange={show} onAdd={operate ? onConnect : undefined} phone={{ on: false, pick: () => setPhone(true) }} />
              <View>
                <View style={[st.head, { flexWrap: "wrap" }]}><H1>{from.conn}</H1>{cur?.access === "read" && <View><Badge text={tx("view only")} /></View>}</View>
                <View style={[st.head, { flexWrap: "wrap", gap: 16 }]}>
                  {!!spaces.spaces[from.conn] && <Muted style={{ fontSize: 13 }}>{spaces.spaces[from.conn]!.text}</Muted>}
                  {operate && cur?.kind === "gphotos_oauth" && <PickPhotos key={from.conn} name={from.conn} onPicked={() => f.load(true)} onError={onError} />}
                  <Pressable accessibilityRole="button" accessibilityLabel={tx("Menu")} accessibilityState={{ expanded: more }} hitSlop={14} onPress={() => setMore(!more)} style={{ marginLeft: "auto" }}><Text style={[st.link, { fontSize: 22, textDecorationLine: "none" }]}>{more ? "⋯ ▴" : "⋯ ▾"}</Text></Pressable>
                </View>
                <Crumbs path={from.path} root={root} onOpen={open} />
              </View>
              {upload && <View style={{ gap: 8, paddingHorizontal: 16 }}><Muted>{tx("Uploading {0}…", [upload.name])}</Muted><Progress pct={upload.pct} /></View>}
              {more && <View style={{ gap: 10, paddingHorizontal: 16 }}>
                {operate && cur?.access !== "read" && <Button kind="secondary" title={tx("Upload from this phone")} onPress={doUpload} disabled={!!upload} />}
                {operate && cur?.trash && cur.access !== "read" && <NewFolder key={`${from.conn}/${from.path}`} conn={from.conn} path={from.path} onDone={() => f.load(true)} />}
                <Button kind="secondary" title={tx("Search all clouds")} onPress={() => setSearching(true)} />
                <Button kind="secondary" title={tx("History")} onPress={() => setHistory(true)} />
                <Tools conns={conns} operate={operate} onError={onError} />
                <View style={[ui.row, { gap: 16, flexWrap: "wrap" }]}>
                  <SiteLink conn={cur} />
                  {conns.length > 1 && ([-1, 1] as const).map((by) => <Pressable key={by} accessibilityRole="button" accessibilityLabel={tx(by < 0 ? "Move {0} left" : "Move {0} right", [from.conn])} hitSlop={10} onPress={() => moveCloud(inOrder(conns, cloudOrder).map((x) => x.name), from.conn, by)}><Text style={st.link}>{by < 0 ? "◀" : "▶"}</Text></Pressable>)}
                </View>
              </View>}
              {operate && !!f.entries?.length && (
                <Pressable accessibilityRole="button" hitSlop={8} style={{ paddingHorizontal: 16 }}
                  onPress={() => setTicked((x) => { const n = new Map(x); for (const e of f.entries!) if (here === f.entries!.length) n.delete(e.path); else n.set(e.path, e); return n; })}>
                  <Text style={st.link}>{here === f.entries.length ? tx("Clear these") : tx("Select all")}</Text>
                  {here > 0 && here < f.entries.length && <Muted style={{ fontSize: 12 }}>{tx("Hold another row to tick everything in between.")}</Muted>}
                </Pressable>
              )}
            </View>
            {(f.entries?.length ?? 0) > 0 && (
              <View style={[st.fill, st.orders]}>
                <ViewMenu look={look} sort={(f.entries?.length ?? 0) > 1 ? { orders, by: order, back, pick: (v) => { const r = v === order && !back; setOrder(v as Order); setBack(r); SecureStore.setItemAsync("order", (r ? "-" : "") + v).catch(onError); } } : undefined} />
              </View>
            )}
            {from.path !== root && <View style={st.fill}><FolderRow up name={tx("Parent folder")} onPress={() => open(parent(from.path))} /></View>}
          </>
        }
        ListEmptyComponent={<View style={st.fill}>{f.entries === null ? <ActivityIndicator color={colors.sun} style={{ margin: 24 }} /> : <Muted style={[{ paddingHorizontal: 16, paddingVertical: 20 }, !!f.error && { color: colors.err }]}>{f.error || tx("Empty folder")}</Muted>}</View>}
        renderItem={({ item }) => <Row deletes={operate && mayErase(cur) && ticked.has(item.path) ? picked.length : 0} swipe={swipe} look={look} conn={from.conn} item={item} on={ticked.has(item.path)} operate={operate} on_={rows} size={sizeOf(item)}
          shares={operate && (cur?.access !== "read" || cur?.kind === "gphotos_oauth") && ticked.has(item.path) ? picked.length : 0} />}
        ListFooterComponent={
          <>
            <View style={[st.fill, st.sourceEnd]}>
            </View>
            <View style={{ padding: 16, gap: 20 }}>
              <Finished list={[...transfers.filter((t) => t.finished), ...synced].sort((a, b) => b.started.localeCompare(a.started))} synced={new Set(synced.map((t) => t.id))} conns={conns} onContinue={operate ? resume : undefined} onError={onError} />
              {!active && !count && <PrivacyNote style={{ textAlign: "center" }} />}
            </View>
          </>
        }
      />
      {operate && count > 0 && (
        <View style={st.seam} pointerEvents="box-none">
          <Button lines={count > 1 ? 2 : 1} ellipsize={count > 1 ? "tail" : "middle"} busyTitle={tx("Started, checking…")} style={st.move} title={syncing ? (count === 1 ? tx("Sync {0}", [picked[0].name]) : tx("Sync {0} items", [count])) : moving ? (count === 1 ? tx("Move {0}", [picked[0].name]) : tx("Move {0} items", [count])) : (count === 1 ? tx("Copy {0}", [picked[0].name]) : tx("Copy {0} items", [count])) + (also ? tx(" to both") : "")} onPress={() => (syncing ? syncNow() : moving ? moveAway() : toPool ? sendPooled() : ask())} disabled={toPool ? !pooled || members.length === 0 || twins : !ready} busy={starting} />
          <Pressable accessibilityRole="button" accessibilityLabel={tx("Clear the selection")} onPress={() => setTicked(new Map())} style={st.clear}><Text style={st.clearMark}>✕</Text></Pressable>
        </View>
      )}
      {operate && (
        // Never more than this much of the screen: the options scroll, so that
        // the files and the Copy button stay in view on a small phone or with large text.
        <View ref={drop} collapsable={false} style={[st.targetBox, { maxHeight: tall * 0.36 }, over && st.over]}>
        <ScrollView contentContainerStyle={[st.target, count > 0 && { paddingTop: 36 }]} persistentScrollbar>
          <View style={[st.sideRow, { paddingHorizontal: 0 }]}>
            <Text style={st.sideLabel}>{tx("To here")}</Text>
            <View style={{ flexDirection: "row", gap: 16, marginLeft: "auto" }}>
            {operate && !toPool && !!to && !!dst && to.path !== (dst.root ?? "") && dst.access !== "read" && <Pressable accessibilityRole="button" hitSlop={12} onPress={() => setSharing({ conn: to.conn, items: [{ path: to.path, dir: true }] })}><Text style={st.link}>{tx("Share")}</Text></Pressable>}
            {operate && !toPool && !!to && !!dst && to.path !== (dst.root ?? "") && mayErase(dst) && <Pressable accessibilityRole="button" hitSlop={12} onPress={() => erase(to.conn, dst, [{ path: to.path, name: to.path.split("/").pop()!, dir: true }], () => { setSide((s) => ({ ...s, to: topOf(dst!) })); f.load(true); })}><Text style={st.link}>{tx("Delete")}</Text></Pressable>}
            </View>
          </View>
          {pools.map((p, i) => p.length >= 2 && (
            <Pressable key={i} accessibilityRole="radio" accessibilityState={{ checked: i === poolAt }} hitSlop={6} onPress={() => setPoolAt(i === poolAt ? -1 : i)}><Text style={st.toName} numberOfLines={2}>{(i === poolAt ? "◉ " : "○ ") + p.join(" + ")}</Text></Pressable>
          ))}
          {toPool ? <OneSpace key={pool!.join("\n")} pool={pool!} conns={conns} onError={onError} onSplit={() => { keepPools(pools.filter((_, i) => i !== poolAt)); setPoolAt(0); }} /> : to ? (
            <Pressable accessibilityRole="button" accessibilityLabel={tx("To {0}, {1}. Change", [to.conn, to.path || tx("Home")])} onPress={() => setChoosing("to")} style={({ pressed }) => [ui.row, pressed && ui.pressed]}>
              <Tile conn={dst} size={44} />
              <View style={{ flex: 1 }}>
                <Text style={st.toName} numberOfLines={1}>{to.conn}</Text>
                <Text style={st.small} numberOfLines={1} ellipsizeMode="head">{to.path ? to.path.split("/").join(" › ") : tx("Home")}</Text>
              </View>
              <Text style={st.link}>{tx("Change")}</Text>
            </Pressable>
          ) : <Button kind="secondary" title={tx("Choose a cloud")} onPress={onConnect} />}
          {!toPool && serviceOf(dst)?.id === "yandex" && <Muted style={{ fontSize: 12 }}>{tx("Yandex Disk limits how much you can upload each month (about 10 GB on a free 5 GB account). When it is used up, you can still view and download.")}</Muted>}
          {conns.length === 1 ? <Pressable accessibilityRole="button" onPress={onConnect}><Text style={[st.small, st.under]}>{tx("Connect a second cloud to copy files there.")}</Text></Pressable>
            : <Text style={st.small}>{twins ? tx("Two of the ticked items have the same name. Copy them one at a time.") : drag ? tx("Drop them here.") : !count ? tx("Tick a folder or file above.") : ready ? (moving ? tx("Move: cut from here, put there.") : syncing ? (dst?.trash ? tx("Sync: copies now, then only what changes. What you delete at the source goes to the destination's recycle bin.") : tx("Sync: copies now, then only what changes. Nothing is deleted.")) : tx("Copy: stays here, also goes there.")) : tx("Choose another folder to put them in.")}</Text>}
          {count > 0 && (canMove || canSync) && (
            <View style={[ui.row, { gap: 8, flexWrap: "wrap" }]}>
              {([["copy", "Copy", true], ["move", "Move", canMove], ["sync", "Synchronize", canSync]] as const).filter(([, , can]) => can).map(([v, label]) => <Button key={v} small kind={(moving ? "move" : syncing ? "sync" : "copy") === v ? "primary" : "secondary"} title={tx(label)} onPress={() => setMode(v)} />)}
            </View>
          )}
          {syncing && (
            <View style={[ui.row, { gap: 8, flexWrap: "wrap" }]}>
              {([["hour", "Every hour"], ["night", "Every day at 00:00"], ["week", "Every week"], ["month", "Every month"]] as const).map(([v, label]) => <Button key={v} small kind={every === v ? "primary" : "secondary"} title={tx(label)} onPress={() => setEvery(v)} />)}
            </View>
          )}
          {count > 0 && (
            <View style={[ui.row, { justifyContent: "space-between", flexWrap: "wrap" }]}>
              <Pressable accessibilityRole="button" accessibilityState={{ expanded: options }} hitSlop={8} onPress={() => setOptions(!options)}><Text style={[st.small, st.under]}>{tx("Options") + (options ? " ▴" : " ▾")}</Text></Pressable>
            </View>
          )}
          {also ? (
            <View style={ui.row}>
              <Pressable accessibilityRole="button" style={{ flex: 1 }} onPress={() => setChoosing("also")}><Text style={st.small} numberOfLines={1}>{tx("Also to {0}", [[also.conn, ...also.path.split("/")].filter(Boolean).join(" › ")])}</Text></Pressable>
              <Pressable accessibilityRole="button" accessibilityLabel={tx("Remove the second place")} hitSlop={10} onPress={() => setAlso(null)}><Text style={st.link}>✕</Text></Pressable>
            </View>
          ) : options && to && count > 0 ? <Pressable accessibilityRole="button" onPress={() => setChoosing("also")}><Text style={[st.small, st.under]}>{tx("+ Send to a second place too")}</Text></Pressable> : null}
          {options && count > 0 && (
            <View style={[ui.row, { justifyContent: "space-between", flexWrap: "wrap" }]}>
              {!syncing && <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: mail }} hitSlop={8} onPress={() => setMail(!mail)}><Text style={st.small}>{tx("{0} Email me when it is done", [mail ? "☑" : "☐"])}</Text></Pressable>}
            </View>
          )}
          {options && folder !== null && ready && !also && !syncing && <Pressable accessibilityRole="switch" accessibilityState={{ checked: !!backup?.enabled }} hitSlop={8} onPress={toggleBackup}><Text style={st.small}>{backup?.enabled ? "☑ " + tx("Automatic backup: on, every night") : "☐ " + tx("Automatic backup: off")}</Text></Pressable>}
          {!also && (pools.length > 0 || poolable.length >= 2) && <Pressable accessibilityRole="switch" accessibilityState={{ checked: pools.length > 0 }} hitSlop={8} onPress={() => { keepPools(pools.length ? pools.filter((p) => p.length >= 2) : [[]]); setPoolAt(0); }}><Text style={st.small}>{(pools.length ? "☑ " : "☐ ") + tx("Use my clouds as one space")}{pooled ? "  ·  " + tx("{0} free to receive", [fmtBytes(members.reduce((n, c) => n + spaces.spaces[c.name]!.total - spaces.spaces[c.name]!.used, 0))]) : ""}</Text></Pressable>}
          {!also && pools.map((p, i) => (
            <View key={i} style={[ui.row, { gap: 14, flexWrap: "wrap" }]}>
              {poolable.filter((c) => p.includes(c.name) || unjoined.includes(c)).map((c) => <Pressable key={c.name} accessibilityRole="checkbox" accessibilityState={{ checked: p.includes(c.name) }} hitSlop={8} onPress={() => { setPoolAt(i); keepPools(toggleIn(pools, i, c.name)); }}><Text style={st.small}>{(p.includes(c.name) ? "☑ " : "☐ ") + c.name}</Text></Pressable>)}
              {p.length < 2 && <Text style={st.small}>{tx("Tick at least two clouds.")}</Text>}
            </View>
          ))}
          {!also && pools.length > 0 && pools.every((p) => p.length >= 2) && unjoined.length >= 2 && <Pressable accessibilityRole="button" hitSlop={8} onPress={() => { setPoolAt(pools.length); keepPools([...pools, []]); }}><Text style={[st.small, st.under]}>{tx("Add another space")}</Text></Pressable>}
          {count > 0 && <PrivacyNote style={{ color: colors.ink }} />}
        </ScrollView>
        </View>
      )}
      {choosing && to && <Target conns={conns.filter((c) => c.access !== "read" && (choosing === "to" || c.name !== from.conn))} at={choosing === "also" ? also ?? target(conns.filter((c) => c.name !== to.conn), from.conn) ?? to : to} onClose={() => setChoosing(false)}
        onPick={(l) => { if (choosing === "also") setAlso(l); else setSide((s) => ({ ...s, to: l })); setChoosing(false); }} onError={onError} />}
      {sharing && <ShareSheet conn={sharing.conn} items={sharing.items} onClose={() => setSharing(null)} />}
      {searching && <Search onClose={() => setSearching(false)} onOpen={(x) => {
        setSearching(false);
        setSide((s) => ({ ...s, from: { conn: x.connection, path: x.dir ? x.path : parent(x.path) } }));
      }} />}
      {history && <History onClose={() => setHistory(false)} onError={onError} />}
      {clash && <SameNames names={clash.names} forGood={targets.some((l) => !connOf(l.conn)?.trash)} onCancel={() => setClash(null)}
        onStart={(each, all) => { setClash(null); move({ ...clash.options, each, conflict: all }); }} />}
      {drag && count > 0 && (
        <Animated.View pointerEvents="none" style={[st.ghost, { transform: ghost.getTranslateTransform() }]}>
          <Text style={st.ghostText} numberOfLines={1}>{count === 1 ? picked[0].name : tx("{0} items", [count])}</Text>
        </Animated.View>
      )}
    </View>
  );
}

const st = StyleSheet.create({
  runs: { padding: 16, gap: 14 },
  runTitle: { color: colors.ink, fontSize: 20, lineHeight: 25, fontWeight: "800", letterSpacing: -0.2 },
  pct: { color: colors.ink, fontSize: 18, fontWeight: "800" },
  finName: { flex: 1, color: colors.ink, fontSize: 15, fontWeight: "600" },
  sideRow: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", gap: 12, paddingHorizontal: 16 },
  sideLabel: { color: colors.ink, fontSize: 15, fontWeight: "500" },
  source: { backgroundColor: colors.card, paddingTop: 14, paddingBottom: 8, gap: 8 },
  head: { flexDirection: "row", alignItems: "center", gap: 10, paddingHorizontal: 16, paddingTop: 4 },
  fill: { backgroundColor: colors.card },
  orders: { flexDirection: "row", flexWrap: "wrap", gap: 18, paddingHorizontal: 16, paddingVertical: 8 },
  sourceEnd: { paddingHorizontal: 16, paddingTop: 8, paddingBottom: 16, gap: 12 },
  entry: { flex: 1, flexDirection: "row", alignItems: "center", gap: 12, minHeight: 44 },
  size: { color: colors.muted, fontSize: 13 },
  down: { color: colors.muted, fontSize: 19, paddingHorizontal: 4 },
  check: { width: 22, height: 22, borderRadius: 6, borderWidth: 1.5, borderColor: colors.field, alignItems: "center", justifyContent: "center" },
  checkOn: { backgroundColor: colors.sun, borderColor: colors.sun },
  checkMark: { color: colors.bg, fontWeight: "800", fontSize: 14, lineHeight: 18 },
  seam: { flexDirection: "row", justifyContent: "center", height: 62, marginVertical: -31, paddingHorizontal: 12, zIndex: 1 },
  move: { flexShrink: 1, height: 62, borderRadius: 31, borderWidth: 5, borderColor: colors.bg, paddingHorizontal: 30, paddingVertical: 0 },
  clear: { width: 62, height: 62, marginLeft: -5, borderRadius: 31, borderWidth: 5, borderColor: colors.bg, backgroundColor: colors.soft, alignItems: "center", justifyContent: "center" },
  clearMark: { color: colors.ink, fontSize: 18, fontWeight: "700" },
  over: { borderWidth: 3, borderColor: colors.sun },
  ghost: { position: "absolute", left: 0, top: 0, width: 140, backgroundColor: colors.sun, borderRadius: 10, padding: 10 },
  ghostText: { color: colors.bg, fontWeight: "700", textAlign: "center" },
  targetBox: { backgroundColor: colors.blue, flexShrink: 0 },
  target: { paddingHorizontal: 16, paddingTop: 12, paddingBottom: 14, gap: 8 },
  toName: { color: colors.ink, fontSize: 18, fontWeight: "700" },
  small: { color: colors.ink, fontSize: 13, lineHeight: 18 },
  under: { textDecorationLine: "underline" },
  share: { backgroundColor: colors.sun, borderRadius: 14, paddingHorizontal: 10, paddingVertical: 5 },
  shareText: { color: colors.bg, fontWeight: "700", fontSize: 13 },
  link: { color: colors.ink, fontSize: 15, fontWeight: "600", textDecorationLine: "underline" },
  sheetHead: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", paddingHorizontal: 16, paddingTop: 18, paddingBottom: 10 },
  msgBlue: { color: colors.ink, paddingHorizontal: 16, paddingVertical: 12 },
  empty: { flex: 1, justifyContent: "center", alignItems: "flex-start", gap: 14, padding: 24 },
  emptyText: { color: colors.ink, fontSize: 22, lineHeight: 28, fontWeight: "700", maxWidth: 300 },
});
