import { tx } from "../i18n";
import { useCallback, useEffect, useState } from "react";
import { Alert, Pressable, RefreshControl, ScrollView, StyleSheet, Text, View } from "react-native";
import * as WebBrowser from "expo-web-browser";
import { api, can, connLabel, fmtBytes, signInKind, type Connection, type Role } from "../api";
import { Tile } from "../browse";
import AddCloud from "./AddCloud";
import OneSpaces from "../OneSpace";
import { useLive } from "../live";
import { inOrder, SiteLink, useCloudOrder, useCloudTerms, useSpaces } from "../extras";
import { Badge, Button, Card, colors, H2, Muted, Notice, refreshColors } from "../ui";

const providers = [
  { id: "microsoft", label: "Microsoft OneDrive", kind: "onedrive_oauth", base: "OneDrive", key: "microsoft_sign_in" },
  { id: "google", label: "Google Drive", kind: "gdrive_oauth", base: "Google Drive", key: "google_sign_in" },
  { id: "google_photos", label: "Google Photos", kind: "gphotos_oauth", base: "Google Photos", key: "google_sign_in" },
  { id: "dropbox", label: "Dropbox", kind: "dropbox_oauth", base: "Dropbox", key: "dropbox_sign_in" },
  { id: "box", label: "Box", kind: "box_oauth", base: "Box", key: "box_sign_in" },
  { id: "yandex", label: "Yandex Disk", kind: "webdav_login", base: "Yandex Disk", key: "yandex_sign_in" },
] as const;

