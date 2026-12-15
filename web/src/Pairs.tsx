import { Fragment, useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import { api, can, connScheme, fmtBytes, type Connection, type Pair, type Preview, type Role, type RunRecord } from "./api";

const fmtTime = (s?: string) => (s ? new Date(s).toLocaleString("tr-TR") : "—");

function fmtEvery(sec: number) {
  if (!sec) return "Elle";
  if (sec % 3600 === 0) return `${sec / 3600} sa`;
  if (sec % 60 === 0) return `${sec / 60} dk`;
  return `${sec} sn`;
}

type Form = { name: string; source: string; destination: string; every_minutes: number; cron: string; delete_missing: boolean; max_delete: number;
  source_connection: string; destination_connection: string; mode: "mirror" | "bisync"; conflict_policy: string;
  encryption_key: string; encrypted_side: "" | "destination" | "source" };
const EMPTY: Form = { name: "", source: "", destination: "", every_minutes: 0, cron: "", delete_missing: false, max_delete: -1,
  source_connection: "", destination_connection: "", mode: "mirror", conflict_policy: "", encryption_key: "", encrypted_side: "" };
const policies: Record<string, string> = { "": "Son yazan kazanır", source_wins: "Kaynak kazanır", target_wins: "Hedef kazanır",
  keep_both: "İkisini de sakla" };
const toForm = (p: Pair): Form => ({ name: p.name, source: p.source, destination: p.destination,
  every_minutes: Math.round(p.every_seconds / 60), cron: p.cron ?? "", delete_missing: p.delete_missing, max_delete: p.max_delete,
  source_connection: p.source_connection ?? "", destination_connection: p.destination_connection ?? "",
  mode: p.mode ?? "mirror", conflict_policy: p.conflict_policy === "last_writer_wins" ? "" : p.conflict_policy ?? "",
  encryption_key: p.encryption_key ?? "", encrypted_side: p.encrypted_side ?? "" });

// ConnSelect offers the stored connections that can serve uri.
function ConnSelect({ label, uri, conns, value, onChange }: {
  label: string; uri: string; conns: Connection[]; value: string; onChange: (v: string) => void;
}) {
  const fit = conns.filter((c) => uri.startsWith(connScheme[c.kind]));
  useEffect(() => { if (value && conns.length && !fit.some((c) => c.name === value)) onChange(""); }, [value, fit, conns.length, onChange]);
  return (
    <label>
      {label}
      <select value={value} onChange={(e) => onChange(e.target.value)} disabled={fit.length === 0}>
        <option value="">Worker ortamı</option>
        {fit.map((c) => <option key={c.name} value={c.name}>{c.name}{c.health === "reauth" ? " (yeniden bağlanmalı)" : ""}</option>)}
      </select>
    </label>
  );
}

// PairForm adds a pair, or edits one when `editing` is given (the name stays).
function PairForm({ editing, conns, onDone, onCancel }: {
  editing?: Pair; conns: Connection[]; onDone: (name: string) => void; onCancel?: () => void;
}) {
  const [form, setForm] = useState<Form>(editing ? toForm(editing) : EMPTY);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setForm((f) => ({ ...f, [k]: v }));
  const setSrcConn = useCallback((v: string) => set("source_connection", v), []);
  const setDstConn = useCallback((v: string) => set("destination_connection", v), []);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    const body = {
      name: form.name.trim(),
      source: form.source.trim(),
      destination: form.destination.trim(),
      every_seconds: form.cron.trim() ? 0 : form.every_minutes * 60,
      cron: form.cron.trim() || undefined,
      delete_missing: form.delete_missing,
      max_delete: form.max_delete,
      source_connection: form.source_connection || undefined,
      destination_connection: form.destination_connection || undefined,
      mode: form.mode,
      conflict_policy: form.mode === "bisync" ? form.conflict_policy || undefined : undefined,
      encryption_key: form.mode === "mirror" && form.encrypted_side ? form.encryption_key || undefined : undefined,
      encrypted_side: form.mode === "mirror" && form.encrypted_side ? form.encrypted_side : undefined,
    };
    try {
      if (editing) {
        await api.update({ ...editing, ...body });
      } else {
        await api.create({ ...body, enabled: true });
        setForm(EMPTY);
      }
      onDone(body.name);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className={editing ? "" : "card add"} onSubmit={submit}>
      <h2>{editing ? `"${editing.name}" çiftini düzenle` : "Yeni senkron çifti"}</h2>
      <div className="grid">
        <label>
          Ad
          <input value={form.name} onChange={(e) => set("name", e.target.value)} required placeholder="belgeler-yedek" disabled={!!editing} />
        </label>
        <label>
          Kaynak
          <input value={form.source} onChange={(e) => set("source", e.target.value)} required placeholder="onedrive://me/Belgeler" />
        </label>
        <label>
          Hedef
          <input value={form.destination} onChange={(e) => set("destination", e.target.value)} required placeholder="gdrive://root/Yedek" />
        </label>
        <ConnSelect label="Kaynak bağlantısı" uri={form.source.trim()} conns={conns} value={form.source_connection} onChange={setSrcConn} />
        <ConnSelect label="Hedef bağlantısı" uri={form.destination.trim()} conns={conns} value={form.destination_connection} onChange={setDstConn} />
        <label>
          Sıklık (dk, 0 = elle, en az 5)
          <input type="number" min={0} value={form.every_minutes} disabled={!!form.cron.trim()} onChange={(e) => set("every_minutes", Number(e.target.value))} />
        </label>
        <label>
          veya zamanlama (cron)
          <input value={form.cron} className="mono" placeholder={`CRON_TZ=${Intl.DateTimeFormat().resolvedOptions().timeZone} 0 2 * * *`}
            onChange={(e) => set("cron", e.target.value)} />
        </label>
        <label>
          Yön
          <select value={form.mode} onChange={(e) => set("mode", e.target.value as Form["mode"])}>
            <option value="mirror">Tek yönlü (kaynak → hedef)</option>
            <option value="bisync">Çift yönlü (kaynak ↔ hedef)</option>
          </select>
        </label>
        {form.mode === "bisync" && (
          <label>
            Çakışmada
            <select value={form.conflict_policy} onChange={(e) => set("conflict_policy", e.target.value)}>
              {Object.entries(policies).map(([v, l]) => <option key={v} value={v}>{l}</option>)}
            </select>
          </label>
        )}
        {form.mode === "mirror" && (
          <label>
            Uçtan uca şifreleme
            <select value={form.encrypted_side} onChange={(e) => set("encrypted_side", e.target.value as Form["encrypted_side"])}>
              <option value="">Yok</option>
              <option value="destination">Hedefe şifreli yaz (yedek)</option>
              <option value="source">Kaynak şifreli: çözerek aktar (geri yükleme)</option>
            </select>
          </label>
        )}
        {form.mode === "mirror" && form.encrypted_side && (
          <label>
            Şifreleme anahtarı
            <select value={form.encryption_key} onChange={(e) => set("encryption_key", e.target.value)} required>
              <option value="">Seçin…</option>
              {conns.filter((c) => c.kind === "encryption_key").map((c) => <option key={c.name} value={c.name}>{c.name}</option>)}
            </select>
          </label>
        )}
        {form.mode === "mirror" && <label className="check">
          <input type="checkbox" checked={form.delete_missing} onChange={(e) => set("delete_missing", e.target.checked)} />
          Kaynakta silineni hedefte de sil
        </label>}
        <label>
          Silme sınırı (-1 = yok)
          <input type="number" min={-1} value={form.max_delete} onChange={(e) => set("max_delete", Number(e.target.value))} />
        </label>
      </div>
      {form.mode === "bisync" && <p className="hint">Çift yönlü: iki taraftaki yeni, değişen ve silinen dosyalar karşıya aktarılır. Aynı dosya iki tarafta da değiştiyse seçilen kural uygulanır; kaybeden sürüm silinmez, .conflict/ klasörüne kopyalanır.</p>}
      <p className="hint">
        {editing
          ? "Kaynak veya hedef değişirse bir sonraki çalıştırma klasörleri baştan karşılaştırır; bulutlardaki dosyalar silinmez (silme açık değilse)."
          : "Desteklenen adresler: s3://, gs://, az://, onedrive://, gdrive://, yerel yol. Bağlantı seçilmezse worker ortamındaki kimlik bilgileri kullanılır; bağlantılar \"Bağlantılar\" sekmesinden eklenir."}
      </p>
      {error && <p className="error">{error}</p>}
      <div className="form-actions">
        <button type="submit" disabled={busy}>{editing ? "Kaydet" : "Ekle"}</button>
        {onCancel && <button type="button" className="secondary" onClick={onCancel}>Vazgeç</button>}
      </div>
    </form>
  );
}

const fmtDur = (a: string, b: string) => {
  const s = Math.max(0, Math.round((new Date(b).getTime() - new Date(a).getTime()) / 1000));
  return s < 60 ? `${s} sn` : s < 3600 ? `${Math.floor(s / 60)} dk ${s % 60} sn` : `${Math.floor(s / 3600)} sa ${Math.floor((s % 3600) / 60)} dk`;
};
const trigger: Record<string, string> = { full: "tam", approved: "silme onaylı" };

// Runs is the pair's run history: duration, what moved, and per-file errors.
function Runs({ name }: { name: string }) {
  const [runs, setRuns] = useState<RunRecord[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api.history(name).then(setRuns, (e: Error) => setError(e.message));
  }, [name]);
  if (error) return <p className="error">{error}</p>;
  if (!runs) return <p className="muted">Yükleniyor…</p>;
  if (!runs.length) return <p className="muted">Henüz tamamlanmış çalıştırma yok.</p>;
  return (
    <table className="runs">
      <thead>
        <tr><th>Başlangıç</th><th>Süre</th><th>Durum</th><th>Tür</th><th>Kopyalanan</th><th>Silinen</th><th>Güncel</th><th>Hata</th></tr>
      </thead>
      <tbody>
        {runs.map((r) => (
          <tr key={r.id}>
            <td>{fmtTime(r.started_at)}</td>
            <td>{fmtDur(r.started_at, r.finished_at)}</td>
            <td><span className={`badge ${r.status}`}>{r.status === "ok" ? "başarılı" : "hata"}</span></td>
            <td>{r.mode === "delta" ? "artımlı" : r.mode === "full" ? "tam tarama" : "—"}{r.trigger && <span className="tag">{trigger[r.trigger] ?? r.trigger}</span>}</td>
            <td>{r.objects_copied} ({fmtBytes(r.bytes_copied)})</td>
            <td>{r.objects_deleted}</td>
            <td>{r.objects_skipped}</td>
            <td className="err">
              {r.error}
              {!!r.conflicts?.length && (
                <details><summary>{r.conflicts.length} çakışma</summary>
                  <ul className="keys">{r.conflicts.map((c) => <li key={c.key}><b>{c.key}</b>: {c.winner === "source" ? "kaynak" : "hedef"} kazandı{c.saved && `, kaybeden: ${c.saved}`}</li>)}</ul>
                </details>
              )}
              {r.failed_objects && Object.keys(r.failed_objects).length > 0 && (
                <details><summary>{r.objects_failed} dosya başarısız</summary>
                  <ul className="keys">{Object.entries(r.failed_objects).map(([k, v]) => <li key={k}><b>{k}</b>: {v}</li>)}</ul>
                </details>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

// PreviewView shows what the next run would do (dry run), with the estimated egress cost.
function PreviewView({ name, canApprove, onApprove, onClose }: {
  name: string; canApprove: boolean; onApprove: () => void; onClose: () => void;
}) {
  const [pv, setPv] = useState<Preview | null>(null);
  const [error, setError] = useState("");
  useEffect(() => { api.preview(name).then(setPv, (e: Error) => setError(e.message)); }, [name]);
  if (error) return <p className="error">Önizleme yapılamadı: {error}</p>;
  if (!pv) return <p className="muted">Önizleme hazırlanıyor (dosyalar listeleniyor, hiçbir şey değiştirilmiyor)…</p>;
  const cost = pv.egress_usd_per_gb ? `≈ $${pv.estimated_cost_usd.toFixed(2)} (kaynak çıkış ücreti $${pv.egress_usd_per_gb}/GB)` : "Kaynak için çıkış ücreti yok";
  return (
    <div className="preview">
      <h3>Önizleme: bir sonraki çalıştırma</h3>
      <p>
        <b>{pv.copy_count}</b> dosya kopyalanacak ({fmtBytes(pv.copy_bytes)}{pv.unknown_sizes ? `, ${pv.unknown_sizes} dosyanın boyutu dışa aktarımda belli olur` : ""}),{" "}
        <b>{pv.delete_count}</b> dosya silinecek, {pv.skip_count} dosya zaten güncel. {cost}.
      </p>
      {pv.delete_blocked && (
        <p className="warn">
          Silme sayısı sınırı aşıyor ({pv.synced_objects} senkron dosyanın %10'undan fazlası veya çift için belirlenen sınır): zamanlanmış çalıştırma durup onay bekler.
          {canApprove && <> <button className="danger" onClick={onApprove}>Silmeleri onayla ve çalıştır</button></>}
        </p>
      )}
      {pv.copy.length > 0 && <details><summary>Kopyalanacaklar</summary><ul className="keys">{pv.copy.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {!!pv.copy_back?.length && <details><summary>Hedeften kaynağa kopyalanacaklar</summary><ul className="keys">{pv.copy_back.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {!!pv.delete_src?.length && <details open><summary>Kaynakta silinecekler</summary><ul className="keys">{pv.delete_src.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {!!pv.conflicts?.length && <details open><summary>Çakışmalar (iki tarafta da değişmiş)</summary><ul className="keys">{pv.conflicts.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      {pv.delete.length > 0 && <details open><summary>Silinecekler</summary><ul className="keys">{pv.delete.map((k) => <li key={k}>{k}</li>)}</ul></details>}
      <button className="secondary" onClick={onClose}>Kapat</button>
    </div>
  );
}

function Status({ p, conns }: { p: Pair; conns: Map<string, Connection> }) {
  const bad = [p.source_connection, p.destination_connection]
    .map((n) => (n ? conns.get(n) : undefined))
    .filter((c): c is Connection => !!c && c.health === "reauth");
  return (
    <>
      {!p.enabled ? <span className="badge paused">duraklatıldı</span>
        : p.active === "running" ? <span className="badge running">çalışıyor…</span>
        : p.active === "queued" ? <span className="badge queued">sırada</span>
        : p.last_status ? <span className={`badge ${p.last_status}`}>{p.last_status === "ok" ? "başarılı" : "hata"}</span>
        : <span className="muted">henüz çalışmadı</span>}
      {p.last_status === "error" && p.last_error && <div className="err-short" title={p.last_error}>
        {p.last_error.includes("too many deletes") ? "Çok fazla silme planlandı: onay bekliyor (Önizle)" : p.last_error}</div>}
      {bad.map((c) => <div key={c.name} className="warn">"{c.name}" bağlantısının oturumu sona ermiş: Bağlantılar sekmesinden yeniden bağlanın.</div>)}
    </>
  );
}

function Transfer({ p }: { p: Pair }) {
  const t = p.last_transfer;
  if (!t) return <span className="muted">—</span>;
  const parts = [`${t.objects_copied} dosya`, t.objects_deleted ? `${t.objects_deleted} silme` : ""].filter(Boolean).join(", ");
  return <>{fmtBytes(t.bytes)}<div className="muted small">{parts} · {fmtTime(t.at)}</div></>;
}

export default function Pairs({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [pairs, setPairs] = useState<Pair[]>([]);
  const [conns, setConns] = useState<Connection[]>([]);
  const [open, setOpen] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const [previewing, setPreviewing] = useState<string | null>(null);
  const [notice, setNotice] = useState("");
  const handle = onError;

  const load = useCallback(() => {
    api.pairs().then(setPairs, handle);
    api.connections().then((r) => setConns(r.connections), () => setConns([]));
  }, [handle]);
  useLive(["pairs", "connections"], load);

  useEffect(() => {
    load();
    const t = setInterval(load, 5_000);
    return () => clearInterval(t);
  }, [load]);

  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try {
      await fn();
      setNotice(msg);
      load();
    } catch (e) {
      handle(e);
    }
  };
  const runNow = (p: Pair, full = false) => act(async () => {
    const r = await api.run(p.name, full);
    if (r.already_queued) throw new Error(`"${p.name}" zaten sırada veya çalışıyor`);
  }, full ? `"${p.name}" tam karşılaştırma ile başlatıldı` : `"${p.name}" başlatıldı`);
  const approve = (p: Pair) => confirm(`"${p.name}" için planlanan silmeler onaylansın mı? Hedefteki dosyalar silinecek.`) &&
    act(async () => { await api.run(p.name, false, true); setPreviewing(null); }, `"${p.name}" silme onayıyla başlatıldı`);
  const operate = can.operate(role);
  const byName = new Map(conns.map((c) => [c.name, c]));

  return (
    <>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <h2>Senkron çiftleri</h2>
        {pairs.length === 0 ? (
          <p className="muted">Henüz çift yok.{operate && " Aşağıdan ekleyin."}</p>
        ) : (
          <table>
            <thead>
              <tr><th>Ad</th><th>Kaynak → Hedef</th><th>Sıklık</th><th>Son senkron</th><th>Son aktarım</th><th>Durum</th><th /></tr>
            </thead>
            <tbody>
              {pairs.map((p) => (
                <Fragment key={p.name}>
                  <tr className={p.enabled ? "" : "paused"}>
                    <td><button className="link" onClick={() => setOpen(open === p.name ? null : p.name)} title="Çalıştırma geçmişi">{p.name}</button></td>
                    <td className="uri">{p.source}{p.source_connection && <span className="tag">{p.source_connection}</span>} {p.mode === "bisync" ? "↔" : "→"} {p.destination}{p.destination_connection && <span className="tag">{p.destination_connection}</span>}{p.delete_missing && <span className="tag">silme açık</span>}{p.encrypted_side && <span className="tag">🔒 {p.encryption_key}</span>}</td>
                    <td title={p.next_run_at ? "Sonraki: " + new Date(p.next_run_at).toLocaleString("tr-TR") : undefined}>{p.cron ? p.cron.replace(/^CRON_TZ=\S+\s+/, "cron ") : fmtEvery(p.every_seconds)}</td>
                    <td>{fmtTime(p.last_synced_at)}</td>
                    <td><Transfer p={p} /></td>
                    <td><Status p={p} conns={byName} /></td>
                    <td className="actions">
                      {operate && <>
                      <button onClick={() => runNow(p)} disabled={!p.enabled || p.active === "running"}>Şimdi çalıştır</button>
                      <button className="secondary" onClick={() => runNow(p, true)} disabled={!p.enabled || p.active === "running"} title="Tüm dosyaları baştan karşılaştırır">Tam</button>
                      <button className="secondary" onClick={() => setPreviewing(previewing === p.name ? null : p.name)} title="Hiçbir şeyi değiştirmeden ne yapılacağını gösterir">Önizle</button>
                      <button className="secondary" onClick={() => setEditing(editing === p.name ? null : p.name)}>Düzenle</button>
                      <button className="secondary" onClick={() => act(() => api.update({ ...p, enabled: !p.enabled }), p.enabled ? "Duraklatıldı" : "Devam ediyor")}>
                        {p.enabled ? "Duraklat" : "Devam"}
                      </button>
                      </>}
                      {can.manage(role) && <button className="danger" onClick={() => confirm(`"${p.name}" çifti ve senkron geçmişi silinsin mi? Bulutlardaki dosyalar silinmez.`) && act(() => api.remove(p.name), "Silindi")}>Sil</button>}
                    </td>
                  </tr>
                  {previewing === p.name && (
                    <tr>
                      <td colSpan={7}>
                        <PreviewView name={p.name} canApprove={can.manage(role)} onApprove={() => approve(p)} onClose={() => setPreviewing(null)} />
                      </td>
                    </tr>
                  )}
                  {editing === p.name && (
                    <tr className="editing">
                      <td colSpan={7}>
                        <PairForm editing={p} conns={conns} onCancel={() => setEditing(null)}
                          onDone={(n) => { setEditing(null); setNotice(`"${n}" güncellendi`); load(); }} />
                      </td>
                    </tr>
                  )}
                  {open === p.name && (
                    <tr>
                      <td colSpan={7}>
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
      {operate && <PairForm conns={conns} onDone={() => { setNotice("Çift eklendi"); load(); }} />}
    </>
  );
}
