import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent, type MouseEvent, type RefObject } from "react";
import { useLive } from "./live";
import { api, browsable, can, type Connection, type ConnKind, type Entry, type FolderSize, type Quota, type Role, type Transfer, type TransferItem, Unauthorized } from "./api";
import { formatBytes } from "./Usage";
import { kindLabel } from "./Connections";
import { CloudIcon, kindColor } from "./CloudLogo";

// The Files screen is a cloud map: every connected storage is a cloud with
// its provider's mark; opening one shows its folders right beneath it.
// Dragging files or folders onto a folder of another cloud starts a transfer,
// drawn as a line between the two; while it runs, colored dashes flow from
// source to destination. Hovering a cloud shows its storage use, hovering a
// folder or file its size. On phones: select, "Send to another cloud", tap
// the destination folder, Start.

// What is being dragged or sent: items of one cloud.
interface Drag { conn: string; items: TransferItem[] }

const where = (conn: string, path: string) => `${conn}${path ? " / " + path.split("/").join(" / ") : ""}`;
const nodeKey = (conn: string, path: string) => `${conn}::${path}`;
const parentOf = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
const baseName = (p: string) => p.split("/").pop() ?? p;

// Kinds whose top level is a list of buckets or containers (no files there).
const bucketKinds: ConnKind[] = ["s3_keys", "s3_role", "azblob_connstr", "gcs_service_account"];

const flowColors = ["#0969da", "#8250df", "#bf3989", "#1a7f37", "#bc4c00", "#0598bc"];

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


interface Upload { id: number; name: string; conn: string; folder: string; size: number; loaded: number; state: "queued" | "running" | "done" | "failed" | "canceled"; error?: string; renamed?: boolean }

const upLabel: Record<Upload["state"], string> = { queued: "queued", running: "uploading", done: "done", failed: "failed", canceled: "stopped" };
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
        <h2>Uploads from your computer</h2>
        {active ? <button className="danger" onClick={onCancel}>Stop</button> : <button className="secondary" onClick={onClear}>Clear list</button>}
      </div>
      <div className="muted small">{done.toLocaleString("en-US")} / {list.length.toLocaleString("en-US")} files · {formatBytes(loaded)} / {formatBytes(size)}</div>
      <div className="bar"><div style={{ width: `${size > 0 ? Math.min(100, (loaded / size) * 100) : done === list.length ? 100 : 0}%` }} className={active ? "copying" : failed.length ? "partial" : "done"} /></div>
      <ul className="transfers">
        {list.filter((u) => u.state !== "done" || list.length <= 20).slice(0, 50).map((u) => (
          <li key={u.id}>
            <div className="row small">
              <span className="ellipsis" title={u.name}>{u.name}</span>
              <span className={"badge " + upClass[u.state]}>{upLabel[u.state]}{u.renamed ? " (renamed)" : ""}</span>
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
  listing: "preparing", copying: "copying", done: "done", partial: "partially done", failed: "failed", canceled: "stopped",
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
      <h2>Transfers</h2>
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
                  {(t.files_done + t.skipped).toLocaleString("en-US")} / {t.files.toLocaleString("en-US")} files · {formatBytes(t.bytes_done)}
                  {t.bytes > 0 && ` / ${formatBytes(t.bytes)}`}
                  {t.skipped > 0 && ` · ${t.skipped} already existed`}
                </span>
                {!t.finished && operate && (
                  <button className="danger" onClick={() => api.cancelTransfer(t.id).catch(onError)}>Stop</button>
                )}
              </div>
              {t.current && !t.finished && <div className="muted small ellipsis">{t.current}</div>}
              {t.errors?.length ? (
                <details className="error small"><summary>{t.errors.length} {t.errors.length === 1 ? "error" : "errors"}</summary><ul>{t.errors.map((e) => <li key={e}>{e}</li>)}</ul></details>
              ) : null}
            </li>
          );
        })}
      </ul>
    </section>
  );
}

// A line on the map: from a source item to a destination folder, or to the
// pointer while dragging.
interface Flow { id: string; from: Loc; to: Loc | { x: number; y: number }; color: string; state: "active" | "done" | "failed" | "drag" }

