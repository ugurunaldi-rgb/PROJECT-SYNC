import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import { api, browsable, can, type Connection, type Entry, type Pair, type Role } from "./api";
import PrivacyNote from "./PrivacyNote";
import { locale, t, tServer, type Key } from "./i18n";

// Customer "Syncs": pick two folders, a frequency and a direction.
// Schedules: "e:SECONDS" (interval) or "c:CRON" (cron in the browser's time zone).
const every: [string, Key][] = [["e:0", "Manual only"], ["e:3600", "Every hour"], ["e:21600", "Every 6 hours"], ["e:86400", "Every day"],
  ["c:0 2 * * *", "Nightly at 2:00 AM"], ["c:0 2 * * 1", "Mondays at 2:00 AM"], ["c:0 2 1 * *", "1st of each month at 2:00 AM"], ["e:604800", "Every week"]];
const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
const stripTZ = (c: string) => c.replace(/^CRON_TZ=\S+\s+/, "");
const everyLabel = (p: Pair) => {
  const known = every.find(([v]) => v === (p.cron ? "c:" + stripTZ(p.cron) : "e:" + p.every_seconds));
  if (known) return t(known[1]);
  return p.cron ? t("schedule: {cron}", { cron: stripTZ(p.cron.replace(/^@between \S+ \S+ /, "")) }) : t("every {n} min", { n: Math.round(p.every_seconds / 60) });
};

function FolderPicker({ label, conns, conn, folder, onChange, onError }: {
  label: string; conns: Connection[]; conn: string; folder: string;
  onChange: (conn: string, folder: string) => void; onError: (e: unknown) => void;
}) {
  const [entries, setEntries] = useState<Entry[] | null>(null);
  useEffect(() => {
    if (!conn) return;
    setEntries(null);
    api.browse(conn, folder).then((r) => setEntries(r.entries.filter((e) => e.dir)), (e) => { onError(e); setEntries([]); });
  }, [conn, folder, onError]);
  const up = folder.includes("/") ? folder.slice(0, folder.lastIndexOf("/")) : "";
  const root = conns.find((c) => c.name === conn)?.root ?? "";
  return (
    <div className="picker">
      <div className="picker-head">
        <strong>{label}</strong>
        <select value={conn} onChange={(e) => onChange(e.target.value, conns.find((c) => c.name === e.target.value)?.root ?? "")}>
          {conns.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
        </select>
      </div>
      <div className="picker-path">📂 {folder || t("Home")}</div>
      <ul className="files small-list">
        {folder && folder !== root && <li className="file up" onClick={() => onChange(conn, up)}>{t("⬆ Parent folder")}</li>}
        {entries === null ? <li className="muted">{t("Loading…")}</li> : entries.length === 0 ? <li className="muted">{t("No subfolders")}</li> :
          entries.map((e) => <li key={e.path} className="file" onClick={() => onChange(conn, e.path)}>📁 <span className="name">{e.name}</span></li>)}
      </ul>
    </div>
  );
}

function NewSync({ conns, onCreated, onError }: { conns: Connection[]; onCreated: () => void; onError: (e: unknown) => void }) {
  const first = conns[0], second = conns[Math.min(1, conns.length - 1)];
  const [src, setSrc] = useState({ conn: first.name, folder: first.root ?? "" });
  const [dst, setDst] = useState({ conn: second.name, folder: second.root ?? "" });
  const [name, setName] = useState("");
  const [when, setWhen] = useState("c:0 2 * * *");
  const [bisync, setBisync] = useState(false);
  const [busy, setBusy] = useState(false);
  const dstWritable = conns.find((c) => c.name === dst.conn)?.access !== "read";
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const base = name.trim() || `${src.folder.split("/").pop() || src.conn} → ${dst.conn}`;
      await api.create({
        name: base.replace(/[^\p{L}\p{N} ._-]/gu, " ").replace(/\s+/g, " ").trim().slice(0, 100),
        source_connection: src.conn, source_folder: src.folder, destination_connection: dst.conn, destination_folder: dst.folder,
        source: "", destination: "", every_seconds: when.startsWith("e:") ? Number(when.slice(2)) : 0,
        cron: when.startsWith("c:") ? `CRON_TZ=${tz} ${when.slice(2)}` : undefined, enabled: true, max_delete: -1, delete_missing: false,
        mode: bisync ? "bisync" : "mirror",
      });
      onCreated();
    } catch (err) {
      onError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="card" onSubmit={submit}>
      <h2>{t("New sync")}</h2>
      <p className="muted">{t("Choose two folders. New and changed files in the source are copied to the destination on your chosen schedule; nothing is deleted at the destination.")}</p>
      <div className="panes">
        <FolderPicker label={t("Source")} conns={conns} conn={src.conn} folder={src.folder} onChange={(c, f) => setSrc({ conn: c, folder: f })} onError={onError} />
        <FolderPicker label={t("Destination")} conns={conns} conn={dst.conn} folder={dst.folder} onChange={(c, f) => setDst({ conn: c, folder: f })} onError={onError} />
      </div>
      <div className="grid" style={{ marginTop: 12 }}>
        <label>{t("How often?")}
          <select value={when} onChange={(e) => setWhen(e.target.value)}>{every.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}</select>
        </label>
        <label>{t("Direction")}
          <select value={bisync ? "bi" : "one"} onChange={(e) => setBisync(e.target.value === "bi")}>
            <option value="one">{t("One-way: source to destination (backup)")}</option>
            <option value="bi">{t("Two-way: both sides kept in sync")}</option>
          </select>
        </label>
        <label>{t("Name (optional)")}<input value={name} maxLength={100} placeholder={t("e.g. Invoices backup")} onChange={(e) => setName(e.target.value)} /></label>
      </div>
      {!dstWritable && <p className="warn">{t("You have view-only access to the destination cloud. Choose a different destination.")}</p>}
      <div className="form-actions" style={{ marginTop: 12 }}>
        <button type="submit" disabled={busy || !dstWritable || (src.conn === dst.conn && src.folder === dst.folder)}>{t("Create sync")}</button>
      </div>
    </form>
  );
}

