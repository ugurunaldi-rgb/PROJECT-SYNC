import { tx } from "../i18n";
import * as SecureStore from "expo-secure-store";
import { useCallback, useEffect, useState } from "react";
import { Alert, Pressable, RefreshControl, ScrollView, StyleSheet, Text, View } from "react-native";
import * as WebBrowser from "expo-web-browser";
import { api, can, connLabel, signInKind, type Connection, type Role } from "../api";
import { Tile } from "../browse";
import AddCloud from "./AddCloud";
import { useLive } from "../live";
import { Badge, Button, Card, colors, H2, Muted, Notice, refreshColors } from "../ui";

const providers = [
  { id: "microsoft", label: "Microsoft OneDrive", kind: "onedrive_oauth", base: "OneDrive", key: "microsoft_sign_in" },
  { id: "google", label: "Google Drive", kind: "gdrive_oauth", base: "Google Drive", key: "google_sign_in" },
  { id: "dropbox", label: "Dropbox", kind: "dropbox_oauth", base: "Dropbox", key: "dropbox_sign_in" },
  { id: "box", label: "Box", kind: "box_oauth", base: "Box", key: "box_sign_in" },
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
  const [agreed, setAgreed] = useState(false);
  useEffect(() => { SecureStore.getItemAsync("terms").then((v) => setAgreed(v === "1")); }, []);
  const agree = () => { setAgreed(!agreed); SecureStore.setItemAsync("terms", agreed ? "" : "1").catch(onError); };

  const load = useCallback(() => api.connections().then((r) => {
    setList(r.connections.filter((c) => c.kind !== "encryption_key"));
    setEnabled({ microsoft_sign_in: r.microsoft_sign_in, google_sign_in: r.google_sign_in, dropbox_sign_in: !!r.dropbox_sign_in, box_sign_in: !!r.box_sign_in });
  }, onError), [onError]);
  useEffect(() => { load(); }, [load]);
  useLive(["connections"], load);

  const open = async (url: string) => {
    await WebBrowser.openBrowserAsync(url);
    load();
  };
  const connect = async (p: (typeof providers)[number]) => {
    const taken = new Set(list?.map((c) => c.name));
    let name: string = p.base;
    for (let i = 2; taken.has(name); i++) name = `${p.base} ${i}`;
    try {
      const { url } = await api.startSignIn(name, p.id);
      setNotice(tx("Sign in to {0} in the browser. \"{1}\" appears here when you're done.", [p.label, name]));
      await open(url);
    } catch (e) { onError(e); }
  };
  const remove = (c: Connection) => Alert.alert(tx("Remove \"{0}\"?", [c.name]), tx("Your files in the cloud won't be deleted."), [
    { text: tx("Cancel"), style: "cancel" },
    { text: tx("Remove"), style: "destructive", onPress: () => api.deleteConnection(c.name).then(load, onError) },
  ]);

  return (
    <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }} refreshControl={<RefreshControl refreshing={refreshing} onRefresh={async () => { setRefreshing(true); await load(); setRefreshing(false); }} {...refreshColors} />}>
      <Notice text={notice} />
      <Card>
        <H2>{tx("My clouds")}</H2>
        {list?.length === 0 && <Muted>{tx("No clouds connected yet.")}</Muted>}
        {list?.map((c) => {
          const about = [!c.name.startsWith(connLabel(c)) && connLabel(c), c.access === "read" && tx("view only")].filter(Boolean).join(" · ");
          return (
            <View key={c.name} style={st.cloud}>
              <Tile conn={c} size={44} />
              <View style={{ flex: 1, gap: 4 }}>
                <Text style={st.name}>{c.name}</Text>
                {about ? <Muted style={{ fontSize: 13 }}>{about}</Muted> : null}
                <Badge text={c.health === "reauth" ? tx("sign in again") : c.health === "error" ? "error" : "connected"} tone={c.health === "reauth" ? "warn" : c.health === "error" ? "error" : "ok"} />
              </View>
              <View style={{ gap: 6 }}>
                {operate && c.kind in signInKind && <Button small kind="secondary" title={tx("Reconnect")} onPress={() => api.reconnect(c.name).then((r) => open(r.url), onError)} />}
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
          <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: agreed }} onPress={agree} style={{ flexDirection: "row", gap: 10 }}>
            <Text style={st.name}>{agreed ? "☑" : "☐"}</Text>
            <Muted style={{ flex: 1 }}>{tx("I accept: FlingSync is a transfer platform; it does not keep the contents of files, only records such as names, paths and sizes. I am responsible for what I move or delete. Liability for intent and gross negligence, and rights the law does not allow to be waived, are not affected.")}</Muted>
          </Pressable>
          {providers.map((p) => {
            const have = !!list?.some((c) => c.kind === p.kind); // no second "Connect" for it
            return (
              <Pressable key={p.id} accessibilityRole="button" disabled={have || !enabled[p.key] || !agreed} onPress={() => connect(p)} style={({ pressed }) => [st.provider, !have && !enabled[p.key] && { opacity: 0.5 }, pressed && { borderColor: colors.sun }]}>
                <Tile conn={{ kind: p.kind, meta: {} }} size={36} />
                <Text style={st.name}>{p.label}</Text>
                <Text style={[st.soon, have && { color: colors.ok }]}>{have ? tx("Connected ✓") : enabled[p.key] ? tx("Connect ›") : tx("Not available")}</Text>
              </Pressable>
            );
          })}
          {can.manage(role) && <Button kind="secondary" title={tx("Other services (Nextcloud, S3, FTP…)")} onPress={() => setAdding(true)} disabled={!agreed} />}
        </Card>
      )}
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
