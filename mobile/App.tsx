import { tx, useLang } from "./src/i18n";
import { plain } from "./src/plain";
import { keepError } from "./src/errors";
import { useCallback, useEffect, useRef, useState } from "react";
import { ActivityIndicator, Alert, Image, KeyboardAvoidingView, Pressable, StyleSheet, Text, View } from "react-native";
import { StatusBar } from "expo-status-bar";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { api, loadSession, Unauthorized, type Me } from "./src/api";
import { transferReport } from "./src/report";
import { useBack } from "./src/browse";
import { notify } from "./src/notify";
import { show } from "./src/nav";
import { showHeld } from "./src/limits";
import { mine } from "./src/starting";
import Permissions from "./src/screens/Permissions";
import { startLive, stopLive, useLive } from "./src/live";
import { colors, Logo } from "./src/ui";
import { SignIn, TwoStep } from "./src/screens/Auth";
import { TermsGate } from "./src/extras";
import Files from "./src/screens/Files";
import Phone from "./src/screens/Phone";
import { runDue } from "./src/phoneJobs";
import Search from "./src/screens/Search";
import Clouds from "./src/screens/Clouds";
import Syncs from "./src/screens/Syncs";
import Account from "./src/screens/Account";

type Tab = "files" | "search" | "phone" | "clouds" | "syncs" | "account" | "menu";
const tabs: [Tab, string, number?][] = [
  ["files", "Files", require("./assets/tab-files.png")], ["clouds", "Clouds", require("./assets/tab-clouds.png")],
  ["syncs", "Syncs", require("./assets/tab-syncs.png")], ["menu", "Menu"],
];
// The screens reached through the menu.
const inMenu: [Tab, string, number][] = [
  ["search", "Search", require("./assets/tab-search.png")], ["phone", "Phone", require("./assets/tab-phone.png")], ["account", "Account", require("./assets/tab-account.png")],
];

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
  // Scheduled copies from this phone that are due, while the app is open.
  useEffect(() => {
    if (!me?.mfa_ok) return;
    const run = () => { runDue().catch(() => undefined); };
    run();
    const id = setInterval(run, 5 * 60_000);
    return () => clearInterval(id);
  }, [me?.mfa_ok]);
  useLive(["org", "users"], () => { if (me?.mfa_ok) api.me().then(setMe, () => undefined); });

  const onError = useCallback((e: unknown) => {
    if (e instanceof Unauthorized) { api.forget(); setMe(null); return; }
    keepError(e);
    setError(plain((e as Error).message));
  }, []);
  // Says so when a transfer ends, whichever screen is open.
  const going = useRef(new Set<string>());
  useLive(["transfers"], () => {
    if (!me?.mfa_ok) return;
    api.transfers().then(({ transfers }) => {
      for (const t of transfers) {
        if (!t.finished) { going.current.add(t.id); continue; }
        const seenRunning = going.current.delete(t.id), startedHere = mine.delete(t.id);
        if (!(seenRunning || startedHere) || t.state === "canceled") continue;
        if (t.state === "held") { showHeld(t, onError); continue; }
        const ok = t.state === "done";
        const title = ok ? tx("Sent ✓") : tx("Transfer stopped");
        // 3: which items went where
        const names = t.request.items.map((i) => i.path.split("/").pop());
        const what = names.slice(0, 5).join(", ") + (names.length > 5 ? tx(" and {0} more", [names.length - 5]) : "");
        const where = [t.request.destination_connection, ...t.request.destination_path.split("/")].filter(Boolean).join(" › ");
        const body = ok ? tx("{0}\n{1} file(s) are in {2}.", [what, t.files_done, where]) + (t.skipped ? "\n" + tx("{0} file(s) were already there and were not copied again.", [t.skipped]) : "") : tx("{0} to {1}.\n{2}", [what, where, plain(t.errors?.[0]?.replace(/^: /, "") ?? tx("Open Files to continue."))]);
        // how much, how long, how fast
        const report = transferReport(t);
        const told = report ? body + "\n\n" + report : body;
        // 19: a short end, with the two places to go from it
        Alert.alert(title, told, [
          { text: tx("See records"), onPress: () => { setTab("files"); show({ records: true }); } },
          { text: tx("Open target"), onPress: () => { setTab("files"); show({ open: { conn: t.request.destination_connection, path: t.request.destination_path } }); } },
          { text: tx("Close"), style: "cancel" },
        ], { cancelable: true });
        notify(title, told, !ok);
      }
    }, () => undefined);
  });

  if (me === undefined) return <ActivityIndicator style={{ flex: 1 }} color={colors.sun} />;
  if (me === null) return <SignIn onDone={setMe} />;
  if (!me.mfa_ok) return <TwoStep me={me} onDone={setMe} onCancel={() => api.logout().then(() => setMe(null))} />;
  if (me.terms_due) return <TermsGate onDone={setMe} onCancel={() => api.logout().then(() => setMe(null))} onError={onError} />;

  return (
    <View style={{ flex: 1 }}>
      <Permissions />
      <View style={st.top}><Logo /></View>
      {error ? <Pressable accessibilityRole="button" accessibilityLabel={tx("{0}. Close", [error])} onPress={() => setError("")}><Text style={st.error}>{error}   ✕</Text></Pressable> : null}
      {error.includes(tx("Reconnect")) && tab !== "clouds" ? <Pressable accessibilityRole="button" onPress={() => { setError(""); setTab("clouds"); }}><Text style={[st.error, { fontWeight: "700", textDecorationLine: "underline" }]}>{tx("Reconnect")} ›</Text></Pressable> : null}
      <View style={{ flex: 1 }}>
        {tab === "files" && <Files role={me.role} onConnect={() => setTab("clouds")} onError={onError} />}
        {tab === "search" && <Search onOpen={(x) => { setTab("files"); show({ open: { conn: x.connection, path: x.dir ? x.path : x.path.split("/").slice(0, -1).join("/") } }); }} />}
        {tab === "phone" && <Phone role={me.role} onError={onError} />}
        {tab === "clouds" && <Clouds role={me.role} onError={onError} />}
        {tab === "syncs" && <Syncs role={me.role} onError={onError} />}
        {tab === "menu" && <View style={{ padding: 16, gap: 10 }}>
          {inMenu.map(([t, label, icon]) => (
            <Pressable key={t} accessibilityRole="button" onPress={() => setTab(t)} style={st.row}>
              <Image source={icon} style={{ width: 24, height: 24, tintColor: colors.sun }} />
              <Text style={st.rowText}>{tx(label)}</Text>
            </Pressable>
          ))}
        </View>}
        {tab === "account" && <Account me={me} onChanged={() => { api.me().then(setMe, () => undefined); }} onSignedOut={() => setMe(null)} onError={onError} />}
      </View>
      <View style={st.tabs}>
        {tabs.map(([t, label, icon]) => {
          const on = tab === t || (t === "menu" && inMenu.some(([x]) => x === tab));
          return (
            <Pressable key={t} accessibilityRole="tab" accessibilityState={{ selected: on }} onPress={() => setTab(t)} style={[st.tab, on && { borderTopColor: colors.sun }]}>
              {icon ? <Image source={icon} style={{ width: 24, height: 24, tintColor: on ? colors.sun : colors.muted }} /> : <Text style={{ fontSize: 20, lineHeight: 24, color: on ? colors.sun : colors.muted }}>☰</Text>}
              <Text style={[st.tabLabel, on && { color: colors.sun }]}>{tx(label)}</Text>
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}

function App() {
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
  row: { flexDirection: "row", alignItems: "center", gap: 12, borderWidth: 1, borderColor: colors.line, borderRadius: 12, padding: 14 },
  rowText: { color: colors.ink, fontSize: 17, fontWeight: "700" },
  tabLabel: { fontSize: 12, color: colors.muted, fontWeight: "600" },
});

// A new language redraws everything.
export default function Root() {
  return <App key={useLang()} />;
}