const status = (p: Pair) => p.active === "running" ? <span className="badge running">{t("running")}</span>
  : p.active === "queued" ? <span className="badge queued">{t("queued")}</span>
  : p.last_status === "ok" ? <span className="badge ok">{t("OK")}</span>
  : p.last_status === "error" ? <span className="badge error" title={p.last_error}>{t("error")}</span>
  : <span className="badge">{t("never run")}</span>;

export default function Syncs({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [pairs, setPairs] = useState<Pair[] | null>(null);
  const [conns, setConns] = useState<Connection[]>([]);
  const [adding, setAdding] = useState(false);
  const [notice, setNotice] = useState("");
  const load = useCallback(() => api.pairs().then(setPairs, onError), [onError]);
  useLive(["pairs"], load);
  useLive(["connections"], () => api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError));
  useEffect(() => {
    load();
    api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError);
    const id = setInterval(load, 15000);
    return () => clearInterval(id);
  }, [load, onError]);
  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try { await fn(); setNotice(msg); load(); } catch (e) { onError(e); }
  };
  const operate = can.operate(role);
  return (
    <>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <div className="row">
          <h2>{t("Syncs")}</h2>
          {operate && conns.length > 0 && !adding && <button onClick={() => setAdding(true)}>{t("+ New sync")}</button>}
        </div>
        {pairs === null ? <p className="muted">{t("Loading…")}</p> : pairs.length === 0 ? (
          <p className="muted">{conns.length === 0 ? t("First, connect at least one cloud on the My clouds screen.") : t("No syncs yet. Use \"New sync\" to pair two folders.")}</p>
        ) : (
          <ul className="sync-list">
            {pairs.map((p) => (
              <li key={p.name} className={p.enabled ? "" : "paused"}>
                <div>
                  <strong>{p.name}</strong> {status(p)}
                  <div className="muted small">{p.source_connection ?? p.source} → {p.destination_connection ?? p.destination} · {p.mode === "bisync" ? t("two-way") : t("one-way")} · {p.enabled ? everyLabel(p) : t("paused")}
                    {p.last_synced_at && " · " + t("last: {time}", { time: new Date(p.last_synced_at).toLocaleString(locale()) })}</div>
                  {p.last_status === "error" && p.last_error && <div className="err-short" title={p.last_error}>{tServer(p.last_error)}</div>}
                </div>
                {operate && (
                  <div className="form-actions">
                    <button className="secondary" onClick={() => act(() => api.run(p.name), t("Sync queued"))}>{t("Run now")}</button>
                    <button className="secondary" onClick={() => act(() => api.update({ ...p, enabled: !p.enabled }), p.enabled ? t("Paused") : t("Resumed"))}>{p.enabled ? t("Pause") : t("Resume")}</button>
                    {can.manage(role) && <button className="danger" onClick={() => window.confirm(t("Delete \"{name}\"? Your files won't be deleted.", { name: p.name })) && act(() => api.remove(p.name), t("Sync deleted"))}>{t("Delete")}</button>}
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
      <PrivacyNote />
      {adding && conns.length > 0 && <NewSync conns={conns} onError={onError} onCreated={() => { setAdding(false); setNotice(t("Sync created")); load(); }} />}
    </>
  );
}
