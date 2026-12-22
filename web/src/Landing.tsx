import { useEffect } from "react";
import Picker from "./Picker";
import { inLang, langOf, saveLang, texts, type Lang } from "./landingText";
import { go, link } from "./nav";
import { RouteLinks } from "./RoutePage";
import "./landing.css";

export function Logo({ href = "/" }: { href?: string }) {
  return (
    <a className="brand" {...link(href)}>
      <span className="brand-mark" aria-hidden>⇄</span> PROJECT SYNC
    </a>
  );
}

// Sets the page's language, title and description while a public page is shown.
export function useHead(lang: Lang, title: string, description: string) {
  useEffect(() => { if (lang === "tr") saveLang("tr"); }, [lang]); // sign-in and the app follow a Turkish page
  useEffect(() => {
    const meta = document.querySelector('meta[name="description"]');
    document.documentElement.lang = lang;
    document.title = title;
    meta?.setAttribute("content", description);
    return () => {
      document.documentElement.lang = "en";
      document.title = "PROJECT SYNC";
      meta?.setAttribute("content", texts.en.description);
    };
  }, [lang, title, description]);
}

export function Header({ lang, path, signedIn }: { lang: Lang; path: string; signedIn: boolean }) {
  const t = texts[lang].nav;
  const home = lang === "tr" ? "/tr" : "/";
  const at = path === home ? "" : home; // section links work from every page
  const pick = (l: Lang) => { saveLang(l); go(inLang(path, l)); };
  return (
    <header className="l-nav">
      <Logo href={home} />
      <nav aria-label={t.menu}>
        <a href={at + "#how-it-works"}>{t.how}</a>
        <a href={at + "#faq"}>{t.faq}</a>
      </nav>
      <div className="l-actions">
        <div className="lang" role="group" aria-label={t.language}>
          <button type="button" lang="en" aria-label="English" aria-pressed={lang === "en"} onClick={() => pick("en")}>EN</button>
          <button type="button" lang="tr" aria-label="Türkçe" aria-pressed={lang === "tr"} onClick={() => pick("tr")}>TR</button>
        </div>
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
      <Logo href={lang === "tr" ? "/tr" : "/"} />
      <span>© {new Date().getFullYear()} PROJECT SYNC. {t.line}</span>
      <a {...link(lang === "tr" ? "/tr/privacy" : "/privacy")}>{t.privacy}</a>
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
          <RouteLinks base={lang === "tr" ? "/tr" : ""} />
        </section>
      </main>
      <Footer lang={lang} />
    </div>
  );
}
