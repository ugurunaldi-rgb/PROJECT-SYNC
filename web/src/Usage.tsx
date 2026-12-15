import { useEffect, useState } from "react";
import { api, type Usage } from "./api";

const thisMonth = () => new Date().toISOString().slice(0, 7);

// Decimal units: billing is per GB (10^9 bytes).
export function formatBytes(n: number): string {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  let v = n;
  while (v >= 1000 && i < units.length - 1) { v /= 1000; i++; }
  return `${v.toLocaleString("en-US", { maximumFractionDigits: i ? 2 : 0 })} ${units[i]}`;
}

// Usage rows of drag-and-drop transfers (pgstate.TransferUsageName).
export const transferRow = "Drag-and-drop transfers";

// Bars: each row's share of the largest, so the biggest consumer is obvious at a glance.
function Bars({ rows }: { rows: { label: string; value: number; transfer?: boolean }[] }) {
  const max = Math.max(1, ...rows.map((r) => r.value));
  return (
    <ul className="hbars" aria-label="Data transferred chart">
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

const gb = (n: number) => (n / 1e9).toLocaleString("en-US", { minimumFractionDigits: 3, maximumFractionDigits: 3 });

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
        <h2>Usage (data transferred)</h2>
        <label>Month <input type="month" value={month} max={thisMonth()} onChange={(e) => setMonth(e.target.value)} /></label>
      </div>
      <p className="muted">Billing is based on the volume of data transferred (GB). Months are calculated in UTC.</p>
      {!usage ? <p className="muted">Loading…</p> : (
        <>
          <div className="stats">
            <div><strong>{formatBytes(usage.total.bytes)}</strong><span>data transferred</span></div>
            <div><strong>{usage.total.objects_copied.toLocaleString("en-US")}</strong><span>objects copied</span></div>
            <div><strong>{usage.total.runs.toLocaleString("en-US")}</strong><span>runs</span></div>
          </div>
          {usage.pairs.length === 0 ? <p className="muted">No transfers this month.</p> : (
            <>
            <h3 className="small muted">Top data transfers</h3>
            <Bars rows={usage.pairs.slice(0, 10).map((u) => ({ label: u.pair_name ?? "—", value: u.bytes, transfer: u.pair_id == null && u.pair_name === transferRow }))} />
            <table>
              <thead><tr><th>Pair</th><th className="num">Runs</th><th className="num">Transferred</th><th className="num">GB</th><th className="num">Copied</th><th className="num">Deleted</th></tr></thead>
              <tbody>
                {usage.pairs.map((u) => (
                  <tr key={`${u.pair_id ?? "x"}-${u.pair_name}`}>
                    <td>{u.pair_name}{u.pair_id == null && u.pair_name !== transferRow && <span className="muted"> (deleted)</span>}</td>
                    <td className="num">{u.runs.toLocaleString("en-US")}</td>
                    <td className="num">{formatBytes(u.bytes)}</td>
                    <td className="num">{gb(u.bytes)}</td>
                    <td className="num">{u.objects_copied.toLocaleString("en-US")}</td>
                    <td className="num">{u.objects_deleted.toLocaleString("en-US")}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr><th>Total</th><th className="num">{usage.total.runs.toLocaleString("en-US")}</th><th className="num">{formatBytes(usage.total.bytes)}</th><th className="num">{gb(usage.total.bytes)}</th><th className="num">{usage.total.objects_copied.toLocaleString("en-US")}</th><th className="num">{usage.total.objects_deleted.toLocaleString("en-US")}</th></tr>
              </tfoot>
            </table>
            </>
          )}
        </>
      )}
    </section>
  );
}
