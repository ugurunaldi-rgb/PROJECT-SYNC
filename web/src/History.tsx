import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { api, Unauthorized, type LogEntry, type LogPage } from "./api";
import { useLive } from "./live";
import { bounds, Calendar, type Days } from "./Calendar";
import { stateClass, stateLabel } from "./Transfers";
import { formatBytes } from "./Usage";
import { locale, t, tServer, type Key } from "./i18n";

// The record of what was moved: which files, from where to where, when. A
// signed-in person sees their own. With "site" it is everybody's, for the
// site's own team (Site.tsx), which gets no names unless the owner shared them.

export const ref = (x: LogEntry) => x.id.slice(0, 8);

const kindLabel: Record<LogEntry["kind"], Key> = { copy: "Transfer", upload: "Uploaded", download: "Downloaded", sync: "Sync" };
const place = (conn: string, path = "") => [conn, ...path.split("/")].filter(Boolean).join(" / ");
const fromOf = (x: LogEntry) => (x.kind === "upload" ? t("your computer") : x.request.source_connection || t("server folder"));
const toOf = (x: LogEntry) => (x.kind === "download" ? t("your computer") : place(x.request.destination_connection, x.request.destination_path));
const names = (x: LogEntry) => x.request.items.map((i) => i.path.split("/").pop() || i.path);

// Names shows the first files; the rest unfolds.
function Names({ x }: { x: LogEntry }) {
  const all = names(x), few = 3;
  if (all.length === 0) return <strong>{t("{n} files", { n: x.files.toLocaleString(locale()) })}</strong>;
  const total = Math.max(x.kind === "sync" ? x.files_done : 0, all.length);
  if (total <= few) return <strong title={x.request.items.map((i) => i.path).join("\n")}>{all.join(", ")}</strong>;
  return (
    <details>
      <summary><strong>{all.slice(0, few).join(", ")}</strong> {t("and {n} more", { n: (total - few).toLocaleString(locale()) })}</summary>
      <ul>{x.request.items.map((i) => <li key={i.path}>{i.path}</li>)}{total > all.length && <li>…</li>}</ul>
    </details>
  );
}

export default function History({ site, onError }: { site?: { user: string; onUser: (email: string) => void }; onError: (e: unknown) => void }) {
  const [page, setPage] = useState<LogPage | null>(null);
  const [typed, setTyped] = useState("");
  const [q, setQ] = useState("");
  const [busy, setBusy] = useState(false);
  const user = site?.user;
  const latest = useRef(0); // answers to older questions are dropped
  const [days, setDays] = useState<Days>(null);
  const fetch = useCallback((before?: string) => {
    if (user !== undefined) return api.siteTransfers(q, user, before);
    const [from, end] = bounds(days);
    return api.record(q, before ?? end, from);
  }, [q, user, days]);
  const first = useCallback(() => {
    const n = ++latest.current;
    fetch().then((r) => { if (n === latest.current) setPage(r); }, onError);
  }, [fetch, onError]);
  useEffect(() => { setPage(null); first(); }, [first]);
  // Everybody's record does not follow along: each look at it is logged.
  useLive(["transfers", "pairs"], () => { if (!site && page && page.transfers.length <= 50) first(); });

  const more = async () => {
    const n = latest.current;
    setBusy(true);
    try {
      const r = await fetch(page!.transfers[page!.transfers.length - 1].started);
      if (n === latest.current) setPage((p) => ({ transfers: [...p!.transfers, ...r.transfers], more: r.more }));
    } catch (e) {
      if (e instanceof Unauthorized || n === latest.current) onError(e);
    } finally {
      setBusy(false);
    }
  };
  const share = (x: LogEntry) => {
    const on = !x.shared_until;
    if (on && !window.confirm(t("Share operation {ref} with support? For 3 days our team can see the file and folder names in it. It never sees what is in the files.", { ref: ref(x) }))) return;
    api.shareSupport(x.id, on).then(first, onError);
  };
  const search = (e: FormEvent) => { e.preventDefault(); setQ(typed.trim()); };

  let day = "";
  const list = page?.transfers ?? [];
  return (
    <section className="card">
      <h2>{site ? t("Everyone's transfers") : t("My transfers")}</h2>
      <p className="muted">{site ? t("Who moved how much, from where to where, and when. File names are not shown here unless their owner shares an operation with support.") : t("What you moved in the last 90 days. Only you see this list here; the files themselves are not kept.")}</p>
      <form className="log-search" role="search" onSubmit={search}>
        <input type="search" value={typed} onChange={(e) => { setTyped(e.target.value); if (!e.target.value) setQ(""); }} placeholder={site ? t("Operation number or cloud") : t("File or folder name")} aria-label={site ? t("Operation number or cloud") : t("File or folder name")} />
        <button type="submit">{t("Search")}</button>
        {user && <button type="button" className="chip" onClick={() => site!.onUser("")} aria-label={t("Show everyone again")}>{user}<span aria-hidden>✕</span></button>}
      </form>
      {!site && <Calendar days={days} onChange={setDays} />}
      {!page ? <p className="muted">{t("Loading…")}</p> : list.length === 0 ? (
        <p className="muted">{q ? t("Nothing found for {q}.", { q }) : days ? t("Nothing on these days.") : t("Nothing has been moved yet.")}</p>
      ) : (
        <ol className="log">
          {list.map((x) => {
            const at = new Date(x.started);
            const d = at.toLocaleDateString(locale(), { weekday: "long", day: "numeric", month: "long", year: "numeric" });
            const head = d !== day && (day = d);
            return (
              <li key={x.id}>
                {head && <h3>{head}</h3>}
                <time dateTime={x.started}>{at.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit" })}</time>
                <div className="log-main">
                  <Names x={x} />
                  <span className="muted">{t(kindLabel[x.kind])}: {fromOf(x)} → {toOf(x)}</span>
                  <span className="muted small">{t("Operation {ref}", { ref: ref(x) })}{x.shared_until && " · " + t("shared with support until {date}", { date: new Date(x.shared_until).toLocaleString(locale(), { dateStyle: "medium", timeStyle: "short" }) })}</span>
                  {!site && x.finished && <a className="link" href={api.reportURL(x.id)} download>{t("Download report (PDF)")}</a>}
                  {!site && <button type="button" className="link" onClick={() => share(x)}>{x.shared_until ? t("Stop sharing") : t("Share with support")}</button>}
                  {site && (user ? null : x.by ? <button type="button" className="link" onClick={() => site.onUser(x.by!)}>{x.by}</button> : <span className="muted">{t("server")}</span>)}
                  {x.errors?.length ? <details className="error small"><summary>{x.errors.length} {x.errors.length === 1 ? t("error") : t("errors")}</summary><ul>{x.errors.map((e) => <li key={e}>{tServer(e)}</li>)}</ul></details> : null}
                </div>
                <span className="log-size">{x.files_done === 0 && x.skipped > 0 ? t("Already there") : formatBytes(x.bytes_done)}{x.files > 1 && <small>{t("{n} files", { n: (x.files_done + x.skipped).toLocaleString(locale()) })}</small>}</span>
                <span className={"badge " + stateClass[x.state]}>{t(stateLabel[x.state])}</span>
              </li>
            );
          })}
        </ol>
      )}
      {page?.more && <button type="button" className="secondary log-older" disabled={busy} onClick={more}>{t("Show older ones")}</button>}
    </section>
  );
}
