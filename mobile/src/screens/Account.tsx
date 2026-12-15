import { useState } from "react";
import { Alert, Linking, ScrollView } from "react-native";
import Constants from "expo-constants";
import { api, DEFAULT_SERVER, getServer, type Me } from "../api";
import { Button, Card, ErrorText, Field, H2, Muted, Notice } from "../ui";

const roleLabel = { admin: "Admin", operator: "Operator", viewer: "Viewer" };

export default function Account({ me, onSignedOut, onError }: { me: Me; onSignedOut: () => void; onError: (e: unknown) => void }) {
  const [cur, setCur] = useState("");
  const [next, setNext] = useState("");
  const [saved, setSaved] = useState(false);
  const [delPw, setDelPw] = useState("");
  const [delErr, setDelErr] = useState("");
  const [busy, setBusy] = useState(false);

  const change = async () => {
    try { await api.changePassword(cur, next); setCur(""); setNext(""); setSaved(true); } catch (e) { onError(e); }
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
        <H2>Change password</H2>
        <Field label="Current password" value={cur} onChangeText={setCur} secureTextEntry autoComplete="current-password" />
        <Field label="New password (at least 12 characters)" value={next} onChangeText={setNext} secureTextEntry autoComplete="new-password" />
        {saved && <Notice text="Password changed" />}
        <Button title="Save" onPress={change} disabled={!cur || next.length < 12} />
      </Card>
      <Card>
        <H2>Delete account</H2>
        <Muted>Permanently delete your PROJECT SYNC account. Enter your password to confirm.</Muted>
        <Field label="Password" value={delPw} onChangeText={setDelPw} secureTextEntry autoComplete="current-password" />
        <ErrorText text={delErr} />
        <Button kind="danger" title="Delete my account" onPress={del} disabled={!delPw} busy={busy} />
      </Card>
      <Button kind="secondary" title="Privacy policy" onPress={() => Linking.openURL(`${getServer()}/privacy`)} />
      <Muted style={{ textAlign: "center", fontSize: 12 }}>PROJECT SYNC {Constants.expoConfig?.version ?? ""}</Muted>
    </ScrollView>
  );
}
