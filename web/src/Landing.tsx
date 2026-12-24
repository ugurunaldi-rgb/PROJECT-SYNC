import { useEffect } from "react";
import Brand from "./Brand";
import Picker from "./Picker";
import LangSelect from "./LangSelect";
import { baseOf, homeOf, inLang, langOf, langs, privacyOf, saveLang, texts, type Lang } from "./landingText";
import { go, link } from "./nav";
import { RouteLinks } from "./RoutePage";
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
  const home = homeOf(lang);
  const at = path === home ? "" : home; // section links work from every page
  const pick = (l: Lang) => { saveLang(l); go(inLang(path, l)); };
  return (
    <header className="l-nav">
      <Brand href={home} />
      <nav aria-label={t.menu}>
        <a href={at + "#how-it-works"}>{t.how}</a>
        <a href={at + "#faq"}>{t.faq}</a>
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
    <footer className="l-foot">
      <Brand href={homeOf(lang)} />
      <span>© {new Date().getFullYear()} FlingSync. {t.line}</span>
      <a {...link(privacyOf(lang))}>{t.privacy}</a>
    </footer>
  );
}

export default function Landing({ path, signedIn }: { path: string; signedIn: boolean }) {
  const lang = langOf(path);
  const t = texts[lang];
  const start = link(signedIn ? "/app" : "/signup");
  useHead(lang, t.title, t.description);

  return (
    <div className="landing home">
      <Header lang={lang} path={path} signedIn={signedIn} />
      <main>
        <Picker t={t.pick} signedIn={signedIn} />

        <section id="how-it-works" className="band">
          <h2>{t.how.h2}</h2>
          <p className="lead">{t.how.p}</p>
          {/* Made by web/tour/film.mjs; loaded only when played. The voice is
              English, so other languages get their subtitles switched on. */}
          <figure className="tour">
            <video key={lang} controls playsInline preload="none" width={1280} height={720}
              src="/video/tour.mp4" poster="/video/tour.jpg" aria-label={t.how.video}>
              <track kind="subtitles" srcLang={lang} label={langs.find((l) => l.code === lang)?.name}
                src={`/video/tour.${lang}.vtt`} default={lang !== "en"} />
            </video>
            <figcaption>{t.how.video}</figcaption>
          </figure>
          <ol className="line-steps">
            {t.how.steps.map(([h, p]) => <li key={h}><h3>{h}</h3><p>{p}</p></li>)}
          </ol>
        </section>

        <section className="band promise">
          <div><h2>{t.promise.h2}</h2><p className="lead">{t.promise.p}</p></div>
          <a className="btn sun lg" {...start}>{signedIn ? t.nav.app : t.hero.cta}</a>
        </section>

        <section id="faq" className="band faq" aria-labelledby="faq-title">
          <h2 id="faq-title">{t.faq.h2}</h2>
          <div>{t.faq.items.map(([q, a]) => <details key={q}><summary>{q}</summary><p>{a}</p></details>)}</div>
        </section>

        <section className="names">
          <h2>{t.routes}</h2>
          <RouteLinks base={baseOf(lang)} />
        </section>
      </main>
      <Footer lang={lang} />
    </div>
  );
}
