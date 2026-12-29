import HowDetail from "./HowDetail";
import { useEffect } from "react";
import Brand from "./Brand";
import Picker from "./Picker";
import RouteDemo from "./RouteDemo";
import Social from "./Social";
import clouds1200 from "./img/clouds-1200.webp";
import clouds2400 from "./img/clouds-2400.webp";
import night800 from "./img/night-800.webp";
import night1500 from "./img/night-1500.webp";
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

        <section className="band showcase">
          <div><h2>{t.show.h2}</h2><p className="lead">{t.show.p}</p></div>
          <RouteDemo t={t.demo} />
        </section>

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

        <HowDetail lang={lang} />

        <section className="band night">
          <div><h2>{t.night.h2}</h2><p className="lead">{t.night.p}</p></div>
          {/* Decorative picture (generated with Google's Nano Banana). */}
          <img src={night800} srcSet={`${night800} 800w, ${night1500} 1500w`} sizes="(max-width: 820px) 100vw, 640px"
            width={1500} height={843} loading="lazy" alt="" />
        </section>

        <section id="download" className="band get" aria-labelledby="get-title">
          <h2 id="get-title">{t.get.h2}</h2>
          <div>
            <a className="btn sun lg" href="https://github.com/ugurunaldi-rgb/PROJECT-SYNC/releases/download/android-latest/ProjectSync.apk">{t.get.android}</a>
            <p>{t.get.note}</p>
          </div>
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

        <section className="end">
          <img src={clouds1200} srcSet={`${clouds1200} 1200w, ${clouds2400} 2400w`} sizes="max(100vw, 1210px)" width={2400} height={1350} loading="lazy" alt="" />
          <h2>{t.end}</h2>
          <a className="btn sun lg" {...start}>{signedIn ? t.nav.app : t.hero.cta}</a>
        </section>
      </main>
      <Footer lang={lang} />
    </div>
  );
}
