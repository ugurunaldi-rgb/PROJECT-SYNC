import { useCallback, useEffect, useRef, useState, type DragEvent } from "react";
import { useLive } from "./live";
import { api, browsable, can, type Connection, type Entry, type Role, type Transfer, type TransferItem, Unauthorized } from "./api";
import { formatBytes } from "./Usage";
import { kindLabel } from "./Connections";

type Side = "left" | "right";

// What is being dragged: items of one pane's connection.
interface Drag { side: Side; conn: string; items: TransferItem[] }

// A drop waiting for the user's "Başlat". The target is either a folder, or
// a pane: then it follows that pane's open folder until the user confirms
// (on phones the user picks files, taps "send", then walks to the folder).
interface Pending { from: Drag; to: Loc | Side }

const kindIcon: Record<string, string> = { onedrive_oauth: "☁️", gdrive_oauth: "🟢", dropbox_oauth: "📦", box_oauth: "🗃️", s3_keys: "🪣", s3_role: "🪣", gcs_service_account: "🪣", azblob_connstr: "🔷", ftp_login: "🖧", sftp_login: "🔐" };

const crumbs = (path: string) => {
  const segs = path ? path.split("/") : [];
  return segs.map((name, i) => ({ name, path: segs.slice(0, i + 1).join("/") }));
};

const where = (conn: string, path: string) => `${conn}${path ? " / " + path.split("/").join(" / ") : ""}`;

interface Loc { conn: string; path: string }

// A file from the user's computer, with its path inside a dropped folder.
interface LocalFile { file: File; rel: string }

// Walks dropped files and folders (Chrome, Edge, Firefox and Safari support webkitGetAsEntry).
async function droppedFiles(dt: DataTransfer): Promise<LocalFile[]> {
  const entries = Array.from(dt.items ?? []).map((i) => i.webkitGetAsEntry?.()).filter((e): e is FileSystemEntry => !!e);
  if (entries.length === 0) return Array.from(dt.files).map((file) => ({ file, rel: file.name }));
  const out: LocalFile[] = [];
  const walk = async (e: FileSystemEntry, prefix: string): Promise<void> => {
    if (e.isFile) {
      const file = await new Promise<File>((res, rej) => (e as FileSystemFileEntry).file(res, rej));
      out.push({ file, rel: prefix + e.name });
    } else if (e.isDirectory) {
      const reader = (e as FileSystemDirectoryEntry).createReader();
      for (;;) {
        const batch = await new Promise<FileSystemEntry[]>((res, rej) => reader.readEntries(res, rej));
        if (batch.length === 0) break;
        for (const c of batch) await walk(c, prefix + e.name + "/");
      }
    }
  };
  for (const e of entries) await walk(e, "");
  return out;
}

const pickedFiles = (list: FileList | null): LocalFile[] =>
  Array.from(list ?? []).map((file) => ({ file, rel: file.webkitRelativePath || file.name }));

// Starts a browser download of a file, or of a folder as .zip.
function download(conn: string, path: string) {
  const a = document.createElement("a");
  a.href = api.downloadURL(conn, path);
  a.download = "";
  document.body.appendChild(a);
  a.click();
  a.remove();
}

