import { useCallback, useEffect, useLayoutEffect, useRef, useState, type DragEvent, type ReactNode } from "react";
import { useLive } from "./live";
import { api, browsable, can, type Connection, type Entry, type Role, type Transfer, type TransferItem, Unauthorized } from "./api";
import { formatBytes } from "./Usage";
import { kindLabel } from "./Connections";
import { CloudBadge, brandOf } from "./CloudLogo";

// The Files screen is a map of the user's clouds: each connection is a cloud
// badge; clicking it opens its folder tree right beneath it. Dragging files
// or folders onto a folder of another cloud (or tapping "Send" and then a
// folder, on phones) starts a transfer; a line joins source and target, and
// while a transfer runs, coloured dashes flow along it in its direction.

// Items of one connection, being dragged or picked for sending.
interface Drag { conn: string; items: TransferItem[] }

// A drop waiting for the user's "Start".
interface Pending { from: Drag; to: Loc }

const where = (conn: string, path: string) => `${conn}${path ? " / " + path.split("/").join(" / ") : ""}`;

interface Loc { conn: string; path: string }

const keyOf = (conn: string, path: string) => conn + "\u0000" + path;
const cloudKey = (conn: string) => keyOf(conn, "#cloud");
const parentOf = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
const baseName = (p: string) => p.split("/").pop() || p;
// On S3, Azure and GCS the top level lists buckets; files cannot land there.
const bucketKinds = ["s3_keys", "s3_role", "azblob_connstr", "gcs_service_account"];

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

