import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import { api, browsable, can, type Connection, type Entry, type Pair, type Role } from "./api";

// Customer "Syncs": pick two folders, a frequency and a direction.
// Schedules: "e:SECONDS" (interval) or "c:CRON" (cron in the browser's time zone).
const every: [string, string][] = [["e:0", "Manual only"], ["e:3600", "Every hour"], ["e:21600", "Every 6 hours"], ["e:86400", "Every day"],
  ["c:0 2 * * *", "Nightly at 2:00 AM"], ["c:0 2 * * 1", "Mondays at 2:00 AM"], ["c:0 2 1 * *", "1st of each month at 2:00 AM"], ["e:604800", "Every week"]];
const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
const stripTZ = (c: string) => c.replace(/^CRON_TZ=\S+\s+/, "");
const everyLabel = (p: Pair) => p.cron
  ? every.find(([v]) => v === "c:" + stripTZ(p.cron!))?.[1] ?? `schedule: ${stripTZ(p.cron)}`
  : every.find(([v]) => v === "e:" + p.every_seconds)?.[1] ?? `every ${Math.round(p.every_seconds / 60)} min`;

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
      <div className="picker-path">📂 {folder || "Home"}</div>
      <ul className="files small-list">
        {folder && folder !== root && <li className="file up" onClick={() => onChange(conn, up)}>⬆ Parent folder</li>}
        {entries === null ? <li className="muted">Loading…</li> : entries.length === 0 ? <li className="muted">No subfolders</li> :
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
      <h2>New sync</h2>
      <p className="muted">Choose two folders. New and changed files in the source are copied to the destination on your chosen schedule; nothing is deleted at the destination.</p>
      <div className="panes">
        <FolderPicker label="Source" conns={conns} conn={src.conn} folder={src.folder} onChange={(c, f) => setSrc({ conn: c, folder: f })} onError={onError} />
        <FolderPicker label="Destination" conns={conns} conn={dst.conn} folder={dst.folder} onChange={(c, f) => setDst({ conn: c, folder: f })} onError={onError} />
      </div>
      <div className="grid" style={{ marginTop: 12 }}>
        <label>How often?
          <select value={when} onChange={(e) => setWhen(e.target.value)}>{every.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select>
        </label>
        <label>Direction
          <select value={bisync ? "bi" : "one"} onChange={(e) => setBisync(e.target.value === "bi")}>
            <option value="one">One-way: source to destination (backup)</option>
            <option value="bi">Two-way: both sides kept in sync</option>
          </select>
        </label>
        <label>Name (optional)<input value={name} maxLength={100} placeholder="e.g. Invoices backup" onChange={(e) => setName(e.target.value)} /></label>
      </div>
      {!dstWritable && <p className="warn">You have view-only access to the destination cloud. Choose a different destination.</p>}
      <div className="form-actions" style={{ marginTop: 12 }}>
        <button type="submit" disabled={busy || !dstWritable || (src.conn === dst.conn && src.folder === dst.folder)}>Create sync</button>
      </div>
    </form>
  );
}

const status = (p: Pair) => p.active === "running" ? <span className="badge running">running</span>
  : p.active === "queued" ? <span className="badge queued">queued</span>
  : p.last_status === "ok" ? <span className="badge ok">OK</span>
  : p.last_status === "error" ? <span className="badge error" title={p.last_error}>error</span>
  : <span className="badge">never run</span>;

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
          <h2>Syncs</h2>
          {operate && conns.length > 0 && !adding && <button onClick={() => setAdding(true)}>+ New sync</button>}
        </div>
        {pairs === null ? <p className="muted">Loading…</p> : pairs.length === 0 ? (
          <p className="muted">{conns.length === 0 ? "First, connect at least one cloud on the My clouds screen." : "No syncs yet. Use \"New sync\" to pair two folders."}</p>
        ) : (
          <ul className="sync-list">
            {pairs.map((p) => (
              <li key={p.name} className={p.enabled ? "" : "paused"}>
                <div>
                  <strong>{p.name}</strong> {status(p)}
                  <div className="muted small">{p.source_connection ?? p.source} → {p.destination_connection ?? p.destination} · {p.mode === "bisync" ? "two-way" : "one-way"} · {p.enabled ? everyLabel(p) : "paused"}
                    {p.last_synced_at && ` · last: ${new Date(p.last_synced_at).toLocaleString("en-US")}`}</div>
                  {p.last_status === "error" && p.last_error && <div className="err-short" title={p.last_error}>{p.last_error}</div>}
                </div>
                {operate && (
                  <div className="form-actions">
                    <button className="secondary" onClick={() => act(() => api.run(p.name), "Sync queued")}>Run now</button>
                    <button className="secondary" onClick={() => act(() => api.update({ ...p, enabled: !p.enabled }), p.enabled ? "Paused" : "Resumed")}>{p.enabled ? "Pause" : "Resume"}</button>
                    {can.manage(role) && <button className="danger" onClick={() => window.confirm(`Delete "${p.name}"? Your files won't be deleted.`) && act(() => api.remove(p.name), "Sync deleted")}>Delete</button>}
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
      {adding && conns.length > 0 && <NewSync conns={conns} onError={onError} onCreated={() => { setAdding(false); setNotice("Sync created"); load(); }} />}
    </>
  );
}
