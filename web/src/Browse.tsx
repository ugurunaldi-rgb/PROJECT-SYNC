import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, type Connection, type Entry } from "./api";
import { formatBytes } from "./Usage";
import { OrderBar, sortEntries, type Order } from "./extras";
import { t, tServer } from "./i18n";

// "12 GB free", or nothing for a cloud that does not say how much it holds.
export const freeText = (sp?: { total?: number; used?: number } | null) => (sp?.total ? t("{size} free", { size: formatBytes(Math.max(0, sp.total - (sp.used ?? 0))) }) : "");

// spaceText is how full a cloud is, with as much detail as it tells: what the
// used room is made of (only some clouds say) and what is left.
export function spaceText(sp: { used?: number; total?: number; files?: number; trash?: number; other?: number }) {
  const used = formatBytes(sp.used ?? 0);
  const made = [
    sp.files ? t("Files {files}", { files: formatBytes(sp.files) }) : "",
    sp.trash ? t("Recycle bin {trash}", { trash: formatBytes(sp.trash) }) : "",
    sp.other ? t("Gmail and Photos {other}", { other: formatBytes(sp.other) }) : "",
    freeText(sp),
  ].filter(Boolean).join(" · ");
  return (sp.total ? t("{used} used of {total}", { used, total: formatBytes(sp.total) }) : t("{used} used", { used })) + (made ? " (" + made + ")" : "");
}

export interface Spot { conn: string; folder: string }

// NewFolder is the "new folder" button with its name field.
export function NewFolder({ conn, folder, onDone }: { conn: string; folder: string; onDone: () => void }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const make = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!name.trim()) return;
    try { await api.makeFolder(conn, folder, name.trim()); setOpen(false); setName(""); setError(""); onDone(); }
    catch (err) { setError(tServer((err as Error).message)); }
  };
  if (!open) return <button type="button" className="secondary" onClick={() => setOpen(true)}>{t("New folder")}</button>;
  // Not a <form>: this sits inside the form of a new sync.
  return (
    <span className="new-folder">
      <input autoFocus value={name} maxLength={200} aria-label={t("Folder name")} placeholder={t("Folder name")} onChange={(e) => setName(e.target.value)}
        onKeyDown={(e) => { if (e.key === "Enter") make(e); if (e.key === "Escape") setOpen(false); }} />
      <button type="button" onClick={() => make()}>{t("Create")}</button>
      <button type="button" className="secondary" onClick={() => setOpen(false)}>{t("Cancel")}</button>
      {error && <span className="error" role="alert">{error}</span>}
    </span>
  );
}

// Browse shows one folder of a cloud with its folders and files. Folders open
// on a click; with onPick, rows can be ticked (paths below `base`).
export default function Browse({ label, conns, at, onChange, picked, onPick, onError, room }: {
  label: string; conns: Connection[]; at: Spot; onChange: (s: Spot) => void;
  picked?: string[]; onPick?: (only: string[], base: string) => void; onError: (e: unknown) => void; room?: boolean;
}) {
  // Where something is going: what is still free in each cloud that says so.
  const [spaces, setSpaces] = useState<Record<string, { total?: number; used?: number }>>({});
  const names = room ? conns.map((c) => c.name).join("\n") : "";
  useEffect(() => { for (const n of names ? names.split("\n") : []) api.space(n).then((r) => setSpaces((x) => ({ ...x, [n]: r })), () => undefined); }, [names]);
  const free = (n: string) => freeText(spaces[n]);
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [order, setOrder] = useState<Order>("name");
  const [back, setBack] = useState(false);
  // The folder the ticks belong to. It moves with the person until something is ticked.
  const [base, setBase] = useState(at.folder);
  const load = useCallback(() => {
    api.browse(at.conn, at.folder).then((r) => setEntries(r.entries), (e) => { onError(e); setEntries([]); });
  }, [at.conn, at.folder, onError]);
  useEffect(() => { setEntries(null); load(); }, [load]);
  const only = picked ?? [];
  useEffect(() => { if (only.length === 0) setBase(at.folder); }, [at.folder, at.conn, only.length]);

  const root = conns.find((c) => c.name === at.conn)?.root ?? "";
  const up = at.folder.includes("/") ? at.folder.slice(0, at.folder.lastIndexOf("/")) : "";
  const rel = (p: string) => (base ? p.slice(base.length + 1) : p);
  const covered = (p: string) => only.some((c) => p.startsWith(c + "/"));
  const toggle = (p: string) => onPick!(only.includes(p) ? only.filter((x) => x !== p) : [...only.filter((x) => !x.startsWith(p + "/")), p], base);
  const shown = sortEntries(entries ?? [], order, back);
  const here = shown.map((e) => rel(e.path));
  const all = here.length > 0 && here.every((p) => only.includes(p) || covered(p));
  const open = (path: string) => {
    // Going above the folder of the ticks: they are kept, read from the higher folder.
    if (only.length && path !== base && (!path || base.startsWith(path + "/"))) {
      const under = path ? base.slice(path.length + 1) : base;
      onPick!(only.map((c) => under + "/" + c), path);
      setBase(path);
    }
    onChange({ conn: at.conn, folder: path });
  };
  return (
    <div className="picker">
      <div className="picker-head">
        <strong>{label}</strong>
        <select value={at.conn} aria-label={label} onChange={(e) => { onPick?.([], ""); onChange({ conn: e.target.value, folder: conns.find((c) => c.name === e.target.value)?.root ?? "" }); }}>
          {conns.map((c) => <option key={c.name} value={c.name}>{[c.name, free(c.name)].filter(Boolean).join(" · ")}</option>)}
        </select>
      </div>
      <div className="picker-path">📂 {at.folder || t("Home")}</div>
      <div className="picker-tools">
        {conns.find((c) => c.name === at.conn)?.access !== "read" && <NewFolder conn={at.conn} folder={at.folder} onDone={load} />}
        {onPick && here.length > 0 && <button type="button" className="secondary" onClick={() => onPick(all ? only.filter((p) => !here.includes(p)) : [...only.filter((p) => !here.some((h) => p === h || p.startsWith(h + "/"))), ...here.filter((p) => !covered(p))], base)}>{all ? t("Clear these") : t("Select all")}</button>}
      </div>
      {shown.length > 1 && <OrderBar order={order} back={back} onChange={(o, b) => { setOrder(o); setBack(b); }} />}
      <ul className="files small-list">
        {at.folder && at.folder !== root && <li className="file"><button type="button" className="link" onClick={() => open(up)}>{t("⬆ Parent folder")}</button></li>}
        {entries === null ? <li className="muted">{t("Loading…")}</li> : entries.length === 0 ? <li className="muted">{t("Empty folder")}</li> :
          shown.map((e) => {
            const p = rel(e.path), inside = covered(p);
            return (
              <li key={e.path} className="file">
                {onPick && <input type="checkbox" aria-label={t("Tick {name}", { name: e.name })} checked={inside || only.includes(p)} disabled={inside || (only.length > 0 && !!base && !e.path.startsWith(base + "/"))} onChange={() => toggle(p)} />}
                {e.dir ? <button type="button" className="link name" onClick={() => open(e.path)}>📁 {e.name}</button> : <span className="name">📄 {e.name}</span>}
                {e.size > 0 && <span className="muted small">{formatBytes(e.size)}</span>}
              </li>
            );
          })}
      </ul>
      {onPick && <p className="muted small">{only.length ? t("Only {n} chosen items in {folder}", { n: only.length, folder: base || t("Home") }) : t("Everything in this folder is included. Tick to choose only some.")}</p>}
    </div>
  );
}
