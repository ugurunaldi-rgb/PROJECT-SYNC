import { OneSpace, loadPools, savePools } from "./OneSpace";
import { useCallback, useEffect, useRef, useState, type DragEvent, type ReactNode } from "react";
import { useLive } from "./live";
import { api, browsable, can, type Connection, type Entry, type Pair, type Found, type Role, type Share, type Transfer, type TransferItem, type Answer, type TransferOptions, Unauthorized } from "./api";
import { formatBytes } from "./Usage";
import { connLabel } from "./Connections";
import { BrandLogo, brandById, brandIdOf, readPicked } from "./brands";
import { arrived, Transfers, say } from "./Transfers";
import PrivacyNote from "./PrivacyNote";
import { Search } from "./Search";
import { Duplicates } from "./Duplicates";
import { Photos } from "./Photos";
import { planPool, toggleIn, type Room } from "./pool";
import { OpenLinks, ShareDialog, type ToShare } from "./Share";
import { locale, rich, t, tServer, type Key } from "./i18n";
import { Dialog, PickPhotos, SiteLink, ViewMenu, inOrder, sortEntries, useCloudOrder, type Order } from "./extras";
import { freeText, NewFolder, spaceText } from "./Browse";
import { quickSchedule, type Quick } from "./quickSchedule";

// The Files screen has two sides: the source cloud on the left, the target
// cloud on the right. Tick files or folders on the left, choose a folder on
// the right and press "Move" (or drag from one side to the other). Files are
// copied: the originals stay where they are.

// Items of one connection, being dragged or picked for sending.
interface Drag { conn: string; items: TransferItem[] }

// A drop waiting for the user's "Start".
interface Pending { from: Drag; to: Loc }

const where = (conn: string, path: string) => `${conn}${path ? " / " + path.split("/").join(" / ") : ""}`;

interface Loc { conn: string; path: string }

const keyOf = (conn: string, path: string) => conn + "\u0000" + path;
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

type Look = "small" | "list" | "large" | "detail";
const looks: [Look, Key][] = [["small", "Small"], ["list", "List"], ["large", "Large"], ["detail", "Details"]];

interface Upload { id: number; name: string; conn: string; folder: string; size: number; loaded: number; state: "queued" | "running" | "done" | "failed" | "canceled"; error?: string; renamed?: boolean }

const upLabel: Record<Upload["state"], Key> = { queued: "queued", running: "uploading", done: "done", failed: "failed", canceled: "stopped" };
const upClass: Record<Upload["state"], string> = { queued: "queued", running: "running", done: "ok", failed: "error", canceled: "" };

function Uploads({ list, onCancel, onClear }: { list: Upload[]; onCancel: () => void; onClear: () => void }) {
  if (list.length === 0) return null;
  const size = list.reduce((a, u) => a + u.size, 0);
  const loaded = list.reduce((a, u) => a + (u.state === "done" ? u.size : u.loaded), 0);
  const active = list.some((u) => u.state === "queued" || u.state === "running");
  const failed = list.filter((u) => u.state === "failed");
  const done = list.filter((u) => u.state === "done").length;
  return (
    <section className="card" id="uploads">
      <div className="row">
        <h2>{t("Uploads from your computer")}</h2>
        {active ? <button className="danger" onClick={onCancel}>{t("Stop")}</button> : <button className="secondary" onClick={onClear}>{t("Clear list")}</button>}
      </div>
      <div className="muted small">{done.toLocaleString(locale())} / {t("{n} files", { n: list.length.toLocaleString(locale()) })} · {formatBytes(loaded)} / {formatBytes(size)}</div>
      <div className="bar"><div style={{ width: `${size > 0 ? Math.min(100, (loaded / size) * 100) : done === list.length ? 100 : 0}%` }} className={active ? "copying" : failed.length ? "partial" : "done"} /></div>
      <ul className="transfers">
        {list.filter((u) => u.state !== "done" || list.length <= 20).slice(0, 50).map((u) => (
          <li key={u.id}>
            <div className="row small">
              <span className="ellipsis" title={u.name}>{u.name}</span>
              <span className={"badge " + upClass[u.state]}>{t(upLabel[u.state])}{u.renamed ? " " + t("(renamed)") : ""}</span>
            </div>
            {u.state === "running" && <div className="bar"><div style={{ width: `${u.size ? (u.loaded / u.size) * 100 : 0}%` }} className="copying" /></div>}
            {u.error && <div className="error small">{u.error}</div>}
          </li>
        ))}
      </ul>
    </section>
  );
}

// ---- The two sides ----

type Side = "src" | "dst";
export const trashes = ["gdrive_oauth", "onedrive_oauth", "onedrive_app", "dropbox_oauth", "box_oauth"]; // connections.Trashes
// "new": nothing is said about the name, so a file of the same size counts as
// already there and a different one is kept beside it.
type Choice = Answer | "new";
const choices: Choice[] = ["new", "both", "skip", "overwrite"];
const answers: Record<Choice, Key> = { new: "Skip if the same, else keep both", both: "Keep both", skip: "Skip", overwrite: "Replace" };
const said = (each: Record<string, Choice>) => Object.fromEntries(Object.entries(each).filter((e): e is [string, Answer] => e[1] !== "new"));
const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;

