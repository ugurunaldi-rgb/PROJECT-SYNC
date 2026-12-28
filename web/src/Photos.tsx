import { useEffect, useRef, useState } from "react";
import { api, type Entry } from "./api";
import { BrandLogo } from "./brands";
import { formatBytes } from "./Usage";
import { t } from "./i18n";

interface Photo extends Entry { conn: string }
type Look = "small" | "list" | "large" | "detail";
const looks = { small: "Small", list: "List", large: "Large", detail: "Details" } as const;
const keyOf = (p: Photo) => `${p.conn}\u0000${p.path}`;
const folderOf = (p: Photo) => [p.conn, ...p.path.split("/").slice(0, -1)].join(" › ");
const sum = (l: Photo[]) => l.reduce((n, p) => n + Math.max(p.size, 0), 0);

// FolderPick: choosing a folder of one cloud, one level at a time.
export function FolderPick({ conn, path, onChange }: { conn: string; path: string; onChange: (path: string) => void }) {
  const [list, setList] = useState<Entry[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    setList(null);
    setError("");
    api.browse(conn, path).then((r) => { if (live) setList(r.entries); }, (e) => { if (live) { setList([]); setError((e as Error).message); } });
    return () => { live = false; };
  }, [conn, path]);
  const up = path.split("/").slice(0, -1).join("/");
  return (
    <div className="folder-pick">
      <p>{[conn, ...path.split("/")].filter(Boolean).join(" › ")} {path && <button type="button" className="link" onClick={() => onChange(up)}>{t("Parent folder")}</button>}</p>
      <ul>
        {list?.filter((e) => e.dir).map((e) => <li key={e.path}><button type="button" className="link" onClick={() => onChange(e.path)}>📁 {e.name}</button></li>)}
        {list?.filter((e) => !e.dir).slice(0, 50).map((e) => <li key={e.path} className="muted">{e.name}</li>)}
      </ul>
      {list === null && <p className="muted">{t("Searching…")}</p>}
      {error && <p className="error">{error}</p>}
    </div>
  );
}

