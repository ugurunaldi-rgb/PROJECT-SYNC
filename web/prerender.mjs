// Writes the public pages into dist as HTML files (see src/prerender.tsx).
// dist/index.html stays an empty shell for the app's own addresses, so the
// home page goes to dist/home.html, which the server returns for "/".
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { build } from "vite";

await build({ logLevel: "warn", build: { ssr: "src/prerender.tsx", outDir: ".prerender", emptyOutDir: true } });
const { pages } = await import("./.prerender/prerender.js");
const shell = readFileSync("dist/index.html", "utf8");
const site = "https://flingsync.com";
const urlOf = (p) => site + p.path;
const esc = (s) => s.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");
// The same page in the other language: /x and /tr/x.
const inLang = (p, lang) => {
  const en = p.path.replace(/^\/tr(?=\/|$)/, "") || "/";
  return pages.find((q) => q.lang === lang && q.path === (lang === "en" ? en : en === "/" ? "/tr" : `/tr${en}`));
};
for (const p of pages) {
  const head = [
    `<link rel="canonical" href="${urlOf(p)}" />`,
    `<meta property="og:url" content="${urlOf(p)}" />`,
    ...["en", "tr"].map((l) => `<link rel="alternate" hreflang="${l}" href="${urlOf(inLang(p, l))}" />`),
    `<link rel="alternate" hreflang="x-default" href="${urlOf(inLang(p, "en"))}" />`,
  ].map((l) => `    ${l}\n`).join("");
  const html = shell
    .replace('<html lang="en">', () => `<html lang="${p.lang}">`)
    .replace(/<title>.*?<\/title>/, () => `<title>${esc(p.title)}</title>`)
    .replace(/(<meta name="description" content=")[^"]*/, (_, a) => a + esc(p.description))
    .replace(/(<meta property="og:title" content=")[^"]*/, (_, a) => a + esc(p.title))
    .replace(/(<meta property="og:description" content=")[^"]*/, (_, a) => a + esc(p.description))
    .replace("  </head>", () => `${head}  </head>`)
    .replace('<div id="root"></div>', () => `<div id="root">${p.html()}</div>`);
  const file = p.path === "/" ? "dist/home.html" : `dist${p.path}.html`;
  mkdirSync(file.slice(0, file.lastIndexOf("/")), { recursive: true });
  writeFileSync(file, html);
}
writeFileSync("dist/sitemap.xml", `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${pages.map((p) => `  <url><loc>${urlOf(p)}</loc></url>`).join("\n")}
</urlset>
`);
rmSync(".prerender", { recursive: true });
console.log(`prerendered ${pages.length} public pages`);
