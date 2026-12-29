import { useEffect, useRef, useState, type FormEvent } from "react";
import { api, browsable, type Connection, type Found } from "./api";
import { BrandLogo, brandIdOf } from "./brands";
import { formatBytes } from "./Usage";
import { t } from "./i18n";

type State = { q: string; results: Found[]; more: string[]; failed: string[]; slow?: string[]; similar?: boolean } | "busy" | null;

// Search finds files and folders by name, in all connected clouds at once or
// in the one picked.
export function Search({ canShare, onShow, onShare, onError }: {
  canShare?: (conn: string) => boolean; onShow: (f: Found) => void; onShare?: (f: Found) => void; onError: (e: unknown) => void;
}) {
  const [conns, setConns] = useState<Connection[]>([]);
  const [only, setOnly] = useState("");
  useEffect(() => { api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError); }, [onError]);
  const brandOf = (n: string) => { const c = conns.find((x) => x.name === n); return c ? brandIdOf(c) : ""; };
  const [q, setQ] = useState("");
  const [state, setState] = useState<State>(null);
  const last = useRef(0); // only the latest search may show its answer
  useEffect(() => () => { last.current = -1; }, []);

  const look = (words: string, cloud: string) => {
    const n = ++last.current;
    setState("busy");
    api.search(words, cloud).then((r) => { if (last.current === n) setState({ q: words, ...r }); }, (err) => {
      if (last.current !== n) return;
      setState(null);
      onError((err as Error).name === "TimeoutError" ? new Error(t("The search took too long. Try again, or search one cloud at a time.")) : err);
    });
  };
  const run = (e: FormEvent) => {
    e.preventDefault();
    if (q.trim().length >= 2) look(q.trim(), only);
  };
  const pick = (cloud: string) => {
    setOnly(cloud);
    if (state && q.trim().length >= 2) look(q.trim(), cloud);
  };
  const clear = () => { last.current++; setQ(""); setState(null); };
  return (
    <section className="search">
      <form role="search" onSubmit={run}>
        <input type="search" value={q} onChange={(e) => { setQ(e.target.value); if (!e.target.value) clear(); }} minLength={2} maxLength={100} required placeholder={t("Search in all your clouds")} aria-label={t("Search in all your clouds")} />
        <button type="submit" disabled={state === "busy"}>{state === "busy" ? t("Searching…") : t("Search")}</button>
      </form>
      {conns.length > 1 && (
        <div className="search-in" role="group" aria-label={t("Where to search")}>
          <button type="button" aria-pressed={!only} onClick={() => pick("")}>{t("All clouds")}</button>
          {conns.map((c) => (
            <button type="button" key={c.name} aria-pressed={only === c.name} onClick={() => pick(c.name)}><BrandLogo id={brandIdOf(c)} size={20} />{c.name}</button>
          ))}
        </div>
      )}
      {state && state !== "busy" && (
        <div className="found">
          <p role="status">{state.similar ? t("Nothing is named exactly {q}. These names are close.", { q: state.q }) : state.results.length === 0 ? (state.slow?.length || state.failed.length ? t("No answer yet for {q}.", { q: state.q }) : t("Nothing found for {q}.", { q: state.q })) : state.results.length === 1 ? t("1 result for {q}", { q: state.q }) : t("{n} results for {q}", { n: state.results.length, q: state.q })} <button type="button" className="link" onClick={clear}>{t("Close")}</button></p>
          <ul>
            {state.results.map((f) => (
              <li key={f.connection + "\u0000" + f.path}>
                <span className="tile"><BrandLogo id={brandOf(f.connection)} size={22} /></span>
                <span className="found-name"><strong>{f.name}</strong><span className="muted">{[f.connection, ...f.path.split("/").slice(0, -1)].join(" / ")}{!f.dir && f.size >= 0 && " · " + formatBytes(f.size)}</span></span>
                <span className="found-go">
                  <button type="button" className="secondary" onClick={() => onShow(f)}>{t("Choose")}</button>
                  {onShare && canShare?.(f.connection) && <button type="button" className="secondary" onClick={() => onShare(f)}>{t("Share")}</button>}
                </span>
              </li>
            ))}
          </ul>
          {state.more.length > 0 && <p className="muted">{t("There may be more in {clouds}. Type more of the name.", { clouds: state.more.join(", ") })}</p>}
          {!!state.slow?.length && <p className="error">{t("{clouds} did not finish in time. Try again, or search one cloud at a time.", { clouds: state.slow.join(", ") })}</p>}
          {state.failed.length > 0 && <p className="error">{t("Could not search in {clouds}.", { clouds: state.failed.join(", ") })}</p>}
        </div>
      )}
    </section>
  );
}
