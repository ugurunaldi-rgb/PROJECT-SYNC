import { signUpPage } from "./signUp";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { api, type Connection, type Entry, type Me } from "./api";
import { locale, t, type Key } from "./i18n";

// Small things the file, cloud and sync screens share.

// The cloud's own website, where there is one address for every account. A
// server reached by WebDAV usually has its web pages on the same host.
export function cloudSite(c: Pick<Connection, "kind" | "meta">): string {
  const known: Partial<Record<Connection["kind"], string>> = {
    gdrive_oauth: "https://drive.google.com/drive/my-drive",
    onedrive_oauth: "https://onedrive.live.com/",
    dropbox_oauth: "https://www.dropbox.com/home",
    box_oauth: "https://app.box.com/folder/0",
    gphotos_oauth: "https://photos.google.com/",
  };
  const service = c.meta?.service;
  if (service === "aws") return "https://s3.console.aws.amazon.com/s3/home";
  if (service === "azure") return "https://portal.azure.com/";
  if (service === "gcs") return "https://console.cloud.google.com/storage/browser";
  if ((service === "nextcloud" || service === "owncloud") && c.meta.url) {
    try { return new URL(c.meta.url).origin; } catch { return ""; }
  }
  return known[c.kind] ?? "";
}

// Google Photos shows only what the person picks on Google's own page.
export function PickPhotos({ name, onPicked, onError }: { name: string; onPicked: () => void; onError: (e: unknown) => void }) {
  const [waiting, setWaiting] = useState(false);
  const done = useRef(onPicked);
  done.current = onPicked;
  useEffect(() => {
    if (!waiting) return;
    const until = Date.now() + 10 * 60_000;
    const timer = setInterval(() => {
      api.picked(name).then((r) => {
        if (r.picked) { setWaiting(false); done.current(); }
        else if (Date.now() > until) setWaiting(false);
      }, (e) => { setWaiting(false); onError(e); });
    }, 3000);
    return () => clearInterval(timer);
  }, [waiting, name, onError]);
  const pick = () => {
    const page = window.open("", "_blank"); // opened at once: later it would be blocked as a pop-up
    api.pickStart(name).then((r) => {
      if (page) { page.opener = null; page.location.href = r.url; } else window.location.assign(r.url);
      setWaiting(true);
    }, (e) => { page?.close(); onError(e); });
  };
  return (
    <p>
      <button type="button" onClick={pick}>{t("Pick photos")}</button>
      <span className="muted small"> {waiting ? t("Waiting for your choice in Google Photos…") : t("Only what you pick is shown. Google leaves the place a photo was taken out of the copy, and makes videos smaller.")}</span>
    </p>
  );
}

export function SiteLink({ conn }: { conn: Pick<Connection, "kind" | "meta"> }) {
  const url = cloudSite(conn);
  return url ? <a className="site-link" href={url} target="_blank" rel="noreferrer">{t("Open website")} ↗</a> : null;
}

// The order of the clouds is each person's own, kept in this browser.
const ORDER = "ps-cloud-order";
export function inOrder<T extends { name: string }>(list: T[], order: string[]): T[] {
  const at = (n: string) => { const i = order.indexOf(n); return i < 0 ? order.length : i; };
  return [...list].sort((a, b) => at(a.name) - at(b.name));
}
export function useCloudOrder() {
  const [order, setOrder] = useState<string[]>(() => { try { return JSON.parse(localStorage.getItem(ORDER) ?? "[]"); } catch { return []; } });
  // move puts name one step left (-1) or right (+1) among the names shown.
  const move = (names: string[], name: string, by: -1 | 1) => {
    const i = names.indexOf(name), j = i + by;
    if (i < 0 || j < 0 || j >= names.length) return;
    const next = [...names];
    [next[i], next[j]] = [next[j]!, next[i]!];
    setOrder(next);
    try { localStorage.setItem(ORDER, JSON.stringify(next)); } catch { /* not kept */ }
  };
  return { order, move };
}