// anchor finds the visible element of a map node: the item itself, else its
// nearest open parent folder, else the cloud.
function anchor(map: HTMLElement, conn: string, path: string): DOMRect | null {
  const cloud = map.querySelector<HTMLElement>(`[data-cloud="${CSS.escape(conn)}"]`);
  for (let p = path; ; p = parentOf(p)) {
    const el = map.querySelector<HTMLElement>(`[data-node="${CSS.escape(nodeKey(conn, p))}"]`);
    if (el) {
      const r = el.getBoundingClientRect();
      const box = el.closest(".tree")?.getBoundingClientRect();
      if (!box || (r.bottom > box.top + 4 && r.top < box.bottom - 4)) return r;
      break; // scrolled out of its cloud's list
    }
    if (!p) break;
  }
  return cloud?.getBoundingClientRect() ?? null;
}

function Lines({ map, flows }: { map: RefObject<HTMLDivElement | null>; flows: Flow[] }) {
  const [paths, setPaths] = useState<{ id: string; d: string; color: string; state: Flow["state"] }[]>([]);
  const ref = useRef(flows);
  ref.current = flows;
  const has = flows.length > 0;
  useEffect(() => {
    if (!has) { setPaths([]); return; }
    let raf = 0;
    let last = "";
    const tick = () => {
      const m = map.current;
      if (m) {
        const base = m.getBoundingClientRect();
        const out = [];
        for (const f of ref.current) {
          const a = anchor(m, f.from.conn, f.from.path);
          const b = "conn" in f.to ? anchor(m, f.to.conn, f.to.path) : new DOMRect(f.to.x, f.to.y, 0, 0);
          if (!a || !b) continue;
          const ac = { x: a.left + a.width / 2 - base.left, y: a.top + a.height / 2 - base.top };
          const bc = { x: b.left + b.width / 2 - base.left, y: b.top + b.height / 2 - base.top };
          let d: string;
          if (Math.abs(bc.x - ac.x) > Math.max(a.width, b.width) / 2 + 20) { // side by side: leave and enter sideways
            const dir = bc.x > ac.x ? 1 : -1;
            const x1 = ac.x + (dir * a.width) / 2, x2 = bc.x - (dir * b.width) / 2;
            const c = Math.max(40, Math.abs(x2 - x1) / 2);
            d = `M${x1} ${ac.y} C${x1 + dir * c} ${ac.y} ${x2 - dir * c} ${bc.y} ${x2} ${bc.y}`;
          } else { // stacked (phones): loop along the right edge, inside the map
            const x1 = ac.x + a.width / 2 - 14, x2 = bc.x + b.width / 2 - 14;
            const c = Math.min(28, 10 + Math.abs(bc.y - ac.y) / 10);
            d = `M${x1} ${ac.y} C${x1 + c} ${ac.y} ${x2 + c} ${bc.y} ${x2} ${bc.y}`;
          }
          out.push({ id: f.id, d, color: f.color, state: f.state });
        }
        const s = JSON.stringify(out);
        if (s !== last) { last = s; setPaths(out); }
      }
      raf = requestAnimationFrame(tick);
    };
    tick();
    return () => cancelAnimationFrame(raf);
  }, [has, map]);
  if (!paths.length) return null;
  return (
    <svg className="flows" aria-hidden="true">
      <defs>
        {paths.map((p) => (
          <marker key={p.id} id={"arrow-" + p.id} viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0 0L10 5L0 10z" fill={p.color} />
          </marker>
        ))}
      </defs>
      {paths.map((p) => (
        <g key={p.id} className={"flow " + p.state}>
          <path d={p.d} className="track" stroke={p.color} />
          <path d={p.d} className="dash" stroke={p.color} markerEnd={`url(#arrow-${p.id})`} />
          {p.state === "active" && (
            <circle r="4" fill={p.color}><animateMotion dur="1.6s" repeatCount="indefinite" path={p.d} /></circle>
          )}
        </g>
      ))}
    </svg>
  );
}

// What the pointer rests on, for the size tooltip.
type Hover = { x: number; y: number } & ({ kind: "cloud"; conn: Connection } | { kind: "entry"; conn: string; entry: Entry });

