import { useEffect, useState } from "react";
import RouteDemo from "./RouteDemo";
import { initialLang, saveLang, texts, type Lang } from "./landingText";
import { link } from "./nav";
import clouds1200 from "./img/clouds-1200.webp";
import clouds2400 from "./img/clouds-2400.webp";
import night800 from "./img/night-800.webp";
import night1500 from "./img/night-1500.webp";
import safe800 from "./img/safe-800.webp";
import safe1500 from "./img/safe-1500.webp";
import "./landing.css";

// Names only: no third-party logos.
const clouds = ["OneDrive", "Google Drive", "Dropbox", "Amazon S3", "SharePoint", "Azure Blob", "Google Cloud Storage", "Box", "SFTP / FTP"];

export function Logo() {
  return (
    <a className="brand" {...link("/")}>
      <span className="brand-mark" aria-hidden>⇄</span> PROJECT SYNC
    </a>
  );
}

// Sets the page's language, title and description while the landing page is shown.
function useHead(lang: Lang) {
  useEffect(() => {
    const meta = document.querySelector('meta[name="description"]');
    const before = { title: document.title, description: meta?.getAttribute("content") ?? "", lang: document.documentElement.lang };
    document.documentElement.lang = lang;
    document.title = texts[lang].title;
    meta?.setAttribute("content", texts[lang].description);
    return () => {
      document.documentElement.lang = before.lang;
      document.title = before.title;
      meta?.setAttribute("content", before.description);
    };
  }, [lang]);
}

const List = ({ items }: { items: string[] }) => <ul className="ticks">{items.map((i) => <li key={i}>{i}</li>)}</ul>;

// Decorative picture inside a feature panel (generated with Google's Nano Banana).
const Scene = ({ small, large }: { small: string; large: string }) => (
  <img src={small} srcSet={`${small} 800w, ${large} 1500w`} sizes="(max-width: 820px) 100vw, 640px" width={1500} height={843} loading="lazy" alt="" />
);

export default function Landing({ signedIn }: { signedIn: boolean }) {
  const [lang, setLang] = useState<Lang>(initialLang);
  useHead(lang);
  const t = texts[lang];
  const f = t.features;
  const start = link(signedIn ? "/app" : "/signup");
  const pick = (l: Lang) => { setLang(l); saveLang(l); };

  return (
    <div className="landing home">
      <header className="l-nav">
        <Logo />
        <nav aria-label={t.nav.menu}>
          <a href="#features">{t.nav.features}</a>
          <a href="#how-it-works">{t.nav.how}</a>
          <a href="#pricing">{t.nav.pricing}</a>
          <a href="#faq">{t.nav.faq}</a>
        </nav>
        <div className="l-actions">
          <div className="lang" role="group" aria-label={t.nav.language}>
            <button type="button" lang="en" aria-label="English" aria-pressed={lang === "en"} onClick={() => pick("en")}>EN</button>
            <button type="button" lang="tr" aria-label="Türkçe" aria-pressed={lang === "tr"} onClick={() => pick("tr")}>TR</button>
          </div>
          {signedIn ? <a className="btn sun" {...link("/app")}>{t.nav.app}</a> : (
            <>
              <a className="btn plain" {...link("/login")}>{t.nav.signIn}</a>
              <a className="btn sun nav-start" {...link("/signup")}>{t.nav.start}</a>
            </>
          )}
        </div>
      </header>

      <main>
        <section className="hero">
          <div className="hero-text">
            <h1>{t.hero.h1}</h1>
            <p>{t.hero.p}</p>
            <div className="hero-cta">
              <a className="btn sun lg" {...start}>{signedIn ? t.nav.app : t.hero.cta}</a>
              <a className="btn line lg" href="#how-it-works">{t.hero.how}</a>
            </div>
            <p className="fine">{t.hero.fine}</p>
          </div>
          <RouteDemo t={t.demo} />
        </section>

        <section className="names">
          <h2>{t.clouds}</h2>
          <ul>{clouds.map((c) => <li key={c}>{c}</li>)}</ul>
        </section>

        <section id="features" className="band">
          <h2>{f.h2}</h2>

          <article className="show">
            <div><h3>{f.sync.h3}</h3><p>{f.sync.p}</p><List items={f.sync.items} /></div>
            <figure className="stage ink pic">
              <Scene small={night800} large={night1500} />
              <div className="sheet">
                <div className="pair"><b>{f.sync.from}</b><i aria-hidden /><b>{f.sync.to}</b></div>
                <p className="when">{f.sync.when}</p>
                <dl>{f.sync.runs.map(([day, what]) => <div key={day}><dt>{day}</dt><dd>{what}</dd></div>)}</dl>
              </div>
              <figcaption>{f.example}</figcaption>
            </figure>
          </article>

          <article className="show flip">
            <div><h3>{f.guard.h3}</h3><p>{f.guard.p}</p><List items={f.guard.items} /></div>
            <figure className="stage sun pic">
              <Scene small={safe800} large={safe1500} />
              <div className="sheet">
                <p className="held">{f.guard.held}</p>
                <p className="held-text">{f.guard.heldText}</p>
                <div className="meter" aria-hidden><span /></div>
                <p className="when">{f.guard.review}</p>
              </div>
              <figcaption>{f.example}</figcaption>
            </figure>
          </article>

          <article className="show">
            <div><h3>{f.team.h3}</h3><p>{f.team.p}</p><List items={f.team.items} /></div>
            <figure className="stage blue">
              <ul className="sheet people">
                {f.team.rows.map(([who, where, right]) => <li key={who}><b>{who}</b><span>{where}</span><em>{right}</em></li>)}
              </ul>
              <figcaption>{f.example}</figcaption>
            </figure>
          </article>
        </section>

        <section id="how-it-works" className="band ink">
          <h2>{t.how.h2}</h2>
          <p className="lead">{t.how.p}</p>
          <ol className="line-steps">
            {t.how.steps.map(([h, p]) => <li key={h}><h3>{h}</h3><p>{p}</p></li>)}
          </ol>
        </section>

        <section id="pricing" className="band">
          <h2>{t.pricing.h2}</h2>
          <p className="lead">{t.pricing.p}</p>
          <div className="plans">
            {t.pricing.plans.map((p, i) => (
              <div key={p.name} className={"plan" + (i === 1 ? " featured" : "")}>
                <h3>{p.name}</h3>
                <div className="price">{p.price}</div>
                <div className="note">{p.note}</div>
                <List items={p.items} />
                <a className={"btn " + (i === 1 ? "sun" : "outline")} {...start}>{p.cta}</a>
              </div>
            ))}
          </div>
        </section>

        <section id="faq" className="band faq" aria-labelledby="faq-title">
          <h2 id="faq-title">{t.faq.h2}</h2>
          <div>{t.faq.items.map(([q, a]) => <details key={q}><summary>{q}</summary><p>{a}</p></details>)}</div>
        </section>

        <section className="end">
          <img src={clouds1200} srcSet={`${clouds1200} 1200w, ${clouds2400} 2400w`} sizes="max(100vw, 1210px)" width={2400} height={1350} loading="lazy" alt="" />
          <h2>{t.end.h2}</h2>
          <a className="btn sun lg" {...start}>{signedIn ? t.nav.app : t.end.cta}</a>
        </section>
      </main>

      <footer className="l-foot">
        <Logo />
        <span>© {new Date().getFullYear()} PROJECT SYNC. {t.foot.line}</span>
        <a {...link("/privacy")}>{t.foot.privacy}</a>
      </footer>
    </div>
  );
}
