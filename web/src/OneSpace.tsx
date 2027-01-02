import { useEffect, useState } from "react";
import { api, type Connection, type Entry } from "./api";
import { formatBytes } from "./Usage";
import { ShareDialog, type ToShare } from "./Share";
import { trashes } from "./Files";
import { t } from "./i18n";
import { readPools } from "./pool";

// The spaces joined on the Files page: each shown as one cloud until split
// apart, its clouds' room added up and their files in one list.
// They are kept with the account, so the phone shows the same ones. What this
// browser saved on its own before is handed over once.
export async function loadPools(): Promise<string[][]> {
  const { spaces } = await api.spaces();
  if (spaces) return spaces;
  let own: string[][] = [];
  try { own = readPools(localStorage.getItem("pools"), localStorage.getItem("pool")); } catch { /* private window */ }
  if (own.length) await api.setSpaces(own);
  return own;
}
export const savePools = (v: string[][]) => api.setSpaces(v);

// OneSpaces is one card for each joined space.
export default function OneSpaces({ conns, onError }: { conns: Connection[]; onError: (e: unknown) => void }) {
  const [pools, setPools] = useState<string[][]>([]);
  useEffect(() => { loadPools().then(setPools, onError); }, []);
  return <>{pools.map((p) => <OneSpace key={p.join("\n")} pool={p} conns={conns} onError={onError} onSplit={() => { const next = pools.filter((x) => x !== p); savePools(next).catch(onError); setPools(next); }} />)}</>;
}

export function OneSpace({ pool, conns, onError, onSplit }: { pool: string[]; conns: Connection[]; onError: (e: unknown) => void; onSplit: () => void }) {
  const [path, setPath] = useState("");
  const [rows, setRows] = useState<(Entry & { conn: string })[] | null>(null);
  const [room, setRoom] = useState<{ free: number; total: number } | null>(null);
  const [again, setAgain] = useState(0); // asks the clouds again
  useEffect(() => { const id = setInterval(() => { if (document.visibilityState === "visible") setAgain((n) => n + 1); }, 15000); return () => clearInterval(id); }, []);
  const members = conns.filter((c) => pool.includes(c.name));
  // A folder of the joined space may sit on several clouds: each part gets a link.
  const [parts, setParts] = useState<Record<string, (Entry & { conn: string })[]>>({});
  const partsOf = (e: Entry & { conn: string }) => ((e.dir && parts[e.name]) || [e]).filter((p) => members.find((c) => c.name === p.conn)?.access !== "read");
  const [sharing, setSharing] = useState<ToShare | null>(null);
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
    // A folder that one cloud does not have is simply empty there.
    Promise.all(members.map((c) => api.browse(c.name, [c.root, path].filter(Boolean).join("/")).then(
      (r) => r.entries.map((e) => ({ ...e, conn: c.name })), (e) => { if (!path) onError(e); return []; },
    ))).then((all) => {
      if (gone) return;
      const flat = all.flat();
      const folders = new Map(flat.filter((e) => e.dir).map((e) => [e.name, e]));
      const where: Record<string, (Entry & { conn: string })[]> = {};
      for (const e of flat) if (e.dir) (where[e.name] ??= []).push(e);
      setParts(where);
      setRows([...folders.values(), ...flat.filter((e) => !e.dir)].sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name)));
    });
    return () => { gone = true; };
  }, [key, path, again]);
  useEffect(() => setRows(null), [key, path]);

  const erase = async (e: Entry & { conn: string }) => {
    const parts = partsOf(e), names = e.name, name = parts.map((p) => p.conn).join(" + ");
    const forever = parts.some((p) => !trashes.includes(members.find((c) => c.name === p.conn)?.kind ?? ""));
    if (!window.confirm(forever ? (e.dir ? t("Delete {names} from {name}? Folders are deleted with everything in them. They are deleted for good and cannot be undone.", { names, name }) : t("Delete {names} from {name}? They are deleted for good and cannot be undone.", { names, name })) : (e.dir ? t("Delete {names} from {name}? Folders are deleted with everything in them. They go to that cloud's recycle bin.", { names, name }) : t("Delete {names} from {name}? They go to that cloud's recycle bin.", { names, name })))) return;
    try {
      for (const p of parts) await api.deleteFiles(p.conn, p.dir ? [] : [p.path], p.dir ? [p.path] : [], !trashes.includes(members.find((c) => c.name === p.conn)?.kind ?? ""));
    } catch (x) { onError(x); }
    setAgain((n) => n + 1);
  };

  if (!key) return null;
  return (
    <section className="card">
      <div className="row">
        <h2>{t("One space")}</h2>
        <button type="button" className="secondary" onClick={onSplit}>{t("Split apart")}</button>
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
              {partsOf(e).length > 0 && <button type="button" className="row-share" onClick={() => { const [first, ...more] = partsOf(e); setSharing({ conn: first!.conn, path: first!.path, dir: first!.dir, more: more.map((m) => ({ path: m.path, dir: m.dir, conn: m.conn })) }); }}>{t("Share")}</button>}
              {partsOf(e).length > 0 && <button type="button" className="row-share" onClick={() => erase(e)}>{t("Delete")}</button>}
            </li>
          ))}
        </ul>
      )}
      {sharing && <ShareDialog item={sharing} onClose={() => setSharing(null)} onMade={() => undefined} />}
    </section>
  );
}
