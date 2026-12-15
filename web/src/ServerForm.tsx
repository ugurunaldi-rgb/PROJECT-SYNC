import { useState, type FormEvent } from "react";
import { api, type ConnSecret } from "./api";

// Connect an FTP/FTPS or SFTP server (a NAS, hosting account or company server).
// The server logs in once before saving, so a wrong password is reported here.
export default function ServerForm({ taken, onAdded }: { taken: string[]; onAdded: (name: string) => void }) {
  const [proto, setProto] = useState<"sftp" | "ftps" | "ftp">("sftp");
  const [f, setF] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const set = (k: string) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const submit = async (e: FormEvent) => {
    e.preventDefault();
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
    <form onSubmit={submit}>
      <div className="grid">
        <label>
          Protokol
          <select value={proto} onChange={(e) => setProto(e.target.value as typeof proto)}>
            <option value="sftp">SFTP (SSH, önerilir)</option>
            <option value="ftps">FTPS (TLS ile şifreli FTP)</option>
            <option value="ftp">FTP (şifresiz)</option>
          </select>
        </label>
        <label>Sunucu adresi<input value={f.host ?? ""} onChange={set("host")} required placeholder="ftp.ornek.com" autoComplete="off" /></label>
        <label>Port<input value={f.port ?? ""} onChange={set("port")} inputMode="numeric" placeholder={proto === "sftp" ? "22" : f.tls === "implicit" ? "990" : "21"} /></label>
        <label>Kullanıcı adı<input value={f.username ?? ""} onChange={set("username")} required autoComplete="off" /></label>
        <label>Parola<input type="password" value={f.password ?? ""} onChange={set("password")} required={proto !== "sftp" || !f.private_key} autoComplete="new-password" /></label>
        <label>Başlangıç klasörü<input value={f.folder ?? ""} onChange={set("folder")} placeholder="boş = kullanıcının ana klasörü" /></label>
        <label>Ad<input value={f.name ?? ""} onChange={set("name")} placeholder="boş = sunucu adresi" /></label>
        {proto === "ftps" && (
          <label>
            TLS türü
            <select value={f.tls ?? "explicit"} onChange={set("tls")}>
              <option value="explicit">Açık (AUTH TLS, port 21)</option>
              <option value="implicit">Örtük (port 990)</option>
            </select>
          </label>
        )}
      </div>
      {proto === "sftp" && (
        <details className="small">
          <summary>SSH anahtarı ile giriş / sunucu parmak izi</summary>
          <div className="grid">
            <label>Özel anahtar (PEM)<textarea rows={4} value={f.private_key ?? ""} onChange={set("private_key")} placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" /></label>
            <label>Anahtar parolası<input type="password" value={f.passphrase ?? ""} onChange={set("passphrase")} autoComplete="off" /></label>
            <label>Sunucu parmak izi<input value={f.host_key ?? ""} onChange={set("host_key")} placeholder="SHA256:… (boş = ilk bağlantıda kaydedilir)" /></label>
          </div>
        </details>
      )}
      {proto === "ftps" && (
        <label className="check small"><input type="checkbox" checked={f.insecure === "1"} onChange={(e) => setF({ ...f, insecure: e.target.checked ? "1" : "" })} /> Kendinden imzalı sertifikayı kabul et</label>
      )}
      {proto === "ftp" && <p className="warn">Düz FTP'de parola ve dosyalar ağda şifresiz gider. Sunucunuz destekliyorsa SFTP veya FTPS seçin.</p>}
      <p className="hint">Kaydetmeden önce sunucuya bir kez bağlanıp giriş denenir. Parola sunucumuzda şifreli saklanır ve bir daha gösterilmez.</p>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>{busy ? "Bağlanılıyor…" : "Bağlan ve kaydet"}</button>
    </form>
  );
}
