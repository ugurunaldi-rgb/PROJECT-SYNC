import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from "react-native";
import { StatusBar } from "expo-status-bar";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { api, loadSession, Unauthorized, type Me } from "./src/api";
import { startLive, stopLive, useLive } from "./src/live";
import { colors } from "./src/ui";
import { SignIn, TwoStep } from "./src/screens/Auth";
import Files from "./src/screens/Files";
import Clouds from "./src/screens/Clouds";
import Syncs from "./src/screens/Syncs";
import Account from "./src/screens/Account";

type Tab = "files" | "clouds" | "syncs" | "account";
const tabs: [Tab, string, string][] = [["files", "📂", "Files"], ["clouds", "☁️", "Clouds"], ["syncs", "🔄", "Syncs"], ["account", "👤", "Account"]];

function Main() {
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = starting
  const [tab, setTab] = useState<Tab>("files");
  const [error, setError] = useState("");

  useEffect(() => {
    loadSession().then(({ token }) => (token ? api.me().then(setMe, () => setMe(null)) : setMe(null)));
  }, []);
  useEffect(() => {
    if (me?.mfa_ok) startLive(); else stopLive();
    return stopLive;
  }, [me?.mfa_ok]);
  useLive(["org", "users"], () => { if (me?.mfa_ok) api.me().then(setMe, () => undefined); });

  const onError = useCallback((e: unknown) => {
    if (e instanceof Unauthorized) { api.forget(); setMe(null); return; }
    setError((e as Error).message);
  }, []);
  useEffect(() => {
    if (!error) return;
    const t = setTimeout(() => setError(""), 6000);
    return () => clearTimeout(t);
  }, [error]);

  if (me === undefined) return <ActivityIndicator style={{ flex: 1 }} color={colors.brand} />;
  if (me === null) return <SignIn onDone={setMe} />;
  if (!me.mfa_ok) return <TwoStep me={me} onDone={setMe} onCancel={() => api.logout().then(() => setMe(null))} />;

  return (
    <View style={{ flex: 1 }}>
      <View style={st.top}>
        <Text style={st.mark}>⇄</Text>
        <Text style={st.brand}>PROJECT SYNC</Text>
      </View>
      {error ? <Pressable onPress={() => setError("")}><Text style={st.error}>{error}</Text></Pressable> : null}
      <View style={{ flex: 1 }}>
        {tab === "files" && <Files role={me.role} onError={onError} />}
        {tab === "clouds" && <Clouds role={me.role} onError={onError} />}
        {tab === "syncs" && <Syncs role={me.role} onError={onError} />}
        {tab === "account" && <Account me={me} onSignedOut={() => setMe(null)} onError={onError} />}
      </View>
      <View style={st.tabs}>
        {tabs.map(([t, icon, label]) => (
          <Pressable key={t} accessibilityRole="tab" accessibilityState={{ selected: tab === t }} onPress={() => setTab(t)} style={st.tab}>
            <Text style={st.tabIcon}>{icon}</Text>
            <Text style={[st.tabLabel, tab === t && st.tabOn]}>{label}</Text>
          </Pressable>
        ))}
      </View>
    </View>
  );
}

export default function App() {
  return (
    <SafeAreaProvider>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }} edges={["top", "bottom"]}>
        <StatusBar style="dark" />
        <Main />
      </SafeAreaView>
    </SafeAreaProvider>
  );
}

const st = StyleSheet.create({
  top: { flexDirection: "row", alignItems: "center", gap: 8, paddingHorizontal: 16, paddingVertical: 10, backgroundColor: "#fff", borderBottomWidth: 1, borderBottomColor: colors.line },
  mark: { color: "#fff", backgroundColor: colors.brand, width: 28, height: 28, borderRadius: 8, textAlign: "center", lineHeight: 28, fontWeight: "800", overflow: "hidden" },
  brand: { fontWeight: "800", fontSize: 16, color: colors.ink, letterSpacing: 0.4 },
  error: { backgroundColor: colors.errBg, color: colors.err, padding: 10, paddingHorizontal: 16, fontSize: 14 },
  tabs: { flexDirection: "row", backgroundColor: "#fff", borderTopWidth: 1, borderTopColor: colors.line },
  tab: { flex: 1, alignItems: "center", paddingVertical: 8, gap: 2 },
  tabIcon: { fontSize: 20 },
  tabLabel: { fontSize: 11, color: colors.muted, fontWeight: "600" },
  tabOn: { color: colors.brand },
});
