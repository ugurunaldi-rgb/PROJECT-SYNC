import { useEffect, useState } from "react";
import { api, type Usage } from "./api";

const thisMonth = () => new Date().toISOString().slice(0, 7);

// Decimal units: billing is per GB (10^9 bytes).
export function formatBytes(n: number): string {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  let v = n;
  while (v >= 1000 && i < units.length - 1) { v /= 1000; i++; }
  return `${v.toLocaleString("tr-TR", { maximumFractionDigits: i ? 2 : 0 })} ${units[i]}`;
}

// Usage rows of drag-and-drop transfers (pgstate.TransferUsageName).
export const transferRow = "Sürükle-bırak aktarımları";

// Bars: each row's share of the largest, so the biggest consumer is obvious at a glance.
function Bars({ rows }: { rows: { label: string; value: number; transfer?: boolean }[] }) {
  const max = Math.max(1, ...rows.map((r) => r.value));
  return (
    <ul className="hbars" aria-label="Aktarılan veri grafiği">
      {rows.map((r) => (
        <li key={r.label} className={r.transfer ? "transfer" : ""}>
          <span className="ellipsis" title={r.label}>{r.label}</span>
          <span className="track"><span className="fill" style={{ display: "block", width: `${(r.value / max) * 100}%` }} /></span>
          <span className="val">{formatBytes(r.value)}</span>
        </li>
      ))}
    </ul>
  );
}

const gb = (n: number) => (n / 1e9).toLocaleString("tr-TR", { minimumFractionDigits: 3, maximumFractionDigits: 3 });

export default function UsageView({ onError }: { onError: (e: unknown) => void }) {
  const [month, setMonth] = useState(thisMonth);
  const [usage, setUsage] = useState<Usage | null>(null);
  useEffect(() => {
    if (!/^\d{4}-\d{2}$/.test(month)) return;
    setUsage(null);
    api.usage(month).then(setUsage, onError);
  }, [month, onError]);

  return (
    <section className="card">
      <div className="row">
        <h2>Kullanım (aktarılan veri)</h2>
        <label>Ay <input type="month" value={month} max={thisMonth()} onChange={(e) => setMonth(e.target.value)} /></label>
      </div>
      <p className="muted">Faturalama aktarılan veri hacmine (GB) göredir. Aylar UTC'ye göre hesaplanır.</p>
      {!usage ? <p className="muted">Yükleniyor…</p> : (
        <>
          <div className="stats">
            <div><strong>{formatBytes(usage.total.bytes)}</strong><span>aktarılan veri</span></div>
            <div><strong>{usage.total.objects_copied.toLocaleString("tr-TR")}</strong><span>kopyalanan nesne</span></div>
            <div><strong>{usage.total.runs.toLocaleString("tr-TR")}</strong><span>çalışma</span></div>
          </div>
          {usage.pairs.length === 0 ? <p className="muted">Bu ay aktarım yok.</p> : (
            <>
            <h3 className="small muted">En çok veri aktaranlar</h3>
            <Bars rows={usage.pairs.slice(0, 10).map((u) => ({ label: u.pair_name ?? "—", value: u.bytes, transfer: u.pair_id == null && u.pair_name === transferRow }))} />
            <table>
              <thead><tr><th>Çift</th><th className="num">Çalışma</th><th className="num">Aktarılan</th><th className="num">GB</th><th className="num">Kopyalanan</th><th className="num">Silinen</th></tr></thead>
              <tbody>
                {usage.pairs.map((u) => (
                  <tr key={`${u.pair_id ?? "x"}-${u.pair_name}`}>
                    <td>{u.pair_name}{u.pair_id == null && u.pair_name !== transferRow && <span className="muted"> (silinmiş)</span>}</td>
                    <td className="num">{u.runs.toLocaleString("tr-TR")}</td>
                    <td className="num">{formatBytes(u.bytes)}</td>
                    <td className="num">{gb(u.bytes)}</td>
                    <td className="num">{u.objects_copied.toLocaleString("tr-TR")}</td>
                    <td className="num">{u.objects_deleted.toLocaleString("tr-TR")}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr><th>Toplam</th><th className="num">{usage.total.runs.toLocaleString("tr-TR")}</th><th className="num">{formatBytes(usage.total.bytes)}</th><th className="num">{gb(usage.total.bytes)}</th><th className="num">{usage.total.objects_copied.toLocaleString("tr-TR")}</th><th className="num">{usage.total.objects_deleted.toLocaleString("tr-TR")}</th></tr>
              </tfoot>
            </table>
            </>
          )}
        </>
      )}
    </section>
  );
}