export type Order = "name" | "new" | "big" | "type";
export const orders: [Order, Key][] = [["name", "Name"], ["new", "Newest"], ["big", "Largest"], ["type", "Type"]];
const ext = (e: Entry) => (e.dir ? "" : e.name.slice(e.name.lastIndexOf(".") + 1).toLowerCase());
// Folders stay on top.
export function sortEntries(list: Entry[], by: Order, back: boolean): Entry[] {
  const name = (a: Entry, b: Entry) => a.name.localeCompare(b.name);
  const rest = {
    name, new: (a: Entry, b: Entry) => (b.modified ?? "").localeCompare(a.modified ?? "") || name(a, b),
    big: (a: Entry, b: Entry) => b.size - a.size || name(a, b), type: (a: Entry, b: Entry) => ext(a).localeCompare(ext(b)) || name(a, b),
  }[by];
  return [...list].sort((a, b) => Number(b.dir) - Number(a.dir) || (back ? rest(b, a) : rest(a, b)));
}

export function OrderBar({ order, back, onChange }: { order: Order; back: boolean; onChange: (o: Order, back: boolean) => void }) {
  return (
    <div className="order-bar" role="group" aria-label={t("Sort")}>
      {orders.map(([v, label]) => (
        <button key={v} type="button" className="link" aria-pressed={order === v} onClick={() => onChange(v, order === v && !back)}>{t(label)}{order === v ? (back ? " ↑" : " ↓") : ""}</button>
      ))}
    </div>
  );
}

// One small button that says what is chosen; under it the order, then the look.
export function ViewMenu({ order, back, onOrder, looks, look, onLook }: { order: Order; back: boolean; onOrder: (o: Order, back: boolean) => void; looks: [string, Key][]; look: string; onLook: (v: string) => void }) {
  const name = (list: [string, Key][], v: string) => t(list.find(([x]) => x === v)![1]);
  const label = `${name(orders, order)}${back ? " ↑" : ""}, ${name(looks, look).toLocaleLowerCase(locale())}`;
  return (
    <details className="view-menu">
      <summary aria-label={t("View: {view}", { view: label })}>{label}</summary>
      <OrderBar order={order} back={back} onChange={onOrder} />
      <div className="order-bar looks" role="radiogroup">{looks.map(([v, l]) => <button key={v} type="button" role="radio" aria-checked={look === v} className={look === v ? "link on" : "link"} onClick={() => onLook(v)}>{t(l)}</button>)}</div>
    </details>
  );
}

export function Dialog({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => { if (!ref.current?.open) ref.current?.showModal(); }, []);
  return (
    <dialog ref={ref} className="share" aria-label={title} onClose={onClose}>
      <h2>{title}</h2>
      {children}
    </dialog>
  );
}

// ---- terms ----

export const TERMS_VERSION = "2026-12-draft";
const terms: Key[] = [
  "FlingSync is a transfer platform. It moves files between your clouds and does not keep their contents.",
  "It keeps records such as file and folder names, paths, sizes and times, and the sign-in keys of your clouds in encrypted form.",
  "I am responsible for what I copy, move, share or delete, and for having the right to do so. Moving and deleting change the files in my cloud.",
  "Deleted files and folders go to the cloud's recycle bin where FlingSync can use it, and how long they stay there is decided by that cloud. Elsewhere FlingSync says first that they are deleted for good.",
  "Liability for intent and gross negligence, and rights the law does not allow to be waived, are not affected.",
  "Draft text.",
];

