import { Fragment, useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import { api, can, connScheme, fmtBytes, type Connection, type Pair, type Preview, type Role, type RunRecord } from "./api";

const fmtTime = (s?: string) => (s ? new Date(s).toLocaleString("en-US") : "—");

function fmtEvery(sec: number) {
  if (!sec) return "Manual";
  if (sec % 3600 === 0) return `${sec / 3600} h`;
  if (sec % 60 === 0) return `${sec / 60} min`;
  return `${sec} s`;
}

type Form = { name: string; source: string; destination: string; every_minutes: number; cron: string; delete_missing: boolean; max_delete: number;
  source_connection: string; destination_connection: string; mode: "mirror" | "bisync"; conflict_policy: string;
  encryption_key: string; encrypted_side: "" | "destination" | "source" };
const EMPTY: Form = { name: "", source: "", destination: "", every_minutes: 0, cron: "", delete_missing: false, max_delete: -1,
  source_connection: "", destination_connection: "", mode: "mirror", conflict_policy: "", encryption_key: "", encrypted_side: "" };
const policies: Record<string, string> = { "": "Last writer wins", source_wins: "Source wins", target_wins: "Destination wins",
  keep_both: "Keep both" };
const toForm = (p: Pair): Form => ({ name: p.name, source: p.source, destination: p.destination,
  every_minutes: Math.round(p.every_seconds / 60), cron: p.cron ?? "", delete_missing: p.delete_missing, max_delete: p.max_delete,
  source_connection: p.source_connection ?? "", destination_connection: p.destination_connection ?? "",
  mode: p.mode ?? "mirror", conflict_policy: p.conflict_policy === "last_writer_wins" ? "" : p.conflict_policy ?? "",
  encryption_key: p.encryption_key ?? "", encrypted_side: p.encrypted_side ?? "" });

// ConnSelect offers the stored connections that can serve uri.
function ConnSelect({ label, uri, conns, value, onChange }: {
  label: string; uri: string; conns: Connection[]; value: string; onChange: (v: string) => void;
}) {
  const fit = conns.filter((c) => uri.startsWith(connScheme[c.kind]));
  useEffect(() => { if (value && conns.length && !fit.some((c) => c.name === value)) onChange(""); }, [value, fit, conns.length, onChange]);
  return (
    <label>
      {label}
      <select value={value} onChange={(e) => onChange(e.target.value)} disabled={fit.length === 0}>
        <option value="">Worker environment</option>
        {fit.map((c) => <option key={c.name} value={c.name}>{c.name}{c.health === "reauth" ? " (needs reconnect)" : ""}</option>)}
      </select>
    </label>
  );
}

// PairForm adds a pair, or edits one when `editing` is given (the name stays).
function PairForm({ editing, conns, onDone, onCancel }: {
  editing?: Pair; conns: Connection[]; onDone: (name: string) => void; onCancel?: () => void;
}) {
  const [form, setForm] = useState<Form>(editing ? toForm(editing) : EMPTY);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setForm((f) => ({ ...f, [k]: v }));
  const setSrcConn = useCallback((v: string) => set("source_connection", v), []);
  const setDstConn = useCallback((v: string) => set("destination_connection", v), []);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    const body = {
      name: form.name.trim(),
      source: form.source.trim(),
      destination: form.destination.trim(),
      every_seconds: form.cron.trim() ? 0 : form.every_minutes * 60,
      cron: form.cron.trim() || undefined,
      delete_missing: form.delete_missing,
      max_delete: form.max_delete,
      source_connection: form.source_connection || undefined,
      destination_connection: form.destination_connection || undefined,
      mode: form.mode,
      conflict_policy: form.mode === "bisync" ? form.conflict_policy || undefined : undefined,
      encryption_key: form.mode === "mirror" && form.encrypted_side ? form.encryption_key || undefined : undefined,
      encrypted_side: form.mode === "mirror" && form.encrypted_side ? form.encrypted_side : undefined,
    };
    try {
      if (editing) {
        await api.update({ ...editing, ...body });
      } else {
        await api.create({ ...body, enabled: true });
        setForm(EMPTY);
      }
      onDone(body.name);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className={editing ? "" : "card add"} onSubmit={submit}>
      <h2>{editing ? `Edit pair "${editing.name}"` : "New sync pair"}</h2>
      <div className="grid">
        <label>
          Name
          <input value={form.name} onChange={(e) => set("name", e.target.value)} required placeholder="documents-backup" disabled={!!editing} />
        </label>
        <label>
          Source
          <input value={form.source} onChange={(e) => set("source", e.target.value)} required placeholder="onedrive://me/Documents" />
        </label>
        <label>
          Destination
          <input value={form.destination} onChange={(e) => set("destination", e.target.value)} required placeholder="gdrive://root/Backup" />
        </label>
        <ConnSelect label="Source connection" uri={form.source.trim()} conns={conns} value={form.source_connection} onChange={setSrcConn} />
        <ConnSelect label="Destination connection" uri={form.destination.trim()} conns={conns} value={form.destination_connection} onChange={setDstConn} />
        <label>
          Interval (min; 0 = manual, at least 5)
          <input type="number" min={0} value={form.every_minutes} disabled={!!form.cron.trim()} onChange={(e) => set("every_minutes", Number(e.target.value))} />
        </label>
        <label>
          or schedule (cron)
          <input value={form.cron} className="mono" placeholder={`CRON_TZ=${Intl.DateTimeFormat().resolvedOptions().timeZone} 0 2 * * *`}
            onChange={(e) => set("cron", e.target.value)} />
        </label>
        <label>
          Direction
          <select value={form.mode} onChange={(e) => set("mode", e.target.value as Form["mode"])}>
            <option value="mirror">One-way (source → destination)</option>
            <option value="bisync">Two-way (source ↔ destination)</option>
          </select>
        </label>
        {form.mode === "bisync" && (
          <label>
            On conflict
            <select value={form.conflict_policy} onChange={(e) => set("conflict_policy", e.target.value)}>
              {Object.entries(policies).map(([v, l]) => <option key={v} value={v}>{l}</option>)}
            </select>
          </label>
        )}
        {form.mode === "mirror" && (
          <label>
            End-to-end encryption
            <select value={form.encrypted_side} onChange={(e) => set("encrypted_side", e.target.value as Form["encrypted_side"])}>
              <option value="">None</option>
              <option value="destination">Write encrypted to destination (backup)</option>
              <option value="source">Source is encrypted: decrypt while copying (restore)</option>
            </select>
          </label>
        )}
        {form.mode === "mirror" && form.encrypted_side && (
          <label>
            Encryption key
            <select value={form.encryption_key} onChange={(e) => set("encryption_key", e.target.value)} required>
              <option value="">Select…</option>
              {conns.filter((c) => c.kind === "encryption_key").map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
            </select>
          </label>
        )}
        {form.mode === "mirror" && <label className="check">
          <input type="checkbox" checked={form.delete_missing} onChange={(e) => set("delete_missing", e.target.checked)} />
          Delete from destination what was deleted from source
        </label>}
        <label>
          Delete limit (-1 = none)
          <input type="number" min={-1} value={form.max_delete} onChange={(e) => set("max_delete", Number(e.target.value))} />
        </label>
      </div>
      {form.mode === "bisync" && <p className="hint">Two-way: new, changed and deleted files on either side are synced to the other. If the same file changed on both sides, the selected rule applies; the losing version is not deleted but copied to the .conflict/ folder.</p>}
      <p className="hint">
        {editing
          ? "If the source or destination changes, the next run compares the folders from scratch; files in the clouds are not deleted (unless deletion is on)."
          : "Supported addresses: s3://, gs://, az://, onedrive://, gdrive://, local path. Without a connection, the credentials in the worker environment are used; add connections on the \"Connections\" tab."}
      </p>
      {error && <p className="error">{error}</p>}
      <div className="form-actions">
        <button type="submit" disabled={busy}>{editing ? "Save" : "Add"}</button>
        {onCancel && <button type="button" className="secondary" onClick={onCancel}>Cancel</button>}
      </div>
    </form>
  );
}

const fmtDur = (a: string, b: string) => {
  const s = Math.max(0, Math.round((new Date(b).getTime() - new Date(a).getTime()) / 1000));
  return s < 60 ? `${s} s` : s < 3600 ? `${Math.floor(s / 60)} min ${s % 60} s` : `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`;
};
const trigger: Record<string, string> = { full: "full", approved: "deletes approved" };

// Runs is the pair's run history: duration, what moved, and per-file errors.
function Runs({ name }: { name: string }) {
  const [runs, setRuns] = useState<RunRecord[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api.history(name).then(setRuns, (e: Error) => setError(e.message));
  }, [name]);
  if (error) return <p className="error">{error}</p>;
  if (!runs) return <p className="muted">Loading…</p>;
  if (!runs.length) return <p className="muted">No completed runs yet.</p>;
  return (
    <table className="runs">
      <thead>
        <tr><th>Started</th><th>Duration</th><th>Status</th><th>Type</th><th>Copied</th><th>Deleted</th><th>Up to date</th><th>Error</th></tr>
      </thead>
      <tbody>
        {runs.map((r) => (
          <tr key={r.id}>
            <td>{fmtTime(r.started_at)}</td>
            <td>{fmtDur(r.started_at, r.finished_at)}</td>
            <td><span className={`badge ${r.status}`}>{r.status === "ok" ? "success" : "error"}</span></td>
            <td>{r.mode === "delta" ? "incremental" : r.mode === "full" ? "full scan" : "—"}{r.trigger && <span className="tag">{trigger[r.trigger] ?? r.trigger}</span>}</td>
            <td>{r.objects_copied} ({fmtBytes(r.bytes_copied)})</td>
            <td>{r.objects_deleted}</td>
            <td>{r.objects_skipped}</td>
            <td className="err">
              {r.error}
              {!!r.conflicts?.length && (
                <details><summary>{r.conflicts.length} conflict(s)</summary>
                  <ul className="keys">{r.conflicts.map((c) => <li key={c.key}><b>{c.key}</b>: {c.winner === "source" ? "source" : "destination"} won{c.saved && `, loser: ${c.saved}`}</li>)}</ul>
                </details>
              )}
              {r.failed_objects && Object.keys(r.failed_objects).length > 0 && (
                <details><summary>{r.objects_failed} file(s) failed</summary>
                  <ul className="keys">{Object.entries(r.failed_objects).map(([k, v]) => <li key={k}><b>{k}</b>: {v}</li>)}</ul>
                </details>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

// PreviewView shows what the next run would do (dry run), with the estimated egress cost.
function PreviewView({ name, canApprove, onApprove, onClose }: {
  name: string; canApprove: boolean; onApprove: () => void; onClose: () => void;
}) {
  const [pv, setPv] = useState<Preview | null>(null);
  const [error, setError] = useState("");
  useEffect(() => { api.preview(name).then(setPv, (e: Error) => setError(e.message)); }, [name]);
  if (error) return <p className="error">Preview failed: {error}</p>;
  if (!pv) return <p className="muted">Preparing preview (listing files, nothing is changed)…</p>;
  const cost = pv.egress_usd_per_gb ? `≈ $${pv.estimated_cost_usd.toFixed(2)} (source egress fee $${pv.egress_usd_per_gb}/GB)` : "No egress fee for the source";
  return (
    <div className="preview">
      <h3>Preview: next run</h3>
      <p>
        <b>{pv.copy_count}</b> file(s) to copy ({fmtBytes(pv.copy_bytes)}{pv.unknown_sizes ? `; the size of ${pv.unknown_sizes} file(s) is known only on export` : ""}),{" "}
        <b>{pv.delete_count}</b> file(s) to delete, {pv.skip_count} file(s) already up to date. {cost}.
      </p>
      {pv.delete_blocked && (
        <p className="warn">
          The number of deletes exceeds the limit (more than 10% of {pv.synced_objects} synced files, or the pair's own limit): the scheduled run will stop and wait for approval.
          {canApprove && <> <button className="danger" onClick={onApprove}>Approve deletes and run</button></>}
        </p>
      )}
      {pv.copy.length > 0 && <details><summary>To copy</summary><ul className="keys">{pv.copy.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {!!pv.copy_back?.length && <details><summary>To copy from destination to source</summary><ul className="keys">{pv.copy_back.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {!!pv.delete_src?.length && <details open><summary>To delete from source</summary><ul className="keys">{pv.delete_src.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {!!pv.conflicts?.length && <details open><summary>Conflicts (changed on both sides)</summary><ul className="keys">{pv.conflicts.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {pv.delete.length > 0 && <details open><summary>To delete</summary><ul className="keys">{pv.delete.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      <button className="secondary" onClick={onClose}>Close</button>
    </div>
  );
}

function Status({ p, conns }: { p: Pair; conns: Map<string, Connection> }) {
  const bad = [p.source_connection, p.destination_connection]
    .map((n) => (n ? conns.get(n) : undefined))
    .filter((c): c is Connection => !!c && c.health === "reauth");
  return (
    <>
      {!p.enabled ? <span className="badge paused">paused</span>
        : p.active === "running" ? <span className="badge running">running…</span>
        : p.active === "queued" ? <span className="badge queued">queued</span>
        : p.last_status ? <span className={`badge ${p.last_status}`}>{p.last_status === "ok" ? "success" : "error"}</span>
        : <span className="muted">not run yet</span>}
      {p.last_status === "error" && p.last_error && <div className="err-short" title={p.last_error}>
        {p.last_error.includes("too many deletes") ? "Too many deletes planned: awaiting approval (Preview)" : p.last_error}</div>}
      {bad.map((c) => <div key={c.name} className="warn">The session for connection "{c.name}" has expired: reconnect it on the Connections tab.</div>)}
    </>
  );
}

function Transfer({ p }: { p: Pair }) {
  const t = p.last_transfer;
  if (!t) return <span className="muted">—</span>;
  const parts = [`${t.objects_copied} file(s)`, t.objects_deleted ? `${t.objects_deleted} delete(s)` : ""].filter(Boolean).join(", ");
  return <>{fmtBytes(t.bytes)}<div className="muted small">{parts} · {fmtTime(t.at)}</div></>;
}

export default function Pairs({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [pairs, setPairs] = useState<Pair[]>([]);
  const [conns, setConns] = useState<Connection[]>([]);
  const [open, setOpen] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const [previewing, setPreviewing] = useState<string | null>(null);
  const [notice, setNotice] = useState("");
  const handle = onError;

  const load = useCallback(() => {
    api.pairs().then(setPairs, handle);
    api.connections().then((r) => setConns(r.connections), () => setConns([]));
  }, [handle]);
  useLive(["pairs", "connections"], load);

  useEffect(() => {
    load();
    const t = setInterval(load, 5_000);
    return () => clearInterval(t);
  }, [load]);

  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try {
      await fn();
      setNotice(msg);
      load();
    } catch (e) {
      handle(e);
    }
  };
  const runNow = (p: Pair, full = false) => act(async () => {
    const r = await api.run(p.name, full);
    if (r.already_queued) throw new Error(`"${p.name}" is already queued or running`);
  }, full ? `"${p.name}" started with a full comparison` : `"${p.name}" started`);
  const approve = (p: Pair) => confirm(`Approve the planned deletes for "${p.name}"? Files in the destination will be deleted.`) &&
    act(async () => { await api.run(p.name, false, true); setPreviewing(null); }, `"${p.name}" started with deletes approved`);
  const operate = can.operate(role);
  const byName = new Map(conns.map((c) => [c.name, c]));

  return (
    <>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <h2>Sync pairs</h2>
        {pairs.length === 0 ? (
          <p className="muted">No pairs yet.{operate && " Add one below."}</p>
        ) : (
          <table>
            <thead>
              <tr><th>Name</th><th>Source → Destination</th><th>Interval</th><th>Last sync</th><th>Last transfer</th><th>Status</th><th /></tr>
            </thead>
            <tbody>
              {pairs.map((p) => (
                <Fragment key={p.name}>
                  <tr className={p.enabled ? "" : "paused"}>
                    <td><button className="link" onClick={() => setOpen(open === p.name ? null : p.name)} title="Run history">{p.name}</button></td>
                    <td className="uri">{p.source}{p.source_connection && <span className="tag">{p.source_connection}</span>} {p.mode === "bisync" ? "↔" : "→"} {p.destination}{p.destination_connection && <span className="tag">{p.destination_connection}</span>}{p.delete_missing && <span className="tag">deletes on</span>}{p.encrypted_side && <span className="tag">🔒 {p.encryption_key}</span>}</td>
                    <td title={p.next_run_at ? "Next: " + new Date(p.next_run_at).toLocaleString("en-US") : undefined}>{p.cron ? p.cron.replace(/^CRON_TZ=\S+\s+/, "cron ") : fmtEvery(p.every_seconds)}</td>
                    <td>{fmtTime(p.last_synced_at)}</td>
                    <td><Transfer p={p} /></td>
                    <td><Status p={p} conns={byName} /></td>
                    <td className="actions">
                      {operate && <>
                      <button onClick={() => runNow(p)} disabled={!p.enabled || p.active === "running"}>Run now</button>
                      <button className="secondary" onClick={() => runNow(p, true)} disabled={!p.enabled || p.active === "running"} title="Compares all files from scratch">Full</button>
                      <button className="secondary" onClick={() => setPreviewing(previewing === p.name ? null : p.name)} title="Shows what will happen without changing anything">Preview</button>
                      <button className="secondary" onClick={() => setEditing(editing === p.name ? null : p.name)}>Edit</button>
                      <button className="secondary" onClick={() => act(() => api.update({ ...p, enabled: !p.enabled }), p.enabled ? "Paused" : "Resumed")}>
                        {p.enabled ? "Pause" : "Resume"}
                      </button>
                      </>}
                      {can.manage(role) && <button className="danger" onClick={() => confirm(`Delete pair "${p.name}" and its sync history? Files in the clouds are not deleted.`) && act(() => api.remove(p.name), "Deleted")}>Delete</button>}
                    </td>
                  </tr>
                  {previewing === p.name && (
                    <tr>
                      <td colSpan={7}>
                        <PreviewView name={p.name} canApprove={can.manage(role)} onApprove={() => approve(p)} onClose={() => setPreviewing(null)} />
                      </td>
                    </tr>
                  )}
                  {editing === p.name && (
                    <tr className="editing">
                      <td colSpan={7}>
                        <PairForm editing={p} conns={conns} onCancel={() => setEditing(null)}
                          onDone={(n) => { setEditing(null); setNotice(`"${n}" updated`); load(); }} />
                      </td>
                    </tr>
                  )}
                  {open === p.name && (
                    <tr>
                      <td colSpan={7}>
                        {p.last_error && <p className="error">Last error: {p.last_error}</p>}
                        <Runs name={p.name} />
                      </td>
                    </tr>
                  )}
                </Fragment>
              ))}
            </tbody>
          </table>
        )}
      </section>
      {operate && <PairForm conns={conns} onDone={() => { setNotice("Pair added"); load(); }} />}
    </>
  );
}
