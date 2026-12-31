import { useState } from "react";
import { api, type Problem, type Transfer } from "./api";
import { BrandLogo } from "./brands";
import PrivacyNote from "./PrivacyNote";
import { formatBytes } from "./Usage";
import { locale, t, tServer, type Key } from "./i18n";

export const stateLabel: Record<Transfer["state"], Key> = {
  listing: "preparing", copying: "copying", done: "done", partial: "partially done", failed: "failed", canceled: "stopped", held: "not sent",
};
export const stateClass: Record<Transfer["state"], string> = {
  listing: "queued", copying: "running", done: "ok", partial: "reauth", failed: "error", canceled: "", held: "reauth",
};

export function say(p: Problem) {
  const name = p.path?.split("/").pop() ?? "", size = formatBytes(p.size ?? 0);
  switch (p.kind) {
    case "file_too_big": return t("{name} is {size}; this cloud takes files up to {limit}.", { name, size, limit: formatBytes(p.limit) });
    case "needs_plan": return t("{name} is {size}; over {limit} this cloud needs a paid plan.", { name, size, limit: formatBytes(p.limit) });
    case "name_too_long": return t("The name of {name} is longer than {limit} characters.", { name, limit: p.limit });
    case "path_too_long": return t("The folder path of {name} is longer than {limit} characters.", { name, limit: p.limit });
    case "too_deep": return t("{name} is more than {limit} folders deep.", { name, limit: p.limit });
    case "folder_full": return t("One folder would get more than {limit} items.", { limit: p.limit });
    case "no_space": return t("Not enough room: {size} to send, {limit} free.", { size, limit: formatBytes(p.limit) });
    case "daily_limit": return t("This is {size}; this cloud takes {limit} a day.", { size, limit: formatBytes(p.limit) });
  }
}

// A held transfer: why nothing was copied, and the ways to go on.
function Held({ x, operate, onError }: { x: Transfer; operate: boolean; onError: (e: unknown) => void }) {
  const [busy, setBusy] = useState(false);
  const list = x.problems ?? [], r = x.request, big = list.some((p) => p.kind === "file_too_big");
  const cuttable = !r.move && (big || list.some((p) => p.kind === "needs_plan"));
  const more = (x.problem_count ?? list.length) - Math.min(list.length, 5);
  const again = (split: boolean) => {
    setBusy(true);
    api.startTransfer(r.source_connection, r.items, r.destination_connection, r.destination_path, { move: r.move, conflict: r.conflict, each: r.each, mail: r.mail, split })
      .catch((e) => { setBusy(false); onError(e); });
  };
  return (
    <div className="small">
      <ul>{list.slice(0, 5).map((p, i) => <li key={i}>{say(p)}</li>)}</ul>
      {more > 0 && <p>{t("…and {n} more.", { n: more })}</p>}
      <p className="muted">{t("Nothing has been copied yet.")}</p>
      {cuttable && <p className="muted">{t("Split: a large file arrives as pieces ending in .001, .002… You have to join them yourself: open the .001 file with 7-Zip, or on Windows use copy /b name.001+name.002 name, on Mac or Linux cat name.0* > name.")}</p>}
      {operate && <button type="button" className="secondary" disabled={busy} onClick={() => again(false)}>{big ? t("Send the rest") : t("Send anyway")}</button>}
      {operate && cuttable && <button type="button" disabled={busy} onClick={() => again(true)}>{t("Split and send")}</button>}
    </div>
  );
}
const namesOf = (x: Transfer) => x.request.items.map((i) => i.path.split("/").pop()).join(", ");

// arrived returns the line shown when a transfer ends and, if the person
// allowed it, tells them outside the page too.
export function arrived(x: Transfer): string {
  const names = namesOf(x), to = x.request.destination_connection;
  const text = x.state === "done" ? t("{files} arrived in {to}.", { files: names, to }) : x.state === "canceled" ? t("{files}: stopped. What was already copied stays.", { files: names }) : x.state === "held" ? t("{files}: this does not fit. See Finished below.", { files: names }) : t("{files}: some files could not be copied.", { files: names });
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

// How long a finished transfer took and how fast it went on average; nothing
// when no file moved.
function speed(x: Transfer) {
  if (!x.finished || x.files_done === 0) return "";
  const sec = Math.max(1, Math.round((Date.parse(x.finished) - Date.parse(x.started)) / 1000));
  const time = sec < 60 ? t("{n} s", { n: sec })
    : sec < 3600 ? t("{n} min {m} s", { n: Math.floor(sec / 60), m: sec % 60 })
    : t("{n} h {m} min", { n: Math.floor(sec / 3600), m: Math.floor((sec % 3600) / 60) });
  return " · " + t("in {time} · average {speed}/s", { time, speed: formatBytes(Math.round(x.bytes_done / sec)) });
}

// Transfers shows the running ones (running) or the finished ones.
export function Transfers({ list, brandOf, operate, running, onAgain, onError }: {
  list: Transfer[]; brandOf: (conn: string) => string; operate: boolean; running?: boolean; onAgain: (x: Transfer) => void; onError: (e: unknown) => void;
}) {
  const [asked, setAsked] = useState(() => !("Notification" in window) || Notification.permission !== "default");
  const [all, setAll] = useState(false);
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
        {[...shown].sort((a, b) => b.started.localeCompare(a.started)).slice(0, all ? undefined : 3).map((x) => (
          <li key={x.id}>
            <details className="fin">
            <summary><strong className="ellipsis" title={namesOf(x)}>{namesOf(x)}</strong>{x.state !== "done" ? <span className={"badge " + stateClass[x.state]}>{t(stateLabel[x.state])}</span> : <span className="muted small">{x.files_done === 0 && x.skipped > 0 ? t("Already there") : formatBytes(x.bytes_done)}</span>}</summary>
            <span className="fin-name"><span className="muted small">{files(x)} · {formatBytes(x.bytes_done)}{speed(x)}{x.skipped > 0 && " · " + t("{n} already existed", { n: x.skipped })}</span></span>
            <Line x={x} brandOf={brandOf} size={36} />
            {x.state !== "done" && x.state !== "held" && operate && <button type="button" className="secondary" onClick={() => onAgain(x)}>{t("Go on from here")}</button>}
            {x.state === "held" && <Held x={x} operate={operate} onError={onError} />}
            {x.errors?.length ? <details className="error small"><summary>{x.errors.length} {x.errors.length === 1 ? t("error") : t("errors")}</summary><ul>{x.errors.map((e) => <li key={e}>{tServer(e)}</li>)}</ul></details> : null}
            </details>
          </li>
        ))}
      </ul>
      {!all && shown.length > 3 && <button type="button" className="secondary" onClick={() => setAll(true)}>{t("Show all")}</button>}
    </section>
  );
}
