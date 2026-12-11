import { Fragment, useCallback, useEffect, useState, type FormEvent } from "react";
import { api, getToken, setToken, Unauthorized, type Pair, type Run } from "./api";

const fmtTime = (s?: string) => (s ? new Date(s).toLocaleString("tr-TR") : "—");

function fmtEvery(sec: number) {
  if (!sec) return "Elle";
  if (sec % 3600 === 0) return `${sec / 3600} sa`;
  if (sec % 60 === 0) return `${sec / 60} dk`;
  return `${sec} sn`;
}

function Login({ onLogin }: { onLogin: () => void }) {
  const [value, setValue] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setToken(value.trim());
    onLogin();
  };
  return (
    <form className="card login" onSubmit={submit}>
      <h1>PROJECT SYNC</h1>
      <label>
        API anahtarı
        <input type="password" value={value} onChange={(e) => setValue(e.target.value)} autoFocus required />
      </label>
      <button type="submit">Giriş</button>
    </form>
  );
}

const EMPTY = { name: "", source: "", destination: "", every_minutes: 0, delete_missing: false, max_delete: -1 };

function AddPair({ onAdded }: { onAdded: () => void }) {
  const [form, setForm] = useState(EMPTY);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof typeof EMPTY>(k: K, v: (typeof EMPTY)[K]) => setForm({ ...form, [k]: v });
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.create({
        name: form.name.trim(),
        source: form.source.trim(),
        destination: form.destination.trim(),
        every_seconds: form.every_minutes * 60,
        delete_missing: form.delete_missing,
        max_delete: form.max_delete,
        enabled: true,
      });
      setForm(EMPTY);
      onAdded();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="card add" onSubmit={submit}>
      <h2>Yeni senkron çifti</h2>
      <div className="grid">
        <label>
          Ad
          <input value={form.name} onChange={(e) => set("name", e.target.value)} required placeholder="belgeler-yedek" />
        </label>
        <label>
          Kaynak
          <input value={form.source} onChange={(e) => set("source", e.target.value)} required placeholder="onedrive://me/Belgeler" />
        </label>
        <label>
          Hedef
          <input value={form.destination} onChange={(e) => set("destination", e.target.value)} required placeholder="s3://yedek/belgeler" />
        </label>
        <label>
          Sıklık (dk, 0 = elle)
          <input type="number" min={0} value={form.every_minutes} onChange={(e) => set("every_minutes", Number(e.target.value))} />
        </label>
        <label className="check">
          <input type="checkbox" checked={form.delete_missing} onChange={(e) => set("delete_missing", e.target.checked)} />
          Kaynakta silineni hedefte de sil
        </label>
        <label>
          Silme sınırı (-1 = yok)
          <input type="number" min={-1} value={form.max_delete} onChange={(e) => set("max_delete", Number(e.target.value))} />
        </label>
      </div>
      <p className="hint">Desteklenen adresler: s3://, gs://, az://, onedrive://, gdrive://, yerel yol. Kimlik bilgileri burada değil, worker ortamında tutulur.</p>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>Ekle</button>
    </form>
  );
}

