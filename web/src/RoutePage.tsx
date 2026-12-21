import { Cloud, Doc } from "./RouteDemo";
import { Footer, Header, useHead } from "./Landing";
import { langOf, texts } from "./landingText";
import { link } from "./nav";
import { routes, routeText, type Route } from "./routesText";

// RouteLinks lists every pair of clouds that has its own page.
export function RouteLinks({ base, except }: { base: string; except?: string }) {
  return (
    <ul className="route-links">
      {routes.filter((r) => r.slug !== except).map((r) => (
        <li key={r.slug}><a {...link(`${base}/move/${r.slug}`)}>{r.from.name} → {r.to.name}</a></li>
      ))}
    </ul>
  );
}

export default function RoutePage({ route, path, signedIn }: { route: Route; path: string; signedIn: boolean }) {
  const lang = langOf(path);
  const t = routeText(route, lang);
  const site = texts[lang];
  const base = lang === "tr" ? "/tr" : "";
  const start = link(signedIn ? "/app" : "/signup");
  useHead(lang, t.title, t.description);
  return (
    <div className="landing home">
      <Header lang={lang} path={path} signedIn={signedIn} />
      <main>
        <section className="hero">
          <div className="hero-text">
            <h1>{t.h1}</h1>
            <p>{t.p}</p>
            <div className="hero-cta"><a className="btn sun lg" {...start}>{signedIn ? site.nav.app : site.hero.cta}</a></div>
            <p className="fine">{site.hero.fine}</p>
          </div>
          <div className="demo" aria-hidden>
            <svg viewBox="20 30 580 330">
              <path d="M160 125H270L380 265H460" fill="none" stroke="#ffd02e" strokeWidth="12" strokeLinejoin="round" />
              <g transform="translate(325 195)"><Doc /></g>
              <g transform="translate(160 125)"><Cloud name={route.from.name} /></g>
              <g transform="translate(460 265)"><Cloud name={route.to.name} /></g>
            </svg>
          </div>
        </section>
        <section className="band ink">
          <h2>{t.stepsTitle}</h2>
          <ol className="line-steps three">{t.steps.map(([h, p]) => <li key={h}><h3>{h}</h3><p>{p}</p></li>)}</ol>
        </section>
        <section className="band notes">
          <h2>{t.notesTitle}</h2>
          <ul>{t.notes.map((n) => <li key={n}>{n}</li>)}</ul>
        </section>
        <section className="names">
          <h2>{t.others}</h2>
          <RouteLinks base={base} except={route.slug} />
        </section>
      </main>
      <Footer lang={lang} />
    </div>
  );
}
