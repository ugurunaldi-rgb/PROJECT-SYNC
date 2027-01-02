import { useEffect, useRef, useState } from "react";
import { api, type Share, type ShareLink } from "./api";
import { BrandLogo } from "./brands";
import { locale, t, tServer } from "./i18n";

// more: further ticked items, each gets its own link.
export interface ToShare { conn: string; path: string; dir: boolean; more?: { path: string; dir: boolean; conn?: string }[] }

const nameOf = (p: string) => p.split("/").pop() || p;
const day = (iso: string) => new Date(iso).toLocaleDateString(locale(), { day: "numeric", month: "long" });

// ShareDialog makes a link that anyone can open without an account.
export function ShareDialog({ item, onClose, onMade }: { item: ToShare; onClose: () => void; onMade: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  const [days, setDays] = useState(7);
  const [busy, setBusy] = useState(false);
  const [links, setLinks] = useState<(ShareLink & { name: string })[]>([]);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState(false);
  useEffect(() => { ref.current?.showModal(); }, []);

  const make = async () => {
    setBusy(true);
    setError("");
    try {
      const made = [];
      for (const i of [{ ...item, conn: item.more?.some((m) => m.conn) ? item.conn : undefined }, ...(item.more ?? [])]) made.push({ ...await api.share(i.conn ?? item.conn, i.path, i.dir, days), name: nameOf(i.path) + (i.conn ? ` (${i.conn})` : "") });
      setLinks(made);
    } catch (e) { setError(tServer((e as Error).message)); }
    onMade();
    setBusy(false);
  };
  const link = links[0];
  const text = links.length > 1 ? links.map((l) => `${l.name}: ${l.url}`).join("\n") : link?.url ?? "";
  const copy = () => navigator.clipboard?.writeText(text).then(() => setCopied(true), () => undefined);
  const name = nameOf(item.path) + (item.more?.length ? ` +${item.more.length}` : "");
  return (
    <dialog ref={ref} className="share" aria-labelledby="share-title" onClose={onClose}>
      <h2 id="share-title">{t("Share {name}", { name })}</h2>
      {!link ? (
        <>
          <p>{t("Anyone who has the link can view and download it, without an account.")}</p>
          <fieldset>
            <legend>{t("How long should the link work?")}</legend>
            {[1, 7, 30].map((d) => <label key={d} className={days === d ? "on" : ""}><input type="radio" name="days" checked={days === d} onChange={() => setDays(d)} />{d === 1 ? t("1 day") : t("{n} days", { n: d })}</label>)}
          </fieldset>
          {error && <p className="error" role="alert">{error}</p>}
          <div className="share-go">
            <button type="button" className="secondary" onClick={() => ref.current?.close()}>{t("Cancel")}</button>
            <button type="button" onClick={make} disabled={busy}>{busy ? t("Preparing…") : t("Make the link")}</button>
          </div>
        </>
      ) : (
        <>
          <p role="status">{link.expires_at ? t("The link works until {date}.", { date: day(link.expires_at) }) : t("This was already open to everyone in your cloud, so the link has no end date. You can close it in your cloud.")}</p>
          <textarea readOnly rows={Math.min(links.length, 6)} value={text} aria-label={t("Link")} onFocus={(e) => e.target.select()} />
          <div className="share-go">
            <button type="button" className="secondary" onClick={copy}>{copied ? t("Link copied") : t("Copy the link")}</button>
            <a className="wa" href={`https://wa.me/?text=${encodeURIComponent(links.length > 1 ? text : `${name}: ${text}`)}`} target="_blank" rel="noreferrer">{t("Send with WhatsApp")}</a>
          </div>
          <button type="button" className="link" onClick={() => ref.current?.close()}>{t("Close")}</button>
        </>
      )}
    </dialog>
  );
}

// OpenLinks lists the links that still work, each with a button to end it.
export function OpenLinks({ list, brandOf, onChange, onError }: { list: Share[]; brandOf: (conn: string) => string; onChange: () => void; onError: (e: unknown) => void }) {
  if (list.length === 0) return null;
  return (
    <section className="card finished">
      <h2>{t("Open links")}</h2>
      <ul>
        {list.map((s) => (
          <li key={s.id}>
            <span className="tile"><BrandLogo id={brandOf(s.connection)} size={20} /></span>
            <span className="fin-name"><strong className="ellipsis" title={s.path}>{nameOf(s.path)}</strong><span className="muted small">{t("The link works until {date}.", { date: day(s.expires_at) })}</span></span>
            <button type="button" className="secondary" onClick={() => api.closeShare(s.id).then(onChange, onError)}>{t("Close the link")}</button>
          </li>
        ))}
      </ul>
    </section>
  );
}
