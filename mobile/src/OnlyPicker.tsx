import { useState } from "react";
import { ActivityIndicator, FlatList, Modal, Pressable, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { fmtBytes, type Connection, type Entry } from "./api";
import { Crumbs, FolderRow, Glyph, parent, Tiles, topOf, useFolder, type Loc } from "./browse";
import { SiteLink, useSizes } from "./extras";
import { tx } from "./i18n";
import NewFolder from "./NewFolder";
import { Button, colors, H2, Muted } from "./ui";

type Order = "name" | "new" | "big" | "type";
const orders: [Order, string][] = [["name", "Name"], ["new", "Newest"], ["big", "Largest"], ["type", "Type"]];
const ext = (e: Entry) => (e.dir ? "" : e.name.slice(e.name.lastIndexOf(".") + 1).toLowerCase());

// The folder of one side of a sync, with the same tools as the Files screen:
// clouds, folders and files with sizes, sorting and a new folder. On the source
// side (tick), some folders and files can be chosen; a ticked folder takes all
// that is in it. Paths are kept below the folder they were ticked in.
export default function OnlyPicker({ to, conns, at, only, base, tick, onDone, onClose, onError }: {
  to?: boolean; conns: Connection[]; at: Loc; only: string[]; base: string; tick?: boolean;
  onDone: (at: Loc, only: string[]) => void; onClose: () => void; onError: (e: unknown) => void;
}) {
  const [loc, setLoc] = useState<Loc>(only.length ? { conn: at.conn, path: base } : at);
  const [home, setHome] = useState(only.length ? base : at.path); // what the ticks are below
  const [on, setOn] = useState(new Set(only));
  const [order, setOrder] = useState<Order>("name");
  const [back, setBack] = useState(false);
  const f = useFolder(loc, onError);
  const cur = conns.find((c) => c.name === loc.conn);
  const root = cur?.root ?? "";
  const rel = (p: string) => (home ? p.slice(home.length + 1) : p);
  const inHome = !home || loc.path === home || loc.path.startsWith(home + "/");
  const covered = (p: string) => [...on].some((c) => p.startsWith(c + "/"));
  const name = (a: Entry, b: Entry) => a.name.localeCompare(b.name);
  const by = { name, new: (a: Entry, b: Entry) => (b.modified ?? "").localeCompare(a.modified ?? "") || name(a, b),
    big: (a: Entry, b: Entry) => b.size - a.size || name(a, b), type: (a: Entry, b: Entry) => ext(a).localeCompare(ext(b)) || name(a, b) }[order];
  const shown = [...(f.entries ?? [])].sort((a, b) => Number(b.dir) - Number(a.dir) || (back ? by(b, a) : by(a, b)));
  const sizes = useSizes(loc.conn, shown.filter((e) => e.dir && e.size <= 0).map((e) => e.path));
  // Opening a folder while nothing is ticked moves the chosen folder there.
  const open = (path: string) => {
    setLoc({ conn: loc.conn, path });
    if (!on.size) setHome(path);
    // Going above the folder of the ticks: they are kept, read from the higher folder.
    else if (path !== home && (!path || home.startsWith(path + "/"))) {
      const under = path ? home.slice(path.length + 1) : home;
      setOn(new Set([...on].map((c) => under + "/" + c)));
      setHome(path);
    }
  };
  const toggle = (p: string) => setOn((s) => {
    const n = new Set(s);
    if (!n.delete(p)) { for (const c of n) if (c.startsWith(p + "/")) n.delete(c); n.add(p); }
    return n;
  });
  const here = shown.map((e) => rel(e.path));
  const all = here.length > 0 && here.every((p) => on.has(p) || covered(p));
  const toggleAll = () => setOn((s) => {
    const n = new Set(s);
    for (const p of here) if (all) n.delete(p); else if (![...n].some((c) => p.startsWith(c + "/"))) { for (const c of n) if (c.startsWith(p + "/")) n.delete(c); n.add(p); }
    return n;
  });
  const goBack = () => (loc.path !== root ? open(parent(loc.path)) : onClose());
  const done = () => onDone({ conn: loc.conn, path: on.size ? home : loc.path }, [...on]);
  return (
    <Modal animationType="slide" onRequestClose={goBack}>
      <SafeAreaView style={{ flex: 1, backgroundColor: to ? colors.blue : colors.card, paddingVertical: 12, gap: 8 }}>
        <View style={st.head}>
          <H2>{to ? tx("To here") : tx("From here")}</H2>
          <Pressable accessibilityRole="button" hitSlop={12} onPress={onClose}><Text style={st.link}>{tx("Cancel")}</Text></Pressable>
        </View>
        <Tiles room={to} conns={conns} value={loc.conn} onChange={(c) => { setOn(new Set()); setLoc(topOf(c)); setHome(topOf(c).path); }} />
        <View style={st.head}><Text style={st.cloud}>{loc.conn}</Text><SiteLink conn={cur} /></View>
        <Crumbs path={loc.path} root={root} onOpen={open} />
        {cur?.trash && cur.access !== "read" && <View style={{ paddingHorizontal: 16 }}><NewFolder key={`${loc.conn}/${loc.path}`} conn={loc.conn} path={loc.path} onDone={() => f.load(true)} /></View>}
        {tick && shown.length > 0 && inHome && <Pressable accessibilityRole="button" hitSlop={8} style={{ paddingHorizontal: 16 }} onPress={toggleAll}><Text style={st.link}>{all ? tx("Clear these") : tx("Select all")}</Text></Pressable>}
        {shown.length > 1 && (
          <View style={st.orders}>
            {orders.map(([v, l]) => (
              <Pressable key={v} accessibilityRole="radio" accessibilityState={{ checked: order === v }} hitSlop={8} onPress={() => { setBack(v === order && !back); setOrder(v); }}>
                <Text style={[st.order, order === v && { color: colors.sun }]}>{tx(l)}{order === v ? (back ? " ↑" : " ↓") : ""}</Text>
              </Pressable>
            ))}
          </View>
        )}
        <FlatList removeClippedSubviews={false} style={{ flex: 1 }} data={shown} keyExtractor={(e) => e.path} extraData={[on, sizes]}
          ListHeaderComponent={loc.path !== root ? <FolderRow up name={tx("Parent folder")} onPress={() => open(parent(loc.path))} /> : undefined}
          ListEmptyComponent={f.entries === null ? <ActivityIndicator color={colors.sun} style={{ margin: 24 }} /> : <Muted style={{ padding: 16 }}>{f.error || tx("Empty folder")}</Muted>}
          renderItem={({ item: e }) => {
            const p = rel(e.path), inside = inHome && covered(p), ticked = inside || (inHome && on.has(p));
            return (
              <View style={st.row}>
                {tick && <Pressable accessibilityRole="checkbox" accessibilityLabel={tx("Tick {0}", [e.name])} accessibilityState={{ checked: ticked, disabled: inside || !inHome }} disabled={inside || !inHome} hitSlop={12} onPress={() => toggle(p)}><Text style={[st.box, (inside || !inHome) && { color: colors.muted }]}>{ticked ? "☑" : "☐"}</Text></Pressable>}
                <Pressable accessibilityRole="button" style={st.entry} onPress={() => (e.dir ? open(e.path) : tick && inHome && !inside && toggle(p))}>
                  <Glyph dir={e.dir} />
                  <Text style={st.name} numberOfLines={2}>{e.name}</Text>
                  <Text style={st.size}>{e.dir && e.size <= 0 ? sizes.text(e.path, fmtBytes) : e.size > 0 ? fmtBytes(e.size) : ""}</Text>
                </Pressable>
              </View>
            );
          }} />
        <View style={{ paddingHorizontal: 16, gap: 8 }}>
          {tick && <Muted>{on.size ? tx("Only {0} chosen items in {1}", [on.size, home || tx("Home")]) : tx("Everything in this folder is included. Tick to choose only some.")}</Muted>}
          <Button title={on.size ? tx("Choose {0} items", [on.size]) : tx("Choose this folder")} onPress={done} />
        </View>
      </SafeAreaView>
    </Modal>
  );
}

const st = StyleSheet.create({
  head: { flexDirection: "row", justifyContent: "space-between", alignItems: "center", paddingHorizontal: 16 },
  cloud: { color: colors.ink, fontSize: 20, fontWeight: "800", flexShrink: 1 },
  link: { color: colors.ink, fontSize: 15, fontWeight: "600", textDecorationLine: "underline" },
  orders: { flexDirection: "row", gap: 18, paddingHorizontal: 16, paddingVertical: 4 },
  order: { color: colors.muted, fontSize: 14, fontWeight: "600" },
  row: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 48, paddingHorizontal: 16 },
  box: { color: colors.ink, fontSize: 22 },
  entry: { flex: 1, flexDirection: "row", alignItems: "center", gap: 10 },
  name: { flex: 1, color: colors.ink, fontSize: 16 },
  size: { color: colors.muted, fontSize: 13 },
});
