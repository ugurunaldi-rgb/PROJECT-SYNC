import { useState } from "react";
import { api, type ConnSecret } from "./api";
import { useCloudTerms } from "./extras";
import { t } from "./i18n";

// Connect an FTP/FTPS or SFTP server (a NAS, hosting account or company server).
// The server logs in once before saving, so a wrong password is reported here.
export default function ServerForm({ taken, onAdded }: { taken: string[]; onAdded: (name: string) => void }) {
  const [proto, setProto] = useState<"sftp" | "ftps" | "ftp">("sftp");
  const [f, setF] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const set = (k: string) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const { askTerms, termsDialog } = useCloudTerms((e) => setError((e as Error).message));
  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      const host = (f.host ?? "").trim().replace(/^s?ftps?:\/\//i, "").replace(/\/.*$/, "");
      let name = (f.name ?? "").trim() || host;
      for (let i = 2; taken.includes(name); i++) name = `${host} ${i}`;
      const meta: Record<string, string> = { host, username: (f.username ?? "").trim() };
      if (f.port?.trim()) meta.port = f.port.trim();
      if (f.folder?.trim()) meta.folder = f.folder.trim();
      const secret: ConnSecret = {};
      if (f.password) secret.password = f.password;
      if (proto === "sftp") {
        if (f.private_key?.trim()) secret.private_key = f.private_key.trim() + "\n";
        if (f.passphrase) secret.passphrase = f.passphrase;
        if (f.host_key?.trim()) meta.host_key = f.host_key.trim();
      } else if (proto === "ftps") {
        meta.tls = f.tls === "implicit" ? "implicit" : "explicit";
        if (f.insecure === "1") meta.tls_insecure = "1";
      }
      await api.createConnection(name, proto === "sftp" ? "sftp_login" : "ftp_login", meta, secret);
      setF({}); // the password leaves the page as soon as it is saved
      onAdded(name);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
    {termsDialog}
    <form onSubmit={(e) => { e.preventDefault(); askTerms((f.name ?? "").trim() || (f.host ?? "").trim(), submit); }}>
      <div className="grid">
        <label>
          {t("Protocol")}
          <select value={proto} onChange={(e) => setProto(e.target.value as typeof proto)}>
            <option value="sftp">{t("SFTP (SSH, recommended)")}</option>
            <option value="ftps">{t("FTPS (FTP encrypted with TLS)")}</option>
            <option value="ftp">{t("FTP (unencrypted)")}</option>
          </select>
        </label>
        <label>{t("Server address")}<input value={f.host ?? ""} onChange={set("host")} required placeholder="ftp.example.com" autoComplete="off" /></label>
        <label>{t("Port")}<input value={f.port ?? ""} onChange={set("port")} inputMode="numeric" placeholder={proto === "sftp" ? "22" : f.tls === "implicit" ? "990" : "21"} /></label>
        <label>{t("Username")}<input value={f.username ?? ""} onChange={set("username")} required autoComplete="off" /></label>
        <label>{t("Password")}<input type="password" value={f.password ?? ""} onChange={set("password")} required={proto !== "sftp" || !f.private_key} autoComplete="new-password" /></label>
        <label>{t("Start folder")}<input value={f.folder ?? ""} onChange={set("folder")} placeholder={t("empty = user's home folder")} /></label>
        <label>{t("Name")}<input value={f.name ?? ""} onChange={set("name")} placeholder={t("empty = server address")} /></label>
        {proto === "ftps" && (
          <label>
            {t("TLS mode")}
            <select value={f.tls ?? "explicit"} onChange={set("tls")}>
              <option value="explicit">{t("Explicit (AUTH TLS, port 21)")}</option>
              <option value="implicit">{t("Implicit (port 990)")}</option>
            </select>
          </label>
        )}
      </div>
      {proto === "sftp" && (
        <details className="small">
          <summary>{t("SSH key login / server fingerprint")}</summary>
          <div className="grid">
            <label>{t("Private key (PEM)")}<textarea rows={4} value={f.private_key ?? ""} onChange={set("private_key")} placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" /></label>
            <label>{t("Key passphrase")}<input type="password" value={f.passphrase ?? ""} onChange={set("passphrase")} autoComplete="off" /></label>
            <label>{t("Server fingerprint")}<input value={f.host_key ?? ""} onChange={set("host_key")} placeholder={t("SHA256:… (empty = saved on first connection)")} /></label>
          </div>
        </details>
      )}
      {proto === "ftps" && (
        <label className="check small"><input type="checkbox" checked={f.insecure === "1"} onChange={(e) => setF({ ...f, insecure: e.target.checked ? "1" : "" })} /> {t("Accept self-signed certificate")}</label>
      )}
      {proto === "ftp" && <p className="warn">{t("With plain FTP, your password and files travel over the network unencrypted. Choose SFTP or FTPS if your server supports it.")}</p>}
      <p className="hint">{t("We connect and sign in once before saving. Your password is stored encrypted on our servers and never shown again.")}</p>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>{busy ? t("Connecting…") : t("Connect and save")}</button>
    </form>
    </>
  );
}