interface Folder { entries: Entry[] | null; error?: string }

export default function Files({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const operate = can.operate(role);
  const [conns, setConns] = useState<Connection[] | null>(null);
  const [openClouds, setOpenClouds] = useState<Set<string>>(new Set());
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [folders, setFolders] = useState<Record<string, Folder>>({});
  const foldersRef = useRef(folders);
  foldersRef.current = folders;
  const [quotas, setQuotas] = useState<Record<string, Quota | null>>({});
  const [sizes, setSizes] = useState<Record<string, FolderSize | "loading" | "error">>({});
  const [hover, setHover] = useState<Hover | null>(null);
  const hoverTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const [drag, setDrag] = useState<Drag | null>(null);
  const [over, setOver] = useState<string | null>(null); // node key under a drag
  const [pointer, setPointer] = useState<{ x: number; y: number } | null>(null);
  const [sel, setSel] = useState<{ conn: string; items: Map<string, boolean> } | null>(null); // path -> dir
  const [picking, setPicking] = useState(false); // tap flow: choosing the destination
  const [pending, setPending] = useState<{ from: Drag; to: Loc } | null>(null);
  const [transfers, setTransfers] = useState<Transfer[]>([]);
  const seen = useRef<Set<string> | null>(null); // finished transfers already handled
  const [uploads, setUploads] = useState<Upload[]>([]);
  const upAbort = useRef<AbortController | null>(null);
  const nextID = useRef(1);
  const upTarget = useRef<Loc>({ conn: "", path: "" });
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const map = useRef<HTMLDivElement>(null);

  const connOf = (name: string) => conns?.find((c) => c.name === name);
  const rootOf = (c?: Connection) => c?.root ?? "";
  const writable = (name: string) => connOf(name)?.access !== "read";
  // Files can be written at a folder: not at the bucket list of S3, Azure or GCS.
  const droppable = (name: string, path: string) => {
    const c = connOf(name);
    return !!c && operate && writable(name) && (path !== "" || !bucketKinds.includes(c.kind));
  };

  const load = useCallback((conn: string, path: string) => {
    const k = nodeKey(conn, path);
    setFolders((f) => ({ ...f, [k]: { entries: f[k]?.entries ?? null } }));
    api.browse(conn, path).then((r) => setFolders((f) => ({ ...f, [k]: { entries: r.entries } })), (e) => {
      if (e instanceof Unauthorized) onError(e);
      setFolders((f) => ({ ...f, [k]: { entries: [], error: (e as Error).message } }));
    });
  }, [onError]);
  // Reloads a folder if it was opened before (after a transfer or upload).
  const refresh = useCallback((conn: string, path: string) => {
    if (foldersRef.current[nodeKey(conn, path)]) load(conn, path);
    setSizes((s) => {
      const n = { ...s };
      for (const k of Object.keys(n)) if (k.startsWith(conn + "::")) delete n[k];
      return n;
    });
  }, [load]);

  const loadConns = useCallback(() => api.connections().then((r) => {
    const cs = r.connections.filter((c) => browsable(c.kind));
    setConns(cs);
    for (const c of cs) {
      api.quota(c.name).then((q) => setQuotas((x) => ({ ...x, [c.name]: q ?? null })), () => setQuotas((x) => ({ ...x, [c.name]: null })));
    }
  }, onError), [onError]);
  useEffect(() => { loadConns(); }, [loadConns]);
  useLive(["connections"], loadConns); // a cloud added or removed elsewhere (website, app)

  const toggleCloud = (c: Connection) => {
    const s = new Set(openClouds);
    if (s.has(c.name)) s.delete(c.name);
    else {
      s.add(c.name);
      if (!folders[nodeKey(c.name, rootOf(c))]) load(c.name, rootOf(c));
    }
    setOpenClouds(s);
  };
  const toggleFolder = (conn: string, path: string) => {
    const k = nodeKey(conn, path);
    const s = new Set(expanded);
    if (s.has(k)) s.delete(k);
    else {
      s.add(k);
      if (!folders[k]) load(conn, path);
    }
    setExpanded(s);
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
    refresh(target.conn, target.path);
  };
  const pickUpload = (target: Loc, folder: boolean) => {
    upTarget.current = target;
    (folder ? folderInput : fileInput).current?.click();
  };

  const poll = useCallback(() => api.transfers().then((r) => {
    setTransfers(r.transfers);
    // When a transfer ends, reload its destination folder.
    const first = seen.current === null;
    seen.current ??= new Set();
    for (const t of r.transfers) {
      if (!t.finished || seen.current.has(t.id)) continue;
      seen.current.add(t.id);
      if (!first) refresh(t.request.destination_connection, t.request.destination_path);
    }
  }, onError), [onError, refresh]);
  useLive(["transfers"], poll);
  const active = transfers.some((t) => !t.finished);
  useEffect(() => {
    poll();
    const id = setInterval(poll, active ? 1500 : 5000);
    return () => clearInterval(id);
  }, [poll, active]);

  const send = async (from: Drag, to: Loc) => {
    try {
      await api.startTransfer(from.conn, from.items, to.conn, to.path);
      poll();
    } catch (e) {
      onError(e);
    }
  };

  // Drag and drop: items onto a folder of another cloud, or files from the computer.
  const fromPC = (e: DragEvent) => drag === null && e.dataTransfer.types.includes("Files");
  const accepts = (e: DragEvent, conn: string, path: string) =>
    droppable(conn, path) && (fromPC(e) || (drag !== null && drag.conn !== conn));
  const dragStart = (e: DragEvent, conn: string, en: Entry) => {
    const picked = sel?.conn === conn && sel.items.has(en.path) ? [...sel.items].map(([path, dir]) => ({ path, dir })) : [{ path: en.path, dir: en.dir }];
    e.dataTransfer.effectAllowed = "copy";
    e.dataTransfer.setData("text/plain", picked.map((x) => baseName(x.path)).join(", "));
    setHover(null);
    setDrag({ conn, items: picked });
  };
  const dropProps = (conn: string, path: string) => ({
    onDragOver: (e: DragEvent) => {
      if (!accepts(e, conn, path)) return;
      e.preventDefault();
      e.stopPropagation();
      e.dataTransfer.dropEffect = "copy";
      setOver(nodeKey(conn, path));
    },
    onDragLeave: () => setOver((o) => (o === nodeKey(conn, path) ? null : o)),
    onDrop: (e: DragEvent) => {
      if (!accepts(e, conn, path)) return;
      e.preventDefault();
      e.stopPropagation();
      setOver(null);
      if (fromPC(e)) {
        droppedFiles(e.dataTransfer).then((fs) => { if (fs.length) upload({ conn, path }, fs); }, onError);
        return;
      }
      if (drag) send(drag, { conn, path });
      setDrag(null);
    },
  });
  useEffect(() => { // the drag line follows the pointer
    if (!drag) { setPointer(null); return; }
    const move = (e: globalThis.DragEvent) => setPointer({ x: e.clientX, y: e.clientY });
    document.addEventListener("dragover", move);
    return () => document.removeEventListener("dragover", move);
  }, [drag]);

  // Selection (and the tap flow on phones): items of one cloud at a time.
  const toggleSel = (conn: string, en: Entry) => {
    const items = new Map(sel?.conn === conn ? sel.items : []);
    if (items.has(en.path)) items.delete(en.path); else items.set(en.path, en.dir);
    setSel(items.size ? { conn, items } : null);
    if (!items.size) setPicking(false);
  };
  const selDrag = (): Drag | null => sel && { conn: sel.conn, items: [...sel.items].map(([path, dir]) => ({ path, dir })) };
  const pickTarget = (conn: string, path: string) => {
    const d = selDrag();
    if (d) setPending({ from: d, to: { conn, path } });
    setPicking(false);
  };

  // Hover sizes: a folder's size is counted on the server after a short rest.
  const enter = (e: MouseEvent, h: Hover) => {
    if (drag || matchMedia("(hover: none)").matches) return; // touch screens show sizes inline
    setHover(h);
    clearTimeout(hoverTimer.current);
    if (h.kind === "entry" && h.entry.dir && h.entry.size <= 0) {
      const k = nodeKey(h.conn, h.entry.path);
      if (sizes[k] && sizes[k] !== "error") return;
      hoverTimer.current = setTimeout(() => {
        setSizes((s) => ({ ...s, [k]: "loading" }));
        api.folderSize(h.conn, h.entry.path).then((n) => setSizes((s) => ({ ...s, [k]: n })), () => setSizes((s) => ({ ...s, [k]: "error" })));
      }, 300);
    }
    void e;
  };
  const moveTip = (e: MouseEvent) => setHover((h) => (h ? { ...h, x: e.clientX, y: e.clientY } : h));
  const leave = () => { clearTimeout(hoverTimer.current); setHover(null); };

  // Lines: running and recently finished transfers, and the one being dragged.
  const now = Date.now();
  const flows: Flow[] = [];
  {
    const out = flows;
    let n = 0; // running transfers get distinct colors in start order
    for (const t of [...transfers].sort((a, b) => a.started.localeCompare(b.started))) {
      const recent = t.finished && now - Date.parse(t.finished) < 30_000;
      if (t.finished && !recent) continue;
      const r = t.request;
      out.push({
        id: t.id, color: t.finished ? (t.state === "done" ? "#1a7f37" : "#cf222e") : flowColors[n++ % flowColors.length],
        from: { conn: r.source_connection, path: r.items[0]?.path ?? "" }, to: { conn: r.destination_connection, path: r.destination_path },
        state: !t.finished ? "active" : t.state === "done" ? "done" : "failed",
      });
    }
    if (drag && drag.items[0]) {
      const to = over ? { conn: over.slice(0, over.indexOf("::")), path: over.slice(over.indexOf("::") + 2) } : pointer;
      if (to) out.push({ id: "drag", color: "#57606a", from: { conn: drag.conn, path: drag.items[0].path }, to, state: "drag" });
    }
  }
  const busy = useMemo(() => {
    const s = new Set<string>(); // node keys with a running transfer (source or destination)
    for (const t of transfers) {
      if (t.finished) continue;
      s.add(nodeKey(t.request.destination_connection, t.request.destination_path));
      for (const i of t.request.items) s.add(nodeKey(t.request.source_connection, i.path));
    }
    return s;
  }, [transfers]);

  if (conns === null) return <p className="muted">Loading…</p>;
  if (conns.length === 0) {
    return (
      <section className="card">
        <h2>Files</h2>
        <p>{can.manage(role) ? <>No clouds connected yet. Add OneDrive, Google Drive, Dropbox, S3 and more under <strong>My clouds</strong>.</>
          : "No clouds have been assigned to you yet. Ask your admin for access."}</p>
      </section>
    );
  }

  const tree = (conn: string, path: string, depth: number): React.ReactNode => {
    const f = folders[nodeKey(conn, path)];
    if (!f || f.entries === null) return <div className="tree-row muted" style={{ paddingLeft: 8 + depth * 16 }}>Loading…</div>;
    if (f.error) return <div className="tree-row error" style={{ paddingLeft: 8 + depth * 16 }}>{f.error}</div>;
    if (f.entries.length === 0) return <div className="tree-row muted empty" style={{ paddingLeft: 8 + depth * 16 }}>Empty folder</div>;
    return f.entries.map((en) => {
      const k = nodeKey(conn, en.path);
      const isOpen = en.dir && expanded.has(k);
      const target = picking && en.dir && sel?.conn !== conn && droppable(conn, en.path);
      return (
        <div key={en.path} className="tree-node">
          <div data-node={k}
            className={"tree-row" + (en.dir ? " dir" : "") + (over === k ? " over" : "") + (sel?.conn === conn && sel.items.has(en.path) ? " sel" : "") + (busy.has(k) ? " busy" : "")}
            style={{ paddingLeft: 8 + depth * 16 }}
            draggable={operate} onDragStart={(e) => dragStart(e, conn, en)} onDragEnd={() => { setDrag(null); setOver(null); }}
            {...(en.dir ? dropProps(conn, en.path) : {})}
            onMouseEnter={(e) => enter(e, { kind: "entry", conn, entry: en, x: e.clientX, y: e.clientY })} onMouseMove={moveTip} onMouseLeave={leave}
            onClick={() => en.dir && toggleFolder(conn, en.path)}>
            {operate && <input type="checkbox" checked={sel?.conn === conn && sel.items.has(en.path)} onClick={(e) => e.stopPropagation()} onChange={() => toggleSel(conn, en)} aria-label={"Select " + en.name} />}
            <span className="caret">{en.dir ? (isOpen ? "▾" : "▸") : ""}</span>
            <span className="icon">{en.dir ? (isOpen ? "📂" : "📁") : "📄"}</span>
            <span className="name" title={en.name}>{en.name}</span>
            {(!en.dir || en.size > 0) && en.size >= 0 && <span className="size touch-only">{formatBytes(en.size)}</span>}
            {target ? <button className="send-here" onClick={(e) => { e.stopPropagation(); pickTarget(conn, en.path); }}>Send here</button> : (
              <span className="acts">
                {en.dir && droppable(conn, en.path) && <button className="icon-btn" title="Upload files from your computer here" onClick={(e) => { e.stopPropagation(); pickUpload({ conn, path: en.path }, false); }}>⬆</button>}
                <a className="icon-btn" href={api.downloadURL(conn, en.path)} download title={en.dir ? "Download (.zip)" : "Download"} onClick={(e) => e.stopPropagation()}>⬇</a>
              </span>
            )}
          </div>
          {isOpen && <div className="tree-children">{tree(conn, en.path, depth + 1)}</div>}
        </div>
      );
    });
  };

  const tip = hover && (() => {
    if (hover.kind === "cloud") {
      const c = hover.conn;
      const q = quotas[c.name];
      return (<>
        <strong>{c.name}</strong>
        <div>{kindLabel[c.kind]}{c.meta.account ? ` · ${c.meta.account}` : ""}</div>
        {q === undefined ? <div>Checking storage…</div>
          : q === null ? <div>This cloud doesn't report its storage use. Hover a folder to see its size.</div>
          : q.total > 0 ? <div>{formatBytes(q.used)} used of {formatBytes(q.total)} ({((q.used / q.total) * 100).toFixed(0)}%) · {formatBytes(Math.max(0, q.total - q.used))} free</div>
          : <div>{formatBytes(q.used)} used</div>}
      </>);
    }
    const en = hover.entry;
    const s = sizes[nodeKey(hover.conn, en.path)];
    return (<>
      <strong>{en.name}</strong>
      {!en.dir ? <div>{en.size >= 0 ? formatBytes(en.size) : "Size unknown (Google document)"}</div>
        : en.size > 0 ? <div>{formatBytes(en.size)}</div>
        : s === undefined || s === "loading" ? <div>Calculating size…</div>
        : s === "error" ? <div>Size unavailable</div>
        : <div>{s.complete ? "" : "At least "}{formatBytes(s.bytes)} · {s.files.toLocaleString("en-US")} {s.files === 1 ? "file" : "files"}</div>}
      {en.modified && <div className="muted-tip">Modified {new Date(en.modified).toLocaleString("en-US")}</div>}
    </>);
  })();

  const selNames = sel ? [...sel.items.keys()].map(baseName).join(", ") : "";
  const pendNames = pending?.from.items.map((i) => baseName(i.path)).join(", ");
  return (
    <>
      <section className="card">
        <div className="row">
          <h2>Files</h2>
          <span className="muted small wide-only">{operate ? "Open a cloud, then drag files or folders onto a folder in another cloud. Files go directly between clouds; we never keep a copy." : "You can browse files; transfers require the operator or admin role."}</span>
        </div>
        <p className="muted narrow-only">{operate ? "Tap a cloud to open it. Select files, tap \"Send to another cloud\", then tap the destination folder." : "You can browse files; transfers require the operator or admin role."}</p>
        {pending && (
          <div className="confirm">
            <span>Copy <strong>{pendNames}</strong> to <strong>{where(pending.to.conn, pending.to.path)}</strong>?</span>
            <span className="form-actions">
              <button onClick={() => { const p = pending; setPending(null); setSel(null); send(p.from, p.to); }}>Start</button>
              <button className="secondary" onClick={() => setPending(null)}>Cancel</button>
            </span>
          </div>
        )}
        {picking && sel && !pending && (
          <div className="confirm">
            <span>Open another cloud and tap <strong>Send here</strong> on the destination folder for <strong>{selNames}</strong>.</span>
            <button className="secondary" onClick={() => setPicking(false)}>Cancel</button>
          </div>
        )}
        <div className="cloudmap" ref={map}>
          {conns.map((c) => {
            const isOpen = openClouds.has(c.name);
            const root = rootOf(c);
            const q = quotas[c.name];
            const k = nodeKey(c.name, root);
            const color = kindColor[c.kind] ?? "#57606a";
            const target = picking && sel?.conn !== c.name && droppable(c.name, root);
            return (
              <div key={c.name} className={"cloud" + (isOpen ? " open" : "")} style={{ ["--cloud" as string]: color }}>
                <button data-cloud={c.name} data-node={k} className={"cloud-head" + (over === k ? " over" : "") + (busy.has(k) ? " busy" : "")}
                  onClick={() => toggleCloud(c)} aria-expanded={isOpen} {...dropProps(c.name, root)}
                  onMouseEnter={(e) => enter(e, { kind: "cloud", conn: c, x: e.clientX, y: e.clientY })} onMouseMove={moveTip} onMouseLeave={leave}>
                  <CloudIcon kind={c.kind} open={isOpen} />
                  <span className="cloud-name">{c.name}{c.access === "read" && <span className="muted small"> · view only</span>}</span>
                  {q && q.total > 0 && <span className="quota" title=""><span style={{ width: `${Math.min(100, (q.used / q.total) * 100)}%` }} /></span>}
                  {q && <span className="muted small touch-only">{formatBytes(q.used)}{q.total > 0 && ` of ${formatBytes(q.total)}`} used</span>}
                  {root && <span className="muted small">/{root}</span>}
                </button>
                {target && <button className="send-here cloud-send" onClick={() => pickTarget(c.name, root)}>Send here</button>}
                {isOpen && (
                  <div className="cloud-body">
                    <div className="cloud-tools">
                      <button className="icon-btn" title="Refresh" onClick={() => { for (const key of Object.keys(folders)) if (key.startsWith(c.name + "::")) load(c.name, key.slice(c.name.length + 2)); }}>⟳</button>
                      {droppable(c.name, root) && <>
                        <button className="icon-btn" title="Upload files from your computer" onClick={() => pickUpload({ conn: c.name, path: root }, false)}>⬆ Files</button>
                        <button className="icon-btn" title="Upload a folder from your computer" onClick={() => pickUpload({ conn: c.name, path: root }, true)}>⬆ Folder</button>
                      </>}
                    </div>
                    <div className="tree">{tree(c.name, root, 0)}</div>
                  </div>
                )}
              </div>
            );
          })}
          <Lines map={map} flows={flows} />
        </div>
        {operate && sel && !picking && !pending && (
          <div className="pane-foot">
            <span className="ellipsis" title={selNames}>{sel.items.size} selected in {sel.conn}</span>
            <span className="form-actions">
              <button onClick={() => setPicking(true)}>Send to another cloud</button>
              <button className="secondary" onClick={() => [...sel.items.keys()].forEach((p, i) => setTimeout(() => download(sel.conn, p), i * 400))}>⬇ Download</button>
              <button className="secondary" onClick={() => setSel(null)}>Clear</button>
            </span>
          </div>
        )}
        <input ref={fileInput} type="file" multiple hidden onChange={(e) => { const fs = pickedFiles(e.target.files); e.target.value = ""; if (fs.length) upload(upTarget.current, fs); }} />
        <input ref={folderInput} type="file" hidden {...{ webkitdirectory: "" }} onChange={(e) => { const fs = pickedFiles(e.target.files); e.target.value = ""; if (fs.length) upload(upTarget.current, fs); }} />
      </section>
      {tip && hover && <div className="tip" style={{ left: hover.x + 14, top: hover.y + 16 }}>{tip}</div>}
      <Uploads list={uploads} onCancel={() => upAbort.current?.abort()} onClear={() => setUploads([])} />
      <Transfers list={transfers} operate={operate} onError={onError} />
    </>
  );
}