// The browser folder a sync's address names (mirrors connections.FolderOf).
const folderOf = (uri: string) => uri.replace(/^[a-z0-9]+:\/\/((me|root)\/)?/, "").replace(/[?#].*$/, "").replace(/\/+$/, "");
const pairName = (s: string) => s.replace(/[^\p{L}\p{N} ._-]/gu, " ").replace(/\s+/g, " ").trim().slice(0, 90);


type Listing = Entry[] | "loading" | { error: string };
type Size = { bytes: number; files?: number; partial?: boolean } | "loading" | "error";
interface Space { used: number; total: number; files?: number; trash?: number; other?: number }


const sizeText = (s: Size | undefined) =>
  s === undefined ? "" : s === "loading" ? "…" : s === "error" ? "?" : (s.partial ? "≥ " : "") + formatBytes(s.bytes);

export default function Files({ role, onError, onConnect, found, onShown }: { role: Role; onError: (e: unknown) => void; onConnect: (provider?: "microsoft" | "google" | "google_photos" | "dropbox") => void; found?: Found | null; onShown?: () => void }) {
  const operate = can.operate(role);
  const [conns, setConns] = useState<Connection[] | null>(null);
  const [side, setSide] = useState({ src: "", dst: "" }); // the cloud shown on each side
  const [into, setInto] = useState<string | null>(null); // the folder chosen on the right (null = the cloud's top)
  const [expanded, setExpanded] = useState<Set<string>>(new Set()); // opened folders (side + keyOf)
  const [pairs, setPairs] = useState<Pair[]>([]);
  const [sharing, setSharing] = useState<ToShare | null>(null);
  const [links, setLinks] = useState<Share[]>([]);
  const foundDirs = useRef(new Set<string>()); // folders chosen from the search, whose listing may still load
  const [news, setNews] = useState(""); // "… has arrived"
  const [lists, setLists] = useState<Record<string, Listing>>({});
  const [sizes, setSizes] = useState<Record<string, Size>>({});
  const [spaces, setSpaces] = useState<Record<string, Space | null>>({});
  const [sel, setSel] = useState<{ conn: string; paths: Set<string> }>({ conn: "", paths: new Set() });
  const [drag, setDrag] = useState<Drag | null>(null);
  const [over, setOver] = useState<Loc | null>(null);
  const [pending, setPending] = useState<Pending | null>(null);
  const [also, setAlso] = useState<Loc | null>(null); // a second target, kept while the right side shows another
  // Cloud pooling: the spaces joined from ticked clouds (none = off).
  const [pools, setPools] = useState<string[][]>([]);
  useEffect(() => { loadPools().then(setPools, () => undefined); }, []);
  const [pooling, setPooling] = useState(false); // a pooled send is being worked out
  const [poolAt, setPoolAt] = useState(0); // which joined space is the destination (-1 = a single cloud)
  const pool = pools[poolAt];
  const toPool = (pool?.length ?? 0) >= 2;
  const keepPools = (v: string[][]) => { setPools(v); savePools(v).catch(onError); };
  const [transfers, setTransfers] = useState<Transfer[]>([]);
  const [uploads, setUploads] = useState<Upload[]>([]);
  const upAbort = useRef<AbortController | null>(null);
  const nextID = useRef(1);
  const seen = useRef<Set<string> | null>(null); // finished transfers already handled
  const listsRef = useRef(lists);
  listsRef.current = lists;
  const sizesRef = useRef(sizes);
  sizesRef.current = sizes;
  const fileInput = useRef<HTMLInputElement>(null);
  const { order: cloudOrder, move: moveCloud } = useCloudOrder();
  const [sort, setSort] = useState<{ by: Order; back: boolean }>({ by: "name", back: false });
  const [mail, setMail] = useState(false);
  const [look, setLook] = useState<Look>(() => (localStorage.getItem("ps-look") as Look) || "list");
  const [clash, setClash] = useState<{ from: Drag; targets: Loc[]; names: string[]; each: Record<string, Choice>; options: TransferOptions } | null>(null);
  const upTarget = useRef<Loc | null>(null);

  const connOf = (name: string) => conns?.find((c) => c.name === name);

  // the newest question about a folder wins: an older answer must not come back over it
  const asked = useRef(new Map<string, number>());
  const load = useCallback((conn: string, path: string) => {
    const k = keyOf(conn, path);
    const n = (asked.current.get(k) ?? 0) + 1;
    asked.current.set(k, n);
    setLists((x) => ({ ...x, [k]: x[k] && x[k] !== "loading" && !("error" in (x[k] as object)) ? x[k] : "loading" }));
    api.browse(conn, path).then((r) => { if (asked.current.get(k) === n) setLists((x) => ({ ...x, [k]: r.entries })); }, (e) => {
      if (e instanceof Unauthorized) onError(e);
      if (asked.current.get(k) !== n) return;
      setLists((x) => ({ ...x, [k]: { error: (e as Error).message } }));
    });
  }, [onError]);

  const measure = useCallback((conn: string, path: string) => {
    const k = keyOf(conn, path);
    setSizes((x) => ({ ...x, [k]: "loading" }));
    api.size(conn, path).then((r) => setSizes((x) => ({ ...x, [k]: r })), () => setSizes((x) => ({ ...x, [k]: "error" })));
  }, []);

  // One request for all the folders of a Drive folder; what it does not
  // answer is left to be measured one by one.
  const bulked = useRef(new Set<string>());
  const measureAll = useCallback((dir: string, keys: string[]) => {
    bulked.current.add(dir);
    const [conn, path] = dir.split("\u0000");
    setSizes((x) => ({ ...x, ...Object.fromEntries(keys.map((k) => [k, "loading" as const])) }));
    const done = (all: Record<string, number>) => setSizes((x) => {
      const next = { ...x };
      for (const k of keys) {
        const n = all[k.split("\u0000")[1]!];
        if (n === undefined) delete next[k]; else next[k] = { bytes: n };
      }
      return next;
    });
    api.sizes(conn!, path!).then((r) => done(r.sizes ?? {}), () => done({}));
  }, []);

  const loadSpace = useCallback((c: Connection) => {
    api.space(c.name).then((r) => setSpaces((x) => ({ ...x, [c.name]: r.known ? { used: r.used ?? 0, total: r.total ?? 0, files: r.files, trash: r.trash, other: r.other } : null })), () => setSpaces((x) => ({ ...x, [c.name]: null })));
  }, []);

  const fetchConns = useCallback(() => api.connections().then((r) => {
    const cs = r.connections.filter((c) => browsable(c.kind));
    setConns(cs);
    cs.forEach(loadSpace);
    setSide((s) => {
      const has = (n: string) => cs.some((c) => c.name === n);
      const picked = readPicked(); // chosen on the home page
      const find = (id?: string) => cs.find((c) => brandIdOf(c) === id)?.name;
      const src = has(s.src) ? s.src : find(picked?.from) ?? cs.find((c) => c.name !== find(picked?.to))?.name ?? cs[0]?.name ?? "";
      const dst = has(s.dst) && s.dst !== src ? s.dst : find(picked?.to) ?? cs.find((c) => c.name !== src)?.name ?? "";
      return { src, dst: dst === src ? "" : dst };
    });
  }, onError), [onError, loadSpace]);
  useEffect(() => { fetchConns(); }, [fetchConns]);
  const loadPairs = useCallback(() => { api.pairs().then(setPairs, onError); }, [onError]);
  useEffect(loadPairs, [loadPairs]);
  const loadLinks = useCallback(() => { api.shares().then((r) => setLinks(r.shares), onError); }, [onError]);
  useEffect(loadLinks, [loadLinks]);
  useLive(["pairs"], loadPairs);
  useLive(["connections"], fetchConns); // a cloud added or removed on the website or in the app

  // Reloads every listing of conn already on screen.
  const refresh = useCallback((conn: string) => {
    for (const k of Object.keys(listsRef.current)) {
      const [c, p] = k.split("\u0000");
      if (c === conn) load(c, p);
    }
    setSizes((x) => Object.fromEntries(Object.entries(x).filter(([k]) => !k.startsWith(conn + "\u0000"))));
    for (const k of [...bulked.current]) if (k.startsWith(conn + "\u0000")) bulked.current.delete(k);
  }, [load]);

  const rootOf = (name: string) => connOf(name)?.root ?? "";
  // Each side shows its cloud's top folder.
  useEffect(() => {
    for (const n of [side.src, side.dst]) {
      const root = conns?.find((c) => c.name === n)?.root ?? "";
      if (n && !listsRef.current[keyOf(n, root)]) load(n, root);
    }
  }, [side, conns, load]);
  // show puts a cloud on one side; picking the other side's cloud swaps them.
  const show = (at: Side, name: string) => {
    const other: Side = at === "src" ? "dst" : "src";
    // Ticks stay while only the right side changes: a second target is picked there.
    if (at === "src" ? side.src !== name : side.src === name) setSel({ conn: "", paths: new Set() });
    load(name, connOf(name)?.root ?? ""); // what is there now, not what was there before
    setSide((s) => (s[other] === name ? { src: s.dst, dst: s.src } : { ...s, [at]: name }));
    setInto(null);
  };

  // A cloud does not say when something changes in it, so what is on screen is
  // asked for again while the page is being looked at.
  useEffect(() => {
    const id = setInterval(() => {
      if (document.visibilityState !== "visible") return;
      const shown = new Set([...expanded].map((k) => k.slice(3)));
      for (const n of [side.src, side.dst]) if (n) shown.add(keyOf(n, connOf(n)?.root ?? ""));
      for (const k of shown) { const [c, p] = k.split("\u0000"); load(c!, p!); }
    }, 15000);
    return () => clearInterval(id);
  }, [side.src, side.dst, expanded, load, conns]);

  const toggleFolder = (at: Side, conn: string, path: string) => {
    const k = keyOf(conn, path);
    const s = new Set(expanded);
    if (s.has(at + k)) s.delete(at + k);
    else { s.add(at + k); if (!lists[k] || typeof lists[k] === "object" && "error" in (lists[k] as object)) load(conn, path); }
    setExpanded(s);
  };

  // Sizes show when the pointer rests on a cloud or row; folders whose size
  // the provider does not report are measured then (once).
  const hoverTimer = useRef(0);
  const hoverIn = (conn: string, path: string, need: boolean) => {
    clearTimeout(hoverTimer.current);
    if (!need) return;
    hoverTimer.current = window.setTimeout(() => { if (sizesRef.current[keyOf(conn, path)] === undefined) measure(conn, path); }, 300);
  };
  const hoverOut = () => clearTimeout(hoverTimer.current);

  // ---- transfers ----
  const poll = useCallback(() => api.transfers().then((r) => {
    setTransfers(r.transfers);
    const first = seen.current === null;
    seen.current ??= new Set();
    for (const t of r.transfers) {
      if (!t.finished || seen.current.has(t.id)) continue;
      seen.current.add(t.id);
      if (first) continue;
      setNews(arrived(t));
      refresh(t.request.destination_connection); // show what arrived
      const c = conns?.find((x) => x.name === t.request.destination_connection);
      if (c) loadSpace(c);
    }
  }, onError), [onError, refresh, conns, loadSpace]);
  useLive(["transfers"], poll);
  const running = transfers.filter((x) => !x.finished).length;
  const active = running > 0;
  useEffect(() => {
    poll();
    const id = setInterval(poll, active ? 1500 : 10000);
    return () => clearInterval(id);
  }, [poll, active]);

  // Uploads files from the user's computer, three at a time, each streamed to the cloud.
  const upload = async (target: Loc, picked: LocalFile[]) => {
    // Chrome on a Mac hands over names with the accents apart ("g" + breve): send them joined, as elsewhere.
    const chosen = picked.map((f) => ({ ...f, rel: f.rel.normalize("NFC") }));
    // Listed the moment they are dropped: asking the cloud what fits can take a while.
    const listed = chosen.map((f): Upload => ({ id: nextID.current++, name: f.rel, conn: target.conn, folder: target.path, size: f.file.size, loaded: 0, state: "queued" }));
    setUploads((l) => [...l.filter((u) => u.state !== "done"), ...listed]);
    requestAnimationFrame(() => document.getElementById("uploads")?.scrollIntoView({ block: "nearest", behavior: "smooth" }));
    const unlist = (keep: LocalFile[]) => setUploads((l) => l.filter((u) => !listed.some((x, i) => x.id === u.id && !keep.includes(chosen[i]!))));
    // What does not fit is said before anything is sent.
    let files = chosen, split = false;
    const l = await api.limits(target.conn).catch(() => undefined);
    if (l) {
      const max = l.max_file ?? 0, paid = l.may_max_file ?? 0, cut = paid || max;
      const large = files.filter((f) => cut > 0 && f.file.size > cut);
      if (large.length) {
        const why = large.slice(0, 5).map((f) => say({ kind: paid ? "needs_plan" : "file_too_big", path: f.rel, size: f.file.size, limit: cut }));
        split = window.confirm([...why, "", t("Split: a large file arrives as pieces ending in .001, .002… You have to join them yourself: open the .001 file with 7-Zip, or on Windows use copy /b name.001+name.002 name, on Mac or Linux cat name.0* > name."), "", t("OK: split and send. Cancel: send without splitting.")].join("\n"));
        if (!split) files = files.filter((f) => !(max > 0 && f.file.size > max));
      }
      const total = files.reduce((n, f) => n + f.file.size, 0);
      if (l.free_known && total > l.free && !window.confirm(say({ kind: "no_space", size: total, limit: l.free }) + "\n" + t("Send anyway"))) { unlist([]); return; }
    }
    unlist(files);
    if (!files.length) return;
    const batch = listed.filter((_, i) => files.includes(chosen[i]!));
    const byID = new Map(listed.map((u, i) => [u.id, chosen[i]]));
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
          const r = await api.upload(u.conn, u.folder, f.rel, f.file, (loaded) => patch(id, { loaded }), ctl.signal, split);
          patch(u.id, { state: "done", loaded: u.size, renamed: r.renamed });
        } catch (e) {
          if (e instanceof Unauthorized) onError(e);
          patch(u.id, ctl.signal.aborted ? { state: "canceled" } : { state: "failed", error: (e as Error).message });
        }
      }
    };
    await Promise.all([worker(), worker(), worker()]);
    refresh(target.conn);
    setTimeout(() => refresh(target.conn), 4000); // some clouds list a new folder a moment late
  };
  const pickUpload = (target: Loc) => { upTarget.current = target; fileInput.current?.click(); };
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
    if (sel.conn === conn && sel.paths.has(en.path)) return [...sel.paths].map((p) => ({ path: p, dir: l.find((x) => x.path === p)?.dir ?? foundDirs.current.has(keyOf(conn, p)) }));
    return [{ path: en.path, dir: en.dir }];
  };
  const toggleSel = (conn: string, p: string) => {
    const s = new Set(sel.conn === conn ? sel.paths : []);
    if (s.has(p)) s.delete(p); else s.add(p);
    setSel({ conn, paths: s });
  };
  // choose ticks a search result on the source side, with its folders opened.
  const choose = (f: Found) => {
    const root = rootOf(f.connection);
    const parents = new Set(expanded);
    for (let p = parentOf(f.path); p !== root && p !== ""; p = parentOf(p)) {
      parents.add("src" + keyOf(f.connection, p));
      load(f.connection, p);
    }
    if (side.src !== f.connection) show("src", f.connection);
    setExpanded(parents);
    if (f.dir) foundDirs.current.add(keyOf(f.connection, f.path));
    setSel({ conn: f.connection, paths: new Set([f.path]) });
    document.querySelector(".sides")?.scrollIntoView({ block: "start" });
  };
  useEffect(() => { // picked on the Search tab: shown once the clouds are known
    if (found && conns) { choose(found); onShown?.(); }
  }, [found, conns]);
  // targetsFor adds the kept second target to the one chosen now.
  const targetsFor = (to: Loc) => (also && keyOf(also.conn, also.path) !== keyOf(to.conn, to.path) ? [also, to] : [to]);
  // send starts one transfer per target; they run side by side.
  const run = async (from: Drag, targets: Loc[], options: TransferOptions) => {
    setClash(null);
    setNews("");
    for (const to of targets) {
      try {
        await api.startTransfer(from.conn, from.items, to.conn, to.path, { mail: mail || undefined, check: true, ...options });
        setSel({ conn: "", paths: new Set() });
        setAlso(null);
      } catch (e) {
        onError(e);
      }
    }
    poll();
  };
  // Names already taken at a destination are asked about, never guessed.
  const send = async (from: Drag, targets: Loc[], options: TransferOptions = {}) => {
    setPending(null);
    const taken = new Set<string>();
    try {
      for (const to of targets) for (const n of (await api.clashes(from.conn, from.items, to.conn, to.path)).names) taken.add(n);
    } catch (e) { onError(e); return; }
    if (!taken.size) return run(from, targets, options);
    const names = [...taken];
    setClash({ from, targets, names, options, each: Object.fromEntries(names.map((n) => [n, "new" as Choice])) });
  };
  const moveAway = (from: Drag, targets: Loc[]) => {
    if (window.confirm(t("Move {n} items? Each file leaves {name} only after it has arrived. It goes to the recycle bin there.", { n: from.items.length, name: from.conn }))) send(from, targets, { move: true });
  };
  const erase = async (from: Drag) => {
    const names = from.items.map((i) => baseName(i.path)).join(", ");
    const folders = from.items.filter((i) => i.dir).map((i) => i.path), paths = from.items.filter((i) => !i.dir).map((i) => i.path);
    const forever = !trashes.includes(connOf(from.conn)?.kind ?? ""); // no recycle bin FlingSync can count on
    if (!window.confirm(forever ? (folders.length ? t("Delete {names} from {name}? Folders are deleted with everything in them. They are deleted for good and cannot be undone.", { names, name: from.conn }) : t("Delete {names} from {name}? They are deleted for good and cannot be undone.", { names, name: from.conn })) : (folders.length ? t("Delete {names} from {name}? Folders are deleted with everything in them. They go to that cloud's recycle bin.", { names, name: from.conn }) : t("Delete {names} from {name}? They go to that cloud's recycle bin.", { names, name: from.conn })))) return;
    try {
      const all = [...folders.map((p) => ({ p, dir: true })), ...paths.map((p) => ({ p, dir: false }))];
      for (let i = 0; i < all.length; i += 100) {
        const part = all.slice(i, i + 100);
        await api.deleteFiles(from.conn, part.filter((x) => !x.dir).map((x) => x.p), part.filter((x) => x.dir).map((x) => x.p), forever);
      }
      setSel({ conn: "", paths: new Set() });
      if (into !== null && from.items.some((i) => into === i.path || into.startsWith(i.path + "/"))) setInto(null);
    } catch (e) { onError(new Error(tServer((e as Error).message))); }
    refresh(from.conn);
  };

  // sendPooled puts each item whole on the pooled cloud with the most free room.
  const sendPooled = async (from: Drag, members: Connection[]) => {
    setPooling(true);
    setNews("");
    try {
      const listed = Object.entries(lists).flatMap(([k, l]) => (k.startsWith(from.conn + "\u0000") && Array.isArray(l) ? l : []));
      const items = await Promise.all(from.items.map(async (i) => {
        if (!i.dir) return { ...i, bytes: listed.find((e) => e.path === i.path)?.size ?? null };
        const sz = await api.size(from.conn, i.path);
        return { ...i, bytes: sz.partial ? null : sz.bytes };
      }));
      const rooms: Room[] = [];
      for (const c of members) { // asked again: the numbers on the screen may be old
        const sp = await api.space(c.name);
        if (sp.known && sp.total) rooms.push({ conn: c.name, path: c.root ?? "", free: sp.total - (sp.used ?? 0) });
      }
      const plan = planPool(items.filter((i) => i.bytes !== null), rooms);
      const sent: string[] = [], failed: string[] = [], done = new Set<string>();
      const names = (list: { path: string }[]) => list.map((i) => baseName(i.path)).join(", ");
      for (const g of plan.groups) {
        try { // one cloud refusing must not hide what already went to another
          await api.startTransfer(from.conn, g.items.map(({ path, dir }) => ({ path, dir })), g.to.conn, g.to.path, { check: true });
          sent.push(names(g.items) + " → " + g.to.conn);
          g.items.forEach((i) => done.add(i.path));
        } catch (e) {
          if (e instanceof Unauthorized) throw e;
          failed.push(names(g.items) + ": " + (e as Error).message);
        }
      }
      if (sent.length) setNews(sent.join(" · "));
      // What did not go stays ticked, so trying again cannot send anything twice.
      setSel({ conn: from.conn, paths: new Set(from.items.map((i) => i.path).filter((path) => !done.has(path))) });
      const unknown = items.filter((i) => i.bytes === null);
      // One message, or a later one would hide an earlier one.
      if (unknown.length) failed.push(t("Not sent, the size could not be measured: {files}", { files: names(unknown) }));
      if (plan.left.length) failed.push(t("Not sent, no single cloud has room: {files}", { files: names(plan.left) }));
      if (failed.length) onError(new Error(failed.join(" · ")));
    } catch (e) {
      onError(e);
    }
    setPooling(false);
    poll();
  };

  // ---- rendering ----
  const isOver = (l: Loc) => over?.conn === l.conn && over.path === l.path;

  const folderSize = (conn: string, en: Entry): ReactNode => {
    if (!en.dir) return en.size > 0 ? formatBytes(en.size) : "";
    if (en.size > 0) return formatBytes(en.size);
    const s = sizes[keyOf(conn, en.path)];
    if (s !== undefined) return <span title={s !== "loading" && s !== "error" && s.files !== undefined ? t("{n} files", { n: s.files.toLocaleString(locale()) }) : undefined}>{sizeText(s)}</span>;
    return <button className="link size-calc" onClick={(e) => { e.stopPropagation(); measure(conn, en.path); }} title={t("Calculate folder size")}>{t("size")}</button>;
  };

  const tree = (at: Side, c: Connection, path: string, depth: number): ReactNode => {
    const k = keyOf(c.name, path);
    const l = lists[k];
    const pad = { paddingLeft: 12 + depth * 20 };
    if (l === undefined || l === "loading") return <li className="muted tree-msg" style={pad}>{t("Loading…")}</li>;
    if (!Array.isArray(l)) return <li className="error tree-msg" style={pad}>{l.error}</li>;
    if (l.length === 0) return <li className="muted tree-msg" style={pad}>{t("Empty folder")}</li>;
    const measured = sort.by !== "big" ? l : l.map((e) => {
      const s = sizes[keyOf(c.name, e.path)];
      return e.dir && e.size <= 0 && typeof s === "object" ? { ...e, size: s.bytes } : e;
    });
    return sortEntries(measured, sort.by, sort.back).map((en) => {
      const ek = keyOf(c.name, en.path);
      const loc = { conn: c.name, path: en.path };
      const exp = en.dir && expanded.has(at + ek);
      const chosen = at === "src" ? sel.conn === c.name && sel.paths.has(en.path) : en.dir && into === en.path;
      const pickable = operate && (at === "src" || en.dir && canDrop(null, loc));
      const pick = () => (at === "src" ? toggleSel(c.name, en.path) : setInto(chosen ? null : en.path));
      const face = <><span className={"ic " + (en.dir ? "ic-dir" : "ic-file")} aria-hidden /><span className="name" title={en.name}>{en.name}</span></>;
      return (
        <li key={ek}>
          <div className={"tree-row" + (chosen ? " sel" : "") + (isOver(loc) ? " over" : "")} style={{ paddingLeft: 4 + depth * 20 }}
            draggable={operate} onDragStart={(e) => { const d = { conn: c.name, items: itemsFor(c.name, en) }; e.dataTransfer.effectAllowed = "copy"; e.dataTransfer.setData("text/plain", d.items.map((i) => baseName(i.path)).join(", ")); setDrag(d); }}
            onDragEnd={() => { setDrag(null); setOver(null); }} {...(en.dir && operate ? dropHandlers(loc) : {})}
            onMouseEnter={() => hoverIn(c.name, en.path, en.dir && en.size <= 0)} onMouseLeave={hoverOut}>
            {en.dir ? <button type="button" className={"caret" + (exp ? " open" : "")} aria-expanded={exp} aria-label={t(exp ? "Close {name}" : "Open {name}", { name: en.name })} onClick={() => toggleFolder(at, c.name, en.path)} /> : <span className="caret" />}
            {pickable ? <button type="button" className="pick" aria-pressed={chosen} onClick={pick} onDoubleClick={() => en.dir && !exp && toggleFolder(at, c.name, en.path)}>{face}</button> : <span className="pick">{face}</span>}
            {look === "detail" && !!en.modified && <span className="muted small modified">{new Date(en.modified).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" })}</span>}
              <span className="size">{folderSize(c.name, en)}</span>
            {at === "dst" && operate && en.dir && c.access !== "read" && <button type="button" className="act" aria-label={t("Upload files from your computer into this folder")} title={t("Upload files from your computer into this folder")} onClick={() => pickUpload(loc)}>↑</button>}
            {chosen && canShare(c.name) && <button type="button" className="row-share" onClick={() => setSharing({ conn: c.name, path: en.path, dir: en.dir, more: at === "src" ? from?.items.filter((i) => i.path !== en.path) : [] })}>{t("Share")}{at === "src" && sel.paths.size > 1 && ` (${sel.paths.size})`}</button>}
            {operate && chosen && c.access !== "read" && c.kind !== "gphotos_oauth" && <button type="button" className="row-share" onClick={() => { const d = at === "src" ? from : { conn: c.name, items: [{ path: en.path, dir: true }] }; if (d) erase(d); }}>{t("Delete")}{at === "src" && sel.paths.size > 1 && ` (${sel.paths.size})`}</button>}
            <a className="act" href={api.downloadURL(c.name, en.path)} download aria-label={en.dir ? t("Download to your computer (.zip)") : t("Download to your computer")} title={en.dir ? t("Download to your computer (.zip)") : t("Download to your computer")}>↓</a>
          </div>
          {exp && <ul className="tree">{tree(at, c, en.path, depth + 1)}</ul>}
        </li>
      );
    });
  };

  const visible = (conn: string, path: string, at: Side): string[] => {
    const l = lists[keyOf(conn, path)];
    if (!Array.isArray(l)) return [];
    return l.flatMap((e) => (e.dir ? [...(e.size > 0 ? [] : [keyOf(conn, e.path)]), ...(expanded.has(at + keyOf(conn, e.path)) ? visible(conn, e.path, at) : [])] : []));
  };
  const onScreen = (["src", "dst"] as Side[]).flatMap((at) => (side[at] ? visible(side[at], rootOf(side[at]), at) : []));
  const waiting = onScreen.filter((k) => sizes[k] === undefined);
  const measuring = Object.values(sizes).filter((s) => s === "loading").length;
  useEffect(() => { // two at a time, so a cloud is not flooded
    const dirOf = (k: string) => (k.includes("/") ? k.slice(0, k.lastIndexOf("/")) : k.slice(0, k.indexOf("\u0000") + 1));
    const drive = waiting.find((k) => connOf(k.split("\u0000")[0]!)?.kind === "gdrive_oauth" && !bulked.current.has(dirOf(k)));
    if (drive) { measureAll(dirOf(drive), waiting.filter((k) => dirOf(k) === dirOf(drive))); return; }
    for (const k of waiting.slice(0, Math.max(0, 2 - measuring))) { const [c, p] = k.split("\u0000"); measure(c!, p!); }
  }, [waiting.join("\n"), measuring, measure]);

  // Move is offered only where the original can go to a recycle bin; every new selection starts as Copy
  const [mode, setMode] = useState<"copy" | "move" | "sync">("copy");
  const [every, setEvery] = useState<Quick>("night");
  useEffect(() => { if (!sel.paths.size) setMode("copy"); }, [sel]);
  if (conns === null) return <p className="muted">{t("Loading…")}</p>;
  if (conns.length === 0 && !can.manage(role)) return <section className="card"><h2>{t("Files")}</h2><p>{t("No clouds have been assigned to you yet. Ask your admin for access.")}</p></section>;

  const totalText = (name: string) => {
    const sp = spaces[name], s = sizes[keyOf(name, rootOf(name))], l = lists[keyOf(name, rootOf(name))];
    const folders = Array.isArray(l) ? l.filter((e) => e.dir).length : 0;
    const size = sp ? spaceText(sp) : s !== undefined ? sizeText(s) : "";
    return [size, folders > 0 && (folders === 1 ? t("1 folder") : t("{n} folders", { n: folders.toLocaleString(locale()) }))].filter(Boolean).join(", ");
  };

  // One side: the clouds as icons (size and folders on hover), then the open cloud.
  // Files dragged onto the combined cloud are ticked; the Copy button below sends them.
  const roomiest = (group: string[]): Loc | null => {
    const left = (c: Connection) => { const s = spaces[c.name]; return s && s.total ? s.total - s.used : -1; };
    const c = poolable.filter((x) => group.includes(x.name)).sort((a, b) => left(b) - left(a))[0];
    return c ? { conn: c.name, path: c.root ?? "" } : null;
  };
  const groupDrop = (i: number) => ({
    onDragOver: (e: DragEvent) => { if (drag || fromPC(e)) { e.preventDefault(); e.stopPropagation(); e.dataTransfer.dropEffect = "copy"; } },
    onDrop: (e: DragEvent) => {
      const to = roomiest(pools[i] ?? []);
      if (!drag && fromPC(e)) {
        e.preventDefault();
        e.stopPropagation();
        setPoolAt(i);
        droppedFiles(e.dataTransfer).then((fs) => { if (fs.length && to) { setNews(t("Uploading to {name}", { name: to.conn })); upload(to, fs); } }, onError);
        return;
      }
      if (!drag) return;
      e.preventDefault();
      e.stopPropagation();
      setPoolAt(i);
      setSel({ conn: drag.conn, paths: new Set(drag.items.map((i) => i.path)) });
      setDrag(null);
      setOver(null);
    },
  });
  const shore = (at: Side) => {
    const c = connOf(side[at]);
    const root = c?.root ?? "";
    const rootLoc = { conn: side[at], path: root };
    const suggested = brandById(readPicked()?.[at === "src" ? "from" : "to"] ?? "");
    const missing = suggested && !conns.some((x) => brandIdOf(x) === suggested.id) ? suggested : undefined;
    return (
      <section className={"side " + at + " look-" + look + (c && isOver(rootLoc) ? " over" : "")} aria-label={at === "src" ? t("Source") : t("Destination")} {...(at === "dst" && toPool ? groupDrop(poolAt) : c && operate ? dropHandlers(rootLoc) : {})}>
        <p className="side-label">{at === "src" ? t("From here") : t("To here")}</p>
        <div className="tiles">
          {inOrder(conns, cloudOrder).map((x) => (
            <span key={x.name} className="tile-wrap" onMouseEnter={() => { if (!lists[keyOf(x.name, x.root ?? "")]) load(x.name, x.root ?? ""); hoverIn(x.name, x.root ?? "", spaces[x.name] === null); }} onMouseLeave={hoverOut}>
              <button type="button" className="tile" aria-pressed={x.name === side[at] && !(at === "dst" && toPool)} aria-label={x.name} onClick={() => { if (at === "dst") setPoolAt(-1); show(at, x.name); }}><BrandLogo id={brandIdOf(x)} />{x.kind === "gphotos_oauth" && <span className="under">Google Photos</span>}</button>
              {at === "dst" && !!freeText(spaces[x.name]) && <span className="room">{freeText(spaces[x.name])}</span>}
              <span className="tip" role="tooltip"><b>{x.name}</b><span>{totalText(x.name) || "…"}</span>{folderNames(lists[keyOf(x.name, x.root ?? "")])}</span>
            </span>
          ))}
          {at === "dst" && operate && pools.map((p, i) => p.length >= 2 && (
            <button key={i} type="button" className="tile group" aria-pressed={i === poolAt} onClick={() => setPoolAt(i)} {...groupDrop(i)}>{p.join(" + ")}</button>
          ))}
          {can.manage(role) && <button type="button" className="tile add" aria-label={t("Connect a new cloud")} title={t("Connect a new cloud")} onClick={() => onConnect()}>+</button>}
        </div>
        {at === "dst" && c && combine}
        {at === "dst" && c && secondTarget}
        {at === "dst" && !toPool && !!c && brandIdOf(c) === "yandex" && <p className="small">{t("Yandex Disk limits how much you can upload each month (about 10 GB on a free 5 GB account). When it is used up, you can still view and download.")}</p>}
        {at === "dst" && toPool ? (
          <>
          {operate && <button type="button" className="secondary" onClick={() => { const to = roomiest(pool!); if (to) pickUpload(to); }}>{t("Upload")}</button>}
          <OneSpace key={pool!.join("\n")} pool={pool!} conns={conns} onError={onError} onSplit={() => { keepPools(pools.filter((_, i) => i !== poolAt)); setPoolAt(0); }} />
          </>
        ) : c ? (
          <>
            <div className="side-head">
              <div><h2>{c.name}</h2><p>{[!connLabel(c).startsWith(c.name) && connLabel(c), c.access === "read" && t("view only"), root && baseName(root), totalText(c.name)].filter(Boolean).join(" · ") || "…"}</p></div>
              <span className="side-actions">
                {at === "dst" && operate && canDrop(null, rootLoc) && <button type="button" className="secondary" onClick={() => pickUpload(into === null ? rootLoc : { conn: c.name, path: into })}>{t("Upload")}</button>}
                {operate && c.access !== "read" && <NewFolder conn={c.name} folder={at === "dst" && into !== null ? into : root} onDone={() => refresh(c.name)} />}
                {conns.length > 1 && <span className="order-move">{([-1, 1] as const).map((by) => <button key={by} type="button" className="secondary" aria-label={t(by < 0 ? "Move {name} left" : "Move {name} right", { name: c.name })} onClick={() => moveCloud(inOrder(conns, cloudOrder).map((x) => x.name), c.name, by)}>{by < 0 ? "←" : "→"}</button>)}</span>}
                <button type="button" className="secondary" aria-label={t("Refresh")} title={t("Refresh")} onClick={() => { refresh(c.name); loadSpace(c); }}>⟳</button>
              </span>
            </div>
            <SiteLink conn={c} />
            {c.kind === "gphotos_oauth" && operate && <p className="muted small">{t("Google Photos does not let other apps delete. Delete it in Google Photos.")}</p>}
            {c.kind === "gphotos_oauth" && operate && <PickPhotos name={c.name} onPicked={() => refresh(c.name)} onError={onError} />}
            <ViewMenu order={sort.by} back={sort.back} onOrder={(by, back) => setSort({ by, back })} looks={looks} look={look} onLook={(v) => { setLook(v as Look); localStorage.setItem("ps-look", v); }} />
            {at === "src" && operate && Array.isArray(lists[keyOf(c.name, root)]) && (lists[keyOf(c.name, root)] as Entry[]).length > 0 && (() => {
              const top = lists[keyOf(c.name, root)] as Entry[];
              const all = sel.conn === c.name && top.every((e) => sel.paths.has(e.path));
              return <button type="button" className="link" onClick={() => { top.forEach((e) => e.dir && foundDirs.current.add(keyOf(c.name, e.path))); setSel({ conn: c.name, paths: new Set(all ? [] : top.map((e) => e.path)) }); }}>{all ? t("Clear these") : t("Select all")}</button>;
            })()}
            <ul className="tree root">{tree(at, c, root, 0)}</ul>
          </>
        ) : (
          <div className="side-empty">
            {missing ? <span className="tile big"><BrandLogo id={missing.id} size={44} /></span> : null}
            <p>{missing ? t("Connect {name} to see its folders here.", { name: missing.name }) : at === "src" ? t("Connect the cloud your files are in.") : t("Connect the cloud your files should go to.")}</p>
            {can.manage(role) && <button type="button" onClick={() => onConnect(missing?.signIn)}>{missing ? t("Connect {name}", { name: missing.name }) : t("Choose a cloud")}</button>}
          </div>
        )}
      </section>
    );
  };

  const dst = connOf(side.dst);
  const to: Loc | null = dst ? { conn: dst.name, path: into ?? dst.root ?? "" } : null;
  const picked = sel.conn === side.src ? [...sel.paths] : [];
  const from: Drag | null = picked.length ? { conn: side.src, items: itemsFor(side.src, { path: picked[0], name: "", dir: false, size: 0 }) } : null;
  const targets = to ? targetsFor(to) : [];
  // Only clouds that can be written to and that say how much room they have can be pooled.
  const poolable = conns.filter((c) => (spaces[c.name]?.total ?? 0) > 0 && canDrop(null, { conn: c.name, path: c.root ?? "" }));
  const members = pool ? poolable.filter((c) => pool.includes(c.name) && c.name !== side.src) : [];
  const pooled = !!pool && poolable.filter((c) => pool.includes(c.name)).length >= 2;
  const poolFree = members.reduce((n, c) => n + spaces[c.name]!.total - spaces[c.name]!.used, 0); // the source cannot receive
  const ready = !!from && (toPool ? pooled && members.length > 0 && !pooling : targets.length > 0 && targets.every((x) => canDrop(from, x)));
  const unjoined = poolable.filter((c) => !pools.some((p) => p.includes(c.name)));
  const combine = operate && (pools.length > 0 || poolable.length >= 2) && !also && (
    <div>
      <p className="second">
        <button type="button" className={pools.length ? "chip" : "secondary"} aria-pressed={pools.length > 0} onClick={() => { keepPools(pools.length ? pools.filter((p) => p.length >= 2) : [[]]); setPoolAt(0); }}>{t("Use my clouds as one space")}</button>
        {pools.length > 0 && pools.every((p) => p.length >= 2) && unjoined.length >= 2 && <button type="button" className="secondary" onClick={() => { setPoolAt(pools.length); keepPools([...pools, []]); }}>{t("Add another space")}</button>}
      </p>
      {pools.map((p, i) => (
        <p key={i} className="second">
          {poolable.filter((c) => p.includes(c.name) || unjoined.includes(c)).map((c) => (
            <label key={c.name} className="check"><input type="checkbox" checked={p.includes(c.name)} onChange={() => { setPoolAt(i); keepPools(toggleIn(pools, i, c.name)); }} />{c.name}</label>
          ))}
          {p.length < 2 ? <span>{t("Tick at least two clouds.")}</span> : i === poolAt && pooled && <span>{t("{free} free to receive. Each file or folder goes whole to the cloud with the most room.", { free: formatBytes(poolFree) })}</span>}
        </p>
      ))}
    </div>
  );
  const places = (list: Loc[]) => list.map((x) => where(x.conn, x.path)).join(" + ");
  // The second target is pinned from what the right side shows.
  const secondTarget = !toPool && operate && to && (also || canDrop(null, to)) && (
    <p className="second">
      {also ? (
        <button type="button" className="chip" onClick={() => setAlso(null)} aria-label={t("Remove the second target")}>{t("Also to {to}", { to: where(also.conn, also.path) })}<span aria-hidden>✕</span></button>
      ) : (
        <button type="button" className="secondary" onClick={() => setAlso(to)}>{t("+ Send to a second place too")}</button>
      )}
      {also && targets.length === 1 && <span>{t("Now pick the other folder or cloud.")}</span>}
    </p>
  );

  // Automatic backup: a nightly one-way sync of the ticked folder into the
  // chosen one. Off until the user turns it on; nothing is deleted there.
  const folder = from?.items.length === 1 && from.items[0].dir ? from.items[0].path : null;
  const backupTo = folder !== null && to ? (to.path ? to.path + "/" : "") + baseName(folder) : "";
  const backup = folder === null || !to ? undefined : pairs.find((p) => p.source_connection === side.src && p.destination_connection === to.conn && folderOf(p.source) === folder && folderOf(p.destination) === backupTo);
  const toggleBackup = async () => {
    if (folder === null || !to) return;
    try {
      if (backup) await api.update({ ...backup, enabled: !backup.enabled });
      else {
        const base = pairName(t("Backup of {folder}", { folder: baseName(folder) }));
        let name = base;
        for (let i = 2; pairs.some((p) => p.name === name); i++) name = `${base} ${i}`;
        await api.create({ name, source: "", destination: "", source_connection: side.src, source_folder: folder, destination_connection: to.conn, destination_folder: backupTo,
          every_seconds: 0, cron: `CRON_TZ=${tz} 0 2 * * *`, enabled: true, max_delete: -1, delete_missing: false, mode: "mirror" });
      }
      loadPairs();
    } catch (e) { onError(e); }
  };
  const count = picked.length;
  const canMove = !!from && ready && !toPool && !also && connOf(from.conn)?.access !== "read" && trashes.includes(connOf(from.conn)?.kind ?? "");
  const moving = mode === "move" && canMove;
  // A sync needs one folder to look into: everything ticked has to lie side by side
  const canSync = !!from && ready && !toPool && !also && from.items.every((i) => parentOf(i.path) === parentOf(from.items[0]!.path));
  const syncing = mode === "sync" && canSync;
  const syncNow = async () => {
    if (!from || !to) return;
    const first = from.items[0]!;
    const one = from.items.length === 1 && first.dir ? first : null; // a single folder is synced as a folder
    const base = pairName(`${from.items.length === 1 ? baseName(picked[0]) : from.conn} - ${to.conn}`);
    let name = base;
    for (let i = 2; pairs.some((p) => p.name === name); i++) name = `${base} ${i}`;
    try {
      await api.create({ name, source: "", destination: "", source_connection: from.conn, source_folder: one ? one.path : parentOf(first.path),
        destination_connection: to.conn, destination_folder: one && baseName(to.path) !== baseName(picked[0]) ? (to.path ? to.path + "/" : "") + baseName(picked[0]) : to.path,
        only: one ? undefined : from.items.map((i) => i.path.slice(i.path.lastIndexOf("/") + 1)),
        ...quickSchedule(every, tz),
        // Deleted at the source: to the destination's recycle bin, where it has
        // one. Changed on both sides: the newer stays, the older beside it.
        enabled: true, max_delete: -1, delete_missing: trashes.includes(connOf(to.conn)?.kind ?? ""), conflict_policy: "keep_both", mode: "mirror" });
      setSel({ conn: from.conn, paths: new Set() });
      await api.run(name); // the first copy does not wait for the schedule
      setNews(t("Sync queued") + ". " + t("You can see it on the Syncs tab."));
      loadPairs();
    } catch (e) { onError(e); }
  };
  const brandOf = (n: string) => { const c = connOf(n); return c ? brandIdOf(c) : ""; };
  const canShare = (n: string) => { const c = connOf(n); return operate && !!c && (c.access !== "read" || c.kind === "gphotos_oauth"); }; // Google Photos is only read: our own link needs no more
  return (
    <>
      {news && <p className="toast" role="status"><span aria-hidden>✓</span>{news}<button type="button" className="link" onClick={() => setNews("")}>{t("Close")}</button></p>}
      <Transfers list={transfers} brandOf={brandOf} operate={operate} onError={onError} onAgain={(x) => send({ conn: x.request.source_connection, items: x.request.items }, [{ conn: x.request.destination_connection, path: x.request.destination_path }])} running />
      <Uploads list={uploads} onCancel={() => upAbort.current?.abort()} onClear={() => setUploads([])} />
      {conns.length > 0 && <Search canShare={canShare} onShow={choose} onShare={(f) => setSharing({ conn: f.connection, path: f.path, dir: f.dir })} onError={onError} />}
      <div className="sides">{shore("src")}{shore("dst")}</div>
      {operate && conns.length > 1 && <Photos clouds={conns.filter((c) => c.access !== "read").map((c) => c.name)} sources={conns.filter((c) => browsable(c.kind)).map((c) => c.name)} brandOf={brandOf} onError={onError}
        onCopy={(conn, paths, to) => send({ conn, items: paths.map((path) => ({ path, dir: false })) }, [to])} />}
      {conns.length > 0 && <Duplicates brandOf={brandOf} canDelete={(n) => operate && connOf(n)?.access !== "read"} onDeleted={refresh} onError={onError} />}
      {operate && (
        <div className={"movebar" + (count || pending ? "" : " idle")}>
          {pending ? (
            <>
              <span className="movebar-text">{rich("Copy **{files}** from **{from}** to **{to}**?", { files: pending.from.items.map((i) => baseName(i.path)).join(", "), from: pending.from.conn, to: places(targetsFor(pending.to)) })}</span>
              <span className="movebar-go"><button type="button" className="secondary" onClick={() => setPending(null)}>{t("Cancel")}</button><button type="button" className="go" onClick={() => send(pending.from, targetsFor(pending.to))}>{t("Copy")}</button></span>
            </>
          ) : (
            <>
              <button type="button" role="switch" className="switch" aria-checked={!!backup?.enabled} disabled={!ready || folder === null || toPool} onClick={toggleBackup}><i aria-hidden />{backup?.enabled ? t("Automatic backup: on, every night") : t("Automatic backup: off")}</button>
              <span className="movebar-text">{!count ? t("Tick a folder or file on the left, or drag it to the right.") : toPool ? (ready ? t("Goes to whichever pooled cloud has the most room. The originals stay where they are.") : t("Tick at least two clouds.")) : !to ? t("Connect a second cloud first.") : !ready ? t("Choose a folder on the right.") : <>{t(moving ? "Move: cut from here, put there." : syncing ? (trashes.includes(connOf(to?.conn ?? "")?.kind ?? "") ? "Sync: copies now, then only what changes. What you delete at the source goes to the destination's recycle bin." : "Sync: copies now, then only what changes. Nothing is deleted.") : "Copy: stays here, also goes there.")}</>}</span>
              <span className="movebar-go">
                {count > 0 && from && !syncing && <label className="check"><input type="checkbox" checked={mail} onChange={(e) => setMail(e.target.checked)} />{t("Email me when it is done")}</label>}
                {count > 0 && (canMove || canSync) && <span role="group">{([["copy", "Copy", true], ["move", "Move", canMove], ["sync", "Synchronize", canSync]] as const).filter(([, , can]) => can).map(([v, label]) => { const on = (moving ? "move" : syncing ? "sync" : "copy") === v; return <button key={v} type="button" className={on ? "" : "secondary"} aria-pressed={on} onClick={() => setMode(v)}>{t(label)}</button>; })}</span>}
                {syncing && <span role="group">{([["hour", "Every hour"], ["night", "Every day at 00:00"], ["week", "Every week"], ["month", "Every month"]] as const).map(([v, label]) => <button key={v} type="button" className={every === v ? "" : "secondary"} aria-pressed={every === v} onClick={() => setEvery(v)}>{t(label)}</button>)}</span>}
                {count > 0 && <button type="button" className="secondary" onClick={() => picked.forEach((p, i) => setTimeout(() => download(side.src, p), i * 400))}>{t("Download")}</button>}
                <button type="button" className="go" disabled={!ready} onClick={() => from && ready && (syncing ? syncNow() : moving ? moveAway(from, targets) : toPool ? sendPooled(from, members) : send(from, targets))}>{syncing ? (count === 1 ? t("Sync {name}", { name: baseName(picked[0]) }) : t("Sync {n} items", { n: count })) : moving ? (count === 1 ? t("Move {name}", { name: baseName(picked[0]) }) : t("Move {n} items", { n: count })) : count === 1 ? t("Copy {name}", { name: baseName(picked[0]) }) : count > 1 ? t("Copy {n} items", { n: count }) : t("Copy")}</button>
              </span>
            </>
          )}
        </div>
      )}
      <Transfers list={transfers} brandOf={brandOf} operate={operate} onError={onError} onAgain={(x) => send({ conn: x.request.source_connection, items: x.request.items }, [{ conn: x.request.destination_connection, path: x.request.destination_path }])} />
      {!transfers.some((x) => !x.finished) && <PrivacyNote />}
      <OpenLinks list={links} brandOf={brandOf} onChange={loadLinks} onError={onError} />
      {clash && (
        <Dialog title={t("{n} names are already there", { n: clash.names.length })} onClose={() => setClash(null)}>
          <p>{t("For all of them:")} {choices.map((a) => <button key={a} type="button" className="secondary" onClick={() => setClash({ ...clash, each: Object.fromEntries(clash.names.map((n) => [n, a])) })}>{t(answers[a])}</button>)}</p>
          <ul className="clash-list">{clash.names.map((n) => (
            <li key={n}><span>{n}</span><select aria-label={n} value={clash.each[n]} onChange={(e) => setClash({ ...clash, each: { ...clash.each, [n]: e.target.value as Choice } })}>{choices.map((a) => <option key={a} value={a}>{t(answers[a])}</option>)}</select></li>
          ))}</ul>
          <div className="share-go">
            <button type="button" className="secondary" onClick={() => setClash(null)}>{t("Cancel")}</button>
            <button type="button" onClick={() => { const all = choices.find((a) => clash.names.every((n) => clash.each[n] === a)); run(clash.from, clash.targets, { ...clash.options, each: said(clash.each), conflict: all === "new" ? undefined : all }); }}>{t("Start")}</button>
          </div>
        </Dialog>
      )}
      {sharing && <ShareDialog item={sharing} onClose={() => setSharing(null)} onMade={loadLinks} />}
      <input ref={fileInput} type="file" multiple hidden onChange={(e) => { onPicked(e.target.files); e.target.value = ""; }} />
    </>
  );
}

// The first folders of a cloud, for the card shown on its icon.
function folderNames(l: Listing | undefined): ReactNode {
  const names = Array.isArray(l) ? l.filter((e) => e.dir).map((e) => e.name) : [];
  return names.length > 0 && <span className="tip-folders">{names.slice(0, 5).join(", ")}{names.length > 5 && "…"}</span>;
}
