import { tx } from "../i18n";
import { useState } from "react";
import { Linking, Modal, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { api, type ConnKind } from "../api";
import { Tile, useBack } from "../browse";
import { useCloudTerms } from "../extras";
import { signUpPage } from "../signUp";
import { address, services, type Service } from "../services";
import { Button, colors, ErrorText, Field, H1, Muted } from "../ui";

type Pick = Service | "ftp" | "sftp";

// Storage added with a key or app password, and FTP/SFTP servers: the same
// forms as the website's (web/src/StorageForm.tsx, ServerForm.tsx).
export default function AddCloud({ taken, onClose, onAdded }: { taken: string[]; onClose: () => void; onAdded: (name: string) => void }) {
  const [pick, setPick] = useState<Pick | null>(null);
  const [f, setF] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const choose = (p: Pick | null) => { setPick(p); setError(""); setF(p && typeof p !== "string" ? { region: Object.keys(p.regions ?? {})[0] ?? "" } : {}); };
  const back = () => (pick ? choose(null) : onClose());
  const { askTerms, termsDialog } = useCloudTerms((e) => setError((e as Error).message));
  useBack(() => false, []);
  const field = (k: string, label: string, more: object = {}) => (
    <Field label={label} value={f[k] ?? ""} onChangeText={(v: string) => setF((was) => ({ ...was, [k]: v }))} autoCapitalize="none" autoCorrect={false} {...more} />
  );
  const free = (base: string) => { let n = base; for (let i = 2; taken.includes(n); i++) n = `${base} ${i}`; return n; };
  const save = async () => {
    if (!pick) return;
    setBusy(true);
    setError("");
    try {
      const meta: Record<string, string> = {};
      const secret: Record<string, string> = {};
      let name: string, kind: ConnKind;
      const t = (k: string) => (f[k] ?? "").trim();
      if (typeof pick === "string") {
        const host = t("host").replace(/^s?ftps?:\/\//i, "").replace(/\/.*$/, "");
        if (!host) throw new Error(tx("Enter the server address."));
        name = free(t("name") || host);
        kind = pick === "sftp" ? "sftp_login" : "ftp_login";
        Object.assign(meta, { host, username: t("username") }, t("port") && { port: t("port") }, t("folder") && { folder: t("folder") }, pick === "ftp" && { tls: "explicit" });
        if (f.password) secret.password = f.password;
      } else {
        name = free(t("name") || pick.name.replace(/[^\p{L}\p{N} ._-]+/gu, "").replace(/ +/g, " "));
        kind = pick.kind;
        Object.assign(meta, { service: pick.id, ...address(pick, f.region ?? "", f.ask ?? "") }, t("bucket") && { bucket: t("bucket") });
        if (kind === "webdav_login") {
          meta.username = t("username");
          if (t("folder")) meta.folder = "/" + t("folder").replace(/^\/+/, "");
          secret.password = f.password ?? "";
        } else if (kind === "s3_keys") Object.assign(secret, { access_key_id: t("key"), secret_access_key: t("secret") });
        else if (kind === "azblob_connstr") secret.connection_string = t("connection");
        else secret.service_account_json = t("json");
      }
      await api.createConnection(name, kind, meta, secret);
      onAdded(name);
    } catch (e) {
      setError(e instanceof TypeError ? tx("Check the address and try again.") : (e as Error).message);
      setBusy(false);
    }
  };
  const row = (key: string, name: string, p: Pick, conn: { kind: string; meta: Record<string, string> }) => (
    <Pressable key={key} accessibilityRole="button" onPress={() => choose(p)} style={st.row}><Tile conn={conn} size={36} /><Text style={st.name}>{name}</Text></Pressable>
  );
  const s = pick && typeof pick !== "string" ? pick : null;
  return (
    <Modal animationType="slide" onRequestClose={back}>
      <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
        <View style={st.head}>
          <Pressable accessibilityRole="button" hitSlop={12} onPress={back}><Text style={st.link}>{tx("← Back")}</Text></Pressable>
        </View>
        <ScrollView contentContainerStyle={{ padding: 16, gap: 12 }} keyboardShouldPersistTaps="handled">
          <H1>{!pick ? tx("Other services") : typeof pick === "string" ? tx("{0} server", [pick.toUpperCase()]) : pick.name}</H1>
          {!pick ? (
            <>
              {services.map((x) => row(x.id, x.name, x, { kind: x.kind, meta: { service: x.id } }))}
              {row("ftp", tx("FTP server"), "ftp", { kind: "ftp_login", meta: {} })}
              {row("sftp", tx("SFTP server"), "sftp", { kind: "sftp_login", meta: {} })}
            </>
          ) : (
            <>
              {s?.hint ? <Muted>{tx(s.hint)}</Muted> : null}
              {s?.keyUrl && <Pressable accessibilityRole="link" hitSlop={8} onPress={() => Linking.openURL(s.keyUrl!).catch(() => undefined)}><Text style={st.link}>{tx(s.pass === "App password" ? "Open the {0} app password page" : "Open {0} to get it", [s.name])} ↗</Text></Pressable>}
              {s && signUpPage(s.name) && <Pressable accessibilityRole="link" hitSlop={8} onPress={() => Linking.openURL(signUpPage(s.name)!).catch(() => undefined)}><Text style={st.link}>{tx("No account yet? Create one on the {0} website", [s.name])} ↗</Text></Pressable>}
              {typeof pick === "string" && <>{field("host", tx("Server address"))}{field("port", tx("Port (optional)"), { keyboardType: "number-pad" })}</>}
              {s?.regions && (
                <View style={st.chips}>{Object.entries(s.regions).map(([r, place]) => (
                  <Pressable key={r} accessibilityRole="radio" accessibilityState={{ checked: f.region === r }} onPress={() => setF({ ...f, region: r })} style={[st.chip, f.region === r && st.chipOn]}><Text style={[st.chipText, f.region === r && { color: colors.bg }]}>{tx(place)}</Text></Pressable>
                ))}</View>
              )}
              {s?.ask && field("ask", tx(s.ask.label), { placeholder: s.ask.placeholder })}
              {(!s || s.kind === "webdav_login") && <>{field("username", tx("Username or email"))}{field("password", tx("Password or app password"), { secureTextEntry: true })}{field("folder", tx("Start folder (optional)"))}</>}
              {s?.kind === "s3_keys" && <>{field("key", tx("Access key ID"))}{field("secret", tx("Secret access key"), { secureTextEntry: true })}</>}
              {s?.id === "s3_other" && field("region", tx("Region (optional)"), { placeholder: "us-east-1" })}
              {s?.kind === "azblob_connstr" && field("connection", tx("Connection string or SAS"), { secureTextEntry: true })}
              {s?.kind === "gcs_service_account" && field("json", tx("Service account key (JSON)"), { multiline: true })}
              {s && s.kind !== "webdav_login" && field("bucket", s.kind === "azblob_connstr" ? tx("Container (optional)") : tx("Bucket (optional)"))}
              {field("name", tx("Name (optional)"))}
              <Muted style={{ fontSize: 13 }}>{tx("We try the connection once before saving. Your key or password is stored encrypted on our servers and never shown again.")}</Muted>
              <ErrorText text={error} />
              <Button title={tx("Connect and save")} onPress={() => askTerms(typeof pick === "string" ? (f.host ?? "").trim() || pick.toUpperCase() : pick!.name, save)} busy={busy} />
              {termsDialog}
            </>
          )}
        </ScrollView>
      </SafeAreaView>
    </Modal>
  );
}

const st = StyleSheet.create({
  head: { paddingHorizontal: 16, paddingVertical: 8 },
  link: { color: colors.link, fontSize: 16, fontWeight: "600" },
  row: { flexDirection: "row", alignItems: "center", gap: 10, borderWidth: 1, borderColor: colors.line, borderRadius: 12, padding: 9 },
  name: { fontSize: 16, fontWeight: "700", color: colors.ink, flexShrink: 1 },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  chip: { borderWidth: 1, borderColor: colors.field, borderRadius: 18, paddingHorizontal: 12, paddingVertical: 8 },
  chipOn: { backgroundColor: colors.sun, borderColor: colors.sun },
  chipText: { color: colors.ink, fontSize: 14 },
});