function Pane({ side, conns, loc, setLoc, operate, drag, setDrag, onDrop, onUpload, reload, onError }: {
  side: Side;
  conns: Connection[];
  loc: Loc;
  setLoc: (l: Loc) => void;
  operate: boolean;
  drag: Drag | null;
  setDrag: (d: Drag | null) => void;
  onDrop: (d: Drag, target: Loc | null) => void; // null = the other pane's open folder
  onUpload: (target: Loc, files: LocalFile[]) => void; // files from the user's computer
  reload: number;
  onError: (e: unknown) => void;
}) {
  const { conn, path } = loc;
  const cur = conns.find((c) => c.name === conn);
  const kind = cur?.kind;
  const root = cur?.root ?? ""; // a limited user's home folder
  const writable = cur?.access !== "read";
  const setPath = (p: string) => setLoc({ conn, path: p });
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [error, setError] = useState("");
  const [sel, setSel] = useState<Set<string>>(new Set());
  const [over, setOver] = useState<string | null>(null); // drop highlight: folder path, or "" for this folder

  const load = useCallback(() => {
    if (!conn) return;
    setEntries(null);
    setError("");
    api.browse(conn, path).then((r) => setEntries(r.entries), (e) => {
      if (e instanceof Unauthorized) onError(e);
      setError((e as Error).message);
      setEntries([]);
    });
  }, [conn, path, onError]);
  useEffect(() => { load(); setSel(new Set()); }, [load, reload]);

  const open = (p: string) => setPath(p);
  const toggle = (p: string) => {
    const s = new Set(sel);
    if (s.has(p)) s.delete(p); else s.add(p);
    setSel(s);
  };

  const dragStart = (e: DragEvent, en: Entry) => {
    const picked = sel.has(en.path) && entries ? entries.filter((x) => sel.has(x.path)) : [en];
    const d = { side, conn, items: picked.map((x) => ({ path: x.path, dir: x.dir })) };
    e.dataTransfer.effectAllowed = "copy";
    e.dataTransfer.setData("text/plain", picked.map((x) => x.name).join(", "));
    setDrag(d);
  };
  // Drops are accepted from the other pane, between connections, or files from the computer.
  const fromPC = (e: DragEvent) => drag === null && operate && writable && e.dataTransfer.types.includes("Files");
  const accepts = drag !== null && writable && (drag.side !== side || drag.conn !== conn);
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const dragOver = (e: DragEvent, target: string) => {
    if (!accepts && !fromPC(e)) return;
    e.preventDefault();
    e.stopPropagation();
    e.dataTransfer.dropEffect = "copy";
    setOver(target);
  };
  const drop = (e: DragEvent, target: string) => {
    if (fromPC(e)) {
      e.preventDefault();
      e.stopPropagation();
      setOver(null);
      droppedFiles(e.dataTransfer).then((fs) => fs.length && onUpload({ conn, path: target }, fs), onError);
      return;
    }
    if (!accepts) return;
    e.preventDefault();
    e.stopPropagation();
    setOver(null);
    if (drag) onDrop(drag, { conn, path: target });
    setDrag(null);
  };

  return (
    <div className={"pane" + (over === "" ? " over" : "")}
      onDragOver={(e) => dragOver(e, "")} onDragLeave={() => setOver(null)} onDrop={(e) => drop(e, path)}>
      <div className="pane-head">
        <select value={conn} onChange={(e) => setLoc({ conn: e.target.value, path: conns.find((c) => c.name === e.target.value)?.root ?? "" })} aria-label="Bulut">
          {conns.map((c) => <option key={c.name} value={c.name}>{kindIcon[c.kind] ?? "☁️"} {c.name}</option>)}
        </select>
        <button className="secondary" onClick={load} title="Yenile">⟳</button>
        {operate && writable && (
          <>
            <button className="secondary" onClick={() => fileInput.current?.click()} title="Bilgisayardan dosya yükle">⬆ Dosya</button>
            <button className="secondary" onClick={() => folderInput.current?.click()} title="Bilgisayardan klasör yükle">⬆ Klasör</button>
            <input ref={fileInput} type="file" multiple hidden onChange={(e) => { const fs = pickedFiles(e.target.files); e.target.value = ""; if (fs.length) onUpload({ conn, path }, fs); }} />
            <input ref={folderInput} type="file" hidden {...{ webkitdirectory: "" }} onChange={(e) => { const fs = pickedFiles(e.target.files); e.target.value = ""; if (fs.length) onUpload({ conn, path }, fs); }} />
          </>
        )}
      </div>
      {kind && <div className="muted small">{kindLabel[kind]}{!writable && " · yalnızca görüntüleme"}</div>}
      <div className="crumbs">
        <button className="link" onClick={() => open(root)}>{root ? root.split("/").pop() : "Ana klasör"}</button>
        {crumbs(path).filter((c) => c.path.length > root.length).map((c) => <span key={c.path}> / <button className="link" onClick={() => open(c.path)}>{c.name}</button></span>)}
      </div>
      <ul className="files">
        {path && path !== root && (
          <li className="file up" onClick={() => open(path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "")}>⬆ Üst klasör</li>
        )}
        {entries === null && <li className="muted">Yükleniyor…</li>}
        {error && <li className="error">{error}</li>}
        {entries?.length === 0 && !error && <li className="muted empty">Bu klasör boş. Dosyaları buraya (bilgisayarınızdan da) sürükleyip bırakabilirsiniz.</li>}
        {entries?.map((en) => (
          <li key={en.path} className={"file" + (sel.has(en.path) ? " sel" : "") + (over === en.path ? " over" : "")}
            draggable={operate} onDragStart={(e) => dragStart(e, en)} onDragEnd={() => setDrag(null)}
            onDragOver={en.dir ? (e) => dragOver(e, en.path) : undefined}
            onDragLeave={en.dir ? () => setOver(null) : undefined}
            onDrop={en.dir ? (e) => drop(e, en.path) : undefined}
            onDoubleClick={() => en.dir && open(en.path)}>
            {operate && <input type="checkbox" checked={sel.has(en.path)} onChange={() => toggle(en.path)} aria-label="Seç" />}
            <span className="icon">{en.dir ? "📁" : "📄"}</span>
            {en.dir ? <button className="link name" onClick={() => open(en.path)}>{en.name}</button> : <span className="name">{en.name}</span>}
            <span className="size">{en.size > 0 ? formatBytes(en.size) : ""}</span>
            <a className="dl" href={api.downloadURL(conn, en.path)} download title={en.dir ? "Bilgisayara indir (.zip)" : "Bilgisayara indir"} onClick={(e) => e.stopPropagation()}>⬇</a>
          </li>
        ))}
      </ul>
      {operate && sel.size > 0 && entries && (
        <div className="pane-foot">
          <span>{sel.size} öğe seçili</span>
          <button onClick={() => {
            onDrop({ side, conn, items: entries.filter((x) => sel.has(x.path)).map((x) => ({ path: x.path, dir: x.dir })) }, null);
          }}><span className="wide-only">{side === "left" ? "Karşıya kopyala →" : "← Karşıya kopyala"}</span><span className="narrow-only">Diğer buluta gönder</span></button>
          <button className="secondary" onClick={() => entries.filter((x) => sel.has(x.path)).forEach((x, i) => setTimeout(() => download(conn, x.path), i * 400))}>⬇ Bilgisayara indir</button>
        </div>
      )}
    </div>
  );
}

