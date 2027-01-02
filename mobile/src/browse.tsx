import { tx } from "./i18n";
import { plain } from "./plain";
import { useCallback, useEffect, useRef, useState } from "react";
import { BackHandler, Image, Pressable, ScrollView, StyleSheet, Text, View, type ImageSourcePropType, AppState } from "react-native";
import { api, fmtBytes, services, type Connection, type Entry } from "./api";
import { colors } from "./ui";
import { inOrder, useCloudOrder, useSpaces } from "./extras";

// Choosing a cloud and a folder in it, shared by Files and Syncs.

export interface Loc { conn: string; path: string } // path "" = the cloud's top
export const parent = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
export const topOf = (c: Connection): Loc => ({ conn: c.name, path: c.root ?? "" });

// The entries of one folder; null while they load. error says why there are
// none, so that a cloud that did not open is not shown as an empty folder.
export function useFolder({ conn, path }: Loc, onError: (e: unknown) => void) {
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [error, setError] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const last = useRef(0);
  const load = useCallback(async (quiet = false) => {
    if (!conn) return;
    const id = ++last.current;
    if (!quiet) setEntries(null);
    try {
      const r = await api.browse(conn, path);
      if (id !== last.current) return; // another folder was opened meanwhile
      setEntries(r.entries);
      setError("");
    } catch (e) {
      if (id !== last.current) return;
      onError(e);
      setEntries((x) => (quiet && x ? x : [])); // a failed reload keeps what is there
      setError(plain((e as Error).message));
    }
  }, [conn, path, onError]);
  useEffect(() => { load(); }, [load]);
  // A cloud does not say when something changes in it: ask again while the app is in front.
  useEffect(() => { const id = setInterval(() => { if (AppState.currentState === "active") load(true); }, 15000); return () => clearInterval(id); }, [load]);
  const refresh = async () => { setRefreshing(true); await load(true); setRefreshing(false); };
  return { entries, error, load, refresh, refreshing };
}

const logos: Record<string, ImageSourcePropType> = {
  onedrive_oauth: require("../assets/clouds/onedrive.png"), onedrive_app: require("../assets/clouds/onedrive.png"), gdrive_oauth: require("../assets/clouds/gdrive.png"), gphotos_oauth: require("../assets/clouds/gphotos.png"),
  dropbox_oauth: require("../assets/clouds/dropbox.png"), box_oauth: require("../assets/clouds/box.png"),
  s3_keys: require("../assets/clouds/s3.png"), s3_role: require("../assets/clouds/s3.png"), gcs_service_account: require("../assets/clouds/gcs.png"), azblob_connstr: require("../assets/clouds/azure.png"),
  ftp_login: require("../assets/clouds/ftp.png"), sftp_login: require("../assets/clouds/sftp.png"),
};
const other: ImageSourcePropType = require("../assets/clouds/other.png");

// A cloud's logo on a white tile, as on the website. Services without a
// drawing of their own are a disc with their initials. on: chosen or not, for
// a tile that can be chosen.
export function Tile({ conn, size = 48, on }: { conn?: Pick<Connection, "kind" | "meta">; size?: number; on?: boolean }) {
  const service = services[conn?.meta?.service ?? ""];
  // Google Photos' icon alone says little: its name goes inside the tile, under a smaller icon.
  const worded = conn?.kind === "gphotos_oauth" && size >= 44;
  const mark = size * (worded ? 0.42 : 0.55);
  return (
    <View style={on !== undefined && [st.ring, { borderRadius: size * 0.23 + 3 }, on && { borderColor: colors.sun }]}>
      <View style={[st.tile, { width: size, height: size, borderRadius: size * 0.23 }]}>
        {service ? (
          <View style={[st.disc, { width: mark, height: mark, borderRadius: mark, backgroundColor: service.color }]}>
            <Text allowFontScaling={false} style={{ color: "#fff", fontWeight: "700", fontSize: mark * (service.short.length > 2 ? 0.34 : 0.46) }}>{service.short}</Text>
          </View>
        ) : <Image source={logos[conn?.kind ?? ""] ?? other} style={{ width: mark, height: mark }} />}
        {worded && <Text allowFontScaling={false} style={{ color: colors.bg, fontSize: size * 0.17, lineHeight: size * 0.19, fontWeight: "700", textAlign: "center" }}>{"Google\nPhotos"}</Text>}
      </View>
    </View>
  );
}

