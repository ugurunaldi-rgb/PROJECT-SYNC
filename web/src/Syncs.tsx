import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import { api, browsable, can, type Connection, type Entry, type Pair, type Role } from "./api";

// Customer "Senkronlar": pick two folders, a frequency and a direction.
// Schedules: "e:SECONDS" (interval) or "c:CRON" (cron in the browser's time zone).
const every: [string, string][] = [["e:0", "Yalnızca elle"], ["e:3600", "Her saat"], ["e:21600", "6 saatte bir"], ["e:86400", "Her gün"],
  ["c:0 2 * * *", "Her gece 02:00"], ["c:0 2 * * 1", "Her pazartesi 02:00"], ["c:0 2 1 * *", "Her ayın 1'i 02:00"], ["e:604800", "Her hafta"]];
const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
const stripTZ = (c: string) => c.replace(/^CRON_TZ=\S+\s+/, "");
const everyLabel = (p: Pair) => p.cron
  ? every.find(([v]) => v === "c:" + stripTZ(p.cron!))?.[1] ?? `zamanlama: ${stripTZ(p.cron)}`
  : every.find(([v]) => v === "e:" + p.every_seconds)?.[1] ?? `${Math.round(p.every_seconds / 60)} dakikada bir`;

function FolderPicker({ label, conns, conn, folder, onChange, onError }: {
  label: string; conns: Connection[]; conn: string; folder: string;
  onChange: (conn: string, folder: string) => void; onError: (e: unknown) => void;
}) {
  const [entries, setEntries] = useState<Entry[] | null>(null);
  useEffect(() => {
    if (!conn) return;
    setEntries(null);
    api.browse(conn, folder).then((r) => setEntries(r.entries.filter((e) => e.dir)), (e) => { onError(e); setEntries([]); });
  }, [conn, folder, onError]);
  const up = folder.includes("/") ? folder.slice(0, folder.lastIndexOf("/")) : "";
  const root = conns.find((c) => c.name === conn)?.root ?? "";
  return (
    <div className="picker">
      <div className="picker-head">
        <strong>{label}</strong>
        <select value={conn} onChange={(e) => onChange(e.target.value, conns.find((c) => c.name === e.target.value)?.root ?? "")}>
          {conns.map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
        </select>
      </div>
      <div className="picker-path">📂 {folder || "Ana klasör"}</div>
      <ul className="files small-list">
        {folder && folder !== root && <li className="file up" onClick={() => onChange(conn, up)}>⬆ Üst klasör</li>}
        {entries === null ? <li className="muted">Yükleniyor…</li> : entries.length === 0 ? <li className="muted">Alt klasör yok</li> :
          entries.map((e) => <li key={e.path} className="file" onClick={() => onChange(conn, e.path)}>📁 <span className="name">{e.name}</span></li>)}
      </ul>
    </div>
  );
}

function NewSync({ conns, onCreated, onError }: { conns: Connection[]; onCreated: () => void; onError: (e: unknown) => void }) {
  const first = conns[0], second = conns[Math.min(1, conns.length - 1)];
  const [src, setSrc] = useState({ conn: first.name, folder: first.root ?? "" });
  const [dst, setDst] = useState({ conn: second.name, folder: second.root ?? "" });
  const [name, setName] = useState("");
  const [when, setWhen] = useState("c:0 2 * * *");
  const [bisync, setBisync] = useState(false);
  const [busy, setBusy] = useState(false);
  const dstWritable = conns.find((c) => c.name === dst.conn)?.access !== "read";
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const base = name.trim() || `${src.folder.split("/").pop() || src.conn} → ${dst.conn}`;
      await api.create({
        name: base.replace(/[^\p{L}\p{N} ._-]/gu, " ").replace(/\s+/g, " ").trim().slice(0, 100),
        source_connection: src.conn, source_folder: src.folder, destination_connection: dst.conn, destination_folder: dst.folder,
        source: "", destination: "", every_seconds: when.startsWith("e:") ? Number(when.slice(2)) : 0,
        cron: when.startsWith("c:") ? `CRON_TZ=${tz} ${when.slice(2)}` : undefined, enabled: true, max_delete: -1, delete_missing: false,
        mode: bisync ? "bisync" : "mirror",
      });
      onCreated();
    } catch (err) {
      onError(err);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="card" onSubmit={submit}>
      <h2>Yeni senkron</h2>
      <p className="muted">İki klasör seçin. Seçtiğiniz sıklıkta kaynaktaki yeni ve değişen dosyalar hedefe kopyalanır; hedefte hiçbir şey silinmez.</p>
      <div className="panes">
        <FolderPicker label="Kaynak" conns={conns} conn={src.conn} folder={src.folder} onChange={(c, f) => setSrc({ conn: c, folder: f })} onError={onError} />
        <FolderPicker label="Hedef" conns={conns} conn={dst.conn} folder={dst.folder} onChange={(c, f) => setDst({ conn: c, folder: f })} onError={onError} />
      </div>
      <div className="grid" style={{ marginTop: 12 }}>
        <label>Ne sıklıkla?
          <select value={when} onChange={(e) => setWhen(e.target.value)}>{every.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select>
        </label>
        <label>Yön
          <select value={bisync ? "bi" : "one"} onChange={(e) => setBisync(e.target.value === "bi")}>
            <option value="one">Tek yön: kaynaktan hedefe (yedek)</option>
            <option value="bi">Çift yön: iki taraf birbirine eşitlenir</option>
          </select>
        </label>
        <label>Ad (isteğe bağlı)<input value={name} maxLength={100} placeholder="ör. Faturalar yedeği" onChange={(e) => setName(e.target.value)} /></label>
      </div>
      {!dstWritable && <p className="warn">Hedef bulutta yalnızca görüntüleme yetkiniz var; başka bir hedef seçin.</p>}
      <div className="form-actions" style={{ marginTop: 12 }}>
        <button type="submit" disabled={busy || !dstWritable || (src.conn === dst.conn && src.folder === dst.folder)}>Senkronu oluştur</button>
      </div>
    </form>
  );
}

const status = (p: Pair) => p.active === "running" ? <span className="badge running">çalışıyor</span>
  : p.active === "queued" ? <span className="badge queued">sırada</span>
  : p.last_status === "ok" ? <span className="badge ok">tamam</span>
  : p.last_status === "error" ? <span className="badge error" title={p.last_error}>hata</span>
  : <span className="badge">henüz çalışmadı</span>;

export default function Syncs({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [pairs, setPairs] = useState<Pair[] | null>(null);
  const [conns, setConns] = useState<Connection[]>([]);
  const [adding, setAdding] = useState(false);
  const [notice, setNotice] = useState("");
  const load = useCallback(() => api.pairs().then(setPairs, onError), [onError]);
  useLive(["pairs"], load);
  useLive(["connections"], () => api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError));
  useEffect(() => {
    load();
    api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError);
    const id = setInterval(load, 15000);
    return () => clearInterval(id);
  }, [load, onError]);
  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try { await fn(); setNotice(msg); load(); } catch (e) { onError(e); }
  };
  const operate = can.operate(role);
  return (
    <>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <div className="row">
          <h2>Senkronlar</h2>
          {operate && conns.length > 0 && !adding && <button onClick={() => setAdding(true)}>+ Yeni senkron</button>}
        </div>
        {pairs === null ? <p className="muted">Yükleniyor…</p> : pairs.length === 0 ? (
          <p className="muted">{conns.length === 0 ? "Önce Bulutlarım ekranından en az bir bulut bağlayın." : "Henüz senkron yok. \"Yeni senkron\" ile iki klasörü eşleştirin."}</p>
        ) : (
          <ul className="sync-list">
            {pairs.map((p) => (
              <li key={p.name} className={p.enabled ? "" : "paused"}>
                <div>
                  <strong>{p.name}</strong> {status(p)}
                  <div className="muted small">{p.source_connection ?? p.source} → {p.destination_connection ?? p.destination} · {p.mode === "bisync" ? "çift yön" : "tek yön"} · {p.enabled ? everyLabel(p) : "duraklatıldı"}
                    {p.last_synced_at && ` · son: ${new Date(p.last_synced_at).toLocaleString("tr-TR")}`}</div>
                  {p.last_status === "error" && p.last_error && <div className="err-short" title={p.last_error}>{p.last_error}</div>}
                </div>
                {operate && (
                  <div className="form-actions">
                    <button className="secondary" onClick={() => act(() => api.run(p.name), "Senkron sıraya alındı")}>Şimdi çalıştır</button>
                    <button className="secondary" onClick={() => act(() => api.update({ ...p, enabled: !p.enabled }), p.enabled ? "Duraklatıldı" : "Sürdürülüyor")}>{p.enabled ? "Duraklat" : "Sürdür"}</button>
                    {can.manage(role) && <button className="danger" onClick={() => window.confirm(`"${p.name}" silinsin mi? Dosyalarınız silinmez.`) && act(() => api.remove(p.name), "Senkron silindi")}>Sil</button>}
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
      {adding && conns.length > 0 && <NewSync conns={conns} onError={onError} onCreated={() => { setAdding(false); setNotice("Senkron oluşturuldu"); load(); }} />}
    </>
  );
}
