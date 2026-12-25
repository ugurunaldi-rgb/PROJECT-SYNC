import { useState } from "react";
import { api, type Transfer } from "./api";
import { BrandLogo } from "./brands";
import PrivacyNote from "./PrivacyNote";
import { formatBytes } from "./Usage";
import { locale, t, tServer, type Key } from "./i18n";

export const stateLabel: Record<Transfer["state"], Key> = {
  listing: "preparing", copying: "copying", done: "done", partial: "partially done", failed: "failed", canceled: "stopped",
};
export const stateClass: Record<Transfer["state"], string> = {
  listing: "queued", copying: "running", done: "ok", partial: "reauth", failed: "error", canceled: "",
};
const namesOf = (x: Transfer) => x.request.items.map((i) => i.path.split("/").pop()).join(", ");

// arrived returns the line shown when a transfer ends and, if the person
// allowed it, tells them outside the page too.
export function arrived(x: Transfer): string {
  const names = namesOf(x), to = x.request.destination_connection;
  const text = x.state === "done" ? t("{files} arrived in {to}.", { files: names, to }) : x.state === "canceled" ? t("{files}: stopped. What was already copied stays.", { files: names }) : t("{files}: some files could not be copied.", { files: names });
  if (x.state !== "canceled" && "Notification" in window && Notification.permission === "granted" && document.hidden) {
    // Phones allow notifications only through the service worker.
    navigator.serviceWorker?.getRegistration().then((r) => { if (r) return r.showNotification("FlingSync", { body: text, icon: "/icon-192.png" }); new Notification("FlingSync", { body: text }); }).catch(() => undefined);
  }
  return text;
}

function percent(x: Transfer) {
  if (x.state === "done") return 100;
  if (x.bytes > 0) return Math.min(100, (x.bytes_done / x.bytes) * 100);
  return x.files > 0 ? ((x.files_done + x.skipped) / x.files) * 100 : 0;
}

// Source logo, a thin line that fills up, target logo.
function Line({ x, brandOf, size }: { x: Transfer; brandOf: (conn: string) => string; size: number }) {
  const pct = percent(x);
  const logo = (conn: string) => <span className="tile" role="img" aria-label={conn} title={conn} style={{ width: size, height: size }}><BrandLogo id={brandOf(conn)} size={size * 0.55} /></span>;
  return (
    <div className="run-line">
      {logo(x.request.source_connection)}
      <div className="line" role="progressbar" aria-label={namesOf(x)} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(pct)}><div className={x.state} style={{ width: `${pct}%` }} /></div>
      {logo(x.request.destination_connection)}
    </div>
  );
}

// Transfers shows the running ones (running) or the finished ones.
export function Transfers({ list, brandOf, operate, running, onAgain, onError }: {
  list: Transfer[]; brandOf: (conn: string) => string; operate: boolean; running?: boolean; onAgain: (x: Transfer) => void; onError: (e: unknown) => void;
}) {
  const [asked, setAsked] = useState(() => !("Notification" in window) || Notification.permission !== "default");
  const shown = list.filter((x) => !x.finished === !!running);
  if (shown.length === 0) return null;
  const files = (x: Transfer) => t("{done} of {n} files", { done: (x.files_done + x.skipped).toLocaleString(locale()), n: x.files.toLocaleString(locale()) });
  if (running) {
    // The same files going to two places stand under one heading.
    const groups = new Map<string, Transfer[]>();
    for (const x of shown) {
      const k = JSON.stringify([x.request.source_connection, x.request.items]);
      groups.set(k, [...(groups.get(k) ?? []), x]);
    }
    const place = (x: Transfer) => [x.request.destination_connection, ...x.request.destination_path.split("/")].filter(Boolean).join(" / ");
    return (
      <section className="runs" aria-label={t("Transfers")}>
        {[...groups].map(([k, group]) => (
          <div key={k} className="run">
            <h2>{group.every((x) => x.state === "listing") ? t("Preparing {files}", { files: namesOf(group[0]) }) : t("Moving {files}", { files: namesOf(group[0]) })}</h2>
            {group.map((x) => (
              <div key={x.id} className="run-one">
                <Line x={x} brandOf={brandOf} size={group.length > 1 ? 48 : 64} />
                <div className="run-foot">
                  <strong>{t("{n}%", { n: Math.floor(percent(x)) })}</strong>
                  {group.length > 1 && <span>{place(x)}</span>}
                  <span className="muted">{files(x)} · {formatBytes(x.bytes_done)}{x.bytes > 0 && ` / ${formatBytes(x.bytes)}`}</span>
                  {operate && <button type="button" className="secondary" onClick={() => api.cancelTransfer(x.id).catch(onError)}>{t("Stop")}</button>}
                </div>
              </div>
            ))}
          </div>
        ))}
        <p className="muted">{t("You can close this page, it goes on.")} {!asked && <button type="button" className="link" onClick={() => { Notification.requestPermission().then(() => setAsked(true), () => setAsked(true)); }}>{t("Tell me when it is done")}</button>}</p>
        <PrivacyNote />
      </section>
    );
  }
  return (
    <section className="card finished">
      <h2>{t("Finished")}</h2>
      <ul>
        {shown.map((x) => (
          <li key={x.id}>
            <span className="fin-name"><strong className="ellipsis" title={namesOf(x)}>{namesOf(x)}</strong><span className="muted small">{files(x)} · {formatBytes(x.bytes_done)}{x.skipped > 0 && " · " + t("{n} already existed", { n: x.skipped })}</span></span>
            <Line x={x} brandOf={brandOf} size={36} />
            {x.state !== "done" && <span className={"badge " + stateClass[x.state]}>{t(stateLabel[x.state])}</span>}
            {x.state !== "done" && operate && <button type="button" className="secondary" onClick={() => onAgain(x)}>{t("Go on from here")}</button>}
            {x.errors?.length ? <details className="error small"><summary>{x.errors.length} {x.errors.length === 1 ? t("error") : t("errors")}</summary><ul>{x.errors.map((e) => <li key={e}>{tServer(e)}</li>)}</ul></details> : null}
          </li>
        ))}
      </ul>
    </section>
  );
}
