import { useCallback, useEffect, useState } from "react";
import { api, type Allowance } from "./api";
import { useLive } from "./live";
import { formatBytes } from "./Usage";
import { locale, t } from "./i18n";

// This month's free volume. "warn" shows it only once 80% is used.
export default function AllowanceBar({ warn, onError }: { warn?: boolean; onError: (e: unknown) => void }) {
  const [a, setA] = useState<Allowance | null>(null);
  const load = useCallback(() => { api.usage().then((u) => setA(u.allowance ?? null), onError); }, [onError]);
  useEffect(load, [load]);
  useLive(["transfers", "pairs"], load);
  if (!a || (warn && a.used_bytes < a.limit_bytes * 0.8)) return null;
  const full = a.used_bytes >= a.limit_bytes;
  const share = Math.min(100, (a.used_bytes / a.limit_bytes) * 100);
  const renews = new Date(a.renews_at).toLocaleDateString(locale(), { day: "numeric", month: "long", timeZone: "UTC" });
  return (
    <section className="card allowance">
      <div className="row">
        <h2>{t("Free transfers this month")}</h2>
        <span className="muted">{t("{used} of {total}", { used: formatBytes(a.used_bytes), total: formatBytes(a.limit_bytes) })}</span>
      </div>
      <div className="bar" role="progressbar" aria-label={t("Free transfers used this month")} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(share)}>
        <div className={full ? "failed" : share >= 80 ? "partial" : ""} style={{ width: `${share}%` }} />
      </div>
      <p className="muted">{full
        ? t("You have used this month's free volume. Transfers and syncs continue on {date}; your files and settings stay as they are.", { date: renews })
        : t("The service is free, with a limit per account so it stays fast for everyone. It renews on {date}.", { date: renews })}</p>
    </section>
  );
}
