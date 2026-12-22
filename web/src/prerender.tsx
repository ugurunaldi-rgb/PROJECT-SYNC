import { renderToString } from "react-dom/server";
import Landing from "./Landing";
import { texts } from "./landingText";
import Privacy, { privacyHead } from "./Privacy";
import RoutePage from "./RoutePage";
import { routes, routeText } from "./routesText";

// Used by prerender.mjs at build time: the public pages as plain HTML, so
// search engines and link previews see their text without running scripts.
export const pages = (["en", "tr"] as const).flatMap((lang) => {
  const base = lang === "tr" ? "/tr" : "";
  return [
    { path: base || "/", lang, title: texts[lang].title, description: texts[lang].description,
      html: () => renderToString(<Landing path={base || "/"} signedIn={false} />) },
    { path: `${base}/privacy`, lang, ...privacyHead[lang], html: () => renderToString(<Privacy path={`${base}/privacy`} signedIn={false} />) },
    ...routes.map((r) => {
      const { title, description } = routeText(r, lang);
      const path = `${base}/move/${r.slug}`;
      return { path, lang, title, description, html: () => renderToString(<RoutePage route={r} path={path} signedIn={false} />) };
    }),
  ];
});