function Runs({ name }: { name: string }) {
  const [runs, setRuns] = useState<Run[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api.runs(name).then(setRuns, (e: Error) => setError(e.message));
  }, [name]);
  if (error) return <p className="error">{error}</p>;
  if (!runs) return <p className="muted">Yükleniyor…</p>;
  if (!runs.length) return <p className="muted">Henüz çalıştırma yok.</p>;
  return (
    <table className="runs">
      <thead>
        <tr><th>#</th><th>Durum</th><th>Deneme</th><th>Tür</th><th>Başlangıç</th><th>Bitiş</th><th>Hata</th></tr>
      </thead>
      <tbody>
        {runs.map((r) => (
          <tr key={r.id}>
            <td>{r.id}</td>
            <td><span className={`badge ${r.state}`}>{r.state}</span></td>
            <td>{r.attempt}</td>
            <td>{r.full ? "Tam" : "Artımlı"}</td>
            <td>{fmtTime(r.created_at)}</td>
            <td>{fmtTime(r.finished_at)}</td>
            <td className="err">{r.error}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export default function App() {
  const [authed, setAuthed] = useState(!!getToken());
  const [pairs, setPairs] = useState<Pair[]>([]);
  const [open, setOpen] = useState<string | null>(null);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");

  const handle = useCallback((e: unknown) => {
    if (e instanceof Unauthorized) {
      setToken("");
      setAuthed(false);
    } else {
      setError((e as Error).message);
    }
  }, []);

  const load = useCallback(() => {
    api.pairs().then((p) => { setPairs(p); setError(""); }, handle);
  }, [handle]);

  useEffect(() => {
    if (!authed) return;
    load();
    const t = setInterval(load, 10_000);
    return () => clearInterval(t);
  }, [authed, load]);

  if (!authed) return <Login onLogin={() => setAuthed(true)} />;

  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try {
      await fn();
      setNotice(msg);
      load();
    } catch (e) {
      handle(e);
    }
  };

  return (
    <main>
      <header>
        <h1>PROJECT SYNC</h1>
        <button className="link" onClick={() => { setToken(""); setAuthed(false); }}>Çıkış</button>
      </header>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      {error && <p className="error">{error}</p>}
      <section className="card">
        <h2>Senkron çiftleri</h2>
        {pairs.length === 0 ? (
          <p className="muted">Henüz çift yok. Aşağıdan ekleyin.</p>
        ) : (
          <table>
            <thead>
              <tr><th>Ad</th><th>Kaynak → Hedef</th><th>Sıklık</th><th>Son senkron</th><th>Durum</th><th /></tr>
            </thead>
            <tbody>
              {pairs.map((p) => (
                <Fragment key={p.name}>
                  <tr className={p.enabled ? "" : "paused"}>
                    <td><button className="link" onClick={() => setOpen(open === p.name ? null : p.name)}>{p.name}</button></td>
                    <td className="uri">{p.source} → {p.destination}{p.delete_missing && <span className="tag">silme açık</span>}</td>
                    <td>{fmtEvery(p.every_seconds)}</td>
                    <td>{fmtTime(p.last_synced_at)}</td>
                    <td>
                      {!p.enabled ? <span className="badge paused">duraklatıldı</span>
                        : p.last_status ? <span className={`badge ${p.last_status}`} title={p.last_error}>{p.last_status === "ok" ? "başarılı" : "hata"}</span>
                        : <span className="muted">—</span>}
                    </td>
                    <td className="actions">
                      <button onClick={() => act(() => api.run(p.name), `"${p.name}" kuyruğa alındı`)} disabled={!p.enabled}>Çalıştır</button>
                      <button className="secondary" onClick={() => act(() => api.run(p.name, true), `"${p.name}" tam karşılaştırma için kuyruğa alındı`)} disabled={!p.enabled}>Tam</button>
                      <button className="secondary" onClick={() => act(() => api.update({ ...p, enabled: !p.enabled }), p.enabled ? "Duraklatıldı" : "Devam ediyor")}>
                        {p.enabled ? "Duraklat" : "Devam"}
                      </button>
                      <button className="danger" onClick={() => confirm(`"${p.name}" çifti ve senkron geçmişi silinsin mi? Bulutlardaki dosyalar silinmez.`) && act(() => api.remove(p.name), "Silindi")}>Sil</button>
                    </td>
                  </tr>
                  {open === p.name && (
                    <tr>
                      <td colSpan={6}>
                        {p.last_error && <p className="error">Son hata: {p.last_error}</p>}
                        <Runs name={p.name} />
                      </td>
                    </tr>
                  )}
                </Fragment>
              ))}
            </tbody>
          </table>
        )}
      </section>
      <AddPair onAdded={() => { setNotice("Çift eklendi"); load(); }} />
    </main>
  );
}
