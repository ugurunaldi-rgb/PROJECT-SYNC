import { useEffect, useRef } from "react";
import { link, go } from "./nav";
import { texts, type Lang } from "./landingText";

const KEY = "invite-banner";
const WEEK = 7 * 24 * 3600 * 1000;

// The home page's invitation: a window that opens on entry (once a week at
// most) and a strip that stays under the header.
export default function InviteBanner({ lang, signedIn }: { lang: Lang; signedIn: boolean }) {
  const t = texts[lang].invite;
  const ref = useRef<HTMLDialogElement>(null);
  const to = signedIn ? "/app?tab=account" : "/signup";
  useEffect(() => {
    try {
      if (Date.now() - Number(localStorage.getItem(KEY)) < WEEK) return;
      localStorage.setItem(KEY, String(Date.now()));
    } catch { return; /* storage blocked: the strip is enough */ }
    ref.current?.showModal();
  }, []);
  const close = () => ref.current?.close();
  return (
    <>
      <a className="invite-strip" {...link(to)}><strong>{t.title}</strong> <span>{t.strip}</span></a>
      <dialog ref={ref} className="invite-pop" aria-labelledby="invite-title" onClick={(e) => { if (e.target === ref.current) close(); }}>
        <div>
          <p className="invite-gift" aria-hidden="true"><b>+5 GB</b><b>+5 GB</b></p>
          <h2 id="invite-title">{t.title}</h2>
          <p>{t.body}</p>
          <button type="button" className="btn sun lg" onClick={() => { close(); go(to); }}>{signedIn ? t.ctaIn : t.cta}</button>
          <button type="button" className="invite-later" onClick={close}>{t.later}</button>
        </div>
      </dialog>
    </>
  );
}
