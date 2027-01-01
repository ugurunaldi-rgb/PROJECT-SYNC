import { useEffect } from "react";
import Brand from "./Brand";
import Picker from "./Picker";
import Social from "./Social";
import InviteBanner from "./InviteBanner";
import LangSelect from "./LangSelect";
import { baseOf, homeOf, inLang, langOf, langs, privacyOf, saveLang, texts, type Lang } from "./landingText";
import { go, link } from "./nav";
import "./landing.css";

// Sets the page's language, title and description while a public page is shown.
export function useHead(lang: Lang, title: string, description: string) {
  useEffect(() => { if (lang !== "en") saveLang(lang); }, [lang]); // sign-in and the app follow a translated page
  useEffect(() => {
    const meta = document.querySelector('meta[name="description"]');
    document.documentElement.lang = lang;
    document.title = title;
    meta?.setAttribute("content", description);
    return () => {
      document.documentElement.lang = "en";
      document.title = "FlingSync";
      meta?.setAttribute("content", texts.en.description);
    };
  }, [lang, title, description]);
}

export function Header({ lang, path, signedIn }: { lang: Lang; path: string; signedIn: boolean }) {
  const t = texts[lang].nav;
  const base = baseOf(lang);
  const pick = (l: Lang) => { saveLang(l); go(inLang(path, l)); };
  return (
    <header className="l-nav">
      <Brand href={homeOf(lang)} />
      <nav aria-label={t.menu}>
        <a {...link(base + "/how-it-works")}>{t.how}</a>
        <a {...link(base + "/faq")}>{t.faq}</a>
      </nav>
      <div className="l-actions">
        <LangSelect className="lang" label={t.language} value={lang} onPick={pick} />
        {signedIn ? <a className="btn sun" {...link("/app")}>{t.app}</a> : (
          <>
            <a className="btn plain" {...link("/login")}>{t.signIn}</a>
            <a className="btn sun nav-start" {...link("/signup")}>{t.start}</a>
          </>
        )}
      </div>
    </header>
  );
}

export function Footer({ lang }: { lang: Lang }) {
  const t = texts[lang].foot;
  return (
    <>
    <Social lang={lang} />
    <footer className="l-foot">
      <Brand href={homeOf(lang)} />
      <span>© {new Date().getFullYear()} FlingSync. {t.line}</span>
      <a {...link(privacyOf(lang))}>{t.privacy}</a>
    </footer>
    </>
  );
}

// Made by web/tour/film.mjs; loaded only when played. The voice is English, so
// other languages get their subtitles switched on.
export function Tour({ lang, small }: { lang: Lang; small?: boolean }) {
  const t = texts[lang];
  return (
    <figure className={small ? "tour small" : "tour"}>
      <video key={lang} controls playsInline preload="none" width={1280} height={720}
        src="/video/tour.mp4" poster="/video/tour.jpg" aria-label={t.how.video}>
        <track kind="subtitles" srcLang={lang} label={langs.find((l) => l.code === lang)?.name}
          src={`/video/tour.${lang}.vtt`} default={lang !== "en"} />
      </video>
      <figcaption>{t.how.video}</figcaption>
    </figure>
  );
}

// The home page does one thing: pick two clouds and start. The rest has its own pages.
export default function Landing({ path, signedIn }: { path: string; signedIn: boolean }) {
  const lang = langOf(path);
  const t = texts[lang];
  const base = baseOf(lang);
  useHead(lang, t.title, t.description);
  // Old links to a section of the home page (posts, mails) go to its own page.
  useEffect(() => {
    const at = window.location.hash.slice(1);
    const page = at === "how-it-works" || at === "faq" || at === "download" ? at : "";
    if (page) window.location.replace(`${base}/${page}`);
  }, [base]);

  return (
    <div className="landing home">
      <Header lang={lang} path={path} signedIn={signedIn} />
      <InviteBanner lang={lang} signedIn={signedIn} />
      <main>
        <Picker t={t.pick} signedIn={signedIn} how={base + "/how-it-works"} />
        <Tour lang={lang} small />
        <div className="doors">
          <a {...link(base + "/how-it-works")}>{t.nav.how}</a>
          <a {...link(base + "/download")}>{t.get.h2}</a>
          <a {...link(base + "/faq")}>{t.nav.faq}</a>
        </div>
      </main>
      <Footer lang={lang} />
    </div>
  );
}