interface Upload { id: number; name: string; conn: string; folder: string; size: number; loaded: number; state: "queued" | "running" | "done" | "failed" | "canceled"; error?: string; renamed?: boolean }

const upLabel: Record<Upload["state"], string> = { queued: "sırada", running: "yükleniyor", done: "tamamlandı", failed: "başarısız", canceled: "durduruldu" };
const upClass: Record<Upload["state"], string> = { queued: "queued", running: "running", done: "ok", failed: "error", canceled: "" };

function Uploads({ list, onCancel, onClear }: { list: Upload[]; onCancel: () => void; onClear: () => void }) {
  if (list.length === 0) return null;
  const size = list.reduce((a, u) => a + u.size, 0);
  const loaded = list.reduce((a, u) => a + (u.state === "done" ? u.size : u.loaded), 0);
  const active = list.some((u) => u.state === "queued" || u.state === "running");
  const failed = list.filter((u) => u.state === "failed");
  const done = list.filter((u) => u.state === "done").length;
  return (
    <section className="card">
      <div className="row">
        <h2>Bilgisayardan yükleme</h2>
        {active ? <button className="danger" onClick={onCancel}>Durdur</button> : <button className="secondary" onClick={onClear}>Listeyi temizle</button>}
      </div>
      <div className="muted small">{done.toLocaleString("tr-TR")} / {list.length.toLocaleString("tr-TR")} dosya · {formatBytes(loaded)} / {formatBytes(size)}</div>
      <div className="bar"><div style={{ width: `${size > 0 ? Math.min(100, (loaded / size) * 100) : done === list.length ? 100 : 0}%` }} className={active ? "copying" : failed.length ? "partial" : "done"} /></div>
      <ul className="transfers">
        {list.filter((u) => u.state !== "done" || list.length <= 20).slice(0, 50).map((u) => (
          <li key={u.id}>
            <div className="row small">
              <span className="ellipsis" title={u.name}>{u.name}</span>
              <span className={"badge " + upClass[u.state]}>{upLabel[u.state]}{u.renamed ? " (yeni adla)" : ""}</span>
            </div>
            {u.state === "running" && <div className="bar"><div style={{ width: `${u.size ? (u.loaded / u.size) * 100 : 0}%` }} className="copying" /></div>}
            {u.error && <div className="error small">{u.error}</div>}
          </li>
        ))}
      </ul>
    </section>
  );
}

