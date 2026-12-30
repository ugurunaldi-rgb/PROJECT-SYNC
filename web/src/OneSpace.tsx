import { useEffect, useState } from "react";
import { api, type Connection, type Entry } from "./api";
import { formatBytes } from "./Usage";
import { t } from "./i18n";

// The clouds ticked on the Files page to work as one space, shown as one cloud
// until split apart: their room added up and their files in one list.
const saved = (): string[] => { try { const v = JSON.parse(localStorage.getItem("pool") ?? "null"); return Array.isArray(v) ? v : []; } catch { return []; } };

export default function OneSpace({ conns, onError, onSplit }: { conns: Connection[]; onError: (e: unknown) => void; onSplit?: () => void }) {
  const [pool, setPool] = useState(saved);
  const [path, setPath] = useState("");
  const [rows, setRows] = useState<(Entry & { conn: string })[] | null>(null);
  const [room, setRoom] = useState<{ free: number; total: number } | null>(null);
  const members = conns.filter((c) => pool.includes(c.name));
  const key = members.length >= 2 ? members.map((c) => c.name).join("\n") : "";

  useEffect(() => {
    if (!key) return;
    Promise.all(members.map((c) => api.space(c.name).catch(() => undefined))).then((all) => {
      const known = all.filter((s) => s?.known && s.total);
      setRoom(known.length ? { total: known.reduce((n, s) => n + s!.total!, 0), free: known.reduce((n, s) => n + s!.total! - (s!.used ?? 0), 0) } : null);
    });
  }, [key]);
  useEffect(() => {
    if (!key) return;
    let gone = false;
    setRows(null);
    // A folder that one cloud does not have is simply empty there.
    Promise.all(members.map((c) => api.browse(c.name, [c.root, path].filter(Boolean).join("/")).then(
      (r) => r.entries.map((e) => ({ ...e, conn: c.name })), (e) => { if (!path) onError(e); return []; },
    ))).then((all) => {
      if (gone) return;
      const flat = all.flat();
      const folders = new Map(flat.filter((e) => e.dir).map((e) => [e.name, e]));
      setRows([...folders.values(), ...flat.filter((e) => !e.dir)].sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name)));
    });
    return () => { gone = true; };
  }, [key, path]);

  if (!key) return null;
  const split = () => { try { localStorage.removeItem("pool"); } catch { /* private window */ } setPool([]); onSplit?.(); };
  return (
    <section className="card">
      <div className="row">
        <h2>{t("One space")}</h2>
        <button type="button" className="secondary" onClick={split}>{t("Split apart")}</button>
      </div>
      <p className="muted small">{members.map((c) => c.name).join(" + ")}{room && " · " + t("{free} free of {total}", { free: formatBytes(room.free), total: formatBytes(room.total) })}</p>
      {path && <button type="button" className="link" onClick={() => setPath(path.split("/").slice(0, -1).join("/"))}>← {path}</button>}
      {rows === null ? <p className="muted">{t("Loading…")}</p> : rows.length === 0 ? <p className="muted">{t("Empty folder")}</p> : (
        <ul className="tree">
          {rows.map((e) => (
            <li key={e.conn + e.path} className="tree-row">
              <span className={"ic " + (e.dir ? "ic-dir" : "ic-file")} aria-hidden />
              {e.dir ? <button type="button" className="pick" onClick={() => setPath(path ? path + "/" + e.name : e.name)}><span className="name">{e.name}</span></button> : <span className="pick"><span className="name">{e.name}</span></span>}
              {!e.dir && <span className="muted small">{e.conn} · {formatBytes(e.size)}</span>}
              {!e.dir && <a className="act" href={api.downloadURL(e.conn, e.path)} download aria-label={t("Download to your computer")}>↓</a>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
