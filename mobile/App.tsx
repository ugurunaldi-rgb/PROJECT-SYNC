import { useCallback, useEffect, useRef, useState } from "react";
import { ActivityIndicator, Alert, Image, KeyboardAvoidingView, Pressable, StyleSheet, Text, View } from "react-native";
import { StatusBar } from "expo-status-bar";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { api, loadSession, Unauthorized, type Me } from "./src/api";
import { useBack } from "./src/browse";
import { notify } from "./src/notify";
import Permissions from "./src/screens/Permissions";
import { startLive, stopLive, useLive } from "./src/live";
import { colors, Logo } from "./src/ui";
import { SignIn, TwoStep } from "./src/screens/Auth";
import Files from "./src/screens/Files";
import Phone from "./src/screens/Phone";
import Clouds from "./src/screens/Clouds";
import Syncs from "./src/screens/Syncs";
import Account from "./src/screens/Account";

type Tab = "files" | "phone" | "clouds" | "syncs" | "account";
const tabs: [Tab, string, number][] = [
  ["files", "Files", require("./assets/tab-files.png")], ["phone", "Phone", require("./assets/tab-phone.png")],
  ["clouds", "Clouds", require("./assets/tab-clouds.png")],
  ["syncs", "Syncs", require("./assets/tab-syncs.png")], ["account", "Account", require("./assets/tab-account.png")],
];

// The person never sees the machine's own words.
function plain(m: string) {
  if (/invalid_grant|token.*expired|expired.*token|sign-in failed|unauthorized_client/i.test(m)) return "The sign-in to this cloud has ended. Open Clouds and tap Reconnect.";
  if (/dial tcp|i\/o timeout|deadline exceeded|connection (reset|refused)|EOF|retryable|\bHTTP 5\d\d\b|Get "http|Post "http/i.test(m)) return "The cloud did not answer. Try again in a moment.";
  return m;
}

function Main() {
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = starting
  // The screens visited, newest last: back goes to the one before.
  const [seen, setSeen] = useState<Tab[]>(["files"]);
  const tab = seen[seen.length - 1];
  const setTab = (t: Tab) => setSeen((s) => [...s.filter((x) => x !== t), t]);
  const depth = useRef(1);
  depth.current = seen.length;
  // Added once, before any screen's own handler, so it is asked after them.
  useBack(() => {
    if (depth.current < 2) return false;
    setSeen((s) => s.slice(0, -1));
    return true;
  }, []);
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
    setError(plain((e as Error).message));
  }, []);
  // Says so when a transfer ends, whichever screen is open.
  const going = useRef(new Set<string>());
  useLive(["transfers"], () => {
    if (!me?.mfa_ok) return;
    api.transfers().then(({ transfers }) => {
      for (const t of transfers) {
        if (!t.finished) { going.current.add(t.id); continue; }
        if (!going.current.delete(t.id) || t.state === "canceled") continue;
        const ok = t.state === "done";
        const title = ok ? "Sent ✓" : "Transfer stopped";
        // 3: which items went where
        const names = t.request.items.map((i) => i.path.split("/").pop());
        const what = names.slice(0, 5).join(", ") + (names.length > 5 ? ` and ${names.length - 5} more` : "");
        const where = [t.request.destination_connection, ...t.request.destination_path.split("/")].filter(Boolean).join(" › ");
        const body = ok ? `${what}\n${t.files_done + t.skipped} file(s) are in ${where}.` : `${what} to ${where}.\n${plain(t.errors?.[0]?.replace(/^: /, "") ?? "Open Files to continue.")}`;
        Alert.alert(title, body);
        notify(title, body, !ok);
      }
    }, () => undefined);
  });

  if (me === undefined) return <ActivityIndicator style={{ flex: 1 }} color={colors.sun} />;
  if (me === null) return <SignIn onDone={setMe} />;
  if (!me.mfa_ok) return <TwoStep me={me} onDone={setMe} onCancel={() => api.logout().then(() => setMe(null))} />;

  return (
    <View style={{ flex: 1 }}>
      <Permissions />
      <View style={st.top}><Logo /></View>
      {error ? <Pressable accessibilityRole="button" accessibilityLabel={`${error}. Close`} onPress={() => setError("")}><Text style={st.error}>{error}   ✕</Text></Pressable> : null}
      <View style={{ flex: 1 }}>
        {tab === "files" && <Files role={me.role} onConnect={() => setTab("clouds")} onError={onError} />}
        {tab === "phone" && <Phone role={me.role} onError={onError} />}
        {tab === "clouds" && <Clouds role={me.role} onError={onError} />}
        {tab === "syncs" && <Syncs role={me.role} onError={onError} />}
        {tab === "account" && <Account me={me} onChanged={() => { api.me().then(setMe, () => undefined); }} onSignedOut={() => setMe(null)} onError={onError} />}
      </View>
      <View style={st.tabs}>
        {tabs.map(([t, label, icon]) => (
          <Pressable key={t} accessibilityRole="tab" accessibilityState={{ selected: tab === t }} onPress={() => setTab(t)} style={[st.tab, tab === t && { borderTopColor: colors.sun }]}>
            <Image source={icon} style={{ width: 24, height: 24, tintColor: tab === t ? colors.sun : colors.muted }} />
            <Text style={[st.tabLabel, tab === t && { color: colors.sun }]}>{label}</Text>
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
        <StatusBar style="light" />
        {/* Android too: the app reaches behind the system bars, so the window no longer shrinks for the keyboard. */}
        <KeyboardAvoidingView behavior="padding" style={{ flex: 1 }}><Main /></KeyboardAvoidingView>
      </SafeAreaView>
    </SafeAreaProvider>
  );
}

const st = StyleSheet.create({
  top: { paddingHorizontal: 16, paddingTop: 8, paddingBottom: 10 },
  error: { backgroundColor: colors.errBg, color: colors.err, padding: 10, paddingHorizontal: 16, fontSize: 14 },
  tabs: { flexDirection: "row", backgroundColor: colors.bg },
  tab: { flex: 1, alignItems: "center", paddingTop: 7, paddingBottom: 6, gap: 2, borderTopWidth: 2, borderTopColor: "transparent" },
  tabLabel: { fontSize: 12, color: colors.muted, fontWeight: "600" },
});