// Photos looks for the photos and videos of the other clouds; the ones ticked
// are copied into one folder. Nothing is moved or deleted.
export function Photos({ clouds, sources, brandOf, onCopy, onError }: {
  clouds: string[]; sources: string[]; brandOf: (conn: string) => string; // clouds: may be written to
  onCopy: (from: string, paths: string[], to: { conn: string; path: string }) => void; onError: (e: unknown) => void;
}) {
  const [open, setOpen] = useState(false);
  const [toConn, setTo] = useState("");
  const [folder, setFolder] = useState(() => t("Photos"));
  const [choosing, setChoosing] = useState(false);
  const [chosen, setChosen] = useState(false); // the suggested "Photos" folder may not exist yet
  const [from, setFrom] = useState("");
  const [found, setFound] = useState<Photo[] | null>(null);
  const [waiting, setWaiting] = useState<string[]>([]);
  const [notes, setNotes] = useState({ already: 0, more: [] as string[], failed: [] as string[] });
  const [ticked, setTicked] = useState<Set<string>>(new Set());
  const [look, setLook] = useState<Look>(() => (localStorage.getItem("look") as Look) || "list");
  const run = useRef(0);
  const target = toConn || clouds[0];
  if (!clouds.length) return null;
  if (!open) {
    return <section className="search dupes"><button type="button" className="secondary" onClick={() => setOpen(true)}>{t("Gather my photos")}</button></section>;
  }
  const reset = () => { run.current++; setFound(null); setWaiting([]); setTicked(new Set()); };
  // Each cloud answers on its own, so what is found shows as it arrives.
  const search = () => {
    reset();
    const id = run.current;
    const clean = folder.replace(/^\/+|\/+$/g, "");
    const list = sources.filter((n) => n !== target && (!from || n === from));
    setFound([]);
    setNotes({ already: 0, more: [], failed: [] });
    setWaiting(list);
    for (const cloud of list) {
      api.photos(target, clean, cloud).then((r) => {
        if (id !== run.current) return;
        const got = r.sources.filter((s) => s.connection === cloud).flatMap((s) => s.items.map((e) => ({ ...e, conn: cloud })));
        setFound((x) => [...(x ?? []), ...got]);
        setNotes((n) => ({ already: n.already + r.already, more: [...n.more, ...r.more.filter((c) => c === cloud)], failed: [...n.failed, ...r.failed.filter((c) => c === cloud)] }));
      }, (e) => {
        if (id !== run.current) return;
        setNotes((n) => ({ ...n, failed: [...n.failed, cloud] }));
        onError(e);
      }).finally(() => { if (id === run.current) setWaiting((w) => w.filter((c) => c !== cloud)); });
    }
  };
  const set = (keys: string[], on: boolean) => setTicked((x) => {
    const n = new Set(x);
    for (const k of keys) if (on) n.add(k); else n.delete(k);
    return n;
  });
  const folders = new Map<string, Photo[]>();
  for (const p of found ?? []) folders.set(folderOf(p), [...(folders.get(folderOf(p)) ?? []), p]);
  const picked = (found ?? []).filter((p) => ticked.has(keyOf(p)));
  const copy = () => {
    const to = { conn: target, path: folder.replace(/^\/+|\/+$/g, "") };
    for (const cloud of new Set(picked.map((p) => p.conn))) {
      const paths = picked.filter((p) => p.conn === cloud).map((p) => p.path);
      for (let i = 0; i < paths.length; i += 1000) onCopy(cloud, paths.slice(i, i + 1000), to);
    }
    setFound((x) => x && x.filter((p) => !ticked.has(keyOf(p))));
    setTicked(new Set());
  };
  return (
    <section className="search found">
      <p>{t("Photos and videos from your other clouds are copied into one folder. The originals stay where they are.")} <button type="button" className="link" onClick={() => { setOpen(false); reset(); }}>{t("Close")}</button></p>
      <p className="search-in">{t("Look in")}{": "}
        {["", ...sources.filter((n) => n !== target)].map((n) => <button key={n} type="button" className="secondary" aria-pressed={from === n} onClick={() => { setFrom(n); reset(); }}>{n || t("All clouds")}</button>)}
      </p>
      <form onSubmit={(e) => { e.preventDefault(); search(); }}>
        <select value={target} onChange={(e) => { setTo(e.target.value); setFolder(""); setChosen(true); reset(); }} aria-label={t("To here")}>{clouds.map((c) => <option key={c}>{c}</option>)}</select>
        <input value={folder} onChange={(e) => { setFolder(e.target.value); setChosen(true); reset(); }} aria-label={t("Folder")} placeholder={t("Folder")} />
        <button type="button" className="secondary" aria-expanded={choosing} onClick={() => setChoosing(!choosing)}>{t("Choose folder")}</button>
        <button type="submit" disabled={waiting.length > 0}>{waiting.length ? t("Searching…") : t("Look")}</button>
      </form>
      {choosing && <FolderPick conn={target} path={chosen ? folder : ""} onChange={(p) => { setFolder(p); setChosen(true); reset(); }} />}
      {waiting.length > 0 && <p role="status">{t("Still looking in {clouds}…", { clouds: waiting.join(", ") })}</p>}
      {found?.length === 0 && waiting.length === 0 && <p role="status">{t("No new photos to copy.")}</p>}
      {notes.already > 0 && <p className="muted">{t("{n} are already there or repeated, so they are skipped.", { n: notes.already })}</p>}
      {notes.more.length > 0 && <p className="muted">{t("Not everything in {clouds} was looked at.", { clouds: notes.more.join(", ") })}</p>}
      {notes.failed.length > 0 && <p className="error">{t("Could not search in {clouds}.", { clouds: notes.failed.join(", ") })}</p>}
      {!!found?.length && (
        <>
          <p><select value={look} aria-label={t("View")} onChange={(e) => { setLook(e.target.value as Look); localStorage.setItem("look", e.target.value); }}>{(Object.keys(looks) as Look[]).map((k) => <option key={k} value={k}>{t(looks[k])}</option>)}</select></p>
          {[...folders].sort(([a], [b]) => a.localeCompare(b)).map(([name, list]) => (
            <div key={name} className="photo-folder">
              <label><input type="checkbox" checked={list.every((p) => ticked.has(keyOf(p)))} onChange={(e) => set(list.map(keyOf), e.target.checked)} />
                <BrandLogo id={brandOf(list[0].conn)} size={18} /> <strong>{name}</strong> <span className="muted">{t("{n} photos and videos", { n: list.length })} · {formatBytes(sum(list))}</span></label>
              <ul className={`photos-${look}`}>
                {list.map((p) => (
                  <li key={p.path}><label>
                    <input type="checkbox" checked={ticked.has(keyOf(p))} onChange={(e) => set([keyOf(p)], e.target.checked)} />
                    {look !== "small" && /\.(jpe?g|png|gif)$/i.test(p.name) && p.size <= 12 * 1024 * 1024 && <img loading="lazy" alt="" onError={(e) => { e.currentTarget.style.visibility = "hidden"; }} src={`/api/v1/connections/${encodeURIComponent(p.conn)}/thumb?path=${encodeURIComponent(p.path)}`} />}
                    <span>{p.name}</span>
                    {look === "detail" && p.modified && <span className="muted">{new Date(p.modified).toLocaleString()}</span>}
                    <span className="muted">{p.size >= 0 ? formatBytes(p.size) : ""}</span>
                  </label></li>
                ))}
              </ul>
            </div>
          ))}
        </>
      )}
      {picked.length > 0 && <p className="photo-go"><button type="button" onClick={copy}>{t("Copy")} · {t("{n} photos and videos", { n: picked.length })} · {formatBytes(sum(picked))}</button></p>}
    </section>
  );
}