export function Tiles({ conns, value, onChange, onAdd, phone, room }: { conns: Connection[]; value: string; onChange: (c: Connection) => void; onAdd?: () => void; phone?: { on: boolean; pick: () => void }; room?: boolean }) {
  const { order } = useCloudOrder(); // the person's own order, the same everywhere
  // Where something is going: what is still free under each cloud that says so.
  const { spaces } = useSpaces(room ? conns.map((c) => c.name) : [], fmtBytes);
  const free = (name: string) => { const s = spaces[name]; return room && s && s.total > 0 ? tx("{0} free", [fmtBytes(Math.max(0, s.total - s.used))]) : ""; };
  // Two clouds with the same logo: only their names tell them apart.
  const named = new Set(conns.map((c) => c.meta?.service ?? c.kind)).size < conns.length;
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ flexGrow: 0 }} contentContainerStyle={[st.tiles, named && { gap: 12 }]}>
      {phone && <Pressable accessibilityRole="button" accessibilityLabel={tx("This phone")} accessibilityState={{ selected: phone.on }} onPress={phone.pick} style={[st.add, phone.on && { borderColor: colors.sun, borderWidth: 3 }]}><Text style={{ fontSize: 22 }}>📱</Text></Pressable>}
      {inOrder(conns, order).map((c) => (
        <Pressable key={c.name} accessibilityRole="button" accessibilityLabel={c.name} accessibilityState={{ selected: c.name === value }} onPress={() => onChange(c)} style={{ alignItems: "center" }}>
          <Tile conn={c} on={c.name === value} />
          {named && <Text numberOfLines={1} ellipsizeMode="middle" style={st.tileName}>{c.name}</Text>}
          {!!free(c.name) && <Text numberOfLines={2} style={[st.tileName, { maxWidth: 84, textAlign: "center" }]}>{free(c.name)}</Text>}
        </Pressable>
      ))}
      {onAdd && <Pressable accessibilityRole="button" accessibilityLabel={tx("Connect a new cloud")} onPress={onAdd} style={st.add}><Text style={st.plus}>+</Text></Pressable>}
    </ScrollView>
  );
}

// Android's back button or swipe. The handler added last is asked first;
// returning false leaves it to the one before, and in the end to Android,
// which closes the app.
export function useBack(fn: () => boolean, deps: unknown[]) {
  useEffect(() => {
    const b = BackHandler.addEventListener("hardwareBackPress", fn);
    return () => b.remove();
  }, deps);
}

export function BackArrow({ onPress }: { onPress: () => void }) {
  return <Pressable accessibilityRole="button" accessibilityLabel={tx("Back one folder")} hitSlop={12} onPress={onPress} style={st.back}><Text style={st.backMark}>←</Text></Pressable>;
}

export function Crumbs({ path, root, onOpen }: { path: string; root: string; onOpen: (p: string) => void }) {
  const segs = path ? path.split("/") : [];
  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ flexGrow: 0 }} contentContainerStyle={st.crumbs}>
      {path !== root && <BackArrow onPress={() => onOpen(parent(path))} />}
      <Pressable hitSlop={8} onPress={() => onOpen(root)}><Text style={st.crumb}>{root ? root.split("/").pop() : tx("Home")}</Text></Pressable>
      {segs.map((n, i) => {
        const p = segs.slice(0, i + 1).join("/");
        return p.length > root.length ? (
          <View key={p} style={{ flexDirection: "row", gap: 6 }}><Text style={st.crumb}>›</Text><Pressable hitSlop={8} onPress={() => onOpen(p)}><Text style={st.crumb}>{n}</Text></Pressable></View>
        ) : null;
      })}
    </ScrollView>
  );
}

export function Glyph({ dir, color = colors.sun }: { dir: boolean; color?: string }) {
  return dir ? <View style={[st.dir, { backgroundColor: color }]}><View style={[st.dirTab, { backgroundColor: color }]} /></View> : <View style={st.file} />;
}

// One folder to open, or the way back up.
export function FolderRow({ name, up, onPress, color }: { name: string; up?: boolean; onPress: () => void; color?: string }) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [st.item, pressed && st.itemPressed]}>
      {up ? <Text style={st.up}>↑</Text> : <Glyph dir color={color} />}
      <Text style={st.itemName} numberOfLines={1}>{name}</Text>
    </Pressable>
  );
}

export const st = StyleSheet.create({
  ring: { borderWidth: 3, borderColor: "transparent" },
  tile: { backgroundColor: "#fff", alignItems: "center", justifyContent: "center" },
  disc: { alignItems: "center", justifyContent: "center" },
  tiles: { gap: 6, paddingHorizontal: 13 },
  tileName: { color: colors.ink, fontSize: 11, marginTop: 2, maxWidth: 64 },
  add: { width: 48, height: 48, margin: 3, borderRadius: 11, borderWidth: 2, borderStyle: "dashed", borderColor: "rgba(255,255,255,.6)", alignItems: "center", justifyContent: "center" },
  plus: { color: colors.ink, fontSize: 24, lineHeight: 28 },
  crumbs: { alignItems: "center", gap: 6, paddingHorizontal: 16 },
  back: { width: 36, height: 36, borderRadius: 18, alignItems: "center", justifyContent: "center", backgroundColor: "rgba(255,255,255,.14)", marginRight: 4 },
  backMark: { color: colors.ink, fontSize: 20 },
  crumb: { color: colors.ink, fontSize: 15, opacity: 0.85 },
  dir: { width: 21, height: 16, borderRadius: 3, marginTop: 3 },
  dirTab: { position: "absolute", left: 0, top: -3, width: 9, height: 6, borderTopLeftRadius: 2, borderTopRightRadius: 2 },
  file: { width: 15, height: 19, borderRadius: 3, marginHorizontal: 3, backgroundColor: "#c9d5ff" },
  up: { color: colors.ink, fontSize: 17, width: 21, textAlign: "center" },
  item: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 48, marginHorizontal: 8, paddingHorizontal: 8, borderRadius: 10, borderWidth: 2, borderColor: "transparent" },
  itemPressed: { backgroundColor: "rgba(255,255,255,.1)" },
  itemOn: { backgroundColor: "rgba(255,255,255,.16)", borderColor: colors.sun },
  itemName: { flex: 1, fontSize: 16, fontWeight: "500", color: colors.ink },
});
