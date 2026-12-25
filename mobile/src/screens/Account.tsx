import { errorLines } from "../errors";
import { appLang, setLang, tx } from "../i18n";
import { askNotifications, getTell, notificationsOn, setTell, type Tell } from "../notify";
import { useEffect, useState } from "react";
import { AppState, Alert, Linking, Platform, ScrollView } from "react-native";
import Constants from "expo-constants";
import { api, DEFAULT_SERVER, getServer, type Me } from "../api";
import { Button, Card, ErrorText, Field, H2, Muted, Notice } from "../ui";

const roleLabel = { admin: "Admin", operator: "Operator", viewer: "Viewer" };

export default function Account({ me, onChanged, onSignedOut, onError }: { me: Me; onChanged: () => void; onSignedOut: () => void; onError: (e: unknown) => void }) {
  const [cur, setCur] = useState("");
  const [next, setNext] = useState("");
  const [saved, setSaved] = useState(false);
  const [delPw, setDelPw] = useState("");
  const [delErr, setDelErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [notes, setNotes] = useState(false);
  const [tell, setTellState] = useState<Tell>("all");
  useEffect(() => { getTell().then(setTellState); }, []);
  useEffect(() => {
    const read = () => notificationsOn().then(setNotes);
    read();
    const s = AppState.addEventListener("change", read); // back from the phone's settings
    return () => s.remove();
  }, []);

  // 43: the version and the phone are filled in; the person writes what happened.
  const report = () => {
    const c = Platform.constants as { Model?: string; Release?: string };
    const body = tx("What happened:\n\n\n---\nFlingSync {0}\n{1} {2}", [Constants.expoConfig?.version ?? "", c.Model ?? Platform.OS, c.Release ?? Platform.Version]) + "\n" + errorLines();
    Linking.openURL(`mailto:info@flingsync.com?subject=${encodeURIComponent(tx("Problem in FlingSync"))}&body=${encodeURIComponent(body)}`).catch(onError);
  };
  const change = async () => {
    try { await api.changePassword(cur, next); setCur(""); setNext(""); setSaved(true); onChanged(); } catch (e) { onError(e); }
  };
  const signOut = async () => { await api.logout(); onSignedOut(); };
  const del = () => Alert.alert(tx("Delete your account?"), me.org?.kind === "company"
    ? tx("Your user is deleted. If you are the last user, the company account, its syncs and its cloud connections are deleted too. Files in your clouds are not touched.")
    : tx("Your account, syncs and cloud connections are deleted. Files in your clouds are not touched. This can't be undone."), [
    { text: tx("Cancel"), style: "cancel" },
    { text: tx("Delete"), style: "destructive", onPress: async () => {
      setBusy(true);
      setDelErr("");
      try { await api.deleteAccount(delPw); onSignedOut(); } catch (e) { setDelErr((e as Error).message); } finally { setBusy(false); }
    } },
  ]);

  return (
    <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }} keyboardShouldPersistTaps="handled">
      <Card>
        <H2>{me.org?.name ?? tx("My account")}</H2>
        <Muted>{me.email} · {tx(roleLabel[me.role])}</Muted>
        {getServer() !== DEFAULT_SERVER && <Muted style={{ fontSize: 12 }}>{tx("Server: {0}", [getServer()])}</Muted>}
        <Button kind="secondary" title={tx("Sign out")} onPress={signOut} />
      </Card>
      <Card>
        <H2>{me.no_password ? tx("Set a password") : tx("Change password")}</H2>
        {me.no_password ? <Muted>{tx("You sign in with Google or Microsoft. With a password you can also sign in with your email.")}</Muted>
          : <Field label={tx("Current password")} value={cur} onChangeText={setCur} secureTextEntry autoComplete="current-password" />}
        <Field label={tx("New password (at least 12 characters)")} value={next} onChangeText={setNext} secureTextEntry autoComplete="new-password" />
        {saved && <Notice text={tx("Password saved")} />}
        <Button title={tx("Save")} onPress={change} disabled={(!me.no_password && !cur) || next.length < 12} />
      </Card>
      <Card>
        <H2>{tx("Notifications")}</H2>
        <Muted>{notes ? tx("On. You are told when a transfer finishes or stops.") : "Off."}</Muted>
        <Button kind="secondary" title={notes ? tx("Open phone settings") : tx("Turn on notifications")} onPress={() => (notes ? Linking.openSettings() : askNotifications(true).then(setNotes))} />
        {notes && ([["all", tx("Everything")], ["stopped", tx("Only what stopped")], ["finished", tx("Only what finished")]] as [Tell, string][]).map(([v, l]) => (
          <Button key={v} small kind={tell === v ? "primary" : "secondary"} title={l} onPress={() => { setTellState(v); setTell(v).catch(onError); }} />
        ))}
      </Card>
      <Card>
        <H2>{tx("Delete account")}</H2>
        <Muted>{tx("Permanently delete your FlingSync account. Enter your {0} to confirm.", [me.no_password ? tx("email address") : "password"])}</Muted>
        {me.no_password ? <Field label={tx("Email")} value={delPw} onChangeText={setDelPw} autoCapitalize="none" autoComplete="email" keyboardType="email-address" />
          : <Field label={tx("Password")} value={delPw} onChangeText={setDelPw} secureTextEntry autoComplete="current-password" />}
        <ErrorText text={delErr} />
        <Button kind="danger" title={tx("Delete my account")} onPress={del} disabled={!delPw} busy={busy} />
      </Card>
      <Card>
        <H2>{tx("About")}</H2>
        <Muted>FlingSync {Constants.expoConfig?.version ?? ""}{Constants.expoConfig?.android?.versionCode ? tx(" (build {0})", [Constants.expoConfig.android.versionCode]) : ""}</Muted>
        <Button kind="secondary" title={tx("Privacy policy")} onPress={() => Linking.openURL(`${getServer()}/privacy`)} />
        <Button kind="secondary" title={appLang() === "tr" ? "Language: English" : "Dil: Türkçe"} onPress={() => setLang(appLang() === "tr" ? "en" : "tr")} />
        <Button kind="secondary" title={tx("Open source licences")} onPress={() => Alert.alert(tx("Open source"), tx("FlingSync is built with React, React Native, Expo and its modules, react-native-safe-area-context, react-native-sse and the Android date and time picker. All are under the MIT licence."))} />
        <Button kind="secondary" title={tx("Errors")} onPress={() => Alert.alert(tx("Errors"), errorLines() || tx("No errors recorded."))} />
        <Button kind="secondary" title={tx("Report a problem")} onPress={report} />
        <Button kind="secondary" title={tx("Contact: info@flingsync.com")} onPress={() => Linking.openURL("mailto:info@flingsync.com").catch(onError)} />
      </Card>
    </ScrollView>
  );
}