const stateLabel: Record<Transfer["state"], string> = {
  listing: "hazırlanıyor", copying: "kopyalanıyor", done: "tamamlandı", partial: "kısmen tamamlandı", failed: "başarısız", canceled: "durduruldu",
};
const stateClass: Record<Transfer["state"], string> = {
  listing: "queued", copying: "running", done: "ok", partial: "reauth", failed: "error", canceled: "",
};

function Progress({ t }: { t: Transfer }) {
  const pct = t.bytes > 0 ? Math.min(100, (t.bytes_done / t.bytes) * 100)
    : t.files > 0 ? ((t.files_done + t.skipped) / t.files) * 100 : t.finished ? 100 : 0;
  return (
    <div className="bar" title={`%${pct.toFixed(0)}`}><div style={{ width: `${t.finished && t.state === "done" ? 100 : pct}%` }} className={t.state} /></div>
  );
}

function Transfers({ list, operate, onError }: { list: Transfer[]; operate: boolean; onError: (e: unknown) => void }) {
  if (list.length === 0) return null;
  return (
    <section className="card">
      <h2>Aktarımlar</h2>
      <ul className="transfers">
        {list.map((t) => {
          const r = t.request;
          const names = r.items.map((i) => i.path.split("/").pop()).join(", ");
          return (
            <li key={t.id}>
              <div className="row">
                <strong className="ellipsis" title={names}>{names}</strong>
                <span className={"badge " + stateClass[t.state]}>{stateLabel[t.state]}</span>
              </div>
              <div className="muted small">{r.source_connection} → {where(r.destination_connection, r.destination_path)}</div>
              <Progress t={t} />
              <div className="row small">
                <span>
                  {(t.files_done + t.skipped).toLocaleString("tr-TR")} / {t.files.toLocaleString("tr-TR")} dosya · {formatBytes(t.bytes_done)}
                  {t.bytes > 0 && ` / ${formatBytes(t.bytes)}`}
                  {t.skipped > 0 && ` · ${t.skipped} zaten vardı`}
                </span>
                {!t.finished && operate && (
                  <button className="danger" onClick={() => api.cancelTransfer(t.id).catch(onError)}>Durdur</button>
                )}
              </div>
              {t.current && !t.finished && <div className="muted small ellipsis">{t.current}</div>}
              {t.errors?.length ? (
                <details className="error small"><summary>{t.errors.length} hata</summary><ul>{t.errors.map((e) => <li key={e}>{e}</li>)}</ul></details>
              ) : null}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

export default function Files({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const operate = can.operate(role);
  const [conns, setConns] = useState<Connection[] | null>(null);
  const [drag, setDrag] = useState<Drag | null>(null);
  const [pending, setPending] = useState<Pending | null>(null);
  const [transfers, setTransfers] = useState<Transfer[]>([]);
  const [reload, setReload] = useState({ left: 0, right: 0 });
  const [view, setView] = useState<Side>("left"); // the pane shown on narrow screens
  const [loc, setLoc] = useState<Record<Side, Loc>>({ left: { conn: "", path: "" }, right: { conn: "", path: "" } });
  const locRef = useRef(loc);
  locRef.current = loc;
  const seen = useRef<Set<string> | null>(null); // finished transfers already handled
  const [uploads, setUploads] = useState<Upload[]>([]);
  const upAbort = useRef<AbortController | null>(null);
  const nextID = useRef(1);

  const refresh = (conn: string) => {
    for (const side of ["left", "right"] as Side[]) {
      if (locRef.current[side].conn === conn) setReload((x) => ({ ...x, [side]: x[side] + 1 }));
    }
  };
  // Uploads files from the user's computer, three at a time, each streamed to the cloud.
  const upload = async (target: Loc, files: LocalFile[]) => {
    const batch: Upload[] = files.map((f) => ({ id: nextID.current++, name: f.rel, conn: target.conn, folder: target.path, size: f.file.size, loaded: 0, state: "queued" }));
    const byID = new Map(batch.map((u, i) => [u.id, files[i]]));
    setUploads((l) => [...l.filter((u) => u.state !== "done"), ...batch]);
    const ctl = upAbort.current && !upAbort.current.signal.aborted ? upAbort.current : (upAbort.current = new AbortController());
    const patch = (id: number, p: Partial<Upload>) => setUploads((l) => l.map((u) => (u.id === id ? { ...u, ...p } : u)));
    const queue = [...batch];
    const worker = async () => {
      for (let u = queue.shift(); u; u = queue.shift()) {
        if (ctl.signal.aborted) { patch(u.id, { state: "canceled" }); continue; }
        const f = byID.get(u.id)!;
        patch(u.id, { state: "running" });
        try {
          const id = u.id;
          const r = await api.upload(u.conn, u.folder, f.rel, f.file, (loaded) => patch(id, { loaded }), ctl.signal);
          patch(u.id, { state: "done", loaded: u.size, renamed: r.renamed });
        } catch (e) {
          if (e instanceof Unauthorized) onError(e);
          patch(u.id, ctl.signal.aborted ? { state: "canceled" } : { state: "failed", error: (e as Error).message });
        }
      }
    };
    await Promise.all([worker(), worker(), worker()]);
    refresh(target.conn);
  };

  useEffect(() => {
    api.connections().then((r) => {
      const cs = r.connections.filter((c) => browsable(c.kind));
      setConns(cs);
      const home = (c: Connection) => ({ conn: c.name, path: c.root ?? "" });
      if (cs.length) setLoc({ left: home(cs[0]), right: home(cs[Math.min(1, cs.length - 1)]) });
    }, onError);
  }, [onError]);
  // A cloud added or removed elsewhere (website, app): keep open folders.
  useLive(["connections"], () => api.connections().then((r) => {
    const cs = r.connections.filter((c) => browsable(c.kind));
    setConns(cs);
    const keep = (l: Loc, i: number) => cs.some((c) => c.name === l.conn) || !cs.length ? l : { conn: cs[Math.min(i, cs.length - 1)].name, path: cs[Math.min(i, cs.length - 1)].root ?? "" };
    setLoc((x) => ({ left: keep(x.left, 0), right: keep(x.right, 1) }));
  }, onError));

  const poll = useCallback(() => api.transfers().then((r) => {
    setTransfers(r.transfers);
    // When a transfer ends, refresh the pane showing its destination.
    const first = seen.current === null;
    seen.current ??= new Set();
    for (const t of r.transfers) {
      if (!t.finished || seen.current.has(t.id)) continue;
      seen.current.add(t.id);
      if (first) continue;
      for (const side of ["left", "right"] as Side[]) {
        if (locRef.current[side].conn === t.request.destination_connection) setReload((x) => ({ ...x, [side]: x[side] + 1 }));
      }
    }
  }, onError), [onError]);
  useLive(["transfers"], poll);
  const active = transfers.some((t) => !t.finished);
  useEffect(() => {
    poll();
    const id = setInterval(poll, active ? 1500 : 10000);
    return () => clearInterval(id);
  }, [poll, active]);

  const onDrop = (side: Side) => (d: Drag, target: Loc | null) => {
    const other: Side = side === "left" ? "right" : "left";
    setPending({ from: d, to: target ?? other });
    if (!target) setView(other);
  };

  const start = async () => {
    if (!pending) return;
    const p = pending;
    const t = typeof p.to === "string" ? loc[p.to] : p.to;
    setPending(null);
    try {
      await api.startTransfer(p.from.conn, p.from.items, t.conn, t.path);
      poll();
    } catch (e) {
      onError(e);
    }
  };

  if (conns === null) return <p className="muted">Yükleniyor…</p>;
  if (conns.length === 0) {
    return (
      <section className="card">
        <h2>Dosyalar</h2>
        <p>{can.manage(role) ? <>Henüz bir bulut bağlantısı yok. <strong>Yönetim paneli → Bağlantılar</strong> sekmesinden OneDrive, Google Drive, S3 veya Azure ekleyin.</>
          : "Size henüz bir bulut tanımlanmadı. Yöneticinizden yetki isteyin."}</p>
      </section>
    );
  }
  const dst = pending && (typeof pending.to === "string" ? loc[pending.to] : pending.to);
  const names = pending?.from.items.map((i) => i.path.split("/").pop()).join(", ");
  return (
    <>
      <section className="card">
        <h2>Dosyalar</h2>
        <p className="muted wide-only">
          {operate ? "Bir buluttaki dosya veya klasörü sürükleyip diğer buluttaki klasöre bırakın. Bilgisayarınızdaki dosya ve klasörleri de bir bulut paneline sürükleyebilir, ⬇ ile bilgisayarınıza indirebilirsiniz. Dosyalar doğrudan aktarılır, bizde kopyası tutulmaz."
            : "Dosyalara göz atabilirsiniz; aktarım için operatör veya yönetici rolü gerekir."}
        </p>
        <p className="muted narrow-only">
          {operate ? "Dosyaları işaretleyin, \"Diğer buluta gönder\"e dokunun, sonra hedef klasörü açıp Başlat'a basın. ⬆ ile telefonunuzdan yükleyebilir, ⬇ ile indirebilirsiniz."
            : "Dosyalara göz atabilirsiniz; aktarım için operatör veya yönetici rolü gerekir."}
        </p>
        <div className="pane-switch narrow-only" role="tablist">
          {(["left", "right"] as Side[]).map((side) => (
            <button key={side} role="tab" aria-selected={view === side} className={view === side ? "active" : ""} onClick={() => setView(side)}>
              {kindIcon[conns.find((c) => c.name === loc[side].conn)?.kind ?? ""] ?? "☁️"} {loc[side].conn || (side === "left" ? "1. bulut" : "2. bulut")}
            </button>
          ))}
        </div>
        {pending && dst && (
          <div className="confirm">
            <span><strong>{names}</strong> → <strong>{where(dst.conn, dst.path)}</strong> klasörüne kopyalansın mı?</span>
            <span className="form-actions">
              <button onClick={start}>Başlat</button>
              <button className="secondary" onClick={() => setPending(null)}>Vazgeç</button>
            </span>
          </div>
        )}
        <div className={"panes show-" + view}>
          {(["left", "right"] as Side[]).map((side) => (
            <Pane key={side} side={side} conns={conns} loc={loc[side]} setLoc={(l) => setLoc((x) => ({ ...x, [side]: l }))} operate={operate} drag={drag} setDrag={setDrag} onDrop={onDrop(side)}
              onUpload={upload} reload={reload[side]} onError={onError} />
          ))}
        </div>
      </section>
      <Uploads list={uploads} onCancel={() => upAbort.current?.abort()} onClear={() => setUploads([])} />
      <Transfers list={transfers} operate={operate} onError={onError} />
    </>
  );
}