// "Clouds": the accounts connected to FlingSync. Signing in to a cloud
// happens in the system browser (providers refuse sign-in inside apps); the
// new connection appears here as soon as the server has it.
export default function Clouds({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [list, setList] = useState<Connection[] | null>(null);
  const [enabled, setEnabled] = useState<Record<string, boolean>>({});
  const [notice, setNotice] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const operate = can.operate(role);
  const [adding, setAdding] = useState(false);
  const { order, move } = useCloudOrder();
  const { askTerms, termsDialog } = useCloudTerms(onError);
  const { spaces } = useSpaces((list ?? []).map((c) => c.name), fmtBytes);

  const load = useCallback(() => api.connections().then((r) => {
    setList(r.connections.filter((c) => c.kind !== "encryption_key"));
    setEnabled({ microsoft_sign_in: r.microsoft_sign_in, google_sign_in: r.google_sign_in, dropbox_sign_in: !!r.dropbox_sign_in, box_sign_in: !!r.box_sign_in, yandex_sign_in: !!r.yandex_sign_in });
  }, onError), [onError]);
  useEffect(() => { load(); }, [load]);
  useLive(["connections"], load);

  const open = async (url: string) => {
    await WebBrowser.openBrowserAsync(url);
    load();
  };
  const signIn = async (p: (typeof providers)[number]) => {
    const taken = new Set(list?.map((c) => c.name));
    let name: string = p.base;
    for (let i = 2; taken.has(name); i++) name = `${p.base} ${i}`;
    try {
      const { url } = await api.startSignIn(name, p.id);
      setNotice(tx("Sign in to {0} in the browser. \"{1}\" appears here when you're done.", [p.label, name]));
      await open(url);
    } catch (e) { onError(e); }
  };
  // each cloud has its own terms to read and accept first
  const connect = (p: (typeof providers)[number]) => askTerms(p.label, () => signIn(p));
  const remove = (c: Connection) => Alert.alert(tx("Remove \"{0}\"?", [c.name]), tx("Your files in the cloud won't be deleted."), [
    { text: tx("Cancel"), style: "cancel" },
    { text: tx("Remove"), style: "destructive", onPress: () => api.deleteConnection(c.name).then(load, onError) },
  ]);

  return (
    <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }} refreshControl={<RefreshControl refreshing={refreshing} onRefresh={async () => { setRefreshing(true); await load(); setRefreshing(false); }} {...refreshColors} />}>
      <OneSpaces conns={list ?? []} onError={onError} />
      <Notice text={notice} />
      <Card>
        <H2>{tx("My clouds")}</H2>
        {list?.length === 0 && <Muted>{tx("No clouds connected yet.")}</Muted>}
        {inOrder(list ?? [], order).map((c, i, all) => {
          const about = [!c.name.startsWith(connLabel(c)) && connLabel(c), c.access === "read" && tx("view only")].filter(Boolean).join(" · ");
          return (
            <View key={c.name} style={st.cloud}>
              <Tile conn={c} size={44} />
              <View style={{ flex: 1, gap: 4 }}>
                <Text style={st.name}>{c.name}</Text>
                {about ? <Muted style={{ fontSize: 13 }}>{about}</Muted> : null}
                {spaces[c.name] ? <Muted style={{ fontSize: 13 }}>{spaces[c.name]!.text}</Muted> : null}
                <SiteLink conn={c} />
                {all.length > 1 && <View style={{ flexDirection: "row", gap: 8 }}>
                  <Button small kind="secondary" title="←" disabled={i === 0} onPress={() => move(all.map((x) => x.name), c.name, -1)} />
                  <Button small kind="secondary" title="→" disabled={i === all.length - 1} onPress={() => move(all.map((x) => x.name), c.name, 1)} />
                </View>}
                <Badge text={c.health === "reauth" ? tx("sign in again") : c.health === "error" ? "error" : "connected"} tone={c.health === "reauth" ? "warn" : c.health === "error" ? "error" : "ok"} />
              </View>
              <View style={{ gap: 6 }}>
                {operate && (c.kind in signInKind || !!c.meta?.signin) && <Button small kind="secondary" title={tx("Reconnect")} onPress={() => api.reconnect(c.name).then((r) => open(r.url), onError)} />}
                {can.manage(role) && <Button small kind="danger" title={tx("Remove")} onPress={() => remove(c)} />}
              </View>
            </View>
          );
        })}
      </Card>
      {operate && (
        <Card>
          <H2>{tx("Connect a cloud")}</H2>
          <Muted>{tx("Sign in with your account and grant access. We never see your password, and you can revoke access at any time.")}</Muted>
          {providers.map((p) => {
            const have = !!list?.some((c) => p.id === "yandex" ? c.meta?.signin === "yandex" : c.kind === p.kind); // no second "Connect" for it
            return (
              <Pressable key={p.id} accessibilityRole="button" disabled={have || !enabled[p.key]} onPress={() => connect(p)} style={({ pressed }) => [st.provider, !have && !enabled[p.key] && { opacity: 0.5 }, pressed && { borderColor: colors.sun }]}>
                <Tile conn={{ kind: p.kind, meta: p.id === "yandex" ? { service: "yandex" } : {} }} size={36} />
                <Text style={st.name}>{p.label}</Text>
                <Text style={[st.soon, have && { color: colors.ok }]}>{have ? tx("Connected ✓") : enabled[p.key] ? tx("Connect ›") : tx("Not available")}</Text>
              </Pressable>
            );
          })}
          {can.manage(role) && <Button kind="secondary" title={tx("Other services (Nextcloud, S3, FTP…)")} onPress={() => setAdding(true)} />}
        </Card>
      )}
      {termsDialog}
      {adding && <AddCloud taken={(list ?? []).map((c) => c.name)} onClose={() => setAdding(false)} onAdded={(n) => { setAdding(false); setNotice(tx("\"{0}\" is connected.", [n])); load(); }} />}
    </ScrollView>
  );
}

const st = StyleSheet.create({
  cloud: { flexDirection: "row", gap: 10, alignItems: "center", borderTopWidth: 1, borderTopColor: colors.line, paddingTop: 12 },
  name: { fontSize: 16, fontWeight: "700", color: colors.ink, flexShrink: 1 },
  provider: { flexDirection: "row", alignItems: "center", gap: 10, borderWidth: 1, borderColor: colors.line, borderRadius: 12, padding: 9, paddingRight: 14 },
  soon: { marginLeft: "auto", color: colors.muted, fontSize: 14 },
});
