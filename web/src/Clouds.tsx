import { useCallback, useEffect, useState } from "react";
import { useLive } from "./live";
import { api, browsable, can, signInKind, type Connection, type Role } from "./api";
import { kindLabel } from "./Connections";
import { go } from "./nav";
import ServerForm from "./ServerForm";
import { t } from "./i18n";

// Customer-facing "My clouds": connect a cloud by signing in, see health, reconnect.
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
    if (q.get("connected")) setNotice(t("\"{name}\" is connected. You can now see it on the Files screen.", { name: q.get("connected")! }));
    if (q.get("conn_error")) onError(new Error(t("Couldn't connect: {error}", { error: q.get("conn_error")! })));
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
    if (!window.confirm(t("Remove \"{name}\"? Your files in the cloud won't be deleted.", { name: c.name }))) return;
    try {
      await api.deleteConnection(c.name);
      setNotice(t("\"{name}\" removed", { name: c.name }));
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
        <h2>{t("My clouds")}</h2>
        {list === null ? <p className="muted">{t("Loading…")}</p> : list.length === 0 ? (
          <p className="muted">{t("You haven't connected any clouds yet. Connect one below, then you'll see your folders on the Files screen.")}</p>
        ) : (
          <div className="cloud-grid">
            {list.map((c) => (
              <div key={c.name} className="cloud-card">
                <div className="cloud-head">
                  <span className="cloud-dot" style={{ background: color[c.kind] ?? "#64748b" }} />
                  <div>
                    <strong>{c.name}</strong>
                    <div className="muted small">{t(kindLabel[c.kind])}{c.meta.account ? ` · ${c.meta.account}` : ""}</div>
                  </div>
                </div>
                <div className="cloud-foot">
                  {c.health === "reauth" ? <span className="badge reauth">{t("needs reconnecting")}</span>
                    : c.health === "error" ? <span className="badge error" title={c.health_error}>{t("error")}</span>
                    : <span className="badge ok">{t("connected")}</span>}
                  {c.access === "read" && <span className="badge">{t("view only")}</span>}
                  <span className="spacer" />
                  {operate && c.kind in signInKind && <button className="secondary" onClick={() => reconnect(c)}>{t("Reconnect")}</button>}
                  {operate && (c.kind === "ftp_login" || c.kind === "sftp_login") && <button className="secondary" onClick={() => api.checkConnection(c.name).then(() => load(), onError)}>{t("Test")}</button>}
                  {can.manage(role) && c.used_by.length === 0 && <button className="danger" onClick={() => remove(c)}>{t("Remove")}</button>}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
      {operate && (
        <section className="card">
          <h2>{t("Connect a new cloud")}</h2>
          <p className="muted">{t("Sign in with your account and grant access. We never see your password, and you can revoke access from your cloud account at any time.")}</p>
          <div className="connect-grid">
            {providers.map((p) => {
              const ready = enabled[p.id];
              return (
                <button key={p.id} className="connect-btn" disabled={!ready || busy !== ""} onClick={() => connect(p)}>
                  <span className="cloud-dot" style={{ background: p.color }} />
                  <span>{p.label}</span>
                  <small>{busy === p.id ? t("redirecting…") : ready ? t("Sign in") : t("disabled on server")}</small>
                </button>
              );
            })}
          </div>
          {can.manage(role) && list && (
            <details className="server-add">
              <summary>{t("Connect an FTP / SFTP server")}</summary>
              <ServerForm taken={list.map((c) => c.name)} onAdded={(n) => { setNotice(t("\"{name}\" is connected. You can now see it on the Files screen.", { name: n })); load(); }} />
            </details>
          )}
          {can.manage(role) && (
            <p className="hint">{t("To connect Amazon S3, Azure Blob, or Google Cloud Storage with an access key, go to")}{" "}
              <button className="link" onClick={() => go("/admin?tab=connections")}>{t("Admin panel → Connections")}</button>.</p>
          )}
        </section>
      )}
    </>
  );
}
