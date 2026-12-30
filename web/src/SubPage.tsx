import { useEffect } from "react";
import HowDetail from "./HowDetail";
import RouteDemo from "./RouteDemo";
import clouds1200 from "./img/clouds-1200.webp";
import clouds2400 from "./img/clouds-2400.webp";
import night800 from "./img/night-800.webp";
import night1500 from "./img/night-1500.webp";
import { Footer, Header, useHead } from "./Landing";
import { baseOf, langOf, langs, texts } from "./landingText";
import { link } from "./nav";
import { RouteLinks } from "./RoutePage";
import { subPageOf, type SubPageName } from "./subPages";
import "./landing.css";

// The pages the home page leads to: how it works, questions, download.
export default function SubPage({ page, path, signedIn }: { page: SubPageName; path: string; signedIn: boolean }) {
  const lang = langOf(path);
  const t = texts[lang];
  const start = link(signedIn ? "/app" : "/signup");
  const head = subPageHead(page, lang);
  useHead(lang, head.title, head.description);
  useEffect(() => { window.scrollTo(0, 0); }, [page]);

  return (
    <div className="landing home">
      <Header lang={lang} path={path} signedIn={signedIn} />
      <main>
        {page === "how-it-works" && <>
        <section className="band">
          <h1 className="as-h2">{t.how.h2}</h1>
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

        <section className="band showcase">
          <div><h2>{t.show.h2}</h2><p className="lead">{t.show.p}</p></div>
          <RouteDemo t={t.demo} />
        </section>

        <section className="band night">
          <div><h2>{t.night.h2}</h2><p className="lead">{t.night.p}</p></div>
          {/* Decorative picture (generated with Google's Nano Banana). */}
          <img src={night800} srcSet={`${night800} 800w, ${night1500} 1500w`} sizes="(max-width: 820px) 100vw, 640px"
            width={1500} height={843} loading="lazy" alt="" />
        </section>

        <section className="band promise">
          <div><h2>{t.promise.h2}</h2><p className="lead">{t.promise.p}</p></div>
          <a className="btn sun lg" {...start}>{signedIn ? t.nav.app : t.hero.cta}</a>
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
        </>}
        {page === "faq" && <>
        <section id="faq" className="band faq" aria-labelledby="faq-title">
          <h1 className="as-h2" id="faq-title">{t.faq.h2}</h1>
          <div>{t.faq.items.map(([q, a]) => <details key={q}><summary>{q}</summary><p>{a}</p></details>)}</div>
        </section>
        </>}
        {page === "download" && <>
        <section id="download" className="band get" aria-labelledby="get-title">
          <h1 className="as-h2" id="get-title">{t.get.h2}</h1>
          <div>
            <a className="btn sun lg" href="https://github.com/ugurunaldi-rgb/PROJECT-SYNC/releases/download/android-latest/ProjectSync.apk">{t.get.android}</a>
            <p>{t.get.note}</p>
          </div>
        </section>
        <section className="band promise">
          <div><h2>{t.promise.h2}</h2><p className="lead">{t.promise.p}</p></div>
          <a className="btn sun lg" {...start}>{signedIn ? t.nav.app : t.hero.cta}</a>
        </section>
        </>}
      </main>
      <Footer lang={lang} />
    </div>
  );
}

export function subPageHead(page: SubPageName, lang: ReturnType<typeof langOf>) {
  const t = texts[lang];
  const [name, description] = page === "faq" ? [t.nav.faq, t.promise.p] : page === "download" ? [t.get.h2, t.get.note] : [t.nav.how, t.how.p];
  return { title: `${name} | FlingSync`, description };
}

export { subPageOf };
