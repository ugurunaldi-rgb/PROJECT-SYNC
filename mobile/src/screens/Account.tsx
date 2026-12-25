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
    const body = `What happened:\n\n\n---\nFlingSync ${Constants.expoConfig?.version ?? ""}\n${c.Model ?? Platform.OS} ${c.Release ?? Platform.Version}`;
    Linking.openURL(`mailto:info@flingsync.com?subject=${encodeURIComponent("Problem in FlingSync")}&body=${encodeURIComponent(body)}`).catch(onError);
  };
  const change = async () => {
    try { await api.changePassword(cur, next); setCur(""); setNext(""); setSaved(true); onChanged(); } catch (e) { onError(e); }
  };
  const signOut = async () => { await api.logout(); onSignedOut(); };
  const del = () => Alert.alert("Delete your account?", me.org?.kind === "company"
    ? "Your user is deleted. If you are the last user, the company account, its syncs and its cloud connections are deleted too. Files in your clouds are not touched."
    : "Your account, syncs and cloud connections are deleted. Files in your clouds are not touched. This can't be undone.", [
    { text: "Cancel", style: "cancel" },
    { text: "Delete", style: "destructive", onPress: async () => {
      setBusy(true);
      setDelErr("");
      try { await api.deleteAccount(delPw); onSignedOut(); } catch (e) { setDelErr((e as Error).message); } finally { setBusy(false); }
    } },
  ]);

  return (
    <ScrollView contentContainerStyle={{ padding: 16, gap: 16 }} keyboardShouldPersistTaps="handled">
      <Card>
        <H2>{me.org?.name ?? "My account"}</H2>
        <Muted>{me.email} · {roleLabel[me.role]}</Muted>
        {getServer() !== DEFAULT_SERVER && <Muted style={{ fontSize: 12 }}>Server: {getServer()}</Muted>}
        <Button kind="secondary" title="Sign out" onPress={signOut} />
      </Card>
      <Card>
        <H2>{me.no_password ? "Set a password" : "Change password"}</H2>
        {me.no_password ? <Muted>You sign in with Google or Microsoft. With a password you can also sign in with your email.</Muted>
          : <Field label="Current password" value={cur} onChangeText={setCur} secureTextEntry autoComplete="current-password" />}
        <Field label="New password (at least 12 characters)" value={next} onChangeText={setNext} secureTextEntry autoComplete="new-password" />
        {saved && <Notice text="Password saved" />}
        <Button title="Save" onPress={change} disabled={(!me.no_password && !cur) || next.length < 12} />
      </Card>
      <Card>
        <H2>Notifications</H2>
        <Muted>{notes ? "On. You are told when a transfer finishes or stops." : "Off."}</Muted>
        <Button kind="secondary" title={notes ? "Open phone settings" : "Turn on notifications"} onPress={() => (notes ? Linking.openSettings() : askNotifications(true).then(setNotes))} />
        {notes && ([["all", "Everything"], ["stopped", "Only what stopped"], ["finished", "Only what finished"]] as [Tell, string][]).map(([v, l]) => (
          <Button key={v} small kind={tell === v ? "primary" : "secondary"} title={l} onPress={() => { setTellState(v); setTell(v).catch(onError); }} />
        ))}
      </Card>
      <Card>
        <H2>Delete account</H2>
        <Muted>Permanently delete your FlingSync account. Enter your {me.no_password ? "email address" : "password"} to confirm.</Muted>
        {me.no_password ? <Field label="Email" value={delPw} onChangeText={setDelPw} autoCapitalize="none" autoComplete="email" keyboardType="email-address" />
          : <Field label="Password" value={delPw} onChangeText={setDelPw} secureTextEntry autoComplete="current-password" />}
        <ErrorText text={delErr} />
        <Button kind="danger" title="Delete my account" onPress={del} disabled={!delPw} busy={busy} />
      </Card>
      <Card>
        <H2>About</H2>
        <Muted>FlingSync {Constants.expoConfig?.version ?? ""}{Constants.expoConfig?.android?.versionCode ? ` (build ${Constants.expoConfig.android.versionCode})` : ""}</Muted>
        <Button kind="secondary" title="Privacy policy" onPress={() => Linking.openURL(`${getServer()}/privacy`)} />
        <Button kind="secondary" title="Open source licences" onPress={() => Alert.alert("Open source", "FlingSync is built with React, React Native, Expo and its modules, react-native-safe-area-context, react-native-sse and the Android date and time picker. All are under the MIT licence.")} />
        <Button kind="secondary" title="Report a problem" onPress={report} />
        <Button kind="secondary" title="Contact: info@flingsync.com" onPress={() => Linking.openURL("mailto:info@flingsync.com").catch(onError)} />
      </Card>
    </ScrollView>
  );
}
