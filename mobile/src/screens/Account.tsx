import { errorLines } from "../errors";
import Social from "../Social";
import * as ImagePicker from "expo-image-picker";
import * as MailComposer from "expo-mail-composer";
import { licences } from "../licences";
import { appLang, languages, setLang, tx } from "../i18n";
import { termsText } from "../extras";
import { askNotifications, getTell, notificationsOn, setTell, type Tell } from "../notify";
import { useEffect, useState } from "react";
import { AppState, Alert, Linking, Modal, Platform, ScrollView, Share, Text, View } from "react-native";
import Constants from "expo-constants";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, DEFAULT_SERVER, getServer, type Me } from "../api";
import { Button, Card, ErrorText, Field, colors, H2, Muted, Notice } from "../ui";

const roleLabel = { admin: "Admin", operator: "Operator", viewer: "Viewer" };

export default function Account({ me, onChanged, onSignedOut, onError }: { me: Me; onChanged: () => void; onSignedOut: () => void; onError: (e: unknown) => void }) {
  const [cur, setCur] = useState("");
  const [inv, setInv] = useState<Awaited<ReturnType<typeof api.invite>> | null>(null);
  useEffect(() => { if (me.role === "admin") api.invite().then(setInv, () => undefined); }, [me.role]); // older servers have none
  const gb = (b: number) => `${Math.round(b / 1e9)} GB`;
  const [next, setNext] = useState("");
  const [saved, setSaved] = useState(false);
  const [delPw, setDelPw] = useState("");
  const [delErr, setDelErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [notes, setNotes] = useState(false);
  const [legal, setLegal] = useState(false);
  const [tell, setTellState] = useState<Tell>("all");
  // two-step verification: turned on with the code of an authenticator app
  const [step, setStep] = useState<{ secret: string; uri: string } | "off" | null>(null);
  const [code, setCode] = useState("");
  const twoStep = async () => {
    try {
      if (step === "off") await api.mfaDisable(code); else await api.mfaVerify(code);
      setStep(null); setCode(""); onChanged();
    } catch (e) { setCode(""); onError(e); }
  };
  useEffect(() => { getTell().then(setTellState); }, []);
  const [mail, setMailState] = useState(me.mail_tell ?? "never");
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
    const subject = tx("Problem in FlingSync");
    const link = () => Linking.openURL(`mailto:info@flingsync.com?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`).catch(onError);
    // a mailto: link cannot carry a picture; the mail app's own window can
    const write = async (picture: boolean) => {
      try {
        if (!(await MailComposer.isAvailableAsync())) return link();
        let attachments: string[] = [];
        if (picture) {
          const r = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ["images"], quality: 0.8 });
          if (r.canceled) return;
          attachments = [r.assets[0]!.uri];
        }
        await MailComposer.composeAsync({ recipients: ["info@flingsync.com"], subject, body, attachments });
      } catch (e) { onError(e); }
    };
    Alert.alert(tx("Report a problem"), tx("Add a screenshot?"), [{ text: tx("Without"), onPress: () => write(false) }, { text: tx("Choose a screenshot"), onPress: () => write(true) }], { cancelable: true });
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
      {inv && (
        <Card>
          <H2>{tx("Invite a friend")}</H2>
          <Muted>{tx("You and your friend each get 5 GB more every month, up to {0}. It counts once they confirm their email and move 100 MB.", [gb(inv.max_bytes)])}</Muted>
          <Muted>{tx("{0} joined, {1} counted: +{2} a month", [inv.joined, inv.counted, gb(inv.bonus_bytes)])}</Muted>
          <Button kind="secondary" title={tx("Share link")} onPress={() => Share.share({ message: `${getServer()}/signup?ref=${inv.code}` }).catch(onError)} />
        </Card>
      )}
      <Card>
        <H2>{me.no_password ? tx("Set a password") : tx("Change password")}</H2>
        {me.no_password ? <Muted>{tx("You sign in with Google or Microsoft. With a password you can also sign in with your email.")}</Muted>
          : <Field label={tx("Current password")} value={cur} onChangeText={setCur} secureTextEntry autoComplete="current-password" />}
        <Field label={tx("New password (at least 12 characters)")} value={next} onChangeText={setNext} secureTextEntry autoComplete="new-password" />
        {saved && <Notice text={tx("Password saved")} />}
        <Button title={tx("Save")} onPress={change} disabled={(!me.no_password && !cur) || next.length < 12} />
      </Card>
      <Card>
        <H2>{tx("Two-step verification")}</H2>
        <Muted>{me.mfa_enrolled ? tx("On: signing in also asks for a code from your phone.") : tx("Off. Turn it on so that your password alone is not enough to get into your account.")}</Muted>
        {me.mfa_enrolled && me.org?.require_mfa && <Muted>{tx("Your account settings require it, so it can't be turned off here. An admin can change that on the website, under Account settings.")}</Muted>}
        {step === null && !me.mfa_enrolled && <Button kind="secondary" title={tx("Turn on")} onPress={() => api.mfaSetup().then(setStep, onError)} />}
        {step === null && me.mfa_enrolled && !me.org?.require_mfa && <Button kind="secondary" title={tx("Turn off")} onPress={() => setStep("off")} />}
        {step !== null && (
          <>
            {step !== "off" && <>
              <Muted>{tx("Add this key in Google Authenticator, Microsoft Authenticator, or a similar app:")}</Muted>
              <Text selectable style={{ color: colors.ink, fontSize: 18, fontWeight: "700" }}>{step.secret}</Text>
              <Button small kind="secondary" title={tx("Open authenticator app")} onPress={() => Linking.openURL(step.uri).catch(onError)} />
            </>}
            <Field label={tx("Code from your authenticator app")} value={code} onChangeText={(v: string) => setCode(v.trim())} keyboardType="number-pad" maxLength={6} />
            <Button title={step === "off" ? tx("Turn off") : tx("Turn on")} onPress={twoStep} disabled={code.length !== 6} />
            <Button small kind="secondary" title={tx("Cancel")} onPress={() => { setStep(null); setCode(""); }} />
          </>
        )}
      </Card>
      <Card>
        <H2>{tx("Notifications")}</H2>
        <Muted>{notes ? tx("On. You are told when a transfer finishes or stops.") : tx("Off.")}</Muted>
        <Button kind="secondary" title={notes ? tx("Open phone settings") : tx("Turn on notifications")} onPress={() => (notes ? Linking.openSettings() : askNotifications(true).then(setNotes))} />
        {notes && ([["all", tx("Everything")], ["stopped", tx("Only what stopped")], ["finished", tx("Only what finished")]] as [Tell, string][]).map(([v, l]) => (
          <Button key={v} small kind={tell === v ? "primary" : "secondary"} title={l} onPress={() => { setTellState(v); setTell(v).catch(onError); }} />
        ))}
        <Muted>{tx("Email, for transfers that run for more than a minute:")}</Muted>
        {[["all", tx("Everything")], ["stopped", tx("Only what stopped")], ["finished", tx("Only what finished")], ["daily", tx("One summary a day")], ["never", tx("No email")]].map(([v, l]) => (
          <Button key={"m" + v} small kind={mail === v ? "primary" : "secondary"} title={l} onPress={() => { setMailState(v); api.setMail(v).then(onChanged, onError); }} />
        ))}
      </Card>
      <Card>
        <H2>{tx("Delete account")}</H2>
        <Muted>{tx("Permanently delete your FlingSync account. Enter your {0} to confirm.", [me.no_password ? tx("email address") : tx("password")])}</Muted>
        {me.no_password ? <Field label={tx("Email")} value={delPw} onChangeText={setDelPw} autoCapitalize="none" autoComplete="email" keyboardType="email-address" />
          : <Field label={tx("Password")} value={delPw} onChangeText={setDelPw} secureTextEntry autoComplete="current-password" />}
        <ErrorText text={delErr} />
        <Button kind="danger" title={tx("Delete my account")} onPress={del} disabled={!delPw} busy={busy} />
      </Card>
      <Social />
      <Card>
        <H2>{tx("About")}</H2>
        <Muted>FlingSync {Constants.expoConfig?.version ?? ""}{Constants.expoConfig?.android?.versionCode ? tx(" (build {0})", [Constants.expoConfig.android.versionCode]) : ""}</Muted>
        <Button kind="secondary" title={tx("Terms of use")} onPress={() => Alert.alert(tx("Terms of use"), termsText())} />
        <Button kind="secondary" title={tx("Privacy policy")} onPress={() => Linking.openURL(`${getServer()}/privacy`)} />
        <View style={{ flexDirection: "row", flexWrap: "wrap", gap: 8 }}>{languages.map(([v, l]) => <Button key={v} small kind={appLang() === v ? "primary" : "secondary"} title={l} onPress={() => setLang(v)} />)}</View>
        <Button kind="secondary" title={tx("Open source licences")} onPress={() => setLegal(true)} />
        {legal && <Modal animationType="slide" onRequestClose={() => setLegal(false)}><SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}><ScrollView contentContainerStyle={{ padding: 16, gap: 12 }}><Button small kind="secondary" title={tx("Close")} onPress={() => setLegal(false)} /><Text selectable style={{ color: colors.muted, fontSize: 13 }}>{licences}</Text></ScrollView></SafeAreaView></Modal>}
        <Button kind="secondary" title={tx("Errors")} onPress={() => Alert.alert(tx("Errors"), errorLines() || tx("No errors recorded."))} />
        <Button kind="secondary" title={tx("Report a problem")} onPress={report} />
        <Button kind="secondary" title={tx("Contact: info@flingsync.com")} onPress={() => Linking.openURL("mailto:info@flingsync.com").catch(onError)} />
      </Card>
    </ScrollView>
  );
}
