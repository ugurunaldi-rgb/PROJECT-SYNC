import { useEffect, useMemo, useRef, useState } from "react";
import { Alert, FlatList, Image, Modal, Pressable, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, authHeaders, fmtBytes, type Connection, type Entry } from "../api";
import { Tile, type Loc } from "../browse";
import { locale, tx } from "../i18n";
import { Button, colors, ErrorText, H2, Muted, s as ui } from "../ui";
import { thumb, useLook, ViewMenu } from "../view";
import { Target } from "./Files";

// Gathering photos: look in the other clouds, tick the pictures or whole
// folders wanted, and send them to one folder. Nothing is moved or deleted.

interface Photo extends Entry { conn: string }
type Row = { key: string; folder: string; photos: Photo[] } | { key: string; photo: Photo };
const keyOf = (p: Photo) => `${p.conn}\u0000${p.path}`;
const folderOf = (p: Photo) => [p.conn, ...p.path.split("/").slice(0, -1)].join(" › ");

export default function Gather({ conns, onClose, onError }: { conns: Connection[]; onClose: () => void; onError: (e: unknown) => void }) {
  const writable = conns.filter((c) => c.access !== "read");
  const [to, setTo] = useState<Loc>({ conn: writable[0]!.name, path: [writable[0]!.root, tx("Photos")].filter(Boolean).join("/") });
  const [choosing, setChoosing] = useState(false);
  const [chosen, setChosen] = useState(false); // the suggested "Photos" folder may not exist yet
  const [from, setFrom] = useState(""); // "" = every cloud
  const [found, setFound] = useState<Photo[] | null>(null);
  const [waiting, setWaiting] = useState<string[]>([]);
  const [notes, setNotes] = useState({ already: 0, more: [] as string[], failed: [] as string[] });
  const [ticked, setTicked] = useState<Set<string>>(new Set());
  const [sending, setSending] = useState(false);
  const look = useLook();
  const run = useRef(0);
  useEffect(() => () => { run.current++; }, []);

  // Each cloud answers on its own, so what is found shows as it arrives.
  const search = () => {
    const id = ++run.current;
    const clouds = conns.map((c) => c.name).filter((n) => n !== to.conn && (!from || n === from));
    setFound([]);
    setTicked(new Set());
    setNotes({ already: 0, more: [], failed: [] });
    setWaiting(clouds);
    for (const cloud of clouds) {
      api.photos(to.conn, to.path, cloud).then((r) => {
        if (id !== run.current) return;
        const got = r.sources.filter((s) => s.connection === cloud).flatMap((s) => s.items.map((e) => ({ ...e, conn: cloud })));
        setFound((x) => [...(x ?? []), ...got]);
        setNotes((n) => ({ already: n.already + r.already, more: [...n.more, ...r.more.filter((c) => c === cloud)], failed: [...n.failed, ...r.failed.filter((c) => c === cloud)] }));
      }, (e) => {
        if (id !== run.current) return;
        setNotes((n) => ({ ...n, failed: [...n.failed, cloud] }));
        onError(e);
      }).finally(() => { if (id === run.current) setWaiting((w) => w.filter((c) => c !== cloud)); });
    }
  };
  const reset = () => { run.current++; setFound(null); setWaiting([]); setTicked(new Set()); };

  const rows = useMemo<Row[]>(() => {
    const by = new Map<string, Photo[]>();
    for (const p of found ?? []) by.set(folderOf(p), [...(by.get(folderOf(p)) ?? []), p]);
    return [...by].sort(([a], [b]) => a.localeCompare(b)).flatMap(([folder, photos]) =>
      [{ key: folder, folder, photos } as Row, ...photos.map((photo) => ({ key: keyOf(photo), photo }))]);
  }, [found]);
  const set = (keys: string[], on: boolean) => setTicked((x) => {
    const n = new Set(x);
    for (const k of keys) if (on) n.add(k); else n.delete(k);
    return n;
  });
  const picked = (found ?? []).filter((p) => ticked.has(keyOf(p)));

  const send = async () => {
    setSending(true);
    const sent = new Set<string>();
    try {
      for (const cloud of new Set(picked.map((p) => p.conn))) {
        const mine = picked.filter((p) => p.conn === cloud);
        for (let i = 0; i < mine.length; i += 1000) {
          const part = mine.slice(i, i + 1000);
          await api.startTransfer(cloud, part.map((p) => ({ path: p.path, dir: false })), to.conn, to.path);
          part.forEach((p) => sent.add(keyOf(p)));
        }
      }
      Alert.alert(tx("Copying"), tx("The progress shows on the Files screen."));
    } catch (e) { onError(e); }
    setFound((x) => x && x.filter((p) => !sent.has(keyOf(p))));
    set([...sent], false);
    setSending(false);
  };

  const box = (on: boolean, label: string, press: () => void) => (
    <Pressable accessibilityRole="checkbox" accessibilityLabel={label} accessibilityState={{ checked: on }} hitSlop={14} onPress={press} style={[st.check, on && st.checkOn]}>
      {on && <Text style={st.mark}>✓</Text>}
    </Pressable>
  );
  const chip = (name: string, label: string) => <Button key={name} small kind={from === name ? "primary" : "secondary"} title={label} onPress={() => { setFrom(name); reset(); }} />;

  return (
    <Modal animationType="slide" backdropColor={colors.bg} onRequestClose={onClose}>
      <SafeAreaView style={{ flex: 1, padding: 16, gap: 10 }}>
        <View style={[ui.row, { justifyContent: "space-between" }]}>
          <H2>{tx("Gather my photos")}</H2>
          <Pressable accessibilityRole="button" hitSlop={12} onPress={onClose}><Text style={st.link}>{tx("Close")}</Text></Pressable>
        </View>
        <Muted>{tx("Look in")}</Muted>
        <View style={st.chips}>{chip("", tx("All clouds"))}{conns.filter((c) => c.name !== to.conn).map((c) => chip(c.name, c.name))}</View>
        <Pressable accessibilityRole="button" style={st.to} onPress={() => setChoosing(true)}>
          <Tile conn={conns.find((c) => c.name === to.conn)} size={32} />
          <View style={{ flex: 1 }}>
            <Text style={st.text} numberOfLines={2}>{[to.conn, ...to.path.split("/")].filter(Boolean).join(" › ")}</Text>
            <Text style={st.small}>{tx("To here")}</Text>
          </View>
          <Text style={st.link}>{tx("Change")}</Text>
        </Pressable>
        <Button title={tx("Look")} onPress={search} busy={waiting.length > 0} />
        {waiting.length > 0 && <Muted>{tx("Still looking in {0}…", [waiting.join(", ")])}</Muted>}
        {found?.length === 0 && waiting.length === 0 && <Muted>{tx("No new photos to copy.")}</Muted>}
        {!!notes.already && <Muted>{tx("{0} are already there or repeated, so they are skipped.", [notes.already])}</Muted>}
        {!!notes.more.length && <Muted>{tx("Not everything in {0} was looked at.", [notes.more.join(", ")])}</Muted>}
        {!!notes.failed.length && <ErrorText text={tx("Could not search in {0}.", [notes.failed.join(", ")])} />}
        {!!found?.length && <ViewMenu look={look} />}
        <FlatList style={{ flex: 1 }} data={rows} extraData={[ticked, look]} keyExtractor={(r) => r.key}
          renderItem={({ item }) => {
            if ("folder" in item) {
              const keys = item.photos.map(keyOf), all = keys.every((k) => ticked.has(k));
              return (
                <View style={[st.row, st.folder]}>
                  {box(all, tx("Tick {0}", [item.folder]), () => set(keys, !all))}
                  <Text style={[st.text, { flex: 1, fontWeight: "700" }]}>{item.folder}</Text>
                  <Text style={st.small}>{tx("{0} photos and videos", [item.photos.length])} · {fmtBytes(item.photos.reduce((n, p) => n + Math.max(p.size, 0), 0))}</Text>
                </View>
              );
            }
            const p = item.photo, on = ticked.has(keyOf(p)), size = thumb[look];
            return (
              <Pressable style={st.row} onPress={() => set([keyOf(p)], !on)}>
                {box(on, tx("Tick {0}", [p.name]), () => set([keyOf(p)], !on))}
                {look === "small" ? null : /\.(jpe?g|png|gif)$/i.test(p.name) && p.size <= 12 * 1024 * 1024
                  ? <Image source={{ uri: api.thumbURL(p.conn, p.path), headers: authHeaders() }} style={{ width: size, height: size, borderRadius: 6, backgroundColor: "rgba(255,255,255,.08)" }} />
                  : <View style={{ width: size, height: size, borderRadius: 6, backgroundColor: "rgba(255,255,255,.08)" }} />}
                <View style={{ flex: 1 }}>
                  <Text style={st.text} numberOfLines={look === "small" ? 1 : 2}>{p.name}</Text>
                  {look === "detail" && !!p.modified && <Text style={st.small}>{new Date(p.modified).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })}</Text>}
                </View>
                <Text style={st.small}>{p.size >= 0 ? fmtBytes(p.size) : ""}</Text>
              </Pressable>
            );
          }} />
        {picked.length > 0 && <Button title={`${tx("Copy")} · ${tx("{0} photos and videos", [picked.length])} · ${fmtBytes(picked.reduce((n, p) => n + Math.max(p.size, 0), 0))}`} onPress={send} busy={sending} />}
        {choosing && <Target conns={writable} at={chosen ? to : { conn: to.conn, path: writable.find((c) => c.name === to.conn)?.root ?? "" }} onClose={() => setChoosing(false)} onPick={(l) => { setTo(l); setChosen(true); setChoosing(false); reset(); }} onError={onError} />}
      </SafeAreaView>
    </Modal>
  );
}

const st = StyleSheet.create({
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  to: { flexDirection: "row", alignItems: "center", gap: 10, borderWidth: 1, borderColor: colors.field, borderRadius: 12, padding: 10 },
  row: { flexDirection: "row", alignItems: "center", gap: 10, paddingVertical: 8 },
  folder: { borderBottomWidth: 1, borderColor: colors.field, marginTop: 8 },
  text: { color: colors.ink, fontSize: 15 },
  small: { color: colors.muted, fontSize: 13 },
  link: { color: colors.ink, textDecorationLine: "underline", fontSize: 15 },
  check: { width: 22, height: 22, borderRadius: 6, borderWidth: 1.5, borderColor: colors.field, alignItems: "center", justifyContent: "center" },
  checkOn: { backgroundColor: colors.sun, borderColor: colors.sun },
  mark: { color: colors.bg, fontWeight: "800", fontSize: 14, lineHeight: 18 },
});
