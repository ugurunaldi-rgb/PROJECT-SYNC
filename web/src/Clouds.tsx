import { useCallback, useEffect, useState } from "react";
import { useLive } from "./live";
import { api, browsable, can, signInKind, type Connection, type Role } from "./api";
import { kindLabel } from "./Connections";
import { go } from "./nav";
import ServerForm from "./ServerForm";

// Customer-facing "Bulutlarım": connect a cloud by signing in, see health, reconnect.
const providers: { id: "microsoft" | "google" | "dropbox" | "box"; label: string; color: string; base: string }[] = [
  { id: "microsoft", label: "Microsoft OneDrive", color: "#0078d4", base: "OneDrive" },
  { id: "google", label: "Google Drive", color: "#1fa463", base: "Google Drive" },
  { id: "dropbox", label: "Dropbox", color: "#0061ff", base: "Dropbox" },
  { id: "box", label: "Box", color: "#0061d5", base: "Box" },
];

const color: Record<string, string> = { onedrive_oauth: "#0078d4", onedrive_app: "#038387", gdrive_oauth: "#1fa463", dropbox_oauth: "#0061ff", box_oauth: "#0061d5", s3_keys: "#ff9900", s3_role: "#ff9900", azblob_connstr: "#0089d6", ftp_login: "#6e7781", sftp_login: "#24292f" };

export default function Clouds({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [list, setList] = useState<Connection[] | null>(null);
  const [enabled, setEnabled] = useState({ microsoft: false, google: false, dropbox: false, box: false });
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");
  const load = useCallback(() => api.connections().then((r) => {
    setList(r.connections.filter((c) => browsable(c.kind) || c.kind === "onedrive_app"));
    setEnabled({ microsoft: r.microsoft_sign_in, google: r.google_sign_in, dropbox: !!r.dropbox_sign_in, box: !!r.box_sign_in });
  }, onError), [onError]);
  useLive(["connections"], load);
  useEffect(() => {
    load();
    const q = new URLSearchParams(window.location.search);
    if (q.get("connected")) setNotice(`"${q.get("connected")}" bağlandı. Artık Dosyalar ekranında görebilirsiniz.`);
    if (q.get("conn_error")) onError(new Error(`Bağlanamadı: ${q.get("conn_error")}`));
    if (q.has("tab")) window.history.replaceState(null, "", window.location.pathname);
  }, [load, onError]);

  const connect = async (p: (typeof providers)[number]) => {
    const taken = new Set(list?.map((c) => c.name));
    let name = p.base;
    for (let i = 2; taken.has(name); i++) name = `${p.base} ${i}`;
    setBusy(p.id);
    try {
      const { url } = await api.startSignIn(name, p.id);
      window.location.assign(url);
    } catch (e) {
      onError(e);
      setBusy("");
    }
  };
  const reconnect = async (c: Connection) => {
    try {
      window.location.assign((await api.reconnect(c.name)).url);
    } catch (e) {
      onError(e);
    }
  };
  const remove = async (c: Connection) => {
    if (!window.confirm(`"${c.name}" kaldırılsın mı? Buluttaki dosyalarınız silinmez.`)) return;
    try {
      await api.deleteConnection(c.name);
      setNotice(`"${c.name}" kaldırıldı`);
      load();
    } catch (e) {
      onError(e);
    }
  };

  const operate = can.operate(role);
  return (
    <>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <h2>Bulutlarım</h2>
        {list === null ? <p className="muted">Yükleniyor…</p> : list.length === 0 ? (
          <p className="muted">Henüz bağlı bir bulutunuz yok. Aşağıdan bir tane bağlayın; ardından Dosyalar ekranında klasörlerinizi görürsünüz.</p>
        ) : (
          <div className="cloud-grid">
            {list.map((c) => (
              <div key={c.name} className="cloud-card">
                <div className="cloud-head">
                  <span className="cloud-dot" style={{ background: color[c.kind] ?? "#64748b" }} />
                  <div>
                    <strong>{c.name}</strong>
                    <div className="muted small">{kindLabel[c.kind]}{c.meta.account ? ` · ${c.meta.account}` : ""}</div>
                  </div>
                </div>
                <div className="cloud-foot">
                  {c.health === "reauth" ? <span className="badge reauth">yeniden bağlanmalı</span>
                    : c.health === "error" ? <span className="badge error" title={c.health_error}>hata</span>
                    : <span className="badge ok">bağlı</span>}
                  {c.access === "read" && <span className="badge">yalnızca görüntüleme</span>}
                  <span className="spacer" />
                  {operate && c.kind in signInKind && <button className="secondary" onClick={() => reconnect(c)}>Yeniden bağlan</button>}
                  {operate && (c.kind === "ftp_login" || c.kind === "sftp_login") && <button className="secondary" onClick={() => api.checkConnection(c.name).then(() => load(), onError)}>Test et</button>}
                  {can.manage(role) && c.used_by.length === 0 && <button className="danger" onClick={() => remove(c)}>Kaldır</button>}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
      {operate && (
        <section className="card">
          <h2>Yeni bulut bağla</h2>
          <p className="muted">Hesabınızla oturum açın ve izin verin. Parolanız bize gelmez; izni istediğiniz an bulut hesabınızdan geri alabilirsiniz.</p>
          <div className="connect-grid">
            {providers.map((p) => {
              const ready = enabled[p.id];
              return (
                <button key={p.id} className="connect-btn" disabled={!ready || busy !== ""} onClick={() => connect(p)}>
                  <span className="cloud-dot" style={{ background: p.color }} />
                  <span>{p.label}</span>
                  <small>{busy === p.id ? "yönlendiriliyor…" : ready ? "ile oturum aç" : "sunucuda kapalı"}</small>
                </button>
              );
            })}
          </div>
          {can.manage(role) && list && (
            <details className="server-add">
              <summary>FTP / SFTP sunucusu bağla</summary>
              <ServerForm taken={list.map((c) => c.name)} onAdded={(n) => { setNotice(`"${n}" bağlandı. Artık Dosyalar ekranında görebilirsiniz.`); load(); }} />
            </details>
          )}
          {can.manage(role) && (
            <p className="hint">Amazon S3, Azure Blob veya Google Cloud Storage için erişim anahtarı ile bağlantıyı{" "}
              <button className="link" onClick={() => go("/yonetim?tab=connections")}>Yönetim paneli → Bağlantılar</button> bölümünden ekleyin.</p>
          )}
        </section>
      )}
    </>
  );
}
