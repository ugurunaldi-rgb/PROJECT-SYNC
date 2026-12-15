import { useState } from "react";
import { KeyboardAvoidingView, Linking, Platform, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import * as Clipboard from "./clipboard";
import { api, getServer, setServer, DEFAULT_SERVER, type Me } from "../api";
import { Button, Card, colors, ErrorText, Field, Muted } from "../ui";

// Sign in, create an account, and two-step verification.
export function SignIn({ onDone }: { onDone: (me: Me) => void }) {
  const [mode, setMode] = useState<"login" | "signup">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [kind, setKind] = useState<"personal" | "company">("personal");
  const [company, setCompany] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [advanced, setAdvanced] = useState(getServer() !== DEFAULT_SERVER);
  const [server, setSrv] = useState(getServer() === DEFAULT_SERVER ? "" : getServer());

  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      await setServer(advanced ? server : "");
      const me = mode === "login" ? await api.login(email.trim(), password) : await api.signup(email.trim(), password, kind, company.trim());
      setPassword("");
      onDone(me);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <KeyboardAvoidingView behavior={Platform.OS === "ios" ? "padding" : undefined} style={{ flex: 1 }}>
      <ScrollView contentContainerStyle={st.wrap} keyboardShouldPersistTaps="handled">
        <View style={st.hero}>
          <View style={st.brandRow}><Text style={st.mark}>⇄</Text><Text style={st.brand}>PROJECT SYNC</Text></View>
          <Text style={st.tagline}>Move files between your clouds and keep them in sync.</Text>
        </View>
        <Card style={st.card}>
          <View style={st.switch}>
            {(["login", "signup"] as const).map((m) => (
              <Pressable key={m} onPress={() => { setMode(m); setError(""); }} style={[st.seg, mode === m && st.segOn]}>
                <Text style={[st.segText, mode === m && st.segTextOn]}>{m === "login" ? "Sign in" : "Create account"}</Text>
              </Pressable>
            ))}
          </View>
          <Field label="Email" value={email} onChangeText={setEmail} autoCapitalize="none" autoComplete="email" keyboardType="email-address" textContentType="username" />
          <Field label={mode === "signup" ? "Password (at least 12 characters)" : "Password"} value={password} onChangeText={setPassword} secureTextEntry
            autoComplete={mode === "signup" ? "new-password" : "current-password"} textContentType={mode === "signup" ? "newPassword" : "password"} />
          {mode === "signup" && (
            <>
              <View style={st.switch}>
                {(["personal", "company"] as const).map((k) => (
                  <Pressable key={k} onPress={() => setKind(k)} style={[st.seg, kind === k && st.segOn]}>
                    <Text style={[st.segText, kind === k && st.segTextOn]}>{k === "personal" ? "Personal" : "Company"}</Text>
                  </Pressable>
                ))}
              </View>
              {kind === "company" && <Field label="Company name" value={company} onChangeText={setCompany} />}
            </>
          )}
          <ErrorText text={error} />
          <Button title={mode === "login" ? "Sign in" : "Create account"} onPress={submit} busy={busy}
            disabled={!email || !password || (mode === "signup" && kind === "company" && !company.trim())} />
          {mode === "signup" && <Muted style={{ fontSize: 12 }}>By creating an account you agree to our terms and privacy policy.</Muted>}
          <Pressable onPress={() => setAdvanced(!advanced)}><Text style={st.link}>{advanced ? "Use the PROJECT SYNC cloud" : "Company server?"}</Text></Pressable>
          {advanced && <Field label="Server address" value={server} onChangeText={setSrv} placeholder="https://sync.yourcompany.com" autoCapitalize="none" autoCorrect={false} keyboardType="url" />}
        </Card>
        <Pressable onPress={() => Linking.openURL(`${DEFAULT_SERVER}/privacy`)}><Text style={[st.link, { textAlign: "center" }]}>Privacy policy</Text></Pressable>
      </ScrollView>
    </KeyboardAvoidingView>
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
    <ScrollView contentContainerStyle={[st.wrap, { paddingTop: 24 }]} keyboardShouldPersistTaps="handled">
      <Card>
        <Text style={st.title}>Two-step verification</Text>
        {enrolling && !setup && (
          <>
            <Muted>Your account requires a code from an authenticator app (Google Authenticator, Microsoft Authenticator, 1Password…).</Muted>
            <Button title="Set it up" onPress={start} />
          </>
        )}
        {enrolling && setup && (
          <>
            <Muted>Add PROJECT SYNC to your authenticator app, then enter the 6-digit code it shows.</Muted>
            <Button kind="secondary" title="Open authenticator app" onPress={() => Linking.openURL(setup.uri).catch(() => setError("No authenticator app found. Enter the key below by hand."))} />
            <Muted>Or enter this key by hand:</Muted>
            <Pressable onPress={() => Clipboard.copy(setup.secret)}><Text selectable style={st.secret}>{setup.secret}</Text></Pressable>
          </>
        )}
        {!enrolling && <Muted>Enter the 6-digit code from your authenticator app.</Muted>}
        {(!enrolling || setup) && (
          <>
            <Field label="Code" value={code} onChangeText={setCode} keyboardType="number-pad" autoComplete="one-time-code" textContentType="oneTimeCode" maxLength={6} />
            <Button title="Verify" onPress={verify} busy={busy} disabled={code.trim().length !== 6} />
          </>
        )}
        <ErrorText text={error} />
        <Button kind="secondary" title="Cancel" onPress={onCancel} />
      </Card>
    </ScrollView>
  );
}

const st = StyleSheet.create({
  wrap: { padding: 16, gap: 16, flexGrow: 1 },
  hero: { backgroundColor: colors.brand, borderRadius: 20, padding: 24, paddingBottom: 40, gap: 12 },
  brandRow: { flexDirection: "row", alignItems: "center", gap: 10 },
  mark: { color: "#fff", fontSize: 22, fontWeight: "800", backgroundColor: "rgba(255,255,255,.2)", width: 38, height: 38, textAlign: "center", lineHeight: 38, borderRadius: 10, overflow: "hidden" },
  brand: { color: "#fff", fontSize: 20, fontWeight: "800", letterSpacing: 0.5 },
  tagline: { color: "#fff", fontSize: 16, lineHeight: 22, opacity: 0.95 },
  card: { marginTop: -36, marginHorizontal: 4 },
  title: { fontSize: 20, fontWeight: "800", color: colors.ink },
  switch: { flexDirection: "row", backgroundColor: "#eaeef2", borderRadius: 12, padding: 4, gap: 4 },
  seg: { flex: 1, paddingVertical: 10, borderRadius: 9, alignItems: "center" },
  segOn: { backgroundColor: "#fff" },
  segText: { color: colors.muted, fontWeight: "600" },
  segTextOn: { color: colors.ink },
  link: { color: colors.brand, fontWeight: "600", paddingVertical: 6 },
  secret: { fontFamily: Platform.select({ ios: "Menlo", default: "monospace" }), fontSize: 15, backgroundColor: "#eaeef2", padding: 12, borderRadius: 10, letterSpacing: 1 },
});
