import { renderToString } from "react-dom/server";
import Landing from "./Landing";
import SubPage, { subPageHead } from "./SubPage";
import { subPages } from "./subPages";
import { baseOf, homeOf, langs, privacyOf, texts } from "./landingText";
import Privacy, { privacyHead } from "./Privacy";
import RoutePage from "./RoutePage";
import { routes, routeText } from "./routesText";

// Used by prerender.mjs at build time: the public pages as plain HTML, so
// search engines and link previews see their text without running scripts.
export const pages = langs.flatMap(({ code: lang }) => {
  const base = baseOf(lang);
  const home = homeOf(lang);
  return [
    { path: home, lang, title: texts[lang].title, description: texts[lang].description,
      html: () => renderToString(<Landing path={home} signedIn={false} />) },
    ...(lang === "en" || lang === "tr"
      ? [{ path: privacyOf(lang), lang, ...privacyHead[lang], html: () => renderToString(<Privacy path={privacyOf(lang)} signedIn={false} />) }]
      : []),
    ...subPages.map((page) => {
      const path = `${base}/${page}`;
      return { path, lang, ...subPageHead(page, lang), html: () => renderToString(<SubPage page={page} path={path} signedIn={false} />) };
    }),
    ...routes.map((r) => {
      const { title, description } = routeText(r, lang);
      const path = `${base}/move/${r.slug}`;
      return { path, lang, title, description, html: () => renderToString(<RoutePage route={r} path={path} signedIn={false} />) };
    }),
  ];
});
