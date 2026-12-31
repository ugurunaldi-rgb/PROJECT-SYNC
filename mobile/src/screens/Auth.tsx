import { appLang, tx } from "../i18n";
import { useState } from "react";
import { useBack } from "../browse";
import { Linking, Platform, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import * as Clipboard from "./clipboard";
import { api, getServer, setServer, DEFAULT_SERVER, type Me } from "../api";
import { Button, colors, ErrorText, Field, H1, Logo, Muted } from "../ui";

// Sign in, create an account, and two-step verification.
export function SignIn({ onDone }: { onDone: (me: Me) => void }) {
  const [mode, setMode] = useState<"login" | "signup">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [kind, setKind] = useState<"personal" | "company">("personal");
  const [company, setCompany] = useState("");
  const [busy, setBusy] = useState<"" | "email" | "google" | "microsoft">("");
  const [error, setError] = useState("");
  const [advanced, setAdvanced] = useState(getServer() !== DEFAULT_SERVER);
  const [server, setSrv] = useState(getServer() === DEFAULT_SERVER ? "" : getServer());
  useBack(() => { if (mode !== "signup") return false; setMode("login"); setError(""); return true; }, [mode]);
  const signup = mode === "signup";
  const [invite, setInvite] = useState("");

  const noCompany = signup && kind === "company" && !company.trim();

  const enter = async (by: typeof busy, signIn: () => Promise<Me | null>) => {
    setBusy(by);
    setError("");
    try {
      await setServer(advanced ? server : "");
      const me = await signIn();
      if (!me) return;
      setPassword("");
      onDone(me);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  };
  const submit = () => enter("email", () => (signup ? api.signup(email.trim(), password, kind, company.trim(), invite.trim(), appLang()) : api.login(email.trim(), password)));
  const enterWith = (p: "google" | "microsoft") => enter(p, () => api.loginWith(p, signup ? kind : "personal", company.trim(), signup ? invite.trim() : ""));

  return (
    <ScrollView contentContainerStyle={st.wrap} keyboardShouldPersistTaps="handled">
      <Logo height={34} />
      <View style={{ gap: 6, marginTop: 20 }}>
        <H1>{signup ? tx("Create your free account") : tx("Welcome back")}</H1>
        <Muted style={{ fontSize: 15 }}>{signup ? tx("Free. We don't ask for a card.") : tx("Sign in to access your clouds.")}</Muted>
      </View>
      {signup && (
        <View style={st.seg}>
          {(["personal", "company"] as const).map((k) => (
            <Pressable key={k} accessibilityRole="radio" accessibilityState={{ checked: kind === k }} onPress={() => setKind(k)} style={[st.segItem, kind === k && st.segOn]}>
              <Text style={[st.segText, kind === k && { color: colors.bg }]}>{k === "personal" ? tx("Personal") : tx("Company")}</Text>
            </Pressable>
          ))}
        </View>
      )}
      {signup && kind === "company" && <Field label={tx("Company name")} value={company} onChangeText={setCompany} />}
      {signup && <Field label={tx("Invitation code (optional)")} value={invite} onChangeText={setInvite} autoCapitalize="none" autoCorrect={false} />}
      {!advanced && ( // a company's own server: email and password
        <>
          <Button kind="secondary" icon={require("../../assets/google.png")} title={tx("Continue with Google")} onPress={() => enterWith("google")} busy={busy === "google"} disabled={!!busy || noCompany} />
          <Button kind="secondary" icon={require("../../assets/microsoft.png")} title={tx("Continue with Microsoft")} onPress={() => enterWith("microsoft")} busy={busy === "microsoft"} disabled={!!busy || noCompany} />
          <Muted style={{ textAlign: "center" }}>{tx("or with your email")}</Muted>
        </>
      )}
      <Field label={tx("Email")} value={email} onChangeText={setEmail} autoCapitalize="none" autoComplete="email" keyboardType="email-address" textContentType="username" />
      <Field label={signup ? tx("Password (at least 12 characters)") : tx("Password")} value={password} onChangeText={setPassword} secureTextEntry
        autoComplete={signup ? "new-password" : "current-password"} textContentType={signup ? "newPassword" : "password"} />
      {!signup && !advanced && (
        <Pressable accessibilityRole="link" onPress={() => Linking.openURL(`${DEFAULT_SERVER}/login#forgot`)} style={st.line}><Text style={st.link}>{tx("Forgot your password?")}</Text></Pressable>
      )}
      {advanced && <Field label={tx("Server address")} value={server} onChangeText={setSrv} placeholder="https://sync.yourcompany.com" autoCapitalize="none" autoCorrect={false} keyboardType="url" />}
      <ErrorText text={error} />
      <Button title={signup ? tx("Create account") : tx("Sign in")} onPress={submit} busy={busy === "email"} disabled={!!busy || !email || !password || noCompany} />
      <View style={{ alignItems: "center", gap: 4, marginTop: 8 }}>
        <Pressable accessibilityRole="button" onPress={() => { setMode(signup ? "login" : "signup"); setError(""); }} style={st.line}>
          <Muted>{signup ? tx("Already have an account? ") : tx("Don't have an account? ")}<Text style={st.link}>{signup ? tx("Sign in") : tx("Sign up free")}</Text></Muted>
        </Pressable>
        <Pressable accessibilityRole="button" onPress={() => setAdvanced(!advanced)} style={st.line}><Text style={st.link}>{advanced ? tx("Use the FlingSync cloud") : tx("Company server?")}</Text></Pressable>
        <Pressable accessibilityRole="link" onPress={() => Linking.openURL(`${DEFAULT_SERVER}/privacy`)} style={st.line}>
          <Muted>{tx("How we handle your data:")}<Text style={st.link}>{tx("Privacy policy")}</Text></Muted>
        </Pressable>
      </View>
    </ScrollView>
  );
}

export function TwoStep({ me, onDone, onCancel }: { me: Me; onDone: (me: Me) => void; onCancel: () => void }) {
  const [setup, setSetup] = useState<{ secret: string; uri: string } | null>(null);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const start = async () => {
    setError("");
    try { setSetup(await api.mfaSetup()); } catch (e) { setError((e as Error).message); }
  };
  const verify = async () => {
    setBusy(true);
    setError("");
    try { onDone(await api.mfaVerify(code.trim())); } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  };
  const enrolling = !me.mfa_enrolled;
  return (
    <ScrollView contentContainerStyle={st.wrap} keyboardShouldPersistTaps="handled">
      <Logo height={34} />
      <View style={{ marginTop: 20 }}><H1>{tx("Two-step verification")}</H1></View>
      {enrolling && !setup && (
        <>
          <Muted>{tx("Your account requires a code from an authenticator app (Google Authenticator, Microsoft Authenticator, 1Password…).")}</Muted>
          <Button title={tx("Set it up")} onPress={start} />
        </>
      )}
      {enrolling && setup && (
        <>
          <Muted>{tx("Add FlingSync to your authenticator app, then enter the 6-digit code it shows.")}</Muted>
          <Button kind="secondary" title={tx("Open authenticator app")} onPress={() => Linking.openURL(setup.uri).catch(() => setError(tx("No authenticator app found. Enter the key below by hand.")))} />
          <Muted>{tx("Or enter this key by hand:")}</Muted>
          <Pressable accessibilityRole="button" onPress={() => Clipboard.copy(setup.secret)}><Text selectable style={st.secret}>{setup.secret}</Text></Pressable>
        </>
      )}
      {!enrolling && <Muted>{tx("Enter the 6-digit code from your authenticator app.")}</Muted>}
      {(!enrolling || setup) && (
        <>
          <Field label={tx("Code")} value={code} onChangeText={setCode} keyboardType="number-pad" autoComplete="one-time-code" textContentType="oneTimeCode" maxLength={6} />
          <Button title={tx("Verify")} onPress={verify} busy={busy} disabled={code.trim().length !== 6} />
        </>
      )}
      <ErrorText text={error} />
      <Button kind="secondary" title={tx("Cancel")} onPress={onCancel} />
    </ScrollView>
  );
}

const st = StyleSheet.create({
  wrap: { paddingHorizontal: 20, paddingTop: 20, paddingBottom: 28, gap: 14, flexGrow: 1 },
  seg: { flexDirection: "row", backgroundColor: colors.soft, borderWidth: 1, borderColor: colors.line, borderRadius: 12, padding: 4, gap: 6 },
  segItem: { flex: 1, paddingVertical: 10, borderRadius: 9, alignItems: "center" },
  segOn: { backgroundColor: "#fff" },
  segText: { color: colors.muted, fontSize: 15, fontWeight: "600" },
  line: { minHeight: 40, justifyContent: "center" },
  link: { color: colors.sun, fontSize: 14, fontWeight: "600" },
  secret: { fontFamily: Platform.select({ ios: "Menlo", default: "monospace" }), fontSize: 15, color: colors.ink, backgroundColor: colors.soft, padding: 12, borderRadius: 10, letterSpacing: 1, overflow: "hidden" },
});
