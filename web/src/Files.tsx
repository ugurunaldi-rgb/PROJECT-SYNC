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

const kindIcon: Record<string, string> = { onedrive_oauth: "☁️", gdrive_oauth: "🟢", dropbox_oauth: "📦", box_oauth: "🗃️", s3_keys: "🪣", s3_role: "🪣", gcs_service_account: "🪣", azblob_connstr: "🔷" };

const crumbs = (path: string) => {
  const segs = path ? path.split("/") : [];
  return segs.map((name, i) => ({ name, path: segs.slice(0, i + 1).join("/") }));
};

const where = (conn: string, path: string) => `${conn}${path ? " / " + path.split("/").join(" / ") : ""}`;

interface Loc { conn: string; path: string }

function Pane({ side, conns, loc, setLoc, operate, drag, setDrag, onDrop, reload, onError }: {
  side: Side;
  conns: Connection[];
  loc: Loc;
  setLoc: (l: Loc) => void;
  operate: boolean;
  drag: Drag | null;
  setDrag: (d: Drag | null) => void;
  onDrop: (d: Drag, target: Loc | null) => void; // null = the other pane's open folder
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
  // Drops are accepted from the other pane, or between connections.
  const accepts = drag !== null && writable && (drag.side !== side || drag.conn !== conn);
  const dragOver = (e: DragEvent, target: string) => {
    if (!accepts) return;
    e.preventDefault();
    e.stopPropagation();
    e.dataTransfer.dropEffect = "copy";
    setOver(target);
  };
  const drop = (e: DragEvent, target: string) => {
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
        {entries?.length === 0 && !error && <li className="muted empty">Bu klasör boş. Dosyaları buraya sürükleyip bırakabilirsiniz.</li>}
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
          </li>
        ))}
      </ul>
      {operate && sel.size > 0 && entries && (
        <div className="pane-foot">
          <span>{sel.size} öğe seçili</span>
          <button onClick={() => {
            onDrop({ side, conn, items: entries.filter((x) => sel.has(x.path)).map((x) => ({ path: x.path, dir: x.dir })) }, null);
          }}><span className="wide-only">{side === "left" ? "Karşıya kopyala →" : "← Karşıya kopyala"}</span><span className="narrow-only">Diğer buluta gönder</span></button>
        </div>
      )}
    </div>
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
          {operate ? "Bir buluttaki dosya veya klasörü sürükleyip diğer buluttaki klasöre bırakın. Dosyalar doğrudan buluttan buluta aktarılır, bizde kopyası tutulmaz."
            : "Dosyalara göz atabilirsiniz; aktarım için operatör veya yönetici rolü gerekir."}
        </p>
        <p className="muted narrow-only">
          {operate ? "Dosyaları işaretleyin, \"Diğer buluta gönder\"e dokunun, sonra hedef klasörü açıp Başlat'a basın. Dosyalar doğrudan buluttan buluta aktarılır."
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
              reload={reload[side]} onError={onError} />
          ))}
        </div>
      </section>
      <Transfers list={transfers} operate={operate} onError={onError} />
    </>
  );
}