// The text must be scrolled to its end before it can be accepted.
export function Terms({ cloud, onAccept, onCancel }: { cloud?: string; onAccept: () => Promise<unknown>; onCancel: () => void }) {
  const box = useRef<HTMLDivElement>(null);
  const [read, setRead] = useState(false);
  const [ticked, setTicked] = useState(false);
  const [busy, setBusy] = useState(false);
  const check = () => { const b = box.current; if (b && b.scrollTop + b.clientHeight >= b.scrollHeight - 4) setRead(true); };
  useEffect(check, []);
  return (
    <>
      {cloud && signUpPage(cloud) && <p><a href={signUpPage(cloud)} target="_blank" rel="noopener noreferrer">{t("No account yet? Create one on the {name} website", { name: cloud })} ↗</a></p>}
      <div ref={box} className="terms-box" tabIndex={0} onScroll={check}>
        {cloud && <p><strong>{t("You are connecting {name}. FlingSync will be able to see, add, change and delete files in it, as far as you allow on the next page.", { name: cloud })}</strong></p>}
        {terms.map((k) => <p key={k}>{t(k)}</p>)}
        {cloud && <p>{t("You can remove the connection here at any time, and take back the access in {name} itself.", { name: cloud })}</p>}
        <p><a href="/privacy" target="_blank" rel="noreferrer">{t("Privacy policy")}</a></p>
      </div>
      <label className="check"><input type="checkbox" checked={ticked} disabled={!read} onChange={(e) => setTicked(e.target.checked)} />{t("I have read this and I accept it")}</label>
      {!read && <p className="muted small">{t("Scroll to the end of the text to accept it.")}</p>}
      <div className="share-go">
        <button type="button" className="secondary" onClick={onCancel}>{t("Cancel")}</button>
        <button type="button" disabled={!ticked || busy} onClick={() => { setBusy(true); onAccept().finally(() => setBusy(false)); }}>{t("Accept and continue")}</button>
      </div>
    </>
  );
}

// Asked once of a new account, before anything else.
export function TermsGate({ onDone, onCancel, onError }: { onDone: (me: Me) => void; onCancel: () => void; onError: (e: unknown) => void }) {
  return (
    <main className="terms-gate card">
      <h2>{t("Terms of use")}</h2>
      <Terms onCancel={onCancel} onAccept={() => api.acceptTerms("", TERMS_VERSION).then(onDone, onError)} />
    </main>
  );
}

// useCloudTerms asks before a cloud is connected: each cloud on its own.
export function useCloudTerms(onError: (e: unknown) => void) {
  // now: go() opens a window, which browsers allow only during the click itself.
  const [ask, setAsk] = useState<{ cloud: string; go: () => void; now?: boolean } | null>(null);
  const dialog = ask && (
    <Dialog title={t("Terms of use: {name}", { name: ask.cloud })} onClose={() => setAsk(null)}>
      <Terms cloud={ask.cloud} onCancel={() => setAsk(null)} onAccept={() => { if (ask.now) ask.go(); return api.acceptTerms(ask.cloud, TERMS_VERSION).then(() => { setAsk(null); if (!ask.now) ask.go(); }, (e) => { setAsk(null); onError(e); }); }} />
    </Dialog>
  );
  return { askTerms: (cloud: string, go: () => void, now?: boolean) => setAsk({ cloud, go, now }), termsDialog: dialog };
}

// ---- one-way and two-way ----

export function DirectionInfo({ two }: { two: boolean }) {
  const [open, setOpen] = useState(false);
  const title = two ? t("Two-way") : t("One-way (backup)");
  const lines: Key[] = two ? [
    "Both folders are kept the same.",
    "A file you add or change on either side is copied to the other.",
    "A file missing on one side is copied from the other side.",
    "If the same file was changed on both sides, both versions are kept.",
    "Nothing is deleted: to remove a file, delete it on both sides.",
    "Example: one work folder used from two clouds.",
  ] : [
    "Files go one way only: from the source to the destination.",
    "New and changed files in the source are copied to the destination.",
    "What you delete in the source stays at the destination.",
    "Files you add at the destination are not copied back to the source.",
    "Example: the photos of your phone folder are backed up to another cloud.",
  ];
  return (
    <>
      <button type="button" className="info" aria-label={t("About {name}", { name: title })} onClick={() => setOpen(true)}>i</button>
      {open && (
        <Dialog title={title} onClose={() => setOpen(false)}>
          <ul>{lines.map((k) => <li key={k}>{t(k)}</li>)}</ul>
          <button type="button" onClick={() => setOpen(false)}>{t("Close")}</button>
        </Dialog>
      )}
    </>
  );
}