function Transfers({ list, operate, onError, colors }: { list: Transfer[]; operate: boolean; onError: (e: unknown) => void; colors: Record<string, string> }) {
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
                <strong className="ellipsis" title={names}>{colors["t" + t.id.replace(/\W/g, "")] && <span className="swatch" style={{ background: colors["t" + t.id.replace(/\W/g, "")] }} />}{names}</strong>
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

// ---- Lines between source and target ----

interface Line { id: string; from: Loc; to: Loc; color: string; flow: boolean; label?: string }

const palette = ["#0969da", "#8250df", "#bf3989", "#1a7f37", "#bc4c00", "#0598bc"];

// Finds the element showing loc: the row itself, else its nearest visible
// parent folder, else the cloud badge.
function anchor(els: Map<string, HTMLElement>, l: Loc): HTMLElement | undefined {
  for (let p = l.path; ; p = parentOf(p)) {
    const el = els.get(keyOf(l.conn, p));
    if (el?.isConnected) return el;
    if (!p) break;
  }
  return els.get(cloudKey(l.conn));
}

function Lines({ lines, els, box }: { lines: Line[]; els: React.MutableRefObject<Map<string, HTMLElement>>; box: React.RefObject<HTMLDivElement | null> }) {
  const [paths, setPaths] = useState<{ id: string; d: string; w: number; h: number }[]>([]);
  useLayoutEffect(() => {
    if (lines.length === 0) { setPaths([]); return; }
    let raf = 0;
    let last = "";
    const frame = () => {
      const b = box.current;
      if (b) {
        const br = b.getBoundingClientRect();
        const pos = (r: DOMRect, x: number) => ({ x: x - br.left + b.scrollLeft, y: r.top + r.height / 2 - br.top + b.scrollTop });
        let lanes = 0;
        const out = lines.flatMap((ln) => {
          const s = anchor(els.current, ln.from), t = anchor(els.current, ln.to);
          if (!s || !t || s === t) return [];
          const sr = s.getBoundingClientRect(), tr = t.getBoundingClientRect();
          const overlap = sr.left < tr.right && tr.left < sr.right; // same column (stacked on phones)
          let a, z;
          if (overlap) { a = pos(sr, sr.right - 44); z = pos(tr, tr.right - 44); }
          else if (tr.left >= sr.right) { a = pos(sr, sr.right); z = pos(tr, tr.left); }
          else { a = pos(sr, sr.left); z = pos(tr, tr.right); }
          // Clouds in between: run along a lane under the trees instead of across them.
          const lo = Math.min(sr.right, tr.right), hi = Math.max(sr.left, tr.left);
          const cols = overlap ? [] : Array.from(b.querySelectorAll<HTMLElement>(".cloud-col")).map((c) => c.getBoundingClientRect()).filter((r) => r.left >= lo - 1 && r.right <= hi + 1);
          if (cols.length) {
            const lane = Math.max(...Array.from(b.querySelectorAll<HTMLElement>(".cloud-col")).map((c) => c.getBoundingClientRect().bottom)) - br.top + b.scrollTop + 16 + 12 * lanes++;
            const dir = Math.sign(z.x - a.x);
            const g1 = a.x + dir * 20, g2 = z.x - dir * 20, r = 10;
            const f = (n: number) => n.toFixed(1);
            const d = `M${f(a.x)} ${f(a.y)}H${f(g1 - dir * r)}Q${f(g1)} ${f(a.y)} ${f(g1)} ${f(a.y + r)}V${f(lane - r)}Q${f(g1)} ${f(lane)} ${f(g1 + dir * r)} ${f(lane)}H${f(g2 - dir * r)}Q${f(g2)} ${f(lane)} ${f(g2)} ${f(lane - r)}V${f(z.y + r)}Q${f(g2)} ${f(z.y)} ${f(g2 + dir * r)} ${f(z.y)}H${f(z.x)}`;
            return [{ id: ln.id, d, w: b.scrollWidth, h: Math.max(b.scrollHeight, lane + 10) }];
          }
          const dx = overlap ? 36 : Math.max(40, Math.abs(z.x - a.x) / 2);
          const c1 = overlap ? a.x + dx : a.x + Math.sign(z.x - a.x || 1) * dx;
          const c2 = overlap ? z.x + dx : z.x - Math.sign(z.x - a.x || 1) * dx;
          return [{ id: ln.id, d: `M${a.x.toFixed(1)} ${a.y.toFixed(1)}C${c1.toFixed(1)} ${a.y.toFixed(1)} ${c2.toFixed(1)} ${z.y.toFixed(1)} ${z.x.toFixed(1)} ${z.y.toFixed(1)}`, w: b.scrollWidth, h: b.scrollHeight }];
        });
        const sig = JSON.stringify(out);
        if (sig !== last) { last = sig; setPaths(out); }
      }
      raf = requestAnimationFrame(frame);
    };
    frame();
    return () => cancelAnimationFrame(raf);
  }, [lines, els, box]);
  if (paths.length === 0) return null;
  const w = Math.max(...paths.map((p) => p.w)), h = Math.max(...paths.map((p) => p.h));
  return (
    <svg className="flow-lines" width={w} height={h} aria-hidden="true">
      <defs>
        {lines.map((ln) => (
          <marker key={ln.id} id={"arrow-" + ln.id} viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0 0L10 5L0 10z" fill={ln.color} />
          </marker>
        ))}
      </defs>
      {paths.map((p) => {
        const ln = lines.find((l) => l.id === p.id);
        if (!ln) return null; // paths catch up on the next frame
        return (
          <g key={p.id} className={ln.flow ? "flow" : "plan"}>
            <path d={p.d} className="track" stroke={ln.color} />
            <path d={p.d} className="dash" stroke={ln.color} markerEnd={`url(#arrow-${ln.id})`} />
            {ln.flow && [0, 0.6, 1.2].map((delay) => (
              <circle key={delay} r="4.5" fill={ln.color}>
                <animateMotion dur="1.8s" begin={`${delay}s`} repeatCount="indefinite" path={p.d} />
              </circle>
            ))}
          </g>
        );
      })}
    </svg>
  );
}

// ---- The map ----

type Listing = Entry[] | "loading" | { error: string };
type Size = { bytes: number; files: number; partial?: boolean } | "loading" | "error";
interface Space { used: number; total: number }

const sizeText = (s: Size | undefined) =>
  s === undefined ? "" : s === "loading" ? "…" : s === "error" ? "?" : (s.partial ? "≥ " : "") + formatBytes(s.bytes);

export default function Files({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const operate = can.operate(role);
  const [conns, setConns] = useState<Connection[] | null>(null);
  const [open, setOpen] = useState<Set<string>>(new Set()); // opened clouds
  const [expanded, setExpanded] = useState<Set<string>>(new Set()); // opened folders (keyOf)
  const [lists, setLists] = useState<Record<string, Listing>>({});
  const [sizes, setSizes] = useState<Record<string, Size>>({});
  const [spaces, setSpaces] = useState<Record<string, Space | null>>({});
  const [sel, setSel] = useState<{ conn: string; paths: Set<string> }>({ conn: "", paths: new Set() });
  const [drag, setDrag] = useState<Drag | null>(null);
  const [over, setOver] = useState<Loc | null>(null);
  const [picking, setPicking] = useState<Drag | null>(null); // tap mode: choose the target folder
  const [pending, setPending] = useState<Pending | null>(null);
  const [transfers, setTransfers] = useState<Transfer[]>([]);
  const [uploads, setUploads] = useState<Upload[]>([]);
  const upAbort = useRef<AbortController | null>(null);
  const nextID = useRef(1);
  const seen = useRef<Set<string> | null>(null); // finished transfers already handled
  const els = useRef(new Map<string, HTMLElement>());
  const box = useRef<HTMLDivElement>(null);
  const listsRef = useRef(lists);
  listsRef.current = lists;
  const fileInput = useRef<HTMLInputElement>(null);
  const folderInput = useRef<HTMLInputElement>(null);
  const upTarget = useRef<Loc | null>(null);

  const reg = (k: string) => (el: HTMLElement | null) => { if (el) els.current.set(k, el); else els.current.delete(k); };
  const connOf = (name: string) => conns?.find((c) => c.name === name);

  const load = useCallback((conn: string, path: string) => {
    const k = keyOf(conn, path);
    setLists((x) => ({ ...x, [k]: x[k] && x[k] !== "loading" && !("error" in (x[k] as object)) ? x[k] : "loading" }));
    api.browse(conn, path).then((r) => setLists((x) => ({ ...x, [k]: r.entries })), (e) => {
      if (e instanceof Unauthorized) onError(e);
      setLists((x) => ({ ...x, [k]: { error: (e as Error).message } }));
    });
  }, [onError]);

  const measure = useCallback((conn: string, path: string) => {
    const k = keyOf(conn, path);
    setSizes((x) => ({ ...x, [k]: "loading" }));
    api.size(conn, path).then((r) => setSizes((x) => ({ ...x, [k]: r })), () => setSizes((x) => ({ ...x, [k]: "error" })));
  }, []);

  const loadSpace = useCallback((c: Connection) => {
    api.space(c.name).then((r) => setSpaces((x) => ({ ...x, [c.name]: r.known ? { used: r.used ?? 0, total: r.total ?? 0 } : null })), () => setSpaces((x) => ({ ...x, [c.name]: null })));
  }, []);

  const fetchConns = useCallback(() => api.connections().then((r) => {
    const cs = r.connections.filter((c) => browsable(c.kind));
    setConns(cs);
    cs.forEach(loadSpace);
    setOpen((o) => new Set([...o].filter((n) => cs.some((c) => c.name === n))));
  }, onError), [onError, loadSpace]);
  useEffect(() => { fetchConns(); }, [fetchConns]);
  useLive(["connections"], fetchConns); // a cloud added or removed on the website or in the app

  // Reloads every listing of conn already on screen.
  const refresh = useCallback((conn: string) => {
    for (const k of Object.keys(listsRef.current)) {
      const [c, p] = k.split("\u0000");
      if (c === conn) load(c, p);
    }
    setSizes((x) => Object.fromEntries(Object.entries(x).filter(([k]) => !k.startsWith(conn + "\u0000"))));
  }, [load]);

  const toggleCloud = (c: Connection) => {
    const s = new Set(open);
    if (s.has(c.name)) { s.delete(c.name); setOpen(s); return; }
    s.add(c.name);
    setOpen(s);
    const root = c.root ?? "";
    if (!lists[keyOf(c.name, root)]) load(c.name, root);
    if (sizes[keyOf(c.name, root)] === undefined && spaces[c.name] == null) measure(c.name, root);
  };

  const toggleFolder = (conn: string, path: string) => {
    const k = keyOf(conn, path);
    const s = new Set(expanded);
    if (s.has(k)) s.delete(k);
    else { s.add(k); if (!lists[k] || typeof lists[k] === "object" && "error" in (lists[k] as object)) load(conn, path); }
    setExpanded(s);
  };

  // Top-level folders of an opened cloud get their sizes measured, two at a
  // time, when the provider does not report folder sizes itself.
  const queue = useRef<Loc[]>([]);
  const running = useRef(0);
  const pump = useCallback(() => {
    while (running.current < 2 && queue.current.length) {
      const l = queue.current.shift()!;
      running.current++;
      const k = keyOf(l.conn, l.path);
      setSizes((x) => ({ ...x, [k]: "loading" }));
      api.size(l.conn, l.path).then((r) => setSizes((x) => ({ ...x, [k]: r })), () => setSizes((x) => ({ ...x, [k]: "error" })))
        .finally(() => { running.current--; pump(); });
    }
  }, []);
  useEffect(() => {
    if (!conns) return;
    for (const c of conns) {
      if (!open.has(c.name) || bucketKinds.includes(c.kind)) continue;
      const l = lists[keyOf(c.name, c.root ?? "")];
      if (!Array.isArray(l)) continue;
      for (const e of l.filter((e) => e.dir && e.size <= 0).slice(0, 20)) {
        const k = keyOf(c.name, e.path);
        if (sizes[k] === undefined && !queue.current.some((q) => keyOf(q.conn, q.path) === k)) queue.current.push({ conn: c.name, path: e.path });
      }
    }
    pump();
  }, [conns, open, lists, sizes, pump]);

  // ---- transfers ----
  const poll = useCallback(() => api.transfers().then((r) => {
    setTransfers(r.transfers);
    const first = seen.current === null;
    seen.current ??= new Set();
    for (const t of r.transfers) {
      if (!t.finished || seen.current.has(t.id)) continue;
      seen.current.add(t.id);
      if (first) continue;
      refresh(t.request.destination_connection); // show what arrived
      const c = conns?.find((x) => x.name === t.request.destination_connection);
      if (c) loadSpace(c);
    }
  }, onError), [onError, refresh, conns, loadSpace]);
  useLive(["transfers"], poll);
  const active = transfers.some((t) => !t.finished);
  useEffect(() => {
    poll();
    const id = setInterval(poll, active ? 1500 : 10000);
    return () => clearInterval(id);
  }, [poll, active]);

  // Uploads files from the user's computer, three at a time, each streamed to the cloud.
  const upload = async (target: Loc, files: LocalFile[]) => {
    const batch: Upload[] = files.map((f) => ({ id: nextID.current++, name: f.rel, conn: target.conn, folder: target.path, size: f.file.size, loaded: 0, state: "queued" }));
    const byID = new Map(batch.map((u, i) => [u.id, files[i]]));
    setUploads((l) => [...l.filter((u) => u.state !== "done"), ...batch]);
    const ctl = upAbort.current && !upAbort.current.signal.aborted ? upAbort.current : (upAbort.current = new AbortController());
    const patch = (id: number, p: Partial<Upload>) => setUploads((l) => l.map((u) => (u.id === id ? { ...u, ...p } : u)));
    const q = [...batch];
    const worker = async () => {
      for (let u = q.shift(); u; u = q.shift()) {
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
  const pickUpload = (target: Loc, folder: boolean) => { upTarget.current = target; (folder ? folderInput : fileInput).current?.click(); };
  const onPicked = (list: FileList | null) => { const fs = pickedFiles(list); if (fs.length && upTarget.current) upload(upTarget.current, fs); };

  // ---- drag and drop ----
  const canDrop = (d: Drag | null, to: Loc) => {
    const c = connOf(to.conn);
    if (!c || c.access === "read" || (!to.path && bucketKinds.includes(c.kind))) return false;
    if (!d) return true;
    return !d.items.some((i) => i.path === to.path && d.conn === to.conn) && !d.items.some((i) => d.conn === to.conn && (to.path === parentOf(i.path) || (i.dir && to.path.startsWith(i.path + "/"))));
  };
  const fromPC = (e: DragEvent) => drag === null && operate && e.dataTransfer.types.includes("Files");
  const dropHandlers = (to: Loc) => ({
    onDragOver: (e: DragEvent) => {
      if (!(drag ? canDrop(drag, to) : fromPC(e) && canDrop(null, to))) return;
      e.preventDefault();
      e.stopPropagation();
      e.dataTransfer.dropEffect = "copy";
      if (over?.conn !== to.conn || over.path !== to.path) setOver(to);
    },
    onDragLeave: (e: DragEvent) => { if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node)) setOver((o) => (o && o.conn === to.conn && o.path === to.path ? null : o)); },
    onDrop: (e: DragEvent) => {
      if (drag) {
        if (!canDrop(drag, to)) return;
        e.preventDefault();
        e.stopPropagation();
        setPending({ from: drag, to });
        setDrag(null);
      } else if (fromPC(e) && canDrop(null, to)) {
        e.preventDefault();
        e.stopPropagation();
        droppedFiles(e.dataTransfer).then((fs) => { if (fs.length) upload(to, fs); }, onError);
      }
      setOver(null);
    },
  });
  const itemsFor = (conn: string, en: Entry): TransferItem[] => {
    const l = Object.values(lists).flatMap((x) => (Array.isArray(x) ? x : []));
    if (sel.conn === conn && sel.paths.has(en.path)) return [...sel.paths].map((p) => ({ path: p, dir: l.find((x) => x.path === p)?.dir ?? false }));
    return [{ path: en.path, dir: en.dir }];
  };
  const toggleSel = (conn: string, p: string) => {
    const s = new Set(sel.conn === conn ? sel.paths : []);
    if (s.has(p)) s.delete(p); else s.add(p);
    setSel({ conn, paths: s });
  };
  const choose = (to: Loc) => { if (picking) { setPending({ from: picking, to }); setPicking(null); } };

  const start = async () => {
    if (!pending) return;
    const p = pending;
    setPending(null);
    setSel({ conn: "", paths: new Set() });
    try {
      await api.startTransfer(p.from.conn, p.from.items, p.to.conn, p.to.path);
      poll();
    } catch (e) {
      onError(e);
    }
  };

  // ---- rendering ----
  const lines: Line[] = [];
  transfers.filter((t) => !t.finished).forEach((t, i) => {
    const it = t.request.items[0];
    if (it) lines.push({ id: "t" + t.id.replace(/\W/g, ""), from: { conn: t.request.source_connection, path: it.path }, to: { conn: t.request.destination_connection, path: t.request.destination_path }, color: palette[i % palette.length], flow: true });
  });
  if (pending) lines.push({ id: "pending", from: { conn: pending.from.conn, path: pending.from.items[0]?.path ?? "" }, to: pending.to, color: "#d4a72c", flow: false });
  else if (drag && over) lines.push({ id: "drag", from: { conn: drag.conn, path: drag.items[0]?.path ?? "" }, to: over, color: "#1f883d", flow: false });

  const isOver = (l: Loc) => over?.conn === l.conn && over.path === l.path;
  const target = (l: Loc) => !!picking && canDrop(picking, l);

  const folderSize = (conn: string, en: Entry): ReactNode => {
    if (!en.dir) return en.size > 0 ? formatBytes(en.size) : "";
    if (en.size > 0) return formatBytes(en.size);
    const s = sizes[keyOf(conn, en.path)];
    if (s !== undefined) return <span title={s !== "loading" && s !== "error" ? `${s.files.toLocaleString("en-US")} files` : undefined}>{sizeText(s)}</span>;
    return <button className="link size-calc" onClick={(e) => { e.stopPropagation(); measure(conn, en.path); }} title="Calculate folder size">size</button>;
  };

  const tree = (c: Connection, path: string, depth: number): ReactNode => {
    const k = keyOf(c.name, path);
    const l = lists[k];
    if (l === undefined || l === "loading") return <li className="muted tree-msg" style={{ paddingLeft: 12 + depth * 18 }}>Loading…</li>;
    if (!Array.isArray(l)) return <li className="error tree-msg" style={{ paddingLeft: 12 + depth * 18 }}>{l.error}</li>;
    if (l.length === 0) return <li className="muted tree-msg" style={{ paddingLeft: 12 + depth * 18 }}>Empty folder</li>;
    return l.map((en) => {
      const ek = keyOf(c.name, en.path);
      const loc = { conn: c.name, path: en.path };
      const exp = en.dir && expanded.has(ek);
      const selected = sel.conn === c.name && sel.paths.has(en.path);
      const drops = en.dir && operate ? dropHandlers(loc) : {};
      return (
        <li key={ek} className="tree-item">
          <div ref={reg(ek)} className={"tree-row" + (selected ? " sel" : "") + (isOver(loc) ? " over" : "") + (en.dir ? " dir" : "")} style={{ paddingLeft: 6 + depth * 18 }}
            draggable={operate} onDragStart={(e) => { const d = { conn: c.name, items: itemsFor(c.name, en) }; e.dataTransfer.effectAllowed = "copy"; e.dataTransfer.setData("text/plain", d.items.map((i) => baseName(i.path)).join(", ")); setDrag(d); }}
            onDragEnd={() => { setDrag(null); setOver(null); }} {...drops}
            onClick={() => en.dir && !picking && toggleFolder(c.name, en.path)}>
            <span className="caret">{en.dir ? (exp ? "▾" : "▸") : ""}</span>
            {operate && !picking && <input type="checkbox" checked={selected} onClick={(e) => e.stopPropagation()} onChange={() => toggleSel(c.name, en.path)} aria-label="Select" />}
            <span className="icon">{en.dir ? (exp ? "📂" : "📁") : "📄"}</span>
            <span className="name" title={en.name}>{en.name}</span>
            <span className="size">{folderSize(c.name, en)}</span>
            {picking && en.dir && target(loc) && <button className="here" onClick={(e) => { e.stopPropagation(); choose(loc); }}>Send here</button>}
            {!picking && operate && en.dir && c.access !== "read" && <button className="link act" title="Upload files from your computer into this folder" onClick={(e) => { e.stopPropagation(); pickUpload(loc, false); }}>⬆</button>}
            {!picking && <a className="act" href={api.downloadURL(c.name, en.path)} download title={en.dir ? "Download to your computer (.zip)" : "Download to your computer"} onClick={(e) => e.stopPropagation()}>⬇</a>}
          </div>
          {exp && <ul className="tree">{tree(c, en.path, depth + 1)}</ul>}
        </li>
      );
    });
  };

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
  const selCount = sel.paths.size;
  return (
    <>
      <section className="card">
        <div className="row">
          <h2>Files</h2>
          {active && <span className="badge running">{transfers.filter((t) => !t.finished).length} transfer{transfers.filter((t) => !t.finished).length === 1 ? "" : "s"} running</span>}
        </div>
        <p className="muted">
          {!operate ? "Click a cloud to browse it; transfers require the operator or admin role."
            : picking ? null
            : <><span className="wide-only">Click a cloud to open it. Drag files or folders onto a folder in another cloud to copy them there; you can also drop files from your computer. </span><span className="narrow-only">Tap a cloud to open it. Tick files, tap <strong>Send</strong>, then tap the folder to send them to. </span>Files go directly between clouds; we never keep a copy.</>}
        </p>
        {picking && (
          <div className="confirm pick">
            <span>Choose the folder to send <strong>{picking.items.map((i) => baseName(i.path)).join(", ")}</strong> to: open a cloud and tap <strong>Send here</strong>.</span>
            <button className="secondary" onClick={() => setPicking(null)}>Cancel</button>
          </div>
        )}
        {pending && (
          <div className="confirm">
            <span>Copy <strong>{pending.from.items.map((i) => baseName(i.path)).join(", ")}</strong> from <strong>{pending.from.conn}</strong> to <strong>{where(pending.to.conn, pending.to.path)}</strong>?</span>
            <span className="form-actions">
              <button onClick={start}>Start</button>
              <button className="secondary" onClick={() => setPending(null)}>Cancel</button>
            </span>
          </div>
        )}
        {operate && selCount > 0 && !picking && !pending && (
          <div className="selbar">
            <span>{selCount} selected in <strong>{sel.conn}</strong></span>
            <span className="form-actions">
              <button onClick={() => setPicking({ conn: sel.conn, items: itemsFor(sel.conn, { path: [...sel.paths][0], name: "", dir: false, size: 0 }) })}>Send to another cloud</button>
              <button className="secondary" onClick={() => [...sel.paths].forEach((p, i) => setTimeout(() => download(sel.conn, p), i * 400))}>⬇ Download</button>
              <button className="secondary" onClick={() => setSel({ conn: "", paths: new Set() })}>Clear</button>
            </span>
          </div>
        )}
        <div className="cloudmap" ref={box}>
          {conns.map((c) => {
            const isOpen = open.has(c.name);
            const root = c.root ?? "";
            const rootLoc = { conn: c.name, path: root };
            const sp = spaces[c.name];
            const rs = sizes[keyOf(c.name, root)];
            const b = brandOf(c.kind);
            const drops = operate ? dropHandlers(rootLoc) : {};
            const flowing = transfers.some((t) => !t.finished && (t.request.source_connection === c.name || t.request.destination_connection === c.name));
            return (
              <div key={c.name} className={"cloud-col" + (isOpen ? " open" : "")} style={{ ["--brand" as string]: b.color, ["--tint" as string]: b.tint }}>
                <div ref={reg(cloudKey(c.name))} className={"cloud-head" + (isOver(rootLoc) ? " over" : "") + (flowing ? " flowing" : "")} {...drops}>
                  <button className="cloud-btn" onClick={() => toggleCloud(c)} aria-expanded={isOpen} title={isOpen ? "Close" : "Open"}>
                    <CloudBadge kind={c.kind} active={isOpen || isOver(rootLoc)} />
                    <span className="cloud-name">{c.name}</span>
                    <span className="muted small">{kindLabel[c.kind]}{c.access === "read" && " · view only"}{root && ` · ${baseName(root)}`}</span>
                  </button>
                  {sp ? (
                    <div className="quota" title={`${formatBytes(sp.used)} used${sp.total ? ` of ${formatBytes(sp.total)}` : ""}`}>
                      {sp.total > 0 && <div className="bar"><div style={{ width: `${Math.min(100, (sp.used / sp.total) * 100)}%`, background: b.color }} /></div>}
                      <span className="small">{formatBytes(sp.used)} used{sp.total > 0 && ` of ${formatBytes(sp.total)}`}</span>
                    </div>
                  ) : (
                    <div className="quota small">
                      {rs !== undefined ? <span>{sizeText(rs)}{rs !== "loading" && rs !== "error" && ` in ${rs.files.toLocaleString("en-US")} files`}</span>
                        : spaces[c.name] === null ? <button className="link" onClick={() => measure(c.name, root)}>Calculate size</button> : <span className="muted">…</span>}
                    </div>
                  )}
                  <div className="cloud-actions">
                    {picking && target(rootLoc) && <button className="here" onClick={() => choose(rootLoc)}>Send here</button>}
                    {!picking && isOpen && <button className="secondary" title="Refresh" onClick={() => { refresh(c.name); loadSpace(c); }}>⟳</button>}
                    {!picking && isOpen && operate && c.access !== "read" && canDrop(null, rootLoc) && (
                      <>
                        <button className="secondary" title="Upload files from your computer" onClick={() => pickUpload(rootLoc, false)}>⬆ Files</button>
                        <button className="secondary" title="Upload a folder from your computer" onClick={() => pickUpload(rootLoc, true)}>⬆ Folder</button>
                      </>
                    )}
                  </div>
                </div>
                {isOpen && <ul className="tree root">{tree(c, root, 0)}</ul>}
              </div>
            );
          })}
          <Lines lines={lines} els={els} box={box} />
        </div>
        <input ref={fileInput} type="file" multiple hidden onChange={(e) => { onPicked(e.target.files); e.target.value = ""; }} />
        <input ref={folderInput} type="file" hidden {...{ webkitdirectory: "" }} onChange={(e) => { onPicked(e.target.files); e.target.value = ""; }} />
      </section>
      <Uploads list={uploads} onCancel={() => upAbort.current?.abort()} onClear={() => setUploads([])} />
      <Transfers list={transfers} operate={operate} onError={onError} colors={Object.fromEntries(lines.filter((l) => l.flow).map((l) => [l.id, l.color]))} />
    </>
  );
}
