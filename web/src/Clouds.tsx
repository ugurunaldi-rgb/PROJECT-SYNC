import { BrandLogo } from "./brands";
import { useCallback, useEffect, useState } from "react";
import { useLive } from "./live";
import { api, browsable, can, checkable, signInKind, type Connection, type Role } from "./api";
import { connLabel } from "./Connections";
import { connBrand } from "./CloudLogo";
import { SiteLink, inOrder, useCloudOrder, useCloudTerms } from "./extras";
import { formatBytes } from "./Usage";
import OneSpace from "./OneSpace";
import ServerForm from "./ServerForm";
import StorageForm from "./StorageForm";
import { t } from "./i18n";

// Customer-facing "My clouds": connect a cloud by signing in, see health, reconnect.
const providers: { id: "microsoft" | "google" | "google_photos" | "dropbox" | "box" | "yandex"; label: string; color: string; base: string }[] = [
  { id: "microsoft", label: "Microsoft OneDrive", color: "#0078d4", base: "OneDrive" },
  { id: "google", label: "Google Drive", color: "#1fa463", base: "Google Drive" },
  { id: "google_photos", label: "Google Photos", color: "#d9480f", base: "Google Photos" },
  { id: "dropbox", label: "Dropbox", color: "#0061ff", base: "Dropbox" },
  { id: "box", label: "Box", color: "#0061d5", base: "Box" },
  { id: "yandex", label: "Yandex Disk", color: "#e03e2f", base: "Yandex Disk" },
];

export default function Clouds({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [list, setList] = useState<Connection[] | null>(null);
  const [enabled, setEnabled] = useState({ microsoft: false, google: false, dropbox: false, box: false, yandex: false });
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");
  const [spaces, setSpaces] = useState<Record<string, string>>({});
  const { order, move } = useCloudOrder();
  const { askTerms, termsDialog } = useCloudTerms(onError);
  const load = useCallback(() => api.connections().then((r) => {
    setList(r.connections.filter((c) => browsable(c.kind) || c.kind === "onedrive_app"));
    setEnabled({ microsoft: r.microsoft_sign_in, google: r.google_sign_in, dropbox: !!r.dropbox_sign_in, box: !!r.box_sign_in, yandex: !!r.yandex_sign_in });
  }, onError), [onError]);
  useLive(["connections"], load);
  useEffect(() => {
    load();
    const q = new URLSearchParams(window.location.search);
    if (q.get("connected")) setNotice(t("\"{name}\" is connected. You can now see it on the Files screen.", { name: q.get("connected")! }));
    if (q.get("conn_error")) onError(new Error(t("Couldn't connect: {error}", { error: q.get("conn_error")! })));
    if (q.has("tab")) window.history.replaceState(null, "", window.location.pathname);
  }, [load, onError]);

  const names = list?.map((c) => c.name).join("\n") ?? "";
  useEffect(() => {
    for (const name of names ? names.split("\n") : []) {
      api.space(name).then((r) => {
        if (!r.known) return;
        const made = r.files || r.other ? " (" + t("Files {files} · Recycle bin {trash} · Gmail and Photos {other}", { files: formatBytes(r.files ?? 0), trash: formatBytes(r.trash ?? 0), other: formatBytes(r.other ?? 0) }) + ")" : "";
        setSpaces((x) => ({ ...x, [name]: (r.total ? t("{used} used of {total}", { used: formatBytes(r.used ?? 0), total: formatBytes(r.total) }) : t("{used} used", { used: formatBytes(r.used ?? 0) })) + made }));
      }, () => undefined);
    }
  }, [names]);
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

  const added = (n: string) => { setNotice(t("\"{name}\" is connected. You can now see it on the Files screen.", { name: n })); load(); window.scrollTo({ top: 0, behavior: "smooth" }); };
  const operate = can.operate(role);
  return (
    <>
      {termsDialog}
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <OneSpace conns={list ?? []} onError={onError} />
      <section className="card">
        <h2>{t("My clouds")}</h2>
        {list === null ? <p className="muted">{t("Loading…")}</p> : list.length === 0 ? (
          <p className="muted">{t("You haven't connected any clouds yet. Connect one below, then you'll see your folders on the Files screen.")}</p>
        ) : (
          <div className="cloud-grid">
            {inOrder(list, order).map((c, i, all) => (
              <div key={c.name} className="cloud-card">
                <div className="cloud-head">
                  <span className="cloud-dot" style={{ background: connBrand(c).color }} />
                  <div>
                    <strong>{c.name}</strong>
                    <div className="muted small">{connLabel(c)}{c.meta.account ? ` · ${c.meta.account}` : ""}</div>
                    {spaces[c.name] && <div className="muted small">{spaces[c.name]}</div>}
                    <SiteLink conn={c} />
                  </div>
                </div>
                <div className="cloud-foot">
                  {c.health === "reauth" ? <span className="badge reauth">{t("needs reconnecting")}</span>
                    : c.health === "error" ? <span className="badge error" title={c.health_error}>{t("error")}</span>
                    : <span className="badge ok">{t("connected")}</span>}
                  {c.access === "read" && <span className="badge">{t("view only")}</span>}
                  <span className="spacer" />
                  {all.length > 1 && <span className="order-move">
                    <button type="button" className="secondary" disabled={i === 0} aria-label={t("Move {name} left", { name: c.name })} onClick={() => move(all.map((x) => x.name), c.name, -1)}>←</button>
                    <button type="button" className="secondary" disabled={i === all.length - 1} aria-label={t("Move {name} right", { name: c.name })} onClick={() => move(all.map((x) => x.name), c.name, 1)}>→</button>
                  </span>}
                  {operate && (c.kind in signInKind || c.meta.signin) && <button className="secondary" onClick={() => reconnect(c)}>{t("Reconnect")}</button>}
                  {operate && !(c.kind in signInKind || c.meta.signin) && checkable(c) && <button className="secondary" onClick={() => api.checkConnection(c.name).then(() => load(), onError)}>{t("Test")}</button>}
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
              const ready = enabled[p.id === "google_photos" ? "google" : p.id];
              return (
                <button key={p.id} className="connect-btn" style={p.id === "google_photos" ? { background: "#fff", color: "#3c4043" } : undefined} disabled={!ready || busy !== ""} onClick={() => askTerms(p.label, () => connect(p))}>
                  {p.id === "google_photos" ? <BrandLogo id="gphotos_oauth" size={24} /> : <span className="cloud-dot" style={{ background: p.color }} />}
                  <span>{p.label}</span>
                  <small>{busy === p.id ? t("redirecting…") : ready ? t("Sign in") : t("disabled on server")}</small>
                </button>
              );
            })}
          </div>
          {can.manage(role) && list && (
            <>
              <StorageForm taken={list.map((c) => c.name)} onAdded={added} />
              <details className="server-add">
                <summary>{t("Connect an FTP / SFTP server")}</summary>
                <ServerForm taken={list.map((c) => c.name)} onAdded={added} />
              </details>
            </>
          )}
        </section>
      )}
    </>
  );
}
